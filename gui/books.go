// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// booksFormat reports whether name is an EPUB or PDF, which are what Books opens
func booksFormat(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".epub", ".pdf":
		return true
	}

	return false
}

// regularFile reports whether path is a regular file, never a symlink to one
func regularFile(path string) bool {
	info, err := os.Lstat(path)

	return err == nil && info.Mode().IsRegular()
}

// AddToBooks opens the plain share sheet with one EPUB or PDF of the last run,
// saved or already in the folder; Books is one target of it, and the app never
// learns what was picked. It's refused off iOS and for any other file.
func (a *App) AddToBooks(name string) error {
	if platformName() != "ios" {
		return uiErr("errors.booksUnavailable", nil, nil)
	}
	sum := a.ctrl.Summary()
	if sum == nil || !filepath.IsLocal(name) || !(slices.Contains(sum.Files, name) || slices.Contains(sum.ExistingFiles, name)) {
		return uiErr("errors.nothingToShare", nil, nil)
	}
	path := filepath.Join(sum.Dir, name)
	if !regularFile(path) {
		return uiErr("errors.nothingToShare", nil, nil)
	}
	if !booksFormat(name) {
		return uiErr("errors.booksUnavailable", nil, nil)
	}

	return a.sink.Share([]string{path})
}
