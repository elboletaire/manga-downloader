// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"strconv"
	"strings"
	"sync"
	"time"
)

// keepAliveEvery is the least time between two sends of the notification's text
const keepAliveEvery = time.Second

// keepAliveTitle is the notification's title on Android
const keepAliveTitle = "Manga Downloader"

// keepAliveRunning and keepAliveProgress are the English texts, until the window
// sends its translations (SetKeepAliveText)
const (
	keepAliveRunning  = "Downloading"
	keepAliveProgress = "Downloading: {{done}} of {{total}} done"
)

// keepAlive is the phone's keep-alive for the run in progress: the screen stays
// on, and on Android a foreground service keeps the process running. mu orders
// the sink's calls, so the run's end can't be overtaken by a progress update.
type keepAlive struct {
	mu sync.Mutex
	on bool
	// text is the notification's text as last sent, at sent
	text    string
	sent    time.Time
	pending bool // an update held back by keepAliveEvery has its timer
	// running is the text with no count, progress the one with {{done}} and {{total}}
	running  string
	progress string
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
		// a run started since this one began keeps the keep-alive it turned on
		if a.ctrl.Running() {
			return
		}
		a.keep.on, a.keep.text = false, ""
		a.sink.KeepAlive(false, "")
		return
	}
	a.keep.on = true
	a.keep.text = a.keepAliveText()
	a.keep.sent = time.Now()
	a.sink.KeepAlive(true, a.keep.text)
}

// refreshKeepAlive sends the notification's text when it changed, at most once
// per keepAliveEvery. A change inside that window is sent when the window closes.
func (a *App) refreshKeepAlive() {
	a.keep.mu.Lock()
	defer a.keep.mu.Unlock()
	if !a.keep.on {
		return
	}
	text := a.keepAliveText()
	if text == a.keep.text {
		return
	}
	if wait := keepAliveEvery - time.Since(a.keep.sent); wait > 0 {
		if !a.keep.pending {
			a.keep.pending = true
			time.AfterFunc(wait, a.flushKeepAlive)
		}
		return
	}
	a.keep.text, a.keep.sent = text, time.Now()
	a.sink.KeepAliveText(text)
}

// flushKeepAlive ends the window of a held-back update, and sends what it holds
func (a *App) flushKeepAlive() {
	a.keep.mu.Lock()
	a.keep.pending = false
	a.keep.mu.Unlock()
	a.refreshKeepAlive()
}

// SetKeepAliveText sets the phone notification's text from the window's
// translation: running with no count, progress with {{done}} and {{total}}
func (a *App) SetKeepAliveText(running, progress string) {
	a.keep.mu.Lock()
	a.keep.running, a.keep.progress = running, progress
	a.keep.mu.Unlock()
	a.refreshKeepAlive()
}

// keepAliveText is the notification's text for the run's count. A bundle is one
// row, so it has no count.
func (a *App) keepAliveText() string {
	ended, total := a.ctrl.RunProgress()
	if a.ctrl.Run().Bundle || total == 0 {
		return a.keep.running
	}
	count := strings.NewReplacer("{{done}}", strconv.Itoa(ended), "{{total}}", strconv.Itoa(total))

	return count.Replace(a.keep.progress)
}
