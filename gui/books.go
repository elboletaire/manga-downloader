// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
)

// booksActivity is the activity type iOS reports when the share sheet's Books
// entry took the files. It's matched exactly, so no other target counts.
const booksActivity = "com.apple.UIKit.activity.OpenInIBooks"

// booksHandoff is the file the last share sheet for Books offered; id is what
// the native callback reports back, so only a handoff the app made is acted on
type booksHandoff struct {
	id uint64
	// name is path relative to dir
	name, path string
	// out and dir are the output folder and the run's folder when the sheet opened,
	// so a later change of either can't widen what gets removed
	out, dir string
}

// bookApp is the app the native share callback reaches, set in main before the window runs
var bookApp atomic.Pointer[App]

// booksFormat reports whether names are at least one file and all EPUB or PDF,
// which are what Books opens
func booksFormat(names []string) bool {
	if len(names) == 0 {
		return false
	}
	for _, name := range names {
		switch strings.ToLower(filepath.Ext(name)) {
		case ".epub", ".pdf":
		default:
			return false
		}
	}

	return true
}

// isBooksActivity reports whether activity is Books taking the files
func isBooksActivity(activity string) bool {
	return activity == booksActivity
}

// shareFinished is where the native completion handler ends up
func shareFinished(id uint64, activity string, completed bool) {
	if a := bookApp.Load(); a != nil {
		a.booksShareFinished(id, activity, completed)
	}
}

// startBooksShare records the handoff and opens the share sheet for the file
func (a *App) startBooksShare(name, path string) error {
	out, err := filepath.Abs(optionsOf(a.ctrl.Settings()).OutputDir)
	if err != nil {
		return err
	}
	dir := ""
	if s := a.ctrl.Summary(); s != nil {
		dir = s.Dir
	}
	a.booksMu.Lock()
	a.booksSeq++
	id := a.booksSeq
	a.books = &booksHandoff{id: id, name: name, path: path, out: out, dir: dir}
	a.booksMu.Unlock()

	if err := a.sink.ShareForBooks([]string{path}, id); err != nil {
		a.booksMu.Lock()
		if a.books != nil && a.books.id == id {
			a.books = nil
		}
		a.booksMu.Unlock()

		return err
	}

	return nil
}

// booksShareFinished runs when the share sheet reports back. A handoff is used
// once, and only for its id. A cancelled extension (completed=false, with an
// activity) leaves the sheet up, so the handoff stays for a later pick of Books.
func (a *App) booksShareFinished(id uint64, activity string, completed bool) {
	a.booksMu.Lock()
	h := a.books
	if h == nil || h.id != id {
		a.booksMu.Unlock()
		return
	}
	// the phone's console isn't readable, so the outcome goes to the window's log
	shown := activity
	if shown == "" {
		shown = "none"
	}
	a.ctrl.addLog(LogInfo, fmt.Sprintf("Share sheet finished: activity=%s, completed=%t", shown, completed))
	if !completed && activity != "" {
		a.booksMu.Unlock()
		return
	}
	a.books = nil
	a.booksMu.Unlock()

	if !completed || !isBooksActivity(activity) {
		return
	}
	a.ctrl.addLog(LogInfo, fmt.Sprintf("Added %s to Books", h.name))
	removed := a.ctrl.Prefs().RemoveAfterBooks && a.removeHandedOver(h)
	a.ctrl.BooksTook(h.dir, h.name, removed)
}

// strictlyInside reports whether path is below root, never root itself
func strictlyInside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}

	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// removeHandedOver deletes the file Books took and reports whether it did. The
// file goes only when it was handed over, is still among the saved ones, and is
// a regular file strictly inside the output folder, symlinks resolved.
func (a *App) removeHandedOver(h *booksHandoff) bool {
	out := h.out
	outReal, err := filepath.EvalSymlinks(out)
	if err != nil {
		return false
	}
	sum := a.ctrl.Summary()
	if sum == nil || sum.Dir != h.dir || !slices.Contains(sum.Files, h.name) || filepath.Join(sum.Dir, h.name) != h.path {
		return false
	}
	if !slices.Contains(a.savedPaths(), h.path) {
		return false
	}
	abs, err := filepath.Abs(h.path)
	if err != nil || !strictlyInside(out, abs) {
		return false
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil || !strictlyInside(outReal, filepath.Join(parent, filepath.Base(abs))) {
		return false
	}
	if info, err := os.Lstat(abs); err != nil || !info.Mode().IsRegular() {
		return false
	}
	if err := os.Remove(abs); err != nil {
		a.ctrl.addLog(LogWarn, fmt.Sprintf("Couldn't remove %s after adding it to Books: %v", filepath.Base(abs), err))
		return false
	}
	a.ctrl.addLog(LogInfo, fmt.Sprintf("Removed %s from the app: it's in Books now", filepath.Base(abs)))
	if abs, err := filepath.Abs(sum.Dir); err == nil && abs != out {
		a.removeEmptySeriesFolder(sum.Dir, out, outReal)
	}

	return true
}

// removeEmptySeriesFolder removes dir only when it is a real folder strictly
// inside the output folder; os.Remove leaves a folder that still has files
func (a *App) removeEmptySeriesFolder(dir, out, outReal string) {
	abs, err := filepath.Abs(dir)
	if err != nil || !strictlyInside(out, abs) {
		return
	}
	if info, err := os.Lstat(abs); err != nil || !info.IsDir() {
		return
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil || !strictlyInside(outReal, real) {
		return
	}
	if os.Remove(abs) == nil {
		a.ctrl.addLog(LogInfo, fmt.Sprintf("Removed the empty folder %s", filepath.Base(abs)))
	}
}
