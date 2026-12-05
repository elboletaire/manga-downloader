// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build android

package main

import (
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// launched makes the app run once per process: Android calls the registered
// main again for every Activity it creates while the process lives on, and
// application.New returns the App that already ran.
var launched atomic.Bool

// In a c-shared build nothing calls main(), so it's registered here. Wails runs
// it in its own goroutine from nativeInit, so main() may block on Run.
func init() {
	application.RegisterAndroidMain(func() {
		if launched.CompareAndSwap(false, true) {
			main()
		}
	})
}
