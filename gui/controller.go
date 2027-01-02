// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/notice"
	"github.com/elboletaire/manga-downloader/packer"
	"github.com/elboletaire/manga-downloader/ranges"
)

// maxLogLines caps the log so a long download can't grow it without bound
const maxLogLines = 2000

// errBusy is returned when an action is refused because a series is loading
// or a download is running
var errBusy = uiErr("errors.busy", nil, nil)

// errLibraryUpdating is what busyError returns while a library update runs
var errLibraryUpdating = uiErr("errors.libraryUpdating", nil, nil)

// LogLevel is the severity of a log line
type LogLevel int

const (
	LogInfo LogLevel = iota
	LogWarn
	LogError
)

// LogLine is one entry of the log, in English as the CLI's output is. The
// fields after Text are kept for the bug report only, not sent to the window.
type LogLine struct {
	Level LogLevel
	Text  string
	// reason is an error's own message, without the lead Text puts before it
	reason string
	// series is the URL of the series the line is about, when it has one
	series string
}

// JobState is where a chapter's download is
type JobState int

const (
	// JobDownloading is a chapter whose pages are being fetched
	JobDownloading JobState = iota
	// JobArchiving is a chapter whose pages are all downloaded and being packed
	JobArchiving
	// JobDone is a chapter that was packed (or, in bundle mode, the bundle)
	JobDone
	// JobFailed is a chapter that couldn't be fetched, downloaded or packed
	JobFailed
	// JobSkipped is a chapter whose pages were all excluded by --skip-pages, or
	// whose file is already in the output folder (--skip-existing)
	JobSkipped
	// JobFetching is a chapter whose page list is being fetched, before any
	// page is known
	JobFetching
)

// Job is the progress of one chapter. In bundle mode there's a single Job for
// the whole bundle, whose Total counts each page's download and archive steps
// (core.DownloadWeight and core.ArchiveWeight, as the CLI's bar does), and with
// volumes one per volume, whose Done is core.VolumeProgress out of a fixed
// Total of volumeScale (its pages aren't known until it's packed).
type Job struct {
	Title string
	// TitleMsg, StatusMsg and ReasonMsg are the texts the GUI wrote, as
	// messages for the window; they sit beside the English Title, Status and Reason
	TitleMsg *Message
	// Tags is the release's language and group (" [en] [Alpha]"), kept apart
	// from Title so a narrow row truncates the title and keeps them
	Tags      string
	Number    float64
	Total     int64
	Done      int64
	State     JobState
	Reason    string
	ReasonMsg *Message
	// Status is the bundle's or the volume's phase ("Downloading
	// <chapter>", "Creating bundle..."); unused for single chapters
	Status    string
	StatusMsg *Message
	// Volume is set on the row of a volume
	Volume bool
	// File is the row's file in the summary's Dir, saved or already there
	File string
	// existing is set when the file was already there, so the job cost no work
	existing bool
}

// setTitle, setStatus and setReason set a row's text the GUI wrote, with its message
func (j *Job) setTitle(m Message)  { j.Title, j.TitleMsg = m.Text, &m }
func (j *Job) setStatus(m Message) { j.Status, j.StatusMsg = m.Text, &m }
func (j *Job) setReason(m Message) { j.Reason, j.ReasonMsg = m.Text, &m }

// setReasonErr sets a reason from an error: a shared one the window translates
// keeps its message, any other shows as its text
func (j *Job) setReasonErr(err error) {
	if m := messageOf(err); m != nil {
		j.setReason(*m)
		return
	}
	j.Reason, j.ReasonMsg = err.Error(), nil
}

// clearStatus ends the row's phase
func (j *Job) clearStatus() { j.Status, j.StatusMsg = "", nil }

// RunInfo describes the run in progress, or the last one
type RunInfo struct {
	// Chapters is how many chapters the run was started with
	Chapters int
	Bundle   bool
	// Volumes is set when the run packs one file per volume
	Volumes bool
	// Parts is set on a volumes run that merges each chapter's parts
	Parts bool
	// Rows is how many progress rows the run ends up with: one per chapter,
	// one for a bundle, or one per volume plus one per chapter outside them
	Rows int
}

// Summary is what a finished run produced
type Summary struct {
	Dir       string
	Cancelled bool
	// Saved counts chapters written to disk (or, in bundle mode, kept for the
	// bundle, and with volumes, kept for their volume)
	Saved int
	// Volumes counts the volume files written
	Volumes int
	// Parts is set when those files are chapters with their parts merged
	Parts bool
	// Bundled is set in bundle mode, where Bundle is the bundle's filename
	// (empty when none was written)
	Bundled bool
	Bundle  string
	// Files are the names of the files the run saved, in Dir: each chapter's
	// or volume's file, or the bundle's (what ShareLast shares)
	Files []string
	// ExistingFiles are the names, in Dir, of the files the run skipped because
	// they were already there
	ExistingFiles []string
	Skipped       int
	// Existing counts the chapters left out because their file was already in
	// the output folder (--skip-existing), kept apart from Skipped; a bundle
	// that was already there counts all its chapters
	Existing int
	Failures []Failure
	// Err is a bundle packing error
	Err error
}

// Failure is a summary line: the release or volume it's about (Label, "" for
// none) and Reason, with ReasonMsg when the window words the reason itself.
type Failure struct {
	Label     string
	Reason    string
	ReasonMsg *Message
}

// newFailure is a failure of label whose reason is err, keeping the message of
// a shared error the window translates
func newFailure(label string, err error) Failure {
	return Failure{Label: label, Reason: err.Error(), ReasonMsg: messageOf(err)}
}

// windowFailure is a failure of label worded by the window: m is its message
func windowFailure(label string, m Message) Failure {
	return Failure{Label: label, Reason: m.Text, ReasonMsg: &m}
}

// runStats collects what the events report during a run, for the summary
type runStats struct {
	saved    int
	volumes  int
	skipped  int
	existing int
	files    []string
	// existingFiles are the files skipped because they were already there
	existingFiles []string
	failures      []Failure
}

// runState is the progress of one run: the rows the Series screen shows and
// the summary it ends with. The events write to the runState their run was
// started with; Controller.cur is the current or last one.
type runState struct {
	runinfo RunInfo
	rng     string
	jobs    []*Job
	byChap  map[*grabber.Chapter]*Job
	bundle  *Job
	failedC map[*grabber.Chapter]bool
	// the rows of the volumes, by volume, by listed chapter (for a failed
	// fetch) and by fetched chapter
	byVolume  map[*core.Volume]*Job
	listedVol map[grabber.Filterable]*Job
	chapVol   map[*grabber.Chapter]*Job
	// fetching holds the rows of the chapters whose page list is being
	// fetched, by listed chapter, until Fetched moves them to byChap
	fetching map[grabber.Filterable]*Job
	// planned counts the units a library series takes (a volume is one), 0
	// when no run planned it; see progressLocked
	planned int
	stats   runStats
	summary *Summary
	dupFlags
}

// dupFlags tell which releases of a list repeat a chapter number, so their
// labels name the language and group. The Controller holds the loaded series'
// flags, and each run its own copies, as a run downloads the series it started with.
type dupFlags struct {
	hasDuplicates      bool
	hasGroupDuplicates bool
}

// Controller holds the state of the app and runs the core flow. It knows
// nothing about the window toolkit: the window reads its state through the
// getters and is told about changes through notify, which is called from any
// goroutine and must not call back into the controller.
//
// Every mutation happens under mu; getters return copies, so the view never
// shares memory with the event goroutines.
type Controller struct {
	notify func()
	// identify finds the site for a URL; core.Identify, replaced in tests
	identify func(url string, s *grabber.Settings) (grabber.Site, []error)
	// onKick, when set, runs at the start of kickProbes. Tests only.
	onKick func()
	// closeBrowser is browser.Close, replaced in tests
	closeBrowser func()
	// needsVisible is browser.NeedsVisible, and bringToFront
	// browser.BringToFront, replaced in tests
	needsVisible func(url string) bool
	bringToFront func()
	// closing tracks a browser close running in the background (see Clear),
	// which loads wait for rather than meet a browser going away
	closing sync.WaitGroup
	// filterChange is set by BeginLoad when a load changes only the filters of
	// the URL loaded last; load() reads and clears it (see listingFor)
	filterChange bool

	mu sync.Mutex
	// settings is the one pointer the site and core read their settings
	// through, so it's replaced (not mutated) by Load, and mutated by
	// Configure only while nothing is running
	settings *grabber.Settings
	// noVolumesRun is set while a run packs one file per chapter from a Volumes
	// box of "no": its settings hold the empty value for the download, which
	// Settings reads as the auto spec Pack as stands for
	noVolumesRun bool

	url     string
	series  *core.Series
	loading bool
	running bool
	// cancelling is set once a run has been asked to stop, so repeated
	// cancels log once
	cancelling bool
	selected   []bool
	// linked is the position of the release the loaded URL names (a chapter or
	// volume link), -1 when it names none or the list doesn't hold it
	linked int
	// the duplicate flags of the loaded list (see dupFlags)
	dupFlags
	// loadedLanguage and loadedScanlator are the filters the list was fetched
	// with, which Configure can make stale
	loadedLanguage  string
	loadedScanlator string
	// listings are the unfiltered listings of the session's loads, which a
	// filter change is served from (see listingFor)
	listings listingCache
	// languages and scanlators are the filter options of the site of the last
	// load, nil for each one it doesn't list. They outlive a failed load, so
	// its filters can still be changed.
	languages  *grabber.FilterOptions
	scanlators *grabber.FilterOptions

	// loadErr is the last load's error, which the view shows under the URL
	loadErr error
	// volumesText is the Volumes box, starting empty on each load ("" is the
	// site's own volumes). siteVolumes is those volumes as ranges, "" when they
	// can't be written so; listedVolumes counts the volumes the site lists.
	volumesText   string
	siteVolumes   string
	listedVolumes int
	// update is the newer release the update check found, nil when none
	update *Update
	// updateChecking is set while an update check runs (see claimUpdateCheck), so
	// two checks don't start at once
	updateChecking bool
	// prefs are the app-only preferences, outside settings (see PrefsDTO)
	prefs PrefsDTO
	// systemLocale is the system's locale, as the window reported it, normalized (see SetSystemLocale)
	systemLocale string
	// attention is the browser window waiting for the user (a check to pass
	// there), nil when none is or the user dismissed it
	attention *browser.Attention
	// selGen and logGen count changes to the selection and the log, so a view
	// that pushes state can skip re-sending either when it hasn't moved
	selGen uint64
	logGen uint64

	cancel context.CancelFunc
	// cur is the current or last run's progress, never nil (see runState)
	cur *runState
	log []LogLine
	// lib is the library the window shows, read from its own file (see libraryState)
	lib *libraryState
	// libRun is the last library update (see libraryRun), nil before the first;
	// libSeries is the update whose series is being worked on, its lines' log
	libRun    *libraryRun
	libSeries *libraryRun
	// libLogGen counts the changes to the update's log
	libLogGen uint64
	// probing is set while a library probe runs (see probeQueue); probeIdle is
	// signalled when it ends, and what waits on it (awaitProbe) waits on mu
	probing   bool
	probeIdle *sync.Cond
	// closingBrowser counts the Clears whose browser is still closing: no probe
	// starts meanwhile (see nextProbe)
	closingBrowser int
	// keepRun is called with true when a run starts and false when it ends; the
	// App sets it on mobile (see keepRunning), nil elsewhere
	keepRun func(on bool)
}

// busyLocked reports whether a load, a download or a library update is going:
// they exclude each other. Callers hold mu.
func (c *Controller) busyLocked() bool {
	return c.loading || c.running || c.lib.updating()
}

// Busy reports whether a load, a Series download or a library update is going
func (c *Controller) Busy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.busyLocked()
}

// busyError is the refusal of an action while something runs: the update's own
// while one runs, else errBusy. It reads only atomic state, so callers may hold mu.
func (c *Controller) busyError() error {
	if c.lib.updating() {
		return errLibraryUpdating
	}
	return errBusy
}

// NewController returns a controller that works on its own copy of settings
// and routes the library's warnings into its log.
func NewController(settings *grabber.Settings, notifyFn func()) *Controller {
	if notifyFn == nil {
		notifyFn = func() {}
	}
	c := &Controller{
		notify:       notifyFn,
		identify:     core.Identify,
		closeBrowser: browser.Close,
		needsVisible: browser.NeedsVisible,
		bringToFront: browser.BringToFront,
		settings:     settings,
		prefs:        defaultPrefs(),
		linked:       -1,
		cur:          &runState{},
	}
	c.lib = newLibraryState(func() { c.emit() })
	c.probeIdle = sync.NewCond(&c.mu)
	notice.SetHandler(func(level notice.Level, msg string) {
		lvl := LogInfo
		if level == notice.LevelWarn {
			lvl = LogWarn
		}
		c.addNotice(lvl, msg)
	})
	browser.SetAttentionHandler(c.onAttention)
	return c
}

// onAttention keeps the browser's attention requests, which the view shows
// over the window until the page renders or its load ends
func (c *Controller) onAttention(a browser.Attention) {
	c.mu.Lock()
	if a.Active {
		c.attention = &a
		c.appendLogLocked(LogWarn, alertMessage(a).Text)
	} else {
		c.attention = nil
	}
	c.mu.Unlock()
	c.emit()
}

// BrowserAlert is the alert of the browser window waiting for the user, nil
// when none is
func (c *Controller) BrowserAlert() *Message {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.attention == nil {
		return nil
	}
	m := alertMessage(*c.attention)
	return &m
}

// alertMessage is the browser's alert, in English as browser.Attention words it
func alertMessage(a browser.Attention) Message {
	if a.Browser != "" {
		return msg("browser.alertNamed", map[string]any{"browser": a.Browser, "host": a.Host})
	}
	return msg("browser.alert", map[string]any{"host": a.Host})
}

// DismissBrowserAlert hides the alert; the window stays open, and the load
// goes on waiting for it
func (c *Controller) DismissBrowserAlert() {
	c.mu.Lock()
	had := c.attention != nil
	c.attention = nil
	c.mu.Unlock()
	if had {
		c.emit()
	}
}

// ShowBrowser brings the browser window to the front again
func (c *Controller) ShowBrowser() {
	c.bringToFront()
}

// BrowserVisibleAuto reports whether the browser opens visible on its own for
// the site of the URL loaded: the site needs it (declared by its grabber, or
// escalated earlier in this session), whatever the option says
func (c *Controller) BrowserVisibleAuto() bool {
	c.mu.Lock()
	url := c.url
	c.mu.Unlock()
	return url != "" && c.needsVisible(url)
}

// emit tells the view something changed. Callers must not hold mu.
func (c *Controller) emit() { c.notify() }

// addLog appends a line and notifies. Callers must not hold mu.
func (c *Controller) addLog(level LogLevel, text string) {
	c.mu.Lock()
	c.appendWindowLocked(LogLine{Level: level, Text: text})
	c.mu.Unlock()
	c.emit()
}

// addNotice logs a notice of core or the browser, which goes to the log of the
// library series being worked on, if any
func (c *Controller) addNotice(level LogLevel, text string) {
	c.mu.Lock()
	// the notices of a probe, which core and the browser raise, go nowhere: they're
	// neither the Series screen's nor an update's
	if c.probing {
		c.mu.Unlock()
		return
	}
	c.appendLineLocked(LogLine{Level: level, Text: text})
	c.mu.Unlock()
	c.emit()
}

// appendLogLocked adds an English line to the log of the library series being
// worked on, else to the window's log
func (c *Controller) appendLogLocked(level LogLevel, text string) {
	c.appendLineLocked(LogLine{Level: level, Text: text})
}

// logErrorLocked logs a failed step with its error alone as reason, and the
// series it's about, so the bug report can name them without the lead
func (c *Controller) logErrorLocked(text, reason string) {
	series := c.url
	if c.libSeries != nil {
		series = c.libSeries.seriesURL
	}
	c.appendLineLocked(LogLine{Level: LogError, Text: text, reason: reason, series: series})
}

// appendLineLocked adds a line to the log of the library series being worked
// on, else to the window's log
func (c *Controller) appendLineLocked(line LogLine) {
	if c.libSeries != nil {
		c.appendRunLocked(c.libSeries, line)
		return
	}
	c.appendWindowLocked(line)
}

// appendWindowLocked adds a line to the window's log
func (c *Controller) appendWindowLocked(line LogLine) {
	c.logGen++
	c.log = append(c.log, line)
	if len(c.log) > maxLogLines {
		c.log = c.log[len(c.log)-maxLogLines:]
	}
}

// Configure applies fn to the settings. It's refused while a series loads or
// a download runs, so the goroutines reading the settings never see a write.
func (c *Controller) Configure(fn func(*grabber.Settings)) error {
	c.mu.Lock()
	if c.busyLocked() {
		c.mu.Unlock()
		return c.busyError()
	}
	fn(c.settings)
	c.mu.Unlock()
	c.emit()
	return nil
}

// Settings returns a copy of the current settings
func (c *Controller) Settings() grabber.Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := *c.settings
	if c.noVolumesRun {
		s.Volumes = core.VolumesAuto
	}
	return s
}

// Prefs returns a copy of the app-only preferences
func (c *Controller) Prefs() PrefsDTO {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.prefs
}

// SetPrefs applies fn to the preferences. Unlike Configure it's never refused,
// as the preferences don't change a load or a run.
func (c *Controller) SetPrefs(fn func(*PrefsDTO)) {
	c.mu.Lock()
	fn(&c.prefs)
	c.mu.Unlock()
	c.emit()
}

// Load identifies the site for url and fetches its title and chapter list.
// It replaces any loaded series and its selection.
func (c *Controller) Load(url string) error {
	if err := c.BeginLoad(url); err != nil {
		return err
	}
	_, err := c.FinishLoad(url)
	return err
}

// BeginLoad marks a load as started, synchronously, so the view can disable
// its controls before the slow part (FinishLoad) runs on another goroutine.
func (c *Controller) BeginLoad(url string) error {
	c.mu.Lock()
	if c.busyLocked() {
		c.mu.Unlock()
		return c.busyError()
	}
	c.beginLoadLocked(url)
	c.mu.Unlock()
	c.emit()
	return nil
}

// ConfigureLoad is Configure then BeginLoad in one step, so the window never shows a
// picked filter as not applied.
func (c *Controller) ConfigureLoad(fn func(*grabber.Settings), url string) error {
	c.mu.Lock()
	if c.busyLocked() {
		c.mu.Unlock()
		return c.busyError()
	}
	fn(c.settings)
	c.beginLoadLocked(url)
	c.mu.Unlock()
	c.emit()
	return nil
}

// beginLoadLocked starts a load of url with the settings as they are now. The
// caller holds mu and has checked that nothing is loading or running.
func (c *Controller) beginLoadLocked(url string) {
	c.loading = true
	c.loadErr = nil
	// a fresh settings pointer: the previous series keeps its own, and no
	// Configure can run while this load reads it
	s := new(grabber.Settings)
	*s = *c.settings
	c.settings = s
	// a load of the URL of the last one with other filters is a filter change:
	// it's served from the listings it can be (see listingFor). Any other load
	// is an explicit reload, which fetches.
	c.filterChange = url == c.url && (s.Language != c.loadedLanguage || s.Scanlator != c.loadedScanlator)
	c.url = url
}

// abortLoad ends a load that panicked, so the window isn't left locked
// waiting for it. It's the same outcome as FinishLoad failing.
func (c *Controller) abortLoad(err error) {
	c.mu.Lock()
	c.loading = false
	c.loadErr = err
	c.logLoadErrLocked(err)
	c.series = nil
	c.linked = -1
	c.selected = nil
	c.selGen++
	c.mu.Unlock()
	c.emit()
	c.kickProbes()
}

// logLoadErrLocked logs a failed load's error, so the log's Copy carries it too.
// The caller holds mu.
func (c *Controller) logLoadErrLocked(err error) {
	if err == nil {
		return
	}
	text, _ := loadMessage(err)
	c.logErrorLocked(text, loadReason(err))
}

// FinishLoad does the work BeginLoad started. Call it exactly once after a
// successful BeginLoad. The title is this load's own, "" when it failed.
func (c *Controller) FinishLoad(url string) (string, error) {
	c.mu.Lock()
	s := c.settings
	c.mu.Unlock()

	// a browser still closing after Clear would fail the load
	c.closing.Wait()
	// a probe holds the browser unattended while it runs
	c.awaitProbe()
	// the browser's visibility is read when it starts, and loading a site
	// may be what starts it
	browser.SetVisible(s.BrowserVisible)
	// the kick is registered first, so it runs after the release on every path;
	// a probe that starts earlier meets browser.start's no-window guard
	defer c.kickProbes()
	release := browser.Hold()
	defer release()
	err := c.load(url, s)

	c.mu.Lock()
	c.loading = false
	c.loadErr = err
	c.logLoadErrLocked(err)
	if err != nil {
		c.series = nil
		c.linked = -1
		c.selected = nil
		c.selGen++
	}
	// read before the lock goes, so a later load can't answer for this one
	var title string
	if c.series != nil {
		title = c.series.Title
	}
	c.mu.Unlock()
	c.emit()
	return title, err
}

func (c *Controller) load(url string, s *grabber.Settings) error {
	// the filter change BeginLoad recorded is taken here, so it never bleeds
	// into a later load. A Refilterable site of the loaded series is reused on a
	// filter change that isn't cached, as it filters what it already fetched.
	c.mu.Lock()
	filterChange := c.filterChange
	c.filterChange = false
	var reuse grabber.Site
	if filterChange && c.series != nil {
		if _, ok := c.series.Site.(grabber.Refilterable); ok {
			reuse = c.series.Site
		}
	}
	c.mu.Unlock()

	listing, site, err := c.listingFor(url, s, reuse, filterChange)
	if site == nil {
		c.mu.Lock()
		c.languages, c.scanlators = nil, nil
		c.mu.Unlock()
		return err
	}

	var series *core.Series
	if err == nil {
		series, err = listing.Series(s)
	}
	if err != nil {
		// the reload gets the listing of its own filters (dropUnmatchedFilters'
		// settings): cached when the listing of the URL is, else fetched again
		// (the failed site may have read its filters), unless it's Refilterable
		if reload, dropLanguage := c.dropUnmatchedFilters(site, s, err); reload {
			// the site keeps the pointer it's identified with, and Configure
			// changes c.settings: a copy would leave the download ignoring
			// later option changes. So the language is cleared in place just
			// for the retry (nothing else touches s while a load runs).
			typed := s.Language
			if dropLanguage {
				c.mu.Lock()
				s.Language = ""
				c.mu.Unlock()
			}
			var retryReuse grabber.Site
			if _, ok := site.(grabber.Refilterable); ok {
				retryReuse = site
			}
			retry, retrySite, retryErr := c.listingFor(url, s, retryReuse, true)
			if retrySite != nil {
				site, err, series = retrySite, retryErr, nil
				if err == nil {
					series, err = retry.Series(s)
				}
			}
			if dropLanguage {
				c.mu.Lock()
				s.Language = typed
				c.mu.Unlock()
			}
		}
	}

	// the options are kept whether or not the load worked; a series already
	// carries them, and asking the site again costs requests
	var languages, scanlators *grabber.FilterOptions
	if series != nil {
		languages, scanlators = series.Languages, series.Scanlators
	} else {
		languages, scanlators = core.FilterOptionsOf(site, err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.languages, c.scanlators = languages, scanlators
	// a value typed in another case takes the site's spelling, so the options
	// saved, the loaded filters and the selector all agree on it
	s.Language = listedSpelling(s.Language, languages)
	s.Scanlator = listedSpelling(s.Scanlator, scanlators)
	// a language dropped for this load on a site that lists none is recorded as
	// typed: no selector shows it, and the field would read as stale otherwise
	c.loadedLanguage = s.Language
	c.loadedScanlator = s.Scanlator
	if err != nil {
		return err
	}
	c.series = series
	c.selGen++
	c.selected = make([]bool, len(series.Chapters))
	// a chapter or volume link lands on the release it names: it starts
	// selected, packed as Pack as says like any selection
	linked := series.Linked
	c.linked = linked
	c.hasDuplicates = core.HasDuplicateChapterNumbers(series.Chapters)
	c.hasGroupDuplicates = core.HasGroupDuplicates(series.Chapters)
	c.siteVolumes = core.SiteVolumes(series.Chapters)
	c.listedVolumes = core.ListedVolumes(series.Chapters)
	c.volumesText = ""
	c.resetResultsLocked()
	c.appendLogLocked(LogInfo, fmt.Sprintf("Loaded %s: %s", series.Title, chaptersText(len(series.Chapters))))
	switch {
	case linked >= 0:
		c.selected[linked] = true
		c.appendLogLocked(LogInfo, fmt.Sprintf("Selected %s, the one the link names", c.releaseLabel(series.Chapters[linked])))
	case series.LinkMissing:
		c.appendLogLocked(LogWarn, "The chapter or volume the link names isn't in this list (another language or group, or locked?), so nothing is selected")
	}
	return nil
}

// listingFor returns the unfiltered listing of url and its site, nil when no site
// matches. With useCache, a listing cached for the URL, language (and group for a
// ScanlatorLister) is reused. The site comes back even on a fetch error.
func (c *Controller) listingFor(url string, s *grabber.Settings, reuse grabber.Site, useCache bool) (*core.Listing, grabber.Site, error) {
	c.mu.Lock()
	if useCache {
		if listing := c.listings.get(url, s); listing != nil {
			c.mu.Unlock()
			setSiteSettings(listing.Site, s)
			return listing, listing.Site, nil
		}
	} else {
		// an explicit reload replaces what the URL had cached, even when it fails
		c.listings.drop(url, s)
	}
	c.mu.Unlock()

	site := reuse
	if site != nil {
		setSiteSettings(site, s)
	} else {
		var siteErrs []error
		site, siteErrs = c.identify(url, s)
		for _, err := range siteErrs {
			c.addLog(LogWarn, "site check: "+err.Error())
		}
		if site == nil {
			// a browser-only site on a phone: "not recognised" would blame the URL
			if err := errors.Join(siteErrs...); errors.Is(err, browser.ErrMobileNoBrowser) {
				return nil, nil, browser.ErrMobileNoBrowser
			}
			// only when every grabber read the page and declined: a failed read could be the site
			var cause error
			if len(siteErrs) == 0 {
				cause = core.ErrSiteNotRecognised
			}
			return nil, nil, uiErr("errors.siteUnknown", nil, cause)
		}
	}

	listing, err := core.Fetch(site)
	if err != nil {
		return nil, site, err
	}
	c.mu.Lock()
	c.listings.put(url, s, listing)
	c.mu.Unlock()

	return listing, site, nil
}

// setSiteSettings points a site at the settings it reads from, as the
// settings pointer changes on each load
func setSiteSettings(site grabber.Site, s *grabber.Settings) {
	if su, ok := site.(interface{ SetSettings(*grabber.Settings) }); ok {
		su.SetSettings(s)
	}
}

// resetResultsLocked forgets the last run's jobs and summary, so the previous
// series' results don't show next to a new title. The caller holds c.mu.
func (c *Controller) resetResultsLocked() {
	c.cur = &runState{}
}

// dropUnmatchedFilters handles a load that found nothing for a filter the
// series doesn't have, which the window would otherwise just fail on: each
// such filter is reset to its fallback (see unmatchedFallback) and logged, and
// whether to reload is returned, and whether to do so without the language. It
// only looks at errors that mean "no chapters for this filter": a network
// failure keeps the value.
//
// A language on a site that lists none is dropped for this load only: the
// saved language stays, for the other sites that take it. The caller clears it
// on the shared settings for the reload only and puts it back. Such a site can't say which languages it has, so only
// a NoChaptersError with no scanlator to blame is taken as the language's
// doing: a scanlator the site lists, or none, can't have emptied the list. A
// typed scanlator it doesn't list is reset instead, so the language is kept.
func (c *Controller) dropUnmatchedFilters(site grabber.Site, s *grabber.Settings, err error) (reload, dropLanguage bool) {
	var noChapters *core.NoChaptersError
	var chaptersErr *core.ChaptersError
	var unavailable *grabber.UnavailableFilterError
	// a site that picks the filter while fetching the title fails there
	// instead, with an error of its own
	rejected := errors.As(err, &unavailable)
	if !errors.As(err, &noChapters) && !errors.As(err, &chaptersErr) && !rejected {
		return false, false
	}

	languages, scanlators := core.FilterOptionsOf(site, err)
	// s is the settings the controller holds, so the typed values are read
	// before they're overwritten
	typedLanguage, typedScanlator := s.Language, s.Scanlator
	language, languageReset := unmatchedFallback(typedLanguage, languages)
	scanlator, scanlatorReset := unmatchedFallback(typedScanlator, scanlators)
	scanlatorCleared := typedScanlator == "" || typedScanlator == grabber.FilterAll || listsValue(scanlators, typedScanlator)
	languageDropped := !languageReset && !listsValues(languages) && (noChapters != nil || (rejected && unavailable.Filter == "language")) &&
		typedLanguage != "" && typedLanguage != grabber.FilterAll && scanlatorCleared
	if !languageReset && !scanlatorReset && !languageDropped {
		return false, false
	}

	c.mu.Lock()
	if languageReset {
		c.settings.Language = language
	}
	if scanlatorReset {
		c.settings.Scanlator = scanlator
	}
	c.mu.Unlock()
	if languageReset {
		c.addLog(LogInfo, fallbackLine("language", typedLanguage, language))
	}
	if scanlatorReset {
		c.addLog(LogInfo, fallbackLine("group", typedScanlator, scanlator))
	}

	if languageDropped {
		c.addLog(LogInfo, fallbackLine("language", typedLanguage, ""))
	}

	return true, languageDropped
}

// listsValue reports whether the site offers value for a filter, ignoring case
func listsValue(options *grabber.FilterOptions, value string) bool {
	if !listsValues(options) {
		return false
	}
	for _, v := range options.Values {
		if strings.EqualFold(v, value) {
			return true
		}
	}

	return false
}

// unmatchedFallback is what a typed filter value falls back to when the series
// doesn't offer it: "all" where the site takes it, the site's Current value
// otherwise, and no filter ("") when it has neither. reset is false when
// there's nothing to fall back from: no value, "all" itself, a site that lists
// nothing, or a value the series does offer.
func unmatchedFallback(value string, options *grabber.FilterOptions) (fallback string, reset bool) {
	if value == "" || value == grabber.FilterAll || !listsValues(options) {
		return "", false
	}
	if listsValue(options, value) {
		return "", false
	}
	if options.All {
		return grabber.FilterAll, true
	}

	return options.Current, true
}

// listsValues reports whether the site offers any value for a filter: the
// selector isn't shown otherwise (see newFilter), so nothing can be matched
func listsValues(options *grabber.FilterOptions) bool {
	return options != nil && len(options.Values) > 0
}

// fallbackLine is the log line for a filter that was reset, naming what
// the load went on with instead. kind is "language" or "group".
func fallbackLine(kind, value, fallback string) string {
	name := "language"
	if kind == "group" {
		name = "scanlation group"
	}
	subject := fmt.Sprintf("%s \"%s\" isn't in this series", name, value)
	switch fallback {
	case grabber.FilterAll:
		return subject + ", loading all of them instead"
	case "":
		return subject + ", loading no filter instead"
	default:
		return fmt.Sprintf("%s, loading \"%s\" instead", subject, fallback)
	}
}

// chaptersText counts chapters for the log, as "1 chapter" or "3 chapters"
func chaptersText(n int) string {
	if n == 1 {
		return "1 chapter"
	}

	return fmt.Sprintf("%d chapters", n)
}

// Filter is what a filter's selector offers for the loaded series
type Filter struct {
	// Values are the values the site lists for the filter
	Values []string
	// All is set when the site also takes "all" (every value, mixed)
	All bool
	// Selected is the value the loaded list shows: the one it was loaded with,
	// or else what the site shows by default (see selectedFilter)
	Selected string
}

// Filters returns the language and scanlator selectors: nil for a filter the
// site doesn't list, or when no site was identified
func (c *Controller) Filters() (language, scanlator *Filter) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var chapters grabber.Filterables
	if c.series != nil {
		chapters = c.series.Chapters
	}

	language = newFilter(c.languages, selectedFilter(c.loadedLanguage, c.languages, commonLanguage(chapters)))
	scanlator = newFilter(c.scanlators, selectedFilter(c.loadedScanlator, c.scanlators, ""))

	return language, scanlator
}

// newFilter builds the selector of one filter, nil when the site doesn't list it
func newFilter(options *grabber.FilterOptions, selected string) *Filter {
	if options == nil || len(options.Values) == 0 {
		return nil
	}

	return &Filter{
		Values:   append([]string(nil), options.Values...),
		All:      options.All,
		Selected: selected,
	}
}

// listedSpelling returns the spelling the site lists value under when it
// matches one ignoring case ("delta" is "Delta"), value itself otherwise
func listedSpelling(value string, options *grabber.FilterOptions) string {
	if options == nil {
		return value
	}
	for _, v := range options.Values {
		if strings.EqualFold(v, value) {
			return v
		}
	}

	return value
}

// selectedFilter is the value the loaded list shows for one filter. A value
// the list was loaded with is what it shows, in the site's spelling. With none,
// the site's default shows: Current when the site has one, else the language
// every chapter shares (sites whose default is one language, like "en"), else
// every value when the site takes "all". uniform is commonLanguage, or "" for a
// filter whose chapters don't say.
func selectedFilter(loaded string, options *grabber.FilterOptions, uniform string) string {
	switch {
	case loaded != "" || options == nil:
		return listedSpelling(loaded, options)
	case options.Current != "":
		return options.Current
	case uniform != "":
		return uniform
	case options.All:
		return grabber.FilterAll
	}

	return ""
}

// commonLanguage returns the language every chapter reports, "" when they
// differ or don't report one
func commonLanguage(chapters grabber.Filterables) string {
	lang := ""
	for i, chap := range chapters {
		l, ok := chap.(interface{ GetLanguage() string })
		if !ok {
			return ""
		}
		if i == 0 {
			lang = l.GetLanguage()
		} else if l.GetLanguage() != lang {
			return ""
		}
	}

	return lang
}

// Clear forgets the loaded series: its URL, title, chapters, selection, the
// outcome of its load and the last run's results (the Activity tab), so the
// window starts from nothing. The options and the log stay. It's refused while a
// series loads or a download runs.
func (c *Controller) Clear() error {
	c.mu.Lock()
	if c.busyLocked() {
		c.mu.Unlock()
		return c.busyError()
	}
	c.url = ""
	c.series = nil
	c.linked = -1
	c.selected = nil
	c.selGen++
	c.hasDuplicates = false
	c.hasGroupDuplicates = false
	c.volumesText, c.siteVolumes, c.listedVolumes = "", "", 0
	c.languages, c.scanlators = nil, nil
	c.loadedLanguage, c.loadedScanlator = "", ""
	// the sites of the cached listings may hold a browser: they go with the series
	c.listings = nil
	c.loadErr = nil
	c.attention = nil
	c.resetResultsLocked()
	// done with the series: its browser (and maybe window) can go. Nothing
	// can be using it, as Clear is refused while loading or running. It's
	// closed in the background, as that can take seconds; added under mu so
	// a load that starts next is sure to wait for it.
	c.closing.Add(1)
	c.closingBrowser++
	c.mu.Unlock()
	c.emit()
	go func() {
		defer c.closing.Done()
		// a probe in flight keeps its browser until it ends
		c.awaitProbe()
		c.closeBrowser()
		c.mu.Lock()
		c.closingBrowser--
		c.mu.Unlock()
		c.kickProbes()
	}()
	return nil
}

// Stale reports whether the language or scanlator filter changed since the
// loaded list was fetched, which means the list must be reloaded to match. A
// load already running is the reload that applies the change, so it isn't stale.
func (c *Controller) Stale() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.series != nil && !c.loading && c.filtersChanged()
}

// filtersChanged reports whether the filters differ from the loaded list's. For
// a scanlator "" and "all" are the same filter; for a language they aren't.
// The caller holds c.mu.
func (c *Controller) filtersChanged() bool {
	scanlator := func(v string) string {
		if strings.EqualFold(v, grabber.FilterAll) {
			return ""
		}

		return v
	}

	return c.settings.Language != c.loadedLanguage || scanlator(c.settings.Scanlator) != scanlator(c.loadedScanlator)
}

// reportsUnknownSite reports whether link is the last load's URL and that load
// failed because no grabber recognised the site, so a report is a site request
func (c *Controller) reportsUnknownSite(link string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.loading && link == c.url && errors.Is(c.loadErr, core.ErrSiteNotRecognised)
}

// URL is the last URL passed to Load
func (c *Controller) URL() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.url
}

// Loaded reports whether a series is loaded
func (c *Controller) Loaded() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.series != nil
}

// LoadError is the error of the last load, nil when it succeeded
func (c *Controller) LoadError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loadErr
}

// Cancelling reports whether a run has been asked to stop
func (c *Controller) Cancelling() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cancelling
}

// SelectionGen changes whenever the selection does (see selGen)
func (c *Controller) SelectionGen() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.selGen
}

// LogGen changes whenever the log does: a line added, or ClearLog (see logGen)
func (c *Controller) LogGen() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.logGen
}

// LoadedFilters returns the language and scanlator the loaded list was
// fetched with
func (c *Controller) LoadedFilters() (language, scanlator string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loadedLanguage, c.loadedScanlator
}

// Loading reports whether a series is being loaded
func (c *Controller) Loading() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loading
}

// Running reports whether a download is running
func (c *Controller) Running() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}

// Title is the loaded series' title
func (c *Controller) Title() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.series == nil {
		return ""
	}
	return c.series.Title
}

// Chapters returns the loaded chapter list, sorted by number. The list is
// never modified after Load, so the slice is shared with the caller.
func (c *Controller) Chapters() grabber.Filterables {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.series == nil {
		return nil
	}
	return c.series.Chapters
}

// HasDuplicates reports whether the list repeats chapter numbers across
// languages, so the view should show each chapter's language
func (c *Controller) HasDuplicates() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hasDuplicates
}

// Linked returns the position in Chapters of the chapter or volume the loaded
// link names, selected when the series loaded; -1 when none
func (c *Controller) Linked() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.linked
}

// HasGroupDuplicates reports whether the list repeats a chapter number in one
// language with the groups naming the copies, so the view should show each
// chapter's group
func (c *Controller) HasGroupDuplicates() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hasGroupDuplicates
}

// SelectedIndices returns the indices of the selected chapters, in list order,
// read under one lock so a concurrent load can't interleave with it
func (c *Controller) SelectedIndices() []int {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []int{}
	for i, on := range c.selected {
		if on {
			out = append(out, i)
		}
	}
	return out
}

// IsSelected reports whether chapter i of Chapters is selected
func (c *Controller) IsSelected(i int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return i >= 0 && i < len(c.selected) && c.selected[i]
}

// SelectedCount returns how many chapters are selected
func (c *Controller) SelectedCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, on := range c.selected {
		if on {
			n++
		}
	}
	return n
}

// selectable reports whether chapter i may be selected: the ones the
// listing marks as locked can't be, as a run could only fail them. Needs c.mu.
func (c *Controller) selectable(i int) bool {
	return !grabber.LockedOf(c.series.Chapters[i])
}

// SetSelected selects or deselects chapter i; a locked chapter is never
// selected. It's refused while a series loads or a download runs, as
// SetSelectedMany is.
func (c *Controller) SetSelected(i int, on bool) error {
	c.mu.Lock()
	if c.busyLocked() {
		c.mu.Unlock()
		return c.busyError()
	}
	if i < 0 || i >= len(c.selected) {
		c.mu.Unlock()
		return nil
	}
	if on && !c.selectable(i) {
		c.mu.Unlock()
		return nil
	}
	c.selected[i] = on
	c.selGen++
	c.mu.Unlock()
	c.emit()
	return nil
}

// SetSelectedMany selects or deselects the chapters at indices in one step,
// leaving locked ones unselected; one index out of range rejects the whole
// call. It's refused while a series loads or a download runs, as Configure is.
func (c *Controller) SetSelectedMany(indices []int, on bool) error {
	c.mu.Lock()
	if c.busyLocked() {
		c.mu.Unlock()
		return c.busyError()
	}
	for _, i := range indices {
		if i < 0 || i >= len(c.selected) {
			c.mu.Unlock()
			return uiErr("errors.chapterMissing", map[string]any{"index": i}, nil)
		}
	}
	for _, i := range indices {
		c.selected[i] = on && c.selectable(i)
	}
	c.selGen++
	c.mu.Unlock()
	c.emit()
	return nil
}

// SetAll selects or deselects every chapter but the locked ones. It's refused
// while a series loads or a download runs.
func (c *Controller) SetAll(on bool) error {
	c.mu.Lock()
	if c.busyLocked() {
		c.mu.Unlock()
		return c.busyError()
	}
	for i := range c.selected {
		c.selected[i] = on && c.selectable(i)
	}
	c.selGen++
	c.mu.Unlock()
	c.emit()
	return nil
}

// SelectRange adds the unlocked chapters whose number falls in the range text
// (e.g. "1-10,12") to the selection and returns how many it selected. It's
// refused while a series loads or a download runs.
func (c *Controller) SelectRange(text string) (int, error) {
	c.mu.Lock()
	if c.busyLocked() {
		c.mu.Unlock()
		return 0, c.busyError()
	}
	// parsed under the lock: it's cheap, and the busy check must come first
	rngs, err := ranges.Parse(text)
	if err != nil {
		c.mu.Unlock()
		return 0, err
	}
	n := 0
	if c.series != nil {
		for i, chap := range c.series.Chapters {
			if ranges.Contains(rngs, chap.GetNumber()) && c.selectable(i) {
				c.selected[i] = true
				n++
			}
		}
		c.selGen++
	}
	c.mu.Unlock()
	c.emit()
	return n, nil
}

// Volumes returns the Volumes box, the site's volumes in --volumes' syntax
// (site is "" when they can't be written as ranges) and how many volumes the
// site lists
func (c *Controller) Volumes() (text, site string, listed int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.volumesText, c.siteVolumes, c.listedVolumes
}

// SetVolumes sets the Volumes box: chapter ranges ("1-7/8-16", "16:112-114"),
// "auto" or "" for the site's own, or "no" for one file per chapter. A value
// that doesn't parse, or a change while a series loads or a run goes, is refused.
func (c *Controller) SetVolumes(text string) error {
	c.mu.Lock()
	if c.busyLocked() {
		c.mu.Unlock()
		return c.busyError()
	}
	// "no" is kept as typed: Start normalises it through core.Validate
	if !core.IsNoVolumes(text) {
		spec, err := core.ParseVolumes(text)
		if err != nil {
			c.mu.Unlock()
			return err
		}
		// parts is Pack as's Merged, which has no box
		if spec != nil && spec.Parts {
			c.mu.Unlock()
			return uiErr("errors.partsVolumes", nil, nil)
		}
	}
	c.volumesText = strings.TrimSpace(text)
	c.mu.Unlock()
	c.emit()
	return nil
}

// restoreNoVolumesLocked gives the settings the auto spec back after a "no"
// box was refused, so Pack as stays Volumes. Callers hold mu.
func (c *Controller) restoreNoVolumesLocked(noVolumes bool) {
	if noVolumes {
		c.settings.Volumes = core.VolumesAuto
	}
}

// runVolumes is the --volumes value a run in volume mode packs: the box,
// or the site's volumes when it's empty. Callers hold mu.
func (c *Controller) runVolumes() string {
	if c.volumesText == "" {
		return core.VolumesAuto
	}
	return c.volumesText
}

// Run describes the current or last run
func (c *Controller) Run() RunInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cur.runinfo
}

// Jobs returns a copy of the progress rows of the current or last run, in
// chapter order (completion order is what the events arrive in)
func (c *Controller) Jobs() []Job {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Job, len(c.cur.jobs))
	for i, j := range c.cur.jobs {
		out[i] = *j
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}

// Summary returns the outcome of the last run, or nil while one runs or
// before the first run
func (c *Controller) Summary() *Summary {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cur.summary == nil {
		return nil
	}
	s := *c.cur.summary
	s.Failures = append([]Failure(nil), c.cur.summary.Failures...)
	s.Files = append([]string(nil), c.cur.summary.Files...)
	s.ExistingFiles = append([]string(nil), c.cur.summary.ExistingFiles...)
	return &s
}

// Log returns a copy of the log
func (c *Controller) Log() []LogLine {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]LogLine(nil), c.log...)
}

// ClearLog empties the log. A running download keeps going: its later lines
// just start the log again.
func (c *Controller) ClearLog() {
	c.mu.Lock()
	c.logGen++
	c.log = nil
	c.mu.Unlock()
	c.emit()
}

// Start validates the settings and starts downloading the selected chapters
// in the background. Validation errors are returned synchronously.
func (c *Controller) Start() error {
	c.mu.Lock()
	if c.busyLocked() {
		c.mu.Unlock()
		return c.busyError()
	}
	if c.series == nil {
		c.mu.Unlock()
		return uiErr("errors.loadFirst", nil, nil)
	}
	if c.filtersChanged() {
		c.mu.Unlock()
		return uiErr("errors.filtersChanged", nil, nil)
	}
	// volume mode packs the Volumes box, which isn't saved with the options;
	// a parts run has no box
	volumes := c.settings.Volumes != ""
	parts := c.settings.Volumes == core.VolumesParts
	if volumes && !parts {
		c.settings.Volumes = c.runVolumes()
	}
	// a box of "no" runs with the empty value, which Validate leaves; the
	// settings get their auto spec back unless the run starts (see run)
	noVolumes := volumes && !parts && core.IsNoVolumes(c.settings.Volumes)
	skip, err := core.Validate(c.settings)
	if err != nil {
		c.restoreNoVolumesLocked(noVolumes)
		c.mu.Unlock()
		return err
	}
	volumes = c.settings.Volumes != ""

	var chapters grabber.Filterables
	var numbers []float64
	var selected []bool
	for i, chap := range c.series.Chapters {
		numbers = append(numbers, chap.GetNumber())
		selected = append(selected, c.selected[i])
		if c.selected[i] {
			chapters = append(chapters, chap)
		}
	}
	if len(chapters) == 0 {
		c.restoreNoVolumesLocked(noVolumes)
		c.mu.Unlock()
		return uiErr("errors.selectOne", nil, nil)
	}
	rows := len(chapters)
	if c.settings.Bundle {
		rows = 1
	}
	if volumes {
		// grouped here too, so a site without volumes is refused before the
		// run starts rather than failing it
		spec, _ := core.ParseVolumes(c.settings.Volumes)
		groups, loose, err := core.GroupVolumes(chapters, spec)
		if err != nil {
			c.mu.Unlock()
			return err
		}
		rows = len(groups) + len(loose)
	}

	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.running = true
	c.noVolumesRun = noVolumes
	c.cancelling = false
	rng := bundleRange(numbers, selected)
	r := newRunState()
	r.runinfo = RunInfo{Chapters: len(chapters), Bundle: c.settings.Bundle, Volumes: volumes, Parts: parts, Rows: rows}
	r.rng = rng
	r.dupFlags = c.dupFlags
	c.cur = r
	if c.settings.Bundle {
		r.bundle = &Job{}
		r.bundle.setTitle(msg("job.title.bundle", map[string]any{"range": rng}))
		r.bundle.setStatus(msg("job.phase.gathering", nil))
		r.jobs = append(r.jobs, r.bundle)
	}
	series := c.series
	settings := c.settings
	c.appendLogLocked(LogInfo, fmt.Sprintf("Downloading %s of %s", chaptersText(len(chapters)), series.Title))
	c.mu.Unlock()
	c.emit()

	go func() {
		// a probe holds the browser unattended until it ends
		c.awaitProbe()
		// the browser's visibility is read when it starts, so it must follow the
		// option as of this run, not the one in force when the series was loaded
		browser.SetVisible(settings.BrowserVisible)
		// kicked after the release below (deferred first, so it runs last)
		defer c.kickProbes()
		// Hold keeps the browser open; releasing closes it when the download is done
		release := browser.Hold()
		defer release()
		// the keep-alive ends with the run, whether it saves, fails or is cancelled
		c.keepRunning(true)
		defer c.keepRunning(false)
		c.run(ctx, r, series, settings, chapters, skip, rng)
	}()
	return nil
}

// run is the download goroutine
func (c *Controller) run(ctx context.Context, r *runState, series *core.Series, settings *grabber.Settings, chapters grabber.Filterables, skip []ranges.Range, rng string) {
	file, err := series.Download(ctx, chapters, skip, rng, events{c, r})
	var serr *core.SettingError

	c.mu.Lock()
	defer func() {
		c.mu.Unlock()
		c.emit()
	}()
	// the download's empty value goes back to the auto spec, however the run ended
	if c.noVolumesRun {
		c.noVolumesRun = false
		c.restoreNoVolumesLocked(true)
	}

	s := &Summary{
		Dir:           series.Dir(),
		Bundled:       r.bundle != nil,
		Saved:         r.stats.saved,
		Volumes:       r.stats.volumes,
		Parts:         r.runinfo.Parts,
		Skipped:       r.stats.skipped,
		Existing:      r.stats.existing,
		Files:         r.stats.files,
		ExistingFiles: r.stats.existingFiles,
		Failures:      r.stats.failures,
	}
	switch {
	case errors.As(err, &serr) && (serr.Setting == "output-dir" || serr.Setting == "series-folder"):
		// raised before anything was fetched, so no chapter has a result to show
		s.Err = err
		args := map[string]any{"folder": serr.Value, "error": serr.Err.Error()}
		m := msg("log.outputDirFailed", args)
		if serr.Setting == "series-folder" {
			m = msg("log.seriesFolderFailed", args)
		}
		s.Failures = append(s.Failures, windowFailure("", m))
		c.logErrorLocked(m.Text, serr.Err.Error())
	case err != nil && r.runinfo.Volumes && !errors.Is(err, context.Canceled):
		// a volume run's Download fails only on its setting checks (--volumes,
		// the volume filename template), before anything is fetched
		s.Err = err
		m := msg("log.volumesFailed", map[string]any{"reason": err.Error()})
		s.Failures = append(s.Failures, windowFailure("", m))
		c.logErrorLocked(m.Text, err.Error())
	case errors.Is(err, context.Canceled):
		// a cancelled bundle is never packed: the chapters it never started
		// would be silently missing from it
		s.Cancelled = true
	case errors.Is(err, core.ErrExists):
		// the bundle is named by Download's file; none of its chapters was fetched
		s.Existing = r.runinfo.Chapters
		s.ExistingFiles = []string{file}
		m := msg("job.reason.exists", map[string]any{"name": file})
		if r.bundle != nil {
			r.bundle.File = file
			r.bundle.setReason(m)
		}
		c.appendLogLocked(LogInfo, fmt.Sprintf("skipping %s: it's already in the folder", file))
	case err != nil:
		s.Err = err
		m := msg("log.packingBundle", map[string]any{"reason": err.Error()})
		s.Failures = append(s.Failures, windowFailure("", m))
		c.logErrorLocked(m.Text, err.Error())
	case r.bundle != nil && r.stats.saved == 0:
		// core still packs an empty bundle when every chapter failed (as the
		// CLI does), so the file it leaves behind is not a result
		s.Err = uiErr("errors.noChapterDownloaded", nil, nil)
		m := msg("log.bundleEmpty", nil)
		s.Failures = append(s.Failures, windowFailure("", m))
		c.logErrorLocked(m.Text, "")
	default:
		s.Bundle = file
		if file != "" {
			s.Files = []string{file}
		}
	}
	if r.bundle != nil {
		switch {
		case s.Bundle != "":
			r.bundle.State = JobDone
			r.bundle.File = file
			r.bundle.Done = r.bundle.Total
		case errors.Is(err, core.ErrExists):
			r.bundle.State = JobSkipped
		default:
			r.bundle.State = JobFailed
		}
		r.bundle.clearStatus()
	}
	// a raw run's files are folders, which the share sheet can't take
	if settings.Format == packer.FormatRaw {
		s.Files, s.ExistingFiles = nil, nil
	}
	r.summary = s
	c.running = false
	// released under the lock, in the same step that clears running: once
	// running is false a new Start may replace c.cancel
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
}

// keepRunning calls the keep-alive hook, which keeps a phone running while a
// run goes (see App.keepRunning). A no-op when no hook is set, as on desktop.
func (c *Controller) keepRunning(on bool) {
	if c.keepRun != nil {
		c.keepRun(on)
	}
}

// RunProgress counts the rows of the current or last run that have ended (done,
// failed or skipped) out of the run's rows
func (c *Controller) RunProgress() (ended, total int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, j := range c.cur.jobs {
		if j.State == JobDone || j.State == JobFailed || j.State == JobSkipped {
			ended++
		}
	}
	return ended, c.cur.runinfo.Rows
}

// Cancel stops the run from starting new chapters. Chapters already in
// flight finish. It's a no-op when nothing runs or a cancel already happened.
func (c *Controller) Cancel() {
	c.mu.Lock()
	cancel := c.cancel
	first := cancel != nil && !c.cancelling
	if first {
		c.cancelling = true
		c.appendLogLocked(LogInfo, "Cancelling: chapters already downloading will finish, no new ones start")
	}
	c.mu.Unlock()
	if first {
		cancel()
		c.emit()
	}
}

// shutdownWait bounds how long quitting waits for a run to wind down and for
// the browser to close, so a stuck render can't hang the window's exit
const shutdownWait = 3 * time.Second

// Shutdown cancels any run and closes the browser, so Chrome doesn't outlive
// the app. It waits at most shutdownWait for each step. Safe to call more
// than once.
func (c *Controller) Shutdown() {
	c.stopProbes()
	c.Cancel()
	c.CancelLibrary()
	deadline := time.Now().Add(shutdownWait)
	for (c.Running() || c.lib.updating()) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	done := make(chan struct{})
	go func() {
		browser.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(shutdownWait):
	}
}

// events maps core.Events onto the controller's state: the run's progress goes
// to r, the rest (the lock, the log, emits) to c. Each method takes the lock
// itself; core calls them from several goroutines at once.
type events struct {
	c *Controller
	r *runState
}

var _ core.Events = events{}

// jobFor returns the row of a chapter, nil when it has none (bundle mode has
// a single row, and a chapter whose fetch failed never got one).
// Callers must hold mu.
func (r *runState) jobFor(ch *grabber.Chapter) *Job {
	if r.bundle != nil {
		return r.bundle
	}
	if j := r.chapVol[ch]; j != nil {
		return j
	}
	return r.byChap[ch]
}

// releaseLabel names a release the way the chapter list does: the language and
// group only when the list has copies that need them. Callers hold mu.
func (d dupFlags) releaseLabel(f grabber.Filterable) string {
	return core.ReleaseLabel(f, d.hasDuplicates, d.hasGroupDuplicates)
}

// releaseTags is the bracketed part of releaseLabel, which a job row shows
// apart from its title. Callers hold mu.
func (d dupFlags) releaseTags(f grabber.Filterable) string {
	return core.ReleaseTags(f, d.hasDuplicates, d.hasGroupDuplicates)
}

// live reports whether a chapter still accepts page progress: a failed one's
// bar must not move. Callers hold mu.
func (r *runState) live(ch *grabber.Chapter) bool {
	return !r.failedC[ch]
}

// advance moves a row into the archiving phase at its first archived step,
// the point the CLI's bar switches its label: the downloads fill the bar up
// to the download share and no further. Callers hold mu.
func advance(j *Job) {
	if j.State == JobDownloading && j.Done > j.Total*core.DownloadWeight/(core.DownloadWeight+core.ArchiveWeight) {
		j.State = JobArchiving
	}
}

func (e events) BundleStart(pages int64) {
	c, r := e.c, e.r
	c.mu.Lock()
	if r.bundle != nil {
		r.bundle.Total = pages * (core.DownloadWeight + core.ArchiveWeight)
		// a corrected total comes again mid-download, so keep the status a chapter set
		if r.bundle.StatusMsg != nil && r.bundle.StatusMsg.Key == "job.phase.gathering" {
			r.bundle.setStatus(msg("job.phase.downloading", nil))
		}
	}
	c.mu.Unlock()
	c.emit()
}

func (e events) Fetching(listed grabber.Filterable) {
	c, r := e.c, e.r
	c.mu.Lock()
	// a bundle or a volume has its own row
	if r.bundle == nil && r.listedVol[listed] == nil {
		j := &Job{Title: grabber.ChapterLabel(listed), Tags: r.releaseTags(listed), Number: listed.GetNumber(), State: JobFetching}
		j.setStatus(msg("job.status.fetching", nil))
		r.jobs = append(r.jobs, j)
		r.fetching[listed] = j
	}
	c.mu.Unlock()
	c.emit()
}

func (e events) Fetched(listed grabber.Filterable, ch *grabber.Chapter) {
	c, r := e.c, e.r
	c.mu.Lock()
	if j := r.fetching[listed]; j != nil {
		// the fetched chapter's title can differ from the listing's
		j.Title, j.Tags = grabber.ChapterLabel(ch), r.releaseTags(ch)
		r.byChap[ch] = j
		delete(r.fetching, listed)
	}
	c.mu.Unlock()
	c.emit()
}

// endRow marks the row of a chapter that ended before it started, or adds one
// when it never had any. Callers hold mu.
func (r *runState) endRow(ch *grabber.Chapter, state JobState, reason Message) {
	if j := r.byChap[ch]; j != nil {
		j.State = state
		j.setReason(reason)
		j.clearStatus()
		return
	}
	j := &Job{Title: grabber.ChapterLabel(ch), Tags: r.releaseTags(ch), Number: ch.GetNumber(), State: state}
	j.setReason(reason)
	r.jobs = append(r.jobs, j)
}

func (e events) FetchFailed(listed grabber.Filterable, err error) {
	c, r := e.c, e.r
	c.mu.Lock()
	r.stats.failures = append(r.stats.failures, newFailure(r.releaseLabel(listed), err))
	if j := r.fetching[listed]; j != nil {
		j.State = JobFailed
		j.setReasonErr(err)
		j.clearStatus()
		delete(r.fetching, listed)
	} else if r.bundle == nil && r.listedVol[listed] == nil {
		j := &Job{Title: grabber.ChapterLabel(listed), Tags: r.releaseTags(listed), Number: listed.GetNumber(), State: JobFailed}
		j.setReasonErr(err)
		r.jobs = append(r.jobs, j)
	}
	c.logErrorLocked(fmt.Sprintf("error fetching %s: %s", r.releaseLabel(listed), err), err.Error())
	c.mu.Unlock()
	c.emit()
}

func (e events) Skipped(ch *grabber.Chapter) {
	c, r := e.c, e.r
	c.mu.Lock()
	r.stats.skipped++
	if r.bundle == nil && r.chapVol[ch] == nil {
		r.endRow(ch, JobSkipped, msg("job.reason.skipped", nil))
	}
	c.appendLogLocked(LogWarn, fmt.Sprintf("skipping %s: every page is excluded by --skip-pages", r.releaseLabel(ch)))
	c.mu.Unlock()
	c.emit()
}

// Exists is a chapter left out because its file is already in the output folder.
// Its row is the one Fetching made, or the fetched chapter's (after the
// re-check), or a new one when the check ran before any fetch.
func (e events) Exists(listed grabber.Filterable, name string) {
	c, r := e.c, e.r
	c.mu.Lock()
	r.stats.existing++
	r.stats.existingFiles = append(r.stats.existingFiles, name)
	reason := msg("job.reason.exists", map[string]any{"name": name})
	j := r.fetching[listed]
	if ch, ok := listed.(*grabber.Chapter); j == nil && ok {
		j = r.byChap[ch]
	}
	if j != nil {
		j.State = JobSkipped
		j.existing = true
		j.File = name
		j.setReason(reason)
		j.clearStatus()
		delete(r.fetching, listed)
	} else if r.bundle == nil {
		j = &Job{Title: grabber.ChapterLabel(listed), Tags: r.releaseTags(listed), Number: listed.GetNumber(), State: JobSkipped, existing: true, File: name}
		j.setReason(reason)
		r.jobs = append(r.jobs, j)
	}
	c.appendLogLocked(LogInfo, fmt.Sprintf("skipping %s: it's already in the folder", name))
	c.mu.Unlock()
	c.emit()
}

func (e events) FilenameFailed(ch *grabber.Chapter, err error) {
	c, r := e.c, e.r
	c.mu.Lock()
	reason := msg("job.reason.filename", map[string]any{"reason": err.Error()})
	r.stats.failures = append(r.stats.failures, windowFailure(r.releaseLabel(ch), reason))
	if r.bundle == nil {
		r.endRow(ch, JobFailed, reason)
	}
	c.logErrorLocked(fmt.Sprintf("error creating filename for %s: filename: %s", r.releaseLabel(ch), err), err.Error())
	c.mu.Unlock()
	c.emit()
}

func (e events) Started(ch *grabber.Chapter) {
	c, r := e.c, e.r
	c.mu.Lock()
	if r.bundle != nil {
		r.bundle.setStatus(msg("job.phase.downloadingLabel", map[string]any{"label": r.releaseLabel(ch)}))
	} else if j := r.chapVol[ch]; j != nil {
		// its row is too narrow for the chapter's title: the phase and
		// percentage say enough. The bar moves with VolumeProgress.
		j.clearStatus()
	} else if j := r.byChap[ch]; j != nil {
		// the row Fetching made becomes the downloading one
		j.Total = ch.PagesCount * (core.DownloadWeight + core.ArchiveWeight)
		j.State = JobDownloading
		j.clearStatus()
	} else {
		// the CLI's bar: each page's download and archive steps
		j := &Job{Title: grabber.ChapterLabel(ch), Tags: r.releaseTags(ch), Number: ch.GetNumber(), Total: ch.PagesCount * (core.DownloadWeight + core.ArchiveWeight), State: JobDownloading}
		r.jobs = append(r.jobs, j)
		r.byChap[ch] = j
	}
	c.mu.Unlock()
	c.emit()
}

func (e events) Page(ch *grabber.Chapter, idx int, err error) {
	c, r := e.c, e.r
	c.mu.Lock()
	if err != nil {
		c.logErrorLocked(fmt.Sprintf("error downloading page %d of %s: %s", idx+1, r.releaseLabel(ch), err), err.Error())
	} else if j := r.jobFor(ch); j != nil && !j.Volume && r.live(ch) {
		// a volume's row moves with VolumeProgress instead
		j.Done += core.DownloadWeight
		advance(j)
	}
	c.mu.Unlock()
	c.emit()
}

func (e events) DownloadFailed(ch *grabber.Chapter, err error) {
	c, r := e.c, e.r
	c.mu.Lock()
	r.failedC[ch] = true
	r.stats.failures = append(r.stats.failures, newFailure(r.releaseLabel(ch), err))
	// a volume goes on with its other chapters
	if j := r.byChap[ch]; j != nil && r.bundle == nil {
		j.State = JobFailed
		reason := msg("job.reason.download", map[string]any{"reason": err.Error()})
		if m := messageOf(err); m != nil {
			reason = *m
		}
		j.setReason(reason)
		j.clearStatus()
	}
	c.logErrorLocked(fmt.Sprintf("error downloading %s: %s", r.releaseLabel(ch), err), err.Error())
	c.mu.Unlock()
	c.emit()
}

func (e events) Archived(ch *grabber.Chapter) {
	c, r := e.c, e.r
	c.mu.Lock()
	if j := r.byChap[ch]; j != nil && r.bundle == nil && j.State != JobFailed {
		j.Done += core.ArchiveWeight
		advance(j)
	}
	c.mu.Unlock()
	c.emit()
}

func (e events) Packed(ch *grabber.Chapter, name string, err error) {
	c, r := e.c, e.r
	c.mu.Lock()
	j := r.byChap[ch]
	if err != nil {
		reason := msg("job.reason.packing", map[string]any{"reason": err.Error()})
		r.stats.failures = append(r.stats.failures, windowFailure(r.releaseLabel(ch), reason))
		if j != nil {
			j.State = JobFailed
			j.setReason(reason)
		}
		c.logErrorLocked(fmt.Sprintf("%s: packing: %s", r.releaseLabel(ch), err), err.Error())
	} else {
		r.stats.saved++
		r.stats.files = append(r.stats.files, name)
		if j != nil {
			j.File = name
			j.State = JobDone
			// the skipped pages were never counted, so the bar is exact only now
			j.Done = j.Total
		}
		c.appendLogLocked(LogInfo, "saved "+name)
	}
	c.mu.Unlock()
	c.emit()
}

func (e events) Downloaded(ch *grabber.Chapter) {
	c, r := e.c, e.r
	c.mu.Lock()
	// the pages were counted as they came in; this only tallies the chapter
	r.stats.saved++
	c.mu.Unlock()
	c.emit()
}

func (e events) BundlePacking() {
	c, r := e.c, e.r
	c.mu.Lock()
	if r.bundle != nil {
		r.bundle.setStatus(msg("job.phase.creatingBundle", map[string]any{"range": r.rng}))
	}
	c.mu.Unlock()
	c.emit()
}

func (e events) BundleArchived(n int) {
	c, r := e.c, e.r
	c.mu.Lock()
	if r.bundle != nil {
		r.bundle.Done += int64(n) * core.ArchiveWeight
	}
	c.mu.Unlock()
	c.emit()
}

// volumeTitle is the row title of a volume: "Vol. 01 · chapters 1–7", or
// "Chapter 19 · 2 parts" in a parts run. Callers hold mu.
func (r *runState) volumeTitle(v *core.Volume) Message {
	if r.runinfo.Parts {
		return msg("job.title.volumeParts", map[string]any{"volume": v.Label(), "count": len(v.Chapters)})
	}
	first, last := formatNumber(v.FirstNumber()), formatNumber(v.LastNumber())
	if first == last {
		return msg("job.title.volumeChapter", map[string]any{"volume": v.Label(), "first": first})
	}
	return msg("job.title.volume", map[string]any{"volume": v.Label(), "first": first, "last": last})
}

func (e events) VolumeStart(v *core.Volume) {
	c, r := e.c, e.r
	c.mu.Lock()
	j := &Job{Number: v.FirstNumber(), Total: volumeScale, State: JobDownloading, Volume: true}
	j.setTitle(r.volumeTitle(v))
	j.setStatus(msg("job.phase.waiting", nil))
	if r.runinfo.Parts {
		// one chapter's parts share its group and language
		j.Tags = r.releaseTags(v.Chapters[0])
	}
	r.jobs = append(r.jobs, j)
	r.byVolume[v] = j
	// a volume is one unit of the plan, whatever its chapters
	if r.planned > 0 {
		r.planned += 1 - len(v.Chapters)
	}
	for _, chap := range v.Chapters {
		r.listedVol[chap] = j
	}
	c.mu.Unlock()
	c.emit()
}

func (e events) VolumeChapter(v *core.Volume, ch *grabber.Chapter) {
	c, r := e.c, e.r
	c.mu.Lock()
	if j := r.byVolume[v]; j != nil {
		r.chapVol[ch] = j
	}
	c.mu.Unlock()
}

func (e events) VolumePacking(v *core.Volume) {
	c, r := e.c, e.r
	c.mu.Lock()
	if j := r.byVolume[v]; j != nil {
		j.State = JobArchiving
		j.setStatus(msg("job.phase.packing", nil))
	}
	c.mu.Unlock()
	c.emit()
}

// volumeScale is the Total of a volume's row, whose Done is VolumeProgress's
// fraction of it
const volumeScale = 10000

func (e events) VolumeProgress(v *core.Volume, fraction float64) {
	c, r := e.c, e.r
	c.mu.Lock()
	// core never reports a volume going back; max keeps the row honest even
	// so, and leaves a row that already ended alone
	if j := r.byVolume[v]; j != nil && j.State != JobDone && j.State != JobFailed && j.State != JobSkipped {
		j.Done = max(j.Done, int64(fraction*volumeScale))
	}
	c.mu.Unlock()
	c.emit()
}

func (e events) VolumePacked(v *core.Volume, name string, err error) {
	c, r := e.c, e.r
	c.mu.Lock()
	j := r.byVolume[v]
	label := v.Label()
	switch {
	case errors.Is(err, context.Canceled):
		// a cancelled run says so in its summary; the row only stops
		if j != nil {
			j.State = JobSkipped
			j.setReason(msg("job.reason.cancelled", nil))
		}
	case errors.Is(err, core.ErrSkippedVolume):
		// its chapters were each counted as skipped already
		if j != nil {
			j.State = JobSkipped
			j.setReasonErr(err)
		}
	case errors.Is(err, core.ErrExists):
		// its file is already there, so none of its chapters was fetched
		r.stats.existing += len(v.Chapters)
		r.stats.existingFiles = append(r.stats.existingFiles, name)
		if j != nil {
			j.State = JobSkipped
			j.existing = true
			j.File = name
			j.setReason(msg("job.reason.exists", map[string]any{"name": name}))
		}
		c.appendLogLocked(LogInfo, fmt.Sprintf("skipping %s: it's already in the folder", name))
	case err != nil:
		r.stats.failures = append(r.stats.failures, newFailure(label, err))
		if j != nil {
			j.State = JobFailed
			j.setReasonErr(err)
		}
		c.logErrorLocked(fmt.Sprintf("error packing %s: %s", label, err), err.Error())
	default:
		r.stats.volumes++
		r.stats.files = append(r.stats.files, name)
		if j != nil {
			j.File = name
			j.State = JobDone
			j.Done = j.Total
		}
		c.appendLogLocked(LogInfo, "saved "+name)
	}
	if j != nil {
		j.clearStatus()
	}
	c.mu.Unlock()
	c.emit()
}
