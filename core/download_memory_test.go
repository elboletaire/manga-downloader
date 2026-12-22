// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"context"
	"runtime"
	"runtime/debug"
	"sync/atomic"
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
)

// memoryEvents counts the chapters that fail, and cancels the run after its
// first page when cancel is set
type memoryEvents struct {
	NoEvents
	cancel context.CancelFunc
	failed atomic.Int32
}

func (m *memoryEvents) Page(*grabber.Chapter, int, error) {
	if m.cancel != nil {
		m.cancel()
	}
}

func (m *memoryEvents) DownloadFailed(*grabber.Chapter, error) { m.failed.Add(1) }

func TestDownloadReclaimsHeapBeforeReturning(t *testing.T) {
	// Disable allocation-triggered collection so a collection here must come
	// from the completed run, even if the desktop app never allocates again.
	previous := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(previous)
	const pageBytes = 8 << 20
	for _, mode := range []string{"success", "page-fails", "cancelled-after-first-page"} {
		t.Run(mode, func(t *testing.T) {
			chapter := fakeChapter{number: 1, pages: 6}
			if mode == "page-fails" {
				chapter.fail = map[int]bool{3: true}
			}
			site := newFakeSite(t, chapter)
			site.pageBytes.Store(pageBytes)
			if mode == "page-fails" {
				site.Settings.MaxConcurrency.Pages = 2
			}
			series, _ := newSeries(t, site, false)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ev := &memoryEvents{}
			if mode == "cancelled-after-first-page" {
				ev.cancel = cancel
			}

			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := series.Download(ctx, listed(site), nil, "1", ev)
			runtime.ReadMemStats(&after)
			if (err != nil) != (mode == "cancelled-after-first-page") {
				t.Fatalf("%s: Download returned %v", mode, err)
			}
			if (ev.failed.Load() == 1) != (mode == "page-fails") {
				t.Fatalf("%s: %d chapters failed", mode, ev.failed.Load())
			}
			if after.HeapAlloc >= before.HeapAlloc+pageBytes {
				t.Errorf("HeapAlloc after the run is %d bytes, %d over before: unused page memory was not returned", after.HeapAlloc, after.HeapAlloc-before.HeapAlloc)
			}
		})
	}
}
