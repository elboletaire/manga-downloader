// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// listed is the history of one that can be read
func listed(t *testing.T, a *App) []HistoryEntry {
	t.Helper()
	list, err := a.History()
	if err != nil {
		t.Fatal(err)
	}

	return list
}

// a series loaded again moves to the top, and only the last historyMax stay
func TestAddHistory(t *testing.T) {
	day := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	var list []HistoryEntry
	for i := 0; i < historyMax+5; i++ {
		list = addHistory(list, HistoryEntry{Title: fmt.Sprint(i), URL: fmt.Sprintf("https://example.com/%d", i), Date: day})
	}
	if len(list) != historyMax || list[0].Title != fmt.Sprint(historyMax+4) {
		t.Fatalf("got %d entries starting with %q, want %d starting with the newest", len(list), list[0].Title, historyMax)
	}

	again := addHistory(list, HistoryEntry{Title: "renamed", URL: "https://example.com/50", Date: day.Add(time.Hour)})
	if len(again) != historyMax || again[0].Title != "renamed" || !again[0].Date.Equal(day.Add(time.Hour)) {
		t.Errorf("top = %+v, want the reloaded series with its new title and date", again[0])
	}
	seen := 0
	for _, e := range again {
		if e.URL == "https://example.com/50" {
			seen++
		}
	}
	if seen != 1 {
		t.Errorf("the reloaded URL is listed %d times, want once", seen)
	}
}

// a series that loads is saved to history.json next to gui.json, with its
// title, URL and date, and History reads it back
func TestLoadRemembersTheSeries(t *testing.T) {
	a, _, prefs := newTestApp(t, 2)
	when := time.Date(2026, 11, 29, 21, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return when }
	if got := listed(t, a); len(got) != 0 {
		t.Fatalf("history before any load = %+v, want empty", got)
	}

	if err := a.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	// written after the load ends, so wait for the entry itself
	waitUntil(t, "the history", func() bool { return len(listed(t, a)) > 0 })

	got := listed(t, a)
	if len(got) != 1 || got[0].URL != "https://example.com/manga/test" || got[0].Title != a.State().Title || !got[0].Date.Equal(when) {
		t.Fatalf("history = %+v, want the loaded series", got)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(prefs), "history.json")); err != nil {
		t.Errorf("history.json not next to gui.json: %v", err)
	}
}

// a history.json that doesn't parse reads as empty, and the next load starts
// it again
func TestBrokenHistoryStartsAgain(t *testing.T) {
	a, _, prefs := newTestApp(t, 2)
	path := filepath.Join(filepath.Dir(prefs), "history.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := a.History(); err == nil {
		t.Fatalf("broken history = %+v, want an error", got)
	}

	if err := a.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	// an error until the load has written over the broken file
	waitUntil(t, "the history", func() bool {
		got, err := a.History()
		return err == nil && len(got) == 1
	})
}

// a title read after the load could be the next series'
func TestFinishLoadReturnsTheLoadsTitle(t *testing.T) {
	c, _, _ := newTestController(t, false, nil, chapters(1, 2)...)
	url := "https://example.com/manga/test"
	if err := c.BeginLoad(url); err != nil {
		t.Fatal(err)
	}
	title, err := c.FinishLoad(url)
	if err != nil {
		t.Fatal(err)
	}
	if title == "" || title != c.Title() {
		t.Errorf("title = %q, want the loaded series' %q", title, c.Title())
	}
}

// a history that can't be read may be fine, so it isn't written over
func TestUnreadableHistoryIsKept(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a file its owner can't read")
	}
	a, _, prefs := newTestApp(t, 1)
	path := filepath.Join(filepath.Dir(prefs), "history.json")
	kept := `[{"title":"Kept","url":"https://example.com/kept","date":"2026-11-29T12:00:00Z"}]`
	if err := os.WriteFile(path, []byte(kept), 0o000); err != nil {
		t.Fatal(err)
	}

	a.remember("https://example.com/manga/test", "Test")

	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != kept {
		t.Errorf("history.json = %q (%v), want it untouched", data, err)
	}
	warned := false
	for _, line := range a.Log() {
		warned = warned || strings.HasPrefix(line.Text, "could not save the history: ")
	}
	if !warned {
		t.Error("the skipped save isn't in the log")
	}
}

func TestHistoryIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix file modes")
	}
	a, _, prefs := newTestApp(t, 1)
	a.prefsPath = filepath.Join(filepath.Dir(prefs), "new", "gui.json")
	a.remember("https://example.com/manga/test", "Test")

	dir := filepath.Dir(a.prefsPath)
	for path, want := range map[string]os.FileMode{dir: 0o700, filepath.Join(dir, "history.json"): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o, want %o", path, got, want)
		}
	}
}

// any content that doesn't decode starts again, the date's plain errors included
func TestCorruptHistoryStartsAgain(t *testing.T) {
	for _, content := range []string{`[{"date":5}]`, `[{"date":"soon"}]`, `{}`, `[`, ""} {
		a, _, prefs := newTestApp(t, 1)
		path := filepath.Join(filepath.Dir(prefs), "history.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		a.remember("https://example.com/manga/test", "Test")
		if got := listed(t, a); len(got) != 1 {
			t.Errorf("history over %q = %+v, want one entry", content, got)
		}
	}
}

func TestRemoveAndClearHistory(t *testing.T) {
	a, _, prefs := newTestApp(t, 1)
	path := filepath.Join(filepath.Dir(prefs), "history.json")
	a.remember("https://example.com/a", "A")
	a.remember("https://example.com/b", "B")

	if err := a.RemoveHistory("https://example.com/b"); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, a); len(got) != 1 || got[0].Title != "A" {
		t.Fatalf("history = %+v, want A alone", got)
	}
	if err := a.RemoveHistory("https://example.com/a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("history.json after the last entry went: %v, want no file", err)
	}

	a.remember("https://example.com/a", "A")
	for range 2 { // a missing file is fine
		if err := a.ClearHistory(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("history.json after clearing: %v, want no file", err)
	}
}

// a history that can't be read is only deleted when asked to be cleared
func TestBrokenHistoryCanBeCleared(t *testing.T) {
	a, _, prefs := newTestApp(t, 1)
	path := filepath.Join(filepath.Dir(prefs), "history.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.History(); err == nil {
		t.Fatal("a corrupt history reads without an error")
	}
	if err := a.RemoveHistory("https://example.com/a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("history.json went without being cleared: %v", err)
	}
	if err := a.ClearHistory(); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, a); len(got) != 0 {
		t.Errorf("history after clearing = %+v, want empty", got)
	}
}

// removing from a history that can't be read fails, and leaves it as it was
func TestRemoveLeavesAnUnreadableHistory(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a file its owner can't read")
	}
	a, _, prefs := newTestApp(t, 1)
	path := filepath.Join(filepath.Dir(prefs), "history.json")
	if err := os.WriteFile(path, []byte("[]"), 0o000); err != nil {
		t.Fatal(err)
	}
	if err := a.RemoveHistory("https://example.com/a"); err == nil {
		t.Error("removing from an unreadable history succeeded")
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("history.json is gone: %v", err)
	}
}

// with no gui.json to save next to, there's no history and nothing is written
func TestNoHistoryWithoutAConfigDir(t *testing.T) {
	if got := historyPath(""); got != "" {
		t.Errorf("historyPath(\"\") = %q, want \"\"", got)
	}
	a, _, _ := newTestApp(t, 1)
	a.prefsPath = ""
	a.remember("https://example.com/manga/test", "Test")
	if got := listed(t, a); len(got) != 0 {
		t.Errorf("history = %+v, want empty", got)
	}
}
