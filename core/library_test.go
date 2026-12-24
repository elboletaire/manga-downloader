// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
	"github.com/elboletaire/manga-downloader/ranges"
)

// libSite lists a fakeSite's chapters, which the fake leaves out. locked marks
// listed chapters by number, linked (when set) is the number of the release the
// site's URL names, and onList runs when the listing is fetched.
type libSite struct {
	*fakeSite
	locked map[float64]bool
	linked float64
	onList func()
	// title, when set, is the title the site gives the series
	title string
}

func (f libSite) FetchTitle() (string, error) {
	if f.title != "" {
		return f.title, nil
	}
	return f.fakeSite.FetchTitle()
}

func (f libSite) FetchChapters() (grabber.Filterables, []error) {
	if f.onList != nil {
		f.onList()
	}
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

// useSites makes identify serve sites by URL, the way Identify finds them
// (settings normalised, the site bound to them), and restores it after the
// test. A URL with no site is not recognised.
func useSites(t *testing.T, sites map[string]libSite) {
	t.Helper()
	saved := identify
	t.Cleanup(func() { identify = saved })
	identify = func(url string, s *grabber.Settings) (grabber.Site, []error) {
		site, ok := sites[url]
		if !ok {
			return nil, []error{errors.New("no site answers " + url)}
		}
		s.Normalize()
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

// libRecorder keeps the series events in order. It can cancel a run after the
// series it names is done, and hand a series the Events in per.
type libRecorder struct {
	mu        sync.Mutex
	events    []string
	afterDone func(i int)
	per       Events
	plan      SeriesPlan
	total     int
}

func (r *libRecorder) add(format string, a ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, fmt.Sprintf(format, a...))
}

func (r *libRecorder) SeriesStart(i, _ int, _ LibraryEntry) { r.add("start %d", i) }

func (r *libRecorder) SeriesOpened(i int, _ *Series, p SeriesPlan) Events {
	r.add("opened %d %d", i, len(p.Open))
	r.plan = p
	return r.per
}

func (r *libRecorder) SeriesDone(i int, res SeriesResult) {
	r.add("done %d %t", i, res.OK())
	if r.afterDone != nil {
		r.afterDone(i)
	}
}

func (r *libRecorder) SeriesProgress(_, _, total int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.total = total
}

// cancelOnStart cancels the run when the first chapter starts downloading
type cancelOnStart struct {
	NoEvents
	cancel context.CancelFunc
}

func (e cancelOnStart) Started(*grabber.Chapter) { e.cancel() }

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

// doneRecorder keeps the result of each series
type doneRecorder struct {
	NoLibraryEvents
	got []SeriesResult
}

func (d *doneRecorder) SeriesDone(_ int, r SeriesResult) { d.got = append(d.got, r) }

// a series that panics is reported as ErrPanicked through SeriesDone, and the
// panic goes on to the caller
func TestUpdateSeriesPanicIsReportedAndRethrown(t *testing.T) {
	saved := identify
	t.Cleanup(func() { identify = saved })
	identify = func(string, *grabber.Settings) (grabber.Site, []error) { panic("boom") }

	var rec doneRecorder
	propagated := false
	func() {
		defer func() { propagated = recover() == "boom" }()
		UpdateLibrary(context.Background(), []LibraryEntry{libraryEntry("https://example.com/p", t.TempDir())}, &rec)
	}()

	if !propagated {
		t.Fatal("the panic did not reach the caller")
	}
	if len(rec.got) != 1 || !errors.Is(rec.got[0].Err, ErrPanicked) || rec.got[0].OK() {
		t.Fatalf("results = %+v, want one failed series with ErrPanicked", rec.got)
	}
	if !strings.Contains(rec.got[0].Err.Error(), "boom") {
		t.Errorf("error = %q, want the panic's value in it", rec.got[0].Err)
	}
}

// a volume whose chapters all fail counts each chapter once, not the volume
// again, while the volume after it still packs
func TestUpdateSeriesCountsFailedVolume(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1, volume: 1, fail: map[int]bool{0: true}},
		fakeChapter{number: 2, pages: 1, volume: 1, fail: map[int]bool{0: true}},
		fakeChapter{number: 3, pages: 1, volume: 2},
		fakeChapter{number: 4, pages: 1, volume: 2},
	)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	entry := libraryEntry("https://example.com/s", t.TempDir())
	entry.Settings.Volumes = "auto"

	r := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if r.Err != nil || r.Saved != 1 || r.Failed != 2 {
		t.Errorf("got %+v, want 1 volume saved and 2 failed chapters", r)
	}
}

// --skip-pages that empties a chapter counts it as skipped, not failed
func TestUpdateSeriesCountsSkippedChapters(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2},
		fakeChapter{number: 2, pages: 3},
	)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	entry := libraryEntry("https://example.com/s", t.TempDir())
	entry.Settings.SkipPages = "1-2"

	r := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if !r.OK() || r.Skipped != 1 || r.Saved != 1 {
		t.Errorf("got %+v, want OK with 1 skipped and 1 saved", r)
	}
}

// a volume --skip-pages empties counts its chapters as skipped and the volume
// as nothing: ErrSkippedVolume is not a failure
func TestUpdateSeriesCountsSkippedVolume(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2, volume: 1},
		fakeChapter{number: 2, pages: 2, volume: 1},
		fakeChapter{number: 3, pages: 3, volume: 2},
	)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	entry := libraryEntry("https://example.com/s", t.TempDir())
	entry.Settings.Volumes = "auto"
	entry.Settings.SkipPages = "1-2"

	r := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if !r.OK() || r.Skipped != 2 || r.Saved != 1 {
		t.Errorf("got %+v, want OK with 2 skipped chapters and 1 volume saved", r)
	}
}

// a bundle is one file: saved on the first run, existing on the second
func TestUpdateSeriesBundle(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 1})
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	entry := libraryEntry("https://example.com/s", t.TempDir())
	entry.Settings.Bundle = true

	first := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if !first.OK() || first.Saved != 1 {
		t.Fatalf("first run: %+v, want the bundle saved", first)
	}

	second := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if !second.OK() || second.Saved != 0 || second.Existing != 1 {
		t.Errorf("second run: %+v, want the bundle existing", second)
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

// a series whose every chapter is locked is OK, with nothing downloaded
func TestUpdateSeriesAllLocked(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		fakeChapter{number: 2, pages: 1},
	)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site, locked: map[float64]bool{1: true, 2: true}}})
	rec := &libRecorder{}

	r := UpdateSeries(context.Background(), libraryEntry("https://example.com/s", t.TempDir()), 0, 1, rec)
	if !r.OK() || r.Locked != 2 || r.Saved != 0 {
		t.Errorf("got %+v, want OK with 2 locked", r)
	}
	if want := []string{"start 0", "opened 0 0", "done 0 true"}; !reflect.DeepEqual(rec.events, want) {
		t.Errorf("events = %q, want %q", rec.events, want)
	}
	if len(rec.plan.Locked) != 2 || site.fetches != 0 {
		t.Errorf("SeriesOpened got %d locked, and %d fetches were made; want 2 and 0", len(rec.plan.Locked), site.fetches)
	}
}

// the site's own test errors come back with the result when the site is found
func TestUpdateSeriesKeepsSiteWarnings(t *testing.T) {
	site := libSite{fakeSite: newFakeSite(t, fakeChapter{number: 1, pages: 1})}
	saved := identify
	t.Cleanup(func() { identify = saved })
	identify = func(_ string, s *grabber.Settings) (grabber.Site, []error) {
		s.Normalize()
		site.SetSettings(s)
		return site, []error{errors.New("a grabber is down")}
	}

	r := UpdateSeries(context.Background(), libraryEntry("https://example.com/s", t.TempDir()), 0, 1, &libRecorder{})
	if !r.OK() || len(r.Warnings) != 1 {
		t.Errorf("got %+v, want OK with the one warning", r)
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

// a cancellation while the series is identified and opened ends it before
// SeriesOpened, with the context's error as its error
func TestUpdateSeriesCancelledWhileOpening(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site, onList: cancel}})
	rec := &libRecorder{}

	r := UpdateSeries(ctx, libraryEntry("https://example.com/s", t.TempDir()), 0, 1, rec)
	if !errors.Is(r.Err, context.Canceled) || r.Failed != 0 {
		t.Errorf("got %+v, want the context's error and no failures", r)
	}
	if want := []string{"start 0", "done 0 false"}; !reflect.DeepEqual(rec.events, want) {
		t.Errorf("events = %q, want %q", rec.events, want)
	}
}

// a cancellation while chapters download ends the series with the context's
// error and no failed chapter or volume, whether or not they are in volumes
func TestUpdateSeriesCancelledMidDownload(t *testing.T) {
	for _, volumes := range []string{"", "auto"} {
		t.Run("volumes="+volumes, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			site := newFakeSite(t,
				fakeChapter{number: 1, pages: 2, volume: 1},
				fakeChapter{number: 2, pages: 2, volume: 1},
			)
			useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
			entry := libraryEntry("https://example.com/s", t.TempDir())
			entry.Settings.Volumes = volumes
			rec := &libRecorder{per: cancelOnStart{cancel: cancel}}

			r := UpdateSeries(ctx, entry, 0, 1, rec)
			if !errors.Is(r.Err, context.Canceled) || r.Failed != 0 {
				t.Errorf("got %+v, want the context's error and no failures", r)
			}
		})
	}
}

// cancelAfterStart cancels the run shortly after a chapter starts, so a page
// that is rate limited is in its wait before a retry when the cancel lands
type cancelAfterStart struct {
	NoEvents
	cancel context.CancelFunc
}

func (e cancelAfterStart) Started(*grabber.Chapter) {
	time.AfterFunc(200*time.Millisecond, e.cancel)
}

// a cancellation during a page's retry wait ends the series with the context's
// error, and counts nothing, whether the chapter is alone, in a volume or in a bundle
func TestUpdateSeriesCancelledDuringRetry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		volumes string
		bundle  bool
	}{
		{name: "chapters"},
		{name: "volumes", volumes: "auto"},
		{name: "bundle", bundle: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			site := newFakeSite(t, fakeChapter{number: 1, pages: 1, volume: 1, limited: map[int]bool{0: true}})
			useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
			entry := libraryEntry("https://example.com/s", t.TempDir())
			entry.Settings.Volumes = tc.volumes
			entry.Settings.Bundle = tc.bundle
			entry.Settings.Retry = 1
			rec := &libRecorder{per: cancelAfterStart{cancel: cancel}}

			start := time.Now()
			r := UpdateSeries(ctx, entry, 0, 1, rec)
			// the page's Retry-After is 60s: the wait must end with the cancel
			if elapsed := time.Since(start); elapsed > 10*time.Second {
				t.Errorf("took %v, the retry wait wasn't cut short", elapsed)
			}
			if !errors.Is(r.Err, context.Canceled) || r.Failed != 0 {
				t.Errorf("got %+v, want the context's error and no failures", r)
			}
		})
	}
}

// with no seam the real Identify decides: a URL no grabber takes is refused
// before any request, as NewSite refuses a URL that isn't http
func TestUpdateSeriesRealIdentifyRefusesUnknownURL(t *testing.T) {
	rec := &libRecorder{}

	r := UpdateSeries(context.Background(), libraryEntry("ftp://example.com/manga/test", t.TempDir()), 0, 1, rec)
	if !errors.Is(r.Err, ErrSiteNotRecognised) || r.OK() {
		t.Errorf("got %+v, want ErrSiteNotRecognised", r)
	}
	if want := []string{"start 0", "done 0 false"}; !reflect.DeepEqual(rec.events, want) {
		t.Errorf("events = %q, want %q", rec.events, want)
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

// the Events SeriesOpened returns hear the series' downloads
func TestUpdateSeriesForwardsToSeriesEvents(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	per := &recorder{}

	r := UpdateSeries(context.Background(), libraryEntry("https://example.com/s", t.TempDir()), 0, 1, &libRecorder{per: per})
	if !r.OK() || r.Saved != 1 {
		t.Errorf("got %+v, want 1 saved", r)
	}
	if per.count("started 1") != 1 || per.count("packed 1") != 1 {
		t.Errorf("the series' events got %q, want its start and pack", per.events)
	}
}

// UpdateLibrary goes on after a series fails: an unknown site and an empty one are failed results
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

	results := UpdateLibrary(context.Background(), entries, rec)
	// an unknown site and an empty one never open, so they get no opened event
	want := []string{
		"start 0", "opened 0 2", "done 0 true",
		"start 1", "done 1 false",
		"start 2", "done 2 false",
	}
	if !reflect.DeepEqual(rec.events, want) {
		t.Errorf("events = %q, want %q", rec.events, want)
	}
	if len(results) != 3 {
		t.Fatalf("got %d results, want 3", len(results))
	}
	if !results[0].OK() || results[0].Saved != 2 || results[0].Dir == "" {
		t.Errorf("first series: %+v, want 2 saved", results[0])
	}
	if !errors.Is(results[1].Err, ErrSiteNotRecognised) || results[1].OK() {
		t.Errorf("unknown site: %+v, want ErrSiteNotRecognised", results[1])
	}
	if results[2].Err == nil || results[2].OK() {
		t.Errorf("empty series: %+v, want an error", results[2])
	}
}

// a nil or no-op LibraryEvents is fine: the run still updates every series
func TestUpdateLibraryWithoutEvents(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	for name, ev := range map[string]LibraryEvents{"nil": nil, "NoLibraryEvents": NoLibraryEvents{}} {
		t.Run(name, func(t *testing.T) {
			entries := []LibraryEntry{libraryEntry("https://example.com/s", t.TempDir())}
			results := UpdateLibrary(context.Background(), entries, ev)
			if len(results) != 1 || !results[0].OK() || results[0].Saved != 1 {
				t.Errorf("got %+v, want 1 series saved", results)
			}
		})
	}
}

// progressRecorder keeps the SeriesProgress calls of a series, as (done, total)
type progressRecorder struct {
	NoLibraryEvents
	mu    sync.Mutex
	calls [][2]int
}

func (p *progressRecorder) SeriesProgress(_, done, total int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, [2]int{done, total})
}

// the plan settles at the first fetch, with the chapters on disk already left
// out, and each chapter's end or drop after it moves the progress once
func TestLibraryCountsPlanSettlesAtFirstFetch(t *testing.T) {
	rec := &progressRecorder{}
	c := &libraryCounts{Events: NoEvents{}, ctx: context.Background(), r: &SeriesResult{}, progress: rec, total: 4}
	ch := func(n float64) *grabber.Chapter { return &grabber.Chapter{Number: n} }

	c.Exists(ch(3), "three") // on disk before the first fetch: not reported yet
	c.Fetching(ch(1))
	c.Packed(ch(1), "one", nil)
	c.Fetching(ch(2))
	c.Exists(ch(2), "two") // found after its fetch: out of the total, not done
	c.Fetching(ch(4))
	c.FetchFailed(ch(4), errors.New("fetch failed"))

	want := [][2]int{{0, 3}, {1, 3}, {1, 2}, {2, 2}}
	if !reflect.DeepEqual(rec.calls, want) {
		t.Errorf("progress = %v, want %v", rec.calls, want)
	}
}

// chapters already on disk leave the total, and a failed fetch ends like any other
func TestUpdateSeriesProgressLeavesExistingOut(t *testing.T) {
	dir := t.TempDir()
	first := newFakeSite(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 1})
	all := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		fakeChapter{number: 2, pages: 1},
		fakeChapter{number: 3, pages: 1},
		fakeChapter{number: 4, pages: 1, failFetch: map[int]bool{1: true}},
	)
	useSites(t, map[string]libSite{
		"https://example.com/first": {fakeSite: first},
		"https://example.com/all":   {fakeSite: all},
	})
	if r := UpdateSeries(context.Background(), libraryEntry("https://example.com/first", dir), 0, 1, &libRecorder{}); !r.OK() || r.Saved != 2 {
		t.Fatalf("first run: %+v, want 2 saved", r)
	}

	rec := &progressRecorder{}
	entry := libraryEntry("https://example.com/all", dir)
	entry.Settings.MaxConcurrency.Chapters = 1
	r := UpdateSeries(context.Background(), entry, 0, 1, rec)
	if r.Existing != 2 || r.Saved != 1 || r.Failed != 1 {
		t.Fatalf("got %+v, want 2 existing, 1 saved and 1 failed", r)
	}
	// chapters 3 and 4 are left: the first fetch settles 2, then each ends
	if want := [][2]int{{0, 2}, {1, 2}, {2, 2}}; !reflect.DeepEqual(rec.calls, want) {
		t.Errorf("progress = %v, want %v", rec.calls, want)
	}
}

// a volume already on disk leaves its chapters out of the total, as its
// VolumePacked with ErrExists says
func TestUpdateSeriesProgressLeavesExistingVolumeOut(t *testing.T) {
	dir := t.TempDir()
	first := newFakeSite(t, fakeChapter{number: 1, pages: 1, volume: 1}, fakeChapter{number: 2, pages: 1, volume: 1})
	all := newFakeSite(t,
		fakeChapter{number: 1, pages: 1, volume: 1},
		fakeChapter{number: 2, pages: 1, volume: 1},
		fakeChapter{number: 3, pages: 1, volume: 2},
		fakeChapter{number: 4, pages: 1, volume: 2},
	)
	useSites(t, map[string]libSite{
		"https://example.com/first": {fakeSite: first},
		"https://example.com/all":   {fakeSite: all},
	})
	entry := libraryEntry("https://example.com/first", dir)
	entry.Settings.Volumes = "auto"
	if r := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{}); !r.OK() || r.Saved != 1 {
		t.Fatalf("first run: %+v, want the volume saved", r)
	}

	rec := &progressRecorder{}
	entry = libraryEntry("https://example.com/all", dir)
	entry.Settings.Volumes = "auto"
	r := UpdateSeries(context.Background(), entry, 0, 1, rec)
	if r.Existing != 1 || r.Saved != 1 || !r.OK() {
		t.Fatalf("got %+v, want volume 1 existing and volume 2 saved", r)
	}
	// volume 2's two chapters are left: each ends once, and the first settles at 2
	if want := [][2]int{{0, 2}, {1, 2}, {2, 2}}; !reflect.DeepEqual(rec.calls, want) {
		t.Errorf("progress = %v, want %v", rec.calls, want)
	}
}

// Latest counts the locked chapters too, and LastSaved names the file just saved
func TestUpdateSeriesFillsLatestAndLastSaved(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		fakeChapter{number: 2, pages: 1},
		fakeChapter{number: 3, pages: 1},
	)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site, locked: map[float64]bool{3: true}}})
	dir := t.TempDir()
	entry := libraryEntry("https://example.com/s", dir)

	first := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if !first.OK() || first.Latest != 3 || first.Locked != 1 || first.Saved != 2 {
		t.Fatalf("first run: %+v, want latest 3 with 1 locked and 2 saved", first)
	}
	if !first.Checked {
		t.Errorf("first run Checked = false, want true")
	}
	files, err := os.ReadDir(first.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name())
	}
	if !slices.Contains(names, first.LastSaved) {
		t.Errorf("LastSaved = %q, want one of the saved files %q", first.LastSaved, names)
	}

	// a run that saves nothing leaves LastSaved empty, and the counts still hold
	second := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if !second.OK() || second.Saved != 0 || second.LastSaved != "" || second.Latest != 3 || second.Existing != 2 {
		t.Errorf("second run: %+v, want nothing saved, latest 3 and 2 existing", second)
	}
}

// latestOf leaves out a volume's number and an unnumbered release's, not a locked chapter
func TestLatestOfLeavesOutVolumesAndUnnumbered(t *testing.T) {
	listing := grabber.Filterables{
		grabber.Chapter{Number: 340.5},
		grabber.Chapter{Number: 341},
		grabber.Chapter{Number: 3, Label: grabber.Label{Style: grabber.LabelVolume}},
		grabber.Chapter{Number: 900, Label: grabber.Label{Style: grabber.LabelUnnumbered}},
	}
	if got := latestOf(listing); got != 341 {
		t.Errorf("latestOf = %v, want 341", got)
	}
	if got := latestOf(grabber.Filterables{grabber.Chapter{Number: 4, Label: grabber.Label{Style: grabber.LabelVolume}}}); got != 0 {
		t.Errorf("latestOf of only a volume = %v, want 0", got)
	}
}

// a run that opens the series but fails before the existing-files pass has no count
func TestUpdateSeriesUncheckedBeforeTheExistingPass(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	entry := libraryEntry("https://example.com/s", filepath.Join(blocker, "out"))

	r := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if r.Err == nil || r.SiteTitle == "" || r.Checked {
		t.Errorf("got %+v, want an opened series with an error and Checked false", r)
	}
}

// chaptersFrom builds one fake chapter per number from first to last
func chaptersFrom(first, last int) []fakeChapter {
	var out []fakeChapter
	for n := first; n <= last; n++ {
		out = append(out, fakeChapter{number: float64(n), pages: 1})
	}
	return out
}

// numbersOf lists the chapter numbers of a plan's releases, in order
func numbersOf(chapters grabber.Filterables) []float64 {
	var out []float64
	for _, c := range chapters {
		out = append(out, c.GetNumber())
	}
	return out
}

// a range keeps the chapters from its first number on, locked ones left out
// of the download but counted, and the latest is the listing's
func TestUpdateSeriesRangeLimitsTheDownload(t *testing.T) {
	site := newFakeSite(t, chaptersFrom(990, 1010)...)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site, locked: map[float64]bool{1003: true}}})
	entry := libraryEntry("https://example.com/s", t.TempDir())
	entry.Chapters = []ranges.Range{{Begin: 1000, End: math.Inf(1)}}
	rec := &libRecorder{}

	r := UpdateSeries(context.Background(), entry, 0, 1, rec)
	want := []float64{1000, 1001, 1002, 1004, 1005, 1006, 1007, 1008, 1009, 1010}
	if !r.OK() || r.Saved != len(want) || r.Locked != 1 {
		t.Errorf("got %+v, want OK with %d saved and 1 locked", r, len(want))
	}
	if r.Chapters != 21 || r.Latest != 1010 {
		t.Errorf("Chapters = %d, Latest = %g; want 21 listed and 1010", r.Chapters, r.Latest)
	}
	if got := numbersOf(rec.plan.Open); !reflect.DeepEqual(got, want) {
		t.Errorf("open = %v, want %v", got, want)
	}
	if rec.total != len(want) {
		t.Errorf("SeriesProgress total = %d, want %d", rec.total, len(want))
	}
	if site.served[1003] != 0 {
		t.Errorf("the locked chapter in range was fetched %d times, want 0", site.served[1003])
	}
}

// overlapping ranges don't download a chapter twice, and keep the listing's order
func TestUpdateSeriesOverlappingRangesKeepOrder(t *testing.T) {
	site := newFakeSite(t, chaptersFrom(1, 12)...)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	entry := libraryEntry("https://example.com/s", t.TempDir())
	entry.Chapters = []ranges.Range{{Begin: 1, End: 10}, {Begin: 5, End: 12}}
	rec := &libRecorder{}

	r := UpdateSeries(context.Background(), entry, 0, 1, rec)
	want := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	if !r.OK() || r.Saved != len(want) {
		t.Errorf("got %+v, want %d saved", r, len(want))
	}
	if got := numbersOf(rec.plan.Open); !reflect.DeepEqual(got, want) {
		t.Errorf("open = %v, want %v", got, want)
	}
}

// unnumbered releases and volumes are left out of a range, and the plan
// carries them, while with no range they're downloaded as before
func TestUpdateSeriesRangeLeavesOutReleasesWithoutANumber(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		fakeChapter{number: 1.5, pages: 1, volumeRelease: true},
		fakeChapter{number: 2, pages: 1},
		fakeChapter{number: 2.5, pages: 1, unnumbered: true},
		fakeChapter{number: 3, pages: 1},
	)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site, locked: map[float64]bool{2.5: true}}})

	entry := libraryEntry("https://example.com/s", t.TempDir())
	entry.Chapters = []ranges.Range{{Begin: 1, End: 3}}
	rec := &libRecorder{}
	r := UpdateSeries(context.Background(), entry, 0, 1, rec)
	if !r.OK() || r.Saved != 3 {
		t.Errorf("ranged: got %+v, want 3 saved", r)
	}
	if got := numbersOf(rec.plan.Open); !reflect.DeepEqual(got, []float64{1, 2, 3}) {
		t.Errorf("ranged open = %v, want 1, 2, 3", got)
	}
	if got := numbersOf(rec.plan.Unnumbered); !reflect.DeepEqual(got, []float64{1.5, 2.5}) {
		t.Errorf("ranged unnumbered = %v, want 1.5 and 2.5", got)
	}
	// the locked unnumbered release is left out as unnumbered, not as locked
	if r.Locked != 0 || len(rec.plan.Locked) != 0 {
		t.Errorf("ranged locked = %d (plan %v), want none: 2.5 is unnumbered", r.Locked, numbersOf(rec.plan.Locked))
	}

	entry.Chapters = nil
	rec = &libRecorder{}
	r = UpdateSeries(context.Background(), entry, 0, 1, rec)
	if rec.plan.Unnumbered != nil {
		t.Errorf("no range: unnumbered = %v, want none", numbersOf(rec.plan.Unnumbered))
	}
	// with no range the locked release is left out as locked, the others download
	if want := []float64{1, 1.5, 2, 3}; !reflect.DeepEqual(numbersOf(rec.plan.Open), want) {
		t.Errorf("no range: open = %v, want %v", numbersOf(rec.plan.Open), want)
	}
	if got := numbersOf(rec.plan.Locked); !reflect.DeepEqual(got, []float64{2.5}) {
		t.Errorf("no range: locked = %v, want 2.5", got)
	}
}

// a range matching nothing is OK, downloads nothing and leaves the series unchecked
func TestUpdateSeriesRangeMatchingNothing(t *testing.T) {
	site := newFakeSite(t, chaptersFrom(1, 3)...)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	entry := libraryEntry("https://example.com/s", t.TempDir())
	entry.Chapters = []ranges.Range{{Begin: 2000, End: 3000}}

	r := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if !r.OK() || r.Saved != 0 || r.Checked || r.Chapters != 3 {
		t.Errorf("got %+v, want OK with nothing saved, unchecked, 3 listed", r)
	}
}

// a volume straddling the range's start packs only the chapters in range, and
// is named after them
func TestUpdateSeriesRangeVolumePacksItsChaptersInRange(t *testing.T) {
	var chapters []fakeChapter
	for n := 998; n <= 1010; n++ {
		vol := 101
		if n <= 1005 {
			vol = 100
		}
		chapters = append(chapters, fakeChapter{number: float64(n), pages: 1, volume: vol})
	}
	site := newFakeSite(t, chapters...)
	useSites(t, map[string]libSite{"https://example.com/s": {fakeSite: site}})
	entry := libraryEntry("https://example.com/s", t.TempDir())
	entry.Settings.Volumes = "auto"
	entry.Chapters = []ranges.Range{{Begin: 1000, End: math.Inf(1)}}

	first := &libRecorder{}
	r := UpdateSeries(context.Background(), entry, 0, 1, first)
	if !r.OK() || r.Saved != 2 {
		t.Fatalf("got %+v, want 2 volumes saved", r)
	}
	files := cbzFiles(t, r.Dir)
	if len(files) != 2 || !strings.Contains(files[0], "(1000-1005)") || !strings.Contains(files[1], "(1006-1010)") {
		t.Errorf("files = %q, want the volumes named (1000-1005) and (1006-1010)", files)
	}
	// the 11 chapters from 1000 to 1010, not the 13 the listing has
	if first.total != 11 {
		t.Errorf("first run progress total = %d, want 11 in-range chapters", first.total)
	}

	// the second run finds both volumes on disk, packs nothing and drops them from the total
	second := &libRecorder{}
	r = UpdateSeries(context.Background(), entry, 0, 1, second)
	if !r.OK() || r.Saved != 0 || r.Existing != 2 || !r.Checked {
		t.Errorf("second run: %+v, want 0 saved, 2 existing, checked", r)
	}
	if second.total != 0 {
		t.Errorf("second run progress total = %d, want 0", second.total)
	}
}

// keepingSite is a fake grabber.SourceKeeper: it records what KeepSource was
// given before its title was fetched, and reports the source "#took" from Source
type keepingSite struct {
	libSite
	kept, keptScanlator, heard string
	keeps                      int
}

func (k *keepingSite) KeepSource(source, scanlator string) {
	k.kept, k.keptScanlator = source, scanlator
	k.keeps++
}

func (k *keepingSite) Source() string { return "#took" }

func (k *keepingSite) FetchTitle() (string, error) {
	k.heard = k.kept
	return k.libSite.FetchTitle()
}

// an entry's pinned source reaches the site before its title is fetched, and the
// result carries the source the listing came from
func TestUpdateSeriesKeepsSource(t *testing.T) {
	saved := identify
	t.Cleanup(func() { identify = saved })
	site := &keepingSite{libSite: libSite{fakeSite: newFakeSite(t, fakeChapter{number: 1, pages: 1})}}
	identify = func(url string, s *grabber.Settings) (grabber.Site, []error) {
		s.Normalize()
		site.SetSettings(s)
		return site, nil
	}

	entry := libraryEntry("https://example.com/k", t.TempDir())
	entry.Source, entry.SourceScanlator = "#aaa111", "Alpha Scans"
	entry.Settings.Scanlator = "Alpha Scans"
	r := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{})
	if r.Err != nil {
		t.Fatalf("Err = %v", r.Err)
	}
	if site.heard != "#aaa111" || site.keptScanlator != "Alpha Scans" || r.Source != "#took" || r.SourceScanlator != "Alpha Scans" {
		t.Errorf("heard %q under %q, result %q under %q; want #aaa111 under Alpha Scans, and #took under Alpha Scans",
			site.heard, site.keptScanlator, r.Source, r.SourceScanlator)
	}

	// an entry with no pinned source makes no KeepSource call, and still reports the source
	site.keeps, site.kept = 0, ""
	r = UpdateSeries(context.Background(), libraryEntry("https://example.com/k", t.TempDir()), 0, 1, &libRecorder{})
	if site.keeps != 0 || r.Source != "#took" || r.SourceScanlator != "" {
		t.Errorf("keeps %d, result %q under %q; want no call and #took under no scanlator", site.keeps, r.Source, r.SourceScanlator)
	}
}

// a site that isn't a SourceKeeper reports no source, whatever the entry pins
func TestUpdateSeriesWithoutSourceKeeper(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	useSites(t, map[string]libSite{"https://example.com/plain": {fakeSite: site}})
	entry := libraryEntry("https://example.com/plain", t.TempDir())
	entry.Source = "#aaa111"

	if r := UpdateSeries(context.Background(), entry, 0, 1, &libRecorder{}); r.Err != nil || r.Source != "" {
		t.Errorf("Err %v, Source %q; want none and an empty source", r.Err, r.Source)
	}
}
