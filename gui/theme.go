// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// The window's background shows until the page paints its own, so a dark
// system would flash the light colour first. These are the page's --bg in
// styles.css for each scheme; theme_test.go keeps them in step with that file.
var (
	lightBackground = application.RGBA{Red: 0xf4, Green: 0xf3, Blue: 0xf0, Alpha: 0xff}
	darkBackground  = application.RGBA{Red: 0x12, Green: 0x12, Blue: 0x14, Alpha: 0xff}
)

// startupBackground is the window's background for the system's theme as it
// is when the app starts. Wails sets the background once, so a theme changed
// while the app runs isn't followed by it (the page follows it).
func startupBackground() application.RGBA {
	if systemPrefersDark() {
		return darkBackground
	}

	return lightBackground
}
