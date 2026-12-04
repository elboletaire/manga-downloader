// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build ios

package main

import "C"

// Attaches Wails' window to the UIScene lifecycle the iOS 27 SDK requires.
import _ "github.com/elboletaire/manga-downloader/gui/iosscene"

// WailsIOSMain is called by Wails' iOS app delegate once UIKit has launched,
// on a background thread, so the Go runtime doesn't race UIApplicationMain.
// It's the same export Wails' build overlay generates, committed here instead.
//
//export WailsIOSMain
func WailsIOSMain() {
	main()
}
