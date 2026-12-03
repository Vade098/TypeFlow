package system

import (
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"typeflow/internal/core"
)

var (
	procSetWindowsHookExW   = modUser32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = modUser32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = modUser32.NewProc("CallNextHookEx")
	procGetMessageW         = modUser32.NewProc("GetMessageW")
	procTranslateMessage    = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW    = modUser32.NewProc("DispatchMessageW")
	procPostThreadMessageW  = modUser32.NewProc("PostThreadMessageW")
	procGetKeyboardState    = modUser32.NewProc("GetKeyboardState")
	procToUnicodeEx         = modUser32.NewProc("ToUnicodeEx")
	procGetCurrentThreadId  = modKernel32.NewProc("GetCurrentThreadId")
)

const (
	WH_KEYBOARD_LL = 13
	WH_MOUSE_LL    = 14

	WM_KEYDOWN    = 0x0100
	WM_KEYUP      = 0x0101
	WM_SYSKEYDOWN = 0x0104
	WM_SYSKEYUP   = 0x0105

	WM_LBUTTONDOWN = 0x0201
	WM_RBUTTONDOWN = 0x0204
	WM_MBUTTONDOWN = 0x0207
	WM_XBUTTONDOWN = 0x020B

	WM_QUIT = 0x0012

	LLKHF_EXTENDED = 0x0001
	LLKHF_INJECTED = 0x0010
	LLKHF_ALTDOWN  = 0x0020
	LLKHF_UP       = 0x0080
)

// KBDLLHOOKSTRUCT represents the low-level keyboard hook structure.
type KBDLLHOOKSTRUCT struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

// MSLLHOOKSTRUCT represents the low-level mouse hook structure.
type MSLLHOOKSTRUCT struct {
	Pt          [2]int32
	MouseData   uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

// MSG represents a Windows message structure.
type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      [2]int32
}

// Navigation keys that invalidate the typing buffer.
var navigationVKs = map[uint32]bool{
	VK_LEFT:   true,
	VK_RIGHT:  true,
	VK_UP:     true,
	VK_DOWN:   true,
	VK_HOME:   true,
	VK_END:    true,
	VK_PRIOR:  true,
	VK_NEXT:   true,
	VK_DELETE: true,
	VK_ESCAPE: true,
}

// TriggerCache stores precomputed triggers for O(1) lock-free lookup.
type TriggerCache struct {
	Triggers map[string]*core.Template
	Lengths  []int // Sorted descending
}

// HookEventKind specifies the type of event dispatched by the hook.
type HookEventKind int

const (
	HookEventHotkey HookEventKind = iota
	HookEventTrigger
)

// HookEvent carries payload from hook callback to dispatcher.
type HookEvent struct {
	Kind            HookEventKind
	Hotkey          string
	Template        *core.Template
	BackspacesCount int
}

// HotkeyBinding represents a parsed global hotkey combination.
type HotkeyBinding struct {
	Ctrl  bool
	Alt   bool
	Shift bool
	Win   bool
	VK    uint32
}

type hotkeyConfig struct {
	Search  HotkeyBinding
	Capture HotkeyBinding
	Folders HotkeyBinding
}

// ParseHotkey parses a hotkey string like "Alt+Space" or "Ctrl+Alt+S".
func ParseHotkey(spec string) (HotkeyBinding, bool) {
	var b HotkeyBinding
	parts := strings.Split(spec, "+")
	for _, raw := range parts {
		p := strings.TrimSpace(strings.ToUpper(raw))
		if p == "" {
			continue
		}
		switch p {
		case "CTRL", "CONTROL":
			b.Ctrl = true
		case "ALT", "MENU":
			b.Alt = true
		case "SHIFT":
			b.Shift = true
		case "WIN", "META", "SUPER":
			b.Win = true
		case "SPACE":
			b.VK = VK_SPACE
		case "TAB":
			b.VK = VK_TAB
		case "ENTER", "RETURN":
			b.VK = VK_RETURN
		case "ESC", "ESCAPE":
			b.VK = VK_ESCAPE
		default:
			if len(p) == 1 {
				ch := p[0]
				if (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
					b.VK = uint32(ch)
				}
			} else if strings.HasPrefix(p, "F") && len(p) <= 3 {
				// F1..F12 (VK_F1 = 0x70)
				n := 0
				for i := 1; i < len(p); i++ {
					if p[i] >= '0' && p[i] <= '9' {
						n = n*10 + int(p[i]-'0')
					} else {
						n = 0
						break
					}
				}
				if n >= 1 && n <= 12 {
					b.VK = uint32(0x70 + n - 1)
				}
			}
		}
	}
	return b, b.VK != 0
}

func (b HotkeyBinding) matches(ctrl, alt, shift, win bool, vk uint32) bool {
	return b.VK != 0 && b.VK == vk &&
		b.Ctrl == ctrl && b.Alt == alt && b.Shift == shift && b.Win == win
}

// KeyboardHook captures keystrokes, tracks active triggers, and handles hotkeys.
type KeyboardHook struct {
	GetActiveTemplates func() []core.Template
	OnTriggerMatched   func(t *core.Template, backspacesCount int)
	OnHotkey           func(name string)

	InstantMode   bool
	Delimiters    map[rune]bool
	MaxBufferLen  int

	buffer        []rune
	bufferMu      sync.Mutex
	lastFgWindow  uintptr

	cache         atomic.Pointer[TriggerCache]
	hotkeys       atomic.Pointer[hotkeyConfig]
	eventChan     chan HookEvent
	stopDispatch  chan struct{}
	dispatchDone  chan struct{}

	hKbHook       uintptr
	hMouseHook    uintptr
	threadID      uint32
	readyChan     chan struct{}
	stopLoop      chan struct{}
	loopDone      chan struct{}

	isRunning     atomic.Bool
	kbCallback    uintptr
	mouseCallback uintptr
}

// Global hook reference for callback routing
var (
	activeHookMu sync.RWMutex
	activeHook   *KeyboardHook
)

// NewKeyboardHook creates a new KeyboardHook instance.
func NewKeyboardHook(
	getActiveTemplates func() []core.Template,
	onTriggerMatched func(t *core.Template, backspacesCount int),
	onHotkey func(name string),
	instantMode bool,
	delimiters ...string,
) *KeyboardHook {
	delims := map[rune]bool{
		' ':  true,
		'\t': true,
		'\n': true,
	}
	if len(delimiters) > 0 {
		delims = make(map[rune]bool)
		for _, d := range delimiters {
			for _, r := range d {
				delims[r] = true
			}
		}
	}

	h := &KeyboardHook{
		GetActiveTemplates: getActiveTemplates,
		OnTriggerMatched:   onTriggerMatched,
		OnHotkey:           onHotkey,
		InstantMode:        instantMode,
		Delimiters:         delims,
		MaxBufferLen:       100,
		eventChan:          make(chan HookEvent, 128),
		stopDispatch:       make(chan struct{}),
		dispatchDone:       make(chan struct{}),
		stopLoop:           make(chan struct{}),
		loopDone:           make(chan struct{}),
	}

	h.cache.Store(&TriggerCache{
		Triggers: make(map[string]*core.Template),
		Lengths:  nil,
	})
	h.SetHotkeys("Alt+Space", "Ctrl+Alt+S", "Ctrl+Alt+F")

	// Start event dispatcher goroutine
	go h.runDispatcher()

	return h
}

// SetHotkeys updates the global hotkey bindings used by the keyboard hook.
func (h *KeyboardHook) SetHotkeys(searchSpec, captureSpec, foldersSpec string) {
	search, ok := ParseHotkey(searchSpec)
	if !ok {
		search, _ = ParseHotkey("Alt+Space")
	}
	capture, ok := ParseHotkey(captureSpec)
	if !ok {
		capture, _ = ParseHotkey("Ctrl+Alt+S")
	}
	folders, ok := ParseHotkey(foldersSpec)
	if !ok {
		folders, _ = ParseHotkey("Ctrl+Alt+F")
	}
	h.hotkeys.Store(&hotkeyConfig{
		Search:  search,
		Capture: capture,
		Folders: folders,
	})
}

// SetActiveTemplates updates the precompiled trigger cache for fast O(1) matching.
func (h *KeyboardHook) SetActiveTemplates(templates []core.Template) {
	newCache := &TriggerCache{
		Triggers: make(map[string]*core.Template),
	}
	lengthsMap := make(map[int]bool)

	for i := range templates {
		t := templates[i]
		clean := strings.TrimSpace(t.Trigger)
		if clean == "" {
			continue
		}

		tplCopy := t
		variants := GetTriggerVariants(clean)
		for _, v := range variants {
			vLower := strings.ToLower(v)
			newCache.Triggers[vLower] = &tplCopy
			rLen := utf8.RuneCountInString(vLower)
			if rLen > 0 {
				lengthsMap[rLen] = true
			}
		}
	}

	lengths := make([]int, 0, len(lengthsMap))
	for l := range lengthsMap {
		lengths = append(lengths, l)
	}
	sort.Slice(lengths, func(i, j int) bool {
		return lengths[i] > lengths[j]
	})
	newCache.Lengths = lengths

	h.cache.Store(newCache)
}

// GetBuffer returns the current typing buffer as a string.
func (h *KeyboardHook) GetBuffer() string {
	h.bufferMu.Lock()
	defer h.bufferMu.Unlock()
	return string(h.buffer)
}

func (h *KeyboardHook) getBufferRunes() []rune {
	h.bufferMu.Lock()
	defer h.bufferMu.Unlock()
	runes := make([]rune, len(h.buffer))
	copy(runes, h.buffer)
	return runes
}

// ClearBuffer clears the current typing buffer.
func (h *KeyboardHook) ClearBuffer() {
	h.bufferMu.Lock()
	defer h.bufferMu.Unlock()
	h.buffer = h.buffer[:0]
}

// PopBuffer removes the last rune from the buffer.
func (h *KeyboardHook) PopBuffer() {
	h.bufferMu.Lock()
	defer h.bufferMu.Unlock()
	if len(h.buffer) > 0 {
		h.buffer = h.buffer[:len(h.buffer)-1]
	}
}

// AppendToBuffer appends a rune to the typing buffer.
func (h *KeyboardHook) AppendToBuffer(r rune) {
	h.bufferMu.Lock()
	defer h.bufferMu.Unlock()
	h.buffer = append(h.buffer, r)
	if len(h.buffer) > h.MaxBufferLen {
		h.buffer = h.buffer[len(h.buffer)-h.MaxBufferLen:]
	}
}

// TriggerHotkey manually dispatches a hotkey event (useful for tests and programmatic triggers).
func (h *KeyboardHook) TriggerHotkey(name string) {
	select {
	case h.eventChan <- HookEvent{Kind: HookEventHotkey, Hotkey: name}:
	default:
	}
}

func isTriggerKeyMatch(key string, r rune) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	switch k {
	case "space":
		return r == ' '
	case "tab":
		return r == '\t'
	case "enter":
		return r == '\n' || r == '\r'
	default:
		runes := []rune(k)
		if len(runes) == 1 {
			return runes[0] == unicode.ToLower(r) || runes[0] == r
		}
		return false
	}
}

// CheckTriggers checks if the current buffer ends with an active trigger.
func (h *KeyboardHook) CheckTriggers(lastRune rune) {
	h.checkTriggers(lastRune, false)
}

func (h *KeyboardHook) checkTriggers(lastRune rune, suppressTriggerKey bool) bool {
	cache := h.cache.Load()
	if cache == nil || len(cache.Triggers) == 0 {
		if h.GetActiveTemplates != nil {
			h.SetActiveTemplates(h.GetActiveTemplates())
			cache = h.cache.Load()
		}
	}
	if cache == nil || len(cache.Triggers) == 0 {
		return false
	}

	buf := h.getBufferRunes()
	if len(buf) == 0 {
		return false
	}

	// 1. Delimiter / Specific TriggerKey mode
	for _, length := range cache.Lengths {
		if len(buf) >= length+1 {
			candidate := string(buf[len(buf)-1-length : len(buf)-1])
			candidateLower := strings.ToLower(candidate)
			if tpl, ok := cache.Triggers[candidateLower]; ok {
				tKey := strings.ToLower(strings.TrimSpace(tpl.TriggerKey))
				matched := false
				isCustomOrNavKey := false
				if tKey == "" || tKey == "default" {
					// Default trigger key is Space only (no longer triggers on Tab/Enter automatically)
					if lastRune == ' ' {
						matched = true
					}
				} else if tKey != "instant" {
					if isTriggerKeyMatch(tKey, lastRune) {
						matched = true
						isCustomOrNavKey = true
					}
				}
				if matched {
					h.ClearBuffer()
					bsCount := length + 1
					shouldSuppress := suppressTriggerKey && isCustomOrNavKey
					if shouldSuppress {
						bsCount = length
					}
					select {
					case h.eventChan <- HookEvent{
						Kind:            HookEventTrigger,
						Template:        tpl,
						BackspacesCount: bsCount,
					}:
					default:
					}
					return shouldSuppress
				}
			}
		}
	}

	// 2. Instant mode (erases length)
	for _, length := range cache.Lengths {
		if len(buf) >= length {
			candidate := string(buf[len(buf)-length:])
			candidateLower := strings.ToLower(candidate)
			if tpl, ok := cache.Triggers[candidateLower]; ok {
				tKey := strings.ToLower(strings.TrimSpace(tpl.TriggerKey))
				matched := false
				if tKey == "instant" {
					matched = true
				} else if (tKey == "" || tKey == "default") && h.InstantMode {
					matched = true
				}
				if matched {
					h.ClearBuffer()
					select {
					case h.eventChan <- HookEvent{
						Kind:            HookEventTrigger,
						Template:        tpl,
						BackspacesCount: length,
					}:
					default:
					}
					return false
				}
			}
		}
	}
	return false
}

func (h *KeyboardHook) runDispatcher() {
	defer close(h.dispatchDone)
	for {
		select {
		case <-h.stopDispatch:
			return
		case ev := <-h.eventChan:
			switch ev.Kind {
			case HookEventHotkey:
				if h.OnHotkey != nil {
					h.OnHotkey(ev.Hotkey)
				}
			case HookEventTrigger:
				if h.OnTriggerMatched != nil {
					h.OnTriggerMatched(ev.Template, ev.BackspacesCount)
				}
			}
		}
	}
}

// IsRunning returns whether the hook is actively running.
func (h *KeyboardHook) IsRunning() bool {
	return h.isRunning.Load()
}

// Start registers the global hooks and starts the message loop on a dedicated OS thread.
func (h *KeyboardHook) Start() {
	if h.isRunning.Swap(true) {
		return
	}

	activeHookMu.Lock()
	activeHook = h
	activeHookMu.Unlock()

	h.readyChan = make(chan struct{})
	h.stopLoop = make(chan struct{})
	h.loopDone = make(chan struct{})

	go h.runHookLoop()
	<-h.readyChan
}

// Stop unhooks the hooks and terminates the message loop.
func (h *KeyboardHook) Stop() {
	if !h.isRunning.Swap(false) {
		return
	}

	if h.threadID != 0 {
		procPostThreadMessageW.Call(uintptr(h.threadID), WM_QUIT, 0, 0)
	}

	close(h.stopLoop)
	<-h.loopDone

	activeHookMu.Lock()
	if activeHook == h {
		activeHook = nil
	}
	activeHookMu.Unlock()
}

func (h *KeyboardHook) runHookLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(h.loopDone)

	tid, _, _ := procGetCurrentThreadId.Call()
	h.threadID = uint32(tid)

	kbCb := syscall.NewCallback(lowLevelKeyboardProc)
	mouseCb := syscall.NewCallback(lowLevelMouseProc)
	h.kbCallback = kbCb
	h.mouseCallback = mouseCb

	hKb, _, _ := procSetWindowsHookExW.Call(WH_KEYBOARD_LL, kbCb, 0, 0)
	hMouse, _, _ := procSetWindowsHookExW.Call(WH_MOUSE_LL, mouseCb, 0, 0)
	h.hKbHook = hKb
	h.hMouseHook = hMouse

	close(h.readyChan)

	var msg MSG
	for {
		res, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(res) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	if h.hKbHook != 0 {
		procUnhookWindowsHookEx.Call(h.hKbHook)
		h.hKbHook = 0
	}
	if h.hMouseHook != 0 {
		procUnhookWindowsHookEx.Call(h.hMouseHook)
		h.hMouseHook = 0
	}
}

func lowLevelMouseProc(nCode uintptr, wParam uintptr, lParam uintptr) uintptr {
	if int32(nCode) >= 0 {
		switch wParam {
		case WM_LBUTTONDOWN, WM_RBUTTONDOWN, WM_MBUTTONDOWN, WM_XBUTTONDOWN:
			activeHookMu.RLock()
			h := activeHook
			activeHookMu.RUnlock()
			if h != nil {
				h.ClearBuffer()
			}
		}
	}

	activeHookMu.RLock()
	h := activeHook
	activeHookMu.RUnlock()
	var hHook uintptr
	if h != nil {
		hHook = h.hMouseHook
	}
	res, _, _ := procCallNextHookEx.Call(hHook, nCode, wParam, lParam)
	return res
}

func lowLevelKeyboardProc(nCode uintptr, wParam uintptr, lParam uintptr) uintptr {
	if int32(nCode) < 0 {
		activeHookMu.RLock()
		h := activeHook
		activeHookMu.RUnlock()
		var hHook uintptr
		if h != nil {
			hHook = h.hKbHook
		}
		res, _, _ := procCallNextHookEx.Call(hHook, nCode, wParam, lParam)
		return res
	}

	kb := (*KBDLLHOOKSTRUCT)(unsafe.Pointer(lParam))

	// Ignore injected keys to prevent feedback loops with SendInput / keybd_event
	if (kb.Flags&LLKHF_INJECTED != 0) || (kb.DwExtraInfo == TYPEFLOW_EXTRA_INFO) {
		activeHookMu.RLock()
		h := activeHook
		activeHookMu.RUnlock()
		var hHook uintptr
		if h != nil {
			hHook = h.hKbHook
		}
		res, _, _ := procCallNextHookEx.Call(hHook, nCode, wParam, lParam)
		return res
	}

	activeHookMu.RLock()
	h := activeHook
	activeHookMu.RUnlock()
	if h == nil {
		res, _, _ := procCallNextHookEx.Call(0, nCode, wParam, lParam)
		return res
	}

	// Detect active window focus change (ignore transient 0 windows)
	fg := GetForegroundWindow()
	if fg != 0 && h.lastFgWindow != 0 && fg != h.lastFgWindow {
		h.ClearBuffer()
	}
	if fg != 0 {
		h.lastFgWindow = fg
	}

	isKeyDown := wParam == WM_KEYDOWN || wParam == WM_SYSKEYDOWN
	if !isKeyDown {
		res, _, _ := procCallNextHookEx.Call(h.hKbHook, nCode, wParam, lParam)
		return res
	}

	vk := kb.VkCode

	// Ignore standalone modifier keys without resetting the typing buffer
	if isModifierKey(vk) {
		res, _, _ := procCallNextHookEx.Call(h.hKbHook, nCode, wParam, lParam)
		return res
	}

	// Check modifiers
	ctrlState, _, _ := procGetAsyncKeyState.Call(uintptr(VK_CONTROL))
	ctrlDown := ctrlState&0x8000 != 0

	altState, _, _ := procGetAsyncKeyState.Call(uintptr(VK_MENU))
	altDown := (altState&0x8000 != 0) || (kb.Flags&LLKHF_ALTDOWN != 0)

	shiftState, _, _ := procGetAsyncKeyState.Call(uintptr(VK_SHIFT))
	shiftDown := shiftState&0x8000 != 0

	lwinState, _, _ := procGetAsyncKeyState.Call(uintptr(VK_LWIN))
	rwinState, _, _ := procGetAsyncKeyState.Call(uintptr(VK_RWIN))
	winDown := (lwinState&0x8000 != 0) || (rwinState&0x8000 != 0)

	// ----------------------------------------------------
	// Global Hotkeys
	// ----------------------------------------------------
	if hk := h.hotkeys.Load(); hk != nil {
		if hk.Search.matches(ctrlDown, altDown, shiftDown, winDown, vk) {
			h.ClearBuffer()
			h.TriggerHotkey("search")
			return 1
		}
		if hk.Capture.matches(ctrlDown, altDown, shiftDown, winDown, vk) {
			h.ClearBuffer()
			h.TriggerHotkey("capture")
			return 1
		}
		if hk.Folders.matches(ctrlDown, altDown, shiftDown, winDown, vk) {
			h.ClearBuffer()
			h.TriggerHotkey("toggle_folders")
			return 1
		}
	}

	// If Ctrl or Alt or Win is held (other than hotkeys), clear buffer for copy/paste/cut/select-all
	if ctrlDown || (altDown && !(ctrlDown && altDown)) || winDown {
		if vk == VK_C || vk == VK_V || vk == VK_X || vk == VK_A || vk == VK_Z {
			h.ClearBuffer()
		}
		res, _, _ := procCallNextHookEx.Call(h.hKbHook, nCode, wParam, lParam)
		return res
	}

	// ----------------------------------------------------
	// Typing Buffer & Trigger Handling
	// ----------------------------------------------------
	// Backspace
	if vk == VK_BACK {
		h.PopBuffer()
		res, _, _ := procCallNextHookEx.Call(h.hKbHook, nCode, wParam, lParam)
		return res
	}

	// Navigation keys
	if navigationVKs[vk] {
		h.ClearBuffer()
		res, _, _ := procCallNextHookEx.Call(h.hKbHook, nCode, wParam, lParam)
		return res
	}

	// Character translation
	r, ok := vkToRune(vk, kb.ScanCode, fg)
	if ok {
		h.AppendToBuffer(r)
		if h.checkTriggers(r, true) {
			return 1
		}
	}

	res, _, _ := procCallNextHookEx.Call(h.hKbHook, nCode, wParam, lParam)
	return res
}

func isModifierKey(vk uint32) bool {
	switch vk {
	case VK_SHIFT, VK_LSHIFT, VK_RSHIFT,
		VK_CONTROL, VK_LCONTROL, VK_RCONTROL,
		VK_MENU, VK_LMENU, VK_RMENU,
		VK_LWIN, VK_RWIN,
		VK_CAPITAL:
		return true
	default:
		return false
	}
}

func vkToRune(vk uint32, scanCode uint32, hwnd uintptr) (rune, bool) {
	if vk == VK_SPACE {
		return ' ', true
	}
	if vk == VK_TAB {
		return '\t', true
	}
	if vk == VK_RETURN {
		return '\n', true
	}

	tid, _ := GetWindowThreadProcessID(hwnd)
	var hkl uintptr
	if tid != 0 {
		hkl, _, _ = procGetKeyboardLayout.Call(uintptr(tid))
	}
	if hkl == 0 {
		hkl, _, _ = procGetKeyboardLayout.Call(0)
	}

	langID := uint16(hkl & 0xFFFF)
	isRussian := langID == 0x0419

	// Build keyState manually from asynchronous key states (do not rely on GetKeyboardState in hook thread)
	var keyState [256]byte
	sState, _, _ := procGetAsyncKeyState.Call(uintptr(VK_SHIFT))
	lsState, _, _ := procGetAsyncKeyState.Call(uintptr(VK_LSHIFT))
	rsState, _, _ := procGetAsyncKeyState.Call(uintptr(VK_RSHIFT))
	isShift := (sState&0x8000 != 0) || (lsState&0x8000 != 0) || (rsState&0x8000 != 0)
	if isShift {
		keyState[VK_SHIFT] = 0x80
	}
	capsState, _, _ := procGetKeyState.Call(uintptr(VK_CAPITAL))
	if capsState&0x0001 != 0 {
		keyState[VK_CAPITAL] = 0x01
	}

	// Explicit deterministic handling for period and punctuation across RU / EN layouts:
	// VK_OEM_2 (0xBF, "/?" key on US): in RU layout it types '.' (unshifted) or ',' (shifted)
	// VK_OEM_PERIOD (0xBE, ".>" key on US): in RU layout it types 'ю' (unshifted) or 'Ю' (shifted), in EN it's '.'
	// VK_DECIMAL (0x6E, Numpad dot): '.'
	switch vk {
	case VK_OEM_2: // 0xBF
		if isRussian {
			if isShift {
				return ',', true
			}
			return '.', true
		} else {
			if isShift {
				return '?', true
			}
			return '/', true
		}
	case VK_OEM_PERIOD: // 0xBE
		if isRussian {
			if isShift {
				return 'Ю', true
			}
			return 'ю', true
		} else {
			if isShift {
				return '>', true
			}
			return '.', true
		}
	case VK_DECIMAL: // 0x6E
		return '.', true
	}

	var buf [8]uint16
	// Call ToUnicodeEx with wFlags = 4 (0x0004) to avoid altering dead keys / keyboard buffer
	res, _, _ := procToUnicodeEx.Call(
		uintptr(vk),
		uintptr(scanCode),
		uintptr(unsafe.Pointer(&keyState[0])),
		uintptr(unsafe.Pointer(&buf[0])),
		8,
		4,
		hkl,
	)

	// Fallback to wFlags = 0 if wFlags = 4 returned nothing
	if int32(res) <= 0 || buf[0] == 0 {
		res, _, _ = procToUnicodeEx.Call(
			uintptr(vk),
			uintptr(scanCode),
			uintptr(unsafe.Pointer(&keyState[0])),
			uintptr(unsafe.Pointer(&buf[0])),
			8,
			0,
			hkl,
		)
	}

	if int32(res) > 0 && buf[0] != 0 {
		return rune(buf[0]), true
	}
	return 0, false
}
