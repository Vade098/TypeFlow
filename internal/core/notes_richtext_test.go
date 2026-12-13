package core

import (
	"encoding/base64"
	"path/filepath"
	"strings"
	"testing"
)

func TestRichTextFormattingHelpers(t *testing.T) {
	input := "Норма: <b>жирный</b>, <i>курсив</i>, <u>подчерк</u>."
	if !HasRichFormatting(input) {
		t.Fatalf("expected HasRichFormatting to be true")
	}
	if HasRichFormatting("Обычный текст") {
		t.Fatalf("expected HasRichFormatting to be false for plain text")
	}

	plain := StripRichFormatting(input)
	if plain != "Норма: жирный, курсив, подчерк." {
		t.Fatalf("unexpected plain text: %q", plain)
	}

	cfHTML := RichTextToCFHTML(input)
	if !strings.Contains(cfHTML, "Version:0.9") || !strings.Contains(cfHTML, "<b>жирный</b>") || !strings.Contains(cfHTML, "<!--StartFragment-->") {
		t.Fatalf("invalid CF_HTML output: %s", cfHTML)
	}

	rtf := RichTextToRTF(input)
	if !strings.HasPrefix(rtf, `{\rtf1`) || !strings.Contains(rtf, `\b `) || !strings.Contains(rtf, `\i `) || !strings.Contains(rtf, `\ul `) {
		t.Fatalf("invalid RTF output: %s", rtf)
	}
}

func TestStorageNotesAndImages(t *testing.T) {
	tmpDir := t.TempDir()
	storage, err := NewStorage(filepath.Join(tmpDir, "data"))
	if err != nil {
		t.Fatalf("NewStorage failed: %v", err)
	}

	// 1x1 PNG bytes
	pngB64 := base64.StdEncoding.EncodeToString([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A})
	imgName, err := storage.SaveNoteImage("sample.png", "data:image/png;base64,"+pngB64)
	if err != nil || !strings.HasSuffix(imgName, ".png") {
		t.Fatalf("SaveNoteImage failed: name=%q err=%v", imgName, err)
	}

	dataURL, err := storage.GetNoteImageDataURL(imgName)
	if err != nil || !strings.HasPrefix(dataURL, "data:image/png;base64,") {
		t.Fatalf("GetNoteImageDataURL failed: %q err=%v", dataURL, err)
	}

	saved, err := storage.SaveNote(Note{
		Title:   "LI-RADS",
		Content: "Критерии очагов печени",
		Tags:    []string{"печень", "кт"},
		Images:  []string{imgName},
	})
	if err != nil || saved.ID == "" {
		t.Fatalf("SaveNote failed: %v", err)
	}

	notes, err := storage.LoadNotes()
	if err != nil || len(notes) != 1 || notes[0].Title != "LI-RADS" || len(notes[0].Tags) != 2 {
		t.Fatalf("LoadNotes mismatch: %+v err=%v", notes, err)
	}

	ok, err := storage.DeleteNote(saved.ID)
	if err != nil || !ok {
		t.Fatalf("DeleteNote failed: ok=%v err=%v", ok, err)
	}
	notesAfter, _ := storage.LoadNotes()
	if len(notesAfter) != 0 {
		t.Fatalf("expected 0 notes after delete, got %d", len(notesAfter))
	}
}
