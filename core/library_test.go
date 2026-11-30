// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
)

// libSite lists a fakeSite's chapters, which the fake leaves out. locked marks
// listed chapters by number, and linked (when set) is the number of the
// release the site's URL names.
type libSite struct {
	*fakeSite
	locked map[float64]bool
	linked float64
}

func (f libSite) FetchChapters() (grabber.Filterables, []error) {
	chapters := listed(f.fakeSite)
	for _, c := range chapters {
		ch := c.(*grabber.Chapter)
		ch.ID = fmt.Sprintf("r%g", ch.Number)
		ch.Locked = f.locked[ch.Number]
	}
	return chapters, nil
}

func (f libSite) LinkedID() string {
	if f.linked == 0 {
		return ""
	}
	return fmt.Sprintf("r%g", f.linked)
}

// useSites makes identify serve sites by URL, the way Identify finds them,
// and restores it after the test. A URL with no site is not recognised.
func useSites(t *testing.T, sites map[string]libSite) {
	t.Helper()
	saved := identify
	t.Cleanup(func() { identify = saved })
	identify = func(url string, s *grabber.Settings) (grabber.Site, []error) {
		site, ok := sites[url]
		if !ok {
			return nil, []error{errors.New("no site answers " + url)}
		}
		site.SetSettings(s)
		return site, nil
	}
}

// libraryEntry is an entry for url whose settings write into dir, the way a
// library file resolves them
func libraryEntry(url, dir string) LibraryEntry {
	return LibraryEntry{URL: url, Settings: grabber.Settings{
		OutputDir:        dir,
		Format:           packer.FormatCBZ,
		FilenameTemplate: packer.FilenameTemplateDefault,
		ConvertImages:    grabber.ConvertImagesDefault,
		JPEGQuality:      grabber.JPEGQualityDefault,
		MaxConcurrency:   grabber.MaxConcurrency{Chapters: 1, Pages: 1},
	}}
}

// libRecorder keeps the series events in order and can cancel a run after
// the series it names is done
type libRecorder struct {
	mu        sync.Mutex
	events    []string
	afterDone func(i int)
}

func (r *libRecorder) add(format string, a ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, fmt.Sprintf(format, a...))
}

func (r *libRecorder) SeriesStart(i, _ int, _ LibraryEntry) { r.add("start %d", i) }

func (r *libRecorder) SeriesOpened(i int, _ *Series, chapters int) Events {
	r.add("opened %d %d", i, chapters)
	return nil
}

func (r *libRecorder) SeriesDone(i int, res SeriesResult) {
	r.add("done %d %t", i, res.OK())
	if r.afterDone != nil {
		r.afterDone(i)
	}
}

func TestUpdateLibraryContinuesAfterAFailure(t *testing.T) {
	a := newFakeSite(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 1})
	b := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	useSites(t, map[string]libSite{
		"https://example.com/a": {fakeSite: a},
		"https://example.com/b": {fakeSite: b},
	})
	entries := []LibraryEntry{
		libraryEntry("https://example.com/unknown", t.TempDir()),
		libraryEntry("https://example.com/a", t.TempDir()),
		libraryEntry("https://example.com/b", t.TempDir()),
	}

	results := UpdateLibrary(context.Background(), entries, &libRecorder{})
	if len(results) != 3 {
		t.Fatalf("got %d results, want 3", len(results))
	}
	if results[0].Err == nil || results[0].OK() {
		t.Errorf("unknown site: %+v, want an error", results[0])
	}
	if !results[1].OK() || results[1].Saved != 2 || results[1].Dir == "" {
		t.Errorf("first series: %+v, want 2 saved", results[1])
	}
	if !results[2].OK() || results[2].Saved != 1 {
		t.Errorf("last series: %+v, want 1 saved", results[2])
	}
}

func TestUpdateSeriesCountsChapterFailures(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2},
		fakeChapter{number: 2, pages: 2, failFetch: map[int]bool{1: true}},
		fakeChapter{number: 3, pages: 2, fail: map[int]bool{1: true}},
	)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	entry := libraryEntry("https://example.com/s", t.TempDir())
	entry.Settings.MaxConcurrency.Chapters = 3

	r := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if r.Err != nil {
		t.Fatalf("Err = %v, want none: a failed chapter doesn't fail the series", r.Err)
	}
	if r.Saved != 1 || r.Failed != 2 || r.OK() {
		t.Errorf("got saved %d, failed %d, OK %t; want 1, 2, false", r.Saved, r.Failed, r.OK())
	}
}

func TestUpdateSeriesSecondRunFindsEverythingExisting(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 1})
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	entry := libraryEntry("https://example.com/s", t.TempDir())
	entry.Settings.SkipExisting = true

	first := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if !first.OK() || first.Saved != 2 {
		t.Fatalf("first run: %+v, want 2 saved", first)
	}

	second := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if !second.OK() || second.Saved != 0 || second.Existing != 2 {
		t.Errorf("second run: %+v, want 0 saved and 2 existing", second)
	}
}

func TestUpdateSeriesLeavesLockedOut(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		fakeChapter{number: 2, pages: 1},
		fakeChapter{number: 3, pages: 1},
	)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site, locked: map[float64]bool{2: true}}})

	r := UpdateSeries(context.Background(), libraryEntry("https://example.com/s", t.TempDir()), 0, 1, &libRecorder{})
	if !r.OK() || r.Saved != 2 || r.Locked != 1 {
		t.Errorf("got %+v, want OK with 2 saved and 1 locked", r)
	}
	if site.served[2] != 0 {
		t.Errorf("the locked chapter was fetched %d times, want 0", site.served[2])
	}
}

func TestUpdateSeriesNoChaptersIsAFailure(t *testing.T) {
	site := newFakeSite(t)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	rec := &libRecorder{}

	r := UpdateSeries(context.Background(), libraryEntry("https://example.com/s", t.TempDir()), 0, 1, rec)
	if r.Err == nil || r.OK() {
		t.Errorf("got %+v, want an error", r)
	}
	if want := []string{"start 0", "done 0 false"}; !reflect.DeepEqual(rec.events, want) {
		t.Errorf("events = %q, want %q", rec.events, want)
	}
}

func TestUpdateLibraryStopsWhenCancelled(t *testing.T) {
	a := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	b := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	useSites(t, map[string]libSite{
		"https://example.com/a": {fakeSite: a},
		"https://example.com/b": {fakeSite: b},
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rec := &libRecorder{afterDone: func(int) { cancel() }}
	entries := []LibraryEntry{
		libraryEntry("https://example.com/a", t.TempDir()),
		libraryEntry("https://example.com/b", t.TempDir()),
	}

	results := UpdateLibrary(ctx, entries, rec)
	if len(results) != 1 || !results[0].OK() {
		t.Fatalf("got %+v, want only the first series", results)
	}
	if want := []string{"start 0", "opened 0 1", "done 0 true"}; !reflect.DeepEqual(rec.events, want) {
		t.Errorf("events = %q, want %q: the second series must not start", rec.events, want)
	}
}

func TestUpdateSeriesIgnoresLinkedVolume(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		fakeChapter{number: 2, pages: 1},
		fakeChapter{number: 3, pages: 1},
	)
	// the URL names chapter 2's release, which an entry must not narrow to
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site, linked: 2}})
	dir := t.TempDir()

	r := UpdateSeries(context.Background(), libraryEntry("https://example.com/s", dir), 0, 1, &libRecorder{})
	if !r.OK() || r.Saved != 3 {
		t.Errorf("got %+v, want all 3 chapters saved", r)
	}
}

func TestUpdateLibraryEventOrder(t *testing.T) {
	ok := newFakeSite(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 1})
	empty := newFakeSite(t)
	useSites(t, map[string]libSite{
		"https://example.com/ok":    {fakeSite: ok},
		"https://example.com/empty": {fakeSite: empty},
	})
	entries := []LibraryEntry{
		libraryEntry("https://example.com/ok", t.TempDir()),
		libraryEntry("https://example.com/unknown", t.TempDir()),
		libraryEntry("https://example.com/empty", t.TempDir()),
	}
	rec := &libRecorder{}

	UpdateLibrary(context.Background(), entries, rec)
	// an unknown site and an empty one never open, so they get no opened event
	want := []string{
		"start 0", "opened 0 2", "done 0 true",
		"start 1", "done 1 false",
		"start 2", "done 2 false",
	}
	if !reflect.DeepEqual(rec.events, want) {
		t.Errorf("events = %q, want %q", rec.events, want)
	}
}
