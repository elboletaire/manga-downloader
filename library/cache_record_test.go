// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"errors"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/core"
)

func TestRecordPinsOnlyWhenTheSeriesOpened(t *testing.T) {
	at := time.Date(2026, 3, 4, 5, 6, 7, 900, time.UTC)
	c := &Cache{entries: map[CacheKey]CacheEntry{}, touched: map[CacheKey]bool{}, pruned: map[CacheKey]bool{}}
	c.Set("u", "en", CacheEntry{Title: "Pinned", Folder: "Pinned"})

	// a series that never opened keeps its pins, and records the failure
	c.Record("u", "en", core.SeriesResult{Err: errors.New("site down\nagain")}, at)
	e, _ := c.Get("u", "en")
	if e.Title != "Pinned" || e.Folder != "Pinned" || e.Result != CacheFailed || e.Error != "site down; again" {
		t.Errorf("failed entry = %+v, want the pins kept and the error recorded", e)
	}
	if !e.Updated.Equal(at.Truncate(time.Second)) {
		t.Errorf("updated = %v, want %v in UTC, to the second", e.Updated, at.Truncate(time.Second))
	}

	// an open series repairs and sets the pins it used
	c.Record("u", "en", core.SeriesResult{Title: "Now", SiteTitle: "Site", Folder: "Now", Chapters: 4, Saved: 2}, at)
	e, _ = c.Get("u", "en")
	if e.Title != "Now" || e.SiteTitle != "Site" || e.Folder != "Now" || e.Chapters != 4 || e.Result != CacheOK || e.Saved != 2 || e.Error != "" {
		t.Errorf("open entry = %+v", e)
	}
}

// Record stores the update's counts for an opened series. A run that fails before
// it opens keeps them, so the files count stays the last opened run's.
func TestRecordKeepsTheUpdateCounts(t *testing.T) {
	at := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	c := &Cache{entries: map[CacheKey]CacheEntry{}, touched: map[CacheKey]bool{}, pruned: map[CacheKey]bool{}}

	// a first run that fails before it opens has no count to show
	c.Record("u", "en", core.SeriesResult{Err: errors.New("site down")}, at)
	if e, _ := c.Get("u", "en"); e.Files != nil {
		t.Errorf("files after a first run that never opened = %d, want none", *e.Files)
	}

	c.Record("u", "en", core.SeriesResult{Title: "T", SiteTitle: "T", Folder: "T", Chapters: 5, Saved: 2, Existing: 3, Locked: 1, Checked: true, Latest: 5, LastSaved: "T 005.cbz"}, at)
	e, _ := c.Get("u", "en")
	if e.Existing != 3 || e.Locked != 1 || e.Latest != 5 || e.LastSaved != "T 005.cbz" || e.Files == nil || *e.Files != 5 {
		t.Errorf("entry after a saving run = %+v", e)
	}

	// a run that saves nothing keeps the last saved name, and takes its own count
	c.Record("u", "en", core.SeriesResult{Title: "T", SiteTitle: "T", Folder: "T", Chapters: 5, Existing: 5, Checked: true, Latest: 6}, at)
	e, _ = c.Get("u", "en")
	if e.LastSaved != "T 005.cbz" || e.Existing != 5 || e.Latest != 6 || *e.Files != 5 {
		t.Errorf("entry after an empty run = %+v, want the saved name kept", e)
	}

	// a run that opened but never checked keeps the previous count
	c.Record("u", "en", core.SeriesResult{Title: "T", SiteTitle: "T", Folder: "T", Chapters: 9, Existing: 5, Latest: 6, Err: errors.New("bad setting")}, at)
	e, _ = c.Get("u", "en")
	if e.Files == nil || *e.Files != 5 || e.Chapters != 9 {
		t.Errorf("entry after an unchecked run = %+v, want files 5 kept", e)
	}

	// a run that fails before it opens keeps the previous run's count, not its own zero saves
	c.Record("u", "en", core.SeriesResult{Err: errors.New("site down")}, at)
	e, _ = c.Get("u", "en")
	if e.Existing != 5 || e.Latest != 6 || e.LastSaved != "T 005.cbz" || e.Saved != 0 || e.Files == nil || *e.Files != 5 {
		t.Errorf("entry after a failed run = %+v, want the files count 5 kept while saved is this run's 0", e)
	}
}

func TestSeriesReasonNamesAnUnrecognisedSite(t *testing.T) {
	if got := SeriesReason(core.ErrSiteNotRecognised); got != "site not recognised" {
		t.Errorf("SeriesReason = %q", got)
	}
}
