package system

import (
	"typeflow/internal/core"
)

// TypeFlowApp orchestrates the system layer: single instance mutex, engine, tray, and callbacks.
type TypeFlowApp struct {
	Storage          *core.Storage
	SingleInstance   *SingleInstanceMutex
	ClipboardManager *ClipboardManager
	Engine           *TypeFlowEngine
	Tray             *SystemTray

	OnOpenMain     func()
	OnOpenSearch   func()
	OnOpenFolders  func()
	OnOpenStats    func()
	OnOpenSettings func()
	OnExitCallback func()
}

// NewTypeFlowApp creates a new TypeFlowApp coordinator instance.
func NewTypeFlowApp(storage *core.Storage, mutexName ...string) *TypeFlowApp {
	if storage == nil {
		storage, _ = core.NewStorage("")
	}

	mName := "TypeFlow_SingleInstance_Mutex_Global"
	if len(mutexName) > 0 && mutexName[0] != "" {
		mName = mutexName[0]
	}

	cm := NewClipboardManager()
	engine := NewTypeFlowEngine(storage, cm)

	app := &TypeFlowApp{
		Storage:          storage,
		SingleInstance:   NewSingleInstanceMutex(mName),
		ClipboardManager: cm,
		Engine:           engine,
	}

	// Connect engine hotkeys to app methods
	engine.OnSearchHotkey = app.OpenSearch
	engine.OnToggleFoldersHotkey = app.OpenFolders

	// Create Tray Menu
	trayMenu := &SystemTrayMenu{
		OnOpen:        app.OpenMain,
		OnSearch:      app.OpenSearch,
		OnFolders:     app.OpenFolders,
		OnStats:       app.OpenStats,
		OnSettings:    app.OpenSettings,
		OnTogglePause: func() { _ = app.TogglePause() },
		OnExit:        app.Exit,
	}

	app.Tray = NewSystemTray(trayMenu)
	return app
}

// Start acquires the single-instance mutex and starts the engine and system tray.
// Returns false if another instance is already running.
func (a *TypeFlowApp) Start() bool {
	if !a.SingleInstance.Acquire() {
		return false
	}

	a.Engine.Start()
	a.Tray.Start()
	return true
}

// Stop gracefully shuts down tray, engine, and releases single-instance mutex.
func (a *TypeFlowApp) Stop() {
	if a.Tray != nil {
		a.Tray.Stop()
	}
	if a.Engine != nil {
		a.Engine.Stop()
	}
	if a.SingleInstance != nil {
		a.SingleInstance.Release()
	}
}

// OpenMain calls the OnOpenMain callback if set.
func (a *TypeFlowApp) OpenMain() {
	if a.OnOpenMain != nil {
		a.OnOpenMain()
	}
}

// OpenSearch calls the OnOpenSearch callback if set.
func (a *TypeFlowApp) OpenSearch() {
	if a.OnOpenSearch != nil {
		a.OnOpenSearch()
	}
}

// OpenFolders calls the OnOpenFolders callback if set.
func (a *TypeFlowApp) OpenFolders() {
	if a.OnOpenFolders != nil {
		a.OnOpenFolders()
	}
}

// OpenStats calls the OnOpenStats callback if set.
func (a *TypeFlowApp) OpenStats() {
	if a.OnOpenStats != nil {
		a.OnOpenStats()
	}
}

// OpenSettings calls the OnOpenSettings callback if set.
func (a *TypeFlowApp) OpenSettings() {
	if a.OnOpenSettings != nil {
		a.OnOpenSettings()
	}
}

// TogglePause toggles template expansion paused state and updates tray tooltip.
func (a *TypeFlowApp) TogglePause() bool {
	paused := a.Engine.TogglePause()
	a.Tray.SetPaused(paused)
	if paused {
		a.Tray.UpdateTooltip("TypeFlow (Приостановлен)")
	} else {
		a.Tray.UpdateTooltip("TypeFlow")
	}
	return paused
}

// Exit stops the application and triggers OnExitCallback.
func (a *TypeFlowApp) Exit() {
	a.Stop()
	if a.OnExitCallback != nil {
		a.OnExitCallback()
	}
}
