// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bytes"
	"image"
	"runtime"
	"sync"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
)

// Limit conversions across every chapter worker, not just within one chapter.
// The memory budget is an estimate of temporary decode/flatten/encode storage;
// downloaded and converted file bytes are additional. Oversized images run alone.
const preparationMemory = int64(768 << 20)

type conversionLimiter struct {
	mu     sync.Mutex
	cond   *sync.Cond
	active int
	used   int64
	limit  int
	budget int64
}

func newConversionLimiter(limit int, budget int64) *conversionLimiter {
	l := &conversionLimiter{limit: limit, budget: budget}
	l.cond = sync.NewCond(&l.mu)
	return l
}

var conversions = newConversionLimiter(min(4, runtime.GOMAXPROCS(0)), preparationMemory)

func (l *conversionLimiter) acquire(estimate int64) func() {
	estimate = min(l.budget, max(1, estimate))
	l.mu.Lock()
	for l.active >= l.limit || l.used+estimate > l.budget {
		l.cond.Wait()
	}
	l.active++
	l.used += estimate
	l.mu.Unlock()
	return func() { l.mu.Lock(); l.active--; l.used -= estimate; l.cond.Broadcast(); l.mu.Unlock() }
}

func conversionMemory(data []byte) int64 {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return preparationMemory
	}
	// Reserve 64 MiB for decoder/module overhead and 16 bytes per pixel for
	// high-bit-depth source pixels, flattening, and encoder intermediates.
	const overhead = int64(64 << 20)
	if int64(cfg.Width) > (preparationMemory-overhead)/16/int64(cfg.Height) {
		return preparationMemory
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	return overhead + pixels*16
}

func preparationWorkers(s grabber.Site) int {
	if s.GetCPUOnly() {
		return min(4, runtime.GOMAXPROCS(0))
	}
	n := s.GetGPUWorkers()
	if n == 0 {
		return 4
	}
	return max(1, min(64, n))
}

func namePagesForSite(pages []*downloader.File, always, whenSmaller grabber.ConvertFormats, quality int, format string, s grabber.Site, prepared ...func()) []File {
	return preparePages(pages, always, whenSmaller, quality, format, preparationWorkers(s), !s.GetCPUOnly(), prepared...)
}

func namePages(pages []*downloader.File, always, whenSmaller grabber.ConvertFormats, quality int, format string, prepared ...func()) []File {
	return namePagesWithWorkers(pages, always, whenSmaller, quality, format, min(4, runtime.GOMAXPROCS(0)), prepared...)
}

func namePagesWithWorkers(pages []*downloader.File, always, whenSmaller grabber.ConvertFormats, quality int, format string, workers int, prepared ...func()) []File {
	return preparePages(pages, always, whenSmaller, quality, format, workers, true, prepared...)
}

func preparePages(pages []*downloader.File, always, whenSmaller grabber.ConvertFormats, quality int, format string, workers int, useGPU bool, prepared ...func()) []File {
	if useGPU {
		if named, ok := gpuPrepare(pages, always, whenSmaller, quality, format, workers, prepared...); ok {
			return named
		}
	}
	named := make([]File, len(pages))
	// Original-image CBZ/raw output stays on the cheap sequential path.
	needsConversion := false
	for _, p := range pages {
		ext := extFromContent(p.Data)
		if always.Has(ext) || whenSmaller.Has(ext) {
			needsConversion = true
			break
		}
	}
	if !needsConversion {
		workers = 1
	}
	workers = min(len(pages), max(1, workers))
	var reportMu sync.Mutex
	work := func(i int) {
		named[i] = preparePage(i, pages[i], always, whenSmaller, quality, format)
		// Progress listeners were sequential before parallel preparation;
		// keep that contract and monotonic counters for GUI and CLI renderers.
		reportMu.Lock()
		for _, f := range prepared {
			if f != nil {
				f()
			}
		}
		reportMu.Unlock()
	}
	if workers <= 1 {
		for i := range pages {
			work(i)
		}
		return named
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range jobs {
				work(i)
			}
		})
	}
	for i := range pages {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return named
}
