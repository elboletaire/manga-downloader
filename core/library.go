// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/ranges"
)

// LibraryUpdate is what updating one series of the library did
type LibraryUpdate struct {
	// Dir is the folder the series saved into
	Dir string
	// Locked counts the chapters left out because they can't be read logged out
	Locked int
	// Saved, Existing and Failed count the files saved, the ones already
	// there and the failures: chapters, volumes or the bundle
	Saved, Existing, Failed int
}

// UpdateLibrary downloads what's missing of the series for the library:
// every chapter listed, the locked ones left out, with the settings it was
// opened with (the entry's, see library.File.Settings), after PrepareLibrary.
// skip is the settings' --skip-pages, from Validate.
func (s *Series) UpdateLibrary(ctx context.Context, skip []ranges.Range, ev Events) (LibraryUpdate, error) {
	chapters, u := s.PrepareLibrary()
	if len(chapters) == 0 {
		return u, nil
	}
	if _, err := s.DownloadLibrary(ctx, chapters, skip, &u, ev); err != nil && !errors.Is(err, ErrExists) {
		return u, err
	}

	return u, nil
}

// DownloadLibrary is the download of a library update, with the chapters
// PrepareLibrary returned: every one of them (the range is all
// of them), counted into u's Saved, Existing and Failed. It returns what
// Download returns; a bundle already there (ErrExists) counts as existing,
// not as a failure.
func (s *Series) DownloadLibrary(ctx context.Context, chapters grabber.Filterables, skip []ranges.Range, u *LibraryUpdate, ev Events) (string, error) {
	if ev == nil {
		ev = NoEvents{}
	}
	c := &libraryCounter{Events: ev}
	rng := AllChaptersRange(chapters).String()
	file, err := s.Download(ctx, chapters, skip, rng, c)
	u.Saved, u.Existing, u.Failed = int(c.saved.Load()), int(c.existing.Load()), int(c.failed.Load())
	exists := errors.Is(err, ErrExists)
	if s.settings.Bundle {
		switch {
		case exists:
			u.Existing++
		case err == nil:
			u.Saved++
		}
	}
	if err != nil && !exists {
		u.Failed++
	}

	return file, err
}

// PrepareLibrary is the start of a library update, before anything is
// downloaded: the chapters to download (every chapter listed, the locked
// ones left out, as they can't be read logged out) and the series' folder.
func (s *Series) PrepareLibrary() (grabber.Filterables, LibraryUpdate) {
	var u LibraryUpdate
	chapters, locked := SplitLocked(s.Chapters)
	u.Locked = len(locked)
	u.Dir = s.Dir()

	return chapters, u
}

// libraryCounter passes every event on and counts the files saved, the ones
// already there and the failures
type libraryCounter struct {
	Events
	saved, existing, failed atomic.Int64
}

func (l *libraryCounter) FetchFailed(listed grabber.Filterable, err error) {
	l.failed.Add(1)
	l.Events.FetchFailed(listed, err)
}

func (l *libraryCounter) FilenameFailed(c *grabber.Chapter, err error) {
	l.failed.Add(1)
	l.Events.FilenameFailed(c, err)
}

func (l *libraryCounter) DownloadFailed(c *grabber.Chapter, err error) {
	l.failed.Add(1)
	l.Events.DownloadFailed(c, err)
}

func (l *libraryCounter) Exists(listed grabber.Filterable, name string) {
	l.existing.Add(1)
	l.Events.Exists(listed, name)
}

func (l *libraryCounter) Packed(c *grabber.Chapter, name string, err error) {
	if err != nil {
		l.failed.Add(1)
	} else {
		l.saved.Add(1)
	}
	l.Events.Packed(c, name, err)
}

func (l *libraryCounter) VolumePacked(v *Volume, name string, err error) {
	switch {
	case errors.Is(err, ErrExists):
		l.existing.Add(1)
	case errors.Is(err, ErrSkippedVolume):
	case err != nil:
		l.failed.Add(1)
	default:
		l.saved.Add(1)
	}
	l.Events.VolumePacked(v, name, err)
}
