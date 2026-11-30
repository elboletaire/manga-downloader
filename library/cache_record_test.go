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

func TestSeriesReasonNamesAnUnrecognisedSite(t *testing.T) {
	if got := SeriesReason(core.ErrSiteNotRecognised); got != "site not recognised" {
		t.Errorf("SeriesReason = %q", got)
	}
}
