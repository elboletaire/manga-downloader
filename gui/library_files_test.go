// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/library"
	"github.com/elboletaire/manga-downloader/packer"
)

// libraryFilesApp returns an app whose library has one series, of the given
// defaults, its output dir is out
func libraryFilesApp(t *testing.T, out, defaults string) (*App, int) {
	t.Helper()
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, fmt.Sprintf("defaults:\n  output-dir: %q\n%sseries:\n  - https://a.example/1\n", filepath.ToSlash(out), defaults))
	dto := a.CheckLibrary()
	if len(dto.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(dto.Entries))
	}

	return a, dto.Entries[0].ID
}

// touch creates a file of size n in dir, last modified at mod
func touch(t *testing.T, dir, name string, n int, mod time.Time) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), make([]byte, n), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(dir, name), mod, mod); err != nil {
		t.Fatal(err)
	}
}

// pinTitle pins the title of the series' cache entry, so its folder is known
func pinTitle(t *testing.T, a *App, title string) {
	t.Helper()
	cache := library.LoadCache(library.CachePath(a.ctrl.lib.path))
	cache.Set("https://a.example/1", "", library.CacheEntry{Title: title})
	if err := cache.Save(library.CachePath(a.ctrl.lib.path)); err != nil {
		t.Fatal(err)
	}
}

func TestLibraryFilesListsNewestFirstWithoutHidden(t *testing.T) {
	out := t.TempDir()
	a, id := libraryFilesApp(t, out, "")
	dir := filepath.Join(out, "Real Name")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	pinTitle(t, a, "Real Name")
	base := time.Now().Add(-time.Hour)
	touch(t, dir, "old.cbz", 10, base)
	touch(t, dir, "new.cbz", 20, base.Add(time.Minute))
	touch(t, dir, ".hidden.cbz", 5, base.Add(2*time.Minute))
	if err := os.Mkdir(filepath.Join(dir, "Chapter 2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(dir, "Chapter 2"), base.Add(2*time.Minute), base.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}

	got, err := a.LibraryFiles(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Shared || !got.Known || got.More != 0 || len(got.Files) != 3 {
		t.Fatalf("LibraryFiles = %+v, want 3 files, none more, not shared, known", got)
	}
	want := []LibraryFileDTO{
		{Name: "Chapter 2", ModTime: got.Files[0].ModTime, IsDir: true},
		{Name: "new.cbz", Size: 20, ModTime: got.Files[1].ModTime},
		{Name: "old.cbz", Size: 10, ModTime: got.Files[2].ModTime},
	}
	for i := range want {
		if got.Files[i] != want[i] {
			t.Errorf("file %d = %+v, want %+v", i, got.Files[i], want[i])
		}
	}
}

func TestLibraryFilesCapsAt200WithMore(t *testing.T) {
	out := t.TempDir()
	a, id := libraryFilesApp(t, out, "")
	dir := filepath.Join(out, "Real Name")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	pinTitle(t, a, "Real Name")
	base := time.Now().Add(-time.Hour)
	for i := range 203 {
		touch(t, dir, fmt.Sprintf("%03d.cbz", i), 1, base.Add(time.Duration(i)*time.Second))
	}

	got, err := a.LibraryFiles(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != libraryFilesCap || got.More != 3 {
		t.Fatalf("got %d files and more %d, want %d and 3", len(got.Files), got.More, libraryFilesCap)
	}
	if got.Files[0].Name != "202.cbz" {
		t.Errorf("first file = %q, want the newest 202.cbz", got.Files[0].Name)
	}
}

func TestLibraryFilesMissingFolderIsNotKnown(t *testing.T) {
	out := t.TempDir()
	a, id := libraryFilesApp(t, out, "")
	pinTitle(t, a, "Real Name")
	got, err := a.LibraryFiles(id)
	if err != nil {
		t.Fatalf("LibraryFiles error %v, want none for a missing folder", err)
	}
	if got.Shared || got.Known || got.More != 0 || got.Files == nil || len(got.Files) != 0 {
		t.Errorf("LibraryFiles = %+v, want not known and an empty list", got)
	}
}

func TestLibraryFilesEmptyFolderIsKnown(t *testing.T) {
	out := t.TempDir()
	a, id := libraryFilesApp(t, out, "")
	pinTitle(t, a, "Real Name")
	if err := os.Mkdir(filepath.Join(out, "Real Name"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := a.LibraryFiles(id)
	if err != nil || !got.Known || len(got.Files) != 0 {
		t.Errorf("LibraryFiles = %+v, %v, want known and empty", got, err)
	}
}

func TestLibraryFilesSharedWithSeriesFoldersOff(t *testing.T) {
	out := t.TempDir()
	touch(t, out, "loose.cbz", 1, time.Now())
	a, id := libraryFilesApp(t, out, "  series-folder: false\n")

	got, err := a.LibraryFiles(id)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Shared || len(got.Files) != 0 {
		t.Errorf("LibraryFiles = %+v, want shared with no files (the output dir is not the series')", got)
	}
}

func TestLibraryFilesUsesThePinnedFolder(t *testing.T) {
	out := t.TempDir()
	a, id := libraryFilesApp(t, out, "")
	if err := os.Mkdir(filepath.Join(out, "Pinned"), 0o755); err != nil {
		t.Fatal(err)
	}
	touch(t, filepath.Join(out, "Pinned"), "pinned.cbz", 4, time.Now())
	cache := library.LoadCache(library.CachePath(a.ctrl.lib.path))
	cache.Set("https://a.example/1", "", library.CacheEntry{Title: "Real Name", Folder: "Pinned"})
	if err := cache.Save(library.CachePath(a.ctrl.lib.path)); err != nil {
		t.Fatal(err)
	}

	got, err := a.LibraryFiles(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 1 || got.Files[0].Name != "pinned.cbz" {
		t.Errorf("LibraryFiles = %+v, want the pinned folder's file", got)
	}
}

func TestLibraryFilesUnknownFolderListsNothing(t *testing.T) {
	out := t.TempDir()
	touch(t, out, "loose.cbz", 1, time.Now())
	a, id := libraryFilesApp(t, out, "")

	got, err := a.LibraryFiles(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Shared || got.Known || len(got.Files) != 0 {
		t.Errorf("LibraryFiles = %+v, want no files and not known: a series never downloaded has no folder", got)
	}
	if err := a.OpenLibrarySeriesFolder(id); uiKey(err) != "errors.librarySeriesNoFolder" {
		t.Errorf("OpenLibrarySeriesFolder error %v, want errors.librarySeriesNoFolder", err)
	}
}

// a title the library can't pin is named as it is on disk, and a pin the cache
// can't use falls back to the site's title, as the download names its folder
func TestLibraryFilesNamesTheFolderAsTheDownloadDoes(t *testing.T) {
	out := t.TempDir()
	a, id := libraryFilesApp(t, out, "")
	dir := filepath.Join(out, packer.SeriesDirname("Site Name"))
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	touch(t, dir, "site.cbz", 1, time.Now())
	cache := library.LoadCache(library.CachePath(a.ctrl.lib.path))
	cache.Set("https://a.example/1", "", library.CacheEntry{Title: "a/b", SiteTitle: "Site Name"})
	if err := cache.Save(library.CachePath(a.ctrl.lib.path)); err != nil {
		t.Fatal(err)
	}

	got, err := a.LibraryFiles(id)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Known || len(got.Files) != 1 || got.Files[0].Name != "site.cbz" {
		t.Errorf("LibraryFiles = %+v, want the site-titled folder's file, known", got)
	}
}

func TestLibraryFilesUnknownEntry(t *testing.T) {
	a, _ := libraryFilesApp(t, t.TempDir(), "")
	if _, err := a.LibraryFiles(999); uiKey(err) != "errors.libraryNoEntry" {
		t.Errorf("LibraryFiles error %v, want errors.libraryNoEntry", err)
	}
}
