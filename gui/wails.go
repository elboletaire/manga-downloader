// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// wailsRuntime is the sink on top of Wails' runtime, the only file that calls
// it. main sets its app and window before Run; before that (and after Close)
// it drops events instead of calling into a window that isn't there.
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

// OpenURL implements sink. The desktop browser's open command fails on iOS and
// Android, so a phone gets the platform's own link opener.
func (r *wailsRuntime) OpenURL(link string) error {
	app, _ := r.get()
	if app == nil {
		return uiErr("errors.notReady", nil, nil)
	}
	if isMobile() {
		application.Mobile.OpenURL(link)

		return nil
	}

	return app.Browser.OpenURL(link)
}

// Share implements sink. Wails' own share takes text and one URL, so the files
// go through shareFiles, which is per platform.
func (r *wailsRuntime) Share(paths []string) error {
	if !isMobile() {
		return uiErr("errors.shareDesktop", nil, nil)
	}

	return shareFiles(paths)
}

// OpenFiles implements sink through openFilesNative, per platform; refused on desktop.
func (r *wailsRuntime) OpenFiles(folderURL string, fallback []string) error {
	if !isMobile() {
		return uiErr("errors.filesDesktop", nil, nil)
	}

	return openFilesNative(folderURL, fallback)
}

// KeepAlive implements sink: the screen stays awake on both phones, and Android
// also runs its foreground service. Desktop does nothing.
func (r *wailsRuntime) KeepAlive(on bool, text string) {
	if !isMobile() {
		return
	}
	application.Mobile.SetKeepAwake(on)
	keepAliveService(on, text)
}

// KeepAliveText implements sink: a phone's running keep-alive shows the new text
func (r *wailsRuntime) KeepAliveText(text string) {
	if !isMobile() {
		return
	}
	keepAliveUpdate(text)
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

	dir, err := dialog.PromptForSingleSelection()
	// Windows reports a cancel as cfd's internal ErrorCancelled, known by its text
	if err != nil && err.Error() == "cancelled by user" {
		return "", nil
	}

	return dir, err
}

// listenShared hands the text Android's MainActivity emits as "md:sharedText"
// (`{"text": …}`) to the app; a malformed payload is ignored. The bridge's
// "md:shareResult" answers go to the Open in Files call waiting for them.
func listenShared(wapp *application.App, app *App) {
	wapp.Event.On("md:sharedText", func(e *application.CustomEvent) {
		data, ok := e.Data.(map[string]any)
		if !ok {
			return
		}
		if text, ok := data["text"].(string); ok {
			app.receiveShared(text)
		}
	})
	wapp.Event.On("md:shareResult", func(e *application.CustomEvent) {
		deliverShareAnswer(e.Data)
	})
}

// installMenu sets the macOS menu to App, Edit and Window. Wails' defaults add
// View > Reload (Cmd+R), About and Services, which the app leaves out.
// Elsewhere no menu is set.
func installMenu(app *application.App) {
	if runtime.GOOS != "darwin" || isMobile() {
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
