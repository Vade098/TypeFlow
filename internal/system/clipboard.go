package system

import (
	"sync"
	"syscall"
	"time"
	"unsafe"

	"typeflow/internal/core"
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
	procRegisterClipboardFormatW   = modUser32.NewProc("RegisterClipboardFormatW")

	procGlobalAlloc  = modKernel32.NewProc("GlobalAlloc")
	procGlobalLock   = modKernel32.NewProc("GlobalLock")
	procGlobalUnlock = modKernel32.NewProc("GlobalUnlock")
	procGlobalFree   = modKernel32.NewProc("GlobalFree")
	procGlobalSize   = modKernel32.NewProc("GlobalSize")

	cfHTMLFormat uintptr
	cfRTFFormat  uintptr
	cfOnce       sync.Once
)

func getRichClipboardFormats() (htmlFmt, rtfFmt uintptr) {
	cfOnce.Do(func() {
		if p, err := syscall.UTF16PtrFromString("HTML Format"); err == nil {
			ret, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(p)))
			cfHTMLFormat = ret
		}
		if p, err := syscall.UTF16PtrFromString("Rich Text Format"); err == nil {
			ret, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(p)))
			cfRTFFormat = ret
		}
	})
	return cfHTMLFormat, cfRTFFormat
}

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

// SetFormattedOrPlainText writes plain Unicode text and, if formatting tags are present,
// also writes CF_HTML and CF_RTF to the Windows clipboard.
func (cm *ClipboardManager) SetFormattedOrPlainText(text string) bool {
	if core.HasRichFormatting(text) {
		return cm.SetRichText(
			core.StripRichFormatting(text),
			core.RichTextToCFHTML(text),
			core.RichTextToRTF(text),
		)
	}
	return cm.SetText(text)
}

func allocClipboardBytes(data []byte) uintptr {
	hMem, _, _ := procGlobalAlloc.Call(GMEM_MOVEABLE, uintptr(len(data)))
	if hMem == 0 {
		return 0
	}
	pMem, _, _ := procGlobalLock.Call(hMem)
	if pMem == 0 {
		procGlobalFree.Call(hMem)
		return 0
	}
	dst := unsafe.Slice((*byte)(unsafe.Pointer(pMem)), len(data))
	copy(dst, data)
	procGlobalUnlock.Call(hMem)
	return hMem
}

// SetRichText sets Unicode plain text, CF_HTML, and CF_RTF simultaneously on the Windows clipboard
// so target apps (RIS/РРИС, Word, browsers, plain editors) each pick their best supported format.
func (cm *ClipboardManager) SetRichText(plain, cfHTML, rtf string) bool {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	utf16Slice, err := syscall.UTF16FromString(plain)
	if err != nil {
		return false
	}

	byteLen := uintptr(len(utf16Slice) * 2)
	hPlain, _, _ := procGlobalAlloc.Call(GMEM_MOVEABLE, byteLen)
	if hPlain == 0 {
		return false
	}
	pPlain, _, _ := procGlobalLock.Call(hPlain)
	if pPlain == 0 {
		procGlobalFree.Call(hPlain)
		return false
	}
	dstPlain := (*[1 << 28]uint16)(unsafe.Pointer(pPlain))
	copy(dstPlain[:len(utf16Slice)], utf16Slice)
	procGlobalUnlock.Call(hPlain)

	htmlFmt, rtfFmt := getRichClipboardFormats()

	if !cm.openClipboard() {
		procGlobalFree.Call(hPlain)
		return false
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()
	if ret, _, _ := procSetClipboardData.Call(CF_UNICODETEXT, hPlain); ret == 0 {
		procGlobalFree.Call(hPlain)
		return false
	}

	if htmlFmt != 0 && cfHTML != "" {
		htmlBytes := append([]byte(cfHTML), 0)
		if hHTML := allocClipboardBytes(htmlBytes); hHTML != 0 {
			if ret, _, _ := procSetClipboardData.Call(htmlFmt, hHTML); ret == 0 {
				procGlobalFree.Call(hHTML)
			}
		}
	}

	if rtfFmt != 0 && rtf != "" {
		rtfBytes := append([]byte(rtf), 0)
		if hRTF := allocClipboardBytes(rtfBytes); hRTF != 0 {
			if ret, _, _ := procSetClipboardData.Call(rtfFmt, hRTF); ret == 0 {
				procGlobalFree.Call(hRTF)
			}
		}
	}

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

	plainText := text
	if core.HasRichFormatting(text) {
		plainText = core.StripRichFormatting(text)
		cfHTML := core.RichTextToCFHTML(text)
		rtf := core.RichTextToRTF(text)
		if !cm.SetRichText(plainText, cfHTML, rtf) {
			return false
		}
	} else {
		if !cm.SetText(plainText) {
			return false
		}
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
		if !hasCur || curText != plainText {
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
