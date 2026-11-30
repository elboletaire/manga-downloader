// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
)

// pinnedEntry is a library entry of url with its series folders on, pinned to
// the given title and folder (either may be empty)
func pinnedEntry(url, dir, title, folder string) LibraryEntry {
	e := libraryEntry(url, dir)
	e.Settings.SeriesFolder = true
	e.Title, e.Folder = title, folder
	return e
}

// seriesDirs lists the folders in dir
func seriesDirs(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestUpdateSeriesKeepsThePinnedTitle(t *testing.T) {
	const url = "https://example.com/a"
	chapters := []fakeChapter{{number: 1, pages: 1}, {number: 2, pages: 1}}
	dir := t.TempDir()

	useSites(t, map[string]libSite{url: {fakeSite: newFakeSite(t, chapters...), title: "Old Name"}})
	first := UpdateSeries(context.Background(), pinnedEntry(url, dir, "", ""), 0, 1, nil)
	if !first.OK() || first.Saved != 2 {
		t.Fatalf("first run = %+v, want 2 saved", first)
	}
	if first.Folder != "Old Name" || first.Chapters != 2 || first.SiteTitle != "Old Name" {
		t.Errorf("result = %+v, want folder Old Name, 2 chapters and the site's title", first)
	}

	useSites(t, map[string]libSite{url: {fakeSite: newFakeSite(t, chapters...), title: "New Name"}})
	again := UpdateSeries(context.Background(), pinnedEntry(url, dir, first.Title, first.Folder), 0, 1, nil)
	if !again.OK() || again.Saved != 0 || again.Existing != 2 {
		t.Errorf("second run = %+v, want everything already there", again)
	}
	if again.Title != "Old Name" || again.SiteTitle != "New Name" {
		t.Errorf("titles = %q, %q; want the pinned Old Name and the site's New Name", again.Title, again.SiteTitle)
	}
	if got := seriesDirs(t, dir); len(got) != 1 || got[0] != "Old Name" {
		t.Errorf("folders = %v, want only Old Name", got)
	}
	if got := cbzFiles(t, filepath.Join(dir, "Old Name")); len(got) != 2 {
		t.Errorf("Old Name holds %d archives, want 2", len(got))
	}
}

func TestUpdateSeriesRenameWithoutPinsChangesNames(t *testing.T) {
	const url = "https://example.com/a"
	chapters := []fakeChapter{{number: 1, pages: 1}}
	dir := t.TempDir()

	useSites(t, map[string]libSite{url: {fakeSite: newFakeSite(t, chapters...), title: "Old Name"}})
	if r := UpdateSeries(context.Background(), pinnedEntry(url, dir, "", ""), 0, 1, nil); !r.OK() {
		t.Fatalf("first run = %+v", r)
	}

	useSites(t, map[string]libSite{url: {fakeSite: newFakeSite(t, chapters...), title: "New Name"}})
	r := UpdateSeries(context.Background(), pinnedEntry(url, dir, "", ""), 0, 1, nil)
	if r.Title != "New Name" || r.SiteTitle != "New Name" || r.Saved != 1 {
		t.Errorf("unpinned rename = %+v, want the new name used and one new file", r)
	}
	if got := seriesDirs(t, dir); len(got) != 2 {
		t.Errorf("folders = %v, want the old and the new one", got)
	}
}

func TestUpdateSeriesKeepsThePinnedTitleInVolumesAndEPUB(t *testing.T) {
	const url = "https://example.com/a"
	chapters := []fakeChapter{{number: 1, pages: 1, volume: 1}, {number: 2, pages: 1, volume: 1}}

	for _, tc := range []struct {
		name string
		set  func(*LibraryEntry)
		ext  string
	}{
		{"volumes", func(e *LibraryEntry) { e.Settings.Volumes = VolumesAuto }, ".cbz"},
		{"epub", func(e *LibraryEntry) { e.Settings.Format = packer.FormatEPUB }, ".epub"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			useSites(t, map[string]libSite{url: {fakeSite: newFakeSite(t, chapters...), title: "Old Name"}})
			first := pinnedEntry(url, dir, "", "")
			tc.set(&first)
			if r := UpdateSeries(context.Background(), first, 0, 1, nil); !r.OK() || r.Saved == 0 {
				t.Fatalf("first run = %+v", r)
			}

			useSites(t, map[string]libSite{url: {fakeSite: newFakeSite(t, chapters...), title: "New Name"}})
			again := pinnedEntry(url, dir, "Old Name", "Old Name")
			tc.set(&again)
			r := UpdateSeries(context.Background(), again, 0, 1, nil)
			if !r.OK() || r.Saved != 0 {
				t.Errorf("pinned rerun = %+v, want nothing new", r)
			}
			files, _ := filepath.Glob(filepath.Join(dir, "Old Name", "*"+tc.ext))
			if len(files) == 0 {
				t.Errorf("no %s file under Old Name", tc.ext)
			}
			for _, f := range files {
				if filepath.Dir(f) != filepath.Join(dir, "Old Name") {
					t.Errorf("%s not under the pinned folder", f)
				}
			}
		})
	}
}

func TestUpdateSeriesUsesThePinnedFolder(t *testing.T) {
	const url = "https://example.com/a"
	chapters := []fakeChapter{{number: 1, pages: 1}}
	dir := t.TempDir()

	useSites(t, map[string]libSite{url: {fakeSite: newFakeSite(t, chapters...), title: "Old Name"}})
	if r := UpdateSeries(context.Background(), pinnedEntry(url, dir, "", ""), 0, 1, nil); !r.OK() || r.Folder != "Old Name" {
		t.Fatalf("first run = %+v, want folder Old Name", r)
	}

	useSites(t, map[string]libSite{url: {fakeSite: newFakeSite(t, chapters...), title: "New Name"}})
	r := UpdateSeries(context.Background(), pinnedEntry(url, dir, "", "Old Name"), 0, 1, nil)
	if r.Folder != "Old Name" || r.Dir != filepath.Join(dir, "Old Name") {
		t.Errorf("pinned folder run = %+v, want Old Name", r)
	}
	if got := seriesDirs(t, dir); len(got) != 1 {
		t.Errorf("folders = %v, want only the pinned one", got)
	}
}

func TestUsableFolderPin(t *testing.T) {
	const title = "Real Name"
	for _, pin := range []string{"..", "../escape", "a/b", "/abs/path", `a\b`, "CON", "bad.", ""} {
		t.Run(pin, func(t *testing.T) {
			s := &Series{Title: title, folder: pin, settings: &grabber.Settings{SeriesFolder: true}}
			if got, want := s.Folder(), packer.SeriesDirname(title); got != want {
				t.Errorf("Folder() with pin %q = %q, want the title's %q", pin, got, want)
			}
		})
	}
	s := &Series{Title: title, folder: "Pinned Name", settings: &grabber.Settings{SeriesFolder: true}}
	if got := s.Folder(); got != "Pinned Name" {
		t.Errorf("usable pin ignored: Folder() = %q", got)
	}
}

func TestPinnedFolderWithSeriesFoldersOff(t *testing.T) {
	off := grabber.Settings{OutputDir: t.TempDir()}
	s := &Series{Title: "Real Name", folder: "Pinned Name", settings: &off}
	if got := s.Folder(); got != "" {
		t.Errorf("Folder() with series folders off = %q, want empty", got)
	}
	if got := s.Dir(); got != off.OutputDir {
		t.Errorf("Dir() = %q, want the output directory %q", got, off.OutputDir)
	}
}

func TestPinnedTitleCannotLeaveTheOutputDir(t *testing.T) {
	const url = "https://example.com/a"
	dir := t.TempDir()
	useSites(t, map[string]libSite{url: {fakeSite: newFakeSite(t, fakeChapter{number: 1, pages: 1}), title: "Ignored"}})
	e := pinnedEntry(url, dir, "../x/y", "")
	r := UpdateSeries(context.Background(), e, 0, 1, nil)
	if !r.OK() || r.Saved != 1 {
		t.Fatalf("run = %+v, want one file saved", r)
	}
	if rel, err := filepath.Rel(dir, r.Dir); err != nil || strings.HasPrefix(rel, "..") {
		t.Errorf("Dir %q is outside the output directory", r.Dir)
	}
	if files := cbzFiles(t, r.Dir); len(files) != 1 {
		t.Errorf("no archive in %s", r.Dir)
	}
}

func TestUnusablePinnedTitleFallsBackToTheSite(t *testing.T) {
	const url = "https://example.com/a"
	for _, pin := range []string{"..", " . ", "", "a/b", `a\b`, "bad\x00name"} {
		t.Run(strings.ReplaceAll(pin, "\x00", "NUL"), func(t *testing.T) {
			dir := t.TempDir()
			useSites(t, map[string]libSite{url: {fakeSite: newFakeSite(t, fakeChapter{number: 1, pages: 1}), title: "Site Name"}})
			r := UpdateSeries(context.Background(), pinnedEntry(url, dir, pin, ""), 0, 1, nil)
			if !r.OK() || r.Saved != 1 {
				t.Fatalf("run = %+v, want one file saved", r)
			}
			if r.Title != "Site Name" || r.SiteTitle != "Site Name" || r.Folder != "Site Name" {
				t.Errorf("names = %q, %q, %q; want the site's name for all three", r.Title, r.SiteTitle, r.Folder)
			}
			if got := seriesDirs(t, dir); len(got) != 1 || got[0] != "Site Name" {
				t.Errorf("folders = %v, want only Site Name", got)
			}
		})
	}
}

// SeriesDir names the pinned folder, else the title's, and is unknown when neither
// is usable or series folders are off
func TestSeriesDir(t *testing.T) {
	out := t.TempDir()
	on := &grabber.Settings{OutputDir: out, SeriesFolder: true}
	off := &grabber.Settings{OutputDir: out}
	tests := []struct {
		name     string
		settings *grabber.Settings
		title    string
		folder   string
		dir      string
		known    bool
	}{
		{"pinned folder", on, "Real Name", "Pinned Name", filepath.Join(out, "Pinned Name"), true},
		{"unusable pin falls back to the title", on, "Real Name", "../escape", filepath.Join(out, packer.SeriesDirname("Real Name")), true},
		{"no series folders", off, "Real Name", "Pinned Name", out, false},
		{"no usable title or pin", on, "", "", out, false},
		{"only dots as a title", on, "..", "", out, false},
		{"a title with a slash is named as it is written to disk", on, "Fate/Zero", "", filepath.Join(out, packer.SeriesDirname("Fate/Zero")), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, known := SeriesDir(tt.settings, tt.title, tt.folder)
			if dir != tt.dir || known != tt.known {
				t.Errorf("SeriesDir(%q, %q) = %q, %v; want %q, %v", tt.title, tt.folder, dir, known, tt.dir, tt.known)
			}
		})
	}
}

// PinnedTitle is the pinned title when it can name files, else the site's
func TestPinnedTitle(t *testing.T) {
	for _, tt := range []struct{ pinned, want string }{
		{"Real Name", "Real Name"},
		{"", "Site Name"},
		{"../escape", "Site Name"},
	} {
		if got := PinnedTitle(tt.pinned, "Site Name"); got != tt.want {
			t.Errorf("PinnedTitle(%q) = %q, want %q", tt.pinned, got, tt.want)
		}
	}
}
