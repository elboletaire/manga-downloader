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
	// retried is set once a browser closed under the probe made it run again
	retried bool
}

// probeFailure is why a probe failed: its text, and its message when the window translates it
type probeFailure struct {
	url, lang string
	text      string
	msg       *Message
}

// loadedSeries is the series the Series screen shows, as AddLoadedToLibrary takes it
type loadedSeries struct {
	url, title     string
	chapters       int
	loaded, listed string
	scanlator      string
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
	if c.onKick != nil {
		c.onKick()
	}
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
	// a load, a download, an update or a Clear closing the browser owns it
	if c.busyLocked() || c.closingBrowser > 0 || l.probes.stopped {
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

// probe identifies job's series and opens its listing, as an update does, without
// downloading. It opens no window and doesn't wait for a person: a check that needs
// either fails with browser.ErrNeedsPerson. The browser's flags are restored after.
func (c *Controller) probe(job *probeJob) (series *core.Series, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%w: %v", core.ErrPanicked, p)
		}
	}()
	settings := job.settings
	prevVisible := browser.Visible()
	browser.SetVisible(false)
	defer browser.SetVisible(prevVisible)
	browser.SetUnattended(true)
	defer browser.SetUnattended(false)
	browser.SetNoWindow(true)
	defer browser.SetNoWindow(false)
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
	// a browser closed under the probe (see Clear) is tried once more. It's matched
	// with errors.Is, so a grabber that wraps the error without %w shows a lasting one.
	if errors.Is(err, browser.ErrClosed) && !job.retried {
		job.retried = true
		l.probes.remove(job.id)
		l.probes.queue = append([]*probeJob{job}, l.probes.queue...)
		return
	}
	if err == nil {
		if !l.keyOnDisk(job) {
			return
		}
		err = keepLoaded(library.CachePath(l.path), job.url, job.lang, series.Title, chapterCount(series))
	}
	if err != nil {
		text, m := probeFailureOf(err)
		l.probes.failed[job.id] = probeFailure{url: job.url, lang: job.lang, text: text, msg: m}
		return
	}
	delete(l.probes.failed, job.id)
}

// keyOnDisk is whether the series.yaml still names job's entry, under its URL and
// language. A file that changed since it was read is read again first, so an entry
// the CLI removed while the probe ran isn't saved back into the cache. A file that
// can't be read counts as no entry: the probe's result is dropped without a trace.
func (l *libraryState) keyOnDisk(job *probeJob) bool {
	if l.doc != nil {
		if changed, err := l.doc.Changed(); err == nil && !changed {
			return true
		}
	}
	doc, _ := library.LoadDoc(l.path)
	if doc == nil || doc.File() == nil {
		return false
	}
	f := doc.File()
	for i, e := range f.Series {
		if e.URL == job.url && languageOf(f, i) == job.lang {
			return true
		}
	}

	return false
}

// awaitProbe waits for the probe in flight, if any. A load, a download, an update or
// a Clear calls it after setting its own state, so no new probe starts meanwhile.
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

// ownScanlator is the scanlator an entry added with a loaded one runs with: the
// filter when it's set, "all" when it's not but the library's default is, so the
// entry doesn't inherit the default, and "" for neither. A scanlator of "" and "all"
// select the same releases (see grabber.SelectGroup), unlike the language's.
func ownScanlator(loaded, def string) string {
	switch {
	case loaded != "":
		return loaded
	case def != "":
		return grabber.FilterAll
	}

	return ""
}

// listedLanguage is the language every chapter of a listing names: that one, "all"
// when they name several, and "" when any chapter names none (or there are none).
// A chapter without one is left out by a language filter on some sites (PizzaReader),
// so such a listing says nothing about the filter that made it.
func listedLanguage(chapters grabber.Filterables) string {
	lang := ""
	for _, chap := range chapters {
		l, ok := chap.(interface{ GetLanguage() string })
		if !ok || l.GetLanguage() == "" {
			return ""
		}
		switch {
		case lang == "":
			lang = l.GetLanguage()
		case lang != l.GetLanguage():
			lang = grabber.FilterAll
		}
	}

	return lang
}

// languageFor is the language an entry added from a listing loaded with the language
// loaded gets as its own, under the library's default def, and whether the listing's
// count may be kept for it. An empty language and "all" differ on some sites
// (mangadot lists English for the first), so a language is never written the load
// didn't have, unless every chapter names it and only a set default needs it:
//   - the load's language is the default's: nothing is written, the count is kept
//   - the load's language is set: it is written, the count is kept
//   - no language was loaded under a set default: the one every chapter names (see
//     listedLanguage) is written and the count kept; a listing that doesn't say
//     writes nothing and leaves the count to the probe
func languageFor(loaded, listed, def string) (lang string, keep bool) {
	switch {
	case loaded == def, loaded != "":
		return loaded, true
	case listed != "":
		return listed, true
	}

	return "", false
}

// writeFilters writes the language and scanlator of filters as the own options of
// the entry at i, each one that is set and differs from the defaults (see
// ownScanlator)
func writeFilters(d *library.Doc, i int, defaults, filters grabber.Settings) error {
	if v := filters.Language; v != "" && v != defaults.Language {
		if err := d.SetEntryOption(i, "language", v); err != nil {
			return err
		}
	}
	if v := ownScanlator(filters.Scanlator, defaults.Scanlator); v != "" && v != defaults.Scanlator {
		return d.SetEntryOption(i, "scanlator", v)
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
		loaded:    c.loadedLanguage,
		listed:    listedLanguage(c.series.Chapters),
		scanlator: c.loadedScanlator,
	}, true
}

// recordLoaded keeps the title and count of a loaded listing in the cache for the
// entry with id, when the entry runs with the language and scanlator the listing was
// made with (see languageFor), so the count is what an update would make. Otherwise,
// or when the save fails, the probe takes the entry.
func (l *libraryState) recordLoaded(id int, s loadedSeries) {
	l.mu.Lock()
	defer l.mu.Unlock()
	row, ok := l.rowByID(id)
	scanlator := ownScanlator(s.scanlator, l.defaults.Scanlator)
	lang, keep := languageFor(s.loaded, s.listed, l.defaults.Language)
	if !ok || !keep || l.path == "" || row.Res.Entry.URL != s.url || row.values.Language != lang || row.values.Scanlator != scanlator {
		return
	}
	_ = keepLoaded(library.CachePath(l.path), s.url, row.lang, s.title, s.chapters)
}

// defaultLanguage is the library's default language, as the file holds it now
func (l *libraryState) defaultLanguage() string {
	_, _ = l.refresh(false)
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.defaults.Language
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

// AddLoadedToLibrary adds the loaded series to the library, as AddLibraryEntry does,
// with its language (see languageFor) and scanlator as the entry's own options. Its
// title and count come from the listing, so it isn't probed, unless the language
// can't be told from it.
func (a *App) AddLoadedToLibrary() (LibraryDTO, error) {
	s, ok := a.ctrl.loadedForLibrary()
	if !ok {
		return a.ctrl.lib.snapshot(), uiErr("errors.loadFirst", nil, nil)
	}
	lang, _ := languageFor(s.loaded, s.listed, a.ctrl.lib.defaultLanguage())
	dto, id, err := a.addEntry(s.url, grabber.Settings{Language: lang, Scanlator: s.scanlator})
	if err != nil {
		return dto, err
	}
	a.ctrl.lib.recordLoaded(id, s)
	// a no-op when the cache now has the entry
	a.ctrl.queueProbe(id)

	return a.ctrl.lib.snapshot(), nil
}
