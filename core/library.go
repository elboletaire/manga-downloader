// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"context"
	"errors"
	"sync"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/ranges"
)

// identify is Identify, a variable so the tests can serve their own sites
var identify = Identify

// errSiteNotRecognised is the error of an entry whose URL no grabber matches
var errSiteNotRecognised = errors.New("site not recognised")

// LibraryEntry is a series a library keeps up to date: its URL and the
// settings it downloads with, already resolved from the library file
type LibraryEntry struct {
	URL      string
	Settings grabber.Settings
}

// SeriesResult is how one library entry went. Err is set when the series
// couldn't be identified, opened or downloaded; the counts are its chapters
// and volumes, as the events of its download reported them.
type SeriesResult struct {
	URL, Title, Dir string
	// Saved are the files written, Existing the ones already in the output
	// directory, Skipped the chapters --skip-pages emptied, Locked the chapters
	// the listing marks as locked and Failed the chapters and volumes that failed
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
	// SeriesOpened is called once the series' listing opened, with the series
	// and the number of chapters its download takes (locked ones left out).
	// It returns the Events the download reports through, nil for none.
	SeriesOpened(i int, s *Series, chapters int) Events
	// SeriesDone is called once for every SeriesStart, also when the series failed
	SeriesDone(i int, r SeriesResult)
}

// UpdateLibrary updates each entry's series, one after another, carrying on
// past a series that fails. It checks ctx before each series and returns the
// results so far when it's cancelled. It never prompts, and the caller holds
// whatever the sites need (the browser, say).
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

// UpdateSeries updates one library entry as the CLI downloads a series, whole:
// it identifies and opens the series, leaves its locked chapters out and
// downloads the rest. A link to one chapter or volume is ignored, as a library
// entry always means the whole series.
func UpdateSeries(ctx context.Context, e LibraryEntry, i, n int, ev LibraryEvents) (r SeriesResult) {
	r.URL = e.URL
	ev.SeriesStart(i, n, e)
	defer func() { ev.SeriesDone(i, r) }()

	// the entry's own copy: Validate and Identify normalise the settings
	settings := e.Settings
	skip, err := Validate(&settings)
	if err != nil {
		r.Err = err
		return r
	}
	site, errs := identify(e.URL, &settings)
	if site == nil {
		r.Err = errors.Join(append([]error{errSiteNotRecognised}, errs...)...)
		return r
	}
	series, err := Open(site, &settings)
	if err != nil {
		r.Err = err
		return r
	}
	r.Title, r.Dir = series.Title, series.Dir()
	if len(series.Chapters) == 0 {
		r.Err = &NoChaptersError{Language: settings.Language, Scanlator: settings.Scanlator}
		return r
	}

	// the whole series, as the CLI's "all" takes it
	rng := AllChaptersRange(series.Chapters)
	chapters := series.Chapters.FilterRanges([]ranges.Range{rng})
	open, locked := SplitLocked(chapters)
	r.Locked = len(locked)

	events := ev.SeriesOpened(i, series, len(open))
	if events == nil {
		events = NoEvents{}
	}
	if len(open) == 0 {
		return r
	}

	counts := &libraryCounts{Events: events, r: &r}
	name, err := series.Download(ctx, open, skip, rng.String(), counts)
	switch {
	case errors.Is(err, ErrExists):
		r.Existing++
	case err != nil:
		r.Err = err
	case name != "":
		r.Saved++
	}
	return r
}

// libraryCounts forwards every event to the series' Events and counts the
// outcome of its chapters and volumes into r. Chapters download concurrently,
// so the counts are locked.
type libraryCounts struct {
	Events
	mu sync.Mutex
	r  *SeriesResult
}

func (c *libraryCounts) inc(n *int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	*n++
}

// FetchFailed counts a chapter that couldn't be fetched, except a locked one,
// which the listing marked and which is counted as locked
func (c *libraryCounts) FetchFailed(listed grabber.Filterable, err error) {
	c.Events.FetchFailed(listed, err)
	if errors.Is(err, ErrLocked) {
		c.inc(&c.r.Locked)
		return
	}
	c.inc(&c.r.Failed)
}

// Skipped counts a chapter whose pages --skip-pages excluded
func (c *libraryCounts) Skipped(ch *grabber.Chapter) {
	c.Events.Skipped(ch)
	c.inc(&c.r.Skipped)
}

// Exists counts a chapter whose file is already in the output directory
func (c *libraryCounts) Exists(listed grabber.Filterable, name string) {
	c.Events.Exists(listed, name)
	c.inc(&c.r.Existing)
}

// FilenameFailed counts a chapter whose file name couldn't be built
func (c *libraryCounts) FilenameFailed(ch *grabber.Chapter, err error) {
	c.Events.FilenameFailed(ch, err)
	c.inc(&c.r.Failed)
}

// DownloadFailed counts a chapter whose download failed or had no pages
func (c *libraryCounts) DownloadFailed(ch *grabber.Chapter, err error) {
	c.Events.DownloadFailed(ch, err)
	c.inc(&c.r.Failed)
}

// Packed counts a chapter's file as saved, or as failed when it wasn't written
func (c *libraryCounts) Packed(ch *grabber.Chapter, name string, err error) {
	c.Events.Packed(ch, name, err)
	if err != nil {
		c.inc(&c.r.Failed)
		return
	}
	c.inc(&c.r.Saved)
}

// VolumePacked counts a volume's file as saved, or as already there, failed
// when its packing errored. A volume --skip-pages emptied is not counted here:
// its chapters were already counted as skipped.
func (c *libraryCounts) VolumePacked(v *Volume, name string, err error) {
	c.Events.VolumePacked(v, name, err)
	switch {
	case err == nil:
		c.inc(&c.r.Saved)
	case errors.Is(err, ErrExists):
		c.inc(&c.r.Existing)
	case errors.Is(err, ErrSkippedVolume):
	default:
		c.inc(&c.r.Failed)
	}
}
