// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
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

// brokenHistory reports whether err says the file's content is bad, rather
// than that it couldn't be read
func brokenHistory(err error) bool {
	var syntax *json.SyntaxError
	var mistyped *json.UnmarshalTypeError
	var date *time.ParseError

	return errors.As(err, &syntax) || errors.As(err, &mistyped) || errors.As(err, &date)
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

// History is the URL box's history, newest first; empty when there's none or
// it can't be read
func (a *App) History() []HistoryEntry {
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	path := historyPath(a.prefsPath)
	if path == "" {
		return []HistoryEntry{}
	}
	list, err := readHistory(path)
	if err != nil || list == nil {
		return []HistoryEntry{}
	}

	return list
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
	if err == nil || brokenHistory(err) {
		list = addHistory(list, HistoryEntry{Title: title, URL: url, Date: a.now()})
		err = writeHistory(path, list)
	}
	if err != nil {
		a.ctrl.addLog(LogWarn, "could not save the history: "+err.Error())
	}
}
