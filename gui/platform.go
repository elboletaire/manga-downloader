// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import "runtime"

// hostOS is the OS the app runs on. A variable, so the tests can force the
// mobile paths on any machine.
var hostOS = runtime.GOOS

// platformName is the platform the window is told: "android", "ios" or "desktop"
func platformName() string {
	switch hostOS {
	case "android", "ios":
		return hostOS
	}

	return "desktop"
}

// isMobile is whether the app runs on a phone or tablet, where the desktop-only
// parts (folders, the browser, the Library) are left out
func isMobile() bool {
	return platformName() != "desktop"
}
