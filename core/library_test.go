// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
)

// librarySeries is the fake series with its chapters listed, saving into
// series folders as a library run does
func librarySeries(t *testing.T, chapters ...fakeChapter) (*Series, *fakeSite, string) {
	t.Helper()
	site := newFakeSite(t, chapters...)
	series, root := newSeries(t, site, false)
	series.Chapters = listed(site)
	site.Settings.SeriesFolder, site.Settings.SkipExisting = true, true
	return series, site, root
}

// the first update saves every chapter into the series' folder; the second
// downloads nothing new
func TestUpdateLibrarySavesThenSkips(t *testing.T) {
	series, _, root := librarySeries(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 2})
	want := filepath.Join(root, "Test Series")

	u, err := series.UpdateLibrary(context.Background(), nil, &recorder{})
	if err != nil || u.Dir != want || u.Saved != 2 || u.Existing != 0 || u.Failed != 0 {
		t.Errorf("first update = %+v, %v", u, err)
	}
	if entries, _ := os.ReadDir(want); len(entries) != 2 {
		t.Errorf("%s holds %d files, want 2", want, len(entries))
	}

	u, err = series.UpdateLibrary(context.Background(), nil, &recorder{})
	if err != nil || u.Dir != want || u.Saved != 0 || u.Existing != 2 {
		t.Errorf("second update = %+v, %v", u, err)
	}
}

// with series folders off the files go to the output directory itself
func TestUpdateLibraryWithoutSeriesFolders(t *testing.T) {
	series, site, root := librarySeries(t, fakeChapter{number: 1, pages: 1})
	site.Settings.SeriesFolder = false
	u, err := series.UpdateLibrary(context.Background(), nil, &recorder{})
	if err != nil || u.Dir != root || u.Saved != 1 {
		t.Errorf("update = %+v, %v", u, err)
	}
}

// a chapter that fails is counted, and the others are saved
func TestUpdateLibraryCountsFailures(t *testing.T) {
	series, _, _ := librarySeries(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 2, fail: map[int]bool{1: true}})
	u, err := series.UpdateLibrary(context.Background(), nil, &recorder{})
	if err != nil || u.Saved != 1 || u.Failed != 1 {
		t.Errorf("update = %+v, %v; want 1 saved, 1 failed", u, err)
	}
}

// the locked chapters are left out and counted
func TestUpdateLibraryLeavesTheLockedOut(t *testing.T) {
	series, _, _ := librarySeries(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 1})
	series.Chapters[1].(*grabber.Chapter).Locked = true
	u, err := series.UpdateLibrary(context.Background(), nil, &recorder{})
	if err != nil || u.Locked != 1 || u.Saved != 1 {
		t.Errorf("update = %+v, %v; want 1 locked, 1 saved", u, err)
	}
}

// a bundle counts as one file: saved, then already there
func TestUpdateLibraryBundle(t *testing.T) {
	series, site, _ := librarySeries(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 1})
	site.Settings.Bundle = true
	u, err := series.UpdateLibrary(context.Background(), nil, &recorder{})
	if err != nil || u.Saved != 1 || u.Failed != 0 {
		t.Errorf("first update = %+v, %v", u, err)
	}
	u, err = series.UpdateLibrary(context.Background(), nil, &recorder{})
	if err != nil || u.Saved != 0 || u.Existing != 1 {
		t.Errorf("second update = %+v, %v", u, err)
	}
}

// DownloadLibrary hands on Download's own result, so a renderer can show a
// bundle already there as skipped, and still counts it as existing
func TestDownloadLibraryBundleAlreadyThere(t *testing.T) {
	series, site, _ := librarySeries(t, fakeChapter{number: 1, pages: 1})
	site.Settings.Bundle = true
	if _, err := series.UpdateLibrary(context.Background(), nil, &recorder{}); err != nil {
		t.Fatal(err)
	}
	chapters, u := series.PrepareLibrary()
	file, err := series.DownloadLibrary(context.Background(), chapters, nil, &u, &recorder{})
	if !errors.Is(err, ErrExists) || file == "" || u.Existing != 1 || u.Failed != 0 || u.Saved != 0 {
		t.Errorf("DownloadLibrary = %q, %v; update %+v, want ErrExists counted as existing", file, err, u)
	}
}
