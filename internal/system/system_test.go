package system

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"typeflow/internal/core"
)

// ---------------------------------------------------------------------------
// 1. Layout Conversion & Matching Tests
// ---------------------------------------------------------------------------

func TestLayoutConversion(t *testing.T) {
	if got := EnToRu("ghbdtn"); got != "привет" {
		t.Fatalf("EnToRu('ghbdtn') = %q; want 'привет'", got)
	}
	if got := RuToEn("привет"); got != "ghbdtn" {
		t.Fatalf("RuToEn('привет') = %q; want 'ghbdtn'", got)
	}
	if got := EnToRu(",wf"); got != "бца" {
		t.Fatalf("EnToRu(',wf') = %q; want 'бца'", got)
	}
	if got := RuToEn("бца"); got != ",wf" {
		t.Fatalf("RuToEn('бца') = %q; want ',wf'", got)
	}
}

func TestLayoutTriggerMatching(t *testing.T) {
	// Direct match
	if !MatchTrigger("бца", "бца") {
		t.Fatalf("MatchTrigger('бца', 'бца') want true")
	}

	// Cross-layout match (typed in English layout)
	if !MatchTrigger(",wf", "бца") {
		t.Fatalf("MatchTrigger(',wf', 'бца') want true")
	}
	if !MatchTrigger("fxf", "бца") {
		t.Fatalf("MatchTrigger('fxf', 'бца') want true")
	}
	if !MatchTrigger("бца", "fxf") {
		t.Fatalf("MatchTrigger('бца', 'fxf') want true")
	}

	// English trigger typed in Russian layout
	if !MatchTrigger("щл", "ok") {
		t.Fatalf("MatchTrigger('щл', 'ok') want true")
	}

	// Case insensitive
	if !MatchTrigger("БЦА", "бца", false) {
		t.Fatalf("MatchTrigger('БЦА', 'бца', false) want true")
	}
	if !MatchTrigger(",WF", "бца", false) {
		t.Fatalf("MatchTrigger(',WF', 'бца', false) want true")
	}
}

func TestLayoutSearchMatching(t *testing.T) {
	// Direct search
	if !MatchesSearch("паспорт", "Паспортные данные") {
		t.Fatalf("MatchesSearch direct want true")
	}

	// Wrong layout query ('gfcgjhn' -> 'паспорт')
	if !MatchesSearch("gfcgjhn", "Паспортные данные") {
		t.Fatalf("MatchesSearch wrong layout query want true")
	}

	// Transliterated search ('pasport' -> 'паспорт')
	if !MatchesSearch("pasport", "Паспортные данные") {
		t.Fatalf("MatchesSearch transliterated query want true")
	}

	// Multi-word search
	if !MatchesSearch("паспорт данные", "Паспортные данные пациента") {
		t.Fatalf("MatchesSearch multi-word want true")
	}
	// Multi-word cross-layout search ('gfcgjhn lfyyst')
	if !MatchesSearch("gfcgjhn lfyyst", "Паспортные данные пациента") {
		t.Fatalf("MatchesSearch multi-word cross-layout want true")
	}
	// Missing word in multi-word search
	if MatchesSearch("паспорт адрес", "Паспортные данные пациента") {
		t.Fatalf("MatchesSearch missing word want false")
	}
}

func TestGetTriggerVariants(t *testing.T) {
	variants := GetTriggerVariants("бца")
	hasBca := false
	hasCommaWf := false
	hasFxf := false

	for _, v := range variants {
		if v == "бца" {
			hasBca = true
		}
		if v == ",wf" {
			hasCommaWf = true
		}
		if v == "fxf" {
			hasFxf = true
		}
	}

	if !hasBca || !hasCommaWf || !hasFxf {
		t.Fatalf("GetTriggerVariants('бца') missing expected variants; got %v", variants)
	}
}

func TestGetTriggerVariantsWithDot(t *testing.T) {
	variants := GetTriggerVariants(".бца")
	hasMap := make(map[string]bool)
	for _, v := range variants {
		hasMap[v] = true
	}

	required := []string{
		".бца",  // RU
		"/,wf",  // EN physical keys for RU .бца
		".,wf",  // EN with English period
		"юбца",  // RU with Russian dot on key 'ю'
		".bca",  // Translit
		".btsa", // Translit with 'ц' -> 'ts'
	}

	for _, req := range required {
		if !hasMap[req] {
			t.Errorf("GetTriggerVariants('.бца') missing required variant %q; got: %v", req, variants)
		}
	}
}

// ---------------------------------------------------------------------------
// 2. WinAPI Low-Level Tests
// ---------------------------------------------------------------------------

func TestWinAPIForegroundWindow(t *testing.T) {
	hwnd := GetForegroundWindow()
	title := GetWindowTitle(hwnd)
	t.Logf("Foreground HWND: 0x%X, Title: %q", hwnd, title)
}

func TestWinAPIKeyEmulation(t *testing.T) {
	if !SendKeyEvent(VK_SPACE, false) {
		t.Fatal("SendKeyEvent(VK_SPACE, down) failed")
	}
	if !SendKeyEvent(VK_SPACE, true) {
		t.Fatal("SendKeyEvent(VK_SPACE, up) failed")
	}

	SendBackspaces(2)
	SendPaste()
	SendCopy()
}

func TestWinAPISingleInstanceMutex(t *testing.T) {
	mutexName := fmt.Sprintf("TypeFlow_Test_Mutex_%d", time.Now().UnixNano())
	m1 := NewSingleInstanceMutex(mutexName)
	m2 := NewSingleInstanceMutex(mutexName)

	defer m1.Release()
	defer m2.Release()

	if !m1.Acquire() {
		t.Fatal("First mutex acquire failed")
	}
	if !m1.IsAcquired() {
		t.Fatal("m1.IsAcquired() want true")
	}

	// Second instance should fail
	if m2.Acquire() {
		t.Fatal("Second mutex acquire should have failed, but succeeded")
	}
	if m2.IsAcquired() {
		t.Fatal("m2.IsAcquired() want false")
	}

	// Release first instance
	m1.Release()
	if m1.IsAcquired() {
		t.Fatal("m1.IsAcquired() after release want false")
	}

	// Now second instance should acquire
	if !m2.Acquire() {
		t.Fatal("Second mutex acquire after first release failed")
	}
	if !m2.IsAcquired() {
		t.Fatal("m2.IsAcquired() want true")
	}
}

// ---------------------------------------------------------------------------
// 3. Clipboard Manager Tests
// ---------------------------------------------------------------------------

func TestClipboardManagerGetSetRestore(t *testing.T) {
	cm := NewClipboardManager()
	original, _ := cm.GetText()

	defer func() {
		if original != "" {
			cm.SetText(original)
		} else {
			cm.Clear()
		}
	}()

	testText := "TypeFlow Stage 2 Clipboard Test"
	if !cm.SetText(testText) {
		t.Fatal("cm.SetText failed")
	}

	got, ok := cm.GetText()
	if !ok || got != testText {
		t.Fatalf("cm.GetText() = %q (ok=%v); want %q", got, ok, testText)
	}

	// Test paste with restore
	pasteContent := "Temporary Paste Content"
	if !cm.PasteText(pasteContent, true, 20, 10) {
		t.Fatal("cm.PasteText failed")
	}

	// After restore, clipboard should revert back to testText
	restored, ok := cm.GetText()
	if !ok || restored != testText {
		t.Fatalf("Clipboard after restore = %q (ok=%v); want %q", restored, ok, testText)
	}

	// Test clear
	if !cm.Clear() {
		t.Fatal("cm.Clear failed")
	}
}

// ---------------------------------------------------------------------------
// 4. Keyboard Hook Tests (Buffer, Triggers, Hotkeys)
// ---------------------------------------------------------------------------

func TestKeyboardHookBufferManipulation(t *testing.T) {
	hook := NewKeyboardHook(nil, nil, nil, true)
	if hook.GetBuffer() != "" {
		t.Fatalf("Initial buffer want empty, got %q", hook.GetBuffer())
	}

	hook.AppendToBuffer('a')
	hook.AppendToBuffer('b')
	hook.AppendToBuffer('c')
	if got := hook.GetBuffer(); got != "abc" {
		t.Fatalf("Buffer after append = %q; want 'abc'", got)
	}

	hook.PopBuffer()
	if got := hook.GetBuffer(); got != "ab" {
		t.Fatalf("Buffer after pop = %q; want 'ab'", got)
	}

	hook.ClearBuffer()
	if got := hook.GetBuffer(); got != "" {
		t.Fatalf("Buffer after clear = %q; want ''", got)
	}
}

func TestKeyboardHookTriggerInstantMode(t *testing.T) {
	var mu sync.Mutex
	type matchRecord struct {
		id string
		n  int
	}
	var matched []matchRecord

	t1 := core.Template{ID: "t1", Title: "Email", Trigger: ";eml"}
	t2 := core.Template{ID: "t2", Title: "BCA", Trigger: "бца"}

	hook := NewKeyboardHook(
		func() []core.Template {
			return []core.Template{t1, t2}
		},
		func(tpl *core.Template, n int) {
			mu.Lock()
			matched = append(matched, matchRecord{id: tpl.ID, n: n})
			mu.Unlock()
		},
		nil,
		true,
	)

	hook.SetActiveTemplates([]core.Template{t1, t2})

	// Type ';eml'
	for _, ch := range ";eml" {
		hook.AppendToBuffer(ch)
		hook.CheckTriggers(ch)
	}

	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	if len(matched) != 1 || matched[0].id != "t1" || matched[0].n != 4 {
		t.Fatalf("Instant match 1 failed; matched: %+v", matched)
	}
	matched = nil
	mu.Unlock()

	if hook.GetBuffer() != "" {
		t.Fatalf("Buffer should be cleared after match, got %q", hook.GetBuffer())
	}

	// Type 'бца' using English layout keys ',wf'
	for _, ch := range ",wf" {
		hook.AppendToBuffer(ch)
		hook.CheckTriggers(ch)
	}

	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	if len(matched) != 1 || matched[0].id != "t2" || matched[0].n != 3 {
		t.Fatalf("Instant match 2 (cross-layout) failed; matched: %+v", matched)
	}
	mu.Unlock()
}

func TestKeyboardHookTriggerDelimiterMode(t *testing.T) {
	var mu sync.Mutex
	type matchRecord struct {
		id string
		n  int
	}
	var matched []matchRecord

	t1 := core.Template{ID: "t1", Title: "Signature", Trigger: "sig"}

	hook := NewKeyboardHook(
		func() []core.Template {
			return []core.Template{t1}
		},
		func(tpl *core.Template, n int) {
			mu.Lock()
			matched = append(matched, matchRecord{id: tpl.ID, n: n})
			mu.Unlock()
		},
		nil,
		false, // InstantMode = false (Delimiter mode)
		" ", "\t", "\n",
	)

	hook.SetActiveTemplates([]core.Template{t1})

	// Type 'sig' without delimiter - should not match yet
	for _, ch := range "sig" {
		hook.AppendToBuffer(ch)
		hook.CheckTriggers(ch)
	}

	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	if len(matched) != 0 {
		t.Fatalf("Delimiter match should not fire before delimiter; got %+v", matched)
	}
	mu.Unlock()

	if hook.GetBuffer() != "sig" {
		t.Fatalf("Buffer should retain 'sig', got %q", hook.GetBuffer())
	}

	// Type space delimiter
	hook.AppendToBuffer(' ')
	hook.CheckTriggers(' ')

	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	// Trigger length (3) + delimiter (1) = 4 backspaces
	if len(matched) != 1 || matched[0].id != "t1" || matched[0].n != 4 {
		t.Fatalf("Delimiter match failed; got %+v", matched)
	}
	mu.Unlock()
}

func TestKeyboardHookWordBoundary(t *testing.T) {
	var mu sync.Mutex
	var matched []string

	t1 := core.Template{ID: "t_kt", Title: "CT", Trigger: "кт", TriggerKey: "space"}
	t2 := core.Template{ID: "t_inst", Title: "Instant", Trigger: "арт", TriggerKey: "instant"}

	hook := NewKeyboardHook(
		func() []core.Template { return []core.Template{t1, t2} },
		func(tpl *core.Template, backspaces int) {
			mu.Lock()
			matched = append(matched, tpl.ID)
			mu.Unlock()
		},
		nil,
		false,
		" ",
	)
	hook.SetActiveTemplates([]core.Template{t1, t2})
	hook.Start()
	defer hook.Stop()

	// Typing "пункт " must NOT trigger "кт"
	for _, ch := range "пункт " {
		hook.AppendToBuffer(ch)
		hook.CheckTriggers(ch)
	}
	// Typing "карт" must NOT trigger instant "арт"
	for _, ch := range "карт" {
		hook.AppendToBuffer(ch)
		hook.CheckTriggers(ch)
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	if len(matched) != 0 {
		mu.Unlock()
		t.Fatalf("expected no match inside words, got %v", matched)
	}
	mu.Unlock()

	// Typing " кт " SHOULD trigger "кт"
	for _, ch := range " кт " {
		hook.AppendToBuffer(ch)
		hook.CheckTriggers(ch)
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(matched) != 1 || matched[0] != "t_kt" {
		t.Fatalf("expected standalone trigger t_kt to match, got %v", matched)
	}
}

func TestKeyboardHookHotkeys(t *testing.T) {
	var mu sync.Mutex
	var hotkeyCalls []string

	hook := NewKeyboardHook(
		nil,
		nil,
		func(name string) {
			mu.Lock()
			hotkeyCalls = append(hotkeyCalls, name)
			mu.Unlock()
		},
		true,
	)

	hook.TriggerHotkey("search")
	hook.TriggerHotkey("capture")
	hook.TriggerHotkey("toggle_folders")

	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	callsStr := strings.Join(hotkeyCalls, ",")
	if !strings.Contains(callsStr, "search") ||
		!strings.Contains(callsStr, "capture") ||
		!strings.Contains(callsStr, "toggle_folders") {
		t.Fatalf("Hotkey dispatch failed; got calls: %v", hotkeyCalls)
	}
}

func TestParseHotkeyScanCodeLayoutIndependence(t *testing.T) {
	b, ok := ParseHotkey("Ctrl+Alt+S")
	if !ok {
		t.Fatalf("ParseHotkey('Ctrl+Alt+S') failed")
	}
	if !b.Ctrl || !b.Alt || b.Shift || b.Win {
		t.Fatalf("unexpected modifiers: %+v", b)
	}
	if b.ScanCode != 0x1F {
		t.Fatalf("expected ScanCode 0x1F for S, got 0x%X", b.ScanCode)
	}
	// Match even if VK differs (e.g. non-EN layout) as long as physical ScanCode is 0x1F
	if !b.matches(true, true, false, false, 0x00, 0x1F) {
		t.Errorf("expected Ctrl+Alt+S to match by physical ScanCode 0x1F regardless of VK")
	}
	// Should not match wrong scan code
	if b.matches(true, true, false, false, 'S', 0x21) {
		t.Errorf("expected Ctrl+Alt+S NOT to match ScanCode 0x21 (F)")
	}
	// Fallback to VK when scanCode is 0
	if !b.matches(true, true, false, false, 'S', 0) {
		t.Errorf("expected Ctrl+Alt+S to fall back to VK when ScanCode is 0")
	}
}

// ---------------------------------------------------------------------------
// 5. Engine Tests (Tasks, Replace, Capture, Folders Filter, Pause)
// ---------------------------------------------------------------------------

func TestEngineLifecycleAndTasks(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "typeflow_engine_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	storage, err := core.NewStorage(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	f1ID := "f1"
	f2ID := "f2"
	fActive := core.Folder{ID: f1ID, Name: "Work", Enabled: true, SortOrder: 0}
	fDisabled := core.Folder{ID: f2ID, Name: "Archive", Enabled: false, SortOrder: 1}
	if err := storage.SaveFolders([]core.Folder{fActive, fDisabled}); err != nil {
		t.Fatal(err)
	}

	t1 := &core.Template{
		ID:       "t1",
		Title:    "Work Template",
		FolderID: &f1ID,
		Trigger:  ";work",
		Blocks: []core.Block{
			{ID: "b1", Type: "text", Content: "Working on TypeFlow"},
		},
		UpdatedAt: time.Now().Format(time.RFC3339),
	}
	t2 := &core.Template{
		ID:       "t2",
		Title:    "Archive Template",
		FolderID: &f2ID,
		Trigger:  ";arch",
		Blocks: []core.Block{
			{ID: "b2", Type: "text", Content: "Old data"},
		},
		UpdatedAt: time.Now().Format(time.RFC3339),
	}

	if _, err := storage.SaveTemplate(t1); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.SaveTemplate(t2); err != nil {
		t.Fatal(err)
	}

	engine := NewTypeFlowEngine(storage, nil)
	engine.Start()
	if !engine.IsRunning() {
		t.Fatal("Engine should be running")
	}

	// Only t1 should be active because f2 is disabled
	active := engine.GetActiveTemplates()
	activeIDs := make(map[string]bool)
	for _, act := range active {
		activeIDs[act.ID] = true
	}
	if !activeIDs["t1"] || activeIDs["t2"] {
		t.Fatalf("Active templates filter incorrect; got %v", activeIDs)
	}

	// Test Task execution: replace
	var expandedResults []string
	var wg sync.WaitGroup
	wg.Add(1)

	taskReplace := &Task{
		Type:            "replace",
		Template:        t1,
		BackspacesCount: 5,
		Callback: func(res any) {
			if s, ok := res.(string); ok {
				expandedResults = append(expandedResults, s)
			}
			wg.Done()
		},
	}
	engine.SubmitTask(taskReplace)
	wg.Wait()

	if len(expandedResults) != 1 || expandedResults[0] != "Working on TypeFlow" {
		t.Fatalf("Task replace execution failed; got %v", expandedResults)
	}

	// Verify stats updated
	stats, err := storage.LoadStats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalInserts != 1 || stats.TemplatesUsage["t1"] != 1 {
		t.Fatalf("Stats not updated properly; got %+v", stats)
	}

	// Test Pause
	engine.Pause()
	if !engine.IsPaused() {
		t.Fatal("Engine IsPaused() want true")
	}
	if len(engine.GetActiveTemplates()) != 0 {
		t.Fatalf("Paused engine should return 0 active templates; got %d", len(engine.GetActiveTemplates()))
	}

	engine.Resume()
	if engine.IsPaused() {
		t.Fatal("Engine IsPaused() after resume want false")
	}
	if len(engine.GetActiveTemplates()) != 1 {
		t.Fatalf("Resumed engine active templates want 1; got %d", len(engine.GetActiveTemplates()))
	}

	// Test toggle folders
	engine.ToggleFolders()
	folders, _ := storage.LoadFolders()
	for _, f := range folders {
		if !f.Enabled {
			t.Fatalf("All folders should be enabled after toggle; folder %s is disabled", f.Name)
		}
	}
	if len(engine.GetActiveTemplates()) != 2 {
		t.Fatalf("Active templates after toggle want 2; got %d", len(engine.GetActiveTemplates()))
	}

	engine.Stop()
	if engine.IsRunning() {
		t.Fatal("Engine should not be running after Stop()")
	}
}

func TestEngineCaptureTask(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "typeflow_capture_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	storage, err := core.NewStorage(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	engine := NewTypeFlowEngine(storage, nil)

	var capturedTemplate *core.Template
	var wg sync.WaitGroup
	wg.Add(1)

	engine.OnCaptureTemplate = func(tpl *core.Template) {
		capturedTemplate = tpl
	}

	// Preload clipboard
	sampleText := "Doctor report snippet\nSecond line details"
	engine.ClipboardManager.SetText(sampleText)

	engine.Start()

	engine.SubmitTask(&Task{
		Type: "capture",
		Text: sampleText,
		Callback: func(res any) {
			wg.Done()
		},
	})

	wg.Wait()

	if capturedTemplate == nil {
		t.Fatal("OnCaptureTemplate was not invoked")
	}

	// Verify folder 'Входящие' created
	folders, _ := storage.LoadFolders()
	var inbox *core.Folder
	for i := range folders {
		if folders[i].Name == "Входящие" {
			inbox = &folders[i]
			break
		}
	}
	if inbox == nil {
		t.Fatal("Folder 'Входящие' was not created")
	}

	// Verify template created
	templates, _ := storage.LoadTemplates()
	var inboxTemplate *core.Template
	for i := range templates {
		if templates[i].FolderID != nil && *templates[i].FolderID == inbox.ID {
			inboxTemplate = &templates[i]
			break
		}
	}
	if inboxTemplate == nil {
		t.Fatal("Captured template not found in folder 'Входящие'")
	}

	if _, err := time.Parse("02.01.2006-15:04:05", inboxTemplate.Title); err != nil {
		t.Fatalf("Template title %q does not match date-time format DD.MM.YYYY-HH:MM:SS: %v", inboxTemplate.Title, err)
	}
	if len(inboxTemplate.Blocks) == 0 || inboxTemplate.Blocks[0].Content != sampleText {
		t.Fatalf("Template block content mismatch: %+v", inboxTemplate.Blocks)
	}

	engine.Stop()
}

// ---------------------------------------------------------------------------
// 6. System Tray Tests
// ---------------------------------------------------------------------------

func TestSystemTrayMenu(t *testing.T) {
	var actions []string

	menu := &SystemTrayMenu{
		OnOpen:        func() { actions = append(actions, "open") },
		OnSearch:      func() { actions = append(actions, "search") },
		OnFolders:     func() { actions = append(actions, "folders") },
		OnStats:       func() { actions = append(actions, "stats") },
		OnSettings:    func() { actions = append(actions, "settings") },
		OnTogglePause: func() { actions = append(actions, "pause") },
		OnExit:        func() { actions = append(actions, "exit") },
	}

	menu.Trigger(CMD_OPEN)
	menu.Trigger(CMD_PAUSE)
	menu.Trigger(CMD_EXIT)

	if len(actions) != 3 || actions[0] != "open" || actions[1] != "pause" || actions[2] != "exit" {
		t.Fatalf("Tray menu triggers failed; got %v", actions)
	}

	// Tray Start and Stop
	tray := NewSystemTray(menu)
	tray.Start()
	tray.UpdateTooltip("TypeFlow Custom Tip")
	tray.Stop()
}

// ---------------------------------------------------------------------------
// 7. Full Integration Smoke Test: TypeFlowApp
// ---------------------------------------------------------------------------

func TestTypeFlowAppSmoke(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "typeflow_app_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	storage, err := core.NewStorage(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	mutexName := fmt.Sprintf("TypeFlow_SmokeTest_%d", time.Now().UnixNano())

	app1 := NewTypeFlowApp(storage, mutexName)
	app2 := NewTypeFlowApp(storage, mutexName)

	// 1. Start App 1
	if !app1.Start() {
		t.Fatal("App1 start failed")
	}
	if !app1.Engine.IsRunning() {
		t.Fatal("App1 engine should be running")
	}

	// 2. Start App 2 (should fail due to SingleInstanceMutex)
	if app2.Start() {
		t.Fatal("App2 start should have failed due to single instance mutex, but succeeded")
	}

	// 3. Test App actions
	var actions []string
	app1.OnOpenMain = func() { actions = append(actions, "main") }
	app1.OnOpenSearch = func() { actions = append(actions, "search") }
	app1.OnOpenFolders = func() { actions = append(actions, "folders") }
	app1.OnOpenStats = func() { actions = append(actions, "stats") }
	app1.OnOpenSettings = func() { actions = append(actions, "settings") }

	app1.OpenMain()
	app1.OpenSearch()
	app1.OpenFolders()
	app1.OpenStats()
	app1.OpenSettings()

	expectedActions := []string{"main", "search", "folders", "stats", "settings"}
	if strings.Join(actions, ",") != strings.Join(expectedActions, ",") {
		t.Fatalf("App actions mismatch; got %v; want %v", actions, expectedActions)
	}

	// 4. Test Pause
	if !app1.TogglePause() {
		t.Fatal("First TogglePause() should return true (paused)")
	}
	if !app1.Engine.IsPaused() {
		t.Fatal("Engine should be paused")
	}
	if app1.TogglePause() {
		t.Fatal("Second TogglePause() should return false (resumed)")
	}
	if app1.Engine.IsPaused() {
		t.Fatal("Engine should be resumed")
	}

	// 5. Stop App 1
	app1.Stop()
	if app1.Engine.IsRunning() {
		t.Fatal("App1 engine should be stopped")
	}
	if app1.SingleInstance.IsAcquired() {
		t.Fatal("App1 mutex should be released")
	}

	// 6. Now App 2 can start successfully
	if !app2.Start() {
		t.Fatal("App2 start after App1 stopped should succeed")
	}
	app2.Stop()
}

func TestSystemEdgeCasesAndCoverage(t *testing.T) {
	// 1. WinAPI invalid HWND tests
	if SetForegroundWindow(0) {
		t.Fatal("SetForegroundWindow(0) want false")
	}
	_ = GetWindowTitle(0)
	tid, pid := GetWindowThreadProcessID(0)
	t.Logf("GetWindowThreadProcessID(0): tid=%d, pid=%d", tid, pid)
	_ = GetActiveKeyboardLayout(0)

	// 2. SendBackspaces edge cases
	SendBackspaces(0)
	SendBackspaces(-1)
	SendBackspaces(1, 2)
	SendPaste(2)
	SendCopy(2)

	// 3. SingleInstanceMutex default name and idempotent acquire
	m := NewSingleInstanceMutex("")
	if m.name != "TypeFlow_SingleInstance_Mutex_Global" {
		t.Fatalf("Default mutex name mismatch: %q", m.name)
	}
	// acquire then acquire again
	uniqueName := fmt.Sprintf("TypeFlow_EdgeCase_%d", time.Now().UnixNano())
	mEdge := NewSingleInstanceMutex(uniqueName)
	if !mEdge.Acquire() {
		t.Fatal("First acquire failed")
	}
	if !mEdge.Acquire() {
		t.Fatal("Idempotent second acquire should return true")
	}
	mEdge.Release()

	// 4. ClipboardManager without restore
	cm := NewClipboardManager()
	if !cm.PasteText("Direct Paste", false, 0, 0) {
		t.Fatal("PasteText without restore failed")
	}

	// 5. Hook buffer edge cases
	hook := NewKeyboardHook(nil, nil, nil, true)
	hook.MaxBufferLen = 5
	hook.PopBuffer() // pop on empty buffer
	for i := 0; i < 10; i++ {
		hook.AppendToBuffer(rune('0' + i))
	}
	if hook.GetBuffer() != "56789" {
		t.Fatalf("Buffer overflow truncation want '56789', got %q", hook.GetBuffer())
	}

	// 6. Hook Start/Stop lifecycle
	hook.Start()
	if !hook.IsRunning() {
		t.Fatal("hook.IsRunning() want true")
	}
	hook.Start() // idempotent start
	hook.Stop()
	if hook.IsRunning() {
		t.Fatal("hook.IsRunning() after Stop want false")
	}

	// 7. Engine edge cases: paste_raw, custom, force_form UICallback
	tmpDir, err := os.MkdirTemp("", "typeflow_engine_edge_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	storage, _ := core.NewStorage(tmpDir)
	engine := NewTypeFlowEngine(storage, cm)

	// Template without folder (should be active by default)
	tNoFolder := &core.Template{
		ID:       "t_nofolder",
		Title:    "No Folder",
		FolderID: nil,
		Trigger:  ";nf",
		Blocks: []core.Block{
			{ID: "b_nf", Type: "text", Content: "No Folder Content"},
		},
		UpdatedAt: time.Now().Format(time.RFC3339),
	}
	storage.SaveTemplate(tNoFolder)
	engine.ReloadTemplates()

	active := engine.GetActiveTemplates()
	found := false
	for _, a := range active {
		if a.ID == "t_nofolder" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Template with FolderID=nil should be active by default")
	}

	engine.Start()

	// Submit nil task
	engine.SubmitTask(nil)

	// Submit paste_raw task
	var wg sync.WaitGroup
	wg.Add(1)
	engine.SubmitTask(&Task{
		Type: "paste_raw",
		Text: "Hello Raw",
		Callback: func(res any) {
			wg.Done()
		},
	})
	wg.Wait()

	// Submit custom task
	wg.Add(1)
	customRan := false
	engine.SubmitTask(&Task{
		Type: "custom",
		Callback: func(res any) {
			customRan = true
			wg.Done()
		},
	})
	wg.Wait()
	if !customRan {
		t.Fatal("Custom task callback was not executed")
	}

	// Submit replace task with UICallbackFillTemplate
	uiResult := "Custom UI Rendered Output"
	engine.UICallbackFillTemplate = func(t *core.Template, extra map[string]any) *string {
		return &uiResult
	}

	wg.Add(1)
	var replaceOut string
	engine.SubmitTask(&Task{
		Type:     "replace",
		Template: tNoFolder,
		Extra:    map[string]any{"force_form": true},
		Callback: func(res any) {
			if s, ok := res.(string); ok {
				replaceOut = s
			}
			wg.Done()
		},
	})
	wg.Wait()
	if replaceOut != uiResult {
		t.Fatalf("replace with UICallback want %q, got %q", uiResult, replaceOut)
	}

	// When UICallback returns nil (user cancelled modal)
	engine.UICallbackFillTemplate = func(t *core.Template, extra map[string]any) *string {
		return nil
	}
	engine.SubmitTask(&Task{
		Type:     "replace",
		Template: tNoFolder,
		Extra:    map[string]any{"force_form": true},
	})

	engine.Stop()

	// 8. TypeFlowApp Exit callback
	app := NewTypeFlowApp(storage, fmt.Sprintf("TypeFlow_Exit_%d", time.Now().UnixNano()))
	exitCalled := false
	app.OnExitCallback = func() {
		exitCalled = true
	}
	app.Exit()
	if !exitCalled {
		t.Fatal("app.Exit() should have invoked OnExitCallback")
	}
}

