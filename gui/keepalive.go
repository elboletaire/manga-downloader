// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"fmt"
	"sync"
)

// keepAlive is the phone's keep-alive for the run in progress: the screen stays
// on, and on Android a foreground service keeps the process running. mu orders
// the sink's calls, so the run's end can't be overtaken by a progress update.
type keepAlive struct {
	mu   sync.Mutex
	on   bool
	text string
}

// keepRunning is the controller's hook: it turns the keep-alive on as a run
// starts and off as it ends. Desktop does nothing.
func (a *App) keepRunning(on bool) {
	if !isMobile() {
		return
	}
	a.keep.mu.Lock()
	defer a.keep.mu.Unlock()
	if !on {
		a.keep.on, a.keep.text = false, ""
		a.sink.KeepAlive(false, "")
		return
	}
	a.keep.on = true
	a.keep.text = a.keepAliveText()
	a.sink.KeepAlive(true, a.keep.text)
}

// refreshKeepAlive updates the notification's count while a run is on, sending
// the text only when it changed
func (a *App) refreshKeepAlive() {
	a.keep.mu.Lock()
	defer a.keep.mu.Unlock()
	if !a.keep.on {
		return
	}
	if text := a.keepAliveText(); text != a.keep.text {
		a.keep.text = text
		a.sink.KeepAlive(true, text)
	}
}

// keepAliveText is the notification's text, in English: the backend has no
// translations of its own. A bundle is one row, so it has no count.
func (a *App) keepAliveText() string {
	ended, total := a.ctrl.RunProgress()
	if a.ctrl.Run().Bundle || total == 0 {
		return "Downloading"
	}

	return fmt.Sprintf("Downloading: %d of %d done", ended, total)
}
