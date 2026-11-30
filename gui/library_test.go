// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"context"
	"os"
	"reflect"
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

	entries := a.Library().Entries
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
	before := libraryIDs(a.Library())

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

	a.Library()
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
	a, _, _ := newTestApp(t, 0)
	writeLibrary(t, a, "series:\n  - https://a.example/1\n  - https://b.example/2\n  - https://c.example/3\n")
	before := libraryIDs(a.Library())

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
