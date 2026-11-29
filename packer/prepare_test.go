// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
)

func TestParallelPreparationKeepsOrderBytesAndProgress(t *testing.T) {
	if conversions.limit < 2 {
		t.Skip("single CPU")
	}
	var pages []*downloader.File
	for i := 0; i < 9; i++ {
		pages = append(pages, &downloader.File{Data: pngBytes(t, gradientImage(16+i, 20+i))})
	}
	formats := grabber.ConvertFormats{"png": true}
	want := namePagesWithWorkers(pages, formats, nil, 90, FormatPDF, 1)
	old := decodeImage
	defer func() { decodeImage = old }()
	var active, peak atomic.Int32
	decodeImage = func(data []byte) (image.Image, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for p := peak.Load(); n > p; p = peak.Load() {
			if peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		return old(data)
	}
	completed := 0
	got := namePagesWithWorkers(pages, formats, nil, 90, FormatPDF, 4, func() { completed++ })
	if peak.Load() < 2 || peak.Load() > 4 {
		t.Fatalf("concurrency=%d", peak.Load())
	}
	if completed != len(pages) {
		t.Fatalf("completed=%d", completed)
	}
	for i := range got {
		if got[i].Name != want[i].Name || !bytes.Equal(got[i].Data, want[i].Data) {
			t.Fatalf("page %d changed order or encoded bytes", i)
		}
	}
}

func TestConversionLimiterHonorsMemoryAndWorkerLimits(t *testing.T) {
	l := newConversionLimiter(2, 100)
	release := l.acquire(70)
	started := make(chan struct{})
	acquired := make(chan struct{})
	done := make(chan struct{})
	go func() { close(started); r := l.acquire(40); close(acquired); r(); close(done) }()
	<-started
	select {
	case <-acquired:
		t.Fatal("memory budget exceeded")
	case <-time.After(15 * time.Millisecond):
	}
	release()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("waiter not released")
	}
	r1 := l.acquire(1)
	r2 := l.acquire(1)
	done = make(chan struct{})
	go func() { r := l.acquire(1); r(); close(done) }()
	select {
	case <-done:
		t.Fatal("worker cap exceeded")
	case <-time.After(15 * time.Millisecond):
	}
	r1()
	r2()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker not released")
	}
	r := l.acquire(1000)
	l.mu.Lock()
	if l.used != 100 || l.active != 1 {
		t.Error("oversized job must run alone")
	}
	l.mu.Unlock()
	r()
}

func TestConversionMemoryConservativeFallback(t *testing.T) {
	if got := conversionMemory([]byte("bad")); got != preparationMemory {
		t.Fatal(got)
	}
	if got := conversionMemory(pngBytes(t, flatImage(16, 32))); got != (64<<20)+16*32*16 {
		t.Fatal(got)
	}
}

// Optional benchmark against actual downloaded strips. Input files remain in
// work/ and are not committed with the source or included in the app.
func BenchmarkPreparationRealWebP(b *testing.B) {
	dir := os.Getenv("PREPARATION_BENCH_DIR")
	if dir == "" {
		b.Skip("requires local fixtures")
	}
	names, err := filepath.Glob(filepath.Join(dir, "*.webp"))
	if err != nil || len(names) == 0 {
		b.Fatal("missing WebP fixtures")
	}
	var pages []*downloader.File
	for _, p := range names {
		data, err := os.ReadFile(p)
		if err != nil {
			b.Fatal(err)
		}
		pages = append(pages, &downloader.File{Data: data})
	}
	for _, workers := range []int{1, 4} {
		b.Run(fmt.Sprintf("workers-%d", workers), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				files := namePagesWithWorkers(pages, grabber.ConvertFormats{"webp": true}, nil, 90, FormatPDF, workers)
				if len(files) != len(pages) {
					b.Fatal("missing images")
				}
			}
		})
	}
}
