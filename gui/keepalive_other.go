// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build !android

package main

// keepAliveService has no foreground service off Android: iOS only keeps the
// screen awake, and desktop doesn't use it.
func keepAliveService(bool, string) {}

// keepAliveUpdate has no notification to update off Android
func keepAliveUpdate(string) {}
