// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
)

func TestBooksFormat(t *testing.T) {
	for _, tc := range []struct {
		names []string
		want  bool
	}{
		{[]string{"a.epub"}, true},
		{[]string{"a.PDF", "b.EPUB"}, true},
		{[]string{"a.epub", "b.cbz"}, false},
		{[]string{"a.cbz"}, false},
		{[]string{"a.cbr"}, false},
		{[]string{}, false},
		{nil, false},
	} {
		if got := booksFormat(tc.names); got != tc.want {
			t.Errorf("booksFormat(%v) = %v, want %v", tc.names, got, tc.want)
		}
	}
}

// ranBooks runs a download of n chapters in format on host and returns the app
func ranBooks(t *testing.T, host, format string, n int) (*App, *fakeSink) {
	t.Helper()
	// a desktop run has no keep-alive to wait on, so it runs as a phone and the host flips after
	runHost := host
	if host == "linux" {
		runHost = "android"
	}
	forceHost(t, runHost)
	a, sink := loadedApp(t, n)
	if err := a.ctrl.Configure(func(s *grabber.Settings) { s.Format = format }); err != nil {
		t.Fatal(err)
	}
	a.ctrl.SetAll(true)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the run to end", func() bool { return a.ctrl.Summary() != nil && !a.ctrl.Running() })
	waitKeepAliveOff(t, sink)
	forceHost(t, host)

	return a, sink
}

// addForBooks adds name to Books and returns the id of the handoff
func addForBooks(t *testing.T, a *App, sink *fakeSink, name string) uint64 {
	t.Helper()
	n := len(sink.booksShared)
	if err := a.AddToBooks(name); err != nil {
		t.Fatal(err)
	}
	if len(sink.booksShared) != n+1 || sink.booksShared[n].id == 0 {
		t.Fatalf("booksShared = %v, want a new call with an id", sink.booksShared)
	}

	return sink.booksShared[n].id
}

// jobsFiles returns the file each controller job recorded
func jobsFiles(a *App) []string {
	var files []string
	for _, j := range a.ctrl.Jobs() {
		files = append(files, j.File)
	}

	return files
}

func hasLog(a *App, sub string) bool {
	for _, l := range a.ctrl.Log() {
		if strings.Contains(l.Text, sub) {
			return true
		}
	}

	return false
}

func TestJobRowsCarryTheirFile(t *testing.T) {
	for _, tc := range []struct {
		host, format string
		file, books  bool
	}{
		{"ios", packer.FormatEPUB, true, true},
		{"ios", packer.FormatCBZ, true, false},
		{"android", packer.FormatEPUB, true, false},
		{"linux", packer.FormatEPUB, false, false},
		{"ios", packer.FormatRaw, false, false},
	} {
		a, _ := ranBooks(t, tc.host, tc.format, 2)
		st := a.State()
		files := map[string]bool{}
		if st.Summary != nil {
			for _, f := range a.ctrl.Summary().Files {
				files[f] = true
			}
		}
		seen := map[string]bool{}
		for _, j := range st.Jobs {
			if (j.File != "") != tc.file {
				t.Errorf("%s %s: row file %q, want set = %v", tc.host, tc.format, j.File, tc.file)
			}
			if tc.file {
				if !files[j.File] || seen[j.File] {
					t.Errorf("%s %s: row file %q isn't a distinct summary file", tc.host, tc.format, j.File)
				}
				seen[j.File] = true
			}
			if (j.Books == "ready") != tc.books || (j.Books != "" && j.Books != "ready") {
				t.Errorf("%s %s: row books %q, want ready = %v", tc.host, tc.format, j.Books, tc.books)
			}
		}
		if tc.file && len(seen) != 2 {
			t.Errorf("%s %s: %d rows with a file, want 2", tc.host, tc.format, len(seen))
		}
	}
}

func TestBundleRowCarriesTheBundle(t *testing.T) {
	forceHost(t, "android")
	a, sink := loadedApp(t, 2)
	if err := a.ctrl.Configure(func(s *grabber.Settings) {
		s.Format = packer.FormatEPUB
		s.Bundle = true
	}); err != nil {
		t.Fatal(err)
	}
	a.ctrl.SetAll(true)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the run to end", func() bool { return a.ctrl.Summary() != nil && !a.ctrl.Running() })
	waitKeepAliveOff(t, sink)

	sum := a.ctrl.Summary()
	if sum.Bundle == "" {
		t.Fatalf("no bundle in %+v", sum)
	}
	var got []string
	for _, f := range jobsFiles(a) {
		if f != "" {
			got = append(got, f)
		}
	}
	if len(got) != 1 || got[0] != sum.Bundle {
		t.Errorf("rows' files = %v, want [%s]", got, sum.Bundle)
	}
}

func TestShareLastIsAlwaysPlain(t *testing.T) {
	for _, tc := range []struct{ host, format string }{
		{"ios", packer.FormatEPUB}, {"ios", packer.FormatCBZ}, {"android", packer.FormatEPUB},
	} {
		a, sink := ranBooks(t, tc.host, tc.format, 2)
		if err := a.ShareLast(); err != nil {
			t.Fatal(err)
		}
		if len(sink.shared) != 1 || len(sink.shared[0]) != 2 || len(sink.booksShared) != 0 {
			t.Errorf("%s %s: shared=%v books=%v, want one plain share of both files", tc.host, tc.format, sink.shared, sink.booksShared)
		}
	}
}

func TestAddToBooksRefusals(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 2)
	sum := a.ctrl.Summary()
	if err := os.WriteFile(filepath.Join(sum.Dir, "other.epub"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gone := sum.Files[1]
	if err := os.Remove(filepath.Join(sum.Dir, gone)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"other.epub", "../x.epub", filepath.Join(sum.Dir, sum.Files[0]), "nope.epub", gone, ""} {
		if err := a.AddToBooks(name); messageKey(err) != "errors.nothingToShare" {
			t.Errorf("AddToBooks(%q) = %v, want nothingToShare", name, err)
		}
	}
	if len(sink.booksShared) != 0 || len(sink.shared) != 0 {
		t.Errorf("a refused call reached the sink: %v %v", sink.booksShared, sink.shared)
	}

	valid := sum.Files[0]
	id := addForBooks(t, a, sink, valid)
	if got := sink.booksShared[0].paths; len(got) != 1 || got[0] != filepath.Join(sum.Dir, valid) || id == 0 {
		t.Errorf("booksShared = %v", sink.booksShared)
	}
	if len(sink.shared) != 0 {
		t.Errorf("plain shares %v, want none", sink.shared)
	}
}

func TestAddToBooksIsRefusedOffIOSAndForOtherFormats(t *testing.T) {
	for _, host := range []string{"android", "linux"} {
		a, sink := ranBooks(t, host, packer.FormatEPUB, 1)
		if host == "linux" {
			a.ctrl.mu.Lock()
			a.ctrl.cur.summary.Files = []string{"a.epub"}
			a.ctrl.mu.Unlock()
		}
		name := ""
		if s := a.ctrl.Summary(); s != nil && len(s.Files) > 0 {
			name = s.Files[0]
		}
		if err := a.AddToBooks(name); messageKey(err) != "errors.booksUnavailable" {
			t.Errorf("%s: AddToBooks = %v, want booksUnavailable", host, err)
		}
		if len(sink.booksShared) != 0 {
			t.Errorf("%s: reached the sink", host)
		}
	}
	a, sink := ranBooks(t, "ios", packer.FormatCBZ, 1)
	if err := a.AddToBooks(a.ctrl.Summary().Files[0]); messageKey(err) != "errors.booksUnavailable" {
		t.Errorf("cbz: AddToBooks = %v, want booksUnavailable", err)
	}
	if len(sink.booksShared) != 0 {
		t.Errorf("cbz reached the sink")
	}
}

func TestBooksCallbackRemovesOnlyTheHandedOverFile(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 2)
	dir := a.ctrl.Summary().Dir
	files := a.ctrl.Summary().Files
	other := filepath.Join(dir, "other.epub")
	if err := os.WriteFile(other, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	id := addForBooks(t, a, sink, files[0])

	a.booksShareFinished(id, booksActivity, true)

	if _, err := os.Stat(filepath.Join(dir, files[0])); !os.IsNotExist(err) {
		t.Errorf("%s still there: %v", files[0], err)
	}
	for _, p := range []string{other, filepath.Join(dir, files[1])} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed", p)
		}
	}
	st := a.State()
	if !st.CanShare || !st.CanOpenFiles || st.Summary.BooksRemoved != 1 {
		t.Errorf("state after removal: %+v, summary %+v", st, st.Summary)
	}
	var added, sibling int
	for _, j := range st.Jobs {
		switch {
		case j.Books == "added" && j.File == "":
			added++
		case j.Books == "ready" && j.File == files[1]:
			sibling++
		}
	}
	if added != 1 || sibling != 1 {
		t.Errorf("rows = %+v, want one added without a file and one ready", st.Jobs)
	}
	if !hasLog(a, "Added "+files[0]+" to Books") || !hasLog(a, "Removed "+files[0]+" from the app") {
		t.Errorf("log lacks the expected lines: %v", a.ctrl.Log())
	}
	a.booksShareFinished(id, booksActivity, true)
	if st := a.State(); st.Summary.BooksRemoved != 1 {
		t.Errorf("a second callback changed BooksRemoved to %d", st.Summary.BooksRemoved)
	}
}

func TestBooksTwoRowsInTurn(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 2)
	dir := a.ctrl.Summary().Dir
	for _, f := range a.ctrl.Summary().Files {
		a.booksShareFinished(addForBooks(t, a, sink, f), booksActivity, true)
		if _, err := os.Stat(filepath.Join(dir, f)); !os.IsNotExist(err) {
			t.Errorf("%s still there: %v", f, err)
		}
	}
	st := a.State()
	if st.CanShare || !st.CanOpenFiles || st.Summary.BooksRemoved != 2 {
		t.Errorf("state: %+v, summary %+v", st, st.Summary)
	}
	for _, j := range st.Jobs {
		if j.Books != "added" || j.File != "" {
			t.Errorf("row %+v, want added without a file", j)
		}
	}
}

func TestBooksCallbackRefusesFilesOutsideTheOutputFolder(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	sum := a.ctrl.Summary()
	outside := filepath.Join(t.TempDir(), "x.epub")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(sum.Dir, outside)
	if err != nil {
		t.Fatal(err)
	}
	a.ctrl.mu.Lock()
	a.ctrl.cur.summary.Files = append(a.ctrl.cur.summary.Files, rel)
	a.ctrl.mu.Unlock()
	id := addForBooks(t, a, sink, rel)

	a.booksShareFinished(id, booksActivity, true)

	if _, err := os.Stat(outside); err != nil {
		t.Errorf("a file outside the output folder was removed")
	}
	if len(a.savedPaths()) != 2 {
		t.Errorf("saved files = %v, want both kept", a.savedPaths())
	}
}

func TestBooksCallbackRefusesAHandoffThatNoLongerMatches(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	name := a.ctrl.Summary().Files[0]
	id := addForBooks(t, a, sink, name)
	a.booksMu.Lock()
	a.books.name = "../elsewhere.epub"
	a.booksMu.Unlock()

	a.booksShareFinished(id, booksActivity, true)

	if len(a.savedPaths()) != 1 {
		t.Errorf("a mismatched handoff removed a file")
	}
}

func TestBooksCallbackRefusesAHandoffPointingAtASibling(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 2)
	sum := a.ctrl.Summary()
	id := addForBooks(t, a, sink, sum.Files[0])
	a.booksMu.Lock()
	a.books.path = filepath.Join(sum.Dir, sum.Files[1])
	a.booksMu.Unlock()

	a.booksShareFinished(id, booksActivity, true)

	if len(a.savedPaths()) != 2 {
		t.Errorf("saved = %v, want both files kept", a.savedPaths())
	}
	if got := a.State().Summary.BooksRemoved; got != 0 {
		t.Errorf("BooksRemoved = %d, want 0", got)
	}
}

func TestBooksCallbackLeavesSymlinksAlone(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	dir := a.ctrl.Summary().Dir
	target := filepath.Join(t.TempDir(), "t.epub")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.epub")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	a.ctrl.mu.Lock()
	a.ctrl.cur.summary.Files = append(a.ctrl.cur.summary.Files, "link.epub")
	a.ctrl.mu.Unlock()
	id := addForBooks(t, a, sink, "link.epub")

	a.booksShareFinished(id, booksActivity, true)

	if _, err := os.Lstat(link); err != nil {
		t.Errorf("the symlink was removed")
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("the symlink's target was removed")
	}
}

func TestBooksCallbackActsOnlyOnBooks(t *testing.T) {
	for _, tc := range []struct {
		name      string
		activity  string
		completed bool
		idDelta   uint64
	}{
		{"cancelled", booksActivity, false, 0},
		{"airdrop", "com.apple.UIKit.activity.AirDrop", true, 0},
		{"prefix", booksActivity + "X", true, 0},
		{"unknown id", booksActivity, true, 99},
	} {
		a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
		id := addForBooks(t, a, sink, a.ctrl.Summary().Files[0])
		a.booksShareFinished(id+tc.idDelta, tc.activity, tc.completed)
		if got := a.savedPaths(); len(got) != 1 {
			t.Errorf("%s: saved files = %v, want 1", tc.name, got)
		}
		if hasLog(a, "Added") {
			t.Errorf("%s: logged an add", tc.name)
		}
		if j := a.State().Jobs[0]; j.Books != "ready" {
			t.Errorf("%s: row books = %q, want ready", tc.name, j.Books)
		}
	}
}

func TestBooksCallbackLogsTheOutcome(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	id := addForBooks(t, a, sink, a.ctrl.Summary().Files[0])
	a.booksShareFinished(id+99, booksActivity, true)
	if hasLog(a, "Share sheet finished") {
		t.Errorf("an unknown id was logged")
	}
	a.booksShareFinished(id, "", false)
	if !hasLog(a, "Share sheet finished: activity=none, completed=false") {
		t.Errorf("log = %v", a.ctrl.Log())
	}
}

func TestBooksCancelledExtensionKeepsTheHandoff(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	id := addForBooks(t, a, sink, a.ctrl.Summary().Files[0])
	a.booksShareFinished(id, "com.apple.UIKit.activity.Mail", false)
	if len(a.savedPaths()) != 1 {
		t.Fatalf("a cancelled extension removed files")
	}
	a.booksShareFinished(id, booksActivity, true)
	if len(a.savedPaths()) != 0 {
		t.Errorf("Books after a cancelled extension didn't remove the file")
	}
}

func TestBooksHandoffEndsOnCompletionOrDismiss(t *testing.T) {
	for _, tc := range []struct {
		name      string
		activity  string
		completed bool
	}{
		{"completed elsewhere", "com.apple.UIKit.activity.Mail", true},
		{"dismissed", "", false},
	} {
		a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
		id := addForBooks(t, a, sink, a.ctrl.Summary().Files[0])
		a.booksShareFinished(id, tc.activity, tc.completed)
		a.booksShareFinished(id, booksActivity, true)
		if len(a.savedPaths()) != 1 || hasLog(a, "Added") {
			t.Errorf("%s: a later Books callback acted on a finished handoff", tc.name)
		}
	}
}

func TestBooksSettingOffKeepsTheFile(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	if err := a.SetRemoveAfterBooks(false); err != nil {
		t.Fatal(err)
	}
	name := a.ctrl.Summary().Files[0]
	id := addForBooks(t, a, sink, name)
	a.booksShareFinished(id, booksActivity, true)
	if len(a.savedPaths()) != 1 {
		t.Errorf("a file was removed with the setting off")
	}
	if !hasLog(a, "Added "+name+" to Books") || hasLog(a, "Removed") {
		t.Errorf("log = %v", a.ctrl.Log())
	}
	st := a.State()
	if j := st.Jobs[0]; j.Books != "added" || j.File != name || st.Summary.BooksRemoved != 0 {
		t.Errorf("row %+v, summary %+v, want added with its file kept", j, st.Summary)
	}
	if got := loadPrefs(a.prefsPath); got.RemoveAfterBooks {
		t.Errorf("the setting wasn't saved")
	}
}

func TestBooksStaleHandoffIsReplaced(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 2)
	files := a.ctrl.Summary().Files
	first := addForBooks(t, a, sink, files[0])
	second := addForBooks(t, a, sink, files[1])
	a.booksShareFinished(first, booksActivity, true)
	if len(a.savedPaths()) != 2 {
		t.Errorf("a stale id removed files")
	}
	a.booksShareFinished(second, booksActivity, true)
	paths := a.savedPaths()
	if len(paths) != 1 || filepath.Base(paths[0]) != files[0] {
		t.Errorf("saved = %v, want only %s left", paths, files[0])
	}
}

func TestBooksRemovesTheEmptySeriesFolder(t *testing.T) {
	for _, tc := range []struct {
		name     string
		series   bool
		leftover bool
		wantDir  bool
	}{
		{"empty", true, false, false},
		{"leftover", true, true, true},
		{"no series folder", false, false, true},
	} {
		forceHost(t, "ios")
		a, sink := loadedApp(t, 1)
		if err := a.ctrl.Configure(func(s *grabber.Settings) {
			s.Format = packer.FormatEPUB
			s.SeriesFolder = tc.series
		}); err != nil {
			t.Fatal(err)
		}
		a.ctrl.SetAll(true)
		if err := a.Start(); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, "the run", func() bool { return a.ctrl.Summary() != nil && !a.ctrl.Running() })
		waitKeepAliveOff(t, sink)
		dir := a.ctrl.Summary().Dir
		if tc.leftover {
			if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		id := addForBooks(t, a, sink, a.ctrl.Summary().Files[0])
		a.booksShareFinished(id, booksActivity, true)
		_, err := os.Stat(dir)
		if hasLog(a, "Removed the empty folder") != (tc.series && !tc.leftover) {
			t.Errorf("%s: the empty-folder log line doesn't match", tc.name)
		}
		if (err == nil) != tc.wantDir {
			t.Errorf("%s: folder %s exists = %v, want %v", tc.name, dir, err == nil, tc.wantDir)
		}
		if !tc.series {
			if _, err := os.Stat(a.ctrl.Settings().OutputDir); err != nil {
				t.Errorf("%s: the output folder is gone", tc.name)
			}
		}
	}
}

func TestStrictlyInside(t *testing.T) {
	for _, tc := range []struct {
		root, path string
		want       bool
	}{
		{"/a", "/a/b", true},
		{"/a", "/a", false},
		{"/a", "/b", false},
		{"/a", "/a/../b", false},
		{"/a", "/ab/c", false},
		{"/a/", "/a/b", true},
		{"/a", "/a/b/", true},
		{"/a", "b/c", false},
		{"/a", "/a/..foo", true},
	} {
		if got := strictlyInside(tc.root, tc.path); got != tc.want {
			t.Errorf("strictlyInside(%q, %q) = %v", tc.root, tc.path, got)
		}
	}
}

func TestRemoveAfterBooksDefaultsAndPlatform(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"checkUpdates": false}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); !got.RemoveAfterBooks {
		t.Errorf("a file without the key gives false, want true")
	}
	forceHost(t, "android")
	a, _ := loadedApp(t, 1)
	if err := a.SetRemoveAfterBooks(false); err != nil {
		t.Fatal(err)
	}
	if !a.State().Prefs.RemoveAfterBooks {
		t.Errorf("SetRemoveAfterBooks changed the setting on Android")
	}
}

func TestBooksKeepsTheOldOutputFolderWhenItMovesUp(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	old := a.ctrl.Summary().Dir
	id := addForBooks(t, a, sink, a.ctrl.Summary().Files[0])
	parent := filepath.Dir(old)
	if err := a.ctrl.Configure(func(s *grabber.Settings) { s.OutputDir = parent }); err != nil {
		t.Fatal(err)
	}

	a.booksShareFinished(id, booksActivity, true)

	if _, err := os.Stat(old); err != nil {
		t.Errorf("the old output folder was removed: %v", err)
	}
	if hasLog(a, "Removed the empty folder") {
		t.Errorf("logged an empty-folder removal")
	}
}

func TestBooksDoesNothingWhenAnotherRunReplacedTheSummary(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	files := a.ctrl.Summary().Files
	dir := a.ctrl.Summary().Dir
	id := addForBooks(t, a, sink, files[0])
	a.ctrl.mu.Lock()
	a.ctrl.cur.summary.Dir = filepath.Join(dir, "other")
	a.ctrl.mu.Unlock()

	a.booksShareFinished(id, booksActivity, true)

	if _, err := os.Stat(filepath.Join(dir, files[0])); err != nil {
		t.Errorf("a file was removed after the summary changed: %v", err)
	}
	if hasLog(a, "Removed") {
		t.Errorf("log = %v", a.ctrl.Log())
	}
}
