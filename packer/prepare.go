// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bytes"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"runtime"
	"sync"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/notice"
	"golang.org/x/image/webp"
)

// conversionWorkerMemory is estimated JPEG-conversion scratch per worker.
// Input/output file buffers and the PDF writer's other decodes are additional.
const conversionWorkerMemory = int64(256 << 20)

// Preparation shares conversion worker and estimated-memory limits across all
// chapter/volume pack jobs in one download run. It starts no background workers.
type Preparation struct {
	conversions *conversionLimiter
}

// NewPreparation makes a run's limiter. Zero selects GOMAXPROCS; one serializes
// conversions across its pack jobs. The estimated budget scales with workers.
func NewPreparation(workers int) *Preparation {
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	budget := min(int64(workers), math.MaxInt64/conversionWorkerMemory) * conversionWorkerMemory
	return &Preparation{conversions: newConversionLimiter(workers, budget)}
}

func preparationOf(preparation []*Preparation) *Preparation {
	if len(preparation) > 0 && preparation[0] != nil {
		return preparation[0]
	}
	return NewPreparation(0)
}

type conversionLimiter struct {
	mu                  sync.Mutex
	cond                *sync.Cond
	active, limit       int
	used, budget        int64
	nextTicket, serving uint64
}

func newConversionLimiter(limit int, budget int64) *conversionLimiter {
	l := &conversionLimiter{limit: max(1, limit), budget: max(1, budget)}
	l.cond = sync.NewCond(&l.mu)
	return l
}

// acquire admits conversions in arrival order, reserving estimated scratch.
// An oversized or unknown-size page reserves the whole budget and runs alone.
func (l *conversionLimiter) acquire(estimate int64) func() {
	estimate = min(l.budget, max(1, estimate))
	l.mu.Lock()
	ticket := l.nextTicket
	l.nextTicket++
	for ticket != l.serving || l.active >= l.limit || estimate > l.budget-l.used {
		l.cond.Wait()
	}
	l.serving++
	l.active++
	l.used += estimate
	l.cond.Broadcast()
	l.mu.Unlock()
	return func() {
		l.mu.Lock()
		l.active--
		l.used -= estimate
		l.cond.Broadcast()
		l.mu.Unlock()
	}
}

// conversionMemory reads headers only; AVIF's DecodeConfig can fully decode
// via WASM, so it must never be used before acquiring the conversion limiter.
func conversionMemory(data []byte, budget int64) int64 {
	var width, height int64
	var cfg image.Config
	var err error
	r := bytes.NewReader(data)
	switch extFromContent(data) {
	case "avif":
		width, height = avifDimensions(data)
	case "jpg":
		cfg, err = jpeg.DecodeConfig(r)
	case "png":
		cfg, err = png.DecodeConfig(r)
	case "gif":
		cfg, err = gif.DecodeConfig(r)
	case "webp":
		cfg, err = webp.DecodeConfig(r)
	}
	if width == 0 {
		width, height = int64(cfg.Width), int64(cfg.Height)
	}
	const overhead = int64(64 << 20)
	if err != nil || width <= 0 || height <= 0 || budget <= overhead || width > (budget-overhead)/16/height {
		return budget
	}
	return overhead + width*height*16
}

// namePages numbers a chapter's pages in source order (000.jpg, 001.png, ...)
// while converting in parallel. It preserves original bytes/extensions when
// conversion fails or optional compression would increase the file's size.
// Passing a Preparation shares its limits with the run's other pack jobs.
func namePages(pages []*downloader.File, always, whenSmaller grabber.ConvertFormats, quality int, format string, preparation ...*Preparation) []File {
	p := preparationOf(preparation)
	workers := p.conversions.limit
	named := make([]File, len(pages))
	warnings := make([]string, len(pages))
	// Original-image CBZ/raw output stays on the cheap sequential path.
	needsConversion := false
	for _, page := range pages {
		ext := extFromContent(page.Data)
		if always.Has(ext) || whenSmaller.Has(ext) {
			needsConversion = true
			break
		}
	}
	if !needsConversion {
		workers = 1
	}
	workers = min(len(pages), max(1, workers))
	work := func(i int) {
		ext := extFromContent(pages[i].Data)
		if always.Has(ext) || whenSmaller.Has(ext) {
			release := p.conversions.acquire(conversionMemory(pages[i].Data, p.conversions.budget))
			defer release()
		}
		named[i], warnings[i] = preparePage(i, pages[i], always, whenSmaller, quality, format)
	}
	if workers <= 1 {
		for i := range pages {
			work(i)
		}
	} else {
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
	}
	// Warnings follow the source pages even when decoding finishes out of order.
	for _, warning := range warnings {
		if warning != "" {
			notice.Warn("%s", warning)
		}
	}
	return named
}

// namePagesWithWorkers prepares one archive with an explicit worker limit.
func namePagesWithWorkers(pages []*downloader.File, always, whenSmaller grabber.ConvertFormats, quality int, format string, workers int) []File {
	return namePages(pages, always, whenSmaller, quality, format, NewPreparation(workers))
}
