// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"unicode"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
	"github.com/elboletaire/manga-downloader/pagecheck"
	"github.com/elboletaire/manga-downloader/ranges"
)

// The progress bars split each page's step in two: DownloadWeight once the
// page is fetched and ArchiveWeight once it's written to the archive. A bar
// fills 80% while downloading and 20% while archiving, which is why archiving
// is the small share even when it's slow (AVIF conversion).
const (
	DownloadWeight = 4
	ArchiveWeight  = 1
)

// Events receives the progress of Download, in the order it happens. Calls
// come from several goroutines at once (chapters download concurrently), so
// implementations must be safe for concurrent use. A chapter is identified by
// the *grabber.Chapter its fetch returned; a chapter whose fetch failed is
// identified by its listing entry instead. FetchChapter waits for the pages in
// flight, so a chapter's page events all precede its DownloadFailed.
type Events interface {
	// BundleStart is called in bundle mode, before any chapter is downloaded,
	// with the page total the bundle will go through; it's called again when
	// a chapter's download finds other pages, with the corrected total
	BundleStart(pages int64)
	// FetchFailed reports a chapter that couldn't be fetched; it's skipped
	FetchFailed(listed grabber.Filterable, err error)
	// Skipped reports a chapter whose pages were all excluded by --skip-pages
	Skipped(c *grabber.Chapter)
	// Exists reports a chapter whose file, named name, is already in the output
	// directory (--skip-existing), before its pages are fetched (with its listing
	// entry) or after the fetch when the name only came out then (fetched chapter)
	Exists(listed grabber.Filterable, name string)
	// FilenameFailed reports a chapter whose filename couldn't be built
	FilenameFailed(c *grabber.Chapter, err error)
	// Fetching reports a chapter whose page list is about to be fetched, then
	// FetchFailed or Fetched follows. Bundle mode's totals pass doesn't report
	// it: the bundle's row already says it is gathering info.
	Fetching(listed grabber.Filterable)
	// Fetched pairs a listing entry reported by Fetching with the chapter its
	// fetch returned, which the later events identify it by
	Fetched(listed grabber.Filterable, c *grabber.Chapter)
	// Started reports a chapter about to download its pages
	Started(c *grabber.Chapter)
	// Page reports the outcome of one page: err is nil on success, and idx is
	// the page's index in c.Pages
	Page(c *grabber.Chapter, idx int, err error)
	// DownloadFailed reports a chapter whose download was aborted, that came
	// with no pages to download (ErrNoPages), or whose pages are one repeated
	// image (pagecheck.ErrPlaceholder)
	DownloadFailed(c *grabber.Chapter, err error)
	// Archived reports one page written to the chapter's archive (not bundle mode)
	Archived(c *grabber.Chapter)
	// Packed reports the end of a chapter's packing (not bundle mode), with
	// the file it wrote and the error, if any
	Packed(c *grabber.Chapter, name string, err error)
	// Downloaded reports a chapter kept for the bundle (bundle mode)
	Downloaded(c *grabber.Chapter)
	// BundlePacking is called once all chapters are downloaded and the
	// bundle archive is about to be written (bundle mode)
	BundlePacking()
	// BundleArchived reports n pages written to the bundle archive (bundle mode)
	BundleArchived(n int)

	// The volume events (--volumes) come on top of the chapter ones. A
	// chapter in a volume gets the same events as a bundled one (Started,
	// Page, Downloaded and the failures, never Archived or Packed), and is
	// told apart from the chapters packed on their own by VolumeChapter.

	// VolumeStart is called once per volume, in order, before any chapter is
	// downloaded. Its page total is only known as its chapters start, so
	// its progress comes from VolumeProgress rather than from page counts.
	VolumeStart(v *Volume)
	// VolumeChapter reports that the fetched chapter c goes into v. It comes
	// right after the fetch, before any other event about c.
	VolumeChapter(v *Volume, c *grabber.Chapter)
	// VolumePacking is called once every chapter of v is done (downloaded or
	// failed) and its archive is about to be written
	VolumePacking(v *Volume)
	// VolumeProgress reports how far along v is, from 0 to 1: each of its
	// chapters weighs the same in the download share (by its pages once it
	// starts, in full once it's done or failed), and the archive's pages make
	// up the rest. It never decreases, and the calls for one volume
	// arrive in order, so renderers can show it as is. It doesn't reach 1 for
	// a volume that fails; VolumePacked says how it ended.
	VolumeProgress(v *Volume, fraction float64)
	// VolumePacked reports the end of v, with the file it wrote and the error,
	// if any: a packing error, ErrEmptyVolume when none of its chapters could
	// be downloaded, ErrSkippedVolume when --skip-pages emptied all of them
	// (already reported by Skipped, so not a failure), or the context's error when the run was cancelled before
	// all of them started
	VolumePacked(v *Volume, name string, err error)
}

// NoEvents ignores every event. Embed it to implement only the events you need.
type NoEvents struct{}

func (NoEvents) BundleStart(int64)                            {}
func (NoEvents) FetchFailed(grabber.Filterable, error)        {}
func (NoEvents) Skipped(*grabber.Chapter)                     {}
func (NoEvents) Exists(grabber.Filterable, string)            {}
func (NoEvents) FilenameFailed(*grabber.Chapter, error)       {}
func (NoEvents) Fetching(grabber.Filterable)                  {}
func (NoEvents) Fetched(grabber.Filterable, *grabber.Chapter) {}
func (NoEvents) Started(*grabber.Chapter)                     {}
func (NoEvents) Page(*grabber.Chapter, int, error)            {}
func (NoEvents) DownloadFailed(*grabber.Chapter, error)       {}
func (NoEvents) Archived(*grabber.Chapter)                    {}
func (NoEvents) Packed(*grabber.Chapter, string, error)       {}
func (NoEvents) Downloaded(*grabber.Chapter)                  {}
func (NoEvents) BundlePacking()                               {}
func (NoEvents) BundleArchived(int)                           {}
func (NoEvents) VolumeStart(*Volume)                          {}
func (NoEvents) VolumeChapter(*Volume, *grabber.Chapter)      {}
func (NoEvents) VolumePacking(*Volume)                        {}
func (NoEvents) VolumeProgress(*Volume, float64)              {}
func (NoEvents) VolumePacked(*Volume, string, error)          {}

// ErrEmptyVolume is the VolumePacked error of a volume none of whose chapters
// could be downloaded, which leaves nothing to pack
var ErrEmptyVolume = errors.New("none of its chapters could be downloaded")

// ErrLocked is the FetchFailed error of a chapter the listing marks as locked.
// It's reported without fetching the chapter, as a reader of it gets no pages
var ErrLocked = errors.New("locked chapter")

// ErrChecksUnsolved is the FetchFailed error of a chapter left in a run after
// the browser check went unsolved several times in a row: it's reported
// without fetching it, so no further window is opened
var ErrChecksUnsolved = errors.New("skipped: the browser check went unsolved three times in a row")

// checksGaveUp and resetChecks are browser.GaveUp and browser.ResetChecks; vars
// so the tests can stub them
var (
	checksGaveUp = browser.GaveUp
	resetChecks  = browser.ResetChecks
)

// ErrSkippedVolume is the VolumePacked error of a volume whose chapters were
// all skipped by --skip-pages: there's nothing to pack, and nothing failed
var ErrSkippedVolume = errors.New("--skip-pages excludes every page of its chapters")

// ErrExists is the VolumePacked or Download error of a volume or bundle whose
// file is already in the output directory, with --skip-existing. Nothing is
// fetched or written for it, and nothing failed.
var ErrExists = errors.New("already exists in the output directory")

// ErrNoPages is the DownloadFailed error of a chapter the site fetched with no
// pages, which --skip-pages didn't empty (that one is Skipped)
var ErrNoPages = errors.New("no pages found")

// downloadShare and archiveShare are the parts of a volume's fraction that
// its downloads and its archive fill: 0.8 and 0.2 with the weights above
const (
	downloadShare = float64(DownloadWeight) / (DownloadWeight + ArchiveWeight)
	archiveShare  = float64(ArchiveWeight) / (DownloadWeight + ArchiveWeight)
)

// volumeRun tracks a volume through the download: it's packed by whichever
// of its chapters finishes last
type volumeRun struct {
	v  *Volume
	ev Events

	mu        sync.Mutex
	remaining int
	// downloaded holds the chapters kept for packing, by listing entry
	downloaded map[grabber.Filterable]*packer.DownloadedChapter
	// skipped counts the chapters --skip-pages emptied
	skipped int
	packed  bool

	// chapters is the progress of each started or finished chapter, by
	// listing entry. archived and archiveTotal are the archive's pages, the
	// total known once packing starts. reported is the last VolumeProgress.
	chapters     map[grabber.Filterable]*chapterProgress
	archived     int
	archiveTotal int
	reported     float64
}

// chapterProgress is a volume chapter's share of the download share
type chapterProgress struct {
	done, total int
	finished    bool
}

func (p *chapterProgress) fraction() float64 {
	switch {
	case p.finished:
		return 1
	case p.total <= 0:
		return 0
	}
	return float64(p.done) / float64(p.total)
}

func newVolumeRun(v *Volume, ev Events) *volumeRun {
	return &volumeRun{v: v, ev: ev, remaining: len(v.Chapters), downloaded: map[grabber.Filterable]*packer.DownloadedChapter{}, chapters: map[grabber.Filterable]*chapterProgress{}}
}

// chapter returns the progress of a listed chapter. Callers hold mu.
func (r *volumeRun) chapter(listed grabber.Filterable) *chapterProgress {
	p := r.chapters[listed]
	if p == nil {
		p = &chapterProgress{}
		r.chapters[listed] = p
	}
	return p
}

// report sends VolumeProgress when the volume moved forward. It's called
// with mu held, which keeps one volume's reports in order: a page finishing
// in another goroutine can't overtake it with an older value.
func (r *volumeRun) report() {
	sum := 0.0
	for _, p := range r.chapters {
		sum += p.fraction()
	}
	f := sum / float64(len(r.v.Chapters)) * downloadShare
	if r.archiveTotal > 0 {
		f += float64(r.archived) / float64(r.archiveTotal) * archiveShare
	}
	// the map's order is random, so the same progress can sum to a value a
	// rounding error above the last one: that isn't a step forward
	if f > r.reported+1e-9 {
		r.reported = f
		r.ev.VolumeProgress(r.v, f)
	}
}

// start records the page count of a listed chapter about to download
func (r *volumeRun) start(listed grabber.Filterable, pages int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.chapter(listed).total = pages
}

// page records one downloaded page of a listed chapter
func (r *volumeRun) page(listed grabber.Filterable) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p := r.chapter(listed); !p.finished && p.done < p.total {
		p.done++
		r.report()
	}
}

// finish records one of the volume's chapters as done, d being nil when it
// failed or was skipped, and reports whether it was the last one
func (r *volumeRun) finish(listed grabber.Filterable, d *packer.DownloadedChapter, skipped bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d != nil {
		r.downloaded[listed] = d
	}
	if skipped {
		r.skipped++
	}
	r.chapter(listed).finished = true
	r.report()
	r.remaining--
	if r.remaining == 0 {
		r.packed = true
		return true
	}
	return false
}

// packing sets the archive's page total, before its pages are written
func (r *volumeRun) packing(pages int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.archiveTotal = pages
}

// archive records one page written to the volume's archive
func (r *volumeRun) archive() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.archived < r.archiveTotal {
		r.archived++
		r.report()
	}
}

// Download fetches, downloads and packs the given chapters, which must already
// be filtered to the requested ranges. skip holds the --skip-pages ranges and
// rng the range text the bundle is named after. Output goes to the settings'
// output directory; bundle mode and the format come from the settings too.
//
// With the settings' Volumes, the chapters are grouped into volumes (see
// GroupVolumes), each packed into one file as soon as all of its chapters are
// done; the chapters outside every volume are packed one file per chapter.
//
// It returns the bundle's filename in bundle mode and an empty string
// otherwise. Chapter failures are reported through ev and don't stop the
// other chapters; only the bundle's own packing error is returned, or an
// invalid Volumes, before anything is fetched. Cancelling ctx stops starting
// new chapters and returns the context's error once the started ones have
// finished.
func (s *Series) Download(ctx context.Context, chapters grabber.Filterables, skip []ranges.Range, rng string, ev Events) (string, error) {
	// Run in a separate frame so downloaded/prepared image buffers are no
	// longer live when unused heap memory is returned to the OS. Desktop apps
	// can otherwise keep a large idle heap until the next allocation or GC.
	defer debug.FreeOSMemory()
	return s.download(ctx, chapters, skip, rng, ev)
}

func (s *Series) download(ctx context.Context, chapters grabber.Filterables, skip []ranges.Range, rng string, ev Events) (string, error) {
	if ev == nil {
		ev = NoEvents{}
	}
	// the unsolved browser checks count per series, so a library run's next
	// series tries again
	resetChecks()
	// settings are read once, here, rather than from the goroutines below
	bundle := s.settings.Bundle
	outDir := s.Dir()
	skipExisting := s.settings.SkipExisting
	format := s.Site.GetFormat()

	// the volume each chapter goes into, nil when packed on its own
	var volumeOf map[grabber.Filterable]*volumeRun
	var runs []*volumeRun
	if !bundle {
		spec, err := ParseVolumes(s.settings.Volumes)
		if err != nil {
			return "", &SettingError{Setting: "volumes", Value: s.settings.Volumes, Err: err}
		}
		if spec != nil {
			volumes, _, err := GroupVolumes(chapters, spec)
			if err != nil {
				return "", &SettingError{Setting: "volumes", Value: s.settings.Volumes, Err: err}
			}
			// checked once, before anything is downloaded: unlike a chapter's,
			// a volume's name failing would waste every chapter in it
			templ := packer.VolumeTemplate(s.Site.GetFilenameTemplate())
			if spec.Parts {
				// parts are named as their chapter, see packer.PackParts
				templ = s.Site.GetFilenameTemplate()
			}
			if _, err := packer.NewFilenameFromTemplate(templ, packer.FilenameTemplateParts{Series: s.Title, Number: "1", Title: VolumeLabel(1), Volume: 1}); err != nil {
				return "", &SettingError{Setting: "filename-template", Value: templ, Err: err}
			}
			volumeOf = map[grabber.Filterable]*volumeRun{}
			// the chapters of the volumes already in the output directory, which aren't fetched
			existing := map[grabber.Filterable]bool{}
			for _, v := range volumes {
				if skipExisting {
					if name, err := s.volumeName(v); err == nil && packer.Exists(outDir, name) {
						ev.VolumeStart(v)
						ev.VolumePacked(v, name, ErrExists)
						for _, chap := range v.Chapters {
							existing[chap] = true
						}
						continue
					}
				}
				r := newVolumeRun(v, ev)
				runs = append(runs, r)
				for _, chap := range v.Chapters {
					volumeOf[chap] = r
				}
			}
			if len(existing) > 0 {
				chapters = chapters.Filter(func(c grabber.Filterable) bool { return !existing[c] })
			}
		}
	}

	// both are created before anything is fetched, so a missing one can't fail
	// every chapter after its pages are downloaded; an empty output directory
	// is the working directory
	if s.settings.OutputDir != "" {
		if err := os.MkdirAll(s.settings.OutputDir, 0o755); err != nil {
			return "", &SettingError{Setting: "output-dir", Value: s.settings.OutputDir, Err: err}
		}
	}
	if s.settings.SeriesFolder {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return "", &SettingError{Setting: "series-folder", Value: outDir, Err: err}
		}
	}

	// a bundle already in the output directory is skipped before anything is fetched
	if bundle && skipExisting {
		if name, err := s.bundleName(chapters, rng); err == nil && packer.Exists(outDir, name) {
			return name, ErrExists
		}
	}

	// done before the first fetch, so every Exists event precedes the first
	// Fetching and a consumer can count the chapters left to download; a
	// volume's chapters are skipped only with their volume (the volume pre-check above)
	if skipExisting && !bundle {
		chapters = chapters.Filter(func(chap grabber.Filterable) bool {
			if volumeOf[chap] != nil {
				return true
			}
			name, err := packer.ChapterName(s.Title, s.Site.GetFilenameTemplate(), format, grabber.ChapterOf(chap))
			if err != nil || !packer.Exists(outDir, name) {
				return true
			}
			ev.Exists(chap, name)
			return false
		})
	}

	// the bundle's page total and each chapter's share of it: a chapter's
	// download may find other pages, or fail, and recount corrects the share
	// under bundleMu, which keeps the BundleStart totals in order
	var bundleMu sync.Mutex
	var totalPages int64
	counted := map[grabber.Filterable]int64{}
	if bundle {
		// same skipping the download below applies, so the total matches
		// what actually gets downloaded. A failed fetch counts 0 here; it's
		// fetched again below, where the failure is reported
		for _, chap := range chapters {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if checksGaveUp() {
				break
			}
			if grabber.LockedOf(chap) {
				continue
			}
			chapter, err := s.Site.FetchChapter(chap)
			if err == nil {
				resetChecks()
			}
			if err == nil && chapter != nil {
				chapter.SkipPages(skip)
				counted[chap] = int64(len(chapter.Pages))
				totalPages += counted[chap]
			}
		}
		ev.BundleStart(totalPages)
	}

	// recount sets chap's pages in the bundle total to pages, the count its
	// own download found. A failed chapter keeps its count: its share stays
	// in the total, which is how the bar shows the failure.
	recount := func(chap grabber.Filterable, pages int64) {
		bundleMu.Lock()
		defer bundleMu.Unlock()
		if pages == counted[chap] {
			return
		}
		totalPages += pages - counted[chap]
		counted[chap] = pages
		ev.BundleStart(totalPages)
	}

	for _, r := range runs {
		ev.VolumeStart(r.v)
	}

	wg := sync.WaitGroup{}
	g := make(chan struct{}, s.Site.GetMaxConcurrency().Chapters)
	// downloaded is appended to from the chapter goroutines
	var mu sync.Mutex
	downloaded := grabber.Filterables{}

loop:
	for _, chap := range chapters {
		// checked first: select picks at random when both cases are ready,
		// which could start one more chapter after a cancellation
		if ctx.Err() != nil {
			break loop
		}
		select {
		case <-ctx.Done():
			break loop
		case g <- struct{}{}:
		}
		wg.Add(1)
		// fetched here, in listing order, as goroutines don't first run in the
		// order they're started (the newest usually runs first); pages still
		// download concurrently
		var chapter *grabber.Chapter
		var err error
		switch {
		case grabber.LockedOf(chap):
		case checksGaveUp():
			err = ErrChecksUnsolved
		default:
			ev.Fetching(chap)
			chapter, err = s.Site.FetchChapter(chap)
			if err == nil {
				resetChecks()
			}
		}

		go func(chap grabber.Filterable, chapter *grabber.Chapter, err error) {
			defer wg.Done()
			defer func() { <-g }()

			run := volumeOf[chap]
			// what the chapter leaves for its volume, nil unless downloaded
			var kept *packer.DownloadedChapter
			skippedAll := false
			if run != nil {
				defer func() {
					if run.finish(chap, kept, skippedAll) {
						s.packVolume(ctx, run, outDir, ev)
					}
				}()
			}

			// a listed lock is failed here, before the reader page is fetched
			if grabber.LockedOf(chap) {
				ev.FetchFailed(chap, ErrLocked)
				return
			}
			if err != nil {
				ev.FetchFailed(chap, err)
				return
			}
			fillVolume(chapter, chap)
			ev.Fetched(chap, chapter)
			if run != nil {
				ev.VolumeChapter(run.v, chapter)
			}

			// drop the excluded pages before anything is downloaded, so a page
			// that's only ads (or one that 404s) costs nothing and can't fail
			// the chapter
			skipped := chapter.SkipPages(skip)
			if bundle {
				recount(chap, int64(len(chapter.Pages)))
			}
			if skipped > 0 && len(chapter.Pages) == 0 {
				ev.Skipped(chapter)
				skippedAll = true
				return
			}
			// nothing to download or pack, so it fails here rather than in the packer
			if len(chapter.Pages) == 0 {
				ev.DownloadFailed(chapter, ErrNoPages)
				return
			}

			// the name checks the template works for the chapter, and its file (the
			// listing may name it differently); a volume's chapters are named by their
			// volume, whose template was checked up front
			if run == nil {
				name, err := packer.ChapterName(s.Title, s.Site.GetFilenameTemplate(), format, chapter)
				if err != nil {
					ev.FilenameFailed(chapter, err)
					return
				}
				if skipExisting && !bundle && packer.Exists(outDir, name) {
					ev.Exists(chapter, name)
					return
				}
			}

			ev.Started(chapter)
			if run != nil {
				run.start(chap, len(chapter.Pages))
			}

			files, err := downloader.FetchChapter(ctx, s.Site, chapter, func(_ int, idx int, err error) {
				ev.Page(chapter, idx, err)
				if run != nil && err == nil {
					run.page(chap)
				}
			})
			if err != nil {
				ev.DownloadFailed(chapter, err)
				return
			}
			// one repeated image is a host's placeholder: fail it before it's packed,
			// so the placeholder isn't saved and --skip-existing doesn't keep it
			var pc pagecheck.Counter
			for _, f := range files {
				pc.AddData(f.Data)
			}
			if err := pc.Err(); err != nil {
				ev.DownloadFailed(chapter, err)
				return
			}

			d := &packer.DownloadedChapter{
				Chapter: chapter,
				Files:   files,
			}

			switch {
			case run != nil:
				ev.Downloaded(chapter)
				kept = d
			case !bundle:
				name, err := packer.PackSingle(outDir, s.Title, s.Site, d, func(_, _ int) {
					ev.Archived(chapter)
				})
				ev.Packed(chapter, name, err)
			default:
				ev.Downloaded(chapter)
				// kept in memory only for the bundle, which is packed at the end
				mu.Lock()
				downloaded = append(downloaded, d)
				mu.Unlock()
			}
		}(chap, chapter, err)
	}
	// wait for all routines to finish
	wg.Wait()

	// a volume some of whose chapters never started (the run was cancelled)
	// isn't packed: it would silently miss them
	for _, r := range runs {
		if !r.packed {
			ev.VolumePacked(r.v, "", ctx.Err())
		}
	}

	// a cancelled run doesn't pack what it has: a bundle would silently miss
	// the chapters that never started
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !bundle {
		return "", nil
	}

	// resort downloaded
	downloaded = downloaded.SortByNumber()

	dc := []*packer.DownloadedChapter{}
	// convert slice back to DownloadedChapter
	for _, d := range downloaded {
		dc = append(dc, d.(*packer.DownloadedChapter))
	}

	ev.BundlePacking()
	return packer.PackBundle(outDir, s.Title, s.Site, dc, rng, func(page, _ int) {
		ev.BundleArchived(page)
	})
}

// fillVolume gives a fetched chapter the volume its listing entry has, as
// most grabbers build the fetched chapter afresh, without one
func fillVolume(chapter *grabber.Chapter, listed grabber.Filterable) {
	if chapter.Volume == 0 {
		chapter.Volume = grabber.VolumeOf(listed)
	}
}

// volumeName names v's file as packVolume or packParts will, from its listed chapters
func (s *Series) volumeName(v *Volume) (string, error) {
	templ, format := s.Site.GetFilenameTemplate(), s.Site.GetFormat()
	chapters := listedChapters(v.Chapters)
	if v.Parts {
		return packer.PartsName(s.Title, templ, format, chapters)
	}
	// the range the volume gets once every listed chapter of it is packed
	numbers := make([]float64, len(v.Chapters))
	for i, chap := range v.Chapters {
		numbers[i] = chap.GetNumber()
	}
	return packer.VolumeName(s.Title, templ, format, v.Number, volumeRangeText(s.Chapters, numbers), chapters)
}

// bundleName names the bundle's file as PackBundle will, from the listed chapters it's given
func (s *Series) bundleName(chapters grabber.Filterables, rng string) (string, error) {
	return packer.BundleName(s.Title, s.Site.GetFilenameTemplate(), s.Site.GetFormat(), rng, listedChapters(chapters))
}

// listedChapters gives listed chapters as Chapters, the form packer names files from
func listedChapters(chapters grabber.Filterables) []*grabber.Chapter {
	out := make([]*grabber.Chapter, len(chapters))
	for i, c := range chapters {
		out[i] = grabber.ChapterOf(c)
	}
	return out
}

// packVolume packs a volume whose chapters are all done, or reports it empty.
// A cancelled run doesn't pack a volume one of whose chapters failed: the
// failure may be the cancel's.
func (s *Series) packVolume(ctx context.Context, r *volumeRun, outDir string, ev Events) {
	if err := ctx.Err(); err != nil && len(r.downloaded)+r.skipped < len(r.v.Chapters) {
		ev.VolumePacked(r.v, "", err)
		return
	}
	if len(r.downloaded) == 0 {
		err := ErrEmptyVolume
		if r.skipped == len(r.v.Chapters) {
			err = ErrSkippedVolume
		}
		ev.VolumePacked(r.v, "", err)
		return
	}
	// in the volume's order, which for parts is their part order (groupParts)
	dc := make([]*packer.DownloadedChapter, 0, len(r.downloaded))
	for _, chap := range r.v.Chapters {
		if d := r.downloaded[chap]; d != nil {
			dc = append(dc, d)
		}
	}

	pages := 0
	for _, d := range dc {
		pages += len(d.Files)
	}
	r.packing(pages)

	ev.VolumePacking(r.v)
	progress := func(_, _ int) { r.archive() }
	var name string
	var err error
	if r.v.Parts {
		name, err = packer.PackParts(outDir, s.Title, s.Site, dc, progress)
	} else {
		// the name's range is the runs the packed chapters form in the full listing
		var packed []float64
		for _, chap := range r.v.Chapters {
			if r.downloaded[chap] != nil {
				packed = append(packed, chap.GetNumber())
			}
		}
		name, err = packer.PackVolume(outDir, s.Title, s.Site, r.v.Number, volumeRangeText(s.Chapters, packed), dc, progress)
	}
	ev.VolumePacked(r.v, name, err)
}

// Dir is the folder a download writes to and --skip-existing checks: the output
// directory, or with --series-folder the series' folder in it (see Folder).
func (s *Series) Dir() string {
	if !s.settings.SeriesFolder {
		return s.settings.OutputDir
	}

	return filepath.Join(s.settings.OutputDir, s.Folder())
}

// Folder is the series folder's name in the output directory, "" when series
// folders are off: the folder a library pinned if usable, else the title's.
// A title no name can be made from still gets a folder to download into.
func (s *Series) Folder() string {
	if s.settings == nil || !s.settings.SeriesFolder {
		return ""
	}
	if name, ok := seriesName(s.Title, s.folder); ok {
		return name
	}

	return packer.SeriesDirname(s.Title)
}

// SeriesDir is the folder a series' files go to, as Series.Dir gives it. known is
// false when there's no series folder to name: series folders are off, or neither
// the pinned folder nor the title is usable (a series never downloaded).
func SeriesDir(settings *grabber.Settings, title, folder string) (dir string, known bool) {
	name, ok := seriesName(title, folder)
	if !settings.SeriesFolder || !ok {
		return settings.OutputDir, false
	}

	return filepath.Join(settings.OutputDir, name), true
}

// seriesName is the series folder's name: the pinned folder if usable, else
// the title's SeriesDirname, unknown only when the title has no name (Untitled).
func seriesName(title, folder string) (string, bool) {
	if usableFolder(folder) {
		return folder, true
	}
	name := packer.SeriesDirname(title)

	return name, name != packer.SeriesDirname("")
}

// usableFolder reports whether a pinned folder is one SeriesDirname makes, a
// single path element, so a tampered cache can't leave the output directory.
func usableFolder(name string) bool {
	return name != "" && name == packer.SeriesDirname(name)
}

// PinnedTitle is the title a library names a series with: its pinned title when
// usable, else the site's.
func PinnedTitle(pinned, site string) string {
	if usableTitle(pinned) {
		return pinned
	}

	return site
}

// usableTitle reports whether a pinned title can name files: not empty, not only
// dots and spaces, and no path separator or control character.
func usableTitle(title string) bool {
	if strings.TrimFunc(title, func(r rune) bool { return r == '.' || unicode.IsSpace(r) }) == "" {
		return false
	}

	return !strings.ContainsFunc(title, func(r rune) bool {
		return r == '/' || r == '\\' || unicode.IsControl(r)
	})
}
