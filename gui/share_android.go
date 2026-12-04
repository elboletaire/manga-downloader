// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build android

package main

import (
	"encoding/json"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// shareFiles opens the share chooser with the files. Wails' own share takes
// only text and URLs, so the bridge's share reads "files" too (WailsBridge.java).
func shareFiles(paths []string) error {
	payload, err := json.Marshal(map[string][]string{"files": paths})
	if err != nil {
		return err
	}
	application.Mobile.Share(string(payload))

	return nil
}
