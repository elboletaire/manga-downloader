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
	return shareJSON(map[string]any{"files": paths})
}

// shareFilesForBooks is never reached: only iOS reports a share's outcome
func shareFilesForBooks(paths []string, _ uint64) error {
	return shareFiles(paths)
}

// openFilesNative asks the bridge to open the folder at folderURL (its "folder"
// key), and shares the files when it can't
func openFilesNative(folderURL string, files []string) error {
	return shareJSON(map[string]any{"folder": folderURL, "files": files})
}

// shareJSON hands the bridge's share its JSON payload
func shareJSON(payload map[string]any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	application.Mobile.Share(string(data))

	return nil
}
