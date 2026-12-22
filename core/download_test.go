// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
	"github.com/elboletaire/manga-downloader/pagecheck"
	"github.com/elboletaire/manga-downloader/ranges"
)

// recorder keeps the events in the order they were received
type recorder struct {
	mu     sync.Mutex
	events []string
	// withFetch also records Fetching and Fetched, which the other tests'
	// expected sequences leave out
	withFetch bool
}

func (r *recorder) add(format string, a ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, fmt.Sprintf(format, a...))
}

func (r *recorder) Fetching(l grabber.Filterable) {
	if r.withFetch {
		r.add("fetching %g", l.GetNumber())
	}
}
func (r *recorder) Fetched(l grabber.Filterable, _ *grabber.Chapter) {
	if r.withFetch {
		r.add("fetched %g", l.GetNumber())
	}
}
func (r *recorder) BundleStart(pages int64) { r.add("bundle-start %d", pages) }
func (r *recorder) FetchFailed(l grabber.Filterable, _ error) {
	r.add("fetch-failed %g", l.GetNumber())
}
func (r *recorder) Skipped(c *grabber.Chapter) { r.add("skipped %g", c.Number) }
func (r *recorder) Exists(l grabber.Filterable, name string) {
	r.add("exists %g %s", l.GetNumber(), name)
}
func (r *recorder) FilenameFailed(c *grabber.Chapter, _ error) { r.add("filename-failed %g", c.Number) }
func (r *recorder) Started(c *grabber.Chapter)                 { r.add("started %g", c.Number) }
func (r *recorder) Page(c *grabber.Chapter, idx int, err error) {
	if err != nil {
		r.add("page-failed %g %d", c.Number, idx)
		return
	}
	r.add("page %g %d", c.Number, idx)
}
func (r *recorder) DownloadFailed(c *grabber.Chapter, _ error) { r.add("download-failed %g", c.Number) }
func (r *recorder) Archived(c *grabber.Chapter)                { r.add("archived %g", c.Number) }
func (r *recorder) Packed(c *grabber.Chapter, _ string, err error) {
	if err != nil {
		r.add("packed-failed %g", c.Number)
		return
	}
	r.add("packed %g", c.Number)
}
func (r *recorder) Downloaded(c *grabber.Chapter) { r.add("downloaded %g", c.Number) }
func (r *recorder) BundlePacking()                { r.add("bundle-packing") }
func (r *recorder) BundleArchived(n int)          { r.add("bundle-archived %d", n) }
func (r *recorder) VolumeStart(v *Volume)         { r.add("volume-start %d", v.Number) }
func (r *recorder) VolumeChapter(v *Volume, c *grabber.Chapter) {
	r.add("volume-chapter %d %g", v.Number, c.Number)
}
func (r *recorder) VolumePacking(v *Volume) { r.add("volume-packing %d", v.Number) }
func (r *recorder) VolumeProgress(v *Volume, f float64) {
	r.add("volume-progress %d %.3f", v.Number, f)
}
func (r *recorder) VolumePacked(v *Volume, name string, err error) {
	if errors.Is(err, ErrExists) {
		r.add("volume-exists %d", v.Number)
		return
	}
	if err != nil {
		r.add("volume-failed %d %v", v.Number, err)
		return
	}
	r.add("volume-packed %d %s", v.Number, name)
}

// count returns how many recorded events start with prefix
func (r *recorder) count(prefix string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, e := range r.events {
		if strings.HasPrefix(e, prefix) {
			n++
		}
	}
	return n
}

// lastBundleStart returns the page total of the last bundle-start event
func (r *recorder) lastBundleStart(t *testing.T) int64 {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	last := ""
	for _, e := range r.events {
		if strings.HasPrefix(e, "bundle-start ") {
			last = e
		}
	}
	var pages int64
	if _, err := fmt.Sscanf(last, "bundle-start %d", &pages); err != nil {
		t.Fatalf("no bundle-start event in %q", r.events)
	}
	return pages
}

// fakeChapter is a chapter the fake site serves: its pages are PNGs, and a
// page path listed in fail answers 500
type fakeChapter struct {
	number float64
	pages  int
	fail   map[int]bool
	// failFetch lists the FetchChapter calls for the chapter (1-based, in
	// order) that answer an error
	failFetch map[int]bool
	// laterPages, when set, is the page count of every fetch after the first
	laterPages int
	// limited pages answer 429 with a 60s Retry-After
	limited map[int]bool
	// volume is the volume the listing gives the chapter, 0 for none
	volume int
	// unnumbered and volumeRelease make the listing give the release that label
	// style: one without a chapter number, or a whole volume served as one
	unnumbered, volumeRelease bool
	// part and group tell the chapter's release apart from its parts and
	// other releases: the part it's split into, and the group that made it
	part  string
	group string
	// title is a part's title without its part, '' for none (see grabber.PartOf)
	title string
	// fetchDelay makes FetchChapter slow
	fetchDelay time.Duration
	// same serves every page as one image, as a host's placeholder does
	same bool
}

// fakeSite serves fakeChapters from an httptest server
type fakeSite struct {
	*grabber.Grabber
	chapters []fakeChapter
	server   *httptest.Server
	// fetches counts FetchChapter calls, bundle mode fetches each one twice;
	// served counts them per chapter
	mu      sync.Mutex
	fetches int
	served  map[float64]int
	// order holds each FetchChapter call's chapter number, in call order
	order []float64
	// pageBytes is how many zero bytes follow each page's PNG, which decoders
	// ignore, so a memory test can serve big pages
	pageBytes atomic.Int64
}

func (f *fakeSite) Test() (bool, error)                           { return true, nil }
func (f *fakeSite) FetchTitle() (string, error)                   { return "Test Series", nil }
func (f *fakeSite) FetchChapters() (grabber.Filterables, []error) { return nil, nil }

// FetchChapter returns a fresh chapter every time, as a real grabber does:
// SkipPages rewrites the page list, so one shared value would leak between
// the bundle's totals loop and its download.
func (f *fakeSite) FetchChapter(l grabber.Filterable) (*grabber.Chapter, error) {
	f.mu.Lock()
	f.fetches++
	f.order = append(f.order, l.GetNumber())
	f.mu.Unlock()

	for _, c := range f.chapters {
		if c.number != l.GetNumber() || c.part != partOf(l) || c.group != strings.Join(grabber.GroupsOf(l), ", ") {
			continue
		}
		time.Sleep(c.fetchDelay)
		f.mu.Lock()
		f.served[c.number]++
		n := f.served[c.number]
		f.mu.Unlock()
		if c.failFetch[n] {
			return nil, errors.New("fetch failed")
		}

		pages := c.pages
		if n > 1 && c.laterPages > 0 {
			pages = c.laterPages
		}
		chapter := &grabber.Chapter{
			Title:      fmt.Sprintf("Chapter %g", c.number),
			Number:     c.number,
			PagesCount: int64(pages),
			Label:      grabber.Label{Style: grabber.LabelNumbered, Part: c.part},
		}
		if c.part != "" {
			// a part's title is the title without its part, as the listing gives it
			chapter.Title = c.title
		}
		chapter.SetGroups(c.group)
		for i := 0; i < pages; i++ {
			url := fmt.Sprintf("%s/%g/%d", f.server.URL, c.number, i)
			if c.same {
				url = fmt.Sprintf("%s/%g/same", f.server.URL, c.number)
			}
			chapter.Pages = append(chapter.Pages, grabber.Page{
				Number: int64(i + 1),
				URL:    url,
			})
		}
		for i := range chapter.Pages {
			if c.limited[i] {
				chapter.Pages[i].URL += "/429"
			}
		}
		if len(c.fail) > 0 {
			// the server decides by the page's path, see newFakeSite
			for i := range chapter.Pages {
				if c.fail[i] {
					chapter.Pages[i].URL += "/fail"
				}
			}
		}
		return chapter, nil
	}

	return nil, errors.New("no such chapter")
}

func newFakeSite(t *testing.T, chapters ...fakeChapter) *fakeSite {
	t.Helper()
	site := &fakeSite{
		Grabber: &grabber.Grabber{
			URL: "https://example.com/manga/test",
			Settings: &grabber.Settings{
				MaxConcurrency:   grabber.MaxConcurrency{Chapters: 1, Pages: 1},
				FilenameTemplate: packer.FilenameTemplateDefault,
				Format:           packer.FormatCBZ,
				ConvertImages:    grabber.ConvertImagesDefault,
				JPEGQuality:      grabber.JPEGQualityDefault,
			},
		},
		chapters: chapters,
		served:   map[float64]int{},
	}
	site.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/429") {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "slow down", http.StatusTooManyRequests)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/fail") {
			http.Error(w, "gone", http.StatusInternalServerError)
			return
		}
		var buf bytes.Buffer
		_ = png.Encode(&buf, testImage(r.URL.Path))
		w.Header().Set("Content-Type", "image/png")
		_, _ = buf.WriteTo(w)
		if n := site.pageBytes.Load(); n > 0 {
			_, _ = w.Write(make([]byte, n))
		}
	}))
	t.Cleanup(site.server.Close)
	return site
}

// testImage is a 1x1 PNG whose colour depends on the path, so pages differ
func testImage(path string) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	var sum uint8
	for i := 0; i < len(path); i++ {
		sum += path[i]
	}
	img.Set(0, 0, color.NRGBA{R: sum, G: 128, B: 255, A: 255})
	return img
}

// newSeries wires the fake site to a Series whose settings write into a
// temporary directory, returning that directory too
func newSeries(t *testing.T, site *fakeSite, bundle bool) (*Series, string) {
	t.Helper()
	dir := t.TempDir()
	site.Settings.OutputDir = dir
	site.Settings.Bundle = bundle
	return &Series{Site: site, Title: "Test Series", settings: site.Settings}, dir
}

// listed returns the listing entries for the chapters, which Download takes
func listed(site *fakeSite) grabber.Filterables {
	var out grabber.Filterables
	for _, c := range site.chapters {
		style := grabber.LabelNumbered
		switch {
		case c.unnumbered:
			style = grabber.LabelUnnumbered
		case c.volumeRelease:
			style = grabber.LabelVolume
		}
		chapter := &grabber.Chapter{Title: c.title, Number: c.number, Volume: c.volume, Label: grabber.Label{Style: style, Part: c.part}}
		chapter.SetGroups(c.group)
		out = append(out, chapter)
	}
	return out
}

// partOf returns the part a listed chapter is split into, "" for none
func partOf(l grabber.Filterable) string {
	if c, ok := l.(*grabber.Chapter); ok {
		return c.Label.Part
	}
	return ""
}

// cbzFiles lists the archives written to dir
func cbzFiles(t *testing.T, dir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "*.cbz"))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func zipEntries(t *testing.T, path string) []string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("opening %s: %v", path, err)
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	return names
}

func TestDownloadNonBundle(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2},
		fakeChapter{number: 2, pages: 1},
	)
	series, dir := newSeries(t, site, false)
	rec := &recorder{}

	name, err := series.Download(context.Background(), listed(site), nil, "", rec)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if name != "" {
		t.Errorf("non-bundle Download returned %q, want none", name)
	}

	want := []string{
		"started 1", "page 1 0", "page 1 1", "archived 1", "archived 1", "packed 1",
		"started 2", "page 2 0", "archived 2", "packed 2",
	}
	if strings.Join(rec.events, "|") != strings.Join(want, "|") {
		t.Errorf("events:\n got %q\nwant %q", rec.events, want)
	}

	if got := cbzFiles(t, dir); len(got) != 2 {
		t.Errorf("wrote %q, want one archive per chapter", got)
	}
}

func TestDownloadBundle(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2},
		fakeChapter{number: 2, pages: 2},
	)
	series, dir := newSeries(t, site, true)
	rec := &recorder{}

	name, err := series.Download(context.Background(), listed(site), nil, "1-2", rec)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}

	// the totals loop fetches every chapter once, the download fetches it again
	if site.fetches != 4 {
		t.Errorf("FetchChapter called %d times, want 4 (totals loop + download)", site.fetches)
	}
	if rec.events[0] != "bundle-start 4" {
		t.Errorf("first event %q, want bundle-start with the 4 pages of both chapters", rec.events[0])
	}
	if got := rec.count("downloaded"); got != 2 {
		t.Errorf("got %d downloaded events, want 2", got)
	}
	if got := rec.count("packed"); got != 0 {
		t.Errorf("bundle mode packed %d chapters on their own, want none", got)
	}
	if got := rec.count("bundle-archived"); got != 4 {
		t.Errorf("got %d bundle-archived ticks, want one per page", got)
	}
	if rec.events[len(rec.events)-1] != "bundle-archived 1" {
		t.Errorf("last event %q, want the bundle archive", rec.events[len(rec.events)-1])
	}

	if name == "" {
		t.Fatal("bundle Download returned no filename")
	}
	entries := zipEntries(t, filepath.Join(dir, name))
	if len(entries) != 4 {
		t.Fatalf("bundle holds %d entries, want 4: %q", len(entries), entries)
	}
	if !strings.HasSuffix(entries[0], "/000.png") {
		t.Errorf("bundle entry %q is not a named page of its chapter folder", entries[0])
	}
}

func TestDownloadSkipPagesKeepsTheRest(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 4})
	series, dir := newSeries(t, site, false)
	rec := &recorder{}

	// "2,-1" drops the second and the last page, keeping pages 1 and 3
	skip, err := ranges.ParseRelative("2,-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := series.Download(context.Background(), listed(site), skip, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if got := rec.count("page "); got != 2 {
		t.Errorf("downloaded %d pages, want the 2 kept", got)
	}
	// the bar total is the post-skip count: two pages downloaded, two archived
	if got := rec.count("archived"); got != 2 {
		t.Errorf("archived %d pages, want 2", got)
	}
	entries := zipEntries(t, cbzFiles(t, dir)[0])
	if len(entries) != 2 {
		t.Errorf("archive holds %d entries, want 2: %q", len(entries), entries)
	}
}

func TestDownloadFailingPage(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2, fail: map[int]bool{1: true}},
		fakeChapter{number: 2, pages: 1},
	)
	series, dir := newSeries(t, site, false)
	rec := &recorder{}

	// a failing page fails its own chapter only, not the rest of the run
	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if got := rec.count("page-failed 1 1"); got != 1 {
		t.Errorf("want one page-failed event for page 1, got events %q", rec.events)
	}
	if got := rec.count("download-failed 1"); got != 1 {
		t.Errorf("want download-failed for chapter 1, got events %q", rec.events)
	}
	if got := rec.count("packed 1"); got != 0 {
		t.Errorf("chapter 1 failed, must not be packed")
	}
	if got := rec.count("packed 2"); got != 1 {
		t.Errorf("chapter 2 must still be packed")
	}
	// only chapter 2 is archived: the failed one must not leave a file behind
	if got := cbzFiles(t, dir); len(got) != 1 {
		t.Errorf("wrote %q, want chapter 2's archive alone", got)
	}
}

// checkBundleTotal asserts that the last bundle total is the number of pages
// the bundle's events count: one page event and one archive tick per page
func checkBundleTotal(t *testing.T, rec *recorder) {
	t.Helper()
	total := rec.lastBundleStart(t)
	if got := int64(rec.count("page ")); got != total {
		t.Errorf("got %d page events, want the bundle total %d: %q", got, total, rec.events)
	}
	if got := int64(rec.count("bundle-archived ")); got != total {
		t.Errorf("got %d bundle-archived ticks, want the bundle total %d: %q", got, total, rec.events)
	}
}

func TestDownloadBundleTotalWhenPrepassFails(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2, failFetch: map[int]bool{1: true}},
		fakeChapter{number: 2, pages: 2},
	)
	series, dir := newSeries(t, site, true)
	rec := &recorder{}

	name, err := series.Download(context.Background(), listed(site), nil, "1-2", rec)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}

	// the totals fetch of chapter 1 failed, so it's counted from its download
	if rec.events[0] != "bundle-start 2" {
		t.Errorf("first event %q, want bundle-start 2 without chapter 1", rec.events[0])
	}
	if got := rec.count("downloaded"); got != 2 {
		t.Errorf("got %d downloaded events, want both chapters", got)
	}
	if got := rec.lastBundleStart(t); got != 4 {
		t.Errorf("last bundle total %d, want 4", got)
	}
	checkBundleTotal(t, rec)
	if entries := zipEntries(t, filepath.Join(dir, name)); len(entries) != 4 {
		t.Errorf("bundle holds %d entries, want 4: %q", len(entries), entries)
	}
}

func TestDownloadBundleTotalWhenDownloadFindsMorePages(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2, laterPages: 3},
		fakeChapter{number: 2, pages: 2},
	)
	series, _ := newSeries(t, site, true)
	rec := &recorder{}

	if _, err := series.Download(context.Background(), listed(site), nil, "1-2", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if got := rec.lastBundleStart(t); got != 5 {
		t.Errorf("last bundle total %d, want 5 (chapter 1 now has 3 pages)", got)
	}
	checkBundleTotal(t, rec)
}

func TestDownloadBundleTotalWhenDownloadFindsFewerPages(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 3, laterPages: 1},
		fakeChapter{number: 2, pages: 2},
	)
	series, _ := newSeries(t, site, true)
	rec := &recorder{}

	if _, err := series.Download(context.Background(), listed(site), nil, "1-2", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if got := rec.lastBundleStart(t); got != 3 {
		t.Errorf("last bundle total %d, want 3 (chapter 1 now has 1 page)", got)
	}
	checkBundleTotal(t, rec)
}

func TestDownloadBundleSkipPagesLastStillDropsOnePerChapter(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 3},
		fakeChapter{number: 2, pages: 3},
	)
	series, _ := newSeries(t, site, true)
	rec := &recorder{}

	skip, err := ranges.ParseRelative("-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := series.Download(context.Background(), listed(site), skip, "1-2", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}

	// both fetches drop the same page, so the total is never corrected
	if got := rec.count("bundle-start"); got != 1 {
		t.Errorf("got %d bundle-start events, want 1: %q", got, rec.events)
	}
	if got := rec.lastBundleStart(t); got != 4 {
		t.Errorf("bundle total %d, want 4 (two pages per chapter)", got)
	}
	checkBundleTotal(t, rec)
}

func TestDownloadBundleTotalWhenDownloadFetchFails(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2, failFetch: map[int]bool{2: true}},
		fakeChapter{number: 2, pages: 2},
	)
	series, dir := newSeries(t, site, true)
	rec := &recorder{}

	name, err := series.Download(context.Background(), listed(site), nil, "1-2", rec)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}

	// the totals fetch counted chapter 1, its failed download keeps that
	// count (the bar shows the failure), and the bundle is packed without it
	if got := rec.count("bundle-start"); got != 1 {
		t.Errorf("got %d bundle-start events, want 1: %q", got, rec.events)
	}
	if got := rec.lastBundleStart(t); got != 4 {
		t.Errorf("last bundle total %d, want 4", got)
	}
	if got := rec.count("fetch-failed 1"); got != 1 {
		t.Errorf("want fetch-failed for chapter 1: %q", rec.events)
	}
	if got := int64(rec.count("bundle-archived ")); got != 2 {
		t.Errorf("got %d bundle-archived ticks, want chapter 2's 2 pages: %q", got, rec.events)
	}
	if entries := zipEntries(t, filepath.Join(dir, name)); len(entries) != 2 {
		t.Errorf("bundle holds %d entries, want chapter 2's 2 pages: %q", len(entries), entries)
	}
}

func TestDownloadBundleWithFailingChapter(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1, fail: map[int]bool{0: true}},
		fakeChapter{number: 2, pages: 1},
	)
	series, dir := newSeries(t, site, true)
	rec := &recorder{}

	name, err := series.Download(context.Background(), listed(site), nil, "1-2", rec)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}

	// the bundle is still packed from the chapters that made it
	if got := rec.count("download-failed 1"); got != 1 {
		t.Errorf("want download-failed for chapter 1, got %q", rec.events)
	}
	if entries := zipEntries(t, filepath.Join(dir, name)); len(entries) != 1 {
		t.Errorf("bundle holds %d entries, want only chapter 2's single page: %q", len(entries), entries)
	}
}

// errorsByChapter records the DownloadFailed errors by chapter number, on top
// of the recorder's events
type errorsByChapter struct {
	*recorder
	mu   sync.Mutex
	errs map[float64]error
}

func (e *errorsByChapter) DownloadFailed(c *grabber.Chapter, err error) {
	e.mu.Lock()
	e.errs[c.Number] = err
	e.mu.Unlock()
	e.recorder.DownloadFailed(c, err)
}

// a chapter whose pages are one repeated image is a host's placeholder: it
// fails before anything is packed, and the rest of the run goes on
func TestDownloadPlaceholderChapterFails(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 3, same: true},
		fakeChapter{number: 2, pages: 2},
	)
	series, dir := newSeries(t, site, false)
	ev := &errorsByChapter{recorder: &recorder{}, errs: map[float64]error{}}

	if _, err := series.Download(context.Background(), listed(site), nil, "", ev); err != nil {
		t.Fatalf("Download: %v", err)
	}

	err := ev.errs[1]
	if !errors.Is(err, pagecheck.ErrPlaceholder) {
		t.Fatalf("chapter 1 failed with %v, want pagecheck.ErrPlaceholder", err)
	}
	if want := "all 3 pages are the same image, probably the host's placeholder"; err.Error() != want {
		t.Errorf("error %q, want %q", err, want)
	}
	if got := ev.count("packed "); got != 1 {
		t.Errorf("want only chapter 2 packed: %q", ev.events)
	}
	if got := cbzFiles(t, dir); len(got) != 1 {
		t.Errorf("wrote %q, want chapter 2's archive alone", got)
	}
}

// in a bundle the placeholder chapter is left out, and the bundle is packed
// from the others
func TestDownloadBundlePlaceholderChapterFails(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 3, same: true},
		fakeChapter{number: 2, pages: 2},
	)
	series, dir := newSeries(t, site, true)
	ev := &errorsByChapter{recorder: &recorder{}, errs: map[float64]error{}}

	name, err := series.Download(context.Background(), listed(site), nil, "1-2", ev)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}

	if err := ev.errs[1]; !errors.Is(err, pagecheck.ErrPlaceholder) {
		t.Errorf("chapter 1 failed with %v, want pagecheck.ErrPlaceholder", err)
	}
	if entries := zipEntries(t, filepath.Join(dir, name)); len(entries) != 2 {
		t.Errorf("bundle holds %d entries, want chapter 2's 2 pages: %q", len(entries), entries)
	}
}

// a chapter the site fetches with no pages fails with ErrNoPages before anything
// is downloaded or packed, and the rest of the run goes on
func TestDownloadEmptyChapterFails(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 0},
		fakeChapter{number: 2, pages: 1},
	)
	series, dir := newSeries(t, site, false)
	ev := &errorsByChapter{recorder: &recorder{}, errs: map[float64]error{}}

	if _, err := series.Download(context.Background(), listed(site), nil, "", ev); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if err := ev.errs[1]; !errors.Is(err, ErrNoPages) {
		t.Errorf("chapter 1 failed with %v, want ErrNoPages", err)
	}
	if got := ev.count("started 1"); got != 0 {
		t.Errorf("empty chapter was started: %q", ev.events)
	}
	if got := ev.count("packed "); got != 1 {
		t.Errorf("want only chapter 2 packed: %q", ev.events)
	}
	if got := cbzFiles(t, dir); len(got) != 1 {
		t.Errorf("wrote %q, want chapter 2's archive alone", got)
	}
}

// --skip-pages emptying a chapter is still a skip, and a chapter that came
// with no pages to begin with is still a failure
func TestDownloadSkipEmptiedChapterIsNotAFailure(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2},
		fakeChapter{number: 2, pages: 0},
	)
	series, _ := newSeries(t, site, false)
	ev := &errorsByChapter{recorder: &recorder{}, errs: map[float64]error{}}

	skip := []ranges.Range{{Begin: 1, End: 2}}
	if _, err := series.Download(context.Background(), listed(site), skip, "", ev); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if got := strings.Join(ev.events, "|"); got != "skipped 1|download-failed 2" {
		t.Errorf("events %q, want the skip of chapter 1 and the failure of chapter 2", got)
	}
	if _, ok := ev.errs[1]; ok {
		t.Errorf("skipped chapter 1 failed: %v", ev.errs[1])
	}
	if !errors.Is(ev.errs[2], ErrNoPages) {
		t.Errorf("chapter 2 failed with %v, want ErrNoPages", ev.errs[2])
	}
}

// in bundle mode an empty chapter adds nothing to the bundle, which is packed
// from the chapters that have pages
func TestDownloadBundleWithEmptyChapter(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 0},
		fakeChapter{number: 2, pages: 2},
	)
	series, dir := newSeries(t, site, true)
	ev := &errorsByChapter{recorder: &recorder{}, errs: map[float64]error{}}

	name, err := series.Download(context.Background(), listed(site), nil, "1-2", ev)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}

	if !errors.Is(ev.errs[1], ErrNoPages) {
		t.Errorf("chapter 1 failed with %v, want ErrNoPages", ev.errs[1])
	}
	if got := ev.lastBundleStart(t); got != 2 {
		t.Errorf("bundle total %d, want chapter 2's 2 pages", got)
	}
	checkBundleTotal(t, ev.recorder)
	if entries := zipEntries(t, filepath.Join(dir, name)); len(entries) != 2 {
		t.Errorf("bundle holds %d entries, want chapter 2's 2 pages: %q", len(entries), entries)
	}
}

// a volume with an empty chapter is packed from the others, and fails only
// when none of its chapters has pages
func TestDownloadVolumeWithEmptyChapter(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 0},
		fakeChapter{number: 2, pages: 1},
		fakeChapter{number: 3, pages: 0},
		fakeChapter{number: 4, pages: 0},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "1-2/3-4"
	ev := &errorsByChapter{recorder: &recorder{}, errs: map[float64]error{}}

	if _, err := series.Download(context.Background(), listed(site), nil, "", ev); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if !errors.Is(ev.errs[1], ErrNoPages) {
		t.Errorf("chapter 1 failed with %v, want ErrNoPages", ev.errs[1])
	}
	if got := ev.count("volume-packed 1 "); got != 1 {
		t.Errorf("want volume 1 packed from chapter 2: %q", ev.events)
	}
	if got := ev.count("volume-failed 2 " + ErrEmptyVolume.Error()); got != 1 {
		t.Errorf("want volume 2 failed as empty: %q", ev.events)
	}
	if got := cbzFiles(t, dir); len(got) != 1 {
		t.Errorf("wrote %q, want volume 1's archive alone", got)
	}
}

func TestDownloadCancelledBeforeStart(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	series, dir := newSeries(t, site, true)
	rec := &recorder{}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := series.Download(ctx, listed(site), nil, "1", rec)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	// a cancelled bundle must not be written from whatever it had
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("cancelled run wrote %d files", len(entries))
	}
}

func TestDownloadNilEventsAreIgnored(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	series, _ := newSeries(t, site, false)

	if _, err := series.Download(context.Background(), listed(site), nil, "", nil); err != nil {
		t.Fatalf("Download with nil events: %v", err)
	}
}

// failures records the errors FetchFailed reports, by chapter number
type failures struct {
	NoEvents
	errs map[float64]error
}

func (f *failures) FetchFailed(l grabber.Filterable, err error) {
	f.errs[l.GetNumber()] = err
}

// a chapter the listing marks as locked fails before its reader page is
// fetched, in both modes (bundle mode also counts pages before downloading),
// and the rest of the run goes on
func TestDownloadLockedChapterFailsUnfetched(t *testing.T) {
	for _, bundle := range []bool{false, true} {
		site := newFakeSite(t,
			fakeChapter{number: 1, pages: 1},
			fakeChapter{number: 2, pages: 1},
		)
		series, dir := newSeries(t, site, bundle)
		ev := &failures{errs: map[float64]error{}}
		chapters := listed(site)
		chapters[0].(*grabber.Chapter).Locked = true

		if _, err := series.Download(context.Background(), chapters, nil, "", ev); err != nil {
			t.Fatalf("bundle=%v: Download: %v", bundle, err)
		}

		if got := site.served[1]; got != 0 {
			t.Errorf("bundle=%v: locked chapter was fetched %d times, want 0", bundle, got)
		}
		if err := ev.errs[1]; !errors.Is(err, ErrLocked) {
			t.Errorf("bundle=%v: chapter 1 failed with %v, want ErrLocked", bundle, err)
		}
		if _, ok := ev.errs[2]; ok {
			t.Errorf("bundle=%v: chapter 2 failed: %v", bundle, ev.errs[2])
		}
		if !bundle {
			if got := cbzFiles(t, dir); len(got) != 1 {
				t.Errorf("bundle=%v: wrote %q, want chapter 2's archive alone", bundle, got)
			}
		}
	}
}

// a locked chapter inside a volume is never fetched, yet the volume is packed
// from the others and its progress still reaches 1
func TestDownloadLockedChapterInVolume(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		fakeChapter{number: 2, pages: 2},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "1-2"
	rec := &recorder{}
	chapters := listed(site)
	chapters[0].(*grabber.Chapter).Locked = true

	if _, err := series.Download(context.Background(), chapters, nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if got := site.served[1]; got != 0 {
		t.Errorf("locked chapter was fetched %d times, want 0", got)
	}
	if got := rec.count("fetch-failed 1"); got != 1 {
		t.Errorf("want fetch-failed for chapter 1: %q", rec.events)
	}
	if got := rec.count("volume-packed 1 "); got != 1 {
		t.Errorf("want volume 1 packed: %q", rec.events)
	}
	var last string
	for _, e := range rec.events {
		if strings.HasPrefix(e, "volume-progress 1 ") {
			last = e
		}
	}
	if last != "volume-progress 1 1.000" {
		t.Errorf("last volume progress %q, want 1.000", last)
	}
	files := cbzFiles(t, dir)
	if len(files) != 1 {
		t.Fatalf("wrote %q, want the volume alone", files)
	}
	if entries := zipEntries(t, files[0]); len(entries) != 2 {
		t.Errorf("volume holds %q, want chapter 2's 2 pages", entries)
	}
}

// Fetching comes before the page list is fetched, and Fetched pairs the
// listing entry with the chapter right after, ahead of Started.
func TestDownloadFetchingBeforeStarted(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1, fetchDelay: 20 * time.Millisecond},
		fakeChapter{number: 2, pages: 1, failFetch: map[int]bool{1: true}},
	)
	series, _ := newSeries(t, site, false)
	rec := &recorder{withFetch: true}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}

	want := []string{
		"fetching 1", "fetched 1", "started 1", "page 1 0", "archived 1", "packed 1",
		"fetching 2", "fetch-failed 2",
	}
	if strings.Join(rec.events, "|") != strings.Join(want, "|") {
		t.Errorf("events:\n got %q\nwant %q", rec.events, want)
	}
}

// The bundle's totals pass doesn't report Fetching: only the download's fetch
// does, once per chapter.
func TestDownloadBundleFetchingOncePerChapter(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		fakeChapter{number: 2, pages: 1},
	)
	series, _ := newSeries(t, site, true)
	rec := &recorder{withFetch: true}

	if _, err := series.Download(context.Background(), listed(site), nil, "1-2", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if got := rec.count("fetching "); got != 2 {
		t.Errorf("got %d fetching events, want 2: %q", got, rec.events)
	}
	if rec.events[0] != "bundle-start 2" {
		t.Errorf("first event %q, want the totals pass to report nothing before bundle-start", rec.events[0])
	}
	for _, n := range []string{"1", "2"} {
		if indexOf(rec.events, "fetching "+n) > indexOf(rec.events, "started "+n) {
			t.Errorf("chapter %s started before it was fetching: %q", n, rec.events)
		}
	}
}

// A volume's chapters report Fetching too, ahead of VolumeChapter.
func TestDownloadVolumeFetchingBeforeVolumeChapter(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		fakeChapter{number: 2, pages: 1},
	)
	series, _ := newSeries(t, site, false)
	site.Settings.Volumes = "1-2"
	rec := &recorder{withFetch: true}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}

	for _, n := range []string{"1", "2"} {
		f, v := indexOf(rec.events, "fetching "+n), indexOf(rec.events, "volume-chapter 1 "+n)
		if f < 0 || v < 0 || f > v {
			t.Errorf("chapter %s: fetching at %d, volume-chapter at %d: %q", n, f, v, rec.events)
		}
	}
}

// blockedSite holds FetchChapter until release is closed, as a slow grabber
// that takes no context does.
type blockedSite struct {
	*fakeSite
	entered chan struct{}
	release chan struct{}
}

func (b *blockedSite) FetchChapter(l grabber.Filterable) (*grabber.Chapter, error) {
	b.entered <- struct{}{}
	<-b.release
	return b.fakeSite.FetchChapter(l)
}

// A run cancelled while a chapter's page list is being fetched can't stop the
// fetch, so the chapter must still end instead of staying in "fetching".
func TestDownloadCancelledWhileFetching(t *testing.T) {
	site := &blockedSite{
		fakeSite: newFakeSite(t, fakeChapter{number: 1, pages: 1}),
		entered:  make(chan struct{}, 1),
		release:  make(chan struct{}),
	}
	series, _ := newSeries(t, site.fakeSite, false)
	series.Site = site
	rec := &recorder{withFetch: true}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := series.Download(ctx, listed(site.fakeSite), nil, "", rec)
		done <- err
	}()
	<-site.entered
	cancel()
	close(site.release)
	<-done

	ended := false
	for _, e := range rec.events {
		switch e {
		case "download-failed 1", "packed 1", "fetch-failed 1":
			ended = true
		}
	}
	if rec.events[0] != "fetching 1" || !ended {
		t.Errorf("events %q, want fetching followed by the chapter ending", rec.events)
	}
}

func indexOf(events []string, e string) int {
	for i, got := range events {
		if got == e {
			return i
		}
	}
	return -1
}

// writeExisting puts an old file where a download would write name, dated an
// hour back so a rewrite would show, and returns its path
func writeExisting(t *testing.T, dir, name string) (string, time.Time) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	return path, past
}

// with --skip-existing a chapter whose file is in the output directory is
// skipped before its pages are fetched, and its file is left as it is
func TestDownloadSkipExistingChapter(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2},
		fakeChapter{number: 2, pages: 1},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.SkipExisting = true
	path, past := writeExisting(t, dir, "Test Series 1 - Chapter 1.cbz")
	rec := &recorder{}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}

	want := "exists 1 Test Series 1 - Chapter 1.cbz|started 2|page 2 0|archived 2|packed 2"
	if got := strings.Join(rec.events, "|"); got != want {
		t.Errorf("events:\n got %q\nwant %q", got, want)
	}
	if n := site.served[1]; n != 0 {
		t.Errorf("chapter 1 fetched %d times, want none", n)
	}
	if info, err := os.Stat(path); err != nil || info.ModTime().Unix() != past.Unix() {
		t.Errorf("existing file was touched: %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "old" {
		t.Errorf("existing file was rewritten: %q", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "Test Series 2 - Chapter 2.cbz")); err != nil {
		t.Errorf("chapter 2 not packed: %v", err)
	}
}

// the existing chapters are reported before the first fetch starts, even when a
// missing one sits between them, so the total to download is known up front
func TestDownloadSkipExistingReportsBeforeFetching(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		fakeChapter{number: 2, pages: 1},
		fakeChapter{number: 3, pages: 1},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.SkipExisting = true
	writeExisting(t, dir, "Test Series 1 - Chapter 1.cbz")
	writeExisting(t, dir, "Test Series 3 - Chapter 3.cbz")
	rec := &recorder{withFetch: true}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}
	firstFetch := -1
	lastExists := -1
	for i, e := range rec.events {
		if strings.HasPrefix(e, "fetching ") && firstFetch < 0 {
			firstFetch = i
		}
		if strings.HasPrefix(e, "exists ") {
			lastExists = i
		}
	}
	if rec.count("exists ") != 2 {
		t.Fatalf("want two exists events: %q", rec.events)
	}
	if firstFetch < 0 || lastExists > firstFetch {
		t.Errorf("an exists event comes after the first fetch: %q", rec.events)
	}
	if site.served[1] != 0 || site.served[3] != 0 || site.served[2] != 1 {
		t.Errorf("chapters fetched %v, want only chapter 2", site.served)
	}
}

// without --skip-existing the same file gets a copy with a " v2" suffix
func TestDownloadSkipExistingOffWritesACopy(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	series, dir := newSeries(t, site, false)
	path, _ := writeExisting(t, dir, "Test Series 1 - Chapter 1.cbz")

	if _, err := series.Download(context.Background(), listed(site), nil, "", &recorder{}); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Test Series 1 - Chapter 1 v2.cbz")); err != nil {
		t.Errorf("no v2 copy written: %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "old" {
		t.Errorf("existing file was rewritten: %q", data)
	}
}

// raw output is a folder, which --skip-existing finds the same way
func TestDownloadSkipExistingRawFolder(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	series, dir := newSeries(t, site, false)
	site.Settings.Format = packer.FormatRaw
	site.Settings.SkipExisting = true
	if err := os.Mkdir(filepath.Join(dir, "Test Series 1 - Chapter 1"), 0o755); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if want := "exists 1 Test Series 1 - Chapter 1"; strings.Join(rec.events, "|") != want {
		t.Errorf("events %q, want %q", rec.events, want)
	}
	if site.fetches != 0 {
		t.Errorf("FetchChapter called %d times, want none", site.fetches)
	}
}

// a volume whose file is in the output directory is reported as existing with
// its chapters unfetched, and the chapters outside every volume are still packed
func TestDownloadSkipExistingVolume(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1, volume: 1},
		fakeChapter{number: 2, pages: 1, volume: 1},
		fakeChapter{number: 3, pages: 1},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "auto"
	site.Settings.SkipExisting = true
	writeExisting(t, dir, "Test Series Vol. 01 (1-2).cbz")
	rec := &recorder{}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}
	want := "volume-start 1|volume-exists 1|started 3|page 3 0|archived 3|packed 3"
	if got := strings.Join(rec.events, "|"); got != want {
		t.Errorf("events:\n got %q\nwant %q", got, want)
	}
	if site.served[1] != 0 || site.served[2] != 0 {
		t.Errorf("the volume's chapters were fetched: %v", site.served)
	}
}

// the parts of a chapter are skipped as their file, named as the chapter, is found
func TestDownloadSkipExistingParts(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 19, part: "1", pages: 1, group: "A"},
		fakeChapter{number: 19, part: "2", pages: 2, group: "A"},
		fakeChapter{number: 20, pages: 1, group: "A"},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "parts"
	site.Settings.SkipExisting = true
	writeExisting(t, dir, "Test Series 19 - Chapter 19 [A].cbz")
	rec := &recorder{}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if rec.count("volume-exists ") != 1 {
		t.Errorf("want the parts reported as existing: %q", rec.events)
	}
	if site.served[19] != 0 {
		t.Errorf("the parts were fetched %d times, want none", site.served[19])
	}
	if rec.count("packed 20") != 1 {
		t.Errorf("chapter 20 not packed: %q", rec.events)
	}
}

// a bundle whose file is in the output directory is not fetched at all, and
// Download says so with ErrExists instead of a bundle-start
func TestDownloadSkipExistingBundle(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2},
		fakeChapter{number: 2, pages: 2},
	)
	series, dir := newSeries(t, site, true)
	site.Settings.SkipExisting = true
	writeExisting(t, dir, "Test Series 1-2 - bundle.cbz")
	rec := &recorder{}

	name, err := series.Download(context.Background(), listed(site), nil, "1-2", rec)
	if !errors.Is(err, ErrExists) {
		t.Fatalf("Download error %v, want ErrExists", err)
	}
	if name != "Test Series 1-2 - bundle.cbz" {
		t.Errorf("Download named %q", name)
	}
	if site.fetches != 0 || len(rec.events) != 0 {
		t.Errorf("fetched %d times, events %q; want neither", site.fetches, rec.events)
	}
}

// the listing can name a chapter differently from the fetched chapter, so the
// file is looked for again once the chapter is fetched, before it's downloaded
func TestDownloadSkipExistingNameAfterFetch(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	series, dir := newSeries(t, site, false)
	// the listing has no title, the fetched chapter's is "Chapter 1"
	site.Settings.FilenameTemplate = "{{.Series}} {{.Number}} {{.SiteTitle}}"
	site.Settings.SkipExisting = true
	writeExisting(t, dir, "Test Series 1 Chapter 1.cbz")
	rec := &recorder{}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if got := strings.Join(rec.events, "|"); got != "exists 1 Test Series 1 Chapter 1.cbz" {
		t.Errorf("events %q", got)
	}
	if site.served[1] != 1 {
		t.Errorf("chapter fetched %d times, want once", site.served[1])
	}
}

// a per-chapter file that exists doesn't skip a volume's chapter: the volume is
// still downloaded and packed, and nothing reports the chapter as existing
func TestDownloadSkipExistingVolumeChapterFileDoesNotSkip(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1, volume: 1},
		fakeChapter{number: 2, pages: 1, volume: 1},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "auto"
	site.Settings.SkipExisting = true
	writeExisting(t, dir, "Test Series 1 - Chapter 1.cbz")
	rec := &recorder{}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if n := rec.count("exists "); n != 0 {
		t.Errorf("%d exists events for a volume's chapters, want none: %q", n, rec.events)
	}
	if site.served[1] != 1 || site.served[2] != 1 {
		t.Errorf("volume's chapters fetched %v, want each once", site.served)
	}
	if rec.count("volume-packed 1 Test Series Vol. 01 (1-2).cbz") != 1 {
		t.Errorf("volume not packed: %q", rec.events)
	}
	if _, err := os.Stat(filepath.Join(dir, "Test Series Vol. 01 (1-2).cbz")); err != nil {
		t.Errorf("volume file missing: %v", err)
	}
}

// the output directory is created before the first chapter is fetched, nested
// folders included, so a missing one doesn't fail every download; --skip-existing
// finds nothing in it and downloads as usual
func TestDownloadCreatesMissingOutputDir(t *testing.T) {
	for _, bundle := range []bool{false, true} {
		t.Run(fmt.Sprintf("bundle=%t", bundle), func(t *testing.T) {
			site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
			series, dir := newSeries(t, site, bundle)
			site.Settings.SkipExisting = true
			outDir := filepath.Join(dir, "a", "b")
			site.Settings.OutputDir = outDir

			if _, err := series.Download(context.Background(), listed(site), nil, "1", &recorder{}); err != nil {
				t.Fatalf("Download: %v", err)
			}
			if got := cbzFiles(t, outDir); len(got) != 1 {
				t.Errorf("wrote %q into the new folder, want one archive", got)
			}
		})
	}
}

// a folder that can't be created fails the download before any chapter is fetched,
// in every mode that writes into it
func TestDownloadOutputDirUnderAFileFailsBeforeFetching(t *testing.T) {
	tests := []struct {
		name    string
		bundle  bool
		volumes string
	}{
		{"chapters", false, ""},
		{"bundle", true, ""},
		{"volumes", false, "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
			series, dir := newSeries(t, site, tt.bundle)
			blocker := filepath.Join(dir, "blocker")
			if err := os.WriteFile(blocker, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			site.Settings.OutputDir = filepath.Join(blocker, "out")
			site.Settings.Volumes = tt.volumes

			_, err := series.Download(context.Background(), listed(site), nil, "", &recorder{})
			var se *SettingError
			if !errors.As(err, &se) || se.Setting != "output-dir" {
				t.Fatalf("Download error %v, want an output-dir SettingError", err)
			}
			if site.fetches != 0 {
				t.Errorf("FetchChapter called %d times, want none", site.fetches)
			}
		})
	}
}

// with --series-folder the files go into a folder named after the series
// inside the output directory, which a later run with --skip-existing reuses
func TestDownloadSeriesFolder(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	series, dir := newSeries(t, site, false)
	site.Settings.SeriesFolder = true
	folder := filepath.Join(dir, "Test Series")
	if got := series.Dir(); got != folder {
		t.Fatalf("Dir() = %q, want %q", got, folder)
	}

	if _, err := series.Download(context.Background(), listed(site), nil, "", &recorder{}); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if _, err := os.Stat(filepath.Join(folder, "Test Series 1 - Chapter 1.cbz")); err != nil {
		t.Errorf("chapter not packed in the series folder: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("output directory holds %d entries, want only the series folder", len(entries))
	}

	site.Settings.SkipExisting = true
	fetched := site.served[1]
	rec := &recorder{}
	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("second Download: %v", err)
	}
	if got, want := strings.Join(rec.events, "|"), "exists 1 Test Series 1 - Chapter 1.cbz"; got != want {
		t.Errorf("second run events:\n got %q\nwant %q", got, want)
	}
	if n := site.served[1]; n != fetched {
		t.Errorf("chapter 1 fetched again on the second run")
	}
}

// the series folder's name is the title made safe for every system (see
// packer.SeriesDirname), so a title can't climb out of the output directory
func TestSeriesDirSanitizesTheTitle(t *testing.T) {
	site := newFakeSite(t)
	series, dir := newSeries(t, site, false)
	site.Settings.SeriesFolder = true
	series.Title = "../Re:Zero / Part 2."
	if got, want := series.Dir(), filepath.Join(dir, "_._Re;Zero _ Part 2"); got != want {
		t.Errorf("Dir() = %q, want %q", got, want)
	}
}

// a series folder that can't be created is reported as that folder, not as
// the output directory the user typed
func TestDownloadSeriesFolderUnderAFileFailsBeforeFetching(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	series, dir := newSeries(t, site, false)
	// a file where the series folder goes
	if err := os.WriteFile(filepath.Join(dir, "Test Series"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	site.Settings.SeriesFolder = true

	_, err := series.Download(context.Background(), listed(site), nil, "", &recorder{})
	var se *SettingError
	if !errors.As(err, &se) || se.Setting != "series-folder" {
		t.Fatalf("Download error %v, want a series-folder SettingError", err)
	}
	if site.fetches != 0 {
		t.Errorf("FetchChapter called %d times, want none", site.fetches)
	}
}

// with --series-folder an output directory that can't be created is still
// reported as --output-dir, before anything is fetched
func TestDownloadOutputDirUnderAFileWithSeriesFolderFailsBeforeFetching(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	series, dir := newSeries(t, site, false)
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	site.Settings.OutputDir = filepath.Join(blocker, "out")
	site.Settings.SeriesFolder = true

	_, err := series.Download(context.Background(), listed(site), nil, "", &recorder{})
	var se *SettingError
	if !errors.As(err, &se) || se.Setting != "output-dir" {
		t.Fatalf("Download error %v, want an output-dir SettingError", err)
	}
	if site.fetches != 0 {
		t.Errorf("FetchChapter called %d times, want none", site.fetches)
	}
}

// chapters announce Fetching and fetch their pages in listing order with every
// slot free, though their goroutines don't first run in the order they're
// started (#620)
func TestDownloadFetchingInListingOrder(t *testing.T) {
	var chapters []fakeChapter
	var want []string
	var wantOrder []float64
	for n := 1; n <= 5; n++ {
		chapters = append(chapters, fakeChapter{number: float64(n), pages: 1})
		want = append(want, fmt.Sprintf("fetching %d", n))
		wantOrder = append(wantOrder, float64(n))
	}
	site := newFakeSite(t, chapters...)
	site.Settings.MaxConcurrency.Chapters = 5
	series, _ := newSeries(t, site, false)
	rec := &recorder{withFetch: true}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatalf("Download: %v", err)
	}
	var got []string
	for _, e := range rec.events {
		if strings.HasPrefix(e, "fetching ") {
			got = append(got, e)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("fetching order %q, want %q", got, want)
	}
	if !slices.Equal(site.order, wantOrder) {
		t.Errorf("FetchChapter order %v, want %v", site.order, wantOrder)
	}
}

// fetchErrs records the FetchFailed errors by chapter number, on top of the
// recorder's events
type fetchErrs struct {
	*recorder
	mu   sync.Mutex
	errs map[float64]error
}

func (e *fetchErrs) FetchFailed(l grabber.Filterable, err error) {
	e.mu.Lock()
	e.errs[l.GetNumber()] = err
	e.mu.Unlock()
	e.recorder.FetchFailed(l, err)
}

// stubChecks makes the browser look gave up once site has fetched n chapters
func stubChecks(t *testing.T, site *fakeSite, n int) {
	t.Helper()
	prev := checksGaveUp
	checksGaveUp = func() bool {
		site.mu.Lock()
		defer site.mu.Unlock()
		return site.fetches >= n
	}
	t.Cleanup(func() { checksGaveUp = prev })
}

// six chapters that all fail to fetch, the browser check giving up after three
// fetches: the rest are reported unfetched, without a fetch of their own
func unsolvedSite(t *testing.T) *fakeSite {
	t.Helper()
	var chapters []fakeChapter
	for n := 1; n <= 6; n++ {
		chapters = append(chapters, fakeChapter{number: float64(n), pages: 1, failFetch: map[int]bool{1: true}})
	}
	site := newFakeSite(t, chapters...)
	stubChecks(t, site, 3)
	return site
}

func TestDownloadStopsFetchingAfterChecksGaveUp(t *testing.T) {
	site := unsolvedSite(t)
	series, _ := newSeries(t, site, false)
	ev := &fetchErrs{recorder: &recorder{withFetch: true}, errs: map[float64]error{}}

	if _, err := series.Download(context.Background(), listed(site), nil, "", ev); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if site.fetches != 3 {
		t.Errorf("FetchChapter called %d times, want 3", site.fetches)
	}
	for n := 4.0; n <= 6; n++ {
		if !errors.Is(ev.errs[n], ErrChecksUnsolved) {
			t.Errorf("chapter %g failed with %v, want ErrChecksUnsolved", n, ev.errs[n])
		}
		if got := ev.count(fmt.Sprintf("fetching %g", n)); got != 0 {
			t.Errorf("chapter %g was fetched after the checks gave up: %q", n, ev.events)
		}
	}
}

func TestDownloadVolumeStopsAfterChecksGaveUp(t *testing.T) {
	site := unsolvedSite(t)
	series, _ := newSeries(t, site, false)
	site.Settings.Volumes = "1-6"
	ev := &fetchErrs{recorder: &recorder{}, errs: map[float64]error{}}

	if _, err := series.Download(context.Background(), listed(site), nil, "", ev); err != nil {
		t.Fatalf("Download: %v", err)
	}

	if got := ev.count("volume-failed 1 " + ErrEmptyVolume.Error()); got != 1 {
		t.Errorf("want the volume failed as empty: %q", ev.events)
	}
}

func TestBundleTotalsStopAfterChecksGaveUp(t *testing.T) {
	site := unsolvedSite(t)
	series, _ := newSeries(t, site, true)
	ev := &fetchErrs{recorder: &recorder{}, errs: map[float64]error{}}

	// no chapter is fetched, so the bundle has nothing to pack and fails
	series.Download(context.Background(), listed(site), nil, "", ev)

	if site.fetches != 3 {
		t.Errorf("FetchChapter called %d times, want 3: the totals pass and the download both stop", site.fetches)
	}
}

// countResets stubs resetChecks with a counter for the test's duration
func countResets(t *testing.T) *int {
	t.Helper()
	var n int
	prev := resetChecks
	resetChecks = func() { n++ }
	t.Cleanup(func() { resetChecks = prev })
	return &n
}

// the checks start over with each fetch of a listing and each download, and
// after a chapter that loads, so plain HTTP fetches in between break the run
func TestChecksResetOnFetchDownloadAndSuccess(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		fakeChapter{number: 2, pages: 1},
	)
	resets := countResets(t)

	if _, err := Fetch(site); err != nil {
		t.Fatal(err)
	}
	if *resets != 1 {
		t.Fatalf("Fetch reset the checks %d times, want 1", *resets)
	}

	series, _ := newSeries(t, site, false)
	*resets = 0
	if _, err := series.Download(context.Background(), listed(site), nil, "", NoEvents{}); err != nil {
		t.Fatalf("Download: %v", err)
	}
	// once at the start, then once per chapter that loaded
	if *resets != 3 {
		t.Errorf("Download reset the checks %d times, want 3 (the start and two chapters)", *resets)
	}
}
