// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

// sharedURL returns the first http or https link in the text a phone shared,
// without the punctuation that wraps it in prose; "" when there is none. A
// closing parenthesis stays when the link opened one, as in Wikipedia's URLs.
func sharedURL(text string) string {
	for _, field := range strings.Fields(text) {
		link := strings.TrimLeft(field, "(<[\"'「")
		for link != "" {
			r, size := utf8.DecodeLastRuneInString(link)
			if !strings.ContainsRune(".,;:)]>\"'」", r) ||
				r == ')' && strings.Count(link, "(") >= strings.Count(link, ")") {
				break
			}
			link = link[:len(link)-size]
		}
		u, err := url.Parse(link)
		if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			return link
		}
	}

	return ""
}

// receiveShared keeps the first link of text as the pending share, for the
// window to take once. A text with no link leaves a pending one alone.
func (a *App) receiveShared(text string) {
	link := sharedURL(text)
	if link != "" {
		a.sharedMu.Lock()
		a.shared = link
		a.sharedSeq++
		a.sharedMu.Unlock()
		a.ctrl.addLog(LogInfo, "Opened a shared link: "+link)
	} else {
		a.ctrl.addLog(LogInfo, "The shared text has no link")
	}
	a.notify()
}

// sharedState reports whether a shared link waits for the window, and how many
// links have been shared; the count moves with each link, even one not yet taken
func (a *App) sharedState() (bool, int) {
	a.sharedMu.Lock()
	defer a.sharedMu.Unlock()

	return a.shared != "", a.sharedSeq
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
