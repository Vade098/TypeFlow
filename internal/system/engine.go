package system

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"typeflow/internal/core"
)

// Task represents an asynchronous operation processed by the engine worker.
type Task struct {
	Type            string // "replace", "paste_raw", "capture", "custom"
	Template        *core.Template
	Text            string
	BackspacesCount int
	Callback        func(res any)
	Extra           map[string]any
}

// TypeFlowEngine orchestrates storage, clipboard, keyboard hooks, and tasks.
type TypeFlowEngine struct {
	Storage          *core.Storage
	ClipboardManager *ClipboardManager
	Hook             *KeyboardHook
	TaskQueue        chan *Task

	InstantMode bool
	Delimiters  []string

	OnSearchHotkey        func()
	OnCaptureTemplate     func(t *core.Template)
	OnTemplateExpanded    func(t *core.Template, renderedText string)
	OnToggleFoldersHotkey func()
	UICallbackFillTemplate func(t *core.Template, extra map[string]any) *string

	isPaused   atomic.Bool
	isRunning  atomic.Bool
	stopWorker chan struct{}
	workerDone chan struct{}

	templates       []core.Template
	activeTemplates []core.Template
	folders         []core.Folder
	mu              sync.RWMutex
}

// NewTypeFlowEngine creates a new TypeFlowEngine instance.
func NewTypeFlowEngine(storage *core.Storage, cm *ClipboardManager) *TypeFlowEngine {
	if storage == nil {
		storage, _ = core.NewStorage("")
	}
	if cm == nil {
		cm = NewClipboardManager()
	}

	settings, _ := storage.LoadSettings()
	instantMode := settings.InstantMode
	if settings.DefaultPasteDelayMs > 0 {
		cm.DefaultPasteDelayMs = settings.DefaultPasteDelayMs
	}
	if settings.DefaultRestoreDelayMs > 0 {
		cm.DefaultRestoreDelayMs = settings.DefaultRestoreDelayMs
	}
	delimiters := settings.Delimiters
	if len(delimiters) == 0 {
		delimiters = []string{" ", "\t", "\n"}
	}

	engine := &TypeFlowEngine{
		Storage:          storage,
		ClipboardManager: cm,
		TaskQueue:        make(chan *Task, 64),
		InstantMode:      instantMode,
		Delimiters:       delimiters,
	}

	engine.Hook = NewKeyboardHook(
		engine.GetActiveTemplates,
		engine.onTriggerMatched,
		engine.onHotkeyReceived,
		instantMode,
		delimiters...,
	)

	engine.ReloadTemplates()
	return engine
}

// IsRunning returns whether the engine is running.
func (e *TypeFlowEngine) IsRunning() bool {
	return e.isRunning.Load()
}

// IsPaused returns whether template expansion is currently paused.
func (e *TypeFlowEngine) IsPaused() bool {
	return e.isPaused.Load()
}

// Pause pauses trigger expansion.
func (e *TypeFlowEngine) Pause() {
	e.isPaused.Store(true)
}

// Resume resumes trigger expansion.
func (e *TypeFlowEngine) Resume() {
	e.isPaused.Store(false)
}

// TogglePause toggles the paused state and returns the new state.
func (e *TypeFlowEngine) TogglePause() bool {
	newVal := !e.isPaused.Load()
	e.isPaused.Store(newVal)
	return newVal
}

// GetActiveTemplates returns templates eligible for auto-expansion.
func (e *TypeFlowEngine) GetActiveTemplates() []core.Template {
	if e.isPaused.Load() {
		return nil
	}
	e.mu.RLock()
	defer e.mu.RUnlock()

	res := make([]core.Template, len(e.activeTemplates))
	copy(res, e.activeTemplates)
	return res
}

// ReloadTemplates reloads folders and templates from storage and updates active templates.
func (e *TypeFlowEngine) ReloadTemplates() {
	e.mu.Lock()
	defer e.mu.Unlock()

	settings, err := e.Storage.LoadSettings()
	if err == nil {
		e.InstantMode = settings.InstantMode
		if e.ClipboardManager != nil {
			if settings.DefaultPasteDelayMs > 0 {
				e.ClipboardManager.DefaultPasteDelayMs = settings.DefaultPasteDelayMs
			}
			if settings.DefaultRestoreDelayMs > 0 {
				e.ClipboardManager.DefaultRestoreDelayMs = settings.DefaultRestoreDelayMs
			}
		}
		if len(settings.Delimiters) > 0 {
			e.Delimiters = settings.Delimiters
		}
		if e.Hook != nil {
			e.Hook.InstantMode = e.InstantMode
			delims := make(map[rune]bool)
			for _, d := range e.Delimiters {
				for _, r := range d {
					delims[r] = true
				}
			}
			e.Hook.Delimiters = delims
			e.Hook.SetHotkeys(settings.HotkeySearch, settings.HotkeyCapture, settings.HotkeyFolders)
		}
	}

	folders, _ := e.Storage.LoadFolders()
	templates, _ := e.Storage.LoadTemplates()

	folderMap := make(map[string]core.Folder, len(folders))
	for _, f := range folders {
		folderMap[f.ID] = f
	}

	isFolderEffectivelyEnabled := func(folderID string) bool {
		currID := &folderID
		visited := make(map[string]bool)
		for currID != nil && *currID != "" {
			if visited[*currID] {
				return false
			}
			visited[*currID] = true
			f, ok := folderMap[*currID]
			if !ok {
				return false
			}
			if !f.Enabled {
				return false
			}
			currID = f.ParentID
		}
		return true
	}

	var active []core.Template
	for _, t := range templates {
		if strings.TrimSpace(t.Trigger) == "" {
			continue
		}
		// Templates without folder are enabled by default
		if t.FolderID == nil || *t.FolderID == "" || isFolderEffectivelyEnabled(*t.FolderID) {
			active = append(active, t)
		}
	}

	e.folders = folders
	e.templates = templates
	e.activeTemplates = active

	if e.Hook != nil {
		e.Hook.SetActiveTemplates(active)
	}
}

// SubmitTask enqueues a task for background worker execution.
func (e *TypeFlowEngine) SubmitTask(task *Task) {
	if task == nil {
		return
	}
	e.TaskQueue <- task
}

// Start launches the engine worker thread and keyboard hook.
func (e *TypeFlowEngine) Start() {
	if e.isRunning.Swap(true) {
		return
	}

	e.ReloadTemplates()

	e.stopWorker = make(chan struct{})
	e.workerDone = make(chan struct{})

	go e.workerLoop()
	e.Hook.Start()
}

// Stop terminates the keyboard hook and worker thread.
func (e *TypeFlowEngine) Stop() {
	if !e.isRunning.Swap(false) {
		return
	}

	e.Hook.Stop()

	close(e.stopWorker)
	<-e.workerDone
}

// ToggleFolders toggles the enabled state of all non-inbox folders.
func (e *TypeFlowEngine) ToggleFolders() {
	if e.OnToggleFoldersHotkey != nil {
		e.OnToggleFoldersHotkey()
		return
	}

	folders, err := e.Storage.LoadFolders()
	if err != nil || len(folders) == 0 {
		return
	}

	var nonInboxIndices []int
	anyDisabled := false
	for i, f := range folders {
		lower := strings.ToLower(strings.TrimSpace(f.Name))
		if lower != "входящие" && lower != "inbox" {
			nonInboxIndices = append(nonInboxIndices, i)
			if !f.Enabled {
				anyDisabled = true
			}
		}
	}

	if len(nonInboxIndices) == 0 {
		return
	}

	// If any was disabled, enable all; else disable all
	for _, idx := range nonInboxIndices {
		folders[idx].Enabled = anyDisabled
	}

	_ = e.Storage.SaveFolders(folders)
	e.ReloadTemplates()
}

func (e *TypeFlowEngine) onTriggerMatched(t *core.Template, backspacesCount int) {
	if e.isPaused.Load() {
		return
	}
	targetHwnd := GetForegroundWindow()
	e.SubmitTask(&Task{
		Type:            "replace",
		Template:        t,
		BackspacesCount: backspacesCount,
		Extra: map[string]any{
			"target_hwnd": targetHwnd,
		},
	})
}

func (e *TypeFlowEngine) onHotkeyReceived(name string) {
	switch name {
	case "search":
		if e.OnSearchHotkey != nil {
			e.OnSearchHotkey()
		}
	case "capture":
		e.SubmitTask(&Task{Type: "capture"})
	case "toggle_folders":
		e.ToggleFolders()
	}
}

func (e *TypeFlowEngine) workerLoop() {
	defer close(e.workerDone)
	for {
		select {
		case <-e.stopWorker:
			return
		case task, ok := <-e.TaskQueue:
			if !ok || task == nil {
				return
			}
			e.executeTask(task)
		}
	}
}

func (e *TypeFlowEngine) executeTask(task *Task) {
	switch task.Type {
	case "replace":
		e.executeReplace(task)
	case "paste_raw":
		e.executePasteRaw(task)
	case "capture":
		e.executeCapture(task)
	case "custom":
		if task.Callback != nil {
			task.Callback(task)
		}
	}
}

func (e *TypeFlowEngine) executeReplace(task *Task) {
	if e.isPaused.Load() || task.Template == nil {
		return
	}

	tpl := task.Template

	// Erase trigger characters in active target window
	if task.BackspacesCount > 0 {
		SendBackspaces(task.BackspacesCount)
		time.Sleep(15 * time.Millisecond)
	}

	forceForm := false
	if task.Extra != nil {
		if ff, ok := task.Extra["force_form"].(bool); ok {
			forceForm = ff
		}
	}

	needsForm := forceForm
	if !needsForm {
		for _, b := range tpl.Blocks {
			switch b.Type {
			case "input", "radio", "matrix_checkbox", "matrix_radio", "calc":
				needsForm = true
			}
			if needsForm {
				break
			}
		}
	}

	var renderedText *string
	if needsForm && e.UICallbackFillTemplate != nil {
		renderedText = e.UICallbackFillTemplate(tpl, task.Extra)
	} else {
		out := core.RenderTemplate(tpl.Blocks, nil)
		renderedText = &out
	}

	if renderedText == nil {
		return
	}

	// Restore target window if provided
	if task.Extra != nil {
		if hwndVal, ok := task.Extra["target_hwnd"].(uintptr); ok && hwndVal != 0 {
			SetForegroundWindow(hwndVal)
			time.Sleep(50 * time.Millisecond)
		}
	}

	// Paste text via clipboard
	e.ClipboardManager.PasteText(
		*renderedText,
		true,
		e.ClipboardManager.DefaultRestoreDelayMs,
		e.ClipboardManager.DefaultPasteDelayMs,
	)

	// Record usage stats
	_ = e.Storage.RecordUsage(tpl.ID)

	if e.OnTemplateExpanded != nil {
		e.OnTemplateExpanded(tpl, *renderedText)
	}

	if task.Callback != nil {
		task.Callback(*renderedText)
	}
}

func (e *TypeFlowEngine) executePasteRaw(task *Task) {
	if task.Text == "" {
		return
	}

	e.ClipboardManager.PasteText(
		task.Text,
		true,
		e.ClipboardManager.DefaultRestoreDelayMs,
		e.ClipboardManager.DefaultPasteDelayMs,
	)

	if task.Callback != nil {
		task.Callback(task.Text)
	}
}

func (e *TypeFlowEngine) executeCapture(task *Task) {
	var captured string
	if task.Text != "" {
		captured = task.Text
	} else {
		prev, _ := e.ClipboardManager.GetText()

		// Force release modifier keys before sending Ctrl+C
		SendKeyEvent(VK_MENU, true)
		SendKeyEvent(VK_LMENU, true)
		SendKeyEvent(VK_RMENU, true)
		SendKeyEvent(VK_S, true)
		SendKeyEvent(VK_CONTROL, true)
		time.Sleep(40 * time.Millisecond)

		// Send Ctrl+C to copy selected text
		SendCopy(30)
		time.Sleep(100 * time.Millisecond)

		cText, ok := e.ClipboardManager.GetText()
		if !ok || strings.TrimSpace(cText) == "" || cText == prev {
			// Do NOT create template if empty or unchanged
			if task.Callback != nil {
				task.Callback(nil)
			}
			return
		}
		captured = cText
	}

	if strings.TrimSpace(captured) == "" {
		if task.Callback != nil {
			task.Callback(nil)
		}
		return
	}

	// Find or create "Входящие" folder
	folders, _ := e.Storage.LoadFolders()
	var inboxID string
	for _, f := range folders {
		lower := strings.ToLower(strings.TrimSpace(f.Name))
		if lower == "входящие" || lower == "inbox" {
			inboxID = f.ID
			break
		}
	}

	if inboxID == "" {
		newInbox := core.Folder{
			ID:        core.GenerateUUID(),
			Name:      "Входящие",
			ParentID:  nil,
			Enabled:   true,
			SortOrder: 0,
		}
		folders = append([]core.Folder{newInbox}, folders...)
		_ = e.Storage.SaveFolders(folders)
		inboxID = newInbox.ID
	}

	// Format title as "date-time" (DD.MM.YYYY-HH:MM:SS)
	title := time.Now().Format("02.01.2006-15:04:05")

	newTemplate := &core.Template{
		ID:       core.GenerateUUID(),
		Title:    title,
		FolderID: &inboxID,
		Trigger:  "",
		Blocks: []core.Block{
			{
				ID:      core.GenerateUUID(),
				Type:    "text",
				Content: captured,
			},
		},
		UpdatedAt: time.Now().Format(time.RFC3339),
	}

	_, _ = e.Storage.SaveTemplate(newTemplate)
	e.ReloadTemplates()

	if e.OnCaptureTemplate != nil {
		e.OnCaptureTemplate(newTemplate)
	}

	if task.Callback != nil {
		task.Callback(newTemplate)
	}
}
