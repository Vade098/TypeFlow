package system

import (
	_ "embed"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

//go:embed app.ico
var embeddedTrayIcon []byte

var (
	modShell32 = syscall.NewLazyDLL("shell32.dll")

	procShellNotifyIconW = modShell32.NewProc("Shell_NotifyIconW")

	procRegisterClassExW = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW  = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow    = modUser32.NewProc("DestroyWindow")
	procDefWindowProcW   = modUser32.NewProc("DefWindowProcW")
	procPostMessageW     = modUser32.NewProc("PostMessageW")
	procCreatePopupMenu  = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW      = modUser32.NewProc("AppendMenuW")
	procDestroyMenu      = modUser32.NewProc("DestroyMenu")
	procTrackPopupMenuEx = modUser32.NewProc("TrackPopupMenuEx")
	procGetCursorPos     = modUser32.NewProc("GetCursorPos")
	procLoadIconW        = modUser32.NewProc("LoadIconW")
	procGetModuleHandleW = modKernel32.NewProc("GetModuleHandleW")
)

const (
	WM_COMMAND       = 0x0111
	WM_APP           = 0x8000
	WM_TRAYICON      = WM_APP + 101
	WM_LBUTTONUP     = 0x0202
	WM_LBUTTONDBLCLK = 0x0203
	WM_RBUTTONUP     = 0x0205
	WM_NULL          = 0x0000

	NIM_ADD    = 0x00000000
	NIM_MODIFY = 0x00000001
	NIM_DELETE = 0x00000002

	NIF_MESSAGE = 0x00000001
	NIF_ICON    = 0x00000002
	NIF_TIP     = 0x00000004
	NIF_INFO    = 0x00000010

	NIIF_INFO    = 0x00000001
	NIIF_NOSOUND = 0x00000010

	IDI_APPLICATION = 32512

	MF_STRING    = 0x0000
	MF_SEPARATOR = 0x0800
	MF_CHECKED   = 0x0008
	MF_UNCHECKED = 0x0000

	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100

	// Menu Command IDs
	CMD_OPEN     = 1001
	CMD_SEARCH   = 1002
	CMD_FOLDERS  = 1003
	CMD_STATS    = 1004
	CMD_SETTINGS = 1005
	CMD_PAUSE    = 1006
	CMD_EXIT     = 1007
)

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type NOTIFYICONDATAW struct {
	CbSize            uint32
	HWnd              uintptr
	UID               uint32
	UFlags            uint32
	UCallbackMessage  uint32
	HIcon             uintptr
	SzTip             [128]uint16
	DwState           uint32
	DwStateMask       uint32
	SzInfo            [256]uint16
	UTimeoutOrVersion uint32
	SzInfoTitle       [64]uint16
	DwInfoFlags       uint32
	GuidItem          [16]byte
	HBalloonIcon      uintptr
}

type POINT struct {
	X int32
	Y int32
}

// SystemTrayMenu holds callbacks for the tray context menu actions.
type SystemTrayMenu struct {
	OnOpen        func()
	OnSearch      func()
	OnFolders     func()
	OnStats       func()
	OnSettings    func()
	OnTogglePause func()
	OnExit        func()
}

// Trigger executes the callback associated with cmdID.
func (m *SystemTrayMenu) Trigger(cmdID uint32) {
	if m == nil {
		return
	}
	switch cmdID {
	case CMD_OPEN:
		if m.OnOpen != nil {
			m.OnOpen()
		}
	case CMD_SEARCH:
		if m.OnSearch != nil {
			m.OnSearch()
		}
	case CMD_FOLDERS:
		if m.OnFolders != nil {
			m.OnFolders()
		}
	case CMD_STATS:
		if m.OnStats != nil {
			m.OnStats()
		}
	case CMD_SETTINGS:
		if m.OnSettings != nil {
			m.OnSettings()
		}
	case CMD_PAUSE:
		if m.OnTogglePause != nil {
			m.OnTogglePause()
		}
	case CMD_EXIT:
		if m.OnExit != nil {
			m.OnExit()
		}
	}
}

// SystemTray manages the native Windows notification area (tray) icon and menu.
type SystemTray struct {
	Menu     *SystemTrayMenu
	Tooltip  string
	IsPaused atomic.Bool

	hwnd      uintptr
	hIcon     uintptr
	threadID  uint32
	readyChan chan struct{}
	stopChan  chan struct{}
	doneChan  chan struct{}
	running   atomic.Bool

	mu sync.Mutex
}

var (
	activeTrayMu sync.RWMutex
	activeTray   *SystemTray
)

// NewSystemTray creates a new SystemTray instance with the provided menu callbacks.
func NewSystemTray(menu *SystemTrayMenu) *SystemTray {
	if menu == nil {
		menu = &SystemTrayMenu{}
	}
	return &SystemTray{
		Menu:    menu,
		Tooltip: "TypeFlow",
	}
}

// SetPaused updates the paused display state of the tray menu.
func (t *SystemTray) SetPaused(paused bool) {
	t.IsPaused.Store(paused)
}

// UpdateTooltip updates the hover tooltip text on the tray icon.
func (t *SystemTray) UpdateTooltip(tip string) {
	t.mu.Lock()
	t.Tooltip = tip
	hwnd := t.hwnd
	hIcon := t.hIcon
	t.mu.Unlock()

	if hwnd == 0 {
		return
	}

	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = NIF_TIP
	if hIcon != 0 {
		nid.HIcon = hIcon
		nid.UFlags |= NIF_ICON
	}

	utfTip, _ := syscall.UTF16FromString(tip)
	copy(nid.SzTip[:], utfTip)

	procShellNotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))
}

// Start launches the system tray message loop on a dedicated OS thread.
func (t *SystemTray) Start() {
	if t.running.Swap(true) {
		return
	}

	activeTrayMu.Lock()
	activeTray = t
	activeTrayMu.Unlock()

	t.readyChan = make(chan struct{})
	t.stopChan = make(chan struct{})
	t.doneChan = make(chan struct{})

	go t.runTrayLoop()
	<-t.readyChan
}

// DeleteIcon immediately deletes the notification icon from Windows tray.
func (t *SystemTray) DeleteIcon() {
	t.mu.Lock()
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd != 0 {
		var nid NOTIFYICONDATAW
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.HWnd = hwnd
		nid.UID = 1
		procShellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
	}
}

// ShowBalloonSilent displays a silent balloon notification without sound using NIIF_NOSOUND.
func (t *SystemTray) ShowBalloonSilent(title, message string) {
	t.mu.Lock()
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd == 0 {
		return
	}

	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = NIF_INFO
	nid.DwInfoFlags = NIIF_INFO | NIIF_NOSOUND

	titleW, _ := syscall.UTF16FromString(title)
	copy(nid.SzInfoTitle[:], titleW)

	msgW, _ := syscall.UTF16FromString(message)
	copy(nid.SzInfo[:], msgW)

	procShellNotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))
}

// Stop removes the tray icon and terminates the tray message loop.
func (t *SystemTray) Stop() {
	if !t.running.Swap(false) {
		return
	}

	t.DeleteIcon()

	if t.threadID != 0 {
		procPostThreadMessageW.Call(uintptr(t.threadID), WM_QUIT, 0, 0)
	}

	close(t.stopChan)

	curTid, _, _ := procGetCurrentThreadId.Call()
	if uint32(curTid) != t.threadID {
		<-t.doneChan
	}

	activeTrayMu.Lock()
	if activeTray == t {
		activeTray = nil
	}
	activeTrayMu.Unlock()
}

func (t *SystemTray) runTrayLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.doneChan)

	tid, _, _ := procGetCurrentThreadId.Call()
	t.threadID = uint32(tid)

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("TypeFlow_Tray_Class")

	wndProcCb := syscall.NewCallback(trayWndProc)

	var wc WNDCLASSEXW
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	wc.LpfnWndProc = wndProcCb
	wc.HInstance = hInst
	wc.LpszClassName = className
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		0, 0, 0, 0, 0,
		0, 0, hInst, 0,
	)

	hIcon, _, _ := procLoadIconW.Call(hInst, uintptr(1))
	if hIcon == 0 {
		pIconFile, _ := syscall.UTF16PtrFromString("app.ico")
		hIcon, _, _ = procLoadImageW.Call(0, uintptr(unsafe.Pointer(pIconFile)), 1, 0, 0, 0x0010|0x0040)
	}
	if hIcon == 0 && len(embeddedTrayIcon) > 0 {
		tmpIcon := filepath.Join(os.TempDir(), "typeflow_tray.ico")
		if err := os.WriteFile(tmpIcon, embeddedTrayIcon, 0644); err == nil {
			pTmp, _ := syscall.UTF16PtrFromString(tmpIcon)
			hIcon, _, _ = procLoadImageW.Call(0, uintptr(unsafe.Pointer(pTmp)), 1, 0, 0, 0x0010|0x0040)
		}
	}
	if hIcon == 0 {
		hIcon, _, _ = procLoadIconW.Call(0, uintptr(IDI_APPLICATION))
	}

	t.mu.Lock()
	t.hwnd = hwnd
	t.hIcon = hIcon
	t.mu.Unlock()

	// Register notification icon
	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP
	nid.UCallbackMessage = WM_TRAYICON
	nid.HIcon = hIcon

	utfTip, _ := syscall.UTF16FromString(t.Tooltip)
	copy(nid.SzTip[:], utfTip)

	procShellNotifyIconW.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid)))

	close(t.readyChan)

	var msg MSG
	for {
		res, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(res) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	// Cleanup tray icon and window
	procShellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
	if hwnd != 0 {
		procDestroyWindow.Call(hwnd)
	}
}

func trayWndProc(hwnd uintptr, msg uint32, wParam uintptr, lParam uintptr) uintptr {
	if msg == WM_TRAYICON {
		activeTrayMu.RLock()
		tray := activeTray
		activeTrayMu.RUnlock()

		if tray != nil {
			switch lParam {
			case WM_LBUTTONUP, WM_LBUTTONDBLCLK:
				tray.Menu.Trigger(CMD_OPEN)
			case WM_RBUTTONUP:
				tray.showContextMenu(hwnd)
			}
		}
		return 0
	}

	res, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return res
}

func (t *SystemTray) showContextMenu(hwnd uintptr) {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	appendItem := func(cmd uint32, text string) {
		pText, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(hMenu, MF_STRING, uintptr(cmd), uintptr(unsafe.Pointer(pText)))
	}
	appendSeparator := func() {
		procAppendMenuW.Call(hMenu, MF_SEPARATOR, 0, 0)
	}

	appendItem(CMD_OPEN, "Открыть")
	appendItem(CMD_SEARCH, "Поиск")
	appendItem(CMD_FOLDERS, "Папки")
	appendSeparator()

	pauseText := "Пауза"
	if t.IsPaused.Load() {
		pauseText = "Возобновить"
	}
	appendItem(CMD_PAUSE, pauseText)
	appendSeparator()

	appendItem(CMD_EXIT, "Выход")

	var pt POINT
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	SetForegroundWindow(hwnd)

	cmd, _, _ := procTrackPopupMenuEx.Call(
		hMenu,
		TPM_RIGHTBUTTON|TPM_RETURNCMD,
		uintptr(pt.X),
		uintptr(pt.Y),
		hwnd,
		0,
	)

	procPostMessageW.Call(hwnd, WM_NULL, 0, 0)

	if cmd != 0 {
		go t.Menu.Trigger(uint32(cmd))
	}
}
