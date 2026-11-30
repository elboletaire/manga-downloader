// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/library"
)

// cacheResolved parses a library file of text and resolves it
func cacheResolved(t *testing.T, text string) []library.Resolved {
	t.Helper()
	f, err := library.Parse([]byte(text), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := f.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// cacheAt returns a library cache over the series.cache.json of a new folder,
// and that file's path
func cacheAt(t *testing.T) (*libraryCache, string) {
	t.Helper()
	path := library.CachePath(filepath.Join(t.TempDir(), "series.yaml"))
	return &libraryCache{Cache: library.LoadCache(path), path: path}, path
}

// fixClock makes the cache's Updated times one fixed time, restored after the test
func fixClock(t *testing.T) time.Time {
	t.Helper()
	saved := now
	t.Cleanup(func() { now = saved })
	fixed := time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)
	now = func() time.Time { return fixed }
	return fixed
}

// doneSeries reports entries[i] as started, and as opened when res has a site
// title, and then as done with res
func doneSeries(ev core.LibraryEvents, i int, entries []core.LibraryEntry, res core.SeriesResult) {
	ev.SeriesStart(i, len(entries), entries[i])
	if res.SiteTitle != "" {
		ev.SeriesOpened(i, &core.Series{Title: res.Title, SiteTitle: res.SiteTitle}, core.SeriesPlan{})
	}
	ev.SeriesDone(i, res)
}

func TestLibraryCacheIsWrittenAfterEachSeries(t *testing.T) {
	plainLibraryOutput(t)
	fixed := fixClock(t)
	cache, path := cacheAt(t)
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n  - https://example.com/b\n")

	// the run is cut short after the first series: the second one never starts
	update := func(_ context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		doneSeries(ev, 0, entries, core.SeriesResult{URL: entries[0].URL, Title: "Title", SiteTitle: "Title", Dir: "/out/Title", Folder: "Title", Chapters: 3, Saved: 2, Checked: true})
		if e, ok := library.LoadCache(path).Get("https://example.com/a", ""); !ok || e.Saved != 2 {
			t.Errorf("after the first series the file holds %+v, %t; want its result", e, ok)
		}
		return nil
	}
	updateResolved(context.Background(), resolved, cache, update)

	e, ok := library.LoadCache(path).Get("https://example.com/a", "")
	if !ok {
		t.Fatal("the first series isn't in the cache")
	}
	// Files is a pointer, so it's checked apart from the rest of the entry
	if e.Files == nil || *e.Files != 2 {
		t.Errorf("files = %v, want 2", e.Files)
	}
	e.Files = nil
	want := library.CacheEntry{Title: "Title", SiteTitle: "Title", Folder: "Title", Chapters: 3, Updated: fixed, Result: library.CacheOK, Saved: 2}
	if e != want {
		t.Errorf("entry = %+v\nwant    %+v", e, want)
	}
	if _, ok := library.LoadCache(path).Get("https://example.com/b", ""); ok {
		t.Error("a series that never ran got a cache entry")
	}
}

func TestLibraryCacheKeepsThePinsOfAFailedSeries(t *testing.T) {
	plainLibraryOutput(t)
	fixClock(t)
	cache, _ := cacheAt(t)
	cache.Set("https://example.com/a", "", library.CacheEntry{Title: "Old Name", SiteTitle: "Old Name", Folder: "Old Name", Chapters: 5})
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n")

	var pinned core.LibraryEntry
	update := func(_ context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		pinned = entries[0]
		// the site is down: the series fails before it opens
		doneSeries(ev, 0, entries, core.SeriesResult{URL: entries[0].URL, Err: errors.New("site is down")})
		return nil
	}
	rows := updateResolved(context.Background(), resolved, cache, update)

	if pinned.Title != "Old Name" || pinned.Folder != "Old Name" {
		t.Errorf("the series got pins %q, %q; want the cached ones", pinned.Title, pinned.Folder)
	}
	if len(rows) != 1 || rows[0].Title != "Old Name" {
		t.Errorf("summary row title = %q, want the cached Old Name", rows[0].Title)
	}
	e, _ := cache.Get("https://example.com/a", "")
	if e.Title != "Old Name" || e.Folder != "Old Name" || e.Chapters != 5 || e.SiteTitle != "Old Name" {
		t.Errorf("failed run erased what the cache knew: %+v", e)
	}
	if e.Result != library.CacheFailed || e.Error != "site is down" {
		t.Errorf("result = %q, error = %q; want failed and the error", e.Result, e.Error)
	}
}

func TestLibraryCacheNeverOverwritesThePins(t *testing.T) {
	plainLibraryOutput(t)
	fixClock(t)
	cache, _ := cacheAt(t)
	cache.Set("https://example.com/a", "", library.CacheEntry{Title: "Old Name", SiteTitle: "Old Name", Folder: "Old Name", Chapters: 5})
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n")

	// the site now calls the series New Name; the run keeps the pinned title and folder
	update := func(_ context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		doneSeries(ev, 0, entries, core.SeriesResult{URL: entries[0].URL, Title: "Old Name", SiteTitle: "New Name", Dir: "/out/Old Name", Folder: "Old Name", Chapters: 6, Saved: 1})
		return nil
	}
	updateResolved(context.Background(), resolved, cache, update)

	e, _ := cache.Get("https://example.com/a", "")
	if e.Title != "Old Name" || e.Folder != "Old Name" {
		t.Errorf("pins moved to %q, %q; want Old Name, Old Name", e.Title, e.Folder)
	}
	if e.SiteTitle != "New Name" || e.Chapters != 6 {
		t.Errorf("site title and chapters = %q, %d; want New Name, 6", e.SiteTitle, e.Chapters)
	}
}

func TestLibraryCacheLeavesAnInvalidEntryAlone(t *testing.T) {
	plainLibraryOutput(t)
	fixClock(t)
	cache, _ := cacheAt(t)
	kept := library.CacheEntry{Title: "Bad", SiteTitle: "Bad", Folder: "Bad", Chapters: 4, Result: library.CacheOK, Saved: 3}
	cache.Set("https://example.com/bad", "", kept)
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n  - url: https://example.com/bad\n    bundel: true\n")

	update := func(_ context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		if len(entries) != 1 || entries[0].URL != "https://example.com/a" {
			t.Errorf("entries = %+v, want only the valid series", entries)
		}
		return nil
	}
	rows := updateResolved(context.Background(), resolved, cache, update)

	if got, _ := cache.Get("https://example.com/bad", ""); got != kept {
		t.Errorf("invalid entry's cache entry changed: %+v", got)
	}
	if !rows[1].failed() {
		t.Error("the invalid entry isn't reported as failed")
	}
}

func TestLibraryCachePrunesURLsNoLongerInTheFile(t *testing.T) {
	plainLibraryOutput(t)
	fixClock(t)
	cache, path := cacheAt(t)
	cache.Set("https://example.com/gone", "", library.CacheEntry{Title: "Gone"})
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n")

	updateResolved(context.Background(), resolved, cache, func(context.Context, []core.LibraryEntry, core.LibraryEvents) []core.SeriesResult {
		return nil
	})

	if _, ok := library.LoadCache(path).Get("https://example.com/gone", ""); ok {
		t.Error("a URL no longer in the file is still cached")
	}
}

func TestLibraryCacheFailedSaveOnlyWarns(t *testing.T) {
	buf := plainLibraryOutput(t)
	fixClock(t)
	// the folder doesn't exist, so the save can't create its temp file
	path := library.CachePath(filepath.Join(t.TempDir(), "missing", "series.yaml"))
	cache := &libraryCache{Cache: library.LoadCache(path), path: path}
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n")

	rows := updateResolved(context.Background(), resolved, cache, func(_ context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		doneSeries(ev, 0, entries, core.SeriesResult{URL: entries[0].URL, Title: "T", SiteTitle: "T", Saved: 1})
		return nil
	})

	if len(rows) != 1 || rows[0].Res == nil || rows[0].Res.Saved != 1 {
		t.Errorf("a failed save changed the run: %+v", rows)
	}
	if !strings.Contains(buf.String(), "could not save") {
		t.Errorf("no warning for the failed save:\n%s", buf.String())
	}
}

func TestLibraryKeepingTheNameLine(t *testing.T) {
	buf := plainLibraryOutput(t)
	rep := oneSeriesReport(t, "https://example.com/a")
	rep.SeriesStart(0, 1, rep.entries[0])
	rep.SeriesOpened(0, &core.Series{Title: "Old Name", SiteTitle: "New Name"}, core.SeriesPlan{})
	want := `keeping the name "Old Name" (the site now calls it "New Name")`
	if !strings.Contains(buf.String(), want) {
		t.Errorf("output lacks %q:\n%s", want, buf.String())
	}

	buf.Reset()
	rep = oneSeriesReport(t, "https://example.com/a")
	rep.SeriesStart(0, 1, rep.entries[0])
	rep.SeriesOpened(0, &core.Series{Title: "Same Name", SiteTitle: "Same Name"}, core.SeriesPlan{})
	if strings.Contains(buf.String(), "keeping the name") {
		t.Errorf("a series with no pin printed the keeping line:\n%s", buf.String())
	}
}

func TestLibraryCacheSeedsPinsFromTheFile(t *testing.T) {
	plainLibraryOutput(t)
	cache, _ := cacheAt(t)
	cache.Set("https://example.com/a", "", library.CacheEntry{Title: "Pinned", Folder: "Pinned"})
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n  - https://example.com/new\n")

	rep := newLibraryReport(resolved, cache)
	if rep.entries[0].Title != "Pinned" || rep.entries[0].Folder != "Pinned" {
		t.Errorf("pinned entry = %+v", rep.entries[0])
	}
	if rep.entries[1].Title != "" || rep.entries[1].Folder != "" {
		t.Errorf("an uncached entry got pins: %+v", rep.entries[1])
	}
}

func TestLibraryCacheKeepsPinsPerLanguage(t *testing.T) {
	plainLibraryOutput(t)
	cache, _ := cacheAt(t)
	cache.Set("https://example.com/a", "en", library.CacheEntry{Title: "English", Folder: "English"})
	cache.Set("https://example.com/a", "es", library.CacheEntry{Title: "Español", Folder: "Español"})
	resolved := cacheResolved(t, "series:\n  - url: https://example.com/a\n    language: en\n  - url: https://example.com/a\n    language: es\n")

	rep := newLibraryReport(resolved, cache)
	if rep.entries[0].Title != "English" || rep.entries[1].Title != "Español" {
		t.Errorf("pins = %q, %q; want each language's own", rep.entries[0].Title, rep.entries[1].Title)
	}
}

func TestLibraryCacheLanguageChangeKeepsTheOtherName(t *testing.T) {
	plainLibraryOutput(t)
	fixClock(t)
	cache, path := cacheAt(t)
	cache.Set("https://example.com/a", "es", library.CacheEntry{Title: "Nombre", Folder: "Nombre"})
	if err := cache.Save(path); err != nil {
		t.Fatal(err)
	}
	cache = &libraryCache{Cache: library.LoadCache(path), path: path}
	// the entry now asks for English: it starts without a name, and the Spanish one stays
	resolved := cacheResolved(t, "series:\n  - url: https://example.com/a\n    language: en\n")

	var got core.LibraryEntry
	updateResolved(context.Background(), resolved, cache, func(_ context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		got = entries[0]
		return nil
	})

	if got.Title != "" || got.Folder != "" {
		t.Errorf("the English entry got the Spanish names: %+v", got)
	}
	if es, ok := library.LoadCache(path).Get("https://example.com/a", "es"); !ok || es.Title != "Nombre" {
		t.Errorf("the Spanish name was forgotten: %+v, %t", es, ok)
	}
}

func TestLibraryCacheTypedLanguageKeepsEveryLanguage(t *testing.T) {
	plainLibraryOutput(t)
	fixClock(t)
	cache, path := cacheAt(t)
	cache.Set("https://example.com/a", "", library.CacheEntry{Title: "English", Folder: "English"})
	cache.Set("https://example.com/a", "es", library.CacheEntry{Title: "Nombre", Folder: "Nombre"})
	if err := cache.Save(path); err != nil {
		t.Fatal(err)
	}
	cache = &libraryCache{Cache: library.LoadCache(path), path: path}

	// one run with --language es typed: every entry resolves to Spanish
	f, err := library.Parse([]byte("series:\n  - https://example.com/a\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := f.Resolve([]library.Setting{{Key: "language", Value: "es"}})
	if err != nil {
		t.Fatal(err)
	}

	var got core.LibraryEntry
	updateResolved(context.Background(), resolved, cache, func(_ context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		got = entries[0]
		return nil
	})

	if got.Title != "Nombre" {
		t.Errorf("the typed Spanish run used the name %q, want Nombre", got.Title)
	}
	saved := library.LoadCache(path)
	for _, lang := range []string{"", "es"} {
		if _, ok := saved.Get("https://example.com/a", lang); !ok {
			t.Errorf("language %q lost by a run with --language es", lang)
		}
	}
}

func TestLibraryCacheWarnsOnceAndKeepsGoing(t *testing.T) {
	buf := plainLibraryOutput(t)
	fixClock(t)
	path := library.CachePath(filepath.Join(t.TempDir(), "missing", "series.yaml"))
	cache := &libraryCache{Cache: library.LoadCache(path), path: path}
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n  - https://example.com/b\n")

	rows := updateResolved(context.Background(), resolved, cache, func(_ context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		for i := range entries {
			doneSeries(ev, i, entries, core.SeriesResult{URL: entries[i].URL, Title: "T", SiteTitle: "T", Saved: 1})
		}
		return nil
	})

	if len(rows) != 2 || rows[1].Res == nil || rows[1].Res.Saved != 1 {
		t.Errorf("a failed save changed the run: %+v", rows)
	}
	if n := strings.Count(buf.String(), "could not save"); n != 1 {
		t.Errorf("the failed save warned %d times, want once:\n%s", n, buf.String())
	}
}

func TestLibraryCacheNewerFileIsLeftAlone(t *testing.T) {
	buf := plainLibraryOutput(t)
	fixClock(t)
	path := library.CachePath(filepath.Join(t.TempDir(), "series.yaml"))
	newer := `{"version": 2, "series": ["https://example.com/a"]}`
	if err := os.WriteFile(path, []byte(newer), 0o600); err != nil {
		t.Fatal(err)
	}
	cache := &libraryCache{Cache: library.LoadCache(path), path: path}
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n")

	updateResolved(context.Background(), resolved, cache, func(_ context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		doneSeries(ev, 0, entries, core.SeriesResult{URL: entries[0].URL, Title: "T", SiteTitle: "T", Saved: 1})
		return nil
	})

	if got, _ := os.ReadFile(path); string(got) != newer {
		t.Errorf("the newer file was overwritten: %s", got)
	}
	if n := strings.Count(buf.String(), "written by a newer version: leaving it alone"); n != 1 {
		t.Errorf("the newer file warned %d times, want once:\n%s", n, buf.String())
	}
}

func TestLibraryCacheRepairsAnUnusablePin(t *testing.T) {
	plainLibraryOutput(t)
	fixClock(t)
	cache, _ := cacheAt(t)
	cache.Set("https://example.com/a", "", library.CacheEntry{Title: "..", Folder: "..."})
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n")

	rep := newLibraryReport(resolved, cache)
	rep.SeriesStart(0, 1, rep.entries[0])
	rep.SeriesOpened(0, &core.Series{Title: "Site Name", SiteTitle: "Site Name"}, core.SeriesPlan{})
	rep.SeriesDone(0, core.SeriesResult{URL: rep.entries[0].URL, Title: "Site Name", SiteTitle: "Site Name", Folder: "Site Name", Chapters: 2})

	e, _ := cache.Get("https://example.com/a", "")
	if e.Title != "Site Name" || e.Folder != "Site Name" {
		t.Errorf("unusable pin not repaired: %+v", e)
	}
}

func TestLibraryIgnoredTitlePinIsNoted(t *testing.T) {
	buf := plainLibraryOutput(t)
	cache, _ := cacheAt(t)
	cache.Set("https://example.com/a", "", library.CacheEntry{Title: ".."})
	rep := newLibraryReport(cacheResolved(t, "series:\n  - https://example.com/a\n"), cache)
	rep.SeriesStart(0, 1, rep.entries[0])
	rep.SeriesOpened(0, &core.Series{Title: "Site Name", SiteTitle: "Site Name"}, core.SeriesPlan{})
	if want := `ignoring the cached title ".."`; !strings.Contains(buf.String(), want) {
		t.Errorf("output lacks %q:\n%s", want, buf.String())
	}
}

func TestLibraryCachePruneKeepsASeriesAddedMidRun(t *testing.T) {
	plainLibraryOutput(t)
	fixClock(t)
	cache, path := cacheAt(t)
	yaml := filepath.Join(filepath.Dir(path), "series.yaml")
	cache.file = yaml
	if err := os.WriteFile(yaml, []byte("series:\n  - https://example.com/a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n")

	// the app adds a series to the file and probes it into the cache while the run goes on
	update := func(_ context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		if err := os.WriteFile(yaml, []byte("series:\n  - https://example.com/a\n  - https://example.com/b\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cache.Set("https://example.com/b", "", library.CacheEntry{Title: "B", Folder: "B"})
		doneSeries(ev, 0, entries, core.SeriesResult{URL: entries[0].URL, Title: "A", SiteTitle: "A", Saved: 1})
		return nil
	}
	updateResolved(context.Background(), resolved, cache, update)

	saved := library.LoadCache(path)
	if _, ok := saved.Get("https://example.com/b", ""); !ok {
		t.Error("the prune dropped the entry of a series added during the run")
	}
	if _, ok := saved.Get("https://example.com/a", ""); !ok {
		t.Error("the prune dropped the entry of a series the run updated")
	}
}

func TestLibraryCacheSkipsThePruneWhenTheFileCantBeReRead(t *testing.T) {
	plainLibraryOutput(t)
	fixClock(t)
	cache, path := cacheAt(t)
	// an entry the file doesn't list any more: the prune would drop it
	cache.Set("https://example.com/old", "", library.CacheEntry{Title: "Old", Folder: "Old"})
	if err := cache.Save(path); err != nil {
		t.Fatal(err)
	}
	cache = &libraryCache{Cache: library.LoadCache(path), path: path}
	cache.file = filepath.Join(filepath.Dir(path), "gone.yaml")
	resolved := cacheResolved(t, "series:\n  - https://example.com/a\n")

	updateResolved(context.Background(), resolved, cache, func(_ context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		doneSeries(ev, 0, entries, core.SeriesResult{URL: entries[0].URL, Title: "A", SiteTitle: "A", Saved: 1})
		return nil
	})

	if _, ok := library.LoadCache(path).Get("https://example.com/old", ""); !ok {
		t.Error("the prune ran although series.yaml couldn't be read again")
	}
}
