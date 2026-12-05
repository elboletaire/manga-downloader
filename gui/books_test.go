// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
)

func TestBooksFormat(t *testing.T) {
	for name, want := range map[string]bool{
		"a.epub": true, "a.PDF": true, "a.EPUB": true,
		"a.cbz": false, "a.cbr": false, "a": false, "": false,
	} {
		if got := booksFormat(name); got != want {
			t.Errorf("booksFormat(%q) = %v, want %v", name, got, want)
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

// jobsFiles returns the file each controller job recorded
func jobsFiles(a *App) []string {
	var files []string
	for _, j := range a.ctrl.Jobs() {
		files = append(files, j.File)
	}

	return files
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
			if j.Books != tc.books {
				t.Errorf("%s %s: row books %v, want %v", tc.host, tc.format, j.Books, tc.books)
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
		s.SkipExisting = true
	}); err != nil {
		t.Fatal(err)
	}
	run := func() *Summary {
		a.ctrl.SetAll(true)
		if err := a.Start(); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, "the run to end", func() bool { return a.ctrl.Summary() != nil && !a.ctrl.Running() })
		waitKeepAliveOff(t, sink)

		return a.ctrl.Summary()
	}
	rowFiles := func() []string {
		var got []string
		for _, f := range jobsFiles(a) {
			if f != "" {
				got = append(got, f)
			}
		}

		return got
	}

	sum := run()
	if sum.Bundle == "" {
		t.Fatalf("no bundle in %+v", sum)
	}
	if got := rowFiles(); len(got) != 1 || got[0] != sum.Bundle {
		t.Errorf("rows' files = %v, want [%s]", got, sum.Bundle)
	}

	again := run()
	if len(again.Files) != 0 || len(again.ExistingFiles) != 1 || again.ExistingFiles[0] != sum.Bundle {
		t.Errorf("rerun files %v, existing %v, want none and [%s]", again.Files, again.ExistingFiles, sum.Bundle)
	}
	if got := rowFiles(); len(got) != 1 || got[0] != sum.Bundle {
		t.Errorf("skipped row's files = %v, want [%s]", got, sum.Bundle)
	}
	if jobs := a.ctrl.Jobs(); len(jobs) != 1 || jobs[0].State != JobSkipped {
		t.Errorf("jobs = %+v, want one skipped row", jobs)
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
		if len(sink.shared) != 1 || len(sink.shared[0]) != 2 {
			t.Errorf("%s %s: shared=%v, want one share of both files", tc.host, tc.format, sink.shared)
		}
	}
}

func TestAddToBooksRefusals(t *testing.T) {
	a, sink := ranBooks(t, "ios", packer.FormatEPUB, 2)
	sum := a.ctrl.Summary()
	if err := os.WriteFile(filepath.Join(sum.Dir, "other.epub"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(sum.Dir, "x.epub"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.ctrl.mu.Lock()
	a.ctrl.cur.summary.ExistingFiles = []string{"x.epub", "../escape.epub", "link.epub"}
	a.ctrl.mu.Unlock()
	// a real file outside Dir, and a symlink inside it pointing at one
	outside := filepath.Join(filepath.Dir(sum.Dir), "escape.epub")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(sum.Dir, "link.epub")); err != nil {
		t.Fatal(err)
	}
	gone := sum.Files[1]
	if err := os.Remove(filepath.Join(sum.Dir, gone)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"other.epub", "../x.epub", "../escape.epub", "link.epub", filepath.Join(sum.Dir, sum.Files[0]), "nope.epub", gone, "", "x.epub"} {
		if err := a.AddToBooks(name); messageKey(err) != "errors.nothingToShare" {
			t.Errorf("AddToBooks(%q) = %v, want nothingToShare", name, err)
		}
	}
	if len(sink.shared) != 0 {
		t.Errorf("a refused call reached the sink: %v", sink.shared)
	}

	valid := sum.Files[0]
	if err := a.AddToBooks(valid); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{filepath.Join(sum.Dir, valid)}}; !reflect.DeepEqual(sink.shared, want) {
		t.Errorf("shared = %v, want %v", sink.shared, want)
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
		if len(sink.shared) != 0 {
			t.Errorf("%s: reached the sink", host)
		}
	}
	a, sink := ranBooks(t, "ios", packer.FormatCBZ, 1)
	if err := a.AddToBooks(a.ctrl.Summary().Files[0]); messageKey(err) != "errors.booksUnavailable" {
		t.Errorf("cbz: AddToBooks = %v, want booksUnavailable", err)
	}
	if len(sink.shared) != 0 {
		t.Errorf("cbz reached the sink")
	}
}

func TestAddToBooksTakesExistingFiles(t *testing.T) {
	forceHost(t, "ios")
	a, sink := loadedApp(t, 2)
	if err := a.ctrl.Configure(func(s *grabber.Settings) {
		s.Format = packer.FormatEPUB
		s.SkipExisting = true
	}); err != nil {
		t.Fatal(err)
	}
	run := func() {
		a.ctrl.SetAll(true)
		if err := a.Start(); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, "the run to end", func() bool { return a.ctrl.Summary() != nil && !a.ctrl.Running() })
		waitKeepAliveOff(t, sink)
	}
	run()
	run()

	sum := a.ctrl.Summary()
	if len(sum.Files) != 0 || len(sum.ExistingFiles) != 2 {
		t.Fatalf("files %v, existing %v, want none and two", sum.Files, sum.ExistingFiles)
	}
	st := a.State()
	if st.CanShare || !st.CanOpenFiles {
		t.Errorf("CanShare %v, CanOpenFiles %v, want false and true", st.CanShare, st.CanOpenFiles)
	}
	for _, j := range st.Jobs {
		if j.State != "skipped" || j.File == "" || !j.Books {
			t.Errorf("row %+v, want skipped with a file and a book button", j)
		}
	}

	name := sum.ExistingFiles[0]
	if err := a.AddToBooks(name); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{filepath.Join(sum.Dir, name)}}; !reflect.DeepEqual(sink.shared, want) {
		t.Errorf("shared = %v, want %v", sink.shared, want)
	}
	gone := sum.ExistingFiles[1]
	if err := os.Remove(filepath.Join(sum.Dir, gone)); err != nil {
		t.Fatal(err)
	}
	if err := a.AddToBooks(gone); messageKey(err) != "errors.nothingToShare" {
		t.Errorf("AddToBooks(deleted) = %v, want nothingToShare", err)
	}
}

func TestSkippedRowsOfOtherFormatsOrHostsHaveNoBooksButton(t *testing.T) {
	for _, tc := range []struct{ host, format string }{
		{"ios", packer.FormatCBZ}, {"android", packer.FormatEPUB},
	} {
		forceHost(t, tc.host)
		a, sink := loadedApp(t, 1)
		if err := a.ctrl.Configure(func(s *grabber.Settings) {
			s.Format = tc.format
			s.SkipExisting = true
		}); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			a.ctrl.SetAll(true)
			if err := a.Start(); err != nil {
				t.Fatal(err)
			}
			waitUntil(t, "the run to end", func() bool { return a.ctrl.Summary() != nil && !a.ctrl.Running() })
			waitKeepAliveOff(t, sink)
		}
		jobs := a.State().Jobs
		if len(jobs) != 1 || jobs[0].File == "" || jobs[0].Books {
			t.Errorf("%s %s: rows %+v, want a file and no book button", tc.host, tc.format, jobs)
		}
	}
}
