// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/library"
)

// writeLibrary writes the series.yaml of a's library the way an editor saves it:
// a temporary file renamed over the old one, so a read never sees it half written
func writeLibrary(t *testing.T, a *App, text string) {
	t.Helper()
	tmp := a.ctrl.lib.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, a.ctrl.lib.path); err != nil {
		t.Fatal(err)
	}
}

// newLibraryApp returns an App whose series.yaml already holds text when the
// app starts, so text is the baseline the notice counts from
func newLibraryApp(t *testing.T, text string) *App {
	t.Helper()
	c, _, _ := newTestController(t, false, nil)
	if err := os.WriteFile(c.lib.path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	a := newApp(c, &fakeSink{}, "", "", "v1.2.3")
	a.interval = time.Millisecond
	c.notify = a.notify
	return a
}

// libraryIDs returns the IDs of the entries by URL
func libraryIDs(dto LibraryDTO) map[string]int {
	ids := map[string]int{}
	for _, e := range dto.Entries {
		ids[e.URL] = e.ID
	}

	return ids
}

func TestLibraryMissingFileIsEmptyNotAnError(t *testing.T) {
	a, _, _ := newTestApp(t, 0)

	dto := a.Library()
	if dto.Exists || dto.Error != nil || len(dto.Entries) != 0 || dto.Path != a.ctrl.lib.path {
		t.Errorf("library = %+v, want an empty one at its path", dto)
	}
	if _, err := a.ReloadLibrary(); err != nil {
		t.Errorf("ReloadLibrary() error %v, want none for a missing file", err)
	}
}

func TestLibraryListsEntriesWithCacheTitles(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, "series:\n  - https://a.example/one\n  - url: https://b.example/two\n    language: es\n  - url: https://b.example/two\n    language: en\n")

	cache := library.LoadCache(library.CachePath(a.ctrl.lib.path))
	cache.Set("https://a.example/one", "", library.CacheEntry{Title: "One", Chapters: 12, Result: library.CacheOK})
	cache.Set("https://b.example/two", "es", library.CacheEntry{Title: "Dos", SiteTitle: "Dos (site)", Chapters: 3})
	if err := cache.Save(library.CachePath(a.ctrl.lib.path)); err != nil {
		t.Fatal(err)
	}

	dto := a.CheckLibrary()
	if len(dto.Entries) != 3 {
		t.Fatalf("entries = %d, want 3", len(dto.Entries))
	}
	one, two, other := dto.Entries[0], dto.Entries[1], dto.Entries[2]
	if one.Title != "One" || one.Chapters != 12 || one.Last == nil || one.Last.Result != library.CacheOK {
		t.Errorf("first entry = %+v, want its cache title, chapters and result", one)
	}
	if two.Title != "Dos" || two.Chapters != 3 || two.Values.Language != "es" {
		t.Errorf("second entry = %+v, want the es cache title and count", two)
	}
	if other.Title != "" || other.Chapters != 0 || other.Values.Language != "en" {
		t.Errorf("third entry = %+v, want no title: the cache is keyed by language too", other)
	}
}

// the counts of the last opened update reach the window: its files (saved and
// found), the latest chapter, and nothing before an update opened
func TestLibraryEntryShowsTheUpdateCounts(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, "series:\n  - https://a.example/one\n  - https://b.example/two\n")

	cache := library.LoadCache(library.CachePath(a.ctrl.lib.path))
	files := 340
	cache.Set("https://a.example/one", "", library.CacheEntry{Title: "One", Chapters: 12, Result: library.CacheOK, Saved: 2, Existing: 338, Locked: 1, Latest: 341, LastSaved: "One 341.cbz", Files: &files})
	if err := cache.Save(library.CachePath(a.ctrl.lib.path)); err != nil {
		t.Fatal(err)
	}

	dto := a.CheckLibrary()
	one, never := dto.Entries[0], dto.Entries[1]
	if one.Files == nil || *one.Files != 340 || one.Existing != 338 || one.Locked != 1 || one.Latest != 341 || one.LastSaved != "One 341.cbz" {
		t.Errorf("updated entry = %+v, want 340 files, 338 existing, 1 locked, latest 341", one)
	}
	if never.Files != nil || never.Latest != 0 || never.LastSaved != "" || never.Last != nil {
		t.Errorf("never updated entry = %+v, want no counts", never)
	}
}

func TestLibraryMarksInvalidEntryWithReason(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, "series:\n  - ftp://a.example/x\n  - url: https://b.example/x\n    format: zip\n  - url: https://c.example\n    formt: cbz\n")

	entries := a.CheckLibrary().Entries
	if len(entries) != 3 {
		t.Fatalf("entries = %d, want 3", len(entries))
	}

	notURL := entries[0].Invalid
	if notURL == nil || notURL.ReasonMsg == nil || notURL.ReasonMsg.Key != "library.invalid.notURL" || !notURL.Editable {
		t.Errorf("a non-URL entry = %+v, want library.invalid.notURL and editable", notURL)
	}

	bad := entries[1].Invalid
	if bad == nil || bad.Reason == "" || bad.Key != "format" || !bad.Editable {
		t.Errorf("a bad value = %+v, want its reason, the format key and editable", bad)
	}

	parse := entries[2].Invalid
	if parse == nil || parse.Key != "formt" || parse.Editable {
		t.Errorf("an unknown key = %+v, want the formt key and not editable", parse)
	}
}

func TestLibraryBrokenFileKeepsLastEntriesLocked(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, "series:\n  - https://a.example/one\n  - https://b.example/two\n")
	before := libraryIDs(a.CheckLibrary())

	broken := "series: [\n  - https://a.example/one\n"
	writeLibrary(t, a, broken)
	dto := a.CheckLibrary()
	if dto.Error == nil || dto.Error.Reason == "" {
		t.Fatalf("error = %+v, want the file's problem", dto.Error)
	}
	if !reflect.DeepEqual(libraryIDs(dto), before) {
		t.Errorf("entries %v, want the last good ones %v", libraryIDs(dto), before)
	}
	if dto.Text != broken {
		t.Errorf("text %q, want the broken file as it is", dto.Text)
	}

	writeLibrary(t, a, "series:\n  - https://a.example/one\n")
	if dto := a.CheckLibrary(); dto.Error != nil || len(dto.Entries) != 1 {
		t.Errorf("after the fix: error %+v, %d entries; want none and 1", dto.Error, len(dto.Entries))
	}
}

func TestLibraryIsPushedOnlyWhenItChanges(t *testing.T) {
	a, sink, _ := newTestApp(t, 0)
	writeLibrary(t, a, "series:\n  - https://a.example/one\n")
	a.launch()
	defer a.shutdown(context.Background())

	a.CheckLibrary()
	waitUntil(t, "the first push", func() bool { return len(sink.named("library")) == 1 })

	gen := a.ctrl.lib.generation()
	a.CheckLibrary()
	a.CheckLibrary()
	time.Sleep(30 * time.Millisecond)
	if g := a.ctrl.lib.generation(); g != gen {
		t.Errorf("generation moved from %d to %d with no change", gen, g)
	}
	if n := len(sink.named("library")); n != 1 {
		t.Errorf("%d library pushes with no change, want 1", n)
	}

	writeLibrary(t, a, "series:\n  - https://a.example/one\n  - https://b.example/two\n")
	a.CheckLibrary()
	waitUntil(t, "the push of the change", func() bool { return len(sink.named("library")) == 2 })
}

func TestLibraryIgnoresGuiOptions(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, "series:\n  - https://a.example/one\n")
	before, err := a.ReloadLibrary()
	if err != nil {
		t.Fatal(err)
	}

	o := a.Options()
	o.Format, o.Language = "pdf", "ja"
	if err := a.SetOptions(o); err != nil {
		t.Fatal(err)
	}

	after, err := a.ReloadLibrary()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("the library changed with the app's options:\nbefore %+v\nafter  %+v", before, after)
	}
	if after.Defaults.Values.Format != "cbz" {
		t.Errorf("defaults format %q, want the library's own cbz", after.Defaults.Values.Format)
	}
}

func TestLibraryControlsCoverEveryKey(t *testing.T) {
	for _, k := range library.Keys() {
		if _, control := libraryControls[k.Name]; !control {
			t.Errorf("library key %q has no libraryControls entry", k.Name)
		}
	}

	fields := map[string]bool{}
	typ := reflect.TypeOf(OptionsDTO{})
	for i := range typ.NumField() {
		tag := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
		fields[tag] = true
	}
	for flag, field := range libraryControls {
		// volumes and chapters are no OptionsDTO field: each is an option under another name
		if !fields[field] && field != "volumes" && field != "chapters" {
			t.Errorf("libraryControls[%q] = %q, which is no OptionsDTO field", flag, field)
		}
	}
}

func TestLibraryEntryIDsSurviveAReload(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://c.example/3\n")
	before := libraryIDs(a.CheckLibrary())

	// b goes, a and c stay, new comes first
	writeLibrary(t, a, "series:\n  - https://new.example\n  - https://a.example/1\n  - https://c.example/3\n")
	dto := a.CheckLibrary()
	ids := libraryIDs(dto)
	if ids["https://a.example/1"] != before["https://a.example/1"] || ids["https://c.example/3"] != before["https://c.example/3"] {
		t.Errorf("ids %v, want a and c to keep %v", ids, before)
	}
	if _, ok := ids["https://new.example"]; !ok || slices.Contains([]int{before["https://a.example/1"], before["https://b.example/2"], before["https://c.example/3"]}, ids["https://new.example"]) {
		t.Errorf("new entry id %d, want a new one", ids["https://new.example"])
	}
	if dto.Entries[0].FileTag != "added" || dto.Entries[1].FileTag != "" {
		t.Errorf("file tags %q, %q; want added and none", dto.Entries[0].FileTag, dto.Entries[1].FileTag)
	}
	if dto.Notice == nil || dto.Notice.Added != 1 || dto.Notice.Removed != 1 || dto.Notice.Changed != 0 {
		t.Errorf("notice %+v, want one added and one removed", dto.Notice)
	}

	// the entry at position 1 changes its URL, so it keeps that position's ID
	writeLibrary(t, a, "series:\n  - https://new.example\n  - https://y.example/9\n  - https://c.example/3\n")
	dto = a.CheckLibrary()
	if got := libraryIDs(dto)["https://y.example/9"]; got != before["https://a.example/1"] {
		t.Errorf("position id %d, want the id of the entry it replaced, %d", got, before["https://a.example/1"])
	}
	if dto.Entries[1].FileTag != "changed" {
		t.Errorf("file tag %q for the replaced entry, want changed", dto.Entries[1].FileTag)
	}

	if dto.Notice == nil || dto.Notice.Changed != 1 {
		t.Errorf("notice %+v, want one changed", dto.Notice)
	}
	a.DismissLibraryNotice()
	if a.Library().Notice != nil {
		t.Errorf("dismissing the notice left %+v", a.Library().Notice)
	}
}

func TestLibraryReadRecoversWhenTheFileReadsAgain(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a file that can be made unreadable, which root and Windows can't")
	}
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, "series:\n  - https://a.example/one\n")
	a.CheckLibrary()

	if err := os.Chmod(a.ctrl.lib.path, 0); err != nil {
		t.Fatal(err)
	}
	if dto := a.CheckLibrary(); dto.Error == nil {
		t.Fatal("an unreadable file gave no error")
	}
	if err := os.Chmod(a.ctrl.lib.path, 0600); err != nil {
		t.Fatal(err)
	}
	if dto := a.CheckLibrary(); dto.Error != nil || len(dto.Entries) != 1 {
		t.Errorf("after it reads again: error %+v, %d entries; want none and 1", dto.Error, len(dto.Entries))
	}
}

func TestLibraryNoticeAccumulatesUntilDismissed(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")

	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n")
	a.CheckLibrary()
	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://c.example/3\n")
	dto := a.CheckLibrary()
	if dto.Notice == nil || dto.Notice.Added != 2 {
		t.Fatalf("notice %+v, want both additions counted", dto.Notice)
	}
	if dto.Entries[1].FileTag != "added" || dto.Entries[2].FileTag != "added" {
		t.Errorf("file tags %q, %q; want added", dto.Entries[1].FileTag, dto.Entries[2].FileTag)
	}

	// a reload with nothing changed keeps the notice and the tags
	dto, err := a.ReloadLibrary()
	if err != nil {
		t.Fatal(err)
	}
	if dto.Notice == nil || dto.Notice.Added != 2 || dto.Entries[2].FileTag != "added" {
		t.Errorf("after a reload: notice %+v, tag %q; want both kept", dto.Notice, dto.Entries[2].FileTag)
	}

	a.DismissLibraryNotice()
	dto = a.Library()
	if dto.Notice != nil || dto.Entries[1].FileTag != "" || dto.Entries[2].FileTag != "" {
		t.Errorf("after dismissing: notice %+v, tags %q, %q; want none", dto.Notice, dto.Entries[1].FileTag, dto.Entries[2].FileTag)
	}

	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://c.example/3\n  - https://d.example/4\n")
	dto = a.CheckLibrary()
	if dto.Notice == nil || dto.Notice.Added != 1 || dto.Entries[3].FileTag != "added" || dto.Entries[1].FileTag != "" {
		t.Errorf("a later change: notice %+v; want one new, reported afresh", dto.Notice)
	}
}

func TestLibraryMatchesEntriesOfOneURLByLanguage(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    language: es\n  - url: https://a.example/1\n    language: en\n")
	es, en := a.Library().Entries[0].ID, a.Library().Entries[1].ID
	if es == en {
		t.Fatal("two entries share an id")
	}

	writeLibrary(t, a, "series:\n  - url: https://a.example/1\n    language: en\n  - url: https://a.example/1\n    language: es\n")
	dto := a.CheckLibrary()
	if dto.Entries[0].ID != en || dto.Entries[1].ID != es {
		t.Errorf("ids after the swap %d, %d; want %d, %d", dto.Entries[0].ID, dto.Entries[1].ID, en, es)
	}
	if dto.Notice != nil || dto.Entries[0].FileTag != "" {
		t.Errorf("a swap is no change: notice %+v, tag %q", dto.Notice, dto.Entries[0].FileTag)
	}
}

func TestLibraryBadDefaultListsTheSeriesLocked(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, "defaults:\n  format: zip\nseries:\n  - https://a.example/1\n  - url: https://b.example/2\n    language: en\n")
	cache := library.LoadCache(library.CachePath(a.ctrl.lib.path))
	cache.Set("https://b.example/2", "en", library.CacheEntry{Title: "Dos"})
	if err := cache.Save(library.CachePath(a.ctrl.lib.path)); err != nil {
		t.Fatal(err)
	}

	dto := a.CheckLibrary()
	if dto.Error == nil || dto.Error.Reason == "" {
		t.Fatalf("error %+v, want the defaults' problem", dto.Error)
	}
	if len(dto.Entries) != 2 {
		t.Fatalf("entries %d, want the file's two series", len(dto.Entries))
	}
	if dto.Entries[1].Title != "Dos" || dto.Entries[1].Values.Format != "cbz" {
		t.Errorf("second series = %+v, want its cache title and the baseline values", dto.Entries[1])
	}
}

func TestLibraryInvalidEntryKeepsItsOtherSettings(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, "series:\n  - url: https://a.example/1\n    format: zip\n    language: en\n")
	cache := library.LoadCache(library.CachePath(a.ctrl.lib.path))
	cache.Set("https://a.example/1", "en", library.CacheEntry{Title: "Uno"})
	if err := cache.Save(library.CachePath(a.ctrl.lib.path)); err != nil {
		t.Fatal(err)
	}

	e := a.CheckLibrary().Entries[0]
	if e.Invalid == nil || e.Invalid.Key != "format" {
		t.Fatalf("invalid %+v, want the format key", e.Invalid)
	}
	if e.Values.Language != "en" || e.Title != "Uno" || !slices.Contains(e.Own, "language") {
		t.Errorf("language %q, title %q, own %v; want en, Uno and language set", e.Values.Language, e.Title, e.Own)
	}
}

func TestLibraryDefaultsCarryTheirVolumeRanges(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, "defaults:\n  volumes: 1-3/4-6\nseries:\n  - https://a.example/1\n")
	d := a.CheckLibrary().Defaults
	if d.Volumes != "1-3/4-6" || d.Values.PackAs != "volumes" || !slices.Contains(d.Own, "volumes") {
		t.Errorf("defaults volumes %q, pack as %q, own %v; want the ranges kept", d.Volumes, d.Values.PackAs, d.Own)
	}
}

func TestLibraryFolderIsBlankUntilTheFileNamesOne(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, "series:\n  - https://a.example/1\n")
	dto := a.CheckLibrary()
	if dto.OutputDir != "" || dto.Defaults.Values.OutputDir != "" || dto.Entries[0].Values.OutputDir != "" {
		t.Errorf("output folders %q, %q, %q; want none named", dto.OutputDir, dto.Defaults.Values.OutputDir, dto.Entries[0].Values.OutputDir)
	}
	var ue *uiError
	if err := a.OpenLibraryFolder(); !errors.As(err, &ue) || ue.Key != "errors.libraryNoFolder" {
		t.Errorf("OpenLibraryFolder() = %v, want errors.libraryNoFolder", err)
	}

	dir := t.TempDir()
	writeLibrary(t, a, fmt.Sprintf("defaults:\n  output-dir: %q\nseries:\n  - https://a.example/1\n", filepath.ToSlash(dir)))
	if got := a.CheckLibrary().OutputDir; got != filepath.ToSlash(dir) {
		t.Errorf("output folder %q, want the one the file names %q", got, filepath.ToSlash(dir))
	}
}

func TestStateReportsTheCountWithoutLibraryBeingCalled(t *testing.T) {
	c, _, _ := newTestController(t, false, nil)
	if err := os.WriteFile(c.lib.path, []byte("series:\n  - https://a.example/1\n  - https://b.example/2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a := newApp(c, &fakeSink{}, "", "", "v1")
	if n := a.State().Library.Count; n != 2 {
		t.Errorf("State().Library.Count = %d, want 2 from the session's read", n)
	}
}

// assertNoNullSlices fails when a slice field of v marshals as null
func assertNoNullSlices(t *testing.T, name string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		t.Fatal(err)
	}
	slicesKeys := map[string]bool{"entries": true, "own": true, "rows": true, "failures": true, "failedIDs": true, "keys": true}
	var walk func(path string, n any)
	walk = func(path string, n any) {
		switch n := n.(type) {
		case map[string]any:
			for k, child := range n {
				if slicesKeys[k] && child == nil {
					t.Errorf("%s.%s is null, want an empty array", name, k)
				}
				walk(path+"."+k, child)
			}
		case []any:
			for i, child := range n {
				walk(fmt.Sprintf("%s[%d]", path, i), child)
			}
		}
	}
	walk(name, tree)
}

func TestLibraryDTOsHaveNoNullSlices(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	assertNoNullSlices(t, "LibraryRun", a.LibraryRun())
	assertNoNullSlices(t, "LibraryKeys", a.LibraryKeys())
	assertNoNullSlices(t, "Library(missing)", a.CheckLibrary())

	writeLibrary(t, a, "defaults:\n  format: zip\nseries:\n  - https://a.example/1\n")
	assertNoNullSlices(t, "Library(locked)", a.CheckLibrary())
	writeLibrary(t, a, "series: [\n")
	assertNoNullSlices(t, "Library(broken)", a.CheckLibrary())
}

func TestLibraryPicksUpAFileCreatedAfterLaunch(t *testing.T) {
	c, _, _ := newTestController(t, false, nil)
	a := newApp(c, &fakeSink{}, "", "", "v1.2.3")
	if n := len(a.Library().Entries); n != 0 {
		t.Fatalf("entries before the file exists: %d", n)
	}

	writeLibrary(t, a, "series:\n  - https://a.example/1\n")
	if n := len(a.Library().Entries); n != 1 {
		t.Errorf("entries after the file was created: %d, want 1 from Library()", n)
	}
}

func TestLibraryFixingADefaultDoesNotChangeOwnErrors(t *testing.T) {
	a := newLibraryApp(t, "defaults:\n  format: zip\nseries:\n  - url: https://a.example/1\n    format: zip\n  - https://b.example/2\n")
	writeLibrary(t, a, "defaults:\n  format: cbz\nseries:\n  - url: https://a.example/1\n    format: zip\n  - https://b.example/2\n")

	dto := a.CheckLibrary()
	if dto.Error != nil {
		t.Fatalf("error %+v after fixing the defaults", dto.Error)
	}
	if dto.Notice != nil || dto.Entries[0].FileTag != "" {
		t.Errorf("notice %+v, tag %q; want no change for the entry with its own error", dto.Notice, dto.Entries[0].FileTag)
	}
}

func TestLibraryRebaseKeepsTheAppsOwnWrites(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n")
	if dto, _ := a.ReloadLibrary(); dto.Notice == nil || dto.Notice.Added != 1 {
		t.Fatalf("notice %+v before the write, want the one added", dto.Notice)
	}

	// the app's own write keeps the outside change in the notice and adds no tag
	dto, err := a.AddLibraryEntry("https://c.example/3")
	if err != nil {
		t.Fatal(err)
	}
	if dto.Notice == nil || dto.Notice.Added != 1 || dto.Entries[1].FileTag != "added" || dto.Entries[2].FileTag != "" {
		t.Errorf("after the write: notice %+v, tags %q, %q; want the outside one only", dto.Notice, dto.Entries[1].FileTag, dto.Entries[2].FileTag)
	}

	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://c.example/3\n  - https://d.example/4\n")
	dto = a.CheckLibrary()
	if dto.Notice == nil || dto.Notice.Added != 2 || dto.Entries[3].FileTag != "added" || dto.Entries[2].FileTag != "" {
		t.Errorf("another outside change: notice %+v; want two added, the new one tagged", dto.Notice)
	}
}

// libraryText is the series.yaml as it is on disk
func libraryText(t *testing.T, a *App) string {
	t.Helper()
	raw, err := os.ReadFile(a.ctrl.lib.path)
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}

// uiKey is the message key of err, "" when err isn't a window error
func uiKey(err error) string {
	var ue *uiError
	if errors.As(err, &ue) {
		return ue.Key
	}

	return ""
}

func TestAddLibraryEntryCreatesTheFileWithOutputDir(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	dto, err := a.AddLibraryEntry("  https://a.example/1 ")
	if err != nil {
		t.Fatal(err)
	}
	if !dto.Exists || len(dto.Entries) != 1 || dto.Entries[0].URL != "https://a.example/1" {
		t.Fatalf("library %+v, want the one series, trimmed", dto)
	}
	dir := a.ctrl.Settings().OutputDir
	if dto.OutputDir != dir || !strings.Contains(libraryText(t, a), "output-dir") {
		t.Errorf("output folder %q, file %q; want %q written in the same save", dto.OutputDir, libraryText(t, a), dir)
	}
}

func TestOpeningALibraryWithoutOutputDirWritesIt(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	if strings.Contains(libraryText(t, a), "output-dir") {
		t.Fatal("the session-start read wrote output-dir")
	}

	dir := a.ctrl.Settings().OutputDir
	if dto := a.Library(); dto.OutputDir != dir {
		t.Errorf("output folder %q, want %q", dto.OutputDir, dir)
	}
	if !strings.Contains(libraryText(t, a), "output-dir") {
		t.Fatalf("file after opening the library: %q, want output-dir", libraryText(t, a))
	}
	logged := false
	for _, l := range a.ctrl.Log() {
		logged = logged || strings.HasPrefix(l.Text, "series.yaml now names the output folder ")
	}
	if !logged {
		t.Error("the write is not logged")
	}

	before := libraryText(t, a)
	a.Library()
	if libraryText(t, a) != before {
		t.Error("a second look rewrote the file")
	}
}

func TestOutputDirIsNamedOncePerLaunch(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	a.Library()
	if !strings.Contains(libraryText(t, a), "output-dir") {
		t.Fatal("the first read did not name the output folder")
	}

	writeLibrary(t, a, "series:\n  - https://a.example/1\n")
	before := libraryText(t, a)
	a.Library()
	if libraryText(t, a) != before {
		t.Errorf("a read after output-dir was removed by hand wrote it back:\n%s", libraryText(t, a))
	}
}

func TestAddLibraryEntryRefusesADuplicate(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	before := libraryText(t, a)
	if _, err := a.AddLibraryEntry("https://a.example/1"); uiKey(err) != "errors.libraryDuplicate" {
		t.Errorf("error %v, want errors.libraryDuplicate", err)
	}
	if libraryText(t, a) != before {
		t.Error("a refused add changed the file")
	}

	// the same URL in another language is another series
	writeLibrary(t, a, "defaults:\n  language: es\nseries:\n  - url: https://a.example/1\n    language: en\n")
	if _, err := a.AddLibraryEntry("https://a.example/1"); err != nil {
		t.Errorf("an add in another language: %v", err)
	}
}

func TestSetLibraryOptionRefusesABadValue(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	id := a.CheckLibrary().Entries[0].ID
	before := libraryText(t, a)
	if _, err := a.SetLibraryOption(id, "format", "zip"); err == nil {
		t.Fatal("format zip was accepted")
	}
	if libraryText(t, a) != before {
		t.Errorf("a refused value changed the file to %q", libraryText(t, a))
	}
}

func TestSetLibraryOptionRefusesBrowserVisibleOnAnEntry(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	id := a.CheckLibrary().Entries[0].ID
	before := libraryText(t, a)
	_, err := a.SetLibraryOption(id, "browser-visible", "true")
	if err == nil || !strings.Contains(err.Error(), "browser-visible") {
		t.Errorf("error %v, want the browser-visible refusal", err)
	}
	if libraryText(t, a) != before {
		t.Error("a refused key changed the file")
	}
}

func TestLibraryWriteReappliesAfterADiskChange(t *testing.T) {
	a := newLibraryApp(t, "# mine\nseries:\n  - https://a.example/1\n")
	// the file changes on disk after the app read it, so the app's save is refused
	writeLibrary(t, a, "# mine\nseries:\n  - https://a.example/1\n  - https://b.example/2\n")

	dto, err := a.AddLibraryEntry("https://c.example/3")
	if err != nil {
		t.Fatal(err)
	}
	if dto.Notice == nil || dto.Notice.Added != 1 {
		t.Fatalf("notice %+v, want the outside addition", dto.Notice)
	}
	if dto.Entries[1].URL != "https://b.example/2" || dto.Entries[1].FileTag != "added" {
		t.Errorf("the outside series %q tagged %q, want added", dto.Entries[1].URL, dto.Entries[1].FileTag)
	}
	if dto.Entries[2].URL != "https://c.example/3" || dto.Entries[2].FileTag != "" {
		t.Errorf("the app's series %q tagged %q, want no tag", dto.Entries[2].URL, dto.Entries[2].FileTag)
	}
	text := libraryText(t, a)
	for _, want := range []string{"# mine", "https://b.example/2", "https://c.example/3"} {
		if !strings.Contains(text, want) {
			t.Errorf("file %q lacks %q", text, want)
		}
	}
}

func TestLibraryWriteRefusedWhenTheFileBroke(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	writeLibrary(t, a, "series: [\n")
	if _, err := a.AddLibraryEntry("https://b.example/2"); uiKey(err) != "errors.libraryUnreadable" {
		t.Errorf("error %v, want errors.libraryUnreadable", err)
	}
	if libraryText(t, a) != "series: [\n" {
		t.Errorf("a refused write changed the broken file to %q", libraryText(t, a))
	}
}

func TestLibraryReloadTagsAddedAndChanged(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n  - url: https://b.example/2\n    language: es\n")
	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - url: https://b.example/2\n    language: en\n  - https://c.example/3\n")

	dto, err := a.ReloadLibrary()
	if err != nil {
		t.Fatal(err)
	}
	if dto.Notice == nil || dto.Notice.Added != 1 || dto.Notice.Changed != 1 {
		t.Fatalf("notice %+v, want one added and one changed", dto.Notice)
	}
	if dto.Entries[0].FileTag != "" || dto.Entries[1].FileTag != "changed" || dto.Entries[2].FileTag != "added" {
		t.Errorf("tags %q, %q, %q; want none, changed, added", dto.Entries[0].FileTag, dto.Entries[1].FileTag, dto.Entries[2].FileTag)
	}
}

func TestLibraryWritesRefusedWhileUpdating(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	id := a.CheckLibrary().Entries[0].ID
	a.ctrl.lib.mu.Lock()
	a.ctrl.lib.running.Store(true)
	a.ctrl.lib.mu.Unlock()

	before := libraryText(t, a)
	if _, err := a.AddLibraryEntry("https://b.example/2"); err != errLibraryUpdating {
		t.Errorf("AddLibraryEntry() = %v, want errLibraryUpdating", err)
	}
	if _, err := a.SetLibraryOption(id, "format", "pdf"); err != errLibraryUpdating {
		t.Errorf("SetLibraryOption() = %v, want errLibraryUpdating", err)
	}
	if _, err := a.ChooseLibraryFolder("Pick"); err != errLibraryUpdating {
		t.Errorf("ChooseLibraryFolder() = %v, want errLibraryUpdating", err)
	}
	a.Library()
	if libraryText(t, a) != before {
		t.Errorf("writes while updating changed the file to %q", libraryText(t, a))
	}
}

func TestLibraryBindingsKeepComments(t *testing.T) {
	a := newLibraryApp(t, "# my library\ndefaults:\n  # the format I like\n  format: epub\nseries:\n  # first one\n  - https://a.example/1\n  - url: https://b.example/2 # trailing\n    language: es\n")
	ids := libraryIDs(a.CheckLibrary())
	b := ids["https://b.example/2"]

	steps := map[string]func() (LibraryDTO, error){
		"SetLibraryDefault":   func() (LibraryDTO, error) { return a.SetLibraryDefault("volumes", "1-3") },
		"AddLibraryEntry":     func() (LibraryDTO, error) { return a.AddLibraryEntry("https://c.example/3") },
		"SetLibraryEntryURL":  func() (LibraryDTO, error) { return a.SetLibraryEntryURL(b, "https://b.example/9") },
		"SetLibraryOption":    func() (LibraryDTO, error) { return a.SetLibraryOption(b, "format", "pdf") },
		"ClearLibraryOption":  func() (LibraryDTO, error) { return a.ClearLibraryOption(b, "language") },
		"MoveLibraryEntry":    func() (LibraryDTO, error) { return a.MoveLibraryEntry(b, 0) },
		"ClearLibraryDefault": func() (LibraryDTO, error) { return a.ClearLibraryDefault("volumes") },
	}
	for _, name := range slices.Sorted(maps.Keys(steps)) {
		dto, err := steps[name]()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if dto.Text != libraryText(t, a) {
			t.Errorf("%s: the returned text is not the file", name)
		}
	}

	text := libraryText(t, a)
	for _, want := range []string{"# my library", "# the format I like", "# first one", "# trailing", "https://b.example/9"} {
		if !strings.Contains(text, want) {
			t.Errorf("file %q lost %q", text, want)
		}
	}
}

func TestSetLibraryDefaultToTheBuiltInDefaultClearsIt(t *testing.T) {
	a := newLibraryApp(t, "defaults:\n  format: epub\nseries:\n  - https://a.example/1\n")
	dto, err := a.SetLibraryDefault("format", "cbz")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(libraryText(t, a), "format") || slices.Contains(dto.Defaults.Own, "format") {
		t.Errorf("file %q, own %v; want format cleared", libraryText(t, a), dto.Defaults.Own)
	}
}

func TestSetLibraryDefaultFixesABrokenDefault(t *testing.T) {
	a := newLibraryApp(t, "defaults:\n  format: zip\nseries:\n  - url: https://a.example/1\n    format: zip\n")
	if dto := a.CheckLibrary(); dto.Error == nil {
		t.Fatal("the defaults should not resolve before the fix")
	}
	dto, err := a.SetLibraryDefault("format", "pdf")
	if err != nil {
		t.Fatalf("fixing the default: %v", err)
	}
	if dto.Error != nil {
		t.Errorf("error %+v after the fix", dto.Error)
	}
}

func TestClearLibraryOptionsClearsRetriesAndConcurrency(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    format: epub\n    retry: 3\n    concurrency: 2\n    concurrency-pages: 4\n    language: en\n")
	id := a.CheckLibrary().Entries[0].ID
	if _, err := a.ClearLibraryOptions(id); err != nil {
		t.Fatal(err)
	}
	text := libraryText(t, a)
	if strings.Contains(text, "format") || strings.Contains(text, "language") || strings.Contains(text, "retry") || strings.Contains(text, "concurrency") {
		t.Errorf("file %q, want every control's option cleared", text)
	}
}

func TestLibraryShowsRetriesAndConcurrencyAsControls(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    output-dir: /downloads\n    retry: 3\n    concurrency: 2\n    concurrency-pages: 4\n")
	dto := a.CheckLibrary()
	e := dto.Entries[0]
	if e.Values.Retry != 3 || e.Values.Concurrency != 2 || e.Values.ConcurrencyPages != 4 {
		t.Errorf("entry values retry %d, concurrency %d, pages %d; want 3, 2, 4", e.Values.Retry, e.Values.Concurrency, e.Values.ConcurrencyPages)
	}
	for _, field := range []string{"retry", "concurrency", "concurrencyPages"} {
		if !slices.Contains(e.Own, field) {
			t.Errorf("own %v, want %s", e.Own, field)
		}
	}

	fields := map[string]string{}
	for _, k := range a.LibraryKeys() {
		fields[k.Name] = k.Field
	}
	for name, field := range map[string]string{"retry": "retry", "concurrency": "concurrency", "concurrency-pages": "concurrencyPages"} {
		if fields[name] != field {
			t.Errorf("key %q shows as %q, want %q", name, fields[name], field)
		}
	}
}

func TestLibraryDefaultsSetRetriesAndConcurrency(t *testing.T) {
	a := newLibraryApp(t, "defaults:\n  output-dir: /downloads\n  concurrency-pages: 4\n  retry: 0\nseries:\n  - https://a.example/1\n")
	dto := a.CheckLibrary()
	if dto.Defaults.Values.ConcurrencyPages != 4 || dto.Defaults.Values.Retry != 0 || dto.Defaults.Values.Concurrency != 5 {
		t.Errorf("defaults %+v, want pages 4, retry 0, concurrency 5", dto.Defaults.Values)
	}
	if !slices.Contains(dto.Defaults.Own, "concurrencyPages") || !slices.Contains(dto.Defaults.Own, "retry") {
		t.Errorf("defaults own %v, want concurrencyPages and retry", dto.Defaults.Own)
	}
}

func TestClearLibraryOptionsKeepsOutputDirAndComments(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    format: epub\n    output-dir: /downloads # kept\n    retry: 3\n")
	id := a.CheckLibrary().Entries[0].ID
	dto, err := a.ClearLibraryOptions(id)
	if err != nil {
		t.Fatal(err)
	}
	text := libraryText(t, a)
	if strings.Contains(text, "format") || strings.Contains(text, "retry") || !strings.Contains(text, "output-dir: /downloads # kept") {
		t.Errorf("file %q, want output-dir left with its comment, and the controls cleared", text)
	}
	if !slices.Contains(dto.Entries[0].Own, "outputDir") {
		t.Errorf("own %v, want outputDir kept", dto.Entries[0].Own)
	}
}

func TestMoveLibraryEntryKeepsIDs(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://c.example/3\n")
	before := libraryIDs(a.CheckLibrary())
	dto, err := a.MoveLibraryEntry(before["https://a.example/1"], 2)
	if err != nil {
		t.Fatal(err)
	}
	if dto.Entries[2].URL != "https://a.example/1" || !reflect.DeepEqual(libraryIDs(dto), before) {
		t.Errorf("entries after the move: %+v; want the first at the end with its ID", dto.Entries)
	}
}

func TestAppWriteRaisesNoNoticeOrTags(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	id := a.CheckLibrary().Entries[0].ID
	dto, err := a.AddLibraryEntry("https://b.example/2")
	if err != nil {
		t.Fatal(err)
	}
	if dto, err = a.SetLibraryOption(id, "format", "pdf"); err != nil {
		t.Fatal(err)
	}
	if dto.Notice != nil {
		t.Errorf("notice %+v after the app's writes", dto.Notice)
	}
	for _, e := range dto.Entries {
		if e.FileTag != "" {
			t.Errorf("tag %q on %s after the app's writes", e.FileTag, e.URL)
		}
	}
}

func TestSetLibraryEntryURLEmptyRemovesTheEntry(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n  - https://b.example/2\n")
	id := a.CheckLibrary().Entries[0].ID
	dto, err := a.SetLibraryEntryURL(id, "  ")
	if err != nil {
		t.Fatal(err)
	}
	if len(dto.Entries) != 1 || dto.Entries[0].URL != "https://b.example/2" {
		t.Errorf("entries %+v, want only the second", dto.Entries)
	}
}

func TestLibraryOutputFolderNamedNoneIsRefusedAsNoFolder(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	var ue *uiError
	if err := a.OpenLibraryFolder(); !errors.As(err, &ue) || ue.Key != "errors.libraryNoFolder" {
		t.Errorf("OpenLibraryFolder() = %v, want errors.libraryNoFolder", err)
	}
}

func TestSetLibraryDefaultFixesOneOfTwoBadDefaults(t *testing.T) {
	const text = "defaults:\n  format: zip\n  jpeg-quality: 900\nseries:\n  - https://a.example/1\n"
	a := newLibraryApp(t, text)
	if _, err := a.SetLibraryDefault("format", "zip"); err == nil {
		t.Fatal("the bad format was accepted again")
	}
	if _, err := a.SetLibraryDefault("format", "pdf"); err != nil {
		t.Fatalf("fixing format while jpeg-quality is still bad: %v", err)
	}
	if !strings.Contains(libraryText(t, a), "format: pdf") {
		t.Errorf("file %q, want format pdf", libraryText(t, a))
	}

	b := newLibraryApp(t, text)
	if _, err := b.ClearLibraryDefault("format"); err != nil {
		t.Fatalf("clearing format while jpeg-quality is still bad: %v", err)
	}
	if strings.Contains(libraryText(t, b), "format") {
		t.Errorf("file %q, want format cleared", libraryText(t, b))
	}
}

func TestSetLibraryEntryURLOnABadEntryIsAccepted(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    format: zip\n")
	id := a.CheckLibrary().Entries[0].ID
	dto, err := a.SetLibraryEntryURL(id, "https://b.example/2")
	if err != nil {
		t.Fatalf("changing the URL of a bad entry: %v", err)
	}
	if dto.Entries[0].ID != id || dto.Entries[0].URL != "https://b.example/2" || dto.Entries[0].Invalid == nil {
		t.Errorf("entry %+v, want the same id, the new URL, and still invalid", dto.Entries[0])
	}
}

func TestClearLibraryOptionOnABadEntryIsAccepted(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    format: zip\n    jpeg-quality: 900\n")
	id := a.CheckLibrary().Entries[0].ID
	if _, err := a.ClearLibraryOption(id, "format"); err != nil {
		t.Fatalf("clearing the first of two bad keys: %v", err)
	}
	text := libraryText(t, a)
	if strings.Contains(text, "format") || !strings.Contains(text, "jpeg-quality: 900") {
		t.Errorf("file %q, want format gone and jpeg-quality kept", text)
	}
}

func TestSecondBadValueOnABadEntryIsRefused(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    format: zip\n")
	id := a.CheckLibrary().Entries[0].ID
	before := libraryText(t, a)
	if _, err := a.SetLibraryOption(id, "jpeg-quality", "900"); err == nil {
		t.Fatal("a second bad value was accepted on an entry that already fails")
	}
	if libraryText(t, a) != before {
		t.Errorf("a refused value changed the file to %q", libraryText(t, a))
	}
}

func TestDuplicateThroughURLIsRefusedAndKeepsIDs(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://c.example/3\n  - https://d.example/4\n")
	before := libraryIDs(a.CheckLibrary())
	dto, err := a.SetLibraryEntryURL(before["https://a.example/1"], "https://d.example/4")
	if uiKey(err) != "errors.libraryDuplicate" {
		t.Errorf("error %v, want errors.libraryDuplicate", err)
	}
	if !reflect.DeepEqual(libraryIDs(dto), before) {
		t.Errorf("ids %v after a refused URL change, want %v", libraryIDs(dto), before)
	}
}

func TestDuplicateThroughLanguageIsRefused(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    language: es\n  - url: https://a.example/1\n    language: en\n")
	es := a.CheckLibrary().Entries[0].ID
	before := libraryText(t, a)
	if _, err := a.SetLibraryOption(es, "language", "en"); uiKey(err) != "errors.libraryDuplicate" {
		t.Errorf("setting language en: error %v, want errors.libraryDuplicate", err)
	}
	if libraryText(t, a) != before {
		t.Error("a refused language changed the file")
	}

	b := newLibraryApp(t, "series:\n  - https://a.example/1\n  - url: https://a.example/1\n    language: en\n")
	second := b.CheckLibrary().Entries[1].ID
	if _, err := b.ClearLibraryOption(second, "language"); uiKey(err) != "errors.libraryDuplicate" {
		t.Errorf("clearing language: error %v, want errors.libraryDuplicate", err)
	}
}

func TestLegitimateURLChangeKeepsTheID(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n  - https://b.example/2\n")
	id := a.CheckLibrary().Entries[0].ID
	dto, err := a.SetLibraryEntryURL(id, "https://z.example/9")
	if err != nil {
		t.Fatal(err)
	}
	if dto.Entries[0].ID != id {
		t.Errorf("id %d after the URL change, want %d", dto.Entries[0].ID, id)
	}
}

func TestAppRemovalOfAChangedEntryIsNoChange(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    language: es\n  - https://b.example/2\n")
	writeLibrary(t, a, "series:\n  - url: https://a.example/1\n    language: en\n  - https://b.example/2\n")
	dto := a.CheckLibrary()
	if dto.Notice == nil || dto.Notice.Changed != 1 {
		t.Fatalf("notice %+v, want one changed", dto.Notice)
	}

	dto, err := a.RemoveLibraryEntry(dto.Entries[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if dto.Notice != nil {
		t.Errorf("notice %+v after the app removed the changed series, want none", dto.Notice)
	}
}

func TestMoveOutOfRangeMovesToTheNearestEnd(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://c.example/3\n")
	ids := libraryIDs(a.CheckLibrary())
	dto, err := a.MoveLibraryEntry(ids["https://a.example/1"], 9)
	if err != nil {
		t.Fatalf("moving past the end: %v", err)
	}
	if dto.Entries[2].URL != "https://a.example/1" {
		t.Errorf("order %+v, want the first at the end", dto.Entries)
	}
	dto, err = a.MoveLibraryEntry(ids["https://a.example/1"], -3)
	if err != nil {
		t.Fatalf("moving before the start: %v", err)
	}
	if dto.Entries[0].URL != "https://a.example/1" {
		t.Errorf("order %+v, want it first again", dto.Entries)
	}
}

func TestWriteFailingOnDiskShowsInTheLibrary(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only folder doesn't stop root")
	}
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	dir := filepath.Dir(a.ctrl.lib.path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	dto, err := a.AddLibraryEntry("https://b.example/2")
	if uiKey(err) != "errors.librarySaveFailed" {
		t.Fatalf("error %v, want errors.librarySaveFailed", err)
	}
	if strings.Contains(err.Error(), "series.yaml.") || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("message %q, want the reason without the temp file's name", err.Error())
	}
	if dto.Error == nil || dto.Error.Reason != "permission denied" {
		t.Errorf("library error %+v, want the reason in the view", dto.Error)
	}
}

func TestAppWriteLeavesALaterOutsideWriteVisible(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	if _, err := a.AddLibraryEntry("https://b.example/2"); err != nil {
		t.Fatal(err)
	}
	waitProbes(t, a.ctrl)
	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://c.example/3\n")
	dto := a.CheckLibrary()
	if dto.Notice == nil || dto.Notice.Added != 1 || dto.Entries[2].FileTag != "added" {
		t.Errorf("notice %+v, want the later outside addition only", dto.Notice)
	}
}

func TestAppReaddedSeriesBeforeTheNoticeShowsNoChange(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n  - https://b.example/2\n")
	a.CheckLibrary()
	writeLibrary(t, a, "series:\n  - https://a.example/1\n")
	if dto := a.CheckLibrary(); dto.Notice == nil || dto.Notice.Removed != 1 {
		t.Fatalf("notice %+v, want one removed", dto.Notice)
	}
	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n")
	if dto := a.CheckLibrary(); dto.Notice != nil {
		t.Errorf("notice %+v, want none: the series came back with its ID", dto.Notice)
	}
}

func TestAppReaddedSeriesTakesItsIDBeforeAPosition(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n  - https://b.example/2\n")
	a.CheckLibrary()
	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://x.example/3\n")
	a.CheckLibrary()
	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://x.example/3\n")
	a.CheckLibrary()
	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n")
	if dto := a.CheckLibrary(); dto.Notice != nil {
		t.Errorf("notice %+v, want none: the file is the baseline again", dto.Notice)
	}
}

func TestAppOutsideSaveReadMidWriteKeepsTheBaseline(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	if _, err := a.AddLibraryEntry("https://b.example/2"); err != nil {
		t.Fatal(err)
	}
	waitProbes(t, a.ctrl)
	// an editor that saves by emptying the file, read in between
	writeLibrary(t, a, "")
	a.CheckLibrary()
	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://c.example/3\n")
	dto := a.CheckLibrary()
	if dto.Notice == nil || *dto.Notice != (LibraryNoticeDTO{Added: 1}) || dto.Entries[2].FileTag != "added" {
		t.Errorf("notice %+v, want the later outside addition only", dto.Notice)
	}
}

// assertRefusedUnchanged runs write and checks it was refused and left the file as it was
func assertRefusedUnchanged(t *testing.T, a *App, name string, write func() (LibraryDTO, error)) LibraryDTO {
	t.Helper()
	before := libraryText(t, a)
	dto, err := write()
	if err == nil {
		t.Fatalf("%s: accepted, want refused", name)
	}
	if got := libraryText(t, a); got != before {
		t.Errorf("%s: refused but the file changed:\n%s\nwas:\n%s", name, got, before)
	}

	return dto
}

func TestDefaultsEditThatLocksTheLibraryIsRefused(t *testing.T) {
	cases := []struct {
		name, text, key, value string
	}{
		{"direction after epub", "defaults:\n  format: epub\nseries:\n  - https://a.example/1\n", "reading-direction", "up"},
		{"epub after direction", "defaults:\n  reading-direction: up\nseries:\n  - https://a.example/1\n", "format", "epub"},
		{"pdf with a bad entry", "defaults:\n  reading-direction: up\nseries:\n  - url: https://a.example/1\n    format: epub\n  - https://b.example/2\n", "format", "pdf"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := newLibraryApp(t, c.text)
			a.CheckLibrary()
			assertRefusedUnchanged(t, a, c.name, func() (LibraryDTO, error) { return a.SetLibraryDefault(c.key, c.value) })
		})
	}
}

func TestDefaultsEditOnAFileThatHasAnErrorIsAccepted(t *testing.T) {
	a := newLibraryApp(t, "defaults:\n  reading-direction: up\n  format: epub\nseries:\n  - https://a.example/1\n")
	a.CheckLibrary()
	// still bad after it: another default changes, the direction stays wrong
	if _, err := a.SetLibraryDefault("format", "pdf"); err != nil {
		t.Fatalf("an edit that leaves the error: %v", err)
	}
	if _, err := a.SetLibraryDefault("reading-direction", "ltr"); err != nil {
		t.Fatalf("an edit that fixes the error: %v", err)
	}
	if dto := a.CheckLibrary(); dto.Error != nil || len(dto.Entries) != 1 {
		t.Errorf("after the fix: error %+v, entries %+v", dto.Error, dto.Entries)
	}
}

func TestDefaultsLanguageThatCreatesADuplicateIsRefused(t *testing.T) {
	set := "series:\n  - https://a.example/1\n  - url: https://a.example/1\n    language: en\n"
	a := newLibraryApp(t, set)
	was := a.CheckLibrary().Entries
	var err error
	dto := assertRefusedUnchanged(t, a, "set", func() (LibraryDTO, error) {
		d, e := a.SetLibraryDefault("language", "en")
		err = e
		return d, e
	})
	if uiKey(err) != "errors.libraryDuplicate" {
		t.Errorf("set: error %v, want errors.libraryDuplicate", err)
	}
	if dto.Entries[0].ID != was[0].ID || dto.Entries[1].ID != was[1].ID {
		t.Errorf("set: ids moved: %+v, was %+v", dto.Entries, was)
	}

	b := newLibraryApp(t, "defaults:\n  language: es\nseries:\n  - https://a.example/1\n  - url: https://a.example/1\n    language: \"\"\n")
	bids := b.CheckLibrary().Entries
	dto = assertRefusedUnchanged(t, b, "clear", func() (LibraryDTO, error) { return b.ClearLibraryDefault("language") })
	if dto.Entries[0].ID != bids[0].ID || dto.Entries[1].ID != bids[1].ID {
		t.Errorf("clear: ids moved: %+v, was %+v", dto.Entries, bids)
	}
}

func TestDefaultsLanguageOnAnExistingDuplicateIsAccepted(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n  - https://a.example/1\n  - https://b.example/2\n")
	a.CheckLibrary()
	if _, err := a.SetLibraryDefault("language", "es"); err != nil {
		t.Fatalf("a language that creates no new duplicate: %v", err)
	}
}

func TestReadErrorOfAnUnreadableFileHasNoPath(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a file that can be made unreadable, which root and Windows can't")
	}
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	if err := os.Chmod(a.ctrl.lib.path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(a.ctrl.lib.path, 0o600) })
	// no listing was read yet, so the read itself fails
	a.ctrl.lib.mu.Lock()
	a.ctrl.lib.doc = nil
	a.ctrl.lib.mu.Unlock()
	dto := a.CheckLibrary()
	if dto.Error == nil || dto.Error.Reason != "permission denied" {
		t.Errorf("error %+v, want the reason without the path", dto.Error)
	}
}

func TestRefusedLibraryWritesLeaveTheFileUnchanged(t *testing.T) {
	const text = "defaults:\n  format: epub\nseries:\n  - https://a.example/1\n  - https://b.example/2\n"
	a := newLibraryApp(t, text)
	ids := libraryIDs(a.CheckLibrary())
	one := ids["https://a.example/1"]
	writes := map[string]func() error{
		"add duplicate":     func() error { _, err := a.AddLibraryEntry("https://a.example/1"); return err },
		"add empty":         func() error { _, err := a.AddLibraryEntry(" "); return err },
		"url duplicate":     func() error { _, err := a.SetLibraryEntryURL(one, "https://b.example/2"); return err },
		"remove unknown":    func() error { _, err := a.RemoveLibraryEntry(999); return err },
		"move unknown":      func() error { _, err := a.MoveLibraryEntry(999, 0); return err },
		"default invalid":   func() error { _, err := a.SetLibraryDefault("format", "zip"); return err },
		"default lock":      func() error { _, err := a.SetLibraryDefault("reading-direction", "up"); return err },
		"option invalid":    func() error { _, err := a.SetLibraryOption(one, "jpeg-quality", "900"); return err },
		"option direction":  func() error { _, err := a.SetLibraryOption(one, "reading-direction", "up"); return err },
		"option unknown id": func() error { _, err := a.SetLibraryOption(999, "format", "pdf"); return err },
		"clear option id":   func() error { _, err := a.ClearLibraryOption(999, "format"); return err },
		"clear options id":  func() error { _, err := a.ClearLibraryOptions(999); return err },
	}
	for _, name := range slices.Sorted(maps.Keys(writes)) {
		if err := writes[name](); err == nil {
			t.Errorf("%s: accepted, want refused", name)
		}
		if got := libraryText(t, a); got != text {
			t.Errorf("%s: refused but the file changed:\n%s", name, got)
		}
	}
}

func TestLibraryChaptersIsAnEntryOptionTheWindowShows(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	id := a.CheckLibrary().Entries[0].ID

	dto, err := a.SetLibraryOption(id, "chapters", "1000-")
	if err != nil {
		t.Fatal(err)
	}
	if e := dto.Entries[0]; e.ChapterRange != "1000-" || !slices.Contains(e.Own, "chapters") {
		t.Errorf("entry chapterRange %q, own %v; want 1000- and chapters owned", e.ChapterRange, e.Own)
	}
	if !strings.Contains(libraryText(t, a), "chapters: 1000-") {
		t.Errorf("file %q lacks the chapters setting", libraryText(t, a))
	}
}

func TestSetLibraryOptionRefusesABadChapterRange(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	id := a.CheckLibrary().Entries[0].ID
	before := libraryText(t, a)

	_, err := a.SetLibraryOption(id, "chapters", "abc")
	if err == nil || err.Error() != `invalid chapters "abc": write them like 1-10,12 or 1000-` {
		t.Errorf("error %v, want the chapters refusal", err)
	}
	if libraryText(t, a) != before {
		t.Error("a refused chapter range changed the file")
	}
}

func TestSetLibraryDefaultRefusesChapters(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	before := libraryText(t, a)

	if _, err := a.SetLibraryDefault("chapters", "1000-"); err == nil {
		t.Fatal("chapters was accepted in the defaults")
	}
	if libraryText(t, a) != before {
		t.Error("a refused default changed the file")
	}
}

func TestLibraryChaptersShowsAnInvalidValueAsWritten(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    chapters: abc\n")

	e := a.CheckLibrary().Entries[0]
	if e.ChapterRange != "abc" || e.Invalid == nil {
		t.Errorf("chapterRange %q, invalid %+v; want abc shown as invalid", e.ChapterRange, e.Invalid)
	}
}

func TestClearLibraryChaptersRemovesIt(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    chapters: \"1000-\"\n")
	id := a.CheckLibrary().Entries[0].ID

	if _, err := a.ClearLibraryOption(id, "chapters"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(libraryText(t, a), "chapters") {
		t.Errorf("file %q still holds chapters", libraryText(t, a))
	}

	if _, err := a.SetLibraryOption(id, "chapters", "1000-"); err != nil {
		t.Fatal(err)
	}
	dto, err := a.ClearLibraryOptions(id)
	if err != nil {
		t.Fatal(err)
	}
	if dto.Entries[0].ChapterRange != "" || slices.Contains(dto.Entries[0].Own, "chapters") {
		t.Errorf("Reset all left chapterRange %q, own %v", dto.Entries[0].ChapterRange, dto.Entries[0].Own)
	}
	if strings.Contains(libraryText(t, a), "chapters") {
		t.Errorf("Reset all left chapters in %q", libraryText(t, a))
	}
}
