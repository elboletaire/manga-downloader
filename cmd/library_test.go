// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
	fcolor "github.com/fatih/color"
)

// librarySite is a site of n chapters whose pages a test server answers;
// a page path ending in /fail answers 500
type librarySite struct {
	*grabber.Grabber
	title  string
	pages  map[float64]int
	failed map[float64]bool
	server *httptest.Server
}

func (l *librarySite) Test() (bool, error)         { return true, nil }
func (l *librarySite) FetchTitle() (string, error) { return l.title, nil }
func (l *librarySite) FetchChapters() (grabber.Filterables, []error) {
	var out grabber.Filterables
	for n := 1; n <= len(l.pages); n++ {
		out = append(out, &grabber.Chapter{Title: fmt.Sprintf("Chapter %d", n), Number: float64(n), Label: grabber.Label{Style: grabber.LabelNumbered}})
	}
	return out, nil
}
func (l *librarySite) FetchChapter(f grabber.Filterable) (*grabber.Chapter, error) {
	n := f.GetNumber()
	c := &grabber.Chapter{Title: fmt.Sprintf("Chapter %g", n), Number: n, PagesCount: int64(l.pages[n]), Label: grabber.Label{Style: grabber.LabelNumbered}}
	for i := 0; i < l.pages[n]; i++ {
		url := fmt.Sprintf("%s/%g/%d", l.server.URL, n, i)
		if l.failed[n] {
			url += "/fail"
		}
		c.Pages = append(c.Pages, grabber.Page{Number: int64(i + 1), URL: url})
	}
	return c, nil
}

// libraryOpener opens the series of each url from sites, as core.Open would;
// an url with no site fails to open
func libraryOpener(t *testing.T, sites map[string]*librarySite) func(string, *grabber.Settings) (*core.Series, error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/fail") {
			http.Error(w, "gone", http.StatusInternalServerError)
			return
		}
		img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		// each page its own image, so no chapter reads as a placeholder
		img.Set(0, 0, color.NRGBA{R: uint8(len(r.URL.Path)), G: r.URL.Path[len(r.URL.Path)-1], A: 255})
		w.Header().Set("Content-Type", "image/png")
		_ = png.Encode(w, img)
	}))
	t.Cleanup(server.Close)
	return func(url string, s *grabber.Settings) (*core.Series, error) {
		site, ok := sites[url]
		if !ok {
			return nil, errors.New("site not recognised")
		}
		site.server = server
		site.Grabber = &grabber.Grabber{URL: url, Settings: s}
		return core.Open(site, s)
	}
}

// libraryFile writes content as a series.yaml whose output-dir is a new
// folder, and reads it
func libraryFile(t *testing.T, content string) (*library.File, string) {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, "Manga")
	path := filepath.Join(dir, library.FileName)
	content = strings.ReplaceAll(content, "OUT", filepath.ToSlash(out))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := library.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	return f, out
}

func noColor(t *testing.T) {
	t.Helper()
	old := fcolor.NoColor
	fcolor.NoColor = true
	t.Cleanup(func() { fcolor.NoColor = old })
}

func libraryTestBase() grabber.Settings {
	s := libraryBase()
	s.MaxConcurrency = grabber.MaxConcurrency{Chapters: 1, Pages: 1}
	s.Retry = 0
	return s
}

// a series that fails (one no site opens, a bad value, a typo, a key the
// library refuses) is reported and the next one goes on; the summary names
// each, and the exit code is 1
func TestRunLibraryGoesOnAfterAFailure(t *testing.T) {
	noColor(t)
	f, out := libraryFile(t, `defaults:
  output-dir: OUT
series:
  - url: https://a.example/one
  - url: https://nowhere.example/two
  - url: https://c.example/three
    format: nope
  - url: https://e.example/typo
    formt: cbz
  - url: https://f.example/again
    skip-existing: false
  - format: cbz
  - url: https://d.example/four
`)
	open := libraryOpener(t, map[string]*librarySite{
		"https://a.example/one":   {title: "One", pages: map[float64]int{1: 1, 2: 1}},
		"https://c.example/three": {title: "Three", pages: map[float64]int{1: 1}},
		"https://d.example/four":  {title: "Four", pages: map[float64]int{1: 1}},
		"https://e.example/typo":  {title: "Typo", pages: map[float64]int{1: 1}},
		"https://f.example/again": {title: "Again", pages: map[float64]int{1: 1}},
	})
	var buf bytes.Buffer

	code := runLibrary(&buf, f, libraryTestBase(), library.Options{}, open)

	text := buf.String()
	if code != 1 {
		t.Errorf("exit code %d, want 1\n%s", code, text)
	}
	for _, want := range []string{
		"[1/7] https://a.example/one",
		"- One: 2 saved, 0 already there, 0 failed",
		"- https://nowhere.example/two: failed: site not recognised",
		`- https://c.example/three: failed: format "nope"`,
		`- https://e.example/typo: failed: line 9: unknown key "formt"`,
		"- https://f.example/again: failed: skip-existing: false",
		"- the entry at line 12: failed: line 12: an entry has no url",
		"- Four: 1 saved, 0 already there, 0 failed",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
	for _, dir := range []string{"One", "Four"} {
		if entries, _ := os.ReadDir(filepath.Join(out, dir)); len(entries) == 0 {
			t.Errorf("nothing saved in %s", dir)
		}
	}
}

// the first run saves everything into the series' folder; the second
// downloads nothing new and exits 0, and neither changes the file
func TestRunLibraryTwice(t *testing.T) {
	noColor(t)
	f, out := libraryFile(t, `# my library
defaults:
  output-dir: OUT
series:
  # Russian
  - url: https://a.example/one
    language: ru
`)
	data, _ := os.ReadFile(f.Path)
	open := libraryOpener(t, map[string]*librarySite{
		"https://a.example/one": {title: "Мы", pages: map[float64]int{1: 1, 2: 2}},
	})
	var buf bytes.Buffer
	if code := runLibrary(&buf, f, libraryTestBase(), library.Options{}, open); code != 0 {
		t.Fatalf("first run exit %d:\n%s", code, buf.String())
	}
	if entries, _ := os.ReadDir(filepath.Join(out, "Мы")); len(entries) != 2 {
		t.Errorf("%d files in the series' folder, want 2:\n%s", len(entries), buf.String())
	}

	buf.Reset()
	if code := runLibrary(&buf, f, libraryTestBase(), library.Options{}, open); code != 0 {
		t.Fatalf("second run exit %d:\n%s", code, buf.String())
	}
	if !strings.Contains(buf.String(), "- Мы: 0 saved, 2 already there, 0 failed") {
		t.Errorf("second run:\n%s", buf.String())
	}
	again, _ := os.ReadFile(f.Path)
	if !bytes.Equal(again, data) {
		t.Errorf("a run changed the file:\n%s", again)
	}
}

// a chapter that fails makes the exit code 1, and its series' line says so
func TestRunLibraryChapterFailure(t *testing.T) {
	noColor(t)
	f, _ := libraryFile(t, "defaults:\n  output-dir: OUT\nseries:\n  - url: https://a.example/one\n")
	open := libraryOpener(t, map[string]*librarySite{
		"https://a.example/one": {title: "One", pages: map[float64]int{1: 1, 2: 1}, failed: map[float64]bool{2: true}},
	})
	var buf bytes.Buffer
	if code := runLibrary(&buf, f, libraryTestBase(), library.Options{}, open); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(buf.String(), "- One: 1 saved, 0 already there, 1 failed") {
		t.Errorf("output:\n%s", buf.String())
	}
}

// an entry wins over the command line, which wins over defaults
func TestLibrarySettingsPrecedence(t *testing.T) {
	f, _ := libraryFile(t, `defaults:
  output-dir: OUT
  format: pdf
  language: en
series:
  - url: https://a.example/one
    language: ca
  - url: https://a.example/two
`)
	over := library.Options{"format": {Text: "epub"}, "language": {Text: "es"}}
	one, _, err := librarySettings(f, libraryBase(), over, f.Series[0])
	if err != nil || one.Format != "epub" || one.Language != "ca" || !one.SeriesFolder || !one.SkipExisting {
		t.Errorf("first entry = %+v, %v", one, err)
	}
	two, _, err := librarySettings(f, libraryBase(), over, f.Series[1])
	if err != nil || two.Language != "es" {
		t.Errorf("second entry = %+v, %v", two, err)
	}
	if base := libraryBase(); base.Format != "cbz" || base.OutputDir != "./" || base.JPEGQuality != grabber.JPEGQualityDefault {
		t.Errorf("base = %+v, want the flags' defaults", base)
	}
}

// --list prints each entry's settings and where each came from
func TestListLibrary(t *testing.T) {
	noColor(t)
	f, _ := libraryFile(t, `defaults:
  format: pdf
series:
  - url: https://a.example/one
    language: ca
  - url: https://a.example/two
    series-folder: false
  - url: https://a.example/three
    format: nope
`)
	var buf bytes.Buffer
	code := listLibrary(&buf, f, library.Options{"language": {Text: "es"}})
	text := buf.String()
	if code != 1 {
		t.Errorf("exit %d, want 1 for the bad format", code)
	}
	for _, want := range []string{
		"1. https://a.example/one (line 4)",
		"   format: pdf (defaults)",
		"   language: ca (entry)",
		"   series-folder: true (library)",
		"   output-dir: ./ (-o)",
		"2. https://a.example/two",
		"   language: es (command line)",
		"   series-folder: false (entry)",
		`   error: format "nope"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("--list lacks %q:\n%s", want, text)
		}
	}
}

// the library command takes the download command's flags that series.yaml takes
func TestLibraryCommandFlags(t *testing.T) {
	addLibraryFlags()
	for _, k := range library.Keys() {
		if k == "output-dir" {
			continue
		}
		if libraryCmd.Flags().Lookup(k) == nil {
			t.Errorf("library has no --%s", k)
		}
	}
	if libraryCmd.Flags().Lookup("list") == nil || libraryCmd.Flags().Lookup("version") != nil {
		t.Error("library's own flags are wrong")
	}
}
