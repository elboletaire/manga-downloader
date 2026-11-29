// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
)

type discardWriteCloser struct{ io.Writer }

func TestProcessorModeControlsGPUHelpers(t *testing.T) {
	old := findGPUPool
	defer func() { findGPUPool = old }()
	for _, cpuOnly := range []bool{true, false} {
		calls := 0
		findGPUPool = func(workers int) *gpuPool {
			calls++
			if workers != 8 {
				t.Errorf("GPU mode requested %d workers, want 8", workers)
			}
			return nil
		}
		site := &fakeSite{cpuOnly: cpuOnly, gpuWorkers: 8}
		pages := []*downloader.File{{Data: tinyWebP}, {Data: tinyWebP}}
		formats := grabber.ConvertFormats{"webp": true}
		prepared := 0
		got := namePagesForSite(pages, formats, nil, 90, FormatPDF, site, func() { prepared++ })
		if prepared != 2 {
			t.Fatalf("prepared %d pages, want 2", prepared)
		}
		for i := range got {
			want := preparePage(i, pages[i], formats, nil, 90, FormatPDF)
			if got[i].Name != want.Name || !bytes.Equal(got[i].Data, want.Data) {
				t.Fatal("processor mode changed fallback images")
			}
		}
		if cpuOnly && calls != 0 {
			t.Fatal("CPU mode initialized GPU helpers")
		}
		if !cpuOnly && calls != 1 {
			t.Fatal("GPU mode did not try the GPU helper")
		}
	}
}

func TestPreparationCleanupWaitsForLastRun(t *testing.T) {
	oldPool, oldRuns := activeGPUPool, preparationRuns
	activeGPUPool, preparationRuns = newGPUPool("unused", 3), 0
	defer func() { activeGPUPool, preparationRuns = oldPool, oldRuns }()
	pool := activeGPUPool
	first, second := BeginPreparationRun(), BeginPreparationRun()
	if findGPUPool(8) != pool {
		t.Fatal("resized a pool still owned by active runs")
	}
	first()
	first() // releasing twice must not release the other run's ownership
	if preparationRuns != 1 || activeGPUPool != pool || len(pool.slots) != 3 {
		t.Fatal("cleaned up while another run was active")
	}
	second()
	if preparationRuns != 0 || activeGPUPool != nil || len(pool.slots) != 0 {
		t.Fatal("idle GPU pool was retained")
	}
}

func (discardWriteCloser) Close() error { return nil }

func TestGPUProtocolRejectsMalformedAndOversizedResponses(t *testing.T) {
	for _, data := range [][]byte{[]byte("WRONG!!!"), append([]byte("MGPU\x01\x00\x00\x00"), []byte{255, 255, 255, 255}...)} {
		w := gpuWorker{input: discardWriteCloser{io.Discard}, output: bufio.NewReader(bytes.NewReader(data))}
		if _, err := w.batch([][]byte{{1}}, 90); err == nil {
			t.Fatal("invalid response accepted")
		}
	}
}

func TestGPUProtocolPreservesBinaryImagePayload(t *testing.T) {
	var response bytes.Buffer
	response.WriteString("MGPU")
	binary.Write(&response, binary.LittleEndian, uint32(1))
	binary.Write(&response, binary.LittleEndian, uint32(4))
	response.Write([]byte{0, 10, 255, 13})
	var request bytes.Buffer
	w := gpuWorker{input: discardWriteCloser{&request}, output: bufio.NewReader(&response)}
	data, err := w.batch([][]byte{{9, 0, 10}}, 90)
	if err != nil || !bytes.Equal(data[0], []byte{0, 10, 255, 13}) {
		t.Fatal(data, err)
	}
	if !bytes.Equal(request.Bytes()[:4], []byte("MGPU")) {
		t.Fatal("missing request header")
	}
}

func TestMissingGPUHelperFallsBackToCPU(t *testing.T) {
	old := findGPUPool
	defer func() { findGPUPool = old }()
	p := newGPUPool(filepath.Join(t.TempDir(), "absent.exe"), 2)
	findGPUPool = func(int) *gpuPool { return p }
	if !gpuEligible(tinyWebP) {
		t.Skip("fixture is not opaque WebP")
	}
	pages := []*downloader.File{{Data: tinyWebP}, {Data: tinyWebP}}
	got := namePages(pages, grabber.ConvertFormats{"webp": true}, nil, 90, FormatPDF)
	for i := range got {
		want := preparePage(i, pages[i], grabber.ConvertFormats{"webp": true}, nil, 90, FormatPDF)
		if got[i].Name != want.Name || !bytes.Equal(got[i].Data, want.Data) {
			t.Fatal("CPU fallback changed output")
		}
	}
}

func BenchmarkGPUPreparationInstances(b *testing.B) {
	helper := os.Getenv("PREPARATION_GPU_HELPER")
	dir := os.Getenv("PREPARATION_BENCH_DIR")
	if helper == "" || dir == "" {
		b.Skip("requires local GPU helper and fixtures")
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.webp"))
	if len(paths) != 8 {
		b.Fatal("expected eight fixtures")
	}
	var pages []*downloader.File
	for range 4 {
		for _, p := range paths {
			data, err := os.ReadFile(p)
			if err != nil {
				b.Fatal(err)
			}
			pages = append(pages, &downloader.File{Data: data})
		}
	}
	old := findGPUPool
	defer func() { findGPUPool = old }()
	for _, workers := range []int{1, 2, 4} {
		b.Run(map[int]string{1: "1-instance", 2: "2-instances", 4: "4-instances"}[workers], func(b *testing.B) {
			p := newGPUPool(helper, workers)
			findGPUPool = func(int) *gpuPool { return p }
			defer func() {
				for range workers {
					if w := <-p.slots; w != nil {
						w.stop()
					}
				}
			}()
			// Warm every persistent process before measuring throughput.
			namePagesWithWorkers(pages, grabber.ConvertFormats{"webp": true}, nil, 90, FormatPDF, 4)
			if p.disabled.Load() {
				b.Fatal("GPU helper unavailable")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				out := namePagesWithWorkers(pages, grabber.ConvertFormats{"webp": true}, nil, 90, FormatPDF, 4)
				if len(out) != 32 {
					b.Fatal("missing outputs")
				}
			}
			b.StopTimer()
		})
	}
}

func TestGPURealBundleEndToEnd(t *testing.T) {
	helper := os.Getenv("PREPARATION_GPU_HELPER")
	dir := os.Getenv("PREPARATION_BENCH_DIR")
	if helper == "" || dir == "" {
		t.Skip("requires local helper and image fixtures")
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.webp"))
	if len(paths) != 8 {
		t.Fatal("missing fixtures")
	}
	var chapters []*DownloadedChapter
	for ch := 0; ch < 4; ch++ {
		d := &DownloadedChapter{Chapter: &grabber.Chapter{Number: float64(ch + 1), Title: "GPU check"}}
		for _, p := range paths {
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			d.Files = append(d.Files, &downloader.File{Data: data})
		}
		chapters = append(chapters, d)
	}
	old := findGPUPool
	defer func() { findGPUPool = old }()
	p := newGPUPool(helper, 8)
	oldActive := activeGPUPool
	activeGPUPool = p
	release := BeginPreparationRun()
	defer func() { release(); activeGPUPool = oldActive }()
	findGPUPool = func(workers int) *gpuPool {
		if workers != 8 {
			t.Errorf("GPU pipeline requested %d workers, want 8", workers)
		}
		return p
	}
	outdir := os.Getenv("PREPARATION_GPU_QA_DIR")
	if outdir == "" {
		outdir = t.TempDir()
	}
	site := &fakeSite{title: "GPU output check", template: FilenameTemplateDefault, format: FormatPDF, gpuWorkers: 8}
	var snapshots []Progress
	filename, err := PackBundle(outdir, site, chapters, "1-4", func(int, int) {}, func(p Progress) { snapshots = append(snapshots, p) })
	if err != nil {
		t.Fatal(err)
	}
	if p.disabled.Load() {
		t.Fatal("GPU path disabled")
	}
	last := snapshots[len(snapshots)-1]
	if last != (Progress{Phase: "finished", Prepared: 32, Written: 32, Total: 32}) {
		t.Fatal(last)
	}
	raw := verifyPDF(t, filepath.Join(outdir, filename))
	if bytes.Count(raw, []byte("/Type /Page /Parent")) != 32 {
		t.Fatal("missing PDF pages")
	}
	for i := 1; i < len(snapshots); i++ {
		if snapshots[i].Prepared < snapshots[i-1].Prepared {
			t.Fatal("progress regressed")
		}
	}
	t.Log("Verified GPU PDF:", filepath.Join(outdir, filename))
	var workers []*gpuWorker
	for range cap(p.slots) {
		workers = append(workers, <-p.slots)
	}
	for _, w := range workers {
		p.slots <- w
	}
	release()
	if activeGPUPool != nil {
		t.Fatal("finished run retained its GPU pool")
	}
	for _, w := range workers {
		if w != nil && w.cmd.ProcessState == nil {
			t.Fatal("GPU helper was not reaped")
		}
	}
	t.Log("Verified finished-run cleanup: all GPU helper processes exited")
}
