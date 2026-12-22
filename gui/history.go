// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// The URL box's history: the series loaded, newest first, saved as
// history.json next to gui.json. A series loaded again moves to the top with
// its new title and date, and only the last historyMax are kept.

// historyMax is how many series the history keeps
const historyMax = 100

// HistoryEntry is one series of the history: its title, the URL it was loaded
// from and when it was loaded last
type HistoryEntry struct {
	Title string    `json:"title"`
	URL   string    `json:"url"`
	Date  time.Time `json:"date"`
}

// historyPath is the history.json next to the gui.json at prefsPath, "" when
// there's no gui.json to save to
func historyPath(prefsPath string) string {
	if prefsPath == "" {
		return ""
	}

	return filepath.Join(filepath.Dir(prefsPath), "history.json")
}

// errBrokenHistory is a history.json whose content is bad, as opposed to one
// that couldn't be read
var errBrokenHistory = errors.New("history.json is corrupt")

// readHistory reads the history at path. A missing file is an empty history.
func readHistory(path string) ([]HistoryEntry, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []HistoryEntry
	// a field's own unmarshaler (the date's) fails with a plain error, so every
	// failure here counts as a corrupt file
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("%w: %v", errBrokenHistory, err)
	}

	return list, nil
}

// addHistory puts e at the top of list, dropping the older entry of the same
// URL and the entries past historyMax
func addHistory(list []HistoryEntry, e HistoryEntry) []HistoryEntry {
	out := []HistoryEntry{e}
	for _, old := range list {
		if old.URL != e.URL && len(out) < historyMax {
			out = append(out, old)
		}
	}

	return out
}

// writeHistory saves list at path, readable by this user only: it says what
// they read
func writeHistory(path string, list []HistoryEntry) error {
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}

	return writeFileAtomic(path, data)
}

// History is the URL box's history, newest first. One that can't be read is an
// error, so the list can offer to clear it
func (a *App) History() ([]HistoryEntry, error) {
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	path := historyPath(a.prefsPath)
	if path == "" {
		return []HistoryEntry{}, nil
	}
	list, err := readHistory(path)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return []HistoryEntry{}, nil
	}

	return list, nil
}

// remember adds the series loaded from url to the history. A history that
// doesn't parse starts again. One that can't be read is left alone, and, like
// one that can't be saved, only logged: the load itself worked.
func (a *App) remember(url, title string) {
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	path := historyPath(a.prefsPath)
	if path == "" {
		return
	}
	list, err := readHistory(path)
	if err == nil || errors.Is(err, errBrokenHistory) {
		list = addHistory(list, HistoryEntry{Title: title, URL: url, Date: a.now()})
		err = writeHistory(path, list)
	}
	if err != nil {
		a.ctrl.addLog(LogWarn, "could not save the history: "+err.Error())
	}
}

// RemoveHistory forgets the series loaded from url; the last one removed takes
// the file with it
func (a *App) RemoveHistory(url string) error {
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	path := historyPath(a.prefsPath)
	if path == "" {
		return nil
	}
	list, err := readHistory(path)
	if errors.Is(err, errBrokenHistory) {
		// nothing of it is listed, so there's nothing to drop
		return nil
	}
	if err == nil {
		list = slices.DeleteFunc(list, func(e HistoryEntry) bool { return e.URL == url })
		if len(list) == 0 {
			err = removeHistoryFile(path)
		} else {
			err = writeHistory(path, list)
		}
	}
	if err != nil {
		a.ctrl.addLog(LogWarn, "could not save the history: "+err.Error())
	}

	return err
}

// ClearHistory deletes history.json, so nothing of it is left on disk
func (a *App) ClearHistory() error {
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	path := historyPath(a.prefsPath)
	if path == "" {
		return nil
	}
	if err := removeHistoryFile(path); err != nil {
		a.ctrl.addLog(LogWarn, "could not clear the history: "+err.Error())
		return err
	}

	return nil
}

// removeHistoryFile deletes path; one that isn't there is fine
func removeHistoryFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return nil
}
