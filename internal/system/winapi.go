package system

import (
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procGetForegroundWindow        = modUser32.NewProc("GetForegroundWindow")
	procSetForegroundWindow        = modUser32.NewProc("SetForegroundWindow")
	procBringWindowToTop           = modUser32.NewProc("BringWindowToTop")
	procShowWindow                 = modUser32.NewProc("ShowWindow")
	procIsIconic                   = modUser32.NewProc("IsIconic")
	procGetWindowTextLengthW       = modUser32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW             = modUser32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessId   = modUser32.NewProc("GetWindowThreadProcessId")
	procGetKeyboardLayout          = modUser32.NewProc("GetKeyboardLayout")
	procSendInput                  = modUser32.NewProc("SendInput")
	procKeybdEvent                 = modUser32.NewProc("keybd_event")
	procGetAsyncKeyState             = modUser32.NewProc("GetAsyncKeyState")
	procGetKeyState                = modUser32.NewProc("GetKeyState")
	procAttachThreadInput          = modUser32.NewProc("AttachThreadInput")
	procLoadImageW                 = modUser32.NewProc("LoadImageW")
	procGetSystemMetrics           = modUser32.NewProc("GetSystemMetrics")
	procSystemParametersInfoW      = modUser32.NewProc("SystemParametersInfoW")
	procReleaseCapture             = modUser32.NewProc("ReleaseCapture")
	procSendMessageW               = modUser32.NewProc("SendMessageW")
	procSetWindowLongPtr           = modUser32.NewProc("SetWindowLongPtrW")
	procGetWindowLongPtr           = modUser32.NewProc("GetWindowLongPtrW")
	procSetWindowPos               = modUser32.NewProc("SetWindowPos")
	procIsZoomed                   = modUser32.NewProc("IsZoomed")
	procCallWindowProcW            = modUser32.NewProc("CallWindowProcW")
	procSetLayeredWindowAttributes = modUser32.NewProc("SetLayeredWindowAttributes")

	procCreateMutexW = modKernel32.NewProc("CreateMutexW")
	procCloseHandle  = modKernel32.NewProc("CloseHandle")
	procGetLastError = modKernel32.NewProc("GetLastError")
)

// Virtual Key Codes
const (
	VK_BACK    = 0x08
	VK_TAB     = 0x09
	VK_RETURN  = 0x0D
	VK_SHIFT   = 0x10
	VK_CONTROL = 0x11
	VK_MENU    = 0x12 // Alt
	VK_PAUSE   = 0x13
	VK_CAPITAL = 0x14 // Caps Lock
	VK_ESCAPE  = 0x1B
	VK_SPACE   = 0x20
	VK_PRIOR   = 0x21 // Page Up
	VK_NEXT    = 0x22 // Page Down
	VK_END     = 0x23
	VK_HOME    = 0x24
	VK_LEFT    = 0x25
	VK_UP      = 0x26
	VK_RIGHT   = 0x27
	VK_DOWN    = 0x28
	VK_DELETE  = 0x2E

	VK_A = 0x41
	VK_C = 0x43
	VK_F = 0x46
	VK_S = 0x53
	VK_V = 0x56
	VK_X = 0x58
	VK_Z = 0x5A

	VK_LWIN = 0x5B
	VK_RWIN = 0x5C

	VK_DECIMAL = 0x6E

	VK_LSHIFT   = 0xA0
	VK_RSHIFT   = 0xA1
	VK_LCONTROL = 0xA2
	VK_RCONTROL = 0xA3
	VK_LMENU    = 0xA4
	VK_RMENU    = 0xA5

	VK_OEM_COMMA  = 0xBC
	VK_OEM_PERIOD = 0xBE
	VK_OEM_2      = 0xBF
)

// Event flags
const (
	KEYEVENTF_EXTENDEDKEY = 0x0001
	KEYEVENTF_KEYUP       = 0x0002
	KEYEVENTF_UNICODE     = 0x0004

	INPUT_MOUSE    = 0
	INPUT_KEYBOARD = 1
	INPUT_HARDWARE = 2

	SW_HIDE     = 0
	SW_MAXIMIZE = 3
	SW_SHOW     = 5
	SW_RESTORE  = 9

	GWL_STYLE   = -16
	GWL_EXSTYLE = -20
	GWL_WNDPROC = -4

	WS_CAPTION      = 0x00C00000
	WS_BORDER       = 0x00800000
	WS_DLGFRAME     = 0x00400000
	WS_THICKFRAME   = 0x00040000
	WS_MINIMIZEBOX  = 0x00020000
	WS_MAXIMIZEBOX  = 0x00010000
	WS_SYSMENU      = 0x00080000
	WS_POPUP        = 0x80000000
	WS_CLIPCHILDREN = 0x02000000
	WS_CLIPSIBLINGS = 0x04000000

	WS_EX_TOPMOST    = 0x00000008
	WS_EX_TOOLWINDOW = 0x00000080
	WS_EX_LAYERED    = 0x00080000
	WS_EX_NOACTIVATE = 0x08000000
	LWA_ALPHA        = 0x00000002

	HWND_TOPMOST   = ^uintptr(0) // -1
	HWND_NOTOPMOST = ^uintptr(1) // -2

	SWP_NOSIZE       = 0x0001
	SWP_NOMOVE       = 0x0002
	SWP_NOZORDER     = 0x0004
	SWP_NOACTIVATE   = 0x0010
	SWP_FRAMECHANGED = 0x0020
	SWP_SHOWWINDOW   = 0x0040
	SWP_HIDEWINDOW   = 0x0080

	WM_NCLBUTTONDOWN = 0x00A1
	HTCAPTION        = 2

	ERROR_ALREADY_EXISTS = 183
	TYPEFLOW_EXTRA_INFO  = 0x54464C57 // 'TFLW'
)

// 64-bit Windows SendInput KEYBDINPUT structure
type KEYBDINPUT struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	_pad        uint32
	DwExtraInfo uintptr
	_pad2       [8]byte // pad to 32 bytes (size of MOUSEINPUT union)
}

// 64-bit Windows SendInput INPUT structure (total 40 bytes)
type INPUT struct {
	Type uint32
	_pad uint32
	Ki   KEYBDINPUT
}

// SingleInstanceMutex manages a named Windows mutex to enforce single-instance execution.
type SingleInstanceMutex struct {
	name     string
	handle   uintptr
	acquired bool
	mu       sync.Mutex
}

// NewSingleInstanceMutex creates a new mutex wrapper with the specified name.
func NewSingleInstanceMutex(name string) *SingleInstanceMutex {
	if name == "" {
		name = "TypeFlow_SingleInstance_Mutex_Global"
	}
	return &SingleInstanceMutex{
		name: name,
	}
}

// Acquire attempts to create/acquire the named mutex.
// Returns true if this is the first instance, false if another instance is already running.
func (m *SingleInstanceMutex) Acquire() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.acquired && m.handle != 0 {
		return true
	}

	namePtr, err := syscall.UTF16PtrFromString(m.name)
	if err != nil {
		return false
	}

	h, _, callErr := procCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(namePtr)))
	if h == 0 {
		return false
	}

	if errno, ok := callErr.(syscall.Errno); ok && errno == ERROR_ALREADY_EXISTS {
		procCloseHandle.Call(h)
		return false
	}

	m.handle = h
	m.acquired = true
	return true
}

// Release releases and closes the mutex handle.
func (m *SingleInstanceMutex) Release() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.handle != 0 {
		procCloseHandle.Call(m.handle)
		m.handle = 0
	}
	m.acquired = false
}

// IsAcquired returns whether the mutex is currently held.
func (m *SingleInstanceMutex) IsAcquired() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.acquired
}

// GetForegroundWindow returns the handle of the currently focused active window.
func GetForegroundWindow() uintptr {
	hwnd, _, _ := procGetForegroundWindow.Call()
	return hwnd
}

// SetForegroundWindow activates and sets the given window as foreground.
func SetForegroundWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}

	isIconic, _, _ := procIsIconic.Call(hwnd)
	if isIconic != 0 {
		procShowWindow.Call(hwnd, uintptr(SW_RESTORE))
	}
	procBringWindowToTop.Call(hwnd)

	ret, _, _ := procSetForegroundWindow.Call(hwnd)
	if ret != 0 {
		return true
	}

	// Fallback via AttachThreadInput if direct set was blocked by Windows foreground lock
	curFg, _, _ := procGetForegroundWindow.Call()
	curTid, _ := GetWindowThreadProcessID(curFg)
	targetTid, _ := GetWindowThreadProcessID(hwnd)

	if curTid != 0 && targetTid != 0 && curTid != targetTid {
		procAttachThreadInput.Call(uintptr(curTid), uintptr(targetTid), 1)
		procBringWindowToTop.Call(hwnd)
		ret, _, _ = procSetForegroundWindow.Call(hwnd)
		procAttachThreadInput.Call(uintptr(curTid), uintptr(targetTid), 0)
	}

	return ret != 0
}

// GetWindowTitle returns the window title for the given hwnd (or active window if 0).
func GetWindowTitle(hwnd uintptr) string {
	if hwnd == 0 {
		hwnd = GetForegroundWindow()
	}
	if hwnd == 0 {
		return ""
	}

	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if length == 0 {
		return ""
	}

	buf := make([]uint16, length+1)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), length+1)
	return syscall.UTF16ToString(buf)
}

// GetWindowThreadProcessID returns the thread ID and process ID of the given window.
func GetWindowThreadProcessID(hwnd uintptr) (uint32, uint32) {
	if hwnd == 0 {
		hwnd = GetForegroundWindow()
	}
	if hwnd == 0 {
		return 0, 0
	}

	var pid uint32
	tid, _, _ := procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return uint32(tid), pid
}

// GetActiveKeyboardLayout returns the active keyboard layout identifier (HKL) for the given window.
func GetActiveKeyboardLayout(hwnd uintptr) uintptr {
	tid, _ := GetWindowThreadProcessID(hwnd)
	if tid == 0 {
		return 0
	}
	layout, _, _ := procGetKeyboardLayout.Call(uintptr(tid))
	return layout
}

// RECT represents Win32 rectangle structure.
type RECT struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// GetWorkArea returns the desktop working area width and height (excluding taskbars).
func GetWorkArea() (int, int) {
	var rc RECT
	// SPI_GETWORKAREA = 0x0030
	res, _, _ := procSystemParametersInfoW.Call(0x0030, 0, uintptr(unsafe.Pointer(&rc)), 0)
	if res != 0 && rc.Right > rc.Left && rc.Bottom > rc.Top {
		return int(rc.Right - rc.Left), int(rc.Bottom - rc.Top)
	}
	// Fallback to screen metrics
	w, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
	h, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
	if w == 0 {
		w = 1920
	}
	if h == 0 {
		h = 1080
	}
	return int(w), int(h)
}

// SendKeyEvent sends a single key event (press or release).
func SendKeyEvent(vk uint16, isUp bool, extraInfo ...uintptr) bool {
	ex := uintptr(TYPEFLOW_EXTRA_INFO)
	if len(extraInfo) > 0 {
		ex = extraInfo[0]
	}

	var flags uint32
	if isUp {
		flags = KEYEVENTF_KEYUP
	}

	inp := INPUT{
		Type: INPUT_KEYBOARD,
		Ki: KEYBDINPUT{
			WVk:         vk,
			DwFlags:     flags,
			DwExtraInfo: ex,
		},
	}

	sent, _, _ := procSendInput.Call(1, uintptr(unsafe.Pointer(&inp)), unsafe.Sizeof(inp))
	if sent == 1 {
		return true
	}

	// Fallback to keybd_event
	procKeybdEvent.Call(uintptr(vk), 0, uintptr(flags), ex)
	return true
}

// SendBackspaces emulates pressing the Backspace key count times.
func SendBackspaces(count int, delayMs ...int) {
	if count <= 0 {
		return
	}

	delay := 0
	if len(delayMs) > 0 {
		delay = delayMs[0]
	}

	// Batch SendInput when delay is 0
	if delay <= 0 {
		inputs := make([]INPUT, count*2)
		for i := 0; i < count; i++ {
			inputs[i*2] = INPUT{
				Type: INPUT_KEYBOARD,
				Ki: KEYBDINPUT{
					WVk:         VK_BACK,
					DwExtraInfo: TYPEFLOW_EXTRA_INFO,
				},
			}
			inputs[i*2+1] = INPUT{
				Type: INPUT_KEYBOARD,
				Ki: KEYBDINPUT{
					WVk:         VK_BACK,
					DwFlags:     KEYEVENTF_KEYUP,
					DwExtraInfo: TYPEFLOW_EXTRA_INFO,
				},
			}
		}

		sent, _, _ := procSendInput.Call(
			uintptr(len(inputs)),
			uintptr(unsafe.Pointer(&inputs[0])),
			unsafe.Sizeof(inputs[0]),
		)
		if int(sent) == len(inputs) {
			return
		}
	}

	// Stepped execution
	for i := 0; i < count; i++ {
		SendKeyEvent(VK_BACK, false)
		SendKeyEvent(VK_BACK, true)
		if delay > 0 {
			time.Sleep(time.Duration(delay) * time.Millisecond)
		}
	}
}

// SendPaste emulates Ctrl+V to paste text from the clipboard into the active window.
func SendPaste(delayMs ...int) {
	SendKeyEvent(VK_CONTROL, false)
	SendKeyEvent(VK_V, false)
	SendKeyEvent(VK_V, true)
	SendKeyEvent(VK_CONTROL, true)

	if len(delayMs) > 0 && delayMs[0] > 0 {
		time.Sleep(time.Duration(delayMs[0]) * time.Millisecond)
	}
}

// SendCopy emulates Ctrl+C to copy selected text in the active window.
func SendCopy(delayMs ...int) {
	SendKeyEvent(VK_CONTROL, false)
	SendKeyEvent(VK_C, false)
	SendKeyEvent(VK_C, true)
	SendKeyEvent(VK_CONTROL, true)

	if len(delayMs) > 0 && delayMs[0] > 0 {
		time.Sleep(time.Duration(delayMs[0]) * time.Millisecond)
	}
}

// ReleaseCapture releases the mouse capture from a window in the current thread.
func ReleaseCapture() bool {
	r, _, _ := procReleaseCapture.Call()
	return r != 0
}

// SendMessage sends the specified message to a window or windows.
func SendMessage(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := procSendMessageW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

// IsZoomed determines whether a window is maximized.
func IsZoomed(hwnd uintptr) bool {
	r, _, _ := procIsZoomed.Call(hwnd)
	return r != 0
}

// SetWindowLongPtr changes an attribute of the specified window.
func SetWindowLongPtr(hwnd uintptr, nIndex int, dwNewLong uintptr) uintptr {
	r, _, _ := procSetWindowLongPtr.Call(hwnd, uintptr(nIndex), dwNewLong)
	return r
}

// GetWindowLongPtr retrieves information about the specified window.
func GetWindowLongPtr(hwnd uintptr, nIndex int) uintptr {
	r, _, _ := procGetWindowLongPtr.Call(hwnd, uintptr(nIndex))
	return r
}

// SetWindowPos changes the size, position, and Z order of a child, pop-up, or top-level window.
func SetWindowPos(hwnd, hWndInsertAfter uintptr, x, y, cx, cy int32, flags uint32) bool {
	r, _, _ := procSetWindowPos.Call(hwnd, hWndInsertAfter, uintptr(x), uintptr(y), uintptr(cx), uintptr(cy), uintptr(flags))
	return r != 0
}

// CallWindowProc passes message information to the specified window procedure.
func CallWindowProc(lpPrevWndFunc uintptr, hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := procCallWindowProcW.Call(lpPrevWndFunc, hwnd, uintptr(msg), wp, lp)
	return r
}

// DragWindow initiates window dragging via HTCAPTION.
func DragWindow(hwnd uintptr) {
	ReleaseCapture()
	SendMessage(hwnd, WM_NCLBUTTONDOWN, HTCAPTION, 0)
}

// ShowWindow sets the specified window's show state.
func ShowWindow(hwnd uintptr, cmdShow int32) bool {
	r, _, _ := procShowWindow.Call(hwnd, uintptr(cmdShow))
	return r != 0
}

// ToggleMaximize toggles between maximized and restored state for hwnd.
func ToggleMaximize(hwnd uintptr) {
	if IsZoomed(hwnd) {
		ShowWindow(hwnd, SW_RESTORE)
	} else {
		ShowWindow(hwnd, SW_MAXIMIZE)
	}
}

var (
	modDwmapi                 = syscall.NewLazyDLL("dwmapi.dll")
	procDwmSetWindowAttribute = modDwmapi.NewProc("DwmSetWindowAttribute")
	modGdi32                  = syscall.NewLazyDLL("gdi32.dll")
	procCreateSolidBrush      = modGdi32.NewProc("CreateSolidBrush")
	procSetClassLongPtrW      = modUser32.NewProc("SetClassLongPtrW")
)

// EnableWindowDarkMode enables dark mode titlebar and borders on Windows 10/11.
func EnableWindowDarkMode(hwnd uintptr) {
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	darkMode := int32(1)
	// DWMWA_USE_IMMERSIVE_DARK_MODE = 20 (Windows 11 / Windows 10 20H1+), 19 on older Windows 10
	procDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&darkMode)), 4)
	procDwmSetWindowAttribute.Call(hwnd, 19, uintptr(unsafe.Pointer(&darkMode)), 4)
}

// SetWindowDarkBackground sets a dark background brush on the window class.
func SetWindowDarkBackground(hwnd uintptr) {
	if procCreateSolidBrush.Find() == nil {
		hBrush, _, _ := procCreateSolidBrush.Call(0x00160D09) // RGB(9, 13, 22)
		if hBrush != 0 && procSetClassLongPtrW.Find() == nil {
			procSetClassLongPtrW.Call(hwnd, uintptr(^uint(9)), hBrush) // GCLP_HBRBACKGROUND = -10 = ^uint(9)
		}
	}
}

// CreateHiddenPopupWindow creates an initially hidden, frameless, dark-background Win32 window
// placed off-screen and fully transparent so WebView2 can attach without flashing white on startup.
func CreateHiddenPopupWindow(title string, w, h int32) uintptr {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("TypeFlowPopupWindowClass")
	winTitle, _ := syscall.UTF16PtrFromString(title)

	var hBrush uintptr
	if procCreateSolidBrush.Find() == nil {
		hBrush, _, _ = procCreateSolidBrush.Call(0x000C0A0A) // RGB(10, 10, 12)
	}

	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		LpfnWndProc:   procDefWindowProcW.Addr(),
		HInstance:     hInst,
		HbrBackground: hBrush,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	exStyle := uintptr(WS_EX_TOPMOST | WS_EX_TOOLWINDOW | WS_EX_LAYERED | WS_EX_NOACTIVATE)
	style := uintptr(WS_POPUP | WS_CLIPCHILDREN | WS_CLIPSIBLINGS)
	var offscreenPos int32 = -32000
	offscreen := uintptr(offscreenPos)

	hwnd, _, _ := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(winTitle)),
		style,
		offscreen, offscreen, uintptr(w), uintptr(h),
		0, 0, hInst, 0,
	)
	if hwnd != 0 && procSetLayeredWindowAttributes.Find() == nil {
		procSetLayeredWindowAttributes.Call(hwnd, 0, 0, LWA_ALPHA)
	}
	return hwnd
}

// RevealPopupWindow clears the startup transparency and no-activate flags before showing the popup.
func RevealPopupWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	exStyle := GetWindowLongPtr(hwnd, GWL_EXSTYLE)
	cleaned := exStyle &^ uintptr(WS_EX_LAYERED|WS_EX_NOACTIVATE)
	if cleaned != exStyle {
		SetWindowLongPtr(hwnd, GWL_EXSTYLE, cleaned)
	}
}
