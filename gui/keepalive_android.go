// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build android

package main

import (
	"encoding/json"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// keepAliveService starts the foreground service with its notification text, or
// stops it
func keepAliveService(on bool, text string) {
	if !on {
		application.Android.StopForegroundService()
		return
	}
	payload, _ := json.Marshal(map[string]string{"title": keepAliveTitle, "text": text})
	application.Android.StartForegroundService(string(payload))
}

// keepAliveUpdate changes the running service's text. Wails has no call of its
// own for it, so the start carries "update", which the bridge reads as an update:
// it asks for no permission again.
func keepAliveUpdate(text string) {
	payload, _ := json.Marshal(map[string]any{"title": keepAliveTitle, "text": text, "update": true})
	application.Android.StartForegroundService(string(payload))
}
