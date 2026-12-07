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

	"github.com/jchv/go-webview2/pkg/edge"
	"typeflow/internal/core"
	"typeflow/internal/system"
)

var (
	globalPopupWindow *PopupWindow
	oldPopupWndProc   uintptr

	popupUser32               = syscall.NewLazyDLL("user32.dll")
	popupKernel32             = syscall.NewLazyDLL("kernel32.dll")
	popupOle32                = syscall.NewLazyDLL("ole32.dll")
	procPopupCoInitializeEx   = popupOle32.NewProc("CoInitializeEx")
	procPopupCoUninitialize   = popupOle32.NewProc("CoUninitialize")
	procPopupGetMessageW      = popupUser32.NewProc("GetMessageW")
	procPopupTranslateMessage = popupUser32.NewProc("TranslateMessage")
	procPopupDispatchMessageW = popupUser32.NewProc("DispatchMessageW")
	procPopupPostThreadMsgW   = popupUser32.NewProc("PostThreadMessageW")
	procPopupGetAncestor      = popupUser32.NewProc("GetAncestor")
	procPopupIsDialogMessageW = popupUser32.NewProc("IsDialogMessageW")
	procPopupGetCurrentTid    = popupKernel32.NewProc("GetCurrentThreadId")
)

const (
	popupWMApp  = 0x8000
	popupWMQuit = 0x0012
	popupGARoot = 2
)

func popupSubclassWndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case 0x0010: // WM_CLOSE
		if globalPopupWindow != nil {
			globalPopupWindow.Hide()
			return 0
		}
	case 0x0083: // WM_NCCALCSIZE
		if wp == 1 {
			return 0
		}
	case 0x0014: // WM_ERASEBKGND
		return 1
	case 0x0005: // WM_SIZE
		if globalPopupWindow != nil && globalPopupWindow.chromium != nil {
			globalPopupWindow.chromium.Resize()
		}
	case 0x0003, 0x0216: // WM_MOVE, WM_MOVING
		if globalPopupWindow != nil && globalPopupWindow.chromium != nil {
			_ = globalPopupWindow.chromium.NotifyParentWindowPositionChanged()
		}
	case 0x0006: // WM_ACTIVATE
		if wp != 0 && globalPopupWindow != nil && globalPopupWindow.chromium != nil {
			globalPopupWindow.chromium.Focus()
		}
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
	chromium   *edge.Chromium
	mainThread uint32
	dispatchMu sync.Mutex
	dispatchQ  []func()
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
		hwnd := popup.hwnd
		popup.mu.Unlock()
		if hwnd != 0 && popup.isReady.Load() {
			popup.Dispatch(func() {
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

// Dispatch queues fn to run on the PopupWindow's dedicated UI thread.
func (p *PopupWindow) Dispatch(fn func()) {
	if fn == nil {
		return
	}
	p.dispatchMu.Lock()
	p.dispatchQ = append(p.dispatchQ, fn)
	tid := p.mainThread
	p.dispatchMu.Unlock()
	if tid != 0 {
		_, _, _ = procPopupPostThreadMsgW.Call(uintptr(tid), popupWMApp, 0, 0)
	}
}

func (p *PopupWindow) runMessageLoop() {
	var msg system.MSG
	for {
		ret, _, _ := procPopupGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			return
		}
		if msg.Message == popupWMApp {
			p.dispatchMu.Lock()
			q := append([]func(){}, p.dispatchQ...)
			p.dispatchQ = nil
			p.dispatchMu.Unlock()
			for _, fn := range q {
				fn()
			}
			continue
		}
		if msg.Message == popupWMQuit {
			return
		}
		root, _, _ := procPopupGetAncestor.Call(msg.Hwnd, popupGARoot)
		isDlg, _, _ := procPopupIsDialogMessageW.Call(root, uintptr(unsafe.Pointer(&msg)))
		if isDlg != 0 {
			continue
		}
		_, _, _ = procPopupTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procPopupDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// Start launches the WebView2 window in its own dedicated OS thread.
func (p *PopupWindow) Start() {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		// WebView2 requires STA COM initialization on its host UI thread.
		hr, _, _ := procPopupCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED = 2
		if hr == 0 || hr == 1 {
			defer procPopupCoUninitialize.Call()
		}

		dataPath := filepath.Join(os.Getenv("APPDATA"), "TypeFlow", "webview_popup")
		_ = os.MkdirAll(dataPath, 0755)

		tid, _, _ := procPopupGetCurrentTid.Call()
		p.dispatchMu.Lock()
		p.mainThread = uint32(tid)
		p.dispatchMu.Unlock()

		hwnd := system.CreateHiddenPopupWindow("TypeFlow", 820, 520)
		if hwnd == 0 {
			log.Printf("Failed to create hidden popup window")
			return
		}

		// Subclass window proc before embedding WebView2 so resize/close/erase are handled immediately
		oldPopupWndProc = system.SetWindowLongPtr(hwnd, system.GWL_WNDPROC, syscall.NewCallback(popupSubclassWndProc))
		system.EnableWindowDarkMode(hwnd)
		system.SetWindowDarkBackground(hwnd)

		chromium := edge.NewChromium()
		chromium.DataPath = dataPath
		chromium.SetPermission(edge.CoreWebView2PermissionKindClipboardRead, edge.CoreWebView2PermissionStateAllow)
		if !chromium.Embed(hwnd) {
			log.Printf("Failed to initialize popup WebView2")
			return
		}
		if settings, err := chromium.GetSettings(); err == nil {
			_ = settings.PutAreDefaultContextMenusEnabled(false)
			_ = settings.PutAreDevToolsEnabled(false)
		}
		chromium.Resize()

		p.mu.Lock()
		p.chromium = chromium
		p.hwnd = hwnd
		p.mu.Unlock()

		// Navigate to embedded frontend on local HTTP server with per-session auth token
		chromium.Navigate(fmt.Sprintf("%s/index.html?popup=1&token=%s", p.baseURL, p.authToken))

		p.isReady.Store(true)
		close(p.readyChan)

		// Run the Win32 message loop on this locked thread
		p.runMessageLoop()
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
	chromium := p.chromium
	hwnd := p.hwnd
	p.mu.Unlock()

	if chromium == nil || hwnd == 0 {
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

	case "notice":
		w = 1000
		h = 500
		if int(w) > workW-40 {
			w = int32(workW - 40)
		}
		if int(h) > workH-40 {
			h = int32(workH - 40)
		}
		x = (int32(workW) - w) / 2
		y = (int32(workH) - h) / 2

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

	p.Dispatch(func() {
		system.EnableWindowDarkMode(hwnd)
		system.RevealPopupWindow(hwnd)
		system.SetWindowPos(hwnd, system.HWND_TOPMOST, x, y, w, h, system.SWP_FRAMECHANGED|system.SWP_SHOWWINDOW)
		system.ShowWindow(hwnd, system.SW_SHOW)
		_ = chromium.Show()
		chromium.Resize()
		_ = chromium.NotifyParentWindowPositionChanged()
		system.SetForegroundWindow(hwnd)
		chromium.Focus()
		chromium.Eval(js)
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

// ShowNotice opens the diagnostic notice popup window.
func (p *PopupWindow) ShowNotice(targetHwnd uintptr) {
	p.ShowMode("notice", nil, targetHwnd)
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
	chromium := p.chromium
	p.mu.Unlock()
	if chromium == nil {
		return
	}
	dataBytes, _ := json.Marshal(data)
	js := fmt.Sprintf("window.dispatchEvent(new CustomEvent(%q, {detail: %s}));", eventName, string(dataBytes))
	p.Dispatch(func() {
		chromium.Eval(js)
	})
}

// hideAndRestoreFocus hides the popup window synchronously on the WebView2 UI thread
// and restores foreground focus to targetHwnd before returning.
func (p *PopupWindow) hideAndRestoreFocus(chromium *edge.Chromium, hwnd, target uintptr) {
	if chromium != nil && hwnd != 0 {
		done := make(chan struct{})
		p.Dispatch(func() {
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
	chromium := p.chromium
	target := p.targetHwnd
	respChan := p.respChan
	p.respChan = nil
	p.mu.Unlock()

	p.hideAndRestoreFocus(chromium, hwnd, target)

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
	chromium := p.chromium
	p.mu.Unlock()

	p.hideAndRestoreFocus(chromium, hwnd, target)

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
	p.dispatchMu.Lock()
	tid := p.mainThread
	p.dispatchMu.Unlock()
	if tid != 0 {
		_, _, _ = procPopupPostThreadMsgW.Call(uintptr(tid), popupWMQuit, 0, 0)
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
