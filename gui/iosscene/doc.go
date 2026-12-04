// Copyright (C) 2023-2026 Òscar Casajuana Alonso

// Package iosscene attaches Wails' window to the UIKit scene lifecycle on iOS,
// which the iOS 27 SDK requires (scene_ios.m), and makes its web view fill the
// screen and tells the page the safe area (webview_ios.m). Both are built only
// for iOS; this file keeps the package importable everywhere.
package iosscene
