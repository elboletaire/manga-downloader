// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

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
	if got := a.History(); len(got) != 0 {
		t.Fatalf("history before any load = %+v, want empty", got)
	}

	if err := a.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the load", func() bool { return !a.State().Loading })

	got := a.History()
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
	if got := a.History(); len(got) != 0 {
		t.Fatalf("broken history = %+v, want empty", got)
	}

	if err := a.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the load", func() bool { return !a.State().Loading })
	if got := a.History(); len(got) != 1 {
		t.Errorf("history after a load = %+v, want one entry", got)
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
	if got := a.History(); len(got) != 0 {
		t.Errorf("history = %+v, want empty", got)
	}
}
