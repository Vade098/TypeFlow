package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"typeflow/internal/core"
	"typeflow/internal/system"
)

var (
	globalPopupWindow *PopupWindow
	oldPopupWndProc   uintptr
)

func popupSubclassWndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	if msg == 0x0010 { // WM_CLOSE
		if globalPopupWindow != nil {
			globalPopupWindow.Hide()
			return 0
		}
	}
	if msg == 0x0083 { // WM_NCCALCSIZE
		if wp == 1 {
			return 0
		}
	}
	if msg == 0x0014 { // WM_ERASEBKGND
		return 1
	}
	return system.CallWindowProc(oldPopupWndProc, hwnd, msg, wp, lp)
}

// PopupWindow manages a separate native frameless WebView2 window
// for Command Palette, Folders switcher, and interactive Trigger forms.
type PopupWindow struct {
	app        *WailsApp
	listener   net.Listener
	server     *http.Server
	port       int
	baseURL    string
	wv         webview2.WebView
	hwnd       uintptr
	readyChan  chan struct{}
	mu         sync.Mutex
	isReady    atomic.Bool
	targetHwnd uintptr
	respChan   chan *string
	authToken  string
}

func generatePopupToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func (p *PopupWindow) requireToken(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-TypeFlow-Token")
		if len(tok) == 0 || subtle.ConstantTimeCompare([]byte(tok), []byte(p.authToken)) != 1 {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// NewPopupWindow creates and configures the popup window server and state.
func NewPopupWindow(assets embed.FS, app *WailsApp) *PopupWindow {
	popup := &PopupWindow{
		app:       app,
		readyChan: make(chan struct{}),
		authToken: generatePopupToken(),
	}
	globalPopupWindow = popup

	// Start local HTTP server on random port
	subFS, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		log.Printf("Popup assets fs error: %v", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("Popup net.Listen error: %v", err)
	}
	popup.listener = listener
	popup.port = listener.Addr().(*net.TCPAddr).Port
	popup.baseURL = fmt.Sprintf("http://127.0.0.1:%d", popup.port)

	mux := http.NewServeMux()

	// 1. API Call Proxy
	mux.HandleFunc("/api/call", popup.requireToken(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Method string            `json:"method"`
			Args   []json.RawMessage `json:"args"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		res, callErr := popup.callWailsMethod(req.Method, req.Args)
		w.Header().Set("Content-Type", "application/json")
		if callErr != nil {
			json.NewEncoder(w).Encode(map[string]any{"error": callErr.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"data": res})
	}))

	// 2. Window Dragging
	mux.HandleFunc("/api/window/drag", popup.requireToken(func(w http.ResponseWriter, r *http.Request) {
		popup.mu.Lock()
		wv := popup.wv
		hwnd := popup.hwnd
		popup.mu.Unlock()
		if wv != nil && hwnd != 0 {
			wv.Dispatch(func() {
				system.DragWindow(hwnd)
			})
		}
		w.WriteHeader(http.StatusOK)
	}))

	// 3. Window Toggle Maximize
	mux.HandleFunc("/api/window/toggle-max", popup.requireToken(func(w http.ResponseWriter, r *http.Request) {
		popup.mu.Lock()
		hwnd := popup.hwnd
		popup.mu.Unlock()
		if hwnd != 0 {
			system.ToggleMaximize(hwnd)
		}
		w.WriteHeader(http.StatusOK)
	}))

	// 4. Window Close
	mux.HandleFunc("/api/window/close", popup.requireToken(func(w http.ResponseWriter, r *http.Request) {
		popup.Hide()
		w.WriteHeader(http.StatusOK)
	}))

	// 5. Embedded Assets
	if subFS != nil {
		mux.Handle("/", http.FileServer(http.FS(subFS)))
	}

	popup.server = &http.Server{Handler: mux}
	go func() {
		_ = popup.server.Serve(listener)
	}()

	return popup
}

// Start launches the WebView2 window in its own dedicated OS thread.
func (p *PopupWindow) Start() {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		dataPath := filepath.Join(os.Getenv("APPDATA"), "TypeFlow", "webview_popup")
		_ = os.MkdirAll(dataPath, 0755)

		hiddenHwnd := system.CreateHiddenPopupWindow("TypeFlow", 820, 520)

		wv := webview2.NewWithOptions(webview2.WebViewOptions{
			Window:    unsafe.Pointer(hiddenHwnd),
			Debug:     false,
			DataPath:  dataPath,
			AutoFocus: true,
			WindowOptions: webview2.WindowOptions{
				Title:  "TypeFlow",
				Width:  820,
				Height: 520,
				Center: true,
			},
		})
		if wv == nil {
			log.Printf("Failed to initialize popup WebView2")
			return
		}

		p.mu.Lock()
		p.wv = wv
		p.hwnd = uintptr(wv.Window())
		hwnd := p.hwnd
		p.mu.Unlock()

		// Make window frameless and top-most (strip all titlebars, borders and frames)
		style := system.GetWindowLongPtr(hwnd, system.GWL_STYLE)
		style &^= (system.WS_CAPTION | system.WS_THICKFRAME | system.WS_BORDER | system.WS_DLGFRAME | system.WS_MINIMIZEBOX | system.WS_MAXIMIZEBOX | system.WS_SYSMENU)
		style |= (system.WS_POPUP | system.WS_CLIPCHILDREN | system.WS_CLIPSIBLINGS)
		system.SetWindowLongPtr(hwnd, system.GWL_STYLE, style)

		exStyle := system.GetWindowLongPtr(hwnd, system.GWL_EXSTYLE)
		exStyle |= system.WS_EX_TOPMOST
		system.SetWindowLongPtr(hwnd, system.GWL_EXSTYLE, exStyle)

		system.EnableWindowDarkMode(hwnd)
		system.SetWindowDarkBackground(hwnd)

		// Subclass window proc to intercept WM_CLOSE so it never terminates the webview loop
		oldPopupWndProc = system.SetWindowLongPtr(hwnd, system.GWL_WNDPROC, syscall.NewCallback(popupSubclassWndProc))

		// Initially hidden and off-screen until ShowMode is called
		system.SetWindowPos(hwnd, system.HWND_TOPMOST, -32000, -32000, 820, 520, system.SWP_FRAMECHANGED|system.SWP_HIDEWINDOW|system.SWP_NOACTIVATE)

		// Navigate to embedded frontend on local HTTP server with per-session auth token
		wv.Navigate(fmt.Sprintf("%s/index.html?popup=1&token=%s", p.baseURL, p.authToken))

		p.isReady.Store(true)
		close(p.readyChan)

		// Run the Win32 message loop on this locked thread
		wv.Run()
	}()
}

// ShowMode sizes, centers, and displays the popup window for the requested mode.
func (p *PopupWindow) ShowMode(mode string, data any, targetHwnd uintptr) *string {
	if !p.isReady.Load() {
		select {
		case <-p.readyChan:
		case <-time.After(2 * time.Second):
			return nil
		}
	}

	p.mu.Lock()
	p.targetHwnd = targetHwnd
	var respChan chan *string
	if mode == "trigger" {
		p.respChan = make(chan *string, 1)
		respChan = p.respChan
	} else {
		p.respChan = nil
	}
	wv := p.wv
	hwnd := p.hwnd
	p.mu.Unlock()

	if wv == nil || hwnd == 0 {
		return nil
	}

	// Calculate geometry
	workW, workH := system.GetWorkArea()
	var w, h, x, y int32

	switch mode {
	case "palette":
		w = 820
		h = 520
		x = (int32(workW) - w) / 2
		y = (int32(workH) - h) / 2

	case "folders":
		w = 440
		h = 520
		x = (int32(workW) - w) / 2
		y = (int32(workH) - h) / 2
		if data == nil {
			fList, _ := p.app.storage.LoadFolders()
			data = fList
		}

	case "trigger":
		tw := int(float64(workW) * 0.42)
		if tw < 720 {
			tw = 720
		}
		if tw > 820 {
			tw = 820
		}
		if tw > workW-60 {
			tw = workW - 60
		}

		th := int(float64(workH) * 0.80)
		if th > workH-120 {
			th = workH - 120
		}
		if th < 520 {
			th = 520
		}

		w = int32(tw)
		h = int32(th)
		x = (int32(workW) - w) / 2
		y = (int32(workH) - h) / 2
	}

	dataBytes, _ := json.Marshal(data)
	js := fmt.Sprintf("window.switchViewMode(%q, %s);", mode, string(dataBytes))

	wv.Dispatch(func() {
		system.EnableWindowDarkMode(hwnd)
		system.RevealPopupWindow(hwnd)
		system.SetWindowPos(hwnd, system.HWND_TOPMOST, x, y, w, h, system.SWP_FRAMECHANGED|system.SWP_SHOWWINDOW)
		system.ShowWindow(hwnd, system.SW_SHOW)
		system.SetForegroundWindow(hwnd)
		wv.Eval(js)
	})

	if respChan != nil {
		result := <-respChan
		p.mu.Lock()
		p.respChan = nil
		p.mu.Unlock()
		return result
	}

	return nil
}

// ShowTriggerFormModal opens the popup window for filling an interactive template and blocks until submitted or canceled.
func (p *PopupWindow) ShowTriggerFormModal(tpl *core.Template, targetHwnd uintptr) *string {
	return p.ShowMode("trigger", tpl, targetHwnd)
}

// ShowSearch opens the Command Palette popup window.
func (p *PopupWindow) ShowSearch(targetHwnd uintptr) {
	p.ShowMode("palette", nil, targetHwnd)
}

// ShowFolders opens the Quick Folders switcher popup window.
func (p *PopupWindow) ShowFolders(targetHwnd uintptr) {
	p.ShowMode("folders", nil, targetHwnd)
}

// GetTargetHwnd returns the recorded HWND that had focus before popup opened.
func (p *PopupWindow) GetTargetHwnd() uintptr {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.targetHwnd
}

// Emit dispatches a CustomEvent to window in the popup WebView2.
func (p *PopupWindow) Emit(eventName string, data any) {
	p.mu.Lock()
	wv := p.wv
	p.mu.Unlock()
	if wv == nil {
		return
	}
	dataBytes, _ := json.Marshal(data)
	js := fmt.Sprintf("window.dispatchEvent(new CustomEvent(%q, {detail: %s}));", eventName, string(dataBytes))
	wv.Dispatch(func() {
		wv.Eval(js)
	})
}

// hideAndRestoreFocus hides the popup window synchronously on the WebView2 UI thread
// and restores foreground focus to targetHwnd before returning.
func (p *PopupWindow) hideAndRestoreFocus(wv webview2.WebView, hwnd, target uintptr) {
	if wv != nil && hwnd != 0 {
		done := make(chan struct{})
		wv.Dispatch(func() {
			system.ShowWindow(hwnd, system.SW_HIDE)
			close(done)
		})
		select {
		case <-done:
		case <-time.After(200 * time.Millisecond):
		}
	}

	if target != 0 {
		system.SetForegroundWindow(target)
		time.Sleep(30 * time.Millisecond)
	}
}

// Hide hides the popup window and restores focus to targetHwnd.
func (p *PopupWindow) Hide() {
	p.mu.Lock()
	hwnd := p.hwnd
	wv := p.wv
	target := p.targetHwnd
	respChan := p.respChan
	p.respChan = nil
	p.mu.Unlock()

	p.hideAndRestoreFocus(wv, hwnd, target)

	if respChan != nil {
		select {
		case respChan <- nil:
		default:
		}
	}
}

// Submit delivers rendered text to waiting trigger form modal or pastes to target window.
func (p *PopupWindow) Submit(renderedText string) {
	p.mu.Lock()
	respChan := p.respChan
	p.respChan = nil
	target := p.targetHwnd
	hwnd := p.hwnd
	wv := p.wv
	p.mu.Unlock()

	p.hideAndRestoreFocus(wv, hwnd, target)

	if respChan != nil {
		textCopy := renderedText
		select {
		case respChan <- &textCopy:
		default:
		}
	}
}

func (p *PopupWindow) callWailsMethod(methodName string, args []json.RawMessage) (any, error) {
	v := reflect.ValueOf(p.app)
	m := v.MethodByName(methodName)
	if !m.IsValid() {
		// Try PascalCase
		pascal := snakeToPascal(methodName)
		m = v.MethodByName(pascal)
	}
	if !m.IsValid() {
		return nil, fmt.Errorf("method %q not found on WailsApp", methodName)
	}

	mType := m.Type()
	numIn := mType.NumIn()
	isVariadic := mType.IsVariadic()

	inArgs := make([]reflect.Value, numIn)
	for i := 0; i < numIn; i++ {
		var argType reflect.Type
		if isVariadic && i == numIn-1 {
			argType = mType.In(i).Elem()
		} else {
			argType = mType.In(i)
		}

		valPtr := reflect.New(argType)
		if i < len(args) && len(args[i]) > 0 && string(args[i]) != "null" {
			if err := json.Unmarshal(args[i], valPtr.Interface()); err != nil {
				return nil, fmt.Errorf("arg %d unmarshal error: %w", i, err)
			}
		}
		inArgs[i] = valPtr.Elem()
	}

	results := m.Call(inArgs)
	if len(results) == 0 {
		return true, nil
	}

	errorType := reflect.TypeOf((*error)(nil)).Elem()
	if len(results) > 1 && results[len(results)-1].Type().Implements(errorType) {
		if !results[len(results)-1].IsNil() {
			return nil, results[len(results)-1].Interface().(error)
		}
		return results[0].Interface(), nil
	}
	if len(results) == 1 && results[0].Type().Implements(errorType) {
		if !results[0].IsNil() {
			return nil, results[0].Interface().(error)
		}
		return true, nil
	}

	return results[0].Interface(), nil
}

// Stop gracefully shuts down the popup HTTP server and WebView2 window.
func (p *PopupWindow) Stop(ctx context.Context) {
	if p.server != nil {
		_ = p.server.Shutdown(ctx)
	}
	p.mu.Lock()
	wv := p.wv
	p.mu.Unlock()
	if wv != nil {
		wv.Terminate()
	}
}

func snakeToPascal(str string) string {
	if str == "" {
		return ""
	}
	parts := strings.Split(str, "_")
	var result string
	for _, p := range parts {
		if len(p) > 0 {
			result += strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return result
}
