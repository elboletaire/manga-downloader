// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build mobilee2e

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// e2eLog collects what the driver logs, one string per line
type e2eLog struct{ lines []string }

func (l *e2eLog) logf(format string, args ...any) {
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

// has reports whether a logged line starts with prefix
func (l *e2eLog) has(prefix string) bool {
	for _, line := range l.lines {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

func TestE2EDriverDownloadsThroughTheApp(t *testing.T) {
	a, _, _ := newTestApp(t, 3)
	var log e2eLog
	err := e2eRun(a, e2eConfig{URL: "https://example.com/manga/test", Chapters: "1-2"}, log.logf)
	if err != nil {
		t.Fatalf("driver failed: %v\n%s", err, strings.Join(log.lines, "\n"))
	}

	if !log.has("E2E state finished saved=2 failures=0") {
		t.Errorf("no finished state logged:\n%s", strings.Join(log.lines, "\n"))
	}
	if !log.has("E2E done ok") {
		t.Errorf("no done line:\n%s", strings.Join(log.lines, "\n"))
	}
	var saved []string
	for _, line := range log.lines {
		if path, ok := strings.CutPrefix(line, "E2E saved "); ok {
			saved = append(saved, path)
		}
	}
	if len(saved) != 2 {
		t.Fatalf("logged %d saved files, want 2: %v", len(saved), saved)
	}
	for _, path := range saved {
		if info, err := os.Stat(path); err != nil || info.Size() == 0 {
			t.Errorf("saved file %s: %v", path, err)
		}
	}
}

func TestE2EDriverFailsWhenNoChapterMatches(t *testing.T) {
	a, _, _ := newTestApp(t, 3)
	var log e2eLog
	err := e2eRun(a, e2eConfig{URL: "https://example.com/manga/test", Chapters: "99"}, log.logf)
	if err == nil {
		t.Fatal("a range matching nothing passed")
	}
	if !log.has("E2E done fail ") {
		t.Errorf("no fail line:\n%s", strings.Join(log.lines, "\n"))
	}
}

func TestE2EDriverRejectsAnIncompleteConfig(t *testing.T) {
	a, _, _ := newTestApp(t, 1)
	var log e2eLog
	if err := e2eRun(a, e2eConfig{URL: "https://example.com/manga/test"}, log.logf); err == nil {
		t.Fatal("a config without chapters passed")
	}
}

// withConfigFolder points the user config folder at a temp dir and returns the
// folder the app reads e2e.json from
func withConfigFolder(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "manga-downloader")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	return folder
}

func TestE2EDoesNothingWithoutAConfigFile(t *testing.T) {
	withConfigFolder(t)
	a, _, _ := newTestApp(t, 1)
	var log e2eLog
	e2eFromConfig(a, log.logf)
	if len(log.lines) != 0 {
		t.Errorf("logged without an e2e.json: %v", log.lines)
	}
}

func TestE2EReadsTheConfigFile(t *testing.T) {
	folder := withConfigFolder(t)
	config := `{"url": "https://example.com/manga/test", "chapters": "1"}`
	if err := os.WriteFile(filepath.Join(folder, e2eFileName), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	a, _, _ := newTestApp(t, 2)
	var log e2eLog
	e2eFromConfig(a, log.logf)
	if !log.has("E2E done ok") {
		t.Errorf("e2e.json run did not finish ok:\n%s", strings.Join(log.lines, "\n"))
	}
}
