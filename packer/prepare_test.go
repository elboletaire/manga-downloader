// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
)

func TestParallelPreparationKeepsOrderAndBytes(t *testing.T) {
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
	got := namePagesWithWorkers(pages, formats, nil, 90, FormatPDF, 4)
	if peak.Load() < 2 || peak.Load() > 4 {
		t.Fatalf("concurrency=%d", peak.Load())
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
	budget := int64(768 << 20)
	if got := conversionMemory([]byte("bad"), budget); got != budget {
		t.Fatal(got)
	}
	if got := conversionMemory(pngBytes(t, flatImage(16, 32)), budget); got != (64<<20)+16*32*16 {
		t.Fatal(got)
	}
}

func TestPreparationDefaultAndScaledMemory(t *testing.T) {
	for _, workers := range []int{0, 1, 4, 8, 24} {
		p := NewPreparation(workers)
		want := workers
		if want == 0 {
			want = runtime.GOMAXPROCS(0)
		}
		if p.conversions.limit != want || p.conversions.budget != int64(want)*conversionWorkerMemory {
			t.Fatalf("workers %d: limit=%d budget=%d", workers, p.conversions.limit, p.conversions.budget)
		}
		// A normal 800 x 14,300 strip can fill every configured slot.
		estimate := int64(64<<20) + 800*14300*16
		if p.conversions.budget/estimate < int64(want) {
			t.Fatal("memory budget prevents using the configured workers")
		}
	}
}

func TestConversionLimiterDoesNotLetSmallPagesPassALargeWaiter(t *testing.T) {
	l := newConversionLimiter(4, 100)
	releaseFirst := l.acquire(50)
	order := make(chan string, 2)
	releaseLarge := make(chan struct{})
	go func() {
		release := l.acquire(100)
		order <- "large"
		<-releaseLarge
		release()
	}()
	// Wait until the large request is queued, rather than relying on scheduling.
	deadline := time.Now().Add(5 * time.Second)
	for {
		l.mu.Lock()
		queued := l.nextTicket == 2
		l.mu.Unlock()
		if queued {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("large request did not queue")
		}
		time.Sleep(time.Millisecond)
	}
	go func() { release := l.acquire(20); order <- "small"; release() }()
	select {
	case got := <-order:
		t.Fatalf("%s passed a large queued page", got)
	case <-time.After(20 * time.Millisecond):
	}
	releaseFirst()
	select {
	case got := <-order:
		if got != "large" {
			t.Fatalf("first admitted %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("large page starved")
	}
	close(releaseLarge)
	select {
	case got := <-order:
		if got != "small" {
			t.Fatal(got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("small page not released")
	}
}

func TestPreparationLimitsAreSharedAcrossPackJobs(t *testing.T) {
	data := pngBytes(t, flatImage(8, 8))
	old := decodeImage
	t.Cleanup(func() { decodeImage = old })
	for _, workers := range []int{1, 4, 8} {
		t.Run(fmt.Sprint(workers), func(t *testing.T) {
			p := NewPreparation(workers)
			started := make(chan struct{}, 24)
			gate := make(chan struct{})
			var active, peak atomic.Int32
			decodeImage = func(data []byte) (image.Image, error) {
				n := active.Add(1)
				for prior := peak.Load(); n > prior; prior = peak.Load() {
					if peak.CompareAndSwap(prior, n) {
						break
					}
				}
				started <- struct{}{}
				<-gate
				defer active.Add(-1)
				return old(data)
			}
			s := &fakeSite{title: "Test", template: FilenameTemplateDefault, convert: grabber.ConvertFormats{"png": true}}
			dir := t.TempDir()
			errs := make(chan error, 3)
			for chapter := range 3 {
				go func() {
					var pages []*downloader.File
					for range 8 {
						pages = append(pages, &downloader.File{Data: data})
					}
					_, err := PackSingle(dir, s, &DownloadedChapter{Chapter: &grabber.Chapter{Number: float64(chapter + 1)}, Files: pages}, func(int, int) {}, p)
					errs <- err
				}()
			}
			for range workers {
				select {
				case <-started:
				case <-time.After(5 * time.Second):
					close(gate)
					t.Fatal("configured workers not used")
				}
			}
			close(gate)
			for range 3 {
				if err := <-errs; err != nil {
					t.Fatal(err)
				}
			}
			if peak.Load() != int32(workers) {
				t.Fatalf("peak %d, want %d", peak.Load(), workers)
			}
		})
	}
}

func TestPreparationWarningsStayInPageOrder(t *testing.T) {
	warnings := captureWarnings(t)
	var pages []*downloader.File
	for i := range 3 {
		pages = append(pages, &downloader.File{Data: pngBytes(t, flatImage(8+i, 8))})
	}
	old := decodeImage
	t.Cleanup(func() { decodeImage = old })
	lastStarted := make(chan struct{})
	decodeImage = func(data []byte) (image.Image, error) {
		if bytes.Equal(data, pages[2].Data) {
			close(lastStarted)
		}
		if bytes.Equal(data, pages[0].Data) {
			<-lastStarted
		}
		return nil, errors.New("test failure")
	}
	got := namePagesWithWorkers(pages, grabber.ConvertFormats{"png": true}, nil, 90, FormatCBZ, 3)
	if len(*warnings) != 3 {
		t.Fatalf("warnings: %q", *warnings)
	}
	for i, w := range *warnings {
		if !strings.Contains(w, fmt.Sprintf("page %03d", i)) || !bytes.Equal(got[i].Data, pages[i].Data) {
			t.Fatalf("page %d: %q", i, w)
		}
	}
}

func TestAVIFEstimateReadsSpatialPropertiesWithoutDecoding(t *testing.T) {
	box := func(kind string, body []byte) []byte {
		data := make([]byte, 8+len(body))
		binary.BigEndian.PutUint32(data, uint32(len(data)))
		copy(data[4:8], kind)
		copy(data[8:], body)
		return data
	}
	ispe := func(w, h uint32) []byte {
		body := make([]byte, 12)
		binary.BigEndian.PutUint32(body[4:8], w)
		binary.BigEndian.PutUint32(body[8:12], h)
		return box("ispe", body)
	}
	ftyp := box("ftyp", []byte("avif\x00\x00\x00\x00avif"))
	properties := append(ispe(800, 14300), ispe(160, 100)...)
	meta := box("meta", append(make([]byte, 4), box("iprp", box("ipco", properties))...))
	data := append(ftyp, meta...)
	budget := int64(8) * conversionWorkerMemory
	if got := conversionMemory(data, budget); got != int64(64<<20)+800*14300*16 {
		t.Fatal(got)
	}
	// There is no AV1 payload: estimating must not attempt to decode the image.
	for _, bad := range [][]byte{data[:len(data)-1], ftyp, append(ftyp, []byte("ispe")...)} {
		if got := conversionMemory(bad, budget); got != budget {
			t.Fatalf("malformed AVIF estimate %d, want whole budget", got)
		}
	}
	actual := avifBytes(t, gradientImage(16, 32))
	if got := conversionMemory(actual, budget); got != int64(64<<20)+16*32*16 {
		t.Fatalf("real AVIF: %d", got)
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

// BenchmarkPreparationAcrossChapters compares master's independent serial
// chapters with one shared conversion limit, so chapter fan-out is included.
func BenchmarkPreparationAcrossChapters(b *testing.B) {
	dir := os.Getenv("PREPARATION_BENCH_DIR")
	if dir == "" {
		b.Skip("requires local fixtures")
	}
	names, err := filepath.Glob(filepath.Join(dir, "*.webp"))
	if err != nil || len(names) == 0 {
		b.Fatal("missing WebP fixtures")
	}
	var pages []*downloader.File
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			b.Fatal(err)
		}
		pages = append(pages, &downloader.File{Data: data})
	}
	for _, chapters := range []int{1, 5} {
		for _, mode := range []struct {
			name    string
			workers int
			shared  bool
		}{
			{"serial-per-chapter", 1, false},
			{"serial-run", 1, true},
			{"workers-4", 4, true},
			{"automatic", 0, true},
		} {
			b.Run(fmt.Sprintf("chapters-%d/%s", chapters, mode.name), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					shared := NewPreparation(mode.workers)
					var wg sync.WaitGroup
					for range chapters {
						wg.Go(func() {
							p := shared
							if !mode.shared {
								p = NewPreparation(mode.workers)
							}
							files := namePages(pages, grabber.ConvertFormats{"webp": true}, nil, 90, FormatPDF, p)
							if len(files) != len(pages) {
								b.Error("missing images")
							}
						})
					}
					wg.Wait()
				}
			})
		}
	}
}
