// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build !android && !ios

package main

// shareFiles can't run on desktop, where App.ShareLast refuses first
func shareFiles([]string) error {
	return uiErr("errors.shareDesktop", nil, nil)
}

// openFilesNative can't run on desktop, where App.OpenInFiles refuses first
func openFilesNative(string, []string) error {
	return uiErr("errors.filesDesktop", nil, nil)
}

// deliverShareAnswer is for the bridge's answers, which only Android sends
func deliverShareAnswer(any) {}
