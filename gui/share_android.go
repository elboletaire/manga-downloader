// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build android

package main

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// shareAnswerTimeout bounds the wait for the bridge's answer; past it the call
// returns as it did before the answer existed
const shareAnswerTimeout = 2 * time.Second

var (
	shareRequests atomic.Int64
	// shareWaits holds the openFilesNative calls waiting for an answer, by request id
	shareWaits sync.Map
)

// shareFiles opens the share chooser with the files. Wails' own share takes
// only text and URLs, so the bridge's share reads "files" too (WailsBridge.java).
func shareFiles(paths []string) error {
	return shareJSON(map[string]any{"files": paths})
}

// openFilesNative asks the bridge to open the folder at folderURL (its "folder"
// key), and shares the files when it can't. With no files to share either, it
// waits for the bridge's answer, so a folder that nothing opens is refused.
func openFilesNative(folderURL string, files []string) error {
	payload := map[string]any{"folder": folderURL, "files": files}
	// with files the bridge's answer can't change the result, so don't wait
	if len(files) > 0 {
		return shareJSON(payload)
	}
	id := shareRequests.Add(1)
	answer := make(chan bool, 1)
	shareWaits.Store(id, answer)
	defer shareWaits.Delete(id)
	payload["id"] = id
	if err := shareJSON(payload); err != nil {
		return err
	}
	select {
	case opened := <-answer:
		if !opened {
			return uiErr("errors.nothingToShare", nil, nil)
		}
	case <-time.After(shareAnswerTimeout):
	}

	return nil
}

// deliverShareAnswer hands the bridge's "md:shareResult" ({"id", "opened"}) to
// the openFilesNative call that asked; a late or malformed answer is ignored.
func deliverShareAnswer(data any) {
	fields, ok := data.(map[string]any)
	if !ok {
		return
	}
	id, idOK := fields["id"].(float64)
	opened, openedOK := fields["opened"].(bool)
	if !idOK || !openedOK {
		return
	}
	if answer, ok := shareWaits.Load(int64(id)); ok {
		select {
		case answer.(chan bool) <- opened:
		default:
		}
	}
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
