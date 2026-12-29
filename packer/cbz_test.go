// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"archive/zip"
	"path/filepath"
	"sort"
	"testing"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
)

// entryNames opens the zip at path and returns its entry names, in order.
func entryNames(t *testing.T, path string) []string {
	t.Helper()

	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("opening archive: %v", err)
	}
	defer r.Close()

	names := make([]string, len(r.File))
	for i, f := range r.File {
		names[i] = f.Name
	}
	return names
}

func TestArchiveCBZNoFiles(t *testing.T) {
	err := ArchiveCBZ(filepath.Join(t.TempDir(), "empty.cbz"), []File{}, func(page, progress int) {})
	if err == nil {
		t.Fatal("expected an error when archiving zero files, got nil")
	}
}

func TestPaddedChapterNumber(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{1, "0001"},
		{10, "0010"},
		{10.5, "0010.5"},
		{186, "0186"},
		{1186, "1186"},
		{1186.5, "1186.5"},
		{0, "0000"},
	}

	for _, c := range cases {
		if got := paddedChapterNumber(c.in); got != c.want {
			t.Errorf("paddedChapterNumber(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

// fakeSite is a minimal grabber.Site implementation for testing PackBundle's
// entry-naming behavior without hitting a real site.
type fakeSite struct {
	title     string
	template  string
	convert   grabber.ConvertFormats
	format    string
	direction string
}

func (f *fakeSite) Test() (bool, error)                           { return true, nil }
func (f *fakeSite) FetchChapters() (grabber.Filterables, []error) { return nil, nil }
func (f *fakeSite) FetchChapter(grabber.Filterable) (*grabber.Chapter, error) {
	return nil, nil
}
func (f *fakeSite) FetchTitle() (string, error) { return f.title, nil }
func (f *fakeSite) BaseUrl() string             { return "https://example.com" }
func (f *fakeSite) GetFilenameTemplate() string { return f.template }
func (f *fakeSite) GetFormat() string {
	if f.format == "" {
		return FormatCBZ
	}
	return f.format
}
func (f *fakeSite) GetReadingDirection() string { return f.direction }
func (f *fakeSite) GetConvertImages() grabber.ConvertFormats {
	return f.convert
}
func (f *fakeSite) GetJPEGQuality() int { return grabber.JPEGQualityDefault }
func (f *fakeSite) GetCompress() bool   { return false }
func (f *fakeSite) GetMaxConcurrency() grabber.MaxConcurrency {
	return grabber.MaxConcurrency{Chapters: 1, Pages: 1}
}
func (f *fakeSite) GetPreferredLanguage() string  { return "" }
func (f *fakeSite) GetPreferredScanlator() string { return "" }
func (f *fakeSite) GetRetries() uint8             { return 0 }

// TestPackBundleConvertsPages is the only test covering the whole path the
// --convert-images setting travels: from the Site interface, through the
// packer, into the archive entry names.
func TestPackBundleConvertsPages(t *testing.T) {
	site := &fakeSite{
		title:    "Test Series",
		template: FilenameTemplateDefault,
		convert:  grabber.ConvertFormats{grabber.ConvertAVIF: true},
	}

	chapters := []*DownloadedChapter{
		{
			Chapter: &grabber.Chapter{Number: 1},
			Files:   []*downloader.File{{Data: avifBytes(t, gradientImage(16, 16))}},
		},
	}

	dir := t.TempDir()
	filename, err := PackBundle(dir, titleOf(site), site, chapters, "1", func(page, progress int) {})
	if err != nil {
		t.Fatalf("PackBundle: %v", err)
	}

	names := entryNames(t, filepath.Join(dir, filename))
	if len(names) != 1 || names[0] != "001 Chapter 0001/000.jpg" {
		t.Errorf("got %v, want [001 Chapter 0001/000.jpg]", names)
	}
}

// readers sort the entries by path, which has to give the chapters in order
func TestPackBundleEntriesSortInOrder(t *testing.T) {
	site := &fakeSite{title: "Test Series", template: FilenameTemplateDefault}
	numbers := []float64{0.5, 1, 1, 1.5, 2}
	for n := 3; n <= 1000; n++ {
		numbers = append(numbers, float64(n))
	}
	var chapters []*DownloadedChapter
	for _, n := range numbers {
		chapters = append(chapters, &DownloadedChapter{Chapter: &grabber.Chapter{Number: n}, Files: []*downloader.File{{Data: []byte("p0")}}})
	}

	dir := t.TempDir()
	filename, err := PackBundle(dir, titleOf(site), site, chapters, "all", func(page, progress int) {})
	if err != nil {
		t.Fatalf("PackBundle: %v", err)
	}

	names := entryNames(t, filepath.Join(dir, filename))
	if len(names) != len(numbers) || !sort.StringsAreSorted(names) {
		t.Errorf("%d entries, sorted %v, want %d sorted ones", len(names), sort.StringsAreSorted(names), len(numbers))
	}
}

func TestPackBundleEntryNames(t *testing.T) {
	site := &fakeSite{title: "Test Series", template: FilenameTemplateDefault}

	chapters := []*DownloadedChapter{
		{
			Chapter: &grabber.Chapter{Number: 1},
			Files: []*downloader.File{
				{Data: []byte("ch1-p0")},
				{Data: []byte("ch1-p1")},
			},
		},
		{
			Chapter: &grabber.Chapter{Number: 10.5},
			Files: []*downloader.File{
				{Data: []byte("ch10.5-p0")},
			},
		},
	}

	dir := t.TempDir()
	filename, err := PackBundle(dir, titleOf(site), site, chapters, "1-10.5", func(page, progress int) {})
	if err != nil {
		t.Fatalf("PackBundle: %v", err)
	}

	names := entryNames(t, filepath.Join(dir, filename))
	want := []string{
		"001 Chapter 0001/000.jpg",
		"001 Chapter 0001/001.jpg",
		"002 Chapter 0010.5/000.jpg",
	}
	if len(names) != len(want) {
		t.Fatalf("got %d entries, want %d: %v", len(names), len(want), names)
	}
	for i, n := range names {
		if n != want[i] {
			t.Errorf("entry %d = %q, want %q", i, n, want[i])
		}
	}
}
