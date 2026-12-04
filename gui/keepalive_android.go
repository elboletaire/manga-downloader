// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build android

package main

import (
	"encoding/json"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// keepAliveService starts the foreground service with its notification text, or
// stops it. Starting it again updates the notification in place.
func keepAliveService(on bool, text string) {
	if !on {
		application.Android.StopForegroundService()
		return
	}
	payload, _ := json.Marshal(map[string]string{"title": "Manga Downloader", "text": text})
	application.Android.StartForegroundService(string(payload))
}
