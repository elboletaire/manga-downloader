// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// In a c-shared build nothing calls main(), so it's registered here. Wails runs
// it in its own goroutine from nativeInit, so main() may block on Run.
func init() {
	application.RegisterAndroidMain(main)
}
