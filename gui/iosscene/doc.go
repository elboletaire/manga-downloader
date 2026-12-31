// Copyright (C) 2023-2026 Òscar Casajuana Alonso

// Package iosscene adds the links the app is opened with to Wails' UIKit scene
// and app delegates on iOS (scene_ios.m), sets the safe area on the page and
// keeps the web view's colours (webview_ios.m), and passes shared text to the
// app (shared.go). The native parts are built only for iOS; this file keeps the
// package importable everywhere.
package iosscene
