// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build ios

package main

import "C"

// Attaches Wails' window to the UIScene lifecycle the iOS 27 SDK requires.
import _ "github.com/elboletaire/manga-downloader/gui/iosscene"

// WailsIOSMain is called on a background thread once UIKit has launched, so the Go
// runtime doesn't race UIApplicationMain. Committed here: plain go build gets none
// of the overlay that wails3 generates.
//
//export WailsIOSMain
func WailsIOSMain() {
	main()
}
