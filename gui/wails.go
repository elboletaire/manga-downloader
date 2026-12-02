// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// wailsRuntime is the sink on top of Wails' runtime, the only file that calls
// it. Its app and window are set once the app starts; before that (and after
// Close) it drops events instead of calling into a window that isn't there.
type wailsRuntime struct {
	mu     sync.Mutex
	app    *application.App
	window *application.WebviewWindow
}

func (r *wailsRuntime) set(app *application.App, window *application.WebviewWindow) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.app = app
	r.window = window
}

// Close implements sink: the app is dropped, after which events are discarded
func (r *wailsRuntime) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.app = nil
	r.window = nil
}

func (r *wailsRuntime) get() (*application.App, *application.WebviewWindow) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.app, r.window
}

// Emit implements sink
func (r *wailsRuntime) Emit(event string, data any) {
	if app, _ := r.get(); app != nil {
		app.Event.Emit(event, data)
	}
}

// ChooseDirectory implements sink
func (r *wailsRuntime) ChooseDirectory(title, defaultDir string) (string, error) {
	app, window := r.get()
	if app == nil {
		return "", uiErr("errors.notReady", nil, nil)
	}

	dialog := app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		SetTitle(title).
		SetMessage(title).
		SetDirectory(defaultDir)
	if window != nil {
		dialog = dialog.AttachToWindow(window)
	}

	return dialog.PromptForSingleSelection()
}

// installMenu gives macOS the menu v2 had (App, Edit and Window). v3's default
// adds a View menu whose Reload (Cmd+R) the app doesn't want, and its App role
// adds About and Services, which v2 didn't have. Elsewhere no menu is set,
// which leaves the window menu-less.
func installMenu(app *application.App) {
	if runtime.GOOS != "darwin" {
		return
	}

	menu := application.NewMenu()
	appMenu := menu.AddSubmenu("Manga Downloader")
	appMenu.AddRole(application.Hide)
	appMenu.AddRole(application.HideOthers)
	appMenu.AddRole(application.UnHide)
	appMenu.AddSeparator()
	appMenu.AddRole(application.Quit)
	menu.AddRole(application.EditMenu)
	window := menu.AddSubmenu("Window")
	window.AddRole(application.Minimise)
	window.AddRole(application.Zoom)
	window.AddSeparator()
	window.AddRole(application.ToggleFullscreen)
	app.Menu.SetApplicationMenu(menu)
}
