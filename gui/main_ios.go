// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build ios

package main

import "C"

// iosscene adds the links the app is opened with to Wails' scene delegate.
import "github.com/elboletaire/manga-downloader/gui/iosscene"

// init routes text shared through the iOS scene (iosscene) to the app.
func init() {
	nativeShared = iosscene.OnShared
}

// WailsIOSMain is called on a background thread once UIKit has launched, so the Go
// runtime doesn't race UIApplicationMain. Committed here: plain go build gets none
// of the overlay that wails3 generates.
//
//export WailsIOSMain
func WailsIOSMain() {
	main()
}
