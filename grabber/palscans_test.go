// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// palScansSeriesPage wraps a chapter list the way the series page's RSC push
// carries it, so FetchChapters can read a series built in the test
func palScansSeriesPage(t *testing.T, chapters string) string {
	t.Helper()
	push, err := json.Marshal(`1a:["$","$L62",null,{"entitled":true,"chapters":` + chapters + `}]`)
	if err != nil {
		t.Fatal(err)
	}
	return `<html><body><h1 class="font-display">One Piece</h1><script>self.__next_f.push([1,` + string(push) + `])</script></body></html>`
}

// TestPalScansByMarkupAcceptsSeriesAndChapter checks a series and a chapter
// page are identified by their markup from one GET each
func TestPalScansByMarkupAcceptsSeriesAndChapter(t *testing.T) {
	cases := []struct {
		file, path string
	}{
		{"palscans_series.html", "/series/one-piece"},
		{"palscans_chapter.html", "/series/one-piece/chapter-1194"},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			srv, counter := newCountingServer(t, fixtureHandler(t, c.file))

			site, _ := NewSite(srv.URL+c.path, &Settings{})
			if _, ok := site.(*PalScans); !ok {
				t.Fatalf("IdentifySite() = %T, want *PalScans", site)
			}
			if got := counter.count(c.path); got != 1 {
				t.Errorf("page requests = %d, want 1", got)
			}
		})
	}
}

// TestPalScansByMarkupRejectsOtherPages checks other Next.js platforms and
// other sites' pages don't carry the platform's markup
func TestPalScansByMarkupRejectsOtherPages(t *testing.T) {
	cases := []struct {
		name, file string
	}{
		{"witchtoons series", "rsc_series.html"},
		{"witchtoons chapter", "rsc_chapter.html"},
		{"madara series", "madara_series.html"},
		{"themesia series", "themesia_series.html"},
		{"unrelated page", "unrelated_page.html"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, _ := newCountingServer(t, fixtureHandler(t, c.file))

			p := NewPalScans(&Grabber{URL: srv.URL + "/series/some-series"})
			got, err := p.Test()
			if err != nil {
				t.Fatalf("Test() error = %v", err)
			}
			if got {
				t.Error("Test() = true, want false")
			}
		})
	}
}

// TestParsePalScansChapters checks the series page's chapter list, decimal
// numbers included, and the error on a page without the payload
func TestParsePalScansChapters(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(identifyFixtureDir, "palscans_series.html"))
	if err != nil {
		t.Fatal(err)
	}

	chapters, err := parsePalScansChapters(string(body))
	if err != nil {
		t.Fatalf("parsePalScansChapters() error = %v", err)
	}
	if len(chapters) != 4 {
		t.Fatalf("parsePalScansChapters() got %d chapters, want 4", len(chapters))
	}
	if chapters[0].Number != 1203 || chapters[0].Title != "The Footsteps of a Hero" || chapters[0].PageCount != 10 {
		t.Errorf("parsePalScansChapters() chapters[0] = %+v, unexpected", chapters[0])
	}
	if chapters[2].Number != 1198.1 {
		t.Errorf("parsePalScansChapters() chapters[2].Number = %v, want 1198.1", chapters[2].Number)
	}
	if !chapters[0].CanRead || chapters[0].EarlyAccessUntil != nil {
		t.Errorf("parsePalScansChapters() chapters[0] = %+v, want readable without early access", chapters[0])
	}

	if _, err := parsePalScansChapters("no payload here"); err == nil {
		t.Error("parsePalScansChapters() with no __next_f payload should error")
	}
}

// TestPalScansLocked checks canRead decides, except that an early-access
// window which has ended leaves the chapter free
func TestPalScansLocked(t *testing.T) {
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	future := now.Add(24 * time.Hour)
	past := now.Add(-24 * time.Hour)

	cases := []struct {
		name string
		c    palScansChapter
		want bool
	}{
		{"readable", palScansChapter{CanRead: true}, false},
		{"readable early access", palScansChapter{CanRead: true, EarlyAccessUntil: &future}, false},
		{"paid", palScansChapter{CanRead: false}, true},
		{"early access running", palScansChapter{CanRead: false, EarlyAccessUntil: &future}, true},
		{"early access over", palScansChapter{CanRead: false, EarlyAccessUntil: &past}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := palScansLocked(c.c, now); got != c.want {
				t.Errorf("palScansLocked() = %v, want %v", got, c.want)
			}
		})
	}
}

// TestPalScansFetchChaptersListing checks a series' listing: IDs of decimal
// numbers, locked chapters, groups, titles and labels, from a pasted chapter
// link too, which loads its series
func TestPalScansFetchChaptersListing(t *testing.T) {
	const chapters = `[` +
		`{"number":1203,"title":"The Footsteps of a Hero","groups":["Team A"],"canRead":true,"earlyAccessUntil":null,"pageCount":10},` +
		`{"number":1200,"title":null,"groups":[],"canRead":false,"earlyAccessUntil":"2099-01-01T00:00:00Z","pageCount":3},` +
		`{"number":1199,"title":"Early over","groups":[],"canRead":false,"earlyAccessUntil":"2020-01-01T00:00:00Z","pageCount":3},` +
		`{"number":1198.1,"title":"A side story","groups":[],"canRead":false,"earlyAccessUntil":null,"pageCount":5}` +
		`]`
	page := palScansSeriesPage(t, chapters)
	srv, _ := newCountingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(page))
	})

	for _, link := range []string{"/series/one-piece", "/series/one-piece/chapter-1203"} {
		t.Run(link, func(t *testing.T) {
			p := NewPalScans(&Grabber{URL: srv.URL + link})
			listed, errs := p.FetchChapters()
			if len(errs) > 0 {
				t.Fatalf("FetchChapters() errors = %v", errs)
			}
			if len(listed) != 4 {
				t.Fatalf("FetchChapters() got %d chapters, want 4", len(listed))
			}

			first := listed[0].(*PalScansChapter)
			if first.ID != "/series/one-piece/chapter-1203" || first.Title != "The Footsteps of a Hero" {
				t.Errorf("chapter 1203 = %+v, unexpected", first.Chapter)
			}
			if first.Group != "Team A" || len(first.Groups) != 1 || first.Groups[0] != "Team A" {
				t.Errorf("chapter 1203 groups = %q %v, want Team A", first.Group, first.Groups)
			}
			if first.Locked || first.Language != "en" {
				t.Errorf("chapter 1203 Locked=%v Language=%q, want readable English", first.Locked, first.Language)
			}
			if first.Label.Style != LabelNumbered {
				t.Errorf("chapter 1203 label = %+v, want numbered", first.Label)
			}

			paid := listed[1].(*PalScansChapter)
			if !paid.Locked || paid.Title != "" || paid.Label.Style != LabelNumbered {
				t.Errorf("chapter 1200 = %+v, want locked with no title", paid.Chapter)
			}
			if listed[2].(*PalScansChapter).Locked {
				t.Error("chapter 1199 is locked, want its ended early access free")
			}

			decimal := listed[3].(*PalScansChapter)
			if decimal.Number != 1198.1 || decimal.ID != "/series/one-piece/chapter-1198.1" || !decimal.Locked {
				t.Errorf("chapter 1198.1 = %+v, want the decimal reader path, locked", decimal.Chapter)
			}
			if decimal.URL != srv.URL+"/series/one-piece/chapter-1198.1" || decimal.PageCount != 5 {
				t.Errorf("chapter 1198.1 URL = %q pages = %d, unexpected", decimal.URL, decimal.PageCount)
			}
		})
	}
}

// TestPalScansFetchChapterPages checks the pages come in the reader's order,
// the relative credit card resolved on the site, and a short page list fails
func TestPalScansFetchChapterPages(t *testing.T) {
	srv, _ := newCountingServer(t, fixtureHandler(t, "palscans_chapter.html"))
	reader := srv.URL + "/series/one-piece/chapter-1194"
	listed := func(pageCount int) *PalScansChapter {
		return &PalScansChapter{
			Chapter: Chapter{
				Number: 1194,
				Title:  "All Things Change",
				ID:     "/series/one-piece/chapter-1194",
				Label:  Label{Style: LabelNumbered},
			},
			URL:       reader,
			PageCount: pageCount,
		}
	}

	chapter, err := NewPalScans(&Grabber{URL: srv.URL}).FetchChapter(listed(4))
	if err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}
	if len(chapter.Pages) != 4 || chapter.PagesCount != 4 {
		t.Fatalf("FetchChapter() got %d pages, want 4", len(chapter.Pages))
	}
	wantURLs := []string{
		"https://img.palscans.org/pages/4/6/0000-3906154881c9.1080.webp",
		srv.URL + "/credit/6.webp",
		"https://img.palscans.org/pages/4/6/0010-d75d411eafc8.1080.webp",
		"https://img.palscans.org/pages/4/6/0120-f1430b59b22c.1080.webp",
	}
	for i, want := range wantURLs {
		if chapter.Pages[i].URL != want || chapter.Pages[i].Number != int64(i+1) {
			t.Errorf("page %d = %d %q, want %d %q", i, chapter.Pages[i].Number, chapter.Pages[i].URL, i+1, want)
		}
	}
	if chapter.ID != "/series/one-piece/chapter-1194" || chapter.Title != "All Things Change" {
		t.Errorf("FetchChapter() kept ID %q and title %q, want the listed ones", chapter.ID, chapter.Title)
	}

	if _, err := NewPalScans(&Grabber{URL: srv.URL}).FetchChapter(listed(5)); err == nil || !strings.Contains(err.Error(), "has 4 pages") {
		t.Errorf("FetchChapter() with 4 of 5 listed pages error = %v, want a short-chapter error", err)
	}
}

// TestPalScansResolveSeriesURL checks a chapter URL resolves to its series and
// a series URL is left alone
func TestPalScansResolveSeriesURL(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"https://palscans.org/series/one-piece", "https://palscans.org/series/one-piece"},
		{"https://palscans.org/series/one-piece/", "https://palscans.org/series/one-piece/"},
		{"https://palscans.org/series/one-piece/chapter-1194", "https://palscans.org/series/one-piece"},
		{"https://palscans.org/series/one-piece/chapter-1198.1/", "https://palscans.org/series/one-piece"},
		{"https://palscans.org/series/one-piece/chapter-1194?x=1#p", "https://palscans.org/series/one-piece"},
	}
	for _, c := range cases {
		p := NewPalScans(&Grabber{URL: c.in})
		p.resolveSeriesURL()
		if p.URL != c.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", c.in, p.URL, c.want)
		}
	}
}

// TestPalScansLinkRoundTrip lands pasted chapter links on their listed chapter,
// whose ID is its reader path: a trailing slash, query or fragment doesn't stop it
func TestPalScansLinkRoundTrip(t *testing.T) {
	const (
		series = "https://palscans.org/series/one-piece"
		reader = "https://palscans.org/series/one-piece/chapter-"
		id     = "/series/one-piece/chapter-"
	)
	fixtures := map[string]string{
		series:             "palscans/series.html",
		reader + "1194":    "palscans/chapter.html",
		reader + "1198.1":  "palscans/chapter.html",
		reader + "1198.1/": "palscans/chapter.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewPalScans(g) }, fixtures, []linkCase{
		{link: reader + "1194", wantID: id + "1194"},
		{link: reader + "1198.1", wantID: id + "1198.1"},
		{link: reader + "1198.1/", wantID: id + "1198.1"},
		{link: reader + "1198.1?x=1#p", wantID: id + "1198.1"},
		{link: series, wantID: ""},
	})
}
