// Copyright (C) 2023-2026 Òscar Casajuana Alonso

// Command manga-downloader-gui is the desktop front end of the CLI. It lives
// in its own module so the webview's cgo and its platform libraries never
// reach the CLI's module; see the gui skill.
package main

import (
	"embed"
	"fmt"
	"log"
	"os"
	"slices"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/library"
	"github.com/elboletaire/manga-downloader/notice"
	"github.com/wailsapp/wails/v3/pkg/application"
	wailsevents "github.com/wailsapp/wails/v3/pkg/events"
)

// Version and Tag are set at link time by the release workflow (-X), the same
// way the CLI gets its version: Version is the short commit sha, Tag the
// release tag. Both stay at their defaults in a plain build.
var (
	Version = "dev"
	Tag     = ""
)

// assets is the built frontend. It's produced by `pnpm build` in frontend/,
// which make build/gui and the release workflow run before compiling.
//
//go:embed all:frontend/dist
var assets embed.FS

// appIcon is the window icon on Linux. It's the free-shape mark rather than
// the macOS tile, which would look like a box on a Linux taskbar. Windows and
// macOS take theirs from build/ at packaging time.
//
//go:embed build/linux/icon.png
var appIcon []byte

func main() {
	mobileEnv()
	// the Windows installer's privacy page runs this flag, so it returns before
	// any window or Wails app exists.
	if slices.Equal(os.Args[1:], []string{"--disable-update-check"}) {
		if err := runDisableUpdateCheck(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	rt := &wailsRuntime{}
	var app *App
	// notify is called from the download goroutines too, so it reads app
	// through the pointer set before the window opens. Warnings raised while
	// the options load come before that, hence the nil check.
	ctrl, prefsPath := newSession(func() {
		if app != nil {
			app.notify()
		}
	})
	app = newApp(ctrl, rt, prefsPath, Tag, versionString())

	wapp := application.New(application.Options{
		Name:       "Manga Downloader",
		Services:   []application.Service{boundService(app)},
		Assets:     application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		OnShutdown: app.shutdown,
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Linux: application.LinuxOptions{ProgramName: "manga-downloader-gui"},
		IOS: application.IOSOptions{
			BackgroundColour:          startupBackground(),
			DisableInputAccessoryView: true,
			DisableLinkPreview:        true,
			DisableInspectable:        iosDisableInspectable,
		},
	})
	installMenu(wapp)
	listenShared(wapp, app)
	if nativeShared != nil {
		nativeShared(app.receiveShared)
	}
	window := wapp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Manga Downloader",
		Width:            1100,
		Height:           760,
		MinWidth:         900,
		MinHeight:        600,
		BackgroundColour: startupBackground(),
		URL:              "/",
		Linux:            application.LinuxWindow{Icon: appIcon},
	})
	// set before Run, so the page's first calls find them in place
	app.quit = wapp.Quit
	rt.set(wapp, window)
	wapp.Event.OnApplicationEvent(wailsevents.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		app.start()
	})

	err := wapp.Run()
	// Closing the window on Windows posts a quit message and skips OnShutdown,
	// so shut down here too; shutdown is idempotent
	app.shutdown()
	browser.Close()
	if err != nil {
		log.Fatal(err)
	}
}

// nativeShared is set by the platforms that take shared text from native code
// (iOS, main_ios.go): it's given the app's receiver, which may be called at once
var nativeShared func(func(string))

// runDisableUpdateCheck resolves the config path the app uses and turns the
// update check off there
func runDisableUpdateCheck() error {
	path, err := guiConfigPath()
	if err != nil {
		return err
	}

	return disableUpdateCheck(path)
}

// boundService registers the methods of s with the window. Wails takes a bound
// call's error marshaler from the service, not from application.Options.
func boundService[T any](s *T) application.Service {
	return application.NewServiceWithOptions(s, application.ServiceOptions{MarshalError: marshalError})
}

// newSession returns the controller with the saved options applied, and the
// path they're saved at (empty when there is none). The controller is created
// first, so the warnings loading raises reach its log instead of stdout.
func newSession(notify func()) (*Controller, string) {
	settings := defaultSettings()
	ctrl := NewController(settings, notify)
	// the library is the series.yaml the CLI reads, in the same config folder
	if libPath, err := library.DefaultPath(); err == nil {
		ctrl.lib.path = libPath
	}

	prefsPath, err := guiConfigPath()
	if err != nil {
		// the window still works, the options just won't outlive this run
		notice.Warn("%v", err)
		return ctrl, ""
	}
	if err := loadOptions(prefsPath, settings); err != nil {
		notice.Warn("ignoring the saved options: %v", err)
	}
	// nothing else holds the controller yet, so it's set without the lock
	ctrl.prefs = loadPrefs(prefsPath)

	return ctrl, prefsPath
}

// versionString is what the window's About text shows: the tag when there is
// one, the build's version otherwise
func versionString() string {
	if Tag != "" {
		return Tag
	}

	return Version
}
