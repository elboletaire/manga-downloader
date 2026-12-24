// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/ranges"
)

// identify is Identify, a variable so the tests can serve their own sites
var identify = Identify

// ErrSiteNotRecognised is the error of an entry whose URL no grabber matches
var ErrSiteNotRecognised = errors.New("site not recognised")

// ErrPanicked is the error of a series that panicked, wrapped with the panic's
// value. UpdateSeries reports it through SeriesDone, then panics again.
var ErrPanicked = errors.New("the series panicked")

// LibraryEntry is a series a library keeps up to date: its URL and the
// settings it downloads with, already resolved from the library file
type LibraryEntry struct {
	URL      string
	Settings grabber.Settings
	// Title is the series title pinned at its first open, which names the files
	// and folder when usable (see usableTitle). Empty for none.
	Title string
	// Folder is the series folder pinned at its first open, used when usable (see
	// Series.Folder). Empty for none.
	Folder string
	// Source is the source pinned at the first update, for a grabber.SourceKeeper,
	// and SourceScanlator the --scanlator value it was pinned under. Empty for none.
	Source, SourceScanlator string
	// Chapters limits the entry to these chapter numbers, nil for every chapter
	Chapters []ranges.Range
}

// SeriesPlan is what a series' listing leaves to download: the chapters to
// download (Open), the ones the listing marks as locked, and the releases a
// chapter range can't place (unnumbered ones and volumes), left out.
type SeriesPlan struct {
	Open, Locked, Unnumbered grabber.Filterables
}

// SeriesResult is how one library entry went: Err is set when it failed as a
// whole, Warnings are the site's non-fatal test errors. Title is the title in use
// (the pin when there is one), SiteTitle the site's, Folder the folder in use.
type SeriesResult struct {
	URL, Title, SiteTitle, Dir, Folder string
	// Source is the source the listing came from, and SourceScanlator the scanlator
	// the update ran with, both for a grabber.SourceKeeper ("" for none)
	Source, SourceScanlator string
	Chapters                int
	// Latest is the highest chapter number the listing has (0 for none), LastSaved
	// the name of the newest file saved in this run ("" when it saved none)
	Latest    float64
	LastSaved string
	// Checked is set once the skip-existing pass ran, so Saved+Existing is a count
	Checked  bool
	Warnings []error
	// Saved and Existing count files, a volume being one file. Skipped counts the
	// chapters --skip-pages emptied, Locked the chapters the listing marks as
	// locked, and Failed counts chapters, plus the volumes whose packing failed.
	Saved, Existing, Skipped, Locked, Failed int
	Err                                      error
}

// OK reports whether the series ran with no error and no failed chapter or
// volume: nothing new, skipped and locked chapters are still OK
func (r SeriesResult) OK() bool { return r.Err == nil && r.Failed == 0 }

// LibraryEvents receives the progress of UpdateLibrary, one series after
// another. The index i is the entry's position in the library, from 0.
type LibraryEvents interface {
	// SeriesStart is called before anything is fetched for the entry
	SeriesStart(i, n int, e LibraryEntry)
	// SeriesOpened is called once the series' listing opened, with what the
	// download takes and leaves out (see SeriesPlan). It returns the Events the
	// download reports through, nil for none.
	SeriesOpened(i int, s *Series, p SeriesPlan) Events
	// SeriesDone is called once for every SeriesStart, also when the series failed
	SeriesDone(i int, r SeriesResult)
	// SeriesProgress reports how many of the series' chapters left to download
	// have ended (done) out of those still to download (total). It's called from
	// the first fetch on, after each change, in order.
	SeriesProgress(i, done, total int)
}

// NoLibraryEvents ignores every library event. Embed it to implement only the events you need.
type NoLibraryEvents struct{}

func (NoLibraryEvents) SeriesStart(int, int, LibraryEntry) {}
func (NoLibraryEvents) SeriesOpened(int, *Series, SeriesPlan) Events {
	return nil
}
func (NoLibraryEvents) SeriesDone(int, SeriesResult) {}
func (NoLibraryEvents) SeriesProgress(int, int, int) {}

// UpdateLibrary updates the entries one after another, past any that fail, and
// returns the results so far once ctx is cancelled. It never prompts; the
// caller holds the browser.
func UpdateLibrary(ctx context.Context, entries []LibraryEntry, ev LibraryEvents) []SeriesResult {
	results := make([]SeriesResult, 0, len(entries))
	for i, e := range entries {
		if ctx.Err() != nil {
			break
		}
		results = append(results, UpdateSeries(ctx, e, i, len(entries), ev))
	}
	return results
}

// UpdateSeries updates one entry as the CLI downloads a series: whole, with its
// locked chapters left out. A link to one chapter or volume still means the
// whole series, as a library entry is always a series.
func UpdateSeries(ctx context.Context, e LibraryEntry, i, n int, ev LibraryEvents) (r SeriesResult) {
	if ev == nil {
		ev = NoLibraryEvents{}
	}
	r.URL = e.URL
	ev.SeriesStart(i, n, e)
	defer func() {
		if p := recover(); p != nil {
			// reported as failed, then the panic goes on to the caller
			r.Err = fmt.Errorf("%w: %v", ErrPanicked, p)
			ev.SeriesDone(i, r)
			panic(p)
		}
		ev.SeriesDone(i, r)
	}()

	// the entry's own copy: Validate and Identify normalise the settings. A
	// library run always skips the files it already has, as without that every
	// run would rewrite the library as " v2" copies.
	settings := e.Settings
	settings.SkipExisting = true
	skip, err := Validate(&settings)
	if err != nil {
		r.Err = err
		return r
	}
	site, errs := identify(e.URL, &settings)
	if site == nil {
		r.Err = errors.Join(append([]error{ErrSiteNotRecognised}, errs...)...)
		return r
	}
	r.Warnings = errs
	keeper, keeps := site.(grabber.SourceKeeper)
	if keeps && e.Source != "" {
		keeper.KeepSource(e.Source, e.SourceScanlator)
	}
	series, err := Open(site, &settings)
	if err != nil {
		r.Err = err
		return r
	}
	if keeps {
		r.Source, r.SourceScanlator = keeper.Source(), settings.Scanlator
	}
	// a usable pinned title names the files and folder; the site's one is kept aside
	series.folder = e.Folder
	series.SiteTitle = series.Title
	series.Title = PinnedTitle(e.Title, series.SiteTitle)
	r.SiteTitle = series.SiteTitle
	r.Title, r.Dir, r.Folder = series.Title, series.Dir(), series.Folder()
	// Open and Identify take no context, so a cancellation during them ends here
	if err := ctx.Err(); err != nil {
		r.Err = err
		return r
	}
	// Open already returns NoChaptersError for an empty listing; this guards AllChaptersRange
	if len(series.Chapters) == 0 {
		r.Err = &NoChaptersError{Language: settings.Language, Scanlator: settings.Scanlator}
		return r
	}

	// the whole listing, as the CLI's "all" takes it; the entry's range narrows what's downloaded
	chapters := series.Chapters.FilterRanges([]ranges.Range{AllChaptersRange(series.Chapters)})
	r.Chapters = len(chapters)
	r.Latest = latestOf(chapters)
	wanted, unnumbered := chapters, grabber.Filterables(nil)
	if len(e.Chapters) > 0 {
		wanted, unnumbered = splitByRanges(chapters, e.Chapters)
	}
	open, locked := SplitLocked(wanted)
	r.Locked = len(locked)

	events := ev.SeriesOpened(i, series, SeriesPlan{Open: open, Locked: locked, Unnumbered: unnumbered})
	if events == nil {
		events = NoEvents{}
	}
	if len(open) == 0 {
		return r
	}

	counts := &libraryCounts{Events: events, ctx: ctx, r: &r, progress: ev, index: i, total: len(open)}
	name, err := series.Download(ctx, open, skip, AllChaptersRange(wanted).String(), counts)
	// a setting error ends Download before the pass; a ctx error doesn't
	r.Checked = !errors.As(err, new(*SettingError))
	switch {
	case errors.Is(err, ErrExists):
		r.Existing++
	case err != nil:
		r.Err = err
	case name != "":
		r.Saved++
		r.LastSaved = name
	}
	return r
}

// splitByRanges keeps the numbered chapters inside rngs, in listing order, and
// returns the releases a range can't place (unnumbered ones and volumes) apart
func splitByRanges(chapters grabber.Filterables, rngs []ranges.Range) (in, unnumbered grabber.Filterables) {
	for _, c := range chapters {
		switch {
		case grabber.Unnumbered(c) || grabber.IsVolume(c):
			unnumbered = append(unnumbered, c)
		case ranges.Contains(rngs, c.GetNumber()):
			in = append(in, c)
		}
	}
	return in, unnumbered
}

// latestOf is the highest chapter number of a listing, 0 for an empty one. A
// volume's number is the volume's, and an unnumbered release's is its place in
// the list, so neither counts.
func latestOf(chapters grabber.Filterables) float64 {
	var latest float64
	for _, c := range chapters {
		if grabber.IsVolume(c) || grabber.Unnumbered(c) {
			continue
		}
		latest = max(latest, c.GetNumber())
	}
	return latest
}

// libraryCounts forwards every event to the series' Events and counts the
// outcome of its chapters and volumes into r. Chapters download concurrently,
// so the counts are locked, and so is the progress reported to the library.
type libraryCounts struct {
	Events
	ctx context.Context
	mu  sync.Mutex
	r   *SeriesResult
	// progress gets the SeriesProgress of series index
	progress LibraryEvents
	index    int
	// done counts the chapters that ended, total the chapters still to download
	done, total int
	// settled is set by the first fetch: every pre-fetch Exists comes before it
	settled bool
}

// update applies a change to the progress and reports it
func (c *libraryCounts) update(change func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	change()
	c.report()
}

// report sends the progress once the plan has settled. Callers hold mu.
func (c *libraryCounts) report() {
	if c.settled {
		c.progress.SeriesProgress(c.index, c.done, c.total)
	}
}

// ended counts a chapter as done, however it ended
func (c *libraryCounts) ended() {
	c.update(func() { c.done++ })
}

// dropped takes n chapters out of the total: they're on disk, so nothing downloads them
func (c *libraryCounts) dropped(n int) {
	c.update(func() { c.total -= n })
}

// Fetching settles the plan before the series' own Fetching, so the plan line
// comes before the fetch's line
func (c *libraryCounts) Fetching(listed grabber.Filterable) {
	c.mu.Lock()
	if !c.settled {
		c.settled = true
		c.report()
	}
	c.mu.Unlock()
	c.Events.Fetching(listed)
}

func (c *libraryCounts) inc(n *int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	*n++
}

// cancelled reports whether err is the run's own cancellation, which the
// series reports as its error rather than as a failed chapter
func (c *libraryCounts) cancelled(err error) bool {
	return c.ctx.Err() != nil && errors.Is(err, c.ctx.Err())
}

// FetchFailed counts a chapter that couldn't be fetched. A locked one is counted
// as locked; Download never gets one, as SplitLocked leaves them out, so that branch
// only guards a Download that does.
func (c *libraryCounts) FetchFailed(listed grabber.Filterable, err error) {
	c.Events.FetchFailed(listed, err)
	c.ended()
	switch {
	case errors.Is(err, ErrLocked):
		c.inc(&c.r.Locked)
	case !c.cancelled(err):
		c.inc(&c.r.Failed)
	}
}

// Skipped counts a chapter whose pages --skip-pages excluded
func (c *libraryCounts) Skipped(ch *grabber.Chapter) {
	c.Events.Skipped(ch)
	c.inc(&c.r.Skipped)
	c.ended()
}

// Exists counts a chapter whose file is already in the output directory. It's
// also a chapter left out of the total, whether it's found before the fetch or after.
func (c *libraryCounts) Exists(listed grabber.Filterable, name string) {
	c.Events.Exists(listed, name)
	c.inc(&c.r.Existing)
	c.dropped(1)
}

// FilenameFailed counts a chapter whose file name couldn't be built
func (c *libraryCounts) FilenameFailed(ch *grabber.Chapter, err error) {
	c.Events.FilenameFailed(ch, err)
	c.inc(&c.r.Failed)
	c.ended()
}

// DownloadFailed counts a chapter whose download failed or had no pages, unless
// the run was cancelled under it
func (c *libraryCounts) DownloadFailed(ch *grabber.Chapter, err error) {
	c.Events.DownloadFailed(ch, err)
	if !c.cancelled(err) {
		c.inc(&c.r.Failed)
	}
	c.ended()
}

// Downloaded counts a volume's chapter as done, its file being packed later
func (c *libraryCounts) Downloaded(ch *grabber.Chapter) {
	c.Events.Downloaded(ch)
	c.ended()
}

// Packed counts a chapter's file as saved, or as failed when it wasn't written
func (c *libraryCounts) Packed(ch *grabber.Chapter, name string, err error) {
	c.Events.Packed(ch, name, err)
	if err != nil {
		c.inc(&c.r.Failed)
	} else {
		c.saved(name)
	}
	c.ended()
}

// saved counts a file as saved and keeps its name as the newest one
func (c *libraryCounts) saved(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.r.Saved++
	if name != "" {
		c.r.LastSaved = name
	}
}

// VolumePacked counts a volume's file as saved or existing, and a packing error
// as failed; an empty, skipped or cancelled volume counts nothing, as its chapters were counted already.
func (c *libraryCounts) VolumePacked(v *Volume, name string, err error) {
	c.Events.VolumePacked(v, name, err)
	switch {
	case err == nil:
		c.saved(name)
	case errors.Is(err, ErrExists):
		c.inc(&c.r.Existing)
		c.dropped(len(v.Chapters))
	case errors.Is(err, ErrEmptyVolume), errors.Is(err, ErrSkippedVolume), c.cancelled(err):
	default:
		c.inc(&c.r.Failed)
	}
}
