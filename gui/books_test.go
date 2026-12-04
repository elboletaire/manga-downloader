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
	forceHost(t, host)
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

	return a, sink
}

// shareForBooks shares and returns the id of the handoff
func shareForBooks(t *testing.T, a *App, sink *fakeSink) uint64 {
	t.Helper()
	if err := a.ShareLast(); err != nil {
		t.Fatal(err)
	}
	if len(sink.booksShared) == 0 || sink.booksShared[len(sink.booksShared)-1].id == 0 {
		t.Fatalf("booksShared = %v, want a call with an id", sink.booksShared)
	}

	return sink.booksShared[len(sink.booksShared)-1].id
}

func hasLog(a *App, sub string) bool {
	for _, l := range a.ctrl.Log() {
		if strings.Contains(l.Text, sub) {
			return true
		}
	}

	return false
}

func TestCanAddToBooks(t *testing.T) {
	for _, tc := range []struct {
		host, format string
		share, books bool
	}{
		{"ios", packer.FormatEPUB, true, true},
		{"ios", packer.FormatCBZ, true, false},
		{"android", packer.FormatEPUB, true, false},
		{"ios", packer.FormatRaw, false, false},
	} {
		a, _ := ranBooks(t, tc.host, tc.format, 1)
		st := a.State()
		if st.CanShare != tc.share || st.CanAddToBooks != tc.books {
			t.Errorf("%s %s: CanShare=%v CanAddToBooks=%v, want %v %v", tc.host, tc.format, st.CanShare, st.CanAddToBooks, tc.share, tc.books)
		}
	}
}

func TestShareLastChoosesTheSink(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	shareForBooks(t, a, sink)
	if len(sink.shared) != 0 {
		t.Errorf("plain shares %v, want none", sink.shared)
	}
	for _, tc := range []struct{ host, format string }{{"ios", packer.FormatCBZ}, {"android", packer.FormatEPUB}} {
		a, sink := ranBooks(t, tc.host, tc.format, 1)
		if err := a.ShareLast(); err != nil {
			t.Fatal(err)
		}
		if len(sink.shared) != 1 || len(sink.booksShared) != 0 {
			t.Errorf("%s %s: shared=%v books=%v, want one plain share", tc.host, tc.format, sink.shared, sink.booksShared)
		}
	}
}

func TestBooksCallbackRemovesOnlyHandedOverFiles(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 2)
	dir := a.ctrl.Summary().Dir
	files := a.ctrl.Summary().Files
	other := filepath.Join(dir, "other.epub")
	outside := filepath.Join(t.TempDir(), "x.epub")
	for _, p := range []string{other, outside} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	id := shareForBooks(t, a, sink)

	a.booksShareFinished(id, booksActivity, true)

	for _, f := range files {
		if _, err := os.Stat(filepath.Join(dir, f)); !os.IsNotExist(err) {
			t.Errorf("%s still there: %v", f, err)
		}
	}
	for _, p := range []string{other, outside} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed", p)
		}
	}
	st := a.State()
	if st.CanShare || st.CanAddToBooks || !st.CanOpenFiles || st.Summary.BooksRemoved != 2 {
		t.Errorf("state after removal: %+v, summary %+v", st, st.Summary)
	}
	if !hasLog(a, "Added 2 files to Books") || !hasLog(a, "Removed "+files[0]+" from the app") {
		t.Errorf("log lacks the expected lines: %v", a.ctrl.Log())
	}
	a.booksShareFinished(id, booksActivity, true)
	if st := a.State(); st.Summary.BooksRemoved != 2 {
		t.Errorf("a second callback changed BooksRemoved to %d", st.Summary.BooksRemoved)
	}
}

func TestBooksCallbackRefusesPathsOutsideTheOutputFolder(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	sum := a.ctrl.Summary()
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "x.epub")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(sum.Dir, outside)
	if err != nil {
		t.Fatal(err)
	}
	a.ctrl.mu.Lock()
	a.ctrl.cur.summary.Files = append(a.ctrl.cur.summary.Files, rel, outside)
	a.ctrl.mu.Unlock()
	id := shareForBooks(t, a, sink)
	a.booksMu.Lock()
	a.books.paths = append(a.books.paths, filepath.Join(sum.Dir, rel), outside, filepath.Join(sum.Dir, "..", "..", "x.epub"))
	a.booksMu.Unlock()

	a.booksShareFinished(id, booksActivity, true)

	if _, err := os.Stat(outside); err != nil {
		t.Errorf("a file outside the output folder was removed")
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
	id := shareForBooks(t, a, sink)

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
		seconds   bool
	}{
		{"cancelled", booksActivity, false, 0, false},
		{"airdrop", "com.apple.UIKit.activity.AirDrop", true, 0, false},
		{"prefix", booksActivity + "X", true, 0, false},
		{"unknown id", booksActivity, true, 99, false},
	} {
		a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
		id := shareForBooks(t, a, sink)
		a.booksShareFinished(id+tc.idDelta, tc.activity, tc.completed)
		if got := a.savedPaths(); len(got) != 1 {
			t.Errorf("%s: saved files = %v, want 1", tc.name, got)
		}
		if hasLog(a, "Added") {
			t.Errorf("%s: logged an add", tc.name)
		}
	}
}

func TestBooksCancelledExtensionKeepsTheHandoff(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	id := shareForBooks(t, a, sink)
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
		id := shareForBooks(t, a, sink)
		a.booksShareFinished(id, tc.activity, tc.completed)
		a.booksShareFinished(id, booksActivity, true)
		if len(a.savedPaths()) != 1 || hasLog(a, "Added") {
			t.Errorf("%s: a later Books callback acted on a finished handoff", tc.name)
		}
	}
}

func TestBooksSettingOffKeepsTheFiles(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	if err := a.SetRemoveAfterBooks(false); err != nil {
		t.Fatal(err)
	}
	id := shareForBooks(t, a, sink)
	a.booksShareFinished(id, booksActivity, true)
	if len(a.savedPaths()) != 1 {
		t.Errorf("a file was removed with the setting off")
	}
	if !hasLog(a, "Added 1 file to Books") || hasLog(a, "Removed") {
		t.Errorf("log = %v", a.ctrl.Log())
	}
	if got := loadPrefs(a.prefsPath); got.RemoveAfterBooks {
		t.Errorf("the setting wasn't saved")
	}
}

func TestBooksStaleHandoffIsReplaced(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 1)
	first := shareForBooks(t, a, sink)
	second := shareForBooks(t, a, sink)
	a.booksShareFinished(first, booksActivity, true)
	if len(a.savedPaths()) != 1 {
		t.Errorf("a stale id removed files")
	}
	a.booksShareFinished(second, booksActivity, true)
	if len(a.savedPaths()) != 0 {
		t.Errorf("the current id didn't remove the file")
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
		id := shareForBooks(t, a, sink)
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
	id := shareForBooks(t, a, sink)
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
	id := shareForBooks(t, a, sink)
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
