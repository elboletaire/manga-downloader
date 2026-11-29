// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/notice"
)

type gpuWorker struct {
	cmd    *exec.Cmd
	input  io.WriteCloser
	output *bufio.Reader
}
type gpuPool struct {
	path      string
	slots     chan *gpuWorker
	disabled  atomic.Bool
	announced sync.Once
}

func newGPUPool(path string, workers int) *gpuPool {
	p := &gpuPool{path: path, slots: make(chan *gpuWorker, workers)}
	for range workers {
		p.slots <- nil
	}
	return p
}

// Settings cannot change during a run. Replacing an idle pool releases its
// persistent processes before a different worker count starts the next run.
var gpuPoolMu sync.Mutex
var activeGPUPool *gpuPool
var preparationRuns int

// BeginPreparationRun keeps helpers warm only while downloads are active.
// Call the returned function after all packing goroutines have finished.
// Overlapping runs share ownership, so finishing one cannot stop another's helpers.
func BeginPreparationRun() func() {
	gpuPoolMu.Lock()
	preparationRuns++
	gpuPoolMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			gpuPoolMu.Lock()
			defer gpuPoolMu.Unlock()
			preparationRuns--
			if preparationRuns == 0 && activeGPUPool != nil {
				activeGPUPool.close()
				activeGPUPool = nil
			}
		})
	}
}

var findGPUPool = func(workers int) *gpuPool {
	gpuPoolMu.Lock()
	defer gpuPoolMu.Unlock()
	workers = max(1, min(64, workers))
	// Concurrent downloads share the pool chosen by the first active run.
	// Never resize a pool while another packing goroutine can still use it.
	if activeGPUPool != nil && (preparationRuns > 0 || cap(activeGPUPool.slots) == workers) {
		return activeGPUPool
	}
	if activeGPUPool != nil {
		activeGPUPool.close()
		activeGPUPool = nil
	}
	exe, err := os.Executable()
	if err != nil || runtime.GOOS != "windows" {
		return nil
	}
	path := filepath.Join(filepath.Dir(exe), "gpu-image-helper", "gpu-image-helper.exe")
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return nil
	}
	activeGPUPool = newGPUPool(path, workers)
	return activeGPUPool
}

func (p *gpuPool) close() {
	for range cap(p.slots) {
		if w := <-p.slots; w != nil {
			w.stop()
		}
	}
}

func startGPUWorker(path string) (*gpuWorker, error) {
	cmd := exec.Command(path)
	hideGPUHelper(cmd)
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return nil, err
	}
	return &gpuWorker{cmd: cmd, input: input, output: bufio.NewReader(output)}, nil
}

func (w *gpuWorker) stop() { w.input.Close(); w.cmd.Process.Kill(); w.cmd.Wait() }

func (w *gpuWorker) batch(images [][]byte, quality int) ([][]byte, error) {
	var request bytes.Buffer
	request.WriteString("MGPU")
	binary.Write(&request, binary.LittleEndian, uint32(quality))
	binary.Write(&request, binary.LittleEndian, uint32(len(images)))
	for _, data := range images {
		binary.Write(&request, binary.LittleEndian, uint32(len(data)))
		request.Write(data)
	}
	if _, err := io.Copy(w.input, &request); err != nil {
		return nil, err
	}
	header := make([]byte, 8)
	if _, err := io.ReadFull(w.output, header); err != nil {
		return nil, err
	}
	if string(header[:4]) != "MGPU" || binary.LittleEndian.Uint32(header[4:]) != uint32(len(images)) {
		return nil, errors.New("invalid GPU helper response")
	}
	out := make([][]byte, len(images))
	for i := range out {
		var size uint32
		if err := binary.Read(w.output, binary.LittleEndian, &size); err != nil {
			return nil, err
		}
		if size > 128<<20 {
			return nil, errors.New("oversized GPU response")
		}
		out[i] = make([]byte, size)
		if _, err := io.ReadFull(w.output, out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (p *gpuPool) batch(images [][]byte, quality int) ([][]byte, error) {
	if p.disabled.Load() {
		return nil, errors.New("GPU helper unavailable")
	}
	w := <-p.slots
	defer func() { p.slots <- w }()
	if w == nil {
		var err error
		w, err = startGPUWorker(p.path)
		if err != nil {
			p.disabled.Store(true)
			return nil, err
		}
	}
	type response struct {
		data [][]byte
		err  error
	}
	done := make(chan response, 1)
	go func(worker *gpuWorker) { data, err := worker.batch(images, quality); done <- response{data, err} }(w)
	var r response
	select {
	case r = <-done:
	case <-time.After(30 * time.Second):
		r.err = errors.New("GPU helper timed out")
	}
	if r.err != nil {
		w.stop()
		w = nil
		p.disabled.Store(true)
		return nil, r.err
	}
	success := false
	for i, data := range r.data {
		original, _, err := image.DecodeConfig(bytes.NewReader(images[i]))
		if err != nil {
			r.data[i] = nil
			continue
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || format != "jpeg" || cfg.Width != original.Width || cfg.Height != original.Height {
			r.data[i] = nil
			continue
		}
		success = true
	}
	if success {
		p.announced.Do(func() { notice.Info("Using GPU-assisted image preparation.") })
	} else {
		p.disabled.Store(true)
	}
	return r.data, nil
}

// Only opaque, lossy WebP is sent to the helper. Transparency, lossless WebP,
// AVIF and all other formats retain the established CPU path. JPEG quality,
// image size, order and compression's keep-original-if-smaller rule still apply.
func gpuEligible(data []byte) bool {
	if len(data) > 64<<20 || extFromContent(data) != "webp" {
		return false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil && cfg.ColorModel == color.YCbCrModel
}

func gpuPrepare(pages []*downloader.File, always, whenSmaller grabber.ConvertFormats, quality int, format string, workers int, prepared ...func()) ([]File, bool) {
	pool := findGPUPool(workers)
	if pool == nil || pool.disabled.Load() {
		return nil, false
	}
	eligible := false
	for _, p := range pages {
		if (always.Has("webp") || whenSmaller.Has("webp")) && gpuEligible(p.Data) {
			eligible = true
			break
		}
	}
	if !eligible {
		return nil, false
	}
	named := make([]File, len(pages))
	var reportMu sync.Mutex
	report := func() {
		reportMu.Lock()
		defer reportMu.Unlock()
		for _, f := range prepared {
			if f != nil {
				f()
			}
		}
	}
	type batch struct {
		indices []int
		images  [][]byte
	}
	var batches []batch
	var pending batch
	var memory int64
	flush := func() {
		if len(pending.indices) > 0 {
			batches = append(batches, pending)
			pending = batch{}
			memory = 0
		}
	}
	for i, p := range pages {
		if (always.Has("webp") || whenSmaller.Has("webp")) && gpuEligible(p.Data) {
			estimate := conversionMemory(p.Data)
			if len(pending.indices) >= 8 || memory+estimate > 2<<30 {
				flush()
			}
			pending.indices = append(pending.indices, i)
			pending.images = append(pending.images, p.Data)
			memory += estimate
		} else {
			named[i] = preparePage(i, p, always, whenSmaller, quality, format)
			report()
		}
	}
	flush()
	jobs := make(chan batch)
	var wg sync.WaitGroup
	for range min(len(batches), max(1, workers)) {
		wg.Go(func() {
			for job := range jobs {
				out, err := pool.batch(job.images, quality)
				for n, i := range job.indices {
					if err != nil || len(out[n]) == 0 {
						named[i] = preparePage(i, pages[i], always, whenSmaller, quality, format)
					} else {
						data, ext := out[n], "jpg"
						if !always.Has("webp") && len(data) >= len(pages[i].Data) {
							data, ext = pages[i].Data, "webp"
						}
						named[i] = File{Name: fmt.Sprintf("%03d.%s", i, ext), Data: data}
					}
					report()
				}
			}
		})
	}
	for _, job := range batches {
		jobs <- job
	}
	close(jobs)
	wg.Wait()
	return named, true
}
