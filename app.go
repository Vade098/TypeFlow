package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"typeflow/internal/core"
	"typeflow/internal/system"
)

// WailsApp manages application state and exposes JS bindings for Wails.
type WailsApp struct {
	ctx       context.Context
	systemApp *system.TypeFlowApp
	storage   *core.Storage
	popup     *PopupWindow

	triggerTargetHwnd      uintptr
	triggerResponseChan    chan *string
	currentTriggerTemplate *core.Template
	isModal                bool
	isQuitting             atomic.Bool
	sessionInserts         atomic.Int64
	currentMode            string
	lastMode               string
	launchedFromMain       bool
	isMainVisible          bool
	mu                     sync.Mutex
}

// NewWailsApp initializes the storage, system app, and Wails app wrapper.
func NewWailsApp() *WailsApp {
	storage, err := core.NewStorage("")
	if err != nil {
		panic(err)
	}

	_, _ = storage.SeedDefaultTemplatesIfEmpty()
	sysApp := system.NewTypeFlowApp(storage)

	app := &WailsApp{
		systemApp:     sysApp,
		storage:       storage,
		isMainVisible: false,
	}
	app.popup = NewPopupWindow(assets, app)

	// Connect hotkeys and tray callbacks from system layer to Wails window
	sysApp.OnOpenMain = func() { app.SwitchMode("main", nil) }
	sysApp.OnOpenSearch = func() { app.popup.ShowSearch(system.GetForegroundWindow()) }
	sysApp.OnOpenFolders = func() { app.popup.ShowFolders(system.GetForegroundWindow()) }
	sysApp.OnOpenStats = func() {
		app.SwitchMode("main", map[string]any{"open_modal": "modal-stats"})
	}
	sysApp.OnOpenSettings = func() {
		app.SwitchMode("main", map[string]any{"open_modal": "modal-settings"})
	}
	sysApp.OnExitCallback = func() {
		app.ExitApp()
	}

	// Connect interactive template expansion to popup window trigger form modal
	sysApp.Engine.UICallbackFillTemplate = func(t *core.Template, extra map[string]any) *string {
		var targetHwnd uintptr
		if extra != nil {
			if h, ok := extra["target_hwnd"].(uintptr); ok {
				targetHwnd = h
			}
		}
		app.mu.Lock()
		app.currentTriggerTemplate = t
		app.mu.Unlock()
		return app.popup.ShowTriggerFormModal(t, targetHwnd)
	}

	// Connect text capture callback (Ctrl+Alt+S)
	sysApp.Engine.OnCaptureTemplate = func(t *core.Template) {
		if sysApp.Tray != nil {
			sysApp.Tray.ShowBalloonSilent("TypeFlow", "Фрагмент сохранён во «Входящие»")
		}
		app.emitEvent("typeflow:templates_updated", t)
		app.emitEvent("typeflow:toast", map[string]any{
			"message": "Фрагмент сохранён во «Входящие»",
			"type":    "success",
		})
	}

	// Connect template expansion callback for session insert counter
	sysApp.Engine.OnTemplateExpanded = func(t *core.Template, renderedText string) {
		app.onTemplateInserted()
	}

	return app
}

func (a *WailsApp) onTemplateInserted() {
	a.sessionInserts.Add(1)
}

func (a *WailsApp) startup(ctx context.Context) {
	a.ctx = ctx
	a.popup.Start()
	a.systemApp.Start()

	if a.systemApp != nil && a.systemApp.Tray != nil {
		a.systemApp.Tray.ShowBalloonSilent("TypeFlow", "Запущен и готов к работе")
	}

	// Create daily backup in background after startup settles (with 7-day retention)
	go func() {
		time.Sleep(3 * time.Second)
		if st, err := a.storage.LoadSettings(); err == nil && st.BackupEnabled {
			_, _ = a.storage.CreateDailyBackup(false)
		}
	}()
	// Silent start: main window stays hidden in tray until user opens it.
}

func (a *WailsApp) domReady(ctx context.Context) {
	// Pre-configure main window geometry in background while hidden so first open has zero flicker
	settings, _ := a.storage.LoadSettings()
	w := 1366
	h := 768
	if settings.WindowMainGeometry != nil && settings.WindowMainGeometry.Width >= 400 {
		w = settings.WindowMainGeometry.Width
		h = settings.WindowMainGeometry.Height
	}
	runtime.WindowSetAlwaysOnTop(ctx, false)
	runtime.WindowSetSize(ctx, w, h)
	runtime.WindowCenter(ctx)
}

func (a *WailsApp) beforeClose(ctx context.Context) (prevent bool) {
	if !a.isQuitting.Load() {
		a.emitEvent("typeflow:flush_save", nil)
		a.mu.Lock()
		a.isMainVisible = false
		a.currentMode = ""
		a.mu.Unlock()
		if ctx != nil {
			runtime.WindowHide(ctx)
		}
		return true
	}
	return false
}

// ExitApp performs clean shutdown and terminates the process.
func (a *WailsApp) ExitApp() {
	if !a.isQuitting.CompareAndSwap(false, true) {
		return
	}

	if a.systemApp != nil && a.systemApp.Tray != nil {
		a.systemApp.Tray.DeleteIcon()
	}

	go func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			if a.systemApp != nil {
				a.systemApp.Stop()
			}
			if a.popup != nil {
				shutCtx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
				defer cancel()
				a.popup.Stop(shutCtx)
			}
		}()

		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}

		if a.ctx != nil {
			runtime.Quit(a.ctx)
		}
		time.Sleep(500 * time.Millisecond)
		os.Exit(0)
	}()
}

func (a *WailsApp) shutdown(ctx context.Context) {
	if a.systemApp != nil {
		a.systemApp.Stop()
	}
	if a.popup != nil {
		shutCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		defer cancel()
		a.popup.Stop(shutCtx)
	}
}

// ----------------------------------------------------
// Single-Window Mode Switching
// ----------------------------------------------------

// SwitchMode displays the main window or routes popups to popup window.
func (a *WailsApp) SwitchMode(mode string, data any) {
	if a.ctx == nil {
		return
	}

	if mode != "main" {
		targetHwnd := system.GetForegroundWindow()
		switch mode {
		case "palette":
			a.popup.ShowSearch(targetHwnd)
		case "folders":
			a.popup.ShowFolders(targetHwnd)
		case "trigger":
			if tpl, ok := data.(*core.Template); ok {
				go a.popup.ShowTriggerFormModal(tpl, targetHwnd)
			}
		}
		return
	}

	a.mu.Lock()
	a.isMainVisible = true
	a.currentMode = "main"
	a.mu.Unlock()

	settings, _ := a.storage.LoadSettings()
	w := 1366
	h := 768
	if settings.WindowMainGeometry != nil && settings.WindowMainGeometry.Width >= 400 {
		w = settings.WindowMainGeometry.Width
		h = settings.WindowMainGeometry.Height
	}
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
	runtime.WindowSetSize(a.ctx, w, h)
	runtime.WindowCenter(a.ctx)
	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)

	a.emitEvent("typeflow:mode", map[string]any{
		"mode":       "main",
		"data":       data,
		"as_overlay": false,
	})

	go func() {
		time.Sleep(30 * time.Millisecond)
		hwnd := system.GetForegroundWindow()
		if hwnd != 0 {
			system.SetForegroundWindow(hwnd)
		}
	}()
}

// HideWindow hides the main window.
func (a *WailsApp) HideWindow() bool {
	a.emitEvent("typeflow:flush_save", nil)
	a.mu.Lock()
	a.isMainVisible = false
	a.currentMode = ""
	a.mu.Unlock()

	if a.ctx != nil {
		runtime.WindowHide(a.ctx)
	}
	return true
}

// ----------------------------------------------------
// Public API Methods (Exposed to JavaScript)
// ----------------------------------------------------

// GetInitialData returns all folders, templates, settings, and stats on app startup.
func (a *WailsApp) GetInitialData() (map[string]any, error) {
	folders, err := a.storage.LoadFolders()
	if err != nil {
		return nil, err
	}
	templates, err := a.storage.LoadTemplates()
	if err != nil {
		return nil, err
	}
	settings, err := a.storage.LoadSettings()
	if err != nil {
		return nil, err
	}
	stats, err := a.storage.LoadStats()
	if err != nil {
		return nil, err
	}
	isPaused := a.systemApp.Engine.IsPaused()

	return map[string]any{
		"folders":   folders,
		"templates": templates,
		"settings":  settings,
		"stats":     stats,
		"status": map[string]any{
			"is_paused":       isPaused,
			"total_templates": len(templates),
			"total_folders":   len(folders),
		},
	}, nil
}

// GetStatus returns the current status of trigger expansion.
func (a *WailsApp) GetStatus() map[string]any {
	isPaused := a.systemApp.Engine.IsPaused()
	activeTemplates := len(a.systemApp.Engine.GetActiveTemplates())
	templates, _ := a.storage.LoadTemplates()
	return map[string]any{
		"is_paused":        isPaused,
		"active_templates": activeTemplates,
		"total_templates":  len(templates),
	}
}

// TogglePause toggles template expansion pause state.
func (a *WailsApp) TogglePause() bool {
	return a.systemApp.TogglePause()
}

// MatchesSearch checks if target contains query across keyboard layouts.
func (a *WailsApp) MatchesSearch(query, target string) bool {
	return system.MatchesSearch(query, target)
}

// ----------------------------------------------------
// Folders Management
// ----------------------------------------------------

func (a *WailsApp) GetFolders() ([]core.Folder, error) {
	return a.storage.LoadFolders()
}

func (a *WailsApp) SaveFolder(folder core.Folder) (core.Folder, error) {
	folders, err := a.storage.LoadFolders()
	if err != nil {
		return folder, err
	}

	found := false
	for i := range folders {
		if folders[i].ID == folder.ID {
			folders[i] = folder
			found = true
			break
		}
	}
	if !found {
		if folder.ID == "" {
			folder.ID = core.GenerateUUID()
		}
		folders = append(folders, folder)
	}

	if err := a.storage.SaveFolders(folders); err != nil {
		return folder, err
	}
	a.systemApp.Engine.ReloadTemplates()
	return folder, nil
}

func (a *WailsApp) DeleteFolder(id string) (bool, error) {
	folders, err := a.storage.LoadFolders()
	if err != nil {
		return false, err
	}
	var remaining []core.Folder
	for _, f := range folders {
		if f.ID != id {
			remaining = append(remaining, f)
		}
	}
	if len(remaining) == len(folders) {
		return false, nil
	}
	if err := a.storage.SaveFolders(remaining); err != nil {
		return false, err
	}
	a.systemApp.Engine.ReloadTemplates()
	return true, nil
}

func (a *WailsApp) RenameFolder(id, name string) (*core.Folder, error) {
	f, err := a.storage.RenameFolder(id, name)
	if err == nil {
		a.systemApp.Engine.ReloadTemplates()
	}
	return f, err
}

// SetFolderTriggerKey sets trigger_key on the folder, all its subfolders, and all templates inside them.
func (a *WailsApp) SetFolderTriggerKey(folderID, triggerKey string) (int, error) {
	folders, err := a.storage.LoadFolders()
	if err != nil {
		return 0, err
	}

	targetFolderIDs := map[string]bool{folderID: true}
	found := false
	for i := range folders {
		if folders[i].ID == folderID {
			found = true
			break
		}
	}
	if !found {
		return 0, fmt.Errorf("folder not found: %s", folderID)
	}

	// Collect all descendant subfolders recursively
	changed := true
	for changed {
		changed = false
		for _, f := range folders {
			if f.ParentID != nil && targetFolderIDs[*f.ParentID] && !targetFolderIDs[f.ID] {
				targetFolderIDs[f.ID] = true
				changed = true
			}
		}
	}

	for i := range folders {
		if targetFolderIDs[folders[i].ID] {
			folders[i].TriggerKey = triggerKey
		}
	}
	if err := a.storage.SaveFolders(folders); err != nil {
		return 0, err
	}

	templates, err := a.storage.LoadTemplates()
	if err != nil {
		return 0, err
	}
	updated := 0
	for i := range templates {
		if templates[i].FolderID != nil && targetFolderIDs[*templates[i].FolderID] {
			templates[i].TriggerKey = triggerKey
			if _, err := a.storage.SaveTemplate(&templates[i]); err == nil {
				updated++
			}
		}
	}
	a.systemApp.Engine.ReloadTemplates()
	return updated, nil
}

func (a *WailsApp) DeleteFolderAdvanced(id string, deleteTemplates bool, moveToFolderID string) (bool, error) {
	var moveTarget *string
	if moveToFolderID != "" {
		moveTarget = &moveToFolderID
	}
	err := a.storage.DeleteFolderAdvanced(id, deleteTemplates, moveTarget)
	if err != nil {
		return false, err
	}
	a.systemApp.Engine.ReloadTemplates()
	return true, nil
}

// SetFolderCollapsedByDefault sets collapsed_by_default on a single folder (root or subfolder).
func (a *WailsApp) SetFolderCollapsedByDefault(folderID string, collapsed bool) (bool, error) {
	folders, err := a.storage.LoadFolders()
	if err != nil {
		return false, err
	}
	found := false
	for i := range folders {
		if folders[i].ID == folderID {
			folders[i].CollapsedByDefault = collapsed
			found = true
			break
		}
	}
	if !found {
		return false, fmt.Errorf("folder not found: %s", folderID)
	}
	if err := a.storage.SaveFolders(folders); err != nil {
		return false, err
	}
	return true, nil
}

func (a *WailsApp) ToggleFolder(id string, enabled bool) (bool, error) {
	folders, err := a.storage.LoadFolders()
	if err != nil {
		return false, err
	}

	targets := make(map[string]bool)
	targets[id] = true

	// Iteratively collect all descendant IDs
	changed := true
	for changed {
		changed = false
		for _, f := range folders {
			if f.ParentID != nil && targets[*f.ParentID] && !targets[f.ID] {
				targets[f.ID] = true
				changed = true
			}
		}
	}

	for i := range folders {
		if targets[folders[i].ID] {
			folders[i].Enabled = enabled
		}
	}

	if err := a.storage.SaveFolders(folders); err != nil {
		return false, err
	}
	a.systemApp.Engine.ReloadTemplates()
	a.emitEvent("typeflow:folders_updated", folders)
	return true, nil
}

func (a *WailsApp) ToggleAllFolders(enabled bool) (bool, error) {
	folders, err := a.storage.LoadFolders()
	if err != nil {
		return false, err
	}
	for i := range folders {
		lower := strings.ToLower(strings.TrimSpace(folders[i].Name))
		if lower != "входящие" && lower != "inbox" {
			folders[i].Enabled = enabled
		}
	}
	if err := a.storage.SaveFolders(folders); err != nil {
		return false, err
	}
	a.systemApp.Engine.ReloadTemplates()
	a.emitEvent("typeflow:folders_updated", folders)
	return true, nil
}

// ----------------------------------------------------
// Templates Management
// ----------------------------------------------------

func (a *WailsApp) GetTemplates() ([]core.Template, error) {
	return a.storage.LoadTemplates()
}

func (a *WailsApp) GetTemplate(id string) (*core.Template, error) {
	return a.storage.LoadTemplate(id)
}

func (a *WailsApp) SaveTemplate(tpl core.Template) (core.Template, error) {
	saved, err := a.storage.SaveTemplate(&tpl)
	if err != nil {
		return tpl, err
	}
	a.systemApp.Engine.ReloadTemplates()
	return *saved, nil
}

func (a *WailsApp) DeleteTemplate(id string) (bool, error) {
	err := a.storage.DeleteTemplate(id, true)
	if err != nil {
		return false, err
	}
	a.systemApp.Engine.ReloadTemplates()
	return true, nil
}

func (a *WailsApp) GetTrash() ([]core.Template, error) {
	return a.storage.ListTrash()
}

func (a *WailsApp) RestoreTemplate(id string) (bool, error) {
	if err := a.storage.RestoreTemplate(id); err != nil {
		return false, err
	}
	a.systemApp.Engine.ReloadTemplates()
	return true, nil
}

func (a *WailsApp) EmptyTrash() (int, error) {
	return a.storage.EmptyTrash()
}

func (a *WailsApp) GetCalcPresets() ([]core.CalcPreset, error) {
	return a.storage.LoadCalcPresets()
}

func (a *WailsApp) SaveCalcPreset(preset core.CalcPreset) (core.CalcPreset, error) {
	return a.storage.SaveCalcPreset(preset)
}

func (a *WailsApp) DeleteCalcPreset(id string) (bool, error) {
	if err := a.storage.DeleteCalcPreset(id); err != nil {
		return false, err
	}
	return true, nil
}

func (a *WailsApp) GetScalePresets() ([]core.ScalePreset, error) {
	return a.storage.LoadScalePresets()
}

func (a *WailsApp) SaveScalePreset(preset core.ScalePreset) (core.ScalePreset, error) {
	return a.storage.SaveScalePreset(preset)
}

func (a *WailsApp) DeleteScalePreset(id string) (bool, error) {
	if err := a.storage.DeleteScalePreset(id); err != nil {
		return false, err
	}
	return true, nil
}

func (a *WailsApp) DuplicateTemplate(id string) (*core.Template, error) {
	tpl, err := a.storage.DuplicateTemplate(id)
	if err != nil {
		return nil, err
	}
	a.systemApp.Engine.ReloadTemplates()
	return tpl, nil
}

func (a *WailsApp) RenameTemplate(id, title string) (*core.Template, error) {
	tpl, err := a.storage.RenameTemplate(id, title)
	if err != nil {
		return nil, err
	}
	a.systemApp.Engine.ReloadTemplates()
	return tpl, nil
}

func (a *WailsApp) MoveTemplate(id, folderID string) (*core.Template, error) {
	var target *string
	if folderID != "" {
		target = &folderID
	}
	tpl, err := a.storage.MoveTemplate(id, target)
	if err != nil {
		return nil, err
	}
	a.systemApp.Engine.ReloadTemplates()
	return tpl, nil
}

// ----------------------------------------------------
// Rendering & Calculations
// ----------------------------------------------------

func (a *WailsApp) RenderTemplatePreview(blocksData []any, values map[string]any) (string, error) {
	bytes, err := json.Marshal(blocksData)
	if err != nil {
		return "", err
	}
	var blocks []core.Block
	if err := json.Unmarshal(bytes, &blocks); err != nil {
		return "", err
	}
	return core.RenderTemplate(blocks, values), nil
}

func (a *WailsApp) CalculateField(target string, values map[string]any, precision int) map[string]any {
	precPtr := &precision
	num, err := core.Calculate(target, values, precPtr)
	if err != nil {
		return map[string]any{"numeric": 0.0, "formatted": "0.00"}
	}
	var formatted string
	if precision <= 0 {
		formatted = fmt.Sprintf("%d", int(math.Round(num)))
	} else {
		formatted = fmt.Sprintf("%.*f", precision, num)
	}
	return map[string]any{"numeric": num, "formatted": formatted}
}

func (a *WailsApp) CalculateTemplateField(blocksData []any, target string, values map[string]any, precision int) map[string]any {
	bytes, err := json.Marshal(blocksData)
	if err != nil {
		return a.CalculateField(target, values, precision)
	}
	var blocks []core.Block
	if err := json.Unmarshal(bytes, &blocks); err != nil {
		return a.CalculateField(target, values, precision)
	}
	ctx := core.EvaluateTemplateContext(blocks, values)
	resolvedTarget := target
	if strings.Contains(resolvedTarget, "{") {
		resolvedTarget = core.SubstituteVariables(resolvedTarget, ctx)
	}
	return a.CalculateField(resolvedTarget, ctx, precision)
}

// ----------------------------------------------------
// Trigger Form & Palette Coordination
// ----------------------------------------------------

func (a *WailsApp) GetCurrentTriggerTemplate() *core.Template {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.currentTriggerTemplate
}

func (a *WailsApp) OpenTriggerForm(templateID string) bool {
	tpl, err := a.storage.LoadTemplate(templateID)
	if err != nil || tpl == nil {
		return false
	}
	targetHwnd := system.GetForegroundWindow()
	a.mu.Lock()
	a.currentTriggerTemplate = tpl
	a.mu.Unlock()
	go func() {
		res := a.popup.ShowTriggerFormModal(tpl, targetHwnd)
		if res != nil {
			a.systemApp.ClipboardManager.SetFormattedOrPlainText(*res)
			a.emitEvent("typeflow:toast", map[string]any{
				"message": "Результат скопирован в буфер обмена",
				"type":    "success",
			})
		}
	}()
	return true
}

func (a *WailsApp) emitEvent(eventName string, data any) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, eventName, data)
	}
	if a.popup != nil {
		a.popup.Emit(eventName, data)
	}
}

func (a *WailsApp) SubmitTriggerForm(renderedText string) bool {
	a.popup.Submit(renderedText)
	return true
}

func (a *WailsApp) CancelTriggerForm() bool {
	a.popup.Hide()
	return true
}

func (a *WailsApp) LaunchPaletteTemplate(templateID string) bool {
	tpl, err := a.storage.LoadTemplate(templateID)
	if err != nil || tpl == nil {
		return false
	}

	hasInteractive := false
	for _, b := range tpl.Blocks {
		switch b.Type {
		case "input", "radio", "matrix_checkbox", "matrix_radio", "calc":
			hasInteractive = true
		}
		if hasInteractive {
			break
		}
	}

	targetHwnd := a.popup.GetTargetHwnd()

	if hasInteractive {
		go func() {
			res := a.popup.ShowTriggerFormModal(tpl, targetHwnd)
			if res != nil && *res != "" {
				if targetHwnd != 0 {
					system.SetForegroundWindow(targetHwnd)
					time.Sleep(50 * time.Millisecond)
				}
				a.systemApp.ClipboardManager.PasteText(
					*res,
					true,
					a.systemApp.ClipboardManager.DefaultRestoreDelayMs,
					a.systemApp.ClipboardManager.DefaultPasteDelayMs,
				)
				_ = a.storage.RecordUsage(tpl.ID)
				a.onTemplateInserted()
			}
		}()
	} else {
		a.popup.Hide()
		rendered := core.RenderTemplate(tpl.Blocks, nil)
		if targetHwnd != 0 {
			system.SetForegroundWindow(targetHwnd)
			time.Sleep(50 * time.Millisecond)
		}
		a.systemApp.ClipboardManager.PasteText(
			rendered,
			true,
			a.systemApp.ClipboardManager.DefaultRestoreDelayMs,
			a.systemApp.ClipboardManager.DefaultPasteDelayMs,
		)
		_ = a.storage.RecordUsage(tpl.ID)
		a.onTemplateInserted()
	}
	return true
}

func (a *WailsApp) OpenPalette() bool {
	a.popup.ShowSearch(system.GetForegroundWindow())
	return true
}

func (a *WailsApp) OpenFolders() bool {
	a.popup.ShowFolders(system.GetForegroundWindow())
	return true
}

func (a *WailsApp) OpenMain() bool {
	a.SwitchMode("main", nil)
	return true
}

func (a *WailsApp) CloseWindow(windowName string) bool {
	switch windowName {
	case "main":
		a.mu.Lock()
		a.isMainVisible = false
		a.currentMode = ""
		a.mu.Unlock()
		if a.ctx != nil {
			runtime.WindowHide(a.ctx)
		}
		return true
	default:
		a.popup.Hide()
		return true
	}
}

// ----------------------------------------------------
// Settings, Statistics & Import/Export
// ----------------------------------------------------

func (a *WailsApp) GetSettings() (core.Settings, error) {
	return a.storage.LoadSettings()
}

func (a *WailsApp) SaveSettings(settings core.Settings) (bool, error) {
	existing, err := a.storage.LoadSettings()
	if err == nil {
		if settings.Theme == "" {
			settings.Theme = existing.Theme
		}
		if settings.FontSize == 0 {
			settings.FontSize = existing.FontSize
		}
		if settings.HotkeyToggle == "" {
			settings.HotkeyToggle = existing.HotkeyToggle
		}
		if settings.HotkeySearch == "" {
			settings.HotkeySearch = existing.HotkeySearch
		}
		if settings.HotkeyCapture == "" {
			settings.HotkeyCapture = existing.HotkeyCapture
		}
		if settings.HotkeyFolders == "" {
			settings.HotkeyFolders = existing.HotkeyFolders
		}
		if settings.BackupKeepDays <= 0 {
			settings.BackupKeepDays = existing.BackupKeepDays
		}
		if len(settings.Delimiters) == 0 {
			settings.Delimiters = existing.Delimiters
		}
		if settings.FormPreviewMode == "" {
			settings.FormPreviewMode = existing.FormPreviewMode
		}
		if settings.FormPreviewWidth == 0 {
			settings.FormPreviewWidth = existing.FormPreviewWidth
		}
		if settings.FormPreviewHeight == 0 {
			settings.FormPreviewHeight = existing.FormPreviewHeight
		}
		if settings.WindowMainGeometry == nil {
			settings.WindowMainGeometry = existing.WindowMainGeometry
		}
		if settings.WindowTriggerGeometry == nil {
			settings.WindowTriggerGeometry = existing.WindowTriggerGeometry
		}
	}
	if settings.DefaultPasteDelayMs <= 0 {
		if existing.DefaultPasteDelayMs > 0 {
			settings.DefaultPasteDelayMs = existing.DefaultPasteDelayMs
		} else {
			settings.DefaultPasteDelayMs = 15
		}
	}
	if settings.DefaultRestoreDelayMs <= 0 {
		if existing.DefaultRestoreDelayMs > 0 {
			settings.DefaultRestoreDelayMs = existing.DefaultRestoreDelayMs
		} else {
			settings.DefaultRestoreDelayMs = 120
		}
	}

	if err := a.storage.SaveSettings(settings); err != nil {
		return false, err
	}
	a.systemApp.Engine.InstantMode = settings.InstantMode
	if a.systemApp.ClipboardManager != nil {
		a.systemApp.ClipboardManager.DefaultPasteDelayMs = settings.DefaultPasteDelayMs
		a.systemApp.ClipboardManager.DefaultRestoreDelayMs = settings.DefaultRestoreDelayMs
	}
	if len(settings.Delimiters) > 0 {
		a.systemApp.Engine.Delimiters = settings.Delimiters
	}
	a.systemApp.Engine.ReloadTemplates()
	a.emitEvent("typeflow:settings_updated", settings)
	return true, nil
}

func (a *WailsApp) GetStats() (core.Stats, error) {
	return a.storage.LoadStats()
}

func (a *WailsApp) ResetStats() (bool, error) {
	err := a.storage.SaveStats(core.Stats{
		TotalInserts:   0,
		TemplatesUsage: make(map[string]int),
		DailyUsage:     make(map[string]int),
	})
	return err == nil, err
}

func (a *WailsApp) ExportData() (string, error) {
	folders, err := a.storage.LoadFolders()
	if err != nil {
		return "", err
	}
	templates, err := a.storage.LoadTemplates()
	if err != nil {
		return "", err
	}

	data := map[string]any{
		"version":   "1.0",
		"folders":   folders,
		"templates": templates,
	}

	bytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func (a *WailsApp) ImportData(jsonStr string) (bool, error) {
	var data struct {
		Folders   []core.Folder   `json:"folders"`
		Templates []core.Template `json:"templates"`
	}
	if err := json.Unmarshal([]byte(jsonStr), &data); err != nil {
		return false, err
	}

	if len(data.Folders) > 0 {
		_ = a.storage.SaveFolders(data.Folders)
	}
	if len(data.Templates) > 0 {
		for i := range data.Templates {
			_, _ = a.storage.SaveTemplate(&data.Templates[i])
		}
	}
	a.systemApp.Engine.ReloadTemplates()
	return true, nil
}

func (a *WailsApp) ImportPhraseExpressData(content, title, trigger, folderID string) (*core.Template, error) {
	var fID *string
	if folderID != "" {
		fID = &folderID
	}
	tpl := core.ImportPhraseExpress(content, title, trigger, fID, "")
	if tpl == nil {
		return nil, fmt.Errorf("failed to parse PhraseExpress syntax")
	}

	saved, err := a.storage.SaveTemplate(tpl)
	if err != nil {
		return nil, err
	}
	a.systemApp.Engine.ReloadTemplates()
	return saved, nil
}

func (a *WailsApp) OpenPhraseFileDialog() (map[string]string, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("context not ready")
	}

	filePath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Выберите файл PhraseExpress (.txt)",
		Filters: []runtime.FileFilter{
			{DisplayName: "Файлы шаблонов (*.txt)", Pattern: "*.txt"},
			{DisplayName: "Все файлы (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil || filePath == "" {
		return nil, err
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	return map[string]string{
		"path":     filePath,
		"filename": filepath.Base(filePath),
		"content":  string(data),
	}, nil
}

func (a *WailsApp) CopyToClipboard(text string) bool {
	return a.systemApp.ClipboardManager.SetFormattedOrPlainText(text)
}

func (a *WailsApp) PasteText(text string, targetHwnd uintptr) bool {
	if targetHwnd != 0 {
		system.SetForegroundWindow(targetHwnd)
	}
	return a.systemApp.ClipboardManager.PasteText(
		text,
		true,
		a.systemApp.ClipboardManager.DefaultRestoreDelayMs,
		a.systemApp.ClipboardManager.DefaultPasteDelayMs,
	)
}

// ----------------------------------------------------
// Notes & Note Images API
// ----------------------------------------------------

func (a *WailsApp) GetNotes() ([]core.Note, error) {
	return a.storage.LoadNotes()
}

func (a *WailsApp) SaveNote(note core.Note) (core.Note, error) {
	saved, err := a.storage.SaveNote(note)
	if err != nil {
		return core.Note{}, err
	}
	a.emitEvent("typeflow:notes_updated", saved)
	return saved, nil
}

func (a *WailsApp) DeleteNote(id string) (bool, error) {
	ok, err := a.storage.DeleteNote(id)
	if err != nil {
		return false, err
	}
	a.emitEvent("typeflow:notes_updated", id)
	return ok, nil
}

func (a *WailsApp) SaveNoteImage(filename, base64Data string) (string, error) {
	return a.storage.SaveNoteImage(filename, base64Data)
}

func (a *WailsApp) GetNoteImageDataURL(filename string) (string, error) {
	return a.storage.GetNoteImageDataURL(filename)
}
