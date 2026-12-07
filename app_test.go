package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"typeflow/internal/core"
	"typeflow/internal/system"
)

func TestWailsAppBindings(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "typeflow_wails_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	storage, err := core.NewStorage(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	app := &WailsApp{
		storage:   storage,
		systemApp: nil,
	}

	// Initialize systemApp with temp storage
	app.systemApp = app.systemApp // mock
	app = NewWailsApp()
	app.storage = storage // point to isolated temp storage

	// 1. Initial Data & Status
	initData, err := app.GetInitialData()
	if err != nil {
		t.Fatalf("GetInitialData() failed: %v", err)
	}
	if initData["status"] == nil {
		t.Fatal("initData['status'] want non-nil")
	}

	status := app.GetStatus()
	if status["total_templates"] == nil {
		t.Fatal("GetStatus() missing total_templates")
	}

	// 2. Pause & Search
	_ = app.TogglePause()
	if !app.MatchesSearch("бца", "Протокол БЦА") {
		t.Fatal("MatchesSearch('бца', 'Протокол БЦА') want true")
	}
	if !app.MatchesSearch(",wf", "Протокол БЦА") {
		t.Fatal("MatchesSearch cross-layout want true")
	}

	// 3. Folders CRUD
	f1, err := app.SaveFolder(core.Folder{Name: "Кардиология", Enabled: true, SortOrder: 0})
	if err != nil || f1.ID == "" {
		t.Fatalf("SaveFolder failed: %v", err)
	}

	folders, err := app.GetFolders()
	if err != nil || len(folders) == 0 {
		t.Fatalf("GetFolders failed: %v", err)
	}

	renamedF, err := app.RenameFolder(f1.ID, "УЗИ Кардиология")
	if err != nil || renamedF.Name != "УЗИ Кардиология" {
		t.Fatalf("RenameFolder failed: %v", err)
	}

	if _, err := app.ToggleFolder(f1.ID, false); err != nil {
		t.Fatalf("ToggleFolder failed: %v", err)
	}
	if _, err := app.ToggleAllFolders(true); err != nil {
		t.Fatalf("ToggleAllFolders failed: %v", err)
	}

	// 4. Templates CRUD
	bmiPreset := "bmi"
	t1, err := app.SaveTemplate(core.Template{
		Title:    "ЭхоКГ Протокол",
		FolderID: &f1.ID,
		Trigger:  "эхо",
		Blocks: []core.Block{
			{ID: "b1", Type: "text", Content: "Аорта: 32 мм."},
			{ID: "b2", Type: "calc", Preset: &bmiPreset, Precision: 1},
		},
		UpdatedAt: time.Now().Format(time.RFC3339),
	})
	if err != nil || t1.ID == "" {
		t.Fatalf("SaveTemplate failed: %v", err)
	}

	gotTpl, err := app.GetTemplate(t1.ID)
	if err != nil || gotTpl.Title != "ЭхоКГ Протокол" {
		t.Fatalf("GetTemplate failed: %v", err)
	}

	dupTpl, err := app.DuplicateTemplate(t1.ID)
	if err != nil || dupTpl.ID == t1.ID || !strings.Contains(dupTpl.Title, "копия") {
		t.Fatalf("DuplicateTemplate failed: %v", err)
	}

	renamedTpl, err := app.RenameTemplate(dupTpl.ID, "ЭхоКГ Копия")
	if err != nil || renamedTpl.Title != "ЭхоКГ Копия" {
		t.Fatalf("RenameTemplate failed: %v", err)
	}

	f2, _ := app.SaveFolder(core.Folder{Name: "Архив", Enabled: true})
	movedTpl, err := app.MoveTemplate(dupTpl.ID, f2.ID)
	if err != nil || movedTpl.FolderID == nil || *movedTpl.FolderID != f2.ID {
		t.Fatalf("MoveTemplate failed: %v", err)
	}

	// 5. Render Preview & Calculator
	blocksJSON := []any{
		map[string]any{"id": "b1", "type": "text", "content": "Фракция выброса: "},
		map[string]any{"id": "b2", "type": "input", "default": "65%"},
	}
	rendered, err := app.RenderTemplatePreview(blocksJSON, map[string]any{"b2": "68%"})
	if err != nil || !strings.Contains(rendered, "68%") {
		t.Fatalf("RenderTemplatePreview failed: %v, got %q", err, rendered)
	}

	calcRes := app.CalculateField("bmi", map[string]any{"weight": 70, "height": 175}, 1)
	if calcRes["formatted"] != "22.9" {
		t.Fatalf("CalculateField bmi want 22.9, got %v", calcRes["formatted"])
	}

	// 6. Settings & Stats
	settings, err := app.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings failed: %v", err)
	}
	settings.Theme = "dark"
	settings.InstantMode = true
	if _, err := app.SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}

	stats, err := app.GetStats()
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}
	if _, err := app.ResetStats(); err != nil {
		t.Fatalf("ResetStats failed: %v", err)
	}
	_ = stats

	// 7. Export & Import
	exportedJSON, err := app.ExportData()
	if err != nil || len(exportedJSON) == 0 {
		t.Fatalf("ExportData failed: %v", err)
	}

	if ok, err := app.ImportData(exportedJSON); !ok || err != nil {
		t.Fatalf("ImportData failed: ok=%v, err=%v", ok, err)
	}

	// 8. PhraseExpress import
	peTpl, err := app.ImportPhraseExpressData("Диагноз: {#input -prompt Жалобы}", "Терапия", "тер", f1.ID)
	if err != nil || peTpl == nil {
		t.Fatalf("ImportPhraseExpressData failed: %v", err)
	}

	// 9. Clipboard operations
	if !app.CopyToClipboard("Wails Stage 3 Test") {
		t.Fatal("CopyToClipboard failed")
	}

	// 10. Trigger Form & Palette actions
	if !app.OpenTriggerForm(t1.ID) {
		t.Fatal("OpenTriggerForm failed")
	}
	if app.GetCurrentTriggerTemplate() == nil {
		t.Fatal("GetCurrentTriggerTemplate want non-nil")
	}
	if !app.SubmitTriggerForm("Rendered Protocol Content") {
		t.Fatal("SubmitTriggerForm failed")
	}
	if !app.CancelTriggerForm() {
		t.Fatal("CancelTriggerForm failed")
	}
	if !app.LaunchPaletteTemplate(t1.ID) {
		t.Fatal("LaunchPaletteTemplate failed")
	}
	if !app.CloseWindow("trigger") {
		t.Fatal("CloseWindow trigger failed")
	}
	if !app.CloseWindow("palette") {
		t.Fatal("CloseWindow palette failed")
	}

	// Cleanup templates & folders
	if _, err := app.DeleteTemplate(t1.ID); err != nil {
		t.Fatalf("DeleteTemplate failed: %v", err)
	}
	if _, err := app.DeleteFolderAdvanced(f1.ID, true, ""); err != nil {
		t.Fatalf("DeleteFolderAdvanced failed: %v", err)
	}
	if _, err := app.DeleteFolder(f2.ID); err != nil {
		t.Fatalf("DeleteFolder failed: %v", err)
	}
}

func TestCascadingFolderToggleAndAncestorCheck(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "typeflow_cascade_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	storage, err := core.NewStorage(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	app := NewWailsApp()
	app.storage = storage
	app.systemApp.Engine.Storage = storage

	// Create hierarchy: Root -> Child -> SubChild
	fRoot, _ := app.SaveFolder(core.Folder{ID: "f_root", Name: "Медицина", Enabled: true})
	pRoot := fRoot.ID
	fChild, _ := app.SaveFolder(core.Folder{ID: "f_child", Name: "УЗИ", ParentID: &pRoot, Enabled: true})
	pChild := fChild.ID
	fSubChild, _ := app.SaveFolder(core.Folder{ID: "f_subchild", Name: "БЦА", ParentID: &pChild, Enabled: true})

	// Create template inside subchild
	pSub := fSubChild.ID
	tpl, _ := app.SaveTemplate(core.Template{
		ID:       "tpl_bca",
		Title:    "Протокол БЦА",
		FolderID: &pSub,
		Trigger:  "бца",
		Blocks:   []core.Block{{ID: "b1", Type: "text", Content: "Норма"}},
	})

	// 1. All enabled initially
	app.systemApp.Engine.ReloadTemplates()
	active := app.systemApp.Engine.GetActiveTemplates()
	found := false
	for _, a := range active {
		if a.ID == tpl.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Expected tpl_bca to be active initially")
	}

	// 2. Cascade toggle root folder -> disabled
	_, err = app.ToggleFolder("f_root", false)
	if err != nil {
		t.Fatalf("ToggleFolder failed: %v", err)
	}

	folders, _ := app.GetFolders()
	for _, f := range folders {
		if f.ID == "f_root" || f.ID == "f_child" || f.ID == "f_subchild" {
			if f.Enabled {
				t.Fatalf("Expected folder %s to be cascaded to disabled, got enabled=true", f.Name)
			}
		}
	}

	// Active templates should NOT contain tpl_bca
	active = app.systemApp.Engine.GetActiveTemplates()
	for _, a := range active {
		if a.ID == tpl.ID {
			t.Fatal("tpl_bca should be inactive when ancestor folder is disabled")
		}
	}

	// 3. Enable only subchild while root is still disabled
	for i := range folders {
		if folders[i].ID == "f_subchild" {
			folders[i].Enabled = true
		}
	}
	_ = storage.SaveFolders(folders)
	app.systemApp.Engine.ReloadTemplates()

	active = app.systemApp.Engine.GetActiveTemplates()
	for _, a := range active {
		if a.ID == tpl.ID {
			t.Fatal("tpl_bca should remain inactive because root ancestor is still disabled")
		}
	}

	// 4. Cascade re-enable root folder
	_, _ = app.ToggleFolder("f_root", true)
	folders, _ = app.GetFolders()
	for _, f := range folders {
		if (f.ID == "f_root" || f.ID == "f_child" || f.ID == "f_subchild") && !f.Enabled {
			t.Fatalf("Expected folder %s to be re-enabled", f.Name)
		}
	}

	active = app.systemApp.Engine.GetActiveTemplates()
	found = false
	for _, a := range active {
		if a.ID == tpl.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Expected tpl_bca to be active again after re-enabling root")
	}
}

func TestIndividualTriggerKey(t *testing.T) {
	var matchedTpl *core.Template
	var backspaces int

	hook := system.NewKeyboardHook(
		nil,
		func(tpl *core.Template, bs int) {
			matchedTpl = tpl
			backspaces = bs
		},
		nil,
		false, // instantMode = false globally
		" ", "\t", "\n",
	)

	tplInstant := core.Template{
		ID:         "t_instant",
		Title:      "Мгновенный",
		Trigger:    "мгн",
		TriggerKey: "instant",
	}
	tplSpace := core.Template{
		ID:         "t_space",
		Title:      "По пробелу",
		Trigger:    "прб",
		TriggerKey: "space",
	}
	tplTab := core.Template{
		ID:         "t_tab",
		Title:      "По табу",
		Trigger:    "таб",
		TriggerKey: "tab",
	}
	tplEnter := core.Template{
		ID:         "t_enter",
		Title:      "По энтеру",
		Trigger:    "энт",
		TriggerKey: "enter",
	}
	tplSemicolon := core.Template{
		ID:         "t_semi",
		Title:      "По точке с запятой",
		Trigger:    "точ",
		TriggerKey: ";",
	}
	tplDefault := core.Template{
		ID:         "t_def",
		Title:      "По умолчанию",
		Trigger:    "деф",
		TriggerKey: "default",
	}

	hook.SetActiveTemplates([]core.Template{
		tplInstant, tplSpace, tplTab, tplEnter, tplSemicolon, tplDefault,
	})

	typeRune := func(r rune) {
		hook.AppendToBuffer(r)
		hook.CheckTriggers(r)
		time.Sleep(20 * time.Millisecond)
	}

	// 1. Instant trigger: typing 'м', 'г', 'н' should immediately fire without delimiter
	matchedTpl = nil
	for _, r := range "мгн" {
		typeRune(r)
	}
	if matchedTpl == nil || matchedTpl.ID != "t_instant" {
		t.Fatalf("Expected instant trigger to match immediately, got %v", matchedTpl)
	}
	if backspaces != 3 {
		t.Fatalf("Instant backspaces want 3, got %d", backspaces)
	}

	// 2. Space trigger: typing 'п', 'р', 'б' should NOT fire, then space should fire
	hook.ClearBuffer()
	matchedTpl = nil
	for _, r := range "прб" {
		typeRune(r)
	}
	if matchedTpl != nil {
		t.Fatalf("Space trigger should NOT fire before space, got %v", matchedTpl)
	}
	typeRune(' ')
	if matchedTpl == nil || matchedTpl.ID != "t_space" {
		t.Fatalf("Expected space trigger to match on ' ', got %v", matchedTpl)
	}
	if backspaces != 4 { // 3 + 1
		t.Fatalf("Space backspaces want 4, got %d", backspaces)
	}

	// 3. Tab trigger
	hook.ClearBuffer()
	matchedTpl = nil
	for _, r := range "таб" {
		typeRune(r)
	}
	typeRune(' ') // Space should not fire tab trigger
	if matchedTpl != nil {
		t.Fatalf("Tab trigger should NOT fire on space, got %v", matchedTpl)
	}
	hook.ClearBuffer()
	for _, r := range "таб" {
		typeRune(r)
	}
	typeRune('\t') // Tab should fire
	if matchedTpl == nil || matchedTpl.ID != "t_tab" {
		t.Fatalf("Expected tab trigger to match on '\\t', got %v", matchedTpl)
	}
	if backspaces != 4 {
		t.Fatalf("Tab backspaces want 4, got %d", backspaces)
	}

	// 4. Enter trigger
	hook.ClearBuffer()
	matchedTpl = nil
	for _, r := range "энт" {
		typeRune(r)
	}
	typeRune('\n')
	if matchedTpl == nil || matchedTpl.ID != "t_enter" {
		t.Fatalf("Expected enter trigger to match on '\\n', got %v", matchedTpl)
	}
	if backspaces != 4 {
		t.Fatalf("Enter backspaces want 4, got %d", backspaces)
	}

	// 5. Custom key ';' trigger
	hook.ClearBuffer()
	matchedTpl = nil
	for _, r := range "точ" {
		typeRune(r)
	}
	typeRune(' ') // Space shouldn't fire
	if matchedTpl != nil {
		t.Fatalf("Semicolon trigger should not fire on space, got %v", matchedTpl)
	}
	hook.ClearBuffer()
	for _, r := range "точ" {
		typeRune(r)
	}
	typeRune(';')
	if matchedTpl == nil || matchedTpl.ID != "t_semi" {
		t.Fatalf("Expected semi trigger to match on ';', got %v", matchedTpl)
	}
	if backspaces != 4 {
		t.Fatalf("Semi backspaces want 4, got %d", backspaces)
	}

	// 6. Default trigger key: respects hook delimiters
	hook.ClearBuffer()
	matchedTpl = nil
	for _, r := range "деф" {
		typeRune(r)
	}
	typeRune(' ')
	if matchedTpl == nil || matchedTpl.ID != "t_def" {
		t.Fatalf("Expected default trigger to match on delimiter ' ', got %v", matchedTpl)
	}
	if backspaces != 4 {
		t.Fatalf("Default backspaces want 4, got %d", backspaces)
	}

	hook.Stop()
}

func TestCleanExitAndBeforeClose(t *testing.T) {
	app := NewWailsApp()

	// When not quitting, beforeClose must prevent window destruction and hide window
	prevent := app.beforeClose(nil)
	if !prevent {
		t.Fatal("Expected beforeClose to return true (prevent close) when not quitting")
	}

	// Set isQuitting = true
	app.isQuitting.Store(true)
	prevent = app.beforeClose(nil)
	if prevent {
		t.Fatal("Expected beforeClose to return false (allow close) when quitting")
	}
}

func TestGetWorkArea(t *testing.T) {
	w, h := system.GetWorkArea()
	if w <= 0 || h <= 0 {
		t.Fatalf("Expected positive work area, got %dx%d", w, h)
	}
}

func TestSetFolderTriggerKeyCascadesToSubfolders(t *testing.T) {
	tmpDir := t.TempDir()
	st, err := core.NewStorage(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	sysApp := system.NewTypeFlowApp(st)
	app := &WailsApp{
		storage:   st,
		systemApp: sysApp,
	}

	rootFolder, err := app.SaveFolder(core.Folder{Name: "Root", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	subFolder, err := app.SaveFolder(core.Folder{Name: "Sub", ParentID: &rootFolder.ID, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	deepFolder, err := app.SaveFolder(core.Folder{Name: "Deep", ParentID: &subFolder.ID, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	t1, _ := app.SaveTemplate(core.Template{Title: "T1", FolderID: &rootFolder.ID, Trigger: "t1"})
	t2, _ := app.SaveTemplate(core.Template{Title: "T2", FolderID: &subFolder.ID, Trigger: "t2"})
	t3, _ := app.SaveTemplate(core.Template{Title: "T3", FolderID: &deepFolder.ID, Trigger: "t3"})

	updated, err := app.SetFolderTriggerKey(rootFolder.ID, "tab")
	if err != nil {
		t.Fatalf("SetFolderTriggerKey failed: %v", err)
	}
	if updated != 3 {
		t.Fatalf("expected 3 templates updated, got %d", updated)
	}

	for _, id := range []string{t1.ID, t2.ID, t3.ID} {
		tpl, err := st.LoadTemplate(id)
		if err != nil || tpl == nil {
			t.Fatalf("LoadTemplate(%s) failed: %v", id, err)
		}
		if tpl.TriggerKey != "tab" {
			t.Fatalf("expected template %s trigger_key 'tab', got %q", id, tpl.TriggerKey)
		}
	}

	folders, _ := st.LoadFolders()
	for _, f := range folders {
		if f.TriggerKey != "tab" {
			t.Fatalf("expected folder %s trigger_key 'tab', got %q", f.Name, f.TriggerKey)
		}
	}
}

func init() {
	_ = json.Marshal
}
