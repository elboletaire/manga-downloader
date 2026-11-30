// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
)

// the states of a library row, as the window names them
const (
	libQueued      = "queued"
	libChecking    = "checking"
	libDownloading = "downloading"
	libDone        = "done"
	libUpToDate    = "uptodate"
	libFailed      = "failed"
	libCancelled   = "cancelled"
)

// libraryRun is a library update: its rows in file order, its log and its
// summary. Controller.libRun holds the last one, and every field is guarded by
// the controller's mu.
type libraryRun struct {
	running    bool
	cancelling bool
	attended   bool
	ctx        context.Context
	cancel     context.CancelFunc
	rows       []*libraryRowState
	// dir is the folder the summary opens, leftOut the invalid entries of the file
	dir     string
	leftOut int
	log     []LogLine
	// panicked is set when the update stopped on a panic
	panicked *Message
	// cacheWarned is set by the run's first cache warning, so a cache that can't be saved warns once
	cacheWarned bool
	summary     *LibrarySummaryDTO
}

// libraryRowState is one runnable entry of a run. url and lang are set when the
// run is planned and never change; the rest is guarded by the controller's mu.
type libraryRowState struct {
	id   int
	url  string
	lang string
	// title is the title in use: the cache's pin, then the site's once opened
	title string
	state string
	// rs is the series' own progress, nil until its listing opened. Its events
	// write to it, never to the Series screen's run.
	rs       *runState
	fraction float64
	saved    int
	failed   int
	existing int
	locked   int
	reason   string
	// reasonMsg is reason as a message the window translates, nil when none
	reasonMsg   *Message
	needsPerson bool
}

// libraryPlan is what a run takes from the file: its entries for the core, and
// the rows and the cache keys they go with
type libraryPlan struct {
	entries []core.LibraryEntry
	rows    []*libraryRowState
	leftOut int
	visible bool
	dir     string
	// urls are every URL the file lists, which the cache keeps
	urls []string
}

// libEvents is the core.LibraryEvents of a run
type libEvents struct {
	c   *Controller
	run *libraryRun
}

var _ core.LibraryEvents = libEvents{}

// finishedState reports whether a row's series is over
func finishedState(state string) bool {
	switch state {
	case libDone, libUpToDate, libFailed, libCancelled:
		return true
	}
	return false
}

// newRunState returns an empty run's progress, with its maps made
func newRunState() *runState {
	return &runState{
		byChap:    map[*grabber.Chapter]*Job{},
		failedC:   map[*grabber.Chapter]bool{},
		byVolume:  map[*core.Volume]*Job{},
		listedVol: map[grabber.Filterable]*Job{},
		chapVol:   map[*grabber.Chapter]*Job{},
		fetching:  map[grabber.Filterable]*Job{},
	}
}

// progressLocked is the row's fraction: the chapters its series has finished
// over the ones it has seen so far, 1 once it's done. A chapter that starts
// later lowers that ratio, so the largest fraction shown so far is kept.
func (row *libraryRowState) progressLocked() float64 {
	f := 0.0
	switch {
	case row.state == libDone || row.state == libUpToDate:
		f = 1
	case row.rs != nil && len(row.rs.jobs) > 0:
		finished := 0
		for _, j := range row.rs.jobs {
			switch j.State {
			case JobDone, JobFailed, JobSkipped:
				finished++
			}
		}
		f = float64(finished) / float64(len(row.rs.jobs))
	}
	if f < row.fraction {
		f = row.fraction
	}
	row.fraction = f

	return f
}

// setErrLocked words the reason of a series that failed with err
func (row *libraryRowState) setErrLocked(err error) {
	switch {
	case errors.Is(err, browser.ErrNeedsPerson):
		m := msg("library.reason.needsPerson", nil)
		row.reason, row.reasonMsg, row.needsPerson = m.Text, &m, true
	case errors.Is(err, core.ErrSiteNotRecognised):
		m := msg("library.reason.notRecognised", nil)
		row.reason, row.reasonMsg = m.Text, &m
	default:
		row.reason, row.reasonMsg = err.Error(), messageOf(err)
	}
}

// setOutcomeLocked sets the state and reason of a series that ended with r. A
// cancelled series is not failed: the run was asked to stop.
func (row *libraryRowState) setOutcomeLocked(r core.SeriesResult, cancelled bool) {
	row.reason, row.reasonMsg, row.needsPerson = "", nil, false
	switch {
	case cancelled:
		row.state = libCancelled
	case r.Err != nil:
		row.state = libFailed
		row.setErrLocked(r.Err)
	case r.Failed > 0:
		row.state = libFailed
		m := msg("library.reason.failedChapters", map[string]any{"count": r.Failed})
		row.reason, row.reasonMsg = m.Text, &m
	case r.Saved > 0:
		row.state = libDone
	default:
		row.state = libUpToDate
	}
}

// summaryLocked is the run's summary as it stands. A run that stopped on a
// panic counts as one failed series when no row failed.
func (r *libraryRun) summaryLocked() *LibrarySummaryDTO {
	s := &LibrarySummaryDTO{
		Cancelled: r.cancelling,
		Dir:       r.dir,
		LeftOut:   r.leftOut,
		Failures:  []FailureDTO{},
		FailedIDs: []int{},
	}
	for _, row := range r.rows {
		s.Saved += row.saved
		switch row.state {
		case libDone:
			s.Updated++
		case libUpToDate:
			s.UpToDate++
		case libFailed:
			s.Failed++
			s.FailedIDs = append(s.FailedIDs, row.id)
			label := row.title
			if label == "" {
				label = row.url
			}
			s.Failures = append(s.Failures, FailureDTO{Label: label, Reason: row.reason, ReasonMsg: row.reasonMsg})
		}
	}
	if r.panicked != nil {
		if s.Failed == 0 {
			s.Failed = 1
		}
		s.Failures = append(s.Failures, FailureDTO{Reason: r.panicked.Text, ReasonMsg: r.panicked})
	}

	return s
}

// appendLocked adds a line to the run's log
func (r *libraryRun) appendLocked(line LogLine) {
	r.log = append(r.log, line)
	if len(r.log) > maxLogLines {
		r.log = r.log[len(r.log)-maxLogLines:]
	}
}

// outputDirOf is the folder a run's summary opens: the one its entries share,
// else the defaults'
func outputDirOf(entries []core.LibraryEntry, defaults string) string {
	dir := entries[0].Settings.OutputDir
	for _, e := range entries[1:] {
		if e.Settings.OutputDir != dir {
			return defaults
		}
	}

	return dir
}

// planRun reads the file again if it changed and plans a run over its runnable
// entries: those whose id is in ids, or all of them when ids is empty. It's
// refused when the file can't be read, when nothing is left to update, or when
// an entry names no output folder.
func (l *libraryState) planRun(ids []int) (libraryPlan, error) {
	if l.path == "" {
		return libraryPlan{}, uiErr("errors.libraryNothing", nil, nil)
	}
	view, _ := l.refresh(false)
	if view.Error != nil {
		return libraryPlan{}, uiErr("errors.libraryUnreadable", map[string]any{"reason": view.Error.Reason}, nil)
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	cache := library.LoadCache(library.CachePath(l.path))
	var p libraryPlan
	for _, row := range l.rows {
		p.urls = append(p.urls, row.Res.Entry.URL)
		if len(ids) > 0 && !slices.Contains(ids, row.ID) {
			continue
		}
		if invalidOf(row.Res) != nil {
			p.leftOut++
			continue
		}
		// the view's rule: no folder unless the defaults or the entry name one
		if !l.namesFolder && !ownsKey(row.Res.Entry.Settings, "output-dir") {
			return libraryPlan{}, uiErr("errors.libraryNoFolder", nil, nil)
		}
		entry := core.LibraryEntry{URL: row.Res.Entry.URL, Settings: row.values}
		rs := &libraryRowState{id: row.ID, url: entry.URL, lang: row.lang, state: libQueued}
		// the pins of the cache name the files, as the CLI's run does
		if c, ok := cache.Get(entry.URL, row.lang); ok {
			entry.Title, entry.Folder = c.Title, c.Folder
			rs.title = c.Title
		}
		p.entries = append(p.entries, entry)
		p.rows = append(p.rows, rs)
	}
	if len(p.entries) == 0 {
		return libraryPlan{}, uiErr("errors.libraryNothing", nil, nil)
	}
	p.visible = l.defaults.BrowserVisible
	p.dir = outputDirOf(p.entries, l.defaults.OutputDir)

	return p, nil
}

// remember records the result of a series in the cache and saves it. The cache
// is read again first, as the CLI shares the file, and the caller warns on a
// failed save.
func (l *libraryState) remember(url, language string, r core.SeriesResult, at time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	path := library.CachePath(l.path)
	cache := library.LoadCache(path)
	cache.Record(url, language, r, at)

	return cache.Save(path)
}

// prune drops the cache entries of the URLs the file no longer lists
func (l *libraryState) prune(urls []string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	path := library.CachePath(l.path)
	cache := library.LoadCache(path)
	cache.Prune(urls)

	return cache.Save(path)
}

// UpdateLibrary updates the library's series one after another, in the
// background: those whose id is in ids, or every runnable one when ids is
// empty. attended is set for a retry, when a person can pass a check in the
// browser window; an update is unattended, so a check fails at once. It's
// refused while a load, a download or an update goes.
func (c *Controller) UpdateLibrary(ids []int, attended bool) error {
	c.mu.Lock()
	if c.busyLocked() {
		c.mu.Unlock()
		return errBusy
	}
	// taken before the file is read, so a load or a download can't start meanwhile
	c.lib.running.Store(true)
	c.mu.Unlock()

	plan, err := c.lib.planRun(ids)
	if err != nil {
		c.mu.Lock()
		c.lib.running.Store(false)
		c.mu.Unlock()
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	run := &libraryRun{
		running:  true,
		attended: attended,
		ctx:      ctx,
		cancel:   cancel,
		rows:     plan.rows,
		dir:      plan.dir,
		leftOut:  plan.leftOut,
	}
	c.mu.Lock()
	c.libRun = run
	c.libGen++
	c.mu.Unlock()
	c.emit()

	// as Start does, the browser's visibility is read when it starts; an update
	// nobody watches fails a check at once, and the flag is reset when it ends
	browser.SetVisible(plan.visible)
	browser.SetUnattended(!attended)
	release := browser.Hold()
	go c.runLibrary(run, plan, release)

	return nil
}

// runLibrary is the goroutine of an update: it updates the entries, then ends
// the run however it ends
func (c *Controller) runLibrary(run *libraryRun, plan libraryPlan, release func()) {
	defer func() {
		if p := recover(); p != nil {
			c.libraryPanicked(run, fmt.Sprint(p))
		}
		c.finishLibrary(run, release)
	}()

	core.UpdateLibrary(run.ctx, plan.entries, libEvents{c: c, run: run})
	if err := c.lib.prune(plan.urls); err != nil {
		c.mu.Lock()
		c.warnCacheLocked(run, err)
		c.mu.Unlock()
	}
}

// libraryPanicked records a panic of the run: the series still running fail
// with it, and the summary carries it
func (c *Controller) libraryPanicked(run *libraryRun, reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := msg("log.libraryPanicked", map[string]any{"reason": reason})
	run.panicked = &m
	c.appendMsgLocked(LogError, m)
	for _, row := range run.rows {
		if !finishedState(row.state) {
			row.state = libFailed
			row.reason, row.reasonMsg = m.Text, &m
		}
	}
	c.libGen++
}

// finishLibrary ends the run: it releases the browser, resets the unattended
// flag, writes the totals and the summary, and clears the running state
func (c *Controller) finishLibrary(run *libraryRun, release func()) {
	release()
	browser.SetUnattended(false)

	c.mu.Lock()
	if run.cancelling {
		for _, row := range run.rows {
			if row.state == libQueued {
				row.state = libCancelled
			}
		}
	}
	s := run.summaryLocked()
	c.appendMsgLocked(LogInfo, msg("log.libraryDone", map[string]any{
		"updated": s.Updated, "upToDate": s.UpToDate, "failed": s.Failed, "saved": s.Saved, "leftOut": s.LeftOut,
	}))
	run.summary = s
	run.running = false
	c.lib.running.Store(false)
	c.libGen++
	c.mu.Unlock()

	run.cancel()
	c.emit()
}

// warnCacheLocked logs a cache save that failed, once per run; the run goes on
// without the cache. Callers hold mu.
func (c *Controller) warnCacheLocked(run *libraryRun, err error) {
	if err == nil || run.cacheWarned {
		return
	}
	run.cacheWarned = true
	c.appendMsgLocked(LogWarn, msg("log.libraryCacheFailed", map[string]any{"reason": err.Error()}))
}

// CancelLibrary stops an update from starting its next series: the chapters
// already downloading finish. It's a no-op when no update runs or a cancel
// already happened.
func (c *Controller) CancelLibrary() {
	c.mu.Lock()
	run := c.libRun
	first := run != nil && run.running && !run.cancelling
	if first {
		run.cancelling = true
		c.appendMsgLocked(LogInfo, msg("log.cancelling", nil))
	}
	c.mu.Unlock()
	if first {
		run.cancel()
		c.emit()
	}
}

// libraryRunGen is the update's change counter, and whether an update runs, for the pump
func (c *Controller) libraryRunGen() (uint64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.libGen, c.libRun != nil && c.libRun.running
}

// libraryRunDTO is the last update as the window shows it, the empty value before the first
func (c *Controller) libraryRunDTO() LibraryRunDTO {
	c.mu.Lock()
	defer c.mu.Unlock()
	dto := LibraryRunDTO{Rows: []LibraryRowDTO{}, Log: []LogDTO{}}
	run := c.libRun
	if run == nil {
		return dto
	}
	dto.Running = run.running
	dto.Cancelling = run.running && run.cancelling
	dto.Attended = run.attended
	dto.Total = len(run.rows)
	var sum float64
	for _, row := range run.rows {
		f := row.progressLocked()
		sum += f
		if finishedState(row.state) {
			dto.Done++
		}
		dto.Rows = append(dto.Rows, LibraryRowDTO{
			ID:          row.id,
			Title:       row.title,
			State:       row.state,
			Saved:       row.saved,
			Failed:      row.failed,
			Existing:    row.existing,
			Locked:      row.locked,
			Fraction:    f,
			Reason:      row.reason,
			ReasonMsg:   row.reasonMsg,
			NeedsPerson: row.needsPerson,
		})
	}
	if dto.Total > 0 {
		dto.Fraction = sum / float64(dto.Total)
	}
	if run.summary != nil {
		s := *run.summary
		dto.Summary = &s
	}
	for _, l := range run.log {
		dto.Log = append(dto.Log, LogDTO{Level: logLevelName(l.Level), Text: l.Text, Msg: l.Msg})
	}

	return dto
}

// libraryStateDTO is the library's part of State: its entries, and the update's
// running and failed series and whether it finished
func (c *Controller) libraryStateDTO() LibraryStateDTO {
	s := c.lib.stateDTO()
	c.mu.Lock()
	defer c.mu.Unlock()
	if run := c.libRun; run != nil {
		s.Running = run.running
		s.Finished = !run.running
		for _, row := range run.rows {
			if row.state == libFailed {
				s.Failed++
			}
		}
	}

	return s
}

// SeriesStart marks the row checking and logs the series
func (e libEvents) SeriesStart(i, n int, entry core.LibraryEntry) {
	c := e.c
	c.mu.Lock()
	e.run.rows[i].state = libChecking
	c.appendMsgLocked(LogInfo, msg("log.librarySeries", map[string]any{"index": i + 1, "count": n, "url": entry.URL}))
	c.libGen++
	c.mu.Unlock()
	c.emit()
}

// SeriesOpened marks the row downloading and gives the series a progress of its
// own: the run's events go to it, and the Series screen's run is left alone
func (e libEvents) SeriesOpened(i int, s *core.Series, open, locked grabber.Filterables) core.Events {
	c := e.c
	c.mu.Lock()
	row := e.run.rows[i]
	row.title = s.Title
	row.state = libDownloading
	rs := newRunState()
	rs.dupFlags = dupFlags{
		hasDuplicates:      core.HasDuplicateChapterNumbers(open),
		hasGroupDuplicates: core.HasGroupDuplicates(open),
	}
	row.rs = rs
	if len(locked) > 0 {
		c.appendLogLocked(LogWarn, core.LockedMessage(locked))
	}
	c.libGen++
	c.mu.Unlock()
	c.emit()

	return events{c: c, r: rs}
}

// SeriesDone sets the row's outcome and records the series in the cache, as the
// CLI does after each series. A cancelled series leaves the cache as it was.
func (e libEvents) SeriesDone(i int, r core.SeriesResult) {
	c, run := e.c, e.run
	c.mu.Lock()
	row := run.rows[i]
	row.saved, row.failed, row.existing, row.locked = r.Saved, r.Failed, r.Existing, r.Locked
	if r.Title != "" {
		row.title = r.Title
	}
	cancelled := r.Err != nil && run.ctx.Err() != nil && errors.Is(r.Err, run.ctx.Err())
	row.setOutcomeLocked(r, cancelled)
	c.libGen++
	c.mu.Unlock()
	c.emit()
	if cancelled {
		return
	}

	// url and lang never change after the plan, so they're read without mu
	err := e.c.lib.remember(row.url, row.lang, r, time.Now())
	c.mu.Lock()
	c.warnCacheLocked(run, err)
	c.mu.Unlock()
	_, _ = c.lib.refresh(false)
}

// UpdateLibrary updates the library's series in the background (see Controller.UpdateLibrary)
func (a *App) UpdateLibrary(ids []int, attended bool) error {
	return a.ctrl.UpdateLibrary(ids, attended)
}

// CancelLibrary stops the library update from starting its next series
func (a *App) CancelLibrary() {
	a.ctrl.CancelLibrary()
}
