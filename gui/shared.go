// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"net/url"
	"strings"
)

// sharedURL returns the first http or https link in the text a phone shared,
// without the punctuation that often follows it in prose; "" when there is none.
func sharedURL(text string) string {
	for _, field := range strings.Fields(text) {
		link := strings.TrimRight(field, ".,;:)]>\"'")
		u, err := url.Parse(link)
		if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			return link
		}
	}

	return ""
}

// receiveShared keeps the first link of text as the pending share, for the
// window to take once. A text with no link clears a pending one, the newest share wins.
func (a *App) receiveShared(text string) {
	link := sharedURL(text)
	a.sharedMu.Lock()
	a.shared = link
	a.sharedMu.Unlock()
	if link == "" {
		a.ctrl.addLog(LogInfo, "The shared text has no link")
	} else {
		a.ctrl.addLog(LogInfo, "Opened a shared link: "+link)
	}
	a.notify()
}

// sharedPending reports whether a shared link waits for the window
func (a *App) sharedPending() bool {
	a.sharedMu.Lock()
	defer a.sharedMu.Unlock()

	return a.shared != ""
}

// TakeSharedURL returns the pending shared link and clears it, "" when there is
// none, so the window loads it once.
func (a *App) TakeSharedURL() string {
	a.sharedMu.Lock()
	link := a.shared
	a.shared = ""
	a.sharedMu.Unlock()
	a.notify()

	return link
}
