// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
)

// probeSite builds a fake site of a probe test, with the Grabber identify gives it
type probeSite func(g *grabber.Grabber) grabber.Site

// fakeProbe is a site titled title with n chapters
func fakeProbe(title string, n int) probeSite {
	return func(g *grabber.Grabber) grabber.Site {
		return &fakeSite{Grabber: g, title: title, chapters: chapters(n, 1)}
	}
}

// titleFailure is a site that can't give its title, as one a person must check is
type titleFailure struct {
	*fakeSite
	err error
}

func (f titleFailure) FetchTitle() (string, error) { return "", f.err }

// probeCalls records the identifications of a test's probes
type probeCalls struct {
	mu           sync.Mutex
	urls         []string
	unattended   []bool
	active, peak int
}

func (p *probeCalls) begin(url string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.urls = append(p.urls, url)
	p.unattended = append(p.unattended, browser.Unattended())
	p.active++
	p.peak = max(p.peak, p.active)
}

func (p *probeCalls) end() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.active--
}

// count is the number of identifications so far
func (p *probeCalls) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.urls)
}

// serveProbes makes c identify the URLs of sites with their sites and any other URL
// as not recognised. A URL in panics panics, and a non-nil gate holds each
// identification until it's closed. The calls are recorded.
func serveProbes(c *Controller, sites map[string]probeSite, panics map[string]bool, gate chan struct{}) *probeCalls {
	calls := &probeCalls{}
	c.identify = func(url string, s *grabber.Settings) (grabber.Site, []error) {
		calls.begin(url)
		defer calls.end()
		if gate != nil {
			<-gate
		}
		if panics[url] {
			panic("the site panicked")
		}
		serve, ok := sites[url]
		if !ok {
			return nil, nil
		}

		return serve(&grabber.Grabber{URL: url, Settings: s}), nil
	}

	return calls
}

// waitProbes polls until no probe is queued or running, and fails the test after 20 seconds
func waitProbes(t *testing.T, c *Controller) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		c.lib.mu.Lock()
		idle := len(c.lib.probes.queue) == 0 && c.lib.probes.running == nil
		c.lib.mu.Unlock()
		if idle {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the probes did not finish")
}

// cacheOf is the cache entry of url in lang, as the file holds it now
func cacheOf(t *testing.T, c *Controller, url, lang string) (library.CacheEntry, bool) {
	t.Helper()
	return library.LoadCache(library.CachePath(c.lib.path)).Get(url, lang)
}

// entryOf is the window's entry for url
func entryOf(t *testing.T, c *Controller, url string) LibraryEntryDTO {
	t.Helper()
	view, _ := c.lib.refresh(false)
	for _, e := range view.Entries {
		if e.URL == url {
			return e
		}
	}
	t.Fatalf("no entry for %s in %+v", url, view.Entries)
	return LibraryEntryDTO{}
}

func TestProbeFillsTitleAndChaptersInTheCache(t *testing.T) {
	a, _, _ := newTestApp(t, 3)
	c := a.ctrl
	const url = "https://probe.test/one"

	if _, err := a.AddLibraryEntry(url); err != nil {
		t.Fatal(err)
	}
	waitProbes(t, c)

	e, ok := cacheOf(t, c, url, "")
	if !ok || e.Title != "Test Series" || e.SiteTitle != "Test Series" || e.Chapters != 3 {
		t.Fatalf("cache = %+v (found %v), want the title and 3 chapters", e, ok)
	}
	if e.Result != "" || !e.Updated.IsZero() {
		t.Errorf("the probe set an update's fields: %+v", e)
	}
	view := entryOf(t, c, url)
	if view.Title != "Test Series" || view.Chapters != 3 || view.Probing || view.ProbeError != "" || view.Last != nil {
		t.Errorf("entry = %+v, want its title and count, not probing, no update yet", view)
	}
}

func TestProbeRunsOneAtATimeAndWaitsWhileBusy(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	c := a.ctrl
	urls := []string{"https://probe.test/a", "https://probe.test/b", "https://probe.test/c"}
	calls := serveProbes(c, map[string]probeSite{
		urls[0]: fakeProbe("A", 2),
		urls[1]: fakeProbe("B", 2),
		urls[2]: fakeProbe("C", 2),
	}, nil, nil)

	// a load is going: the probes wait for it
	c.mu.Lock()
	c.loading = true
	c.mu.Unlock()
	for _, u := range urls {
		if _, err := a.AddLibraryEntry(u); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(50 * time.Millisecond)
	if n := calls.count(); n != 0 {
		t.Fatalf("%d probes ran while busy", n)
	}
	if !entryOf(t, c, urls[0]).Probing {
		t.Error("a queued probe isn't shown as probing")
	}

	c.mu.Lock()
	c.loading = false
	c.mu.Unlock()
	c.kickProbes()
	waitProbes(t, c)

	for _, u := range urls {
		if _, ok := cacheOf(t, c, u, ""); !ok {
			t.Errorf("no cache entry for %s", u)
		}
	}
	if calls.peak != 1 {
		t.Errorf("up to %d probes at once, want 1", calls.peak)
	}
}

func TestProbeSkipsSitesThatNeedAWindow(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	c := a.ctrl
	const url = "https://probe.test/window"
	calls := serveProbes(c, map[string]probeSite{url: fakeProbe("W", 2)}, nil, nil)
	c.needsVisible = func(u string) bool { return u == url }

	if _, err := a.AddLibraryEntry(url); err != nil {
		t.Fatal(err)
	}
	waitProbes(t, c)

	if calls.count() != 0 {
		t.Error("a site that needs a window was probed")
	}
	e := entryOf(t, c, url)
	if e.Probing || e.ProbeError != "" || e.Title != "" || e.Invalid != nil {
		t.Errorf("entry = %+v, want no title and no error", e)
	}
}

func TestProbeFailureIsShownNotSaved(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	c := a.ctrl
	const unknown = "https://probe.test/unknown"
	const person = "https://probe.test/person"
	serveProbes(c, map[string]probeSite{
		person: func(g *grabber.Grabber) grabber.Site {
			return titleFailure{&fakeSite{Grabber: g}, browser.ErrNeedsPerson}
		},
	}, nil, nil)

	for _, u := range []string{unknown, person} {
		if _, err := a.AddLibraryEntry(u); err != nil {
			t.Fatal(err)
		}
	}
	waitProbes(t, c)

	for _, tc := range []struct {
		url, key string
	}{{unknown, "library.reason.notRecognised"}, {person, "library.reason.needsPerson"}} {
		e := entryOf(t, c, tc.url)
		if e.ProbeErrorMsg == nil || e.ProbeErrorMsg.Key != tc.key || e.ProbeError == "" {
			t.Errorf("%s: probe error = %q (%+v), want %s", tc.url, e.ProbeError, e.ProbeErrorMsg, tc.key)
		}
		if e.Probing || e.Invalid != nil {
			t.Errorf("%s: entry = %+v, want not probing and still valid", tc.url, e)
		}
		if _, ok := cacheOf(t, c, tc.url, ""); ok {
			t.Errorf("%s: a failed probe was saved", tc.url)
		}
	}

	// the failed entries still run in an update
	plan, err := c.lib.planRun(nil)
	if err != nil || len(plan.entries) != 2 {
		t.Errorf("plan = %d entries, %v; want both series in the update", len(plan.entries), err)
	}
}

func TestHandWrittenEntriesAreNeverProbed(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	c := a.ctrl
	const url = "https://probe.test/written"
	calls := serveProbes(c, map[string]probeSite{url: fakeProbe("H", 2)}, nil, nil)
	writeLibraryFile(t, c, t.TempDir(), url)

	a.Library()
	a.CheckLibrary()
	waitProbes(t, c)

	if calls.count() != 0 {
		t.Error("an entry of a hand-written file was probed")
	}
	if e := entryOf(t, c, url); e.Probing || e.Title != "" {
		t.Errorf("entry = %+v, want not probing and untitled", e)
	}
}

func TestProbeResultIsDiscardedWhenTheEntryChanges(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	c := a.ctrl
	const first, moved, removed = "https://probe.test/first", "https://probe.test/moved", "https://probe.test/removed"
	gate := make(chan struct{})
	calls := serveProbes(c, map[string]probeSite{
		first: fakeProbe("First", 2), moved: fakeProbe("Moved", 2), removed: fakeProbe("Removed", 2),
	}, nil, gate)

	if _, err := a.AddLibraryEntry(first); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the probe of the first entry", func() bool { return calls.count() == 1 })
	if _, err := a.AddLibraryEntry(removed); err != nil {
		t.Fatal(err)
	}
	removedID := entryOf(t, c, removed).ID
	firstID := entryOf(t, c, first).ID
	if _, err := a.SetLibraryEntryURL(firstID, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RemoveLibraryEntry(removedID); err != nil {
		t.Fatal(err)
	}
	close(gate)
	waitProbes(t, c)

	if _, ok := cacheOf(t, c, first, ""); ok {
		t.Error("the probe of the re-URLed entry's old URL was saved")
	}
	if _, ok := cacheOf(t, c, removed, ""); ok {
		t.Error("a removed entry was probed")
	}
	if e, ok := cacheOf(t, c, moved, ""); !ok || e.Title != "Moved" {
		t.Errorf("the new URL's cache = %+v (found %v), want its probe", e, ok)
	}
	for _, u := range calls.urls {
		if u == removed {
			t.Error("the removed entry was identified")
		}
	}
}

func TestProbeKeepsAKeptTitle(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	c := a.ctrl
	const url = "https://probe.test/kept"
	gate := make(chan struct{})
	calls := serveProbes(c, map[string]probeSite{url: fakeProbe("Site Title", 2)}, nil, gate)

	if _, err := a.AddLibraryEntry(url); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the probe", func() bool { return calls.count() == 1 })
	// an update pins a title while the probe runs
	cache := library.LoadCache(library.CachePath(c.lib.path))
	cache.Set(url, "", library.CacheEntry{Title: "Kept"})
	if err := cache.Save(library.CachePath(c.lib.path)); err != nil {
		t.Fatal(err)
	}
	close(gate)
	waitProbes(t, c)

	e, _ := cacheOf(t, c, url, "")
	if e.Title != "Kept" || e.SiteTitle != "Site Title" || e.Chapters != 2 {
		t.Errorf("cache = %+v, want the kept title and the site's count", e)
	}
}

func TestProbeRunsUnattendedAndRestoresTheFlag(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	c := a.ctrl
	const ok, panics = "https://probe.test/ok", "https://probe.test/panic"
	calls := serveProbes(c, map[string]probeSite{ok: fakeProbe("OK", 2)}, map[string]bool{panics: true}, nil)

	for _, u := range []string{ok, panics} {
		if _, err := a.AddLibraryEntry(u); err != nil {
			t.Fatal(err)
		}
	}
	waitProbes(t, c)

	if len(calls.unattended) != 2 || !calls.unattended[0] || !calls.unattended[1] {
		t.Errorf("the probes ran attended: %v", calls.unattended)
	}
	if browser.Unattended() {
		t.Error("the unattended flag is still set after the probes, panic included")
	}
	if e := entryOf(t, c, panics); e.ProbeError == "" || e.Probing {
		t.Errorf("a panicked probe entry = %+v, want its error shown", e)
	}
	if _, saved := cacheOf(t, c, ok, ""); !saved {
		t.Error("the probe after the panic didn't run")
	}
}

func TestLoadWaitsForAProbe(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	c := a.ctrl
	const probed, loaded = "https://probe.test/probed", "https://probe.test/loaded"
	gate := make(chan struct{})
	calls := serveProbes(c, map[string]probeSite{probed: fakeProbe("P", 2), loaded: fakeProbe("L", 2)}, nil, gate)

	if _, err := a.AddLibraryEntry(probed); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the probe", func() bool { return calls.count() == 1 })

	// a load isn't refused by a probe, and waits for it
	if err := c.BeginLoad(loaded); err != nil {
		t.Fatalf("BeginLoad refused during a probe: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- c.FinishLoad(loaded) }()
	time.Sleep(100 * time.Millisecond)
	if n := calls.count(); n != 1 {
		t.Fatalf("the load started during the probe (%d identifications)", n)
	}
	close(gate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	waitProbes(t, c)
}

func TestUpdateLibraryWaitsForAProbe(t *testing.T) {
	c, _, _ := newTestController(t, false, nil)
	server := libraryServer(t)
	const url = "https://library-probe.test/one"
	serveLibrary(t, server, url, &fakeSite{chapters: chapters(1, 1)})
	gate := make(chan struct{})
	c.identify = func(u string, s *grabber.Settings) (grabber.Site, []error) {
		<-gate
		return core.Identify(u, s)
	}
	a := newApp(c, &fakeSink{}, "", "", "v1.2.3")
	a.interval = time.Millisecond
	c.notify = a.notify

	if _, err := a.AddLibraryEntry(url); err != nil {
		t.Fatal(err)
	}
	// the probe is held; the update starts behind it without deadlocking
	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	close(gate)
	dto := waitLibrary(t, c)
	waitProbes(t, c)

	if dto.Summary.Updated != 1 || dto.Summary.Failed != 0 {
		t.Errorf("summary = %+v, want the series updated", dto.Summary)
	}
	if e, _ := cacheOf(t, c, url, ""); e.Result != library.CacheOK {
		t.Errorf("cache = %+v, want the update's result", e)
	}
}

func TestShutdownDuringAProbeReturnsPromptly(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	c := a.ctrl
	const url = "https://probe.test/shutdown"
	gate := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
	})
	calls := serveProbes(c, map[string]probeSite{url: fakeProbe("S", 2)}, nil, gate)

	if _, err := a.AddLibraryEntry(url); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the probe", func() bool { return calls.count() == 1 })

	start := time.Now()
	c.Shutdown()
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("Shutdown took %v during a probe", took)
	}

	// the probe ends after shutdown without saving anything
	close(gate)
	time.Sleep(50 * time.Millisecond)
	if _, ok := cacheOf(t, c, url, ""); ok {
		t.Error("a probe that ended after shutdown was saved")
	}
}

func TestAddLoadedToLibraryNeedsNoProbe(t *testing.T) {
	a, _, _ := newTestApp(t, 3)
	c := a.ctrl
	const url = "https://probe.test/loaded"
	calls := serveProbes(c, map[string]probeSite{url: fakeProbe("Loaded Title", 3)}, nil, nil)

	if err := a.Load(url); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the load", func() bool { return !a.State().Loading })
	if _, err := a.AddLoadedToLibrary(); err != nil {
		t.Fatal(err)
	}
	waitProbes(t, c)

	if n := calls.count(); n != 1 {
		t.Errorf("%d identifications, want only the load's", n)
	}
	e, ok := cacheOf(t, c, url, "")
	if !ok || e.Title != "Loaded Title" || e.Chapters != 3 {
		t.Errorf("cache = %+v (found %v), want the loaded listing's title and count", e, ok)
	}
	if view := entryOf(t, c, url); view.Probing || view.Title != "Loaded Title" {
		t.Errorf("entry = %+v", view)
	}
}

func TestAddLoadedToLibraryWritesItsLanguage(t *testing.T) {
	a, _, _ := newTestApp(t, 3)
	c := a.ctrl
	const url = "https://probe.test/language"
	serveProbes(c, map[string]probeSite{url: fakeProbe("Language", 3)}, nil, nil)
	if err := c.Configure(func(s *grabber.Settings) { s.Language = "en" }); err != nil {
		t.Fatal(err)
	}

	if err := a.Load(url); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the load", func() bool { return !a.State().Loading })
	if _, err := a.AddLoadedToLibrary(); err != nil {
		t.Fatal(err)
	}
	waitProbes(t, c)

	view := entryOf(t, c, url)
	if view.Values.Language != "en" {
		t.Errorf("entry language = %q, want the loaded one", view.Values.Language)
	}
	if e, ok := cacheOf(t, c, url, "en"); !ok || e.Chapters != 3 {
		t.Errorf("cache under en = %+v (found %v)", e, ok)
	}
}

func TestAddLoadedToLibraryRefusesWhenNothingIsLoaded(t *testing.T) {
	a, _, _ := newTestApp(t, 0)
	c := a.ctrl
	serveProbes(c, nil, nil, nil)

	dto, err := a.AddLoadedToLibrary()
	if err == nil {
		t.Fatal("added a series while none was loaded")
	}
	if len(dto.Entries) != 0 {
		t.Errorf("entries = %+v, want none", dto.Entries)
	}
	if _, statErr := os.Stat(c.lib.path); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the library file was written: %v", statErr)
	}
}

func TestAddLoadedToLibraryRefusesADuplicate(t *testing.T) {
	a, _, _ := newTestApp(t, 2)
	c := a.ctrl
	const url = "https://probe.test/dup"
	serveProbes(c, map[string]probeSite{url: fakeProbe("Dup", 2)}, nil, nil)

	if err := a.Load(url); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the load", func() bool { return !a.State().Loading })
	if _, err := a.AddLoadedToLibrary(); err != nil {
		t.Fatal(err)
	}
	waitProbes(t, c)

	if _, err := a.AddLoadedToLibrary(); err == nil {
		t.Fatal("added the same series twice")
	}
	if n := len(c.lib.snapshot().Entries); n != 1 {
		t.Errorf("entries = %d, want 1", n)
	}
}
