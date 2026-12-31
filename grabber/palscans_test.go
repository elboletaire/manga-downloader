// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/notice"
)

// palScansFixture reads a trimmed page of the platform from testdata/linked/palscans
func palScansFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", "linked", "palscans", name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// palScansSeriesHTML wraps a chapter list the way a series page's RSC push
// carries it, followed by the language props, such as `"language":"en"`
func palScansSeriesHTML(t *testing.T, chapters, props string) string {
	t.Helper()
	push, err := json.Marshal(`1a:["$","$L62",null,{"entitled":true,"chapters":` + chapters + `}]` + "\n" + `1b:{` + props + `}`)
	if err != nil {
		t.Fatal(err)
	}
	return `<html><body><h1 class="font-display">One Piece</h1><script>self.__next_f.push([1,` + string(push) + `])</script></body></html>`
}

// palScansLanguageHandler serves the series page of each language from its fixture
func palScansLanguageHandler(t *testing.T) http.HandlerFunc {
	t.Helper()
	files := map[string]string{"": "series.html", "de": "series_de.html", "pt-BR": "series_pt-BR.html"}
	return func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(palScansFixture(t, files[r.URL.Query().Get("lang")]))
	}
}

// TestPalScansByMarkupAcceptsSeriesAndChapter checks a series and a chapter
// page are identified by their payload from one GET each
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
// other sites' pages don't carry the payload keys of the platform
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

// TestParsePalScansSeriesPage checks the chapter list, decimal numbers
// included, and the languages a series page lists; a page without the payload errors
func TestParsePalScansSeriesPage(t *testing.T) {
	page, err := parsePalScansSeriesPage(string(palScansFixture(t, "series.html")))
	if err != nil {
		t.Fatalf("parsePalScansSeriesPage() error = %v", err)
	}
	if len(page.Chapters) != 4 {
		t.Fatalf("parsePalScansSeriesPage() got %d chapters, want 4", len(page.Chapters))
	}
	if c := page.Chapters[0]; c.Number != 1203 || c.Title != "The Footsteps of a Hero" || c.PageCount != 10 {
		t.Errorf("chapters[0] = %+v, unexpected", c)
	}
	if page.Chapters[2].Number != 1198.1 {
		t.Errorf("chapters[2].Number = %v, want 1198.1", page.Chapters[2].Number)
	}
	if want := []string{"en", "de", "pt-BR"}; !reflect.DeepEqual(page.Languages, want) {
		t.Errorf("Languages = %v, want %v", page.Languages, want)
	}

	if page.Language != "en" {
		t.Errorf("Language = %q, want en", page.Language)
	}

	for name, props := range map[string]string{
		"no language list":       `"language":"de"`,
		"a list of codes":        `"languages":["en","de"],"language":"de"`,
		"objects of other keys":  `"language":"de","languages":[{"code":"en"}]`,
		"a list read in part":    `"language":"de","languages":[{"language":"en"},{"code":"de"}]`,
		"the list comes earlier": `"languages":[{"language":"en"},{"code":"de"}],"language":"de"`,
	} {
		other, err := parsePalScansSeriesPage(palScansSeriesHTML(t, `[]`, props))
		if err != nil {
			t.Fatalf("%s: parsePalScansSeriesPage() error = %v", name, err)
		}
		if other.Language != "de" || other.Languages != nil {
			t.Errorf("%s: Language %q Languages %v, want de and none", name, other.Language, other.Languages)
		}
	}

	if _, err := parsePalScansSeriesPage(palScansSeriesHTML(t, `[]`, `"a":1`)); err == nil {
		t.Error("parsePalScansSeriesPage() with no language should error")
	}

	if _, err := parsePalScansSeriesPage("no payload here"); err == nil {
		t.Error("parsePalScansSeriesPage() with no __next_f payload should error")
	}
}

// TestPalScansGroups checks a release's groups are read from the site's
// {"name"} objects, and any other shape reads as no groups
func TestPalScansGroups(t *testing.T) {
	cases := []struct {
		name, json string
		want       []string
	}{
		{"objects", `[{"name":"Team A"},{"name":"Team B"}]`, []string{"Team A", "Team B"}},
		{"empty", `[]`, nil},
		{"strings", `["Team A"]`, nil},
		{"object with a number name", `[{"name":5}]`, nil},
		{"not a list", `{"name":"Team A"}`, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got struct {
				Groups palScansGroups `json:"groups"`
			}
			if err := json.Unmarshal([]byte(`{"groups":`+c.json+`}`), &got); err != nil {
				t.Fatalf("Unmarshal() error = %v, a bad group shape must not fail it", err)
			}
			if !reflect.DeepEqual([]string(got.Groups), c.want) {
				t.Errorf("groups = %v, want %v", got.Groups, c.want)
			}
		})
	}
}

// TestPalScansLocked checks canRead decides, a premium lock counts, and an
// early-access window which has ended leaves the chapter free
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
		{"premium lock", palScansChapter{CanRead: false}, true},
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

// TestPalScansFetchChaptersListing checks a listing in English: decimal IDs,
// locked chapters, groups from their objects, titles and labels, from a
// series link and from a pasted chapter link, which loads its series
func TestPalScansFetchChaptersListing(t *testing.T) {
	const chapters = `[` +
		`{"number":1203,"title":"The Footsteps of a Hero","groups":[{"name":"Team A"},{"name":"Team B"}],"canRead":true,"earlyAccessUntil":null,"pageCount":10},` +
		`{"number":1200,"title":null,"groups":["Team A"],"canRead":false,"earlyAccessUntil":"2099-01-01T00:00:00Z","pageCount":3},` +
		`{"number":1199,"title":"Early over","groups":[],"canRead":false,"earlyAccessUntil":"2020-01-01T00:00:00Z","pageCount":3},` +
		`{"number":1198.1,"title":"A side story","groups":[],"canRead":false,"earlyAccessUntil":null,"pageCount":5}` +
		`]`
	page := palScansSeriesHTML(t, chapters, `"language":"en","languages":[{"language":"en"}]`)
	srv, _ := newCountingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(page))
	})

	for _, link := range []string{"/series/one-piece", "/series/one-piece/chapter-1203"} {
		t.Run(link, func(t *testing.T) {
			p := NewPalScans(&Grabber{URL: srv.URL + link, Settings: &Settings{}})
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
			if first.Group != "Team A, Team B" || !reflect.DeepEqual(first.Groups, []string{"Team A", "Team B"}) {
				t.Errorf("chapter 1203 groups = %q %v, want Team A and Team B", first.Group, first.Groups)
			}
			if first.Locked || first.Language != "en" {
				t.Errorf("chapter 1203 Locked=%v Language=%q, want readable English", first.Locked, first.Language)
			}
			if first.Label.Style != LabelNumbered {
				t.Errorf("chapter 1203 label = %+v, want numbered", first.Label)
			}

			wrongShape := listed[1].(*PalScansChapter)
			if !wrongShape.Locked || wrongShape.Title != "" || wrongShape.Group != "" {
				t.Errorf("chapter 1200 = %+v, want locked, untitled and without groups", wrongShape.Chapter)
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

// TestPalScansFetchChaptersLanguages checks which languages are listed, each
// chapter with its language's URL and ID, for the settings and the pasted link
func TestPalScansFetchChaptersLanguages(t *testing.T) {
	srv, _ := newCountingServer(t, palScansLanguageHandler(t))

	cases := []struct {
		name, setting, link string
		want                map[string]int
	}{
		{"default", "", "", map[string]int{"en": 4}},
		{"default with a German link", "", "/chapter-1203?lang=de", map[string]int{"de": 2}},
		{"default with a miscased series link", "", "?lang=PT-br", map[string]int{"pt-BR": 1}},
		{"default with a link to a language it lacks", "", "/chapter-1203?lang=es", map[string]int{"en": 4}},
		{"all", "all", "/chapter-1203?lang=de", map[string]int{"en": 4, "de": 2, "pt-BR": 1}},
		{"explicit against the link", "en", "/chapter-1203?lang=de", map[string]int{"en": 4}},
		{"explicit", "de", "", map[string]int{"de": 2}},
		{"miscased", "DE", "", map[string]int{"de": 2}},
		{"miscased region", "pt-br", "", map[string]int{"pt-BR": 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			link := srv.URL + "/series/one-piece" + c.link
			p := NewPalScans(&Grabber{URL: link, Settings: &Settings{Language: c.setting}, link: link})
			listed, errs := p.FetchChapters()
			if len(errs) > 0 {
				t.Fatalf("FetchChapters() errors = %v", errs)
			}
			got := map[string]int{}
			for _, f := range listed {
				chapter := f.(*PalScansChapter)
				got[chapter.Language]++
				query := ""
				if chapter.Language != "en" {
					query = "?lang=" + chapter.Language
				}
				id := "/series/one-piece/chapter-" + formatChapterNumber(chapter.Number) + query
				if chapter.ID != id || chapter.URL != srv.URL+id {
					t.Errorf("%s chapter ID %q URL %q, want %q", chapter.Language, chapter.ID, chapter.URL, id)
				}
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("listed = %v, want %v", got, c.want)
			}
			if got, want := p.LanguageOptions().Values, []string{"en", "de", "pt-BR"}; !reflect.DeepEqual(got, want) {
				t.Errorf("LanguageOptions() = %v, want %v", got, want)
			}
		})
	}
}

// TestPalScansFetchChaptersUnknownLanguage checks a language the series lacks is
// refused, rather than listing the English chapters the site answers it with
func TestPalScansFetchChaptersUnknownLanguage(t *testing.T) {
	srv, _ := newCountingServer(t, palScansLanguageHandler(t))

	p := NewPalScans(&Grabber{URL: srv.URL + "/series/one-piece", Settings: &Settings{Language: "es"}})
	listed, errs := p.FetchChapters()
	var unavailable *UnavailableFilterError
	if len(listed) != 0 || len(errs) != 1 || !errors.As(errs[0], &unavailable) {
		t.Fatalf("FetchChapters() = %d chapters, errors %v, want an UnavailableFilterError", len(listed), errs)
	}
	want := UnavailableFilterError{Filter: "language", Value: "es", Available: []string{"en", "de", "pt-BR"}}
	if !reflect.DeepEqual(*unavailable, want) {
		t.Errorf("error = %+v, want %+v", *unavailable, want)
	}
}

// TestPalScansWithoutEnglish checks a series with no English lists its page's
// own language, which a link with no lang names
func TestPalScansWithoutEnglish(t *testing.T) {
	page := palScansSeriesHTML(t, `[{"number":1,"canRead":true}]`, `"language":"de","languages":[{"language":"de"},{"language":"pt-BR"}]`)
	srv, _ := newCountingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(page))
	})

	link := srv.URL + "/series/x/chapter-1"
	p := NewPalScans(&Grabber{URL: link, Settings: &Settings{}, link: link})
	listed, errs := p.FetchChapters()
	if len(errs) > 0 || len(listed) != 1 {
		t.Fatalf("FetchChapters() = %d chapters, errors %v, want 1", len(listed), errs)
	}
	id := "/series/x/chapter-1?lang=de"
	if got := listed[0].(*PalScansChapter); got.Language != "de" || got.ID != id {
		t.Errorf("chapter = %+v, want German %q", got.Chapter, id)
	}
	if got := p.LinkedID(); got != id {
		t.Errorf("LinkedID() = %q, want %q", got, id)
	}
}

// TestPalScansWithoutLanguageList checks a page listing no languages gives its
// own one, with a warning, and refuses any other
func TestPalScansWithoutLanguageList(t *testing.T) {
	page := palScansSeriesHTML(t, `[{"number":1,"canRead":true}]`, `"language":"en","languages":["en","de"]`)
	srv, _ := newCountingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(page))
	})

	for _, setting := range []string{"", "all", "de"} {
		t.Run(setting, func(t *testing.T) {
			var warnings []string
			notice.SetHandler(func(_ notice.Level, message string) {
				warnings = append(warnings, message)
			})
			t.Cleanup(func() { notice.SetHandler(nil) })

			p := NewPalScans(&Grabber{URL: srv.URL + "/series/x", Settings: &Settings{Language: setting}})
			listed, errs := p.FetchChapters()
			if setting == "de" {
				var unavailable *UnavailableFilterError
				if len(errs) != 1 || !errors.As(errs[0], &unavailable) {
					t.Errorf("errors = %v, want an UnavailableFilterError", errs)
				}
			} else if len(errs) > 0 || len(listed) != 1 || listed[0].(*PalScansChapter).Language != "en" {
				t.Errorf("FetchChapters() = %d chapters, errors %v, want the English one", len(listed), errs)
			}
			if len(warnings) != 1 || !strings.Contains(warnings[0], "doesn't list its languages") {
				t.Errorf("warnings = %q, want one about the language list", warnings)
			}
		})
	}
}

// TestPalScansFetchChapterPages checks the pages come in the reader's order
// without the credit card, and a page count short of the listing fails
func TestPalScansFetchChapterPages(t *testing.T) {
	cases := []struct {
		name, file, path string
		pages            []string
	}{
		{
			"english", "chapter.html", "/series/one-piece/chapter-1194",
			[]string{
				"https://img.palscans.org/pages/4/6/0000-3906154881c9.1080.webp",
				"https://img.palscans.org/pages/4/6/0010-d75d411eafc8.1080.webp",
				"https://img.palscans.org/pages/4/6/0120-f1430b59b22c.1080.webp",
			},
		},
		{
			"german", "chapter_de.html", "/series/one-piece/chapter-1203",
			[]string{
				"https://img.palscans.org/pages/4/324/0000-486135935b17.1440.webp",
				"https://img.palscans.org/pages/4/324/0010-96e1e648c5c6.1440.webp",
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, _ := newCountingServer(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(palScansFixture(t, c.file))
			})
			lang := "en"
			query := ""
			if c.name == "german" {
				lang, query = "de", "?lang=de"
			}
			listed := func(pageCount int) *PalScansChapter {
				return &PalScansChapter{
					Chapter: Chapter{
						Number:   1,
						Title:    "Title",
						ID:       c.path + query,
						Label:    Label{Style: LabelNumbered},
						Language: lang,
					},
					URL:       srv.URL + c.path + query,
					PageCount: pageCount,
				}
			}

			chapter, err := NewPalScans(&Grabber{URL: srv.URL}).FetchChapter(listed(len(c.pages)))
			if err != nil {
				t.Fatalf("FetchChapter() error = %v", err)
			}
			if len(chapter.Pages) != len(c.pages) || chapter.PagesCount != int64(len(c.pages)) {
				t.Fatalf("FetchChapter() got %d pages, want %d", len(chapter.Pages), len(c.pages))
			}
			for i, want := range c.pages {
				if chapter.Pages[i].URL != want || chapter.Pages[i].Number != int64(i+1) {
					t.Errorf("page %d = %d %q, want %d %q", i, chapter.Pages[i].Number, chapter.Pages[i].URL, i+1, want)
				}
			}
			if chapter.Language != lang || chapter.ID != c.path+query {
				t.Errorf("FetchChapter() Language %q ID %q, want %q %q", chapter.Language, chapter.ID, lang, c.path+query)
			}

			_, err = NewPalScans(&Grabber{URL: srv.URL}).FetchChapter(listed(len(c.pages) + 1))
			if err == nil || !strings.Contains(err.Error(), "the listing says") {
				t.Errorf("FetchChapter() with one page missing error = %v, want a short-chapter error", err)
			}
		})
	}
}

// TestPalScansResolveSeriesURL checks a chapter URL resolves to its series,
// whatever language it's in, and a series URL is left alone
func TestPalScansResolveSeriesURL(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"https://palscans.org/series/one-piece", "https://palscans.org/series/one-piece"},
		{"https://palscans.org/series/one-piece/", "https://palscans.org/series/one-piece/"},
		{"https://palscans.org/series/one-piece/chapter-1194", "https://palscans.org/series/one-piece"},
		{"https://palscans.org/series/one-piece/chapter-1198.1/", "https://palscans.org/series/one-piece"},
		{"https://palscans.org/series/one-piece/chapter-1194?x=1#p", "https://palscans.org/series/one-piece"},
		{"https://palscans.org/series/one-piece/chapter-1203?lang=de", "https://palscans.org/series/one-piece"},
	}
	for _, c := range cases {
		p := NewPalScans(&Grabber{URL: c.in})
		p.resolveSeriesURL()
		if p.URL != c.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", c.in, p.URL, c.want)
		}
	}
}

// TestPalScansLinkRoundTrip lands pasted chapter links on their listed chapter.
// A trailing slash, query or fragment doesn't stop a match, a link keeps its
// language, and a language that isn't listed names nothing, never another's chapter.
func TestPalScansLinkRoundTrip(t *testing.T) {
	const (
		series = "https://palscans.org/series/one-piece"
		reader = "https://palscans.org/series/one-piece/chapter-"
		id     = "/series/one-piece/chapter-"
	)
	fixtures := map[string]string{
		series:                     "palscans/series.html",
		series + "?lang=de":        "palscans/series_de.html",
		series + "?lang=pt-BR":     "palscans/series_pt-BR.html",
		reader + "1203":            "palscans/chapter.html",
		reader + "1203/":           "palscans/chapter.html",
		reader + "1203?lang=de":    "palscans/chapter_de.html",
		reader + "1203?lang=DE":    "palscans/chapter_de.html",
		reader + "1203?lang=es":    "palscans/chapter.html",
		reader + "1199?lang=pt-BR": "palscans/chapter.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewPalScans(g) }, fixtures, []linkCase{
		{link: reader + "1203", wantID: id + "1203"},
		{link: reader + "1203/", wantID: id + "1203"},
		{link: reader + "1203?lang=de", wantID: id + "1203?lang=de"},
		{link: reader + "1203?lang=DE", wantID: id + "1203?lang=de"},
		{link: reader + "1203/?lang=de#p", wantID: id + "1203?lang=de"},
		{link: reader + "1199?lang=pt-BR", wantID: id + "1199?lang=pt-BR"},
		{link: reader + "1203?lang=es", wantID: ""},
		{link: reader + "1203?lang=de", wantID: "", settings: &Settings{Language: "en"}},
		{link: reader + "1203", wantID: "", settings: &Settings{Language: "de"}},
		{link: reader + "1203", wantID: id + "1203", settings: &Settings{Language: "all"}},
		{link: reader + "1203?lang=de", wantID: id + "1203?lang=de", settings: &Settings{Language: "all"}},
		{link: series, wantID: ""},
	})
}
