// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
)

// libraryFakes are the fake sites the library tests serve, by URL, each a
// constructor of the site core.Identify gets for the URL. core.UpdateLibrary
// identifies through core, which the tests can't replace, so the early grabber
// below answers for these URLs and declines every other one.
var libraryFakes sync.Map

func init() {
	grabber.RegisterEarly(func(g *grabber.Grabber) grabber.Site {
		if serve, ok := libraryFakes.Load(g.URL); ok {
			return serve.(func(*grabber.Grabber) grabber.Site)(g)
		}
		return libraryMiss{&fakeSite{Grabber: g}}
	})
}

// libraryMiss is the early grabber's answer for a URL the tests don't serve
type libraryMiss struct{ *fakeSite }

func (libraryMiss) Test() (bool, error) { return false, nil }

// panicSite panics while it's identified, as a broken grabber could
type panicSite struct{ *fakeSite }

func (panicSite) Test() (bool, error) { panic("the site's test panicked") }

// libraryServer serves the pages of the library's fake sites
func libraryServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/fail") {
			http.Error(w, "nope", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes(r.URL.Path))
	}))
	t.Cleanup(server.Close)

	return server
}

// serveLibrary makes url a fake site serving chapters from server, titled after
// its URL so two series never share files. The site is returned, so a test can
// hold its gate or read its entered channel.
func serveLibrary(t *testing.T, server *httptest.Server, url string, site *fakeSite) *fakeSite {
	t.Helper()
	site.server = server
	site.title = "Series " + url
	libraryFakes.Store(url, func(g *grabber.Grabber) grabber.Site {
		cp := *site
		cp.Grabber = g
		return &cp
	})
	t.Cleanup(func() { libraryFakes.Delete(url) })

	return site
}

// writeLibraryFile writes the series.yaml of c's library: its output folder is
// dir, and it lists the series (URLs, or the entry lines as written)
func writeLibraryFile(t *testing.T, c *Controller, dir string, series ...string) {
	t.Helper()
	text := fmt.Sprintf("defaults:\n  output-dir: %q\nseries:\n", filepath.ToSlash(dir))
	for _, s := range series {
		text += "  - " + s + "\n"
	}
	if err := os.WriteFile(c.lib.path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

// reached waits until the fake site got a chapter's pages, so a test can act
// while the series is held; a series that never gets there fails the test
func reached(t *testing.T, site *fakeSite) {
	t.Helper()
	select {
	case <-site.entered:
	case <-time.After(20 * time.Second):
		t.Fatal("the series never reached its chapters")
	}
}

// waitLibrary polls until the update has finished, and returns its run
func waitLibrary(t *testing.T, c *Controller) LibraryRunDTO {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if dto := c.libraryRunDTO(); !dto.Running && dto.Summary != nil {
			return dto
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("library update did not finish")
	return LibraryRunDTO{}
}

// readCacheFile returns the series.cache.json next to the library, by URL and language
func readCacheFile(t *testing.T, c *Controller) map[string]map[string]library.CacheEntry {
	t.Helper()
	data, err := os.ReadFile(library.CachePath(c.lib.path))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Series map[string]map[string]library.CacheEntry `json:"series"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}

	return f.Series
}

// libraryLang is the cache language of the library's first entry
func libraryLang(c *Controller) string {
	view, _ := c.lib.refresh(false)
	return view.Entries[0].Values.Language
}

// libraryIDsOf returns the window IDs of the library's entries, by URL
func libraryIDsOf(c *Controller) map[string]int {
	view, _ := c.lib.refresh(false)
	return libraryIDs(view)
}

func TestUpdateLibraryRunsValidEntriesInOrder(t *testing.T) {
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1)})
	serveLibrary(t, server, "https://library-b.test/two", &fakeSite{chapters: chapters(1, 1)})
	writeLibraryFile(t, c, dir, "https://library-a.test/one", "https://library-b.test/two")

	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	dto := waitLibrary(t, c)

	ids := libraryIDsOf(c)
	if len(dto.Rows) != 2 || dto.Rows[0].ID != ids["https://library-a.test/one"] || dto.Rows[1].ID != ids["https://library-b.test/two"] {
		t.Fatalf("rows = %+v, want both series in file order", dto.Rows)
	}
	if dto.Summary.Updated != 2 || dto.Summary.Failed != 0 || dto.Summary.Dir != dir {
		t.Errorf("summary = %+v, want 2 updated in %s", dto.Summary, dir)
	}
	// the run's lines are its own: the Series screen's log has none
	if len(c.libraryLogDTO()) == 0 {
		t.Error("the update logged nothing")
	}
	seriesLog := map[string]bool{}
	for _, line := range c.Log() {
		seriesLog[line.Text] = true
	}
	for _, line := range c.libraryLogDTO() {
		if seriesLog[line.Text] {
			t.Errorf("library line %q in the Series log", line.Text)
		}
	}
}

func TestUpdateLibrarySkipsInvalidAndCountsThem(t *testing.T) {
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1)})
	writeLibraryFile(t, c, dir, "ftp://library-bad.test/x", "https://library-a.test/one")

	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	dto := waitLibrary(t, c)

	if len(dto.Rows) != 1 || dto.Summary.LeftOut != 1 || dto.Summary.Updated != 1 {
		t.Errorf("rows = %d, summary = %+v, want one run and one left out", len(dto.Rows), dto.Summary)
	}
}

func TestUpdateLibraryRefusedWhileASeriesDownloads(t *testing.T) {
	gate := make(chan struct{})
	c, site, dir := newTestController(t, false, gate, chapters(1, 1)...)
	writeLibraryFile(t, c, dir, "https://library-a.test/one")
	if err := c.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	c.SetAll(true)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	reached(t, site)

	if err := c.UpdateLibrary(nil, false); err != errBusy {
		t.Errorf("UpdateLibrary while a series downloads = %v, want errBusy", err)
	}
	close(gate)
	waitFinished(t, c)
}

func TestUpdateLibraryRefusesASeriesWhileItUpdates(t *testing.T) {
	gate := make(chan struct{})
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	site := serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1), gate: gate, entered: make(chan struct{}, 16)})
	writeLibraryFile(t, c, dir, "https://library-a.test/one")
	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	reached(t, site)

	if err := c.Start(); err != errLibraryUpdating {
		t.Errorf("Start while the library updates = %v, want errLibraryUpdating", err)
	}
	if err := c.BeginLoad("https://example.com/manga/test"); err != errLibraryUpdating {
		t.Errorf("BeginLoad while the library updates = %v, want errLibraryUpdating", err)
	}
	if err := c.Configure(func(*grabber.Settings) {}); err != errLibraryUpdating {
		t.Errorf("Configure while the library updates = %v, want errLibraryUpdating", err)
	}
	if err := c.UpdateLibrary(nil, false); err != errLibraryUpdating {
		t.Errorf("UpdateLibrary while it updates = %v, want errLibraryUpdating", err)
	}
	if !c.Busy() {
		t.Error("Busy is false while the library updates")
	}
	close(gate)
	waitLibrary(t, c)
}

func TestUpdateLibraryIsUnattendedAndResetsIt(t *testing.T) {
	gate := make(chan struct{})
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	site := serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1), gate: gate, entered: make(chan struct{}, 16)})
	writeLibraryFile(t, c, dir, "https://library-a.test/one")
	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	reached(t, site)
	if !browser.Unattended() {
		t.Error("an update nobody asked to watch is not unattended")
	}
	close(gate)
	waitLibrary(t, c)

	if browser.Unattended() {
		t.Error("the unattended flag is still set after the update")
	}
}

func TestRetryLibraryIsAttended(t *testing.T) {
	gate := make(chan struct{})
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1)})
	site := serveLibrary(t, server, "https://library-b.test/two", &fakeSite{chapters: chapters(1, 1), gate: gate, entered: make(chan struct{}, 16)})
	writeLibraryFile(t, c, dir, "https://library-a.test/one", "https://library-b.test/two")
	id := libraryIDsOf(c)["https://library-b.test/two"]

	if err := c.UpdateLibrary([]int{id}, true); err != nil {
		t.Fatal(err)
	}
	reached(t, site)
	if browser.Unattended() {
		t.Error("a retry is unattended, so a person could not pass a check")
	}
	close(gate)
	dto := waitLibrary(t, c)

	if !dto.Attended || len(dto.Rows) != 1 || dto.Rows[0].ID != id {
		t.Errorf("retry rows = %+v, want only the retried series", dto.Rows)
	}
	if browser.Unattended() {
		t.Error("the unattended flag is not reset after a retry")
	}
}

func TestUpdateLibraryWritesTheCacheAfterEachSeries(t *testing.T) {
	gate := make(chan struct{})
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1)})
	second := serveLibrary(t, server, "https://library-b.test/two", &fakeSite{chapters: chapters(1, 1), gate: gate, entered: make(chan struct{}, 16)})
	writeLibraryFile(t, c, dir, "https://library-a.test/one", "https://library-b.test/two")
	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}

	// the second series is held, so the first one's entry is what the cache holds now
	reached(t, second)
	cache := readCacheFile(t, c)
	if e, ok := cache["https://library-a.test/one"][""]; !ok || e.Result != library.CacheOK {
		t.Errorf("cache during the second series = %+v, want the first series saved", cache)
	}
	close(gate)
	waitLibrary(t, c)

	if _, ok := readCacheFile(t, c)["https://library-b.test/two"]; !ok {
		t.Error("the cache lacks the second series after the run")
	}
}

func TestUpdateLibraryPinsTheCachedFolder(t *testing.T) {
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1)})
	writeLibraryFile(t, c, dir, "https://library-a.test/one")
	// a series the site renamed keeps the title and folder it was first saved under
	seed := fmt.Sprintf(`{"version":1,"series":{"https://library-a.test/one":{%q:{"title":"Old Name","siteTitle":"Old Name","folder":"Pinned Folder","chapters":1,"result":"ok","saved":1}}}}`, libraryLang(c))
	if err := os.WriteFile(library.CachePath(c.lib.path), []byte(seed), 0600); err != nil {
		t.Fatal(err)
	}

	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	dto := waitLibrary(t, c)

	cbz, _ := filepath.Glob(filepath.Join(dir, "Pinned Folder", "*.cbz"))
	if dto.Summary.Failed != 0 || len(cbz) == 0 {
		t.Errorf("summary = %+v, files in the pinned folder = %v", dto.Summary, cbz)
	}
}

func TestCancelLibraryStopsBeforeTheNextSeries(t *testing.T) {
	gate := make(chan struct{})
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	first := serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1), gate: gate, entered: make(chan struct{}, 16)})
	next := serveLibrary(t, server, "https://library-b.test/two", &fakeSite{chapters: chapters(1, 1), entered: make(chan struct{}, 16)})
	writeLibraryFile(t, c, dir, "https://library-a.test/one", "https://library-b.test/two")
	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}

	reached(t, first)
	c.CancelLibrary()
	close(gate)
	dto := waitLibrary(t, c)

	if len(next.entered) != 0 {
		t.Error("the next series started after the cancel")
	}
	if !dto.Summary.Cancelled || dto.Rows[1].State != libCancelled || dto.Summary.Failed != 0 {
		t.Errorf("summary = %+v, rows = %+v, want the second series cancelled and nothing failed", dto.Summary, dto.Rows)
	}
	if browser.Unattended() {
		t.Error("the unattended flag is not reset after a cancel")
	}
}

func TestLibraryRunLeavesTheSeriesRunAlone(t *testing.T) {
	c, site, dir := newTestController(t, false, nil, chapters(2, 1)...)
	if err := c.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	c.SetAll(true)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	waitFinished(t, c)
	jobs := c.Jobs()
	summary := c.Summary()
	run := c.cur
	logLen := len(c.Log())
	_ = site

	server := libraryServer(t)
	serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1)})
	writeLibraryFile(t, c, dir, "https://library-a.test/one")
	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	waitLibrary(t, c)

	if c.cur != run || len(c.Jobs()) != len(jobs) || c.Summary().Saved != summary.Saved {
		t.Errorf("the Series run changed: jobs %d → %d, summary %+v → %+v", len(jobs), len(c.Jobs()), summary, c.Summary())
	}
	if len(c.Log()) != logLen {
		t.Errorf("the Series log grew from %d to %d lines", logLen, len(c.Log()))
	}
}

func TestLibraryRowProgressNeverGoesBack(t *testing.T) {
	c := NewController(&grabber.Settings{}, nil)
	rs := newRunState()
	c.libRun = &libraryRun{rows: []*libraryRowState{{id: 1, state: libDownloading, rs: rs}}}
	rs.jobs = []*Job{{State: JobDone}, {State: JobDownloading}}
	first := c.libraryRunDTO().Rows[0].Fraction
	if first != 0.5 {
		t.Fatalf("fraction = %v, want 0.5 with one of two chapters finished", first)
	}

	// a chapter that starts later lowers the ratio, which must not show
	rs.jobs = append(rs.jobs, &Job{State: JobDownloading})
	if got := c.libraryRunDTO().Rows[0].Fraction; got < first {
		t.Errorf("fraction went back from %v to %v", first, got)
	}
}

// the window reads a row's done and total from the run's DTO
func TestLibraryRowDTOCarriesProgress(t *testing.T) {
	c := NewController(&grabber.Settings{}, nil)
	run := &libraryRun{rows: []*libraryRowState{{id: 1, state: libDownloading}}}
	c.libRun = run
	libEvents{c: c, run: run}.SeriesProgress(0, 12, 40)
	if row := c.libraryRunDTO().Rows[0]; row.Done != 12 || row.Total != 40 {
		t.Errorf("row DTO has done %d, total %d; want 12 and 40", row.Done, row.Total)
	}
}

func TestLibraryRunRecoversFromAPanic(t *testing.T) {
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	const panicking, good = "https://library-p.test/one", "https://library-g.test/two"
	libraryFakes.Store(panicking, func(g *grabber.Grabber) grabber.Site {
		return panicSite{&fakeSite{Grabber: g, server: server}}
	})
	t.Cleanup(func() { libraryFakes.Delete(panicking) })
	serveLibrary(t, server, good, &fakeSite{chapters: chapters(1, 1)})
	writeLibraryFile(t, c, dir, panicking, good)

	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	dto := waitLibrary(t, c)

	// the series that panicked failed with the panic, the one after it never ran
	if dto.Running || len(dto.Rows) != 2 {
		t.Fatalf("running %v, rows %+v", dto.Running, dto.Rows)
	}
	if dto.Rows[0].State != libFailed || !strings.Contains(dto.Rows[0].Reason, "panicked") {
		t.Errorf("panicking row = %+v, want failed with the panic", dto.Rows[0])
	}
	if dto.Rows[1].State != libCancelled {
		t.Errorf("row after the panic = %+v, want cancelled", dto.Rows[1])
	}
	s := dto.Summary
	if s.Failed != 1 || len(s.Failures) != 1 || s.Failures[0].Label != panicking || len(s.FailedIDs) != 1 || s.FailedIDs[0] != dto.Rows[0].ID {
		t.Errorf("summary = %+v, want exactly one failure, for the panicking series", s)
	}

	// its cache entry records the failure, and the one that never ran has none
	cache := readCacheFile(t, c)
	if len(cache[panicking]) == 0 {
		t.Fatal("the cache lacks the panicking series")
	}
	for _, e := range cache[panicking] {
		if e.Result != library.CacheFailed {
			t.Errorf("cache entry of the panicking series = %+v, want a failure", e)
		}
	}
	if _, ok := cache[good]; ok {
		t.Error("the cache holds a series that never ran")
	}

	if browser.Unattended() {
		t.Error("the unattended flag is not reset after a panic")
	}
	if c.lib.updating() {
		t.Error("the library is still marked as updating after a panic")
	}
}
func TestUpdateLibrarySummaryCountsFailures(t *testing.T) {
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1)})
	serveLibrary(t, server, "https://library-b.test/two", &fakeSite{chapters: []fakeChapter{{number: 1, pages: 1, fail: map[int]bool{0: true}}}})
	writeLibraryFile(t, c, dir, "https://library-a.test/one", "url: https://library-b.test/two\n    retry: 0")

	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	dto := waitLibrary(t, c)

	ids := libraryIDsOf(c)
	s := dto.Summary
	if s.Updated != 1 || s.Failed != 1 || s.Saved != 1 || len(s.FailedIDs) != 1 || s.FailedIDs[0] != ids["https://library-b.test/two"] {
		t.Errorf("summary = %+v, want one updated, one failed with its ID", s)
	}
	if len(s.Failures) != 1 {
		t.Errorf("failures = %+v, want one", s.Failures)
	}

	// no slice of the run reaches the window as null
	raw, err := json.Marshal(dto)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"rows":null`, `"log":null`, `"failures":null`, `"failedIDs":null`} {
		if strings.Contains(string(raw), key) {
			t.Errorf("the run's JSON has %s", key)
		}
	}
}

func TestUpdateLibraryRefusesAFileWithoutAFolder(t *testing.T) {
	c, _, _ := newTestController(t, false, nil)
	if err := os.WriteFile(c.lib.path, []byte("series:\n  - https://library-a.test/one\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := c.UpdateLibrary(nil, false); err == nil {
		t.Fatal("UpdateLibrary with no output folder = nil, want a refusal")
	}
	if c.lib.updating() {
		t.Error("a refused update is still marked as running")
	}
}

func TestUpdateLibraryRunsAgainAfterTheFirst(t *testing.T) {
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1)})
	writeLibraryFile(t, c, dir, "https://library-a.test/one")

	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	waitLibrary(t, c)
	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	dto := waitLibrary(t, c)

	// the files of the first run are there, so the second one has nothing new
	if dto.Summary.UpToDate != 1 || dto.Summary.Saved != 0 {
		t.Errorf("second run summary = %+v, want the series up to date", dto.Summary)
	}
}

// logTexts lists the texts of the lines the window's log holds
func logTexts(lines []LogLine) []string {
	var texts []string
	for _, l := range lines {
		texts = append(texts, l.Text)
	}
	return texts
}

// logDTOTexts is logTexts for the update's log
func logDTOTexts(lines []LogDTO) []string {
	var texts []string
	for _, l := range lines {
		texts = append(texts, l.Text)
	}
	return texts
}

// hasLine reports whether one of the texts starts with prefix
func hasLine(texts []string, prefix string) bool {
	for _, text := range texts {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

// an app line appended during an update lands in the window's log, a series'
// own line in the update's, and neither is lost at the start or the end
func TestLibraryRunLogIsRouted(t *testing.T) {
	gate := make(chan struct{})
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	c.addLog(LogInfo, "Loaded before: 1 chapter")
	site := serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1), gate: gate, entered: make(chan struct{}, 16)})
	writeLibraryFile(t, c, dir, "https://library-a.test/one")
	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	reached(t, site)

	c.addLog(LogWarn, "could not save the options: app line")
	close(gate)
	waitLibrary(t, c)

	window, run := logTexts(c.Log()), logDTOTexts(c.libraryLogDTO())
	if !hasLine(window, "Loaded before") || !hasLine(window, "could not save the options") {
		t.Errorf("window log = %v, want the app's lines", window)
	}
	if hasLine(window, "saved ") || hasLine(window, "[1/1] ") {
		t.Errorf("window log = %v, holds the update's lines", window)
	}
	if !hasLine(run, "[1/1] ") || !hasLine(run, "saved ") {
		t.Errorf("update log = %v, want its series and its saved chapter", run)
	}
	if hasLine(run, "could not save the options") || hasLine(run, "Loaded before") {
		t.Errorf("update log = %v, holds app lines", run)
	}
}

// a mixed run ends with a total of 1, whatever its rows ended as
func TestLibraryRunTotalReachesOne(t *testing.T) {
	c := NewController(&grabber.Settings{}, nil)
	c.libRun = &libraryRun{rows: []*libraryRowState{
		{id: 1, state: libDone},
		{id: 2, state: libFailed},
		{id: 3, state: libUpToDate},
		{id: 4, state: libCancelled},
	}}
	if dto := c.libraryRunDTO(); dto.Fraction != 1 {
		t.Errorf("total = %v, want 1 for finished rows with no jobs", dto.Fraction)
	}
}

// a volumes series moves with its volume's fraction, which never goes back
func TestLibraryRowProgressFollowsAVolume(t *testing.T) {
	c := NewController(&grabber.Settings{}, nil)
	rs := newRunState()
	c.libRun = &libraryRun{rows: []*libraryRowState{{id: 1, state: libDownloading, rs: rs}}}
	job := &Job{Volume: true, State: JobDownloading, Total: volumeScale, Done: volumeScale / 4}
	rs.jobs = []*Job{job}
	if got := c.libraryRunDTO().Rows[0].Fraction; got != 0.25 {
		t.Fatalf("fraction = %v, want the volume's quarter", got)
	}

	job.Done = volumeScale / 2
	half := c.libraryRunDTO().Rows[0].Fraction
	job.Done = volumeScale / 8
	if got := c.libraryRunDTO().Rows[0].Fraction; half != 0.5 || got < half {
		t.Errorf("fractions = %v then %v, want 0.5 and no going back", half, got)
	}
}

// a series split into volumes finishes as one row, with its file
func TestUpdateLibraryFinishesAVolumesSeries(t *testing.T) {
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	serveLibrary(t, server, "https://library-v.test/v", &fakeSite{chapters: []fakeChapter{{number: 1, pages: 1, volume: 1}, {number: 2, pages: 1, volume: 1}}})
	writeLibraryFile(t, c, dir, "url: https://library-v.test/v\n    volumes: auto")

	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	dto := waitLibrary(t, c)

	if len(dto.Rows) != 1 || dto.Rows[0].State != libDone || dto.Rows[0].Fraction != 1 || dto.Summary.Saved != 1 {
		t.Errorf("rows = %+v, summary = %+v, want one volume file and the row done", dto.Rows, dto.Summary)
	}
}

// the library file can't be reloaded while an update runs
func TestReloadLibraryRefusedWhileItUpdates(t *testing.T) {
	gate := make(chan struct{})
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	site := serveLibrary(t, server, "https://library-a.test/one", &fakeSite{chapters: chapters(1, 1), gate: gate, entered: make(chan struct{}, 16)})
	writeLibraryFile(t, c, dir, "https://library-a.test/one")
	a := newApp(c, &fakeSink{}, "", "", "v1")
	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	reached(t, site)

	if _, err := a.ReloadLibrary(); err == nil {
		t.Error("ReloadLibrary while the library updates = nil, want a refusal")
	}
	close(gate)
	waitLibrary(t, c)
}

// the chapters already on disk cost no work, so 300 of them skipped don't put
// the bar most of the way: it reads the 2 of the 40 chapters left
func TestLibraryRowProgressLeavesExistingChaptersOut(t *testing.T) {
	c := NewController(&grabber.Settings{}, nil)
	rs := newRunState()
	rs.planned = 340
	for range 300 {
		rs.jobs = append(rs.jobs, &Job{State: JobSkipped, existing: true})
	}
	for range 5 {
		rs.jobs = append(rs.jobs, &Job{State: JobDownloading, Total: 10})
	}
	rs.jobs[300].State, rs.jobs[301].State = JobDone, JobDone
	c.libRun = &libraryRun{rows: []*libraryRowState{{id: 1, state: libDownloading, rs: rs}}}
	if got, want := c.libraryRunDTO().Rows[0].Fraction, 2.0/40; got != want {
		t.Errorf("fraction = %v, want %v", got, want)
	}
}

// with nothing on disk, the bar reads the chapters done out of all of them,
// not out of the ones created so far
func TestLibraryRowProgressCountsAgainstThePlan(t *testing.T) {
	c := NewController(&grabber.Settings{}, nil)
	rs := newRunState()
	rs.planned = 340
	for range 5 {
		rs.jobs = append(rs.jobs, &Job{State: JobDownloading, Total: 10})
	}
	rs.jobs[0].State, rs.jobs[1].State = JobDone, JobDone
	c.libRun = &libraryRun{rows: []*libraryRowState{{id: 1, state: libDownloading, rs: rs}}}
	if got, want := c.libraryRunDTO().Rows[0].Fraction, 2.0/340; got != want {
		t.Errorf("fraction = %v, want %v", got, want)
	}
}

// a volume is one unit of the plan, and an existing volume leaves that unit out
func TestLibraryRowProgressCountsVolumesAsOneUnit(t *testing.T) {
	c := NewController(&grabber.Settings{}, nil)
	rs := newRunState()
	rs.planned = 4
	chapters := func(nums ...float64) grabber.Filterables {
		var out grabber.Filterables
		for _, n := range nums {
			out = append(out, &grabber.Chapter{Number: n})
		}
		return out
	}
	existing := &core.Volume{Number: 1, Chapters: chapters(1, 2, 3)}
	half := &core.Volume{Number: 2, Chapters: chapters(4)}
	ev := events{c: c, r: rs}
	ev.VolumeStart(existing)
	ev.VolumeStart(half)
	if rs.planned != 2 {
		t.Fatalf("planned = %d, want one unit per volume (2)", rs.planned)
	}
	ev.VolumePacked(existing, "Series Vol. 01", core.ErrExists)
	ev.VolumeProgress(half, 0.5)
	c.libRun = &libraryRun{rows: []*libraryRowState{{id: 1, state: libDownloading, rs: rs}}}
	if got := c.libraryRunDTO().Rows[0].Fraction; got != 0.5 {
		t.Errorf("fraction = %v, want the second volume's half (0.5)", got)
	}
}

func TestLibraryRunAppliesRetriesAndConcurrency(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    output-dir: /downloads\n    retry: 3\n    concurrency: 2\n    concurrency-pages: 4\n")
	plan, err := a.ctrl.lib.planRun(nil)
	if err != nil || len(plan.entries) != 1 {
		t.Fatalf("plan = %d entries, %v; want the series", len(plan.entries), err)
	}
	s := plan.entries[0].Settings
	if s.Retry != 3 || s.MaxConcurrency.Chapters != 2 || s.MaxConcurrency.Pages != 4 {
		t.Errorf("run settings retry %d, concurrency %d, pages %d; want 3, 2, 4", s.Retry, s.MaxConcurrency.Chapters, s.MaxConcurrency.Pages)
	}
}

// an entry's chapters range limits the run to the chapters it names
func TestUpdateLibraryRunsOnlyTheEntryChapters(t *testing.T) {
	c, _, dir := newTestController(t, false, nil)
	server := libraryServer(t)
	serveLibrary(t, server, "https://library-r.test/r", &fakeSite{chapters: chapters(5, 1)})
	writeLibraryFile(t, c, dir, "url: https://library-r.test/r\n    chapters: \"4-\"")

	if err := c.UpdateLibrary(nil, false); err != nil {
		t.Fatal(err)
	}
	dto := waitLibrary(t, c)

	if dto.Summary.Saved != 2 {
		t.Errorf("summary = %+v, want the two chapters from 4 saved", dto.Summary)
	}
}

// the plan carries the source the cache pinned, so the run keeps it as the CLI does
func TestLibraryPlanPinsTheCachedSource(t *testing.T) {
	a := newLibraryApp(t, "series:\n  - url: https://a.example/1\n    output-dir: /downloads\n")
	seed := fmt.Sprintf(`{"version":1,"series":{"https://a.example/1":{%q:{"title":"One","siteTitle":"One","folder":"One","source":"#aaa111","sourceScanlator":"Alpha Scans"}}}}`, libraryLang(a.ctrl))
	if err := os.WriteFile(library.CachePath(a.ctrl.lib.path), []byte(seed), 0600); err != nil {
		t.Fatal(err)
	}

	plan, err := a.ctrl.lib.planRun(nil)
	if err != nil || len(plan.entries) != 1 {
		t.Fatalf("plan = %d entries, %v; want the series", len(plan.entries), err)
	}
	if got := plan.entries[0]; got.Source != "#aaa111" || got.SourceScanlator != "Alpha Scans" {
		t.Errorf("planned source %q under %q, want #aaa111 under Alpha Scans", got.Source, got.SourceScanlator)
	}
}

// libraryErrors is the number of error lines in the update's log
func libraryErrors(c *Controller) int {
	n := 0
	for _, l := range c.libraryLog() {
		if l.Level == LogError {
			n++
		}
	}

	return n
}

// seriesRun starts one series of a run, as UpdateSeries does before its events
func seriesRun(t *testing.T, ctx context.Context) (*Controller, libEvents, string) {
	t.Helper()
	const series = "https://example.com/manga/lib"
	c := NewController(&grabber.Settings{}, nil)
	c.lib.path = filepath.Join(t.TempDir(), "series.yaml")
	run := &libraryRun{running: true, ctx: ctx, rows: []*libraryRowState{{id: 1, url: series, lang: "en"}}}
	c.mu.Lock()
	c.libRun = run
	c.mu.Unlock()
	ev := libEvents{c: c, run: run}
	ev.SeriesStart(0, 1, core.LibraryEntry{URL: series})

	return c, ev, series
}

func TestLibrarySeriesThatFailsToOpenIsLogged(t *testing.T) {
	c, ev, series := seriesRun(t, context.Background())
	ev.SeriesDone(0, core.SeriesResult{URL: series, Err: errors.New("no chapters listed")})

	if n := libraryErrors(c); n != 1 {
		t.Fatalf("error lines = %d, want the failed series' one", n)
	}
	if got := reportTitle("", true, c.libraryLog(), ""); got != "[Bug]: example.com: no chapters listed" {
		t.Errorf("title = %q, want the series named", got)
	}
	if got := c.Log(); len(got) != 0 {
		t.Errorf("window log = %v, want the update's line only", got)
	}
}

func TestLibrarySeriesFailureIsLoggedOnce(t *testing.T) {
	c, ev, series := seriesRun(t, context.Background())
	c.mu.Lock()
	c.logErrorLocked("error downloading Chapter 1: no pages found", "no pages found")
	c.mu.Unlock()
	ev.SeriesDone(0, core.SeriesResult{URL: series, Failed: 1})

	if n := libraryErrors(c); n != 1 {
		t.Errorf("error lines = %d, want the chapter's line alone", n)
	}
}

func TestLibraryCancelledSeriesLogsNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c, ev, series := seriesRun(t, ctx)
	ev.SeriesDone(0, core.SeriesResult{URL: series, Err: context.Canceled})

	if n := libraryErrors(c); n != 0 {
		t.Errorf("error lines = %d, want none for a cancelled series", n)
	}
}
