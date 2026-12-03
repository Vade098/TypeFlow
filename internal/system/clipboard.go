package system

import (
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	procOpenClipboard              = modUser32.NewProc("OpenClipboard")
	procCloseClipboard             = modUser32.NewProc("CloseClipboard")
	procEmptyClipboard             = modUser32.NewProc("EmptyClipboard")
	procGetClipboardData           = modUser32.NewProc("GetClipboardData")
	procSetClipboardData           = modUser32.NewProc("SetClipboardData")
	procIsClipboardFormatAvailable = modUser32.NewProc("IsClipboardFormatAvailable")
	procCountClipboardFormats      = modUser32.NewProc("CountClipboardFormats")
	procEnumClipboardFormats       = modUser32.NewProc("EnumClipboardFormats")

	procGlobalAlloc  = modKernel32.NewProc("GlobalAlloc")
	procGlobalLock   = modKernel32.NewProc("GlobalLock")
	procGlobalUnlock = modKernel32.NewProc("GlobalUnlock")
	procGlobalFree   = modKernel32.NewProc("GlobalFree")
	procGlobalSize   = modKernel32.NewProc("GlobalSize")
)

const (
	CF_UNICODETEXT = 13
	GMEM_MOVEABLE  = 0x0002
)

// ClipboardManager provides thread-safe access to the Windows clipboard
// with support for reading, writing, pasting, and content restoration.
type ClipboardManager struct {
	DefaultRestoreDelayMs int
	DefaultPasteDelayMs   int
	MaxOpenAttempts       int
	RetryDelayMs          int
	mu                    sync.Mutex
}

// NewClipboardManager creates a new instance of ClipboardManager with sensible defaults.
func NewClipboardManager() *ClipboardManager {
	return &ClipboardManager{
		DefaultRestoreDelayMs: 80,
		DefaultPasteDelayMs:   15,
		MaxOpenAttempts:       10,
		RetryDelayMs:          10,
	}
}

func (cm *ClipboardManager) openClipboard() bool {
	for i := 0; i < cm.MaxOpenAttempts; i++ {
		ret, _, _ := procOpenClipboard.Call(0)
		if ret != 0 {
			return true
		}
		time.Sleep(time.Duration(cm.RetryDelayMs) * time.Millisecond)
	}
	return false
}

// GetText reads Unicode text from the clipboard.
// Returns the string and true on success, or ("", false) if empty or unavailable.
func (cm *ClipboardManager) GetText() (string, bool) {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if !cm.openClipboard() {
		return "", false
	}
	defer procCloseClipboard.Call()

	avail, _, _ := procIsClipboardFormatAvailable.Call(CF_UNICODETEXT)
	if avail == 0 {
		return "", false
	}

	hData, _, _ := procGetClipboardData.Call(CF_UNICODETEXT)
	if hData == 0 {
		return "", false
	}

	pData, _, _ := procGlobalLock.Call(hData)
	if pData == 0 {
		return "", false
	}
	defer procGlobalUnlock.Call(hData)

	p := (*[1 << 28]uint16)(unsafe.Pointer(pData))
	var length int
	for length = 0; p[length] != 0; length++ {
	}

	return syscall.UTF16ToString(p[:length]), true
}

// SetText sets Unicode text on the clipboard.
func (cm *ClipboardManager) SetText(text string) bool {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	utf16Slice, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}

	byteLen := uintptr(len(utf16Slice) * 2)
	hMem, _, _ := procGlobalAlloc.Call(GMEM_MOVEABLE, byteLen)
	if hMem == 0 {
		return false
	}

	pMem, _, _ := procGlobalLock.Call(hMem)
	if pMem == 0 {
		procGlobalFree.Call(hMem)
		return false
	}

	dst := (*[1 << 28]uint16)(unsafe.Pointer(pMem))
	copy(dst[:len(utf16Slice)], utf16Slice)
	procGlobalUnlock.Call(hMem)

	if !cm.openClipboard() {
		procGlobalFree.Call(hMem)
		return false
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()
	ret, _, _ := procSetClipboardData.Call(CF_UNICODETEXT, hMem)
	if ret == 0 {
		procGlobalFree.Call(hMem)
		return false
	}

	// Ownership transferred to Windows clipboard
	return true
}

// Clear empties the clipboard.
func (cm *ClipboardManager) Clear() bool {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if !cm.openClipboard() {
		return false
	}
	defer procCloseClipboard.Call()

	ret, _, _ := procEmptyClipboard.Call()
	return ret != 0
}

type clipboardFormatEntry struct {
	format uintptr
	data   []byte
}

func isNonHGlobalFormat(format uintptr) bool {
	switch format {
	case 2, // CF_BITMAP
		3,      // CF_METAFILEPICT
		9,      // CF_PALETTE
		14,     // CF_ENHMETAFILE
		0x0080, // CF_OWNERDISPLAY
		0x0082, // CF_DSPBITMAP
		0x0083, // CF_DSPMETAFILEPICT
		0x008E: // CF_DSPENHMETAFILE
		return true
	}
	return false
}

func (cm *ClipboardManager) snapshotClipboard() (entries []clipboardFormatEntry, hadAny bool) {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if !cm.openClipboard() {
		return nil, false
	}
	defer procCloseClipboard.Call()

	count, _, _ := procCountClipboardFormats.Call()
	if count == 0 {
		return nil, false
	}
	hadAny = true

	var format uintptr
	for {
		next, _, _ := procEnumClipboardFormats.Call(format)
		if next == 0 {
			break
		}
		format = next
		if isNonHGlobalFormat(format) {
			continue
		}
		hData, _, _ := procGetClipboardData.Call(format)
		if hData == 0 {
			continue
		}
		size, _, _ := procGlobalSize.Call(hData)
		if size == 0 || size > 32*1024*1024 { // cap at 32MB per format for safety
			continue
		}
		pData, _, _ := procGlobalLock.Call(hData)
		if pData == 0 {
			continue
		}
		src := unsafe.Slice((*byte)(unsafe.Pointer(pData)), int(size))
		buf := make([]byte, len(src))
		copy(buf, src)
		procGlobalUnlock.Call(hData)
		entries = append(entries, clipboardFormatEntry{format: format, data: buf})
	}
	return entries, hadAny
}

func (cm *ClipboardManager) restoreSnapshot(entries []clipboardFormatEntry) bool {
	if len(entries) == 0 {
		return false
	}
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if !cm.openClipboard() {
		return false
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()
	restored := false
	for _, entry := range entries {
		if len(entry.data) == 0 {
			continue
		}
		hMem, _, _ := procGlobalAlloc.Call(GMEM_MOVEABLE, uintptr(len(entry.data)))
		if hMem == 0 {
			continue
		}
		pMem, _, _ := procGlobalLock.Call(hMem)
		if pMem == 0 {
			procGlobalFree.Call(hMem)
			continue
		}
		dst := unsafe.Slice((*byte)(unsafe.Pointer(pMem)), len(entry.data))
		copy(dst, entry.data)
		procGlobalUnlock.Call(hMem)

		ret, _, _ := procSetClipboardData.Call(entry.format, hMem)
		if ret == 0 {
			procGlobalFree.Call(hMem)
			continue
		}
		restored = true
	}
	return restored
}

// PasteText sets text to the clipboard, emulates Ctrl+V, and optionally restores the original clipboard content.
func (cm *ClipboardManager) PasteText(text string, restore bool, restoreDelayMs, pasteDelayMs int) bool {
	pDelay := cm.DefaultPasteDelayMs
	if pasteDelayMs > 0 {
		pDelay = pasteDelayMs
	}

	rDelay := cm.DefaultRestoreDelayMs
	if restoreDelayMs > 0 {
		rDelay = restoreDelayMs
	}

	var (
		previousText string
		hasPrevious  bool
		hadAnyFormat bool
		snapshot     []clipboardFormatEntry
	)

	if restore {
		snapshot, hadAnyFormat = cm.snapshotClipboard()
		if len(snapshot) == 0 {
			previousText, hasPrevious = cm.GetText()
		}
	}

	if !cm.SetText(text) {
		return false
	}

	if pDelay > 0 {
		time.Sleep(time.Duration(pDelay) * time.Millisecond)
	}

	SendPaste()

	if restore {
		if rDelay > 0 {
			time.Sleep(time.Duration(rDelay) * time.Millisecond)
		}

		// Only restore/clear if clipboard still contains what this app copied.
		curText, hasCur := cm.GetText()
		if !hasCur || curText != text {
			return true
		}

		if len(snapshot) > 0 {
			if !cm.restoreSnapshot(snapshot) && hasPrevious {
				cm.SetText(previousText)
			}
		} else if hasPrevious {
			cm.SetText(previousText)
		} else if !hadAnyFormat {
			cm.Clear()
		}
	}

	return true
}
