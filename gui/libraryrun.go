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
// summary. Controller.libRun holds the last one; the controller's mu guards
// every field.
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
	// log is the update's own log, apart from the window's
	log []LogLine
	// seriesURL is the series whose lines the log is taking, set by SeriesStart
	seriesURL string
	// panicked is a panic no series owns, set only when no row failed, so the summary counts it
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
	// rs is the series' own progress, nil until its listing opened
	rs       *runState
	fraction float64
	// done and total are the series' chapters ended and left to download, from SeriesProgress
	done, total int
	saved       int
	failed      int
	existing    int
	locked      int
	reason      string
	// reasonMsg is reason as a message the window translates, nil when none
	reasonMsg   *Message
	needsPerson bool
}

// label is the name a row's failure is listed under: its title, else its URL
func (row *libraryRowState) label() string {
	if row.title != "" {
		return row.title
	}
	return row.url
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

// jobProgress is how far a job got: 1 once it ended, else its share of its
// total (a volume's total is volumeScale, its Done the fraction of it)
func jobProgress(j *Job) float64 {
	switch j.State {
	case JobDone, JobFailed, JobSkipped:
		return 1
	}
	if j.Total <= 0 {
		return 0
	}
	return min(1, float64(j.Done)/float64(j.Total))
}

// progress is the share of the series' work done. With a planned count, the
// chapters already on disk are left out of both sides, as they cost no work;
// without one (the Series screen's run), it's the mean of the jobs.
func (r *runState) progress() float64 {
	sum := 0.0
	if r.planned == 0 {
		if len(r.jobs) == 0 {
			return 0
		}
		for _, j := range r.jobs {
			sum += jobProgress(j)
		}
		return sum / float64(len(r.jobs))
	}
	existing, fresh := 0, 0
	for _, j := range r.jobs {
		if j.existing {
			existing++
			continue
		}
		fresh++
		sum += jobProgress(j)
	}
	// jobs can outnumber the plan, so the denominator never drops below them
	denom := max(r.planned-existing, fresh)
	// every planned unit is already on disk: nothing is left to do
	if denom == 0 {
		return 1
	}

	return sum / float64(denom)
}

// progressLocked is the row's fraction: 1 once its series is over, else its
// run's progress. It never goes back, so a job that starts later doesn't lower
// the bar.
func (row *libraryRowState) progressLocked() float64 {
	f := 0.0
	switch {
	case finishedState(row.state):
		f = 1
	case row.rs != nil:
		f = row.rs.progress()
	}
	f = max(f, row.fraction)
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

// summaryLocked is the run's summary as it stands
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
			s.Failures = append(s.Failures, FailureDTO{Label: row.label(), Reason: row.reason, ReasonMsg: row.reasonMsg})
		}
	}
	if r.panicked != nil {
		s.Failed++
		s.Failures = append(s.Failures, FailureDTO{Reason: r.panicked.Text, ReasonMsg: r.panicked})
	}

	return s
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

// planRun reads the file again if it changed, and plans a run over its runnable
// entries (those whose id is in ids, all when empty). Refused when the file
// can't be read, nothing is left to update, or an entry names no folder.
func (l *libraryState) planRun(ids []int) (libraryPlan, error) {
	if l.path == "" {
		return libraryPlan{}, uiErr("errors.libraryNothing", nil, nil)
	}
	view, _ := l.refresh(false)
	if view.Error != nil {
		return libraryPlan{}, uiErr("errors.libraryUnreadable", nil, nil)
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
		entry := core.LibraryEntry{URL: row.Res.Entry.URL, Settings: row.values, Chapters: row.Res.Chapters}
		rs := &libraryRowState{id: row.ID, url: entry.URL, lang: row.lang, state: libQueued}
		// the cache's pins name the files, as the CLI's run does
		if c, ok := cache.Get(entry.URL, row.lang); ok {
			entry.Title, entry.Folder = c.Title, c.Folder
			entry.Source, entry.SourceScanlator = c.Source, c.SourceScanlator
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

// remember records the result of a series in the cache and saves it, reading
// the cache first as the CLI shares the file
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

// UpdateLibrary updates the library's series one after another in the
// background: those whose id is in ids, or all of them when ids is empty.
// attended is for a retry, where a person can pass a check in the browser.
func (c *Controller) UpdateLibrary(ids []int, attended bool) error {
	c.mu.Lock()
	if c.busyLocked() {
		err := c.busyError()
		c.mu.Unlock()
		return err
	}
	// taken before the file is read, so a load or a download can't start meanwhile
	c.lib.running.Store(true)
	c.mu.Unlock()

	plan, err := c.lib.planRun(ids)
	if err != nil {
		c.mu.Lock()
		c.lib.running.Store(false)
		c.mu.Unlock()
		c.kickProbes()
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
	c.mu.Unlock()
	c.emit()

	// as Start does, the browser's visibility is read when it starts; an update
	// nobody watches fails a check at once, and the flag is reset when it ends.
	// A probe in flight holds the browser unattended, so the run waits for it.
	go func() {
		c.awaitProbe()
		browser.SetVisible(plan.visible)
		browser.SetUnattended(!attended)
		c.runLibrary(run, plan, browser.Hold())
	}()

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

// libraryPanicked ends a panicked update: the series that panicked has already
// failed, through SeriesDone, and the rows that never ran are cancelled
func (c *Controller) libraryPanicked(run *libraryRun, reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := msg("log.libraryPanicked", map[string]any{"reason": reason})
	c.libSeries = nil
	c.runLogLocked(run, LogError, m.Text)
	failed := false
	for _, row := range run.rows {
		switch row.state {
		case libChecking, libDownloading:
			row.state = libFailed
			row.reason, row.reasonMsg = m.Text, &m
		case libQueued:
			row.state = libCancelled
		}
		failed = failed || row.state == libFailed
	}
	if !failed {
		run.panicked = &m
	}
}

// finishLibrary ends the run: it releases the browser, resets the unattended
// flag, writes the totals and the summary, and clears the running state
func (c *Controller) finishLibrary(run *libraryRun, release func()) {
	release()
	browser.SetUnattended(false)

	c.mu.Lock()
	c.libSeries = nil
	for _, row := range run.rows {
		if row.state == libQueued {
			row.state = libCancelled
		}
	}
	s := run.summaryLocked()
	c.runLogLocked(run, LogInfo, fmt.Sprintf("library: %d updated, %d up to date, %d failed, %d new files, %d left out",
		s.Updated, s.UpToDate, s.Failed, s.Saved, s.LeftOut))
	run.summary = s
	run.running = false
	c.lib.running.Store(false)
	c.mu.Unlock()

	run.cancel()
	c.emit()
	c.kickProbes()
}

// warnCacheLocked logs a cache save that failed, once per run; the run goes on
// without the cache. Callers hold mu.
func (c *Controller) warnCacheLocked(run *libraryRun, err error) {
	if err == nil || run.cacheWarned {
		return
	}
	run.cacheWarned = true
	c.runLogLocked(run, LogWarn, "couldn't save series.cache.json, the run goes on without it: "+err.Error())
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
		c.runLogLocked(run, LogInfo, "Cancelling: chapters already downloading will finish, no new ones start")
	}
	c.mu.Unlock()
	if first {
		run.cancel()
		c.emit()
	}
}

// runLogLocked adds one of the update's own lines to its log. Callers hold mu.
func (c *Controller) runLogLocked(run *libraryRun, level LogLevel, text string) {
	c.appendRunLocked(run, LogLine{Level: level, Text: text})
}

// appendRunLocked adds a line to a run's log and moves the log's generation.
// Callers hold mu.
func (c *Controller) appendRunLocked(run *libraryRun, line LogLine) {
	run.log = append(run.log, line)
	if len(run.log) > maxLogLines {
		run.log = run.log[len(run.log)-maxLogLines:]
	}
	c.libLogGen++
}

// libraryLogGen counts the changes to the update's log, so a push can skip an unchanged one
func (c *Controller) libraryLogGen() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.libLogGen
}

// libraryLog is a copy of the last update's log lines, nil before the first
func (c *Controller) libraryLog() []LogLine {
	c.mu.Lock()
	defer c.mu.Unlock()
	if run := c.libRun; run != nil {
		return append([]LogLine(nil), run.log...)
	}

	return nil
}

// libraryLogDTO is the log of the last update, empty before the first
func (c *Controller) libraryLogDTO() []LogDTO {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []LogDTO{}
	if run := c.libRun; run != nil {
		for _, l := range run.log {
			out = append(out, LogDTO{Level: logLevelName(l.Level), Text: l.Text})
		}
	}

	return out
}

// libraryRunDTO is the last update as the window shows it, the empty value before the first
func (c *Controller) libraryRunDTO() LibraryRunDTO {
	c.mu.Lock()
	defer c.mu.Unlock()
	dto := LibraryRunDTO{Rows: []LibraryRowDTO{}}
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
			Done:        row.done,
			Total:       row.total,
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

	return dto
}

// libraryStateDTO is the library's part of State: its entries, and the update's
// running and failed series and whether it finished
func (c *Controller) libraryStateDTO() LibraryStateDTO {
	// a phone has no Library, so its State carries none
	if isMobile() {
		return LibraryStateDTO{}
	}
	s := c.lib.stateDTO()
	c.mu.Lock()
	defer c.mu.Unlock()
	s.Running = c.lib.updating()
	if run := c.libRun; run != nil {
		s.Finished = !run.running
		for _, row := range run.rows {
			if row.state == libFailed {
				s.Failed++
			}
		}
	}

	return s
}

// SeriesStart marks the row checking, and routes the series' lines to the update's log
func (e libEvents) SeriesStart(i, n int, entry core.LibraryEntry) {
	c := e.c
	c.mu.Lock()
	e.run.rows[i].state = libChecking
	c.libSeries = e.run
	e.run.seriesURL = entry.URL
	c.runLogLocked(e.run, LogInfo, fmt.Sprintf("[%d/%d] %s", i+1, n, entry.URL))
	c.mu.Unlock()
	c.emit()
}

// SeriesOpened marks the row downloading and gives the series a progress of its
// own: the run's events go to it, and the Series screen's run is left alone
func (e libEvents) SeriesOpened(i int, s *core.Series, p core.SeriesPlan) core.Events {
	c := e.c
	c.mu.Lock()
	row := e.run.rows[i]
	row.title = s.Title
	row.state = libDownloading
	rs := newRunState()
	rs.planned = len(p.Open)
	rs.dupFlags = dupFlags{
		hasDuplicates:      core.HasDuplicateChapterNumbers(p.Open),
		hasGroupDuplicates: core.HasGroupDuplicates(p.Open),
	}
	row.rs = rs
	if len(p.Locked) > 0 {
		c.appendRunLocked(e.run, LogLine{Level: LogWarn, Text: core.LockedMessage(p.Locked)})
	}
	if len(p.Unnumbered) > 0 {
		c.appendRunLocked(e.run, LogLine{Level: LogWarn, Text: core.UnnumberedMessage(len(p.Unnumbered))})
	}
	c.mu.Unlock()
	c.emit()

	return events{c: c, r: rs}
}

// SeriesProgress stores how many of the series' chapters left to download have ended
func (e libEvents) SeriesProgress(i, done, total int) {
	c := e.c
	c.mu.Lock()
	row := e.run.rows[i]
	row.done, row.total = done, total
	c.mu.Unlock()
	c.emit()
}

// SeriesDone sets the row's outcome and records the series in the cache, as the
// CLI does after each series. A cancelled series leaves the cache as it was.
func (e libEvents) SeriesDone(i int, r core.SeriesResult) {
	c, run := e.c, e.run
	c.mu.Lock()
	cancelled := r.Err != nil && run.ctx.Err() != nil && errors.Is(r.Err, run.ctx.Err())
	// the events log the chapters' failures, but a series that never opened, or a
	// download that returned its error, logs nothing else; it's logged while the
	// series is still the update's
	if r.Err != nil && !cancelled && !run.cancelling {
		text, _ := loadMessage(r.Err)
		c.logErrorLocked(text, loadReason(r.Err))
	}
	c.libSeries = nil
	row := run.rows[i]
	row.saved, row.failed, row.existing, row.locked = r.Saved, r.Failed, r.Existing, r.Locked
	if r.Title != "" {
		row.title = r.Title
	}
	row.setOutcomeLocked(r, cancelled)
	c.mu.Unlock()
	c.emit()
	if cancelled {
		return
	}

	// an update that went through clears the entry's probe error
	if r.OK() {
		c.lib.forgetProbe(row.id)
	}
	// url and lang never change after the plan, so they're read without mu
	err := c.lib.remember(row.url, row.lang, r, time.Now())
	c.mu.Lock()
	c.warnCacheLocked(run, err)
	c.mu.Unlock()
	_, _ = c.lib.refresh(false)
}

// UpdateLibrary updates the library's series in the background (see Controller.UpdateLibrary)
func (a *App) UpdateLibrary(ids []int, attended bool) error {
	if isMobile() {
		return uiErr("errors.mobileLibrary", nil, nil)
	}
	return a.ctrl.UpdateLibrary(ids, attended)
}

// CancelLibrary stops the library update from starting its next series
func (a *App) CancelLibrary() {
	if isMobile() {
		return
	}
	a.ctrl.CancelLibrary()
}

// LibraryLog returns the log of the last library update, apart from the window's
func (a *App) LibraryLog() []LogDTO {
	if isMobile() {
		return []LogDTO{}
	}
	return a.ctrl.libraryLogDTO()
}
