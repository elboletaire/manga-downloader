// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"errors"
	"fmt"
	"slices"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
	"github.com/elboletaire/manga-downloader/ranges"
)

// probeQueue is the background probe of the library: it looks up the title and
// chapter count of the series added through the app that the cache has none of.
// It's guarded by libraryState.mu.
type probeQueue struct {
	// queue holds the probes waiting, in order; running is the one in flight
	queue   []*probeJob
	running *probeJob
	// worker is set while a probeLoop goroutine runs
	worker bool
	// failed is each entry's probe error by ID, kept for the URL and language it failed under
	failed map[int]probeFailure
	// stopped is set at shutdown: no probe starts, and a running one's result is dropped
	stopped bool
}

// probeJob is a probe of the entry with id, under the URL and cache language it had when queued
type probeJob struct {
	id       int
	url      string
	lang     string
	settings grabber.Settings
}

// probeFailure is why a probe failed: its text, and its message when the window translates it
type probeFailure struct {
	url, lang string
	text      string
	msg       *Message
}

// loadedSeries is the series the Series screen shows, as AddLoadedToLibrary takes it
type loadedSeries struct {
	url, title          string
	chapters            int
	language, scanlator string
}

// matches reports whether row is the entry job was queued for, under the same URL and language
func (job *probeJob) matches(row libraryRow) bool {
	return row.ID == job.id && row.Res.Entry.URL == job.url && row.lang == job.lang
}

// enqueue queues job in place of the entry's own probe, if it had one
func (p *probeQueue) enqueue(job *probeJob) {
	p.remove(job.id)
	p.queue = append(p.queue, job)
}

// remove drops the queued probe of the entry with id
func (p *probeQueue) remove(id int) {
	p.queue = slices.DeleteFunc(p.queue, func(j *probeJob) bool { return j.id == id })
}

// stateOf is the entry row's probe as the window shows it: whether one is queued or
// running for it, and the error its last probe failed with
func (p *probeQueue) stateOf(row libraryRow) (probing bool, text string, msg *Message) {
	probing = p.running != nil && p.running.matches(row)
	for _, j := range p.queue {
		probing = probing || j.matches(row)
	}
	if f, ok := p.failed[row.ID]; ok && f.url == row.Res.Entry.URL && f.lang == row.lang {
		return probing, f.text, f.msg
	}

	return probing, "", nil
}

// rowByID is the listing's row with id
func (l *libraryState) rowByID(id int) (libraryRow, bool) {
	for _, r := range l.rows {
		if r.ID == id {
			return r, true
		}
	}

	return libraryRow{}, false
}

// forgetProbe drops the probe error of the entry with id, once an update has it
func (l *libraryState) forgetProbe(id int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.probes.failed, id)
}

// startProbesLocked starts the probe loop when a probe waits and none runs. Callers hold lib.mu.
func (c *Controller) startProbesLocked() {
	p := &c.lib.probes
	if p.worker || p.stopped || len(p.queue) == 0 {
		return
	}
	p.worker = true
	go c.probeLoop()
}

// kickProbes starts the probe loop if a probe waits. It's called after a probe is
// queued and wherever the controller stops being busy, as a probe waits for that.
// Callers hold no lock.
func (c *Controller) kickProbes() {
	c.lib.mu.Lock()
	defer c.lib.mu.Unlock()
	c.startProbesLocked()
}

// probeLoop runs the queued probes one at a time, until the queue is empty or the
// controller is busy, when kickProbes starts it again
func (c *Controller) probeLoop() {
	for {
		job := c.nextProbe()
		if job == nil {
			return
		}
		series, err := c.probe(job)
		c.finishProbe(job, series, err)
	}
}

// nextProbe takes the next queued probe that still stands and marks it running. It
// returns nil, which ends the loop, when the queue is empty, the controller is busy
// or the probes are stopped. Callers hold no lock.
func (c *Controller) nextProbe() *probeJob {
	l := c.lib
	l.mu.Lock()
	defer l.mu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	// a load, a download or an update owns the browser and its unattended flag
	if c.busyLocked() || l.probes.stopped {
		l.probes.worker = false
		return nil
	}
	for len(l.probes.queue) > 0 {
		job := l.probes.queue[0]
		l.probes.queue = l.probes.queue[1:]
		// dropped when its entry was removed, re-URLed or changed language, and
		// left out when its site needs a window (see queueProbe)
		if row, ok := l.rowByID(job.id); !ok || !job.matches(row) || c.needsVisible(job.url) {
			continue
		}
		l.probes.running = job
		c.probing = true
		return job
	}
	l.probes.worker = false

	return nil
}

// probe identifies the series of job and opens its listing, as a library update
// does, without downloading anything. The browser is unattended meanwhile, so a
// check fails at once instead of waiting for a person, and it's released after,
// panics included.
func (c *Controller) probe(job *probeJob) (series *core.Series, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%w: %v", core.ErrPanicked, p)
		}
	}()
	settings := job.settings
	browser.SetVisible(settings.BrowserVisible)
	browser.SetUnattended(true)
	defer browser.SetUnattended(false)
	release := browser.Hold()
	defer release()

	if _, err = core.Validate(&settings); err != nil {
		return nil, err
	}
	site, errs := c.identify(job.url, &settings)
	if site == nil {
		return nil, errors.Join(append([]error{core.ErrSiteNotRecognised}, errs...)...)
	}

	return core.Open(site, &settings)
}

// finishProbe ends the probe in flight with its result, and lets what waits on it go
func (c *Controller) finishProbe(job *probeJob, series *core.Series, err error) {
	l := c.lib
	l.mu.Lock()
	l.probes.running = nil
	stopped := l.probes.stopped
	if !stopped {
		l.recordProbeLocked(job, series, err)
	}
	c.mu.Lock()
	c.probing = false
	c.probeIdle.Broadcast()
	c.mu.Unlock()
	l.mu.Unlock()

	if !stopped {
		_, _ = l.refresh(false)
	}
}

// recordProbeLocked keeps the result of job: its title and count in the cache, or
// the error the entry shows. A result for an entry that is no longer the one queued
// is dropped. Callers hold lib.mu.
func (l *libraryState) recordProbeLocked(job *probeJob, series *core.Series, err error) {
	row, ok := l.rowByID(job.id)
	if !ok || !job.matches(row) {
		return
	}
	if err == nil {
		err = keepLoaded(library.CachePath(l.path), job.url, job.lang, series.Title, chapterCount(series))
	}
	if err != nil {
		text, m := probeFailureOf(err)
		l.probes.failed[job.id] = probeFailure{url: job.url, lang: job.lang, text: text, msg: m}
		return
	}
	delete(l.probes.failed, job.id)
}

// awaitProbe waits for the probe in flight, if any. A load, a download or an update
// calls it once it has set its busy state, so no probe starts after that.
func (c *Controller) awaitProbe() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.probing {
		c.probeIdle.Wait()
	}
}

// stopProbes ends the probes at shutdown: none starts, and one in flight is dropped
// when it returns. Nothing waits for it, as its site can't be stopped.
func (c *Controller) stopProbes() {
	c.lib.mu.Lock()
	defer c.lib.mu.Unlock()
	c.lib.probes.stopped = true
	c.lib.probes.queue = nil
}

// queueProbe queues the probe of the entry with id when it needs one: it's valid,
// the cache has nothing for its URL and language, and its site doesn't need a window
// (no window opens unasked). Any probe or error it had goes first.
func (c *Controller) queueProbe(id int) {
	l := c.lib
	l.mu.Lock()
	delete(l.probes.failed, id)
	l.probes.remove(id)
	if row, ok := l.rowByID(id); ok && l.path != "" && invalidOf(row.Res) == nil && c.wantsProbe(row) {
		l.probes.enqueue(&probeJob{id: id, url: row.Res.Entry.URL, lang: row.lang, settings: row.values})
	}
	c.startProbesLocked()
	l.mu.Unlock()

	_, _ = l.refresh(false)
}

// wantsProbe is whether the cache has nothing for the entry row and its site can be
// probed unattended. Callers hold lib.mu.
func (c *Controller) wantsProbe(row libraryRow) bool {
	url := row.Res.Entry.URL
	_, cached := library.LoadCache(library.CachePath(c.lib.path)).Get(url, row.lang)

	return !cached && !c.needsVisible(url)
}

// editEntry is libraryState.edit for a write to the entry with id. A write that
// changes the entry's cache key (its URL or language) queues its probe.
func (c *Controller) editEntry(id int, op libraryOp, check libraryCheck) (LibraryDTO, error) {
	before := c.lib.snapshot()
	dto, err := c.lib.edit(op, check)
	if err != nil {
		return dto, err
	}
	if after, ok := keyOf(dto, id); ok {
		if old, had := keyOf(before, id); !had || old != after {
			c.queueProbe(id)
			dto = c.lib.snapshot()
		}
	}

	return dto, nil
}

// keyOf is the cache key of the entry with id in dto, ok false when dto has none
func keyOf(dto LibraryDTO, id int) (library.CacheKey, bool) {
	for _, e := range dto.Entries {
		if e.ID == id {
			return library.CacheKey{URL: e.URL, Language: e.Values.Language}, true
		}
	}

	return library.CacheKey{}, false
}

// writeFilters writes the language and scanlator of filters as the own options of
// the entry at i, each one that is set and differs from the defaults'
func writeFilters(d *library.Doc, i int, defaults, filters grabber.Settings) error {
	if filters.Language != "" && filters.Language != defaults.Language {
		if err := d.SetEntryOption(i, "language", filters.Language); err != nil {
			return err
		}
	}
	if filters.Scanlator != "" && filters.Scanlator != defaults.Scanlator {
		return d.SetEntryOption(i, "scanlator", filters.Scanlator)
	}

	return nil
}

// loadedForLibrary is the series the Series screen shows, false while none is loaded or one loads
func (c *Controller) loadedForLibrary() (loadedSeries, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.series == nil || c.loading {
		return loadedSeries{}, false
	}

	return loadedSeries{
		url:       c.url,
		title:     c.series.Title,
		chapters:  chapterCount(c.series),
		language:  c.loadedLanguage,
		scanlator: c.loadedScanlator,
	}, true
}

// recordLoaded keeps the title and count of a loaded listing in the cache for the
// entry with id, when the entry runs with the filters the listing was made with.
// Otherwise the entry is left to the probe, as is an entry whose save fails.
func (l *libraryState) recordLoaded(id int, s loadedSeries) {
	l.mu.Lock()
	defer l.mu.Unlock()
	row, ok := l.rowByID(id)
	if !ok || l.path == "" || row.Res.Entry.URL != s.url || row.values.Language != s.language || row.values.Scanlator != s.scanlator {
		return
	}
	_ = keepLoaded(library.CachePath(l.path), s.url, row.lang, s.title, s.chapters)
}

// keepLoaded writes what a listing of url in lang shows into the cache at path: the
// title, unless the cache has one for that key already, and the site's title and count
func keepLoaded(path, url, lang, title string, chapters int) error {
	cache := library.LoadCache(path)
	e, _ := cache.Get(url, lang)
	if e.Title == "" {
		e.Title = title
	}
	e.SiteTitle, e.Chapters = title, chapters
	cache.Set(url, lang, e)

	return cache.Save(path)
}

// chapterCount is the chapters a library update of the listing counts: the whole
// series, locked ones included (see core.UpdateSeries)
func chapterCount(s *core.Series) int {
	chapters := s.Chapters.FilterRanges([]ranges.Range{core.AllChaptersRange(s.Chapters)})
	open, locked := core.SplitLocked(chapters)

	return len(open) + len(locked)
}

// probeFailureOf is why a probe failed, as the window shows it
func probeFailureOf(err error) (string, *Message) {
	switch {
	case errors.Is(err, browser.ErrNeedsPerson):
		m := msg("library.reason.needsPerson", nil)
		return m.Text, &m
	case errors.Is(err, core.ErrSiteNotRecognised):
		m := msg("library.reason.notRecognised", nil)
		return m.Text, &m
	}

	return err.Error(), messageOf(err)
}

// AddLoadedToLibrary adds the series the Series screen has loaded to the library, as
// AddLibraryEntry does, with the language and scanlator it was loaded with as the
// entry's own options (where they differ from the defaults). Its title and count are
// those of the loaded listing, so it isn't probed.
func (a *App) AddLoadedToLibrary() (LibraryDTO, error) {
	s, ok := a.ctrl.loadedForLibrary()
	if !ok {
		return a.ctrl.lib.snapshot(), uiErr("errors.loadFirst", nil, nil)
	}
	dto, id, err := a.addEntry(s.url, grabber.Settings{Language: s.language, Scanlator: s.scanlator})
	if err != nil {
		return dto, err
	}
	a.ctrl.lib.recordLoaded(id, s)
	// a no-op when the cache now has the entry
	a.ctrl.queueProbe(id)

	return a.ctrl.lib.snapshot(), nil
}
