// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/packer"
)

// renamedSeries runs the library entry of url over dir while the site calls the
// series title, with the pins the library gives after a first run
func renamedSeries(t *testing.T, url, dir, title string, chapters []fakeChapter, e LibraryEntry) SeriesResult {
	t.Helper()
	useSites(t, map[string]libSite{url: {fakeSite: newFakeSite(t, chapters...), title: title}})
	return UpdateSeries(context.Background(), e, 0, 1, nil)
}

// noVersionedCopy fails when dir holds a " v2" copy, or a file under the site's
// new name, which a rename must not make
func noVersionedCopy(t *testing.T, dir string) {
	t.Helper()
	err := filepath.Walk(dir, func(path string, _ os.FileInfo, err error) error {
		if err == nil && strings.Contains(filepath.Base(path), " v2") {
			t.Errorf("a versioned copy was written: %s", path)
		}
		if err == nil && strings.Contains(path, "New Name") {
			t.Errorf("a file took the site's new name: %s", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestUpdateSeriesRenameKeepsEveryFileName(t *testing.T) {
	const url = "https://example.com/a"
	oneVolume := []fakeChapter{{number: 1, pages: 1, volume: 1}, {number: 2, pages: 1, volume: 1}}
	parts := func(number float64) []fakeChapter {
		return []fakeChapter{{number: number, pages: 1, part: "a"}, {number: number, pages: 1, part: "b"}}
	}
	plain := []fakeChapter{{number: 1, pages: 1}, {number: 2, pages: 1}}
	cases := []struct {
		name         string
		set          func(*LibraryEntry)
		first, added []fakeChapter
	}{
		{"per chapter", func(*LibraryEntry) {}, plain, []fakeChapter{{number: 3, pages: 1}}},
		{"volumes auto", func(e *LibraryEntry) { e.Settings.Volumes = VolumesAuto }, oneVolume, []fakeChapter{{number: 3, pages: 1, volume: 2}}},
		{"volume ranges", func(e *LibraryEntry) { e.Settings.Volumes = "1-2/3" }, plain, []fakeChapter{{number: 3, pages: 1}}},
		{"parts", func(e *LibraryEntry) { e.Settings.Volumes = VolumesParts }, parts(1), parts(2)},
		{"raw", func(e *LibraryEntry) { e.Settings.Format = packer.FormatRaw }, plain, []fakeChapter{{number: 3, pages: 1}}},
		{"epub", func(e *LibraryEntry) { e.Settings.Format = packer.FormatEPUB }, plain, []fakeChapter{{number: 3, pages: 1}}},
		{"pdf", func(e *LibraryEntry) { e.Settings.Format = packer.FormatPDF }, plain, []fakeChapter{{number: 3, pages: 1}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			first := pinnedEntry(url, dir, "", "")
			tc.set(&first)
			if r := renamedSeries(t, url, dir, "Old Name", tc.first, first); !r.OK() || r.Saved == 0 {
				t.Fatalf("first run = %+v", r)
			}

			// the site renames the series and lists one more chapter
			pinned := pinnedEntry(url, dir, "Old Name", "Old Name")
			tc.set(&pinned)
			added := append(append([]fakeChapter{}, tc.first...), tc.added...)
			r := renamedSeries(t, url, dir, "New Name", added, pinned)
			if !r.OK() || r.Saved != 1 {
				t.Errorf("rename run = %+v, want the one new file", r)
			}
			if r.Title != "Old Name" || r.SiteTitle != "New Name" || r.Folder != "Old Name" {
				t.Errorf("names = %q, %q, %q; want Old Name, New Name, Old Name", r.Title, r.SiteTitle, r.Folder)
			}

			// a run after that finds everything, and writes nothing
			again := renamedSeries(t, url, dir, "New Name", added, pinned)
			if !again.OK() || again.Saved != 0 {
				t.Errorf("second run after the rename = %+v, want nothing new", again)
			}
			noVersionedCopy(t, dir)
			if got := seriesDirs(t, dir); len(got) != 1 || got[0] != "Old Name" {
				t.Errorf("folders = %v, want only Old Name", got)
			}
		})
	}
}

// epubBooks maps each EPUB under dir to its identifier and series, read from its OPF
func epubBooks(t *testing.T, dir string) map[string]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "Old Name", "*.epub"))
	if err != nil {
		t.Fatal(err)
	}
	identity := regexp.MustCompile(`<dc:identifier id="book-id">([^<]+)</dc:identifier>`)
	series := regexp.MustCompile(`belongs-to-collection">([^<]*)</meta>`)
	out := map[string]string{}
	for _, file := range files {
		zr, err := zip.OpenReader(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range zr.File {
			if !strings.HasSuffix(f.Name, ".opf") {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, _ := io.ReadAll(rc)
			rc.Close()
			id := identity.FindSubmatch(data)
			col := series.FindSubmatch(data)
			if id == nil || col == nil {
				t.Fatalf("%s: no identifier or series in its OPF", file)
			}
			out[filepath.Base(file)] = string(id[1]) + " | " + string(col[1])
		}
		zr.Close()
	}
	return out
}

func TestUpdateSeriesRenamedEPUBKeepsItsIdentity(t *testing.T) {
	const url = "https://example.com/a"
	before := []fakeChapter{{number: 1, pages: 1}, {number: 2, pages: 1}}
	after := append(append([]fakeChapter{}, before...), fakeChapter{number: 3, pages: 1})

	// the library: two books under the old name, then a rename and a new chapter
	dir := t.TempDir()
	first := pinnedEntry(url, dir, "", "")
	first.Settings.Format = packer.FormatEPUB
	renamedSeries(t, url, dir, "Old Name", before, first)
	pinned := pinnedEntry(url, dir, "Old Name", "Old Name")
	pinned.Settings.Format = packer.FormatEPUB
	if r := renamedSeries(t, url, dir, "New Name", after, pinned); !r.OK() || r.Saved != 1 {
		t.Fatalf("rename run = %+v", r)
	}

	// the reference: the same series, never renamed, all three chapters
	ref := t.TempDir()
	reference := pinnedEntry(url, ref, "Old Name", "Old Name")
	reference.Settings.Format = packer.FormatEPUB
	if r := renamedSeries(t, url, ref, "Old Name", after, reference); !r.OK() {
		t.Fatalf("reference run = %+v", r)
	}

	got, want := epubBooks(t, dir), epubBooks(t, ref)
	if len(got) != 3 || len(want) != 3 {
		t.Fatalf("books: %d after the rename, %d in the reference, want 3 each", len(got), len(want))
	}
	for name, id := range want {
		if got[name] != id {
			t.Errorf("%s: %q after the rename, %q in the reference", name, got[name], id)
		}
	}
}
