// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// writeLibrary writes the series.yaml of a's library
func writeLibrary(t *testing.T, a *App, text string) {
	t.Helper()
	if err := os.WriteFile(a.ctrl.lib.path, []byte(text), 0600); err != nil {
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
		_, control := libraryControls[k.Name]
		if !control && !slices.Contains(libraryExtraKeys, k.Name) {
			t.Errorf("library key %q is in neither libraryControls nor libraryExtraKeys", k.Name)
		}
	}

	fields := map[string]bool{}
	typ := reflect.TypeOf(OptionsDTO{})
	for i := range typ.NumField() {
		tag := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
		fields[tag] = true
	}
	for flag, field := range libraryControls {
		if !fields[field] && field != "volumes" {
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
	slicesKeys := map[string]bool{"entries": true, "own": true, "extra": true, "rows": true, "failures": true, "failedIDs": true, "keys": true}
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
		t.Fatalf("notice %+v before the rebase, want the one added", dto.Notice)
	}

	// what a write made by the app does once it has saved and reread the file
	a.ctrl.lib.mu.Lock()
	a.ctrl.lib.rebaseLocked()
	a.ctrl.lib.mu.Unlock()
	dto := a.CheckLibrary()
	if dto.Notice != nil || dto.Entries[1].FileTag != "" {
		t.Errorf("after the rebase: notice %+v, tag %q; want none", dto.Notice, dto.Entries[1].FileTag)
	}

	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://c.example/3\n")
	dto = a.CheckLibrary()
	if dto.Notice == nil || dto.Notice.Added != 1 || dto.Entries[2].FileTag != "added" {
		t.Errorf("an outside change after the rebase: notice %+v; want one added", dto.Notice)
	}
}

func TestLibraryOutputFolderNamedNoneIsRefusedAsNoFolder(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - https://a.example/1\n")
	var ue *uiError
	if err := a.OpenLibraryFolder(); !errors.As(err, &ue) || ue.Key != "errors.libraryNoFolder" {
		t.Errorf("OpenLibraryFolder() = %v, want errors.libraryNoFolder", err)
	}
}
