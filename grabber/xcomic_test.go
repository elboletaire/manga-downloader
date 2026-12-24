// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	"fmt"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	mhttp "github.com/elboletaire/manga-downloader/http"
)

func TestXcomicTest(t *testing.T) {
	base, hits := newFixtureServer(t, "https://xcomic.me", map[string]string{
		"/source/m7jej8":   "xcomic_series.html",
		"/source/x":        "xcomic_foreign.html",
		"/chapter/blrd367": "xcomic_chapter.html",
		"/title/mgo5j":     "xcomic_title.html",
	})

	cases := []struct {
		path string
		want bool
	}{
		{"/source/m7jej8", true},
		{"/source/m7jej8?page=2", true},
		{"/chapter/blrd367", true},
		// a title page is XcomicTitle's, so it's declined without being fetched
		{"/title/mgo5j", false},
		// a page without the site's Qwik state is not xcomic, whatever its path
		{"/source/x", false},
		// outside the source and chapter paths the page is never fetched
		{"/", false},
		{"/about", false},
	}

	for _, c := range cases {
		got, err := NewXcomic(&Grabber{URL: base + c.path}).Test()
		if err != nil {
			t.Fatalf("Test(%s): %v", c.path, err)
		}
		if got != c.want {
			t.Errorf("Test(%s) = %v, want %v", c.path, got, c.want)
		}
	}

	for _, path := range []string{"/", "/about", "/title/mgo5j"} {
		if n := hits.count(path); n != 0 {
			t.Errorf("%s was fetched %d times", path, n)
		}
	}
}

func TestXcomicResolveSeriesURL(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"https://xcomic.me/source/m7jej8?page=2", "https://xcomic.me/source/m7jej8"},
		{"https://xcomic.me/source/m7jej8/", "https://xcomic.me/source/m7jej8"},
	}
	for _, c := range cases {
		x := NewXcomic(&Grabber{URL: c.input})
		if err := x.resolveSeriesURL(); err != nil {
			t.Fatalf("resolveSeriesURL(%q): %v", c.input, err)
		}
		if x.URL != c.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", c.input, x.URL, c.want)
		}
	}

	// a title lists sources in several languages, so no single series is named
	x := NewXcomic(&Grabber{URL: "https://xcomic.me/title/mgo5j"})
	if err := x.resolveSeriesURL(); err == nil {
		t.Error("resolveSeriesURL(title) = nil, want an error")
	}
}

// xcomicTitleFixture reads the title page fixture, of six sources
func xcomicTitleFixture(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile("testdata/identify/xcomic_title.html")
	if err != nil {
		t.Fatal(err)
	}

	return string(body)
}

func TestXcomicTitleTest(t *testing.T) {
	base, hits := newFixtureServer(t, "https://xcomic.me", map[string]string{
		"/title/doelw":     "xcomic_title.html",
		"/source/m7jej8":   "xcomic_series.html",
		"/chapter/blrd367": "xcomic_chapter.html",
	})

	cases := []struct {
		path string
		want bool
	}{
		{"/title/doelw", true},
		// only a title path is read; the others are XcomicTitle's to decline unfetched
		{"/source/m7jej8", false},
		{"/chapter/blrd367", false},
		{"/", false},
	}
	for _, c := range cases {
		got, err := NewXcomicTitle(&Grabber{URL: base + c.path}).Test()
		if err != nil {
			t.Fatalf("Test(%s): %v", c.path, err)
		}
		if got != c.want {
			t.Errorf("Test(%s) = %v, want %v", c.path, got, c.want)
		}
	}

	for _, path := range []string{"/source/m7jej8", "/chapter/blrd367", "/"} {
		if n := hits.count(path); n != 0 {
			t.Errorf("%s was fetched %d times", path, n)
		}
	}
}

func TestXcomicSources(t *testing.T) {
	want := []xcomicSource{
		{token: "aaa111", group: "Alpha Scans", language: "en", rows: 12, numbers: 10},
		{token: "bbb222", group: "Beta Team", language: "en", rows: 30, numbers: 30},
		{token: "ccc333", group: "", language: "en", rows: 31, numbers: 25},
		{token: "ddd444", group: "Alpha Scans", language: "en", rows: 5, numbers: 5},
		{token: "eee555", group: "Gamma", language: "pt-br", rows: 40, numbers: 40},
		{token: "fff666", group: "", language: "id", rows: 2, numbers: 2},
	}
	sources, err := xcomicSources(xcomicTitleFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sources, want) {
		t.Errorf("sources = %+v\nwant %+v", sources, want)
	}

	// the count is read from the heading only, and a page without one fails
	outside := strings.Replace(xcomicTitleFixture(t), "<h2>Sources 6</h2>", "<p>Sources 6</p>", 1)
	if _, err := xcomicSources(outside); err == nil {
		t.Error("a count outside the heading was not an error")
	}
	headless := strings.Replace(xcomicTitleFixture(t), "<h2>Sources 6</h2>", "", 1)
	if _, err := xcomicSources(headless); err == nil {
		t.Error("a page with no source count was not an error")
	}

	// a page that counts another number of sources than its state lists fails
	counted := strings.Replace(xcomicTitleFixture(t), "Sources 6", "Sources 7", 1)
	if _, err := xcomicSources(counted); err == nil {
		t.Error("a page counting 7 sources of 6 listed was not an error")
	}
	for name, body := range map[string]string{
		"no state":     `<h2>Sources 0</h2>`,
		"no sources":   `<script type="qwik/state">[0,"x",0,"y"]</script>`,
		"broken state": `<script type="qwik/state">[0,</script>`,
	} {
		if _, err := xcomicSources(body); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// xcomicTitlePick picks the source of the title fixture under settings, a library
// having kept the source kept under the same scanlator when it's not empty
func xcomicTitlePick(t *testing.T, body string, settings Settings, kept string) (xcomicChoice, error) {
	t.Helper()

	return xcomicPinnedPick(t, body, settings, kept, settings.Scanlator)
}

// xcomicPinnedPick is xcomicTitlePick with the scanlator the source was kept under
func xcomicPinnedPick(t *testing.T, body string, settings Settings, kept, recorded string) (xcomicChoice, error) {
	t.Helper()
	x := NewXcomicTitle(&Grabber{URL: "https://xcomic.me/title/doelw", Settings: &settings})
	x.body = body
	x.KeepSource(kept, recorded)

	return x.pick()
}

func TestXcomicTitlePick(t *testing.T) {
	body := xcomicTitleFixture(t)

	cases := []struct {
		name      string
		settings  Settings
		wantToken string
	}{
		{"default", Settings{}, "bbb222"},
		{"group ignoring case", Settings{Scanlator: "alpha scans"}, "aaa111"},
		{"a #token", Settings{Scanlator: "#ddd444"}, "ddd444"},
		{"an ungrouped #token", Settings{Scanlator: "#ccc333"}, "ccc333"},
		{"all", Settings{Scanlator: "all"}, "bbb222"},
		{"pt_br", Settings{Language: "PT_BR"}, "eee555"},
		{"pt-br", Settings{Language: "pt-br"}, "eee555"},
		{"id", Settings{Language: "id"}, "fff666"},
	}
	for _, c := range cases {
		choice, err := xcomicTitlePick(t, body, c.settings, "")
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if choice.source.token != c.wantToken {
			t.Errorf("%s: picked %q, want %q", c.name, choice.source.token, c.wantToken)
		}
	}

	// a language the title lacks, and a group none of its sources has, are errors
	// naming what the title offers
	misses := []struct {
		name      string
		settings  Settings
		filter    string
		available []string
	}{
		{"unknown language", Settings{Language: "fr"}, "language", []string{"en", "pt-br", "id"}},
		{"unknown group", Settings{Scanlator: "Nobody"}, "scanlator", []string{"#ccc333", "Alpha Scans", "Beta Team"}},
		{"group of another language", Settings{Language: "pt-br", Scanlator: "Beta Team"}, "scanlator", []string{"Gamma"}},
	}
	for _, c := range misses {
		_, err := xcomicTitlePick(t, body, c.settings, "")
		var unavailable *UnavailableFilterError
		if !errors.As(err, &unavailable) {
			t.Errorf("%s: error %v, want an UnavailableFilterError", c.name, err)
			continue
		}
		if unavailable.Filter != c.filter || !slices.Equal(SortedValues(unavailable.Available), SortedValues(c.available)) {
			t.Errorf("%s: %s %v, want %s %v", c.name, unavailable.Filter, unavailable.Available, c.filter, c.available)
		}
	}

	// a title without English takes its longest source in the language of that one
	noEnglish := strings.ReplaceAll(body, `0,"en"`, `0,"de"`)
	choice, err := xcomicTitlePick(t, noEnglish, Settings{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if choice.source.token != "eee555" {
		t.Errorf("without English picked %q, want eee555", choice.source.token)
	}
}

func TestXcomicTitleOptions(t *testing.T) {
	body := xcomicTitleFixture(t)
	options := func(settings Settings) (FilterOptions, FilterOptions) {
		x := NewXcomicTitle(&Grabber{URL: "https://xcomic.me/title/doelw", Settings: &settings})
		x.body = body

		return x.LanguageOptions(), x.ScanlatorOptions()
	}

	languages, scanlators := options(Settings{})
	if !slices.Equal(languages.Values, []string{"en", "pt-br", "id"}) || languages.Current != "en" {
		t.Errorf("languages = %+v, want en, pt-br, id with Current en", languages)
	}
	if !slices.Equal(scanlators.Values, []string{"Alpha Scans", "Beta Team", "#ccc333"}) || scanlators.Current != "Beta Team" {
		t.Errorf("scanlators = %+v, want the English groups with Current Beta Team", scanlators)
	}

	_, scanlators = options(Settings{Scanlator: "#ccc333"})
	if scanlators.Current != "#ccc333" {
		t.Errorf("Current with #ccc333 = %q", scanlators.Current)
	}

	// a scanlator miss still lists the language's values, with no Current
	_, scanlators = options(Settings{Scanlator: "Nobody"})
	if !slices.Equal(scanlators.Values, []string{"Alpha Scans", "Beta Team", "#ccc333"}) || scanlators.Current != "" {
		t.Errorf("scanlators after a miss = %+v", scanlators)
	}
}

// xcomicFixtures answers each request by its full URL, query included, and
// counts the requests per URL. A URL it lacks is a test failure.
type xcomicFixtures struct {
	t      *testing.T
	bodies map[string]string
	hits   map[string]int
}

// RoundTrip answers a request from the fixtures
func (f *xcomicFixtures) RoundTrip(req *nethttp.Request) (*nethttp.Response, error) {
	key := req.URL.String()
	f.hits[key]++
	rec := httptest.NewRecorder()
	if body, ok := f.bodies[key]; ok {
		rec.WriteString(body)
	} else {
		f.t.Errorf("unexpected request %s", key)
		rec.WriteHeader(nethttp.StatusNotFound)
	}
	resp := rec.Result()
	resp.Request = req

	return resp, nil
}

// xcomicTitleFetch runs a title link through Test, FetchTitle and FetchChapters
// against the recorded listing of every source the tests pick, and the title fixture
func xcomicTitleFetch(t *testing.T, settings Settings, kept string) (*XcomicTitle, Filterables, map[string]int) {
	t.Helper()
	const origin = "https://xcomic.me"
	fixtures := &xcomicFixtures{t: t, bodies: map[string]string{
		origin + "/title/doelw": xcomicTitleFixture(t),
	}, hits: map[string]int{}}
	for _, source := range []string{"aaa111", "bbb222", "ccc333"} {
		for page := 1; page <= 3; page++ {
			body, err := os.ReadFile(fmt.Sprintf("testdata/linked/xcomic/source_page%d.html", page))
			if err != nil {
				t.Fatal(err)
			}
			fixtures.bodies[fmt.Sprintf("%s/source/%s?page=%d", origin, source, page)] = string(body)
		}
	}
	chapter, err := os.ReadFile("testdata/identify/xcomic_chapter.html")
	if err != nil {
		t.Fatal(err)
	}
	fixtures.bodies[origin+"/chapter/blrd367"] = string(chapter)
	mhttp.SetRoundTripper(fixtures)
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	x := NewXcomicTitle(&Grabber{URL: origin + "/title/doelw", Settings: &settings})
	x.KeepSource(kept, settings.Scanlator)
	if ok, err := x.Test(); !ok || err != nil {
		t.Fatalf("Test() = %v, %v", ok, err)
	}
	if title, err := x.FetchTitle(); err != nil || title != "Series A Title" {
		t.Fatalf("FetchTitle() = %q, %v", title, err)
	}
	chapters, errs := x.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}

	return x, chapters, fixtures.hits
}

func TestXcomicTitleFetch(t *testing.T) {
	x, chapters, hits := xcomicTitleFetch(t, Settings{}, "")
	if n := hits["https://xcomic.me/title/doelw"]; n != 1 {
		t.Errorf("the title page was requested %d times, want 1", n)
	}
	if x.URL != "https://xcomic.me/title/doelw" {
		t.Errorf("URL moved to %s", x.URL)
	}
	if len(chapters) != 4 {
		t.Fatalf("chapters = %d, want 4", len(chapters))
	}
	for _, c := range chapters {
		if groups := GroupsOf(c); !slices.Equal(groups, []string{"Beta Team"}) {
			t.Errorf("chapter %s groups = %v, want Beta Team", c.(*XcomicChapter).ID, groups)
		}
	}

	// a source with no group is named by its token, and a #token names a named source's group too
	_, chapters, _ = xcomicTitleFetch(t, Settings{Scanlator: "#ccc333"}, "")
	for _, c := range chapters {
		if groups := GroupsOf(c); !slices.Equal(groups, []string{"#ccc333"}) {
			t.Errorf("chapter %s groups = %v, want #ccc333", c.(*XcomicChapter).ID, groups)
		}
	}
	_, chapters, _ = xcomicTitleFetch(t, Settings{Scanlator: "#bbb222"}, "")
	for _, c := range chapters {
		if groups := GroupsOf(c); !slices.Equal(groups, []string{"Beta Team #bbb222"}) {
			t.Errorf("chapter %s groups = %v, want Beta Team #bbb222", c.(*XcomicChapter).ID, groups)
		}
	}
	// a plain group, a default pick and a pin keep the group's name
	_, chapters, _ = xcomicTitleFetch(t, Settings{}, "#ccc333")
	for _, c := range chapters {
		if groups := GroupsOf(c); !slices.Equal(groups, []string{"#ccc333"}) {
			t.Errorf("pinned chapter %s groups = %v, want #ccc333", c.(*XcomicChapter).ID, groups)
		}
	}
}

func TestXcomicTitleFetchChapter(t *testing.T) {
	_, chapters, _ := xcomicTitleFetch(t, Settings{}, "")
	var listed Filterable
	for _, c := range chapters {
		if c.(*XcomicChapter).ID == "blrd367" {
			listed = c
		}
	}
	if listed == nil {
		t.Fatal("blrd367 is not listed")
	}

	x := NewXcomicTitle(&Grabber{URL: "https://xcomic.me/title/doelw", Settings: &Settings{}})
	chapter, err := x.FetchChapter(listed)
	if err != nil {
		t.Fatal(err)
	}
	if chapter.ID != "blrd367" || !slices.Equal(chapter.Groups, []string{"Beta Team"}) || chapter.Group != "Beta Team" {
		t.Errorf("chapter = ID %q, groups %v, group %q", chapter.ID, chapter.Groups, chapter.Group)
	}
}

func TestXcomicFetchTitle(t *testing.T) {
	base, _ := newFixtureServer(t, "https://xcomic.me", map[string]string{
		"/source/m7jej8": "xcomic_series.html",
	})

	title, err := NewXcomic(&Grabber{URL: base + "/source/m7jej8"}).FetchTitle()
	if err != nil {
		t.Fatal(err)
	}
	if title != "Sakamoto Days" {
		t.Errorf("title = %q", title)
	}
}

func TestXcomicRows(t *testing.T) {
	cases := []struct {
		label  string
		span   string
		token  string
		volume int
		number float64
		title  string
	}{
		{"Volume 10 Chapter 83", ": Chapter 83 - Volume 10 (1r0n)", "a", 10, 83, ""},
		{"Vol.2 Ch.12", ": Ascenso", "b", 2, 12, "Ascenso"},
		{"Chapter 199", ": Chapter 199 [1r0n]", "c", 0, 199, ""},
		{"Ch.1.5", ": Chapter 1.5 - Volume 1 {pre}", "d", 0, 1.5, ""},
		{"Vol.0 Ch.118", ": Chapter 118 - Volume 0 - The End (1r0n)", "e", 0, 118, "The End"},
	}
	for _, c := range cases {
		html := `<div><a href="/chapter/` + c.token + `">` + c.label + `</a><span>` + c.span + `</span></div>`
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			t.Fatal(err)
		}
		rows, err := xcomicRows(doc)
		if err != nil {
			t.Fatalf("xcomicRows(%q): %v", c.label, err)
		}
		if len(rows) != 1 {
			t.Fatalf("xcomicRows(%q) = %d rows, want 1", c.label, len(rows))
		}
		got := rows[0]
		if got.token != c.token || got.volume != c.volume || got.number != c.number || got.title != c.title {
			t.Errorf("%q = %+v, want token %q volume %d number %v title %q", c.label, got, c.token, c.volume, c.number, c.title)
		}
	}

	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(`<a href="/chapter/x">Special</a>`))
	if _, err := xcomicRows(doc); err == nil {
		t.Error("a row with no number was listed")
	}
}

func TestXcomicPageURLs(t *testing.T) {
	page := func(state string) string {
		return `<script type="qwik/state">` + state + `</script>`
	}
	const literal = `[5,[0,"imageUrls",4,[0,"https://i.example/1.webp",0,"https://i.example/2.webp"]]]`

	urls, err := xcomicPageURLs(page(literal))
	if err != nil {
		t.Fatal(err)
	}
	if len(urls) != 2 || urls[1] != "https://i.example/2.webp" {
		t.Errorf("urls = %v", urls)
	}

	// a reference that resolves to nothing, to a literal or to an unsupported
	// tag, or a reference cycle, fails the chapter rather than guessing a URL
	for name, state := range map[string]string{
		"out of range":    `[5,[0,"imageUrls",4,[1,"7"]]]`,
		"indexes literal": `[0,"x",5,[0,"imageUrls",4,[1,"0 1"]]]`,
		"unsupported tag": `[10,"0AA",5,[0,"imageUrls",4,[1,"0"]]]`,
		"cycle":           `[1,"0",5,[0,"imageUrls",4,[1,"0"]]]`,
		"not a URL":       `[5,[0,"imageUrls",4,[0,"/1.webp"]]]`,
		"no imageUrls":    `[5,[0,"chaNum",0,1]]`,
	} {
		if _, err := xcomicPageURLs(page(state)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestXcomicPageURLsReferences resolves a page whose state stores a repeated
// URL by reference, as the site does (its pages are a path through the root pairs)
func TestXcomicPageURLsReferences(t *testing.T) {
	body, err := os.ReadFile("testdata/identify/xcomic_chapter_refs.html")
	if err != nil {
		t.Fatal(err)
	}
	urls, err := xcomicPageURLs(string(body))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://img.example/1.webp", "https://img.example/2.webp", "https://img.example/2.webp"}
	if !slices.Equal(urls, want) {
		t.Errorf("urls = %v, want %v", urls, want)
	}
}

// TestXcomicStateNumericReference resolves a bare number inside a container to
// the root pair it names, on the shape of the real state: root pair 268 is the
// path "266 1 1", which walks through pair 266 to "es_419"
func TestXcomicStateNumericReference(t *testing.T) {
	// pair 3 holds the object 266 walks into, its pair 11 a container whose
	// pair 1 is a list with "es_419" as its pair 1
	object := `[` + strings.Repeat(`0,"x",`, 11) + `5,[0,"zero",4,[0,"zero",0,"es_419"]]]`
	root := `[0,"x",0,"x",0,"x",35,[5,` + object + `]` + strings.Repeat(`,0,"x"`, 262) + `,1,"3 0 11",0,"x",1,"266 1 1"]`
	var pairs []any
	if err := json.Unmarshal([]byte(root), &pairs); err != nil {
		t.Fatal(err)
	}
	state := xcomicState(pairs)

	for name, value := range map[string]any{"number": float64(268), "path": "266 1 1"} {
		got, err := state.decode(1, value, 0)
		if err != nil || got != "es_419" {
			t.Errorf("%s reference = %v, %v, want es_419", name, got, err)
		}
	}
	if _, err := state.decode(1, float64(999), 0); err == nil {
		t.Error("a reference past the root resolved")
	}
}

func TestXcomicFetchChapters(t *testing.T) {
	// the site says 4 chapters, but its pages list none
	mhttp.SetRoundTripper(&countingRoundTripper{body: `<b id="chapters">Chapters 4</b>`})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	x := NewXcomic(&Grabber{URL: "https://xcomic.me/source/m7jej8"})
	if _, errs := x.FetchChapters(); len(errs) == 0 {
		t.Error("a listing short of the site's count was not an error")
	}
}

func TestXcomicFetchChapter(t *testing.T) {
	base, _ := newFixtureServer(t, "https://xcomic.me", map[string]string{
		"/chapter/blrd367": "xcomic_chapter.html",
	})

	x := NewXcomic(&Grabber{URL: base + "/source/m7jej8"})
	chapter, err := x.FetchChapter(&XcomicChapter{Chapter: Chapter{ID: "blrd367", Number: 1, Volume: 1, Label: Label{Style: LabelNumbered}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(chapter.Pages) != 3 || chapter.PagesCount != 3 {
		t.Fatalf("pages = %d, count %d, want 3", len(chapter.Pages), chapter.PagesCount)
	}
	if chapter.Pages[2].Number != 3 || !strings.HasSuffix(chapter.Pages[2].URL, "bEqBvY8.zjB.ZEV1.WRmpr.webp") {
		t.Errorf("last page = %+v", chapter.Pages[2])
	}
}

func TestXcomicLinkedID(t *testing.T) {
	cases := map[string]string{
		"https://xcomic.me/chapter/blrd367":      "blrd367",
		"https://www.xcomic.me/chapter/blrd367/": "blrd367",
		"https://xcomic.me/chapter/blrd367?x=1":  "blrd367",
		"https://xcomic.me/chapter/blrd367#frag": "blrd367",
		"https://xcomic.me/source/m7jej8":        "",
		"https://xcomic.me/source/m7jej8?page=2": "",
	}
	for in, want := range cases {
		x := NewXcomic(&Grabber{URL: in, link: in})
		if got := x.LinkedID(); got != want {
			t.Errorf("LinkedID(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestXcomicLinkRoundTrip lands pasted links on their chapter, from a source's
// two listing pages and its chapter page
func TestXcomicLinkRoundTrip(t *testing.T) {
	const origin = "https://xcomic.me"
	fixtures := map[string]string{
		origin + "/source/m7jej8?page=1": "xcomic/source_page1.html",
		origin + "/source/m7jej8?page=2": "xcomic/source_page2.html",
		origin + "/source/m7jej8?page=3": "xcomic/source_page3.html",
		origin + "/source/m7jej8":        "xcomic/source_page1.html",
		origin + "/chapter/blrd367":      "xcomic/chapter_blrd367.html",
		origin + "/chapter/blrd367/":     "xcomic/chapter_blrd367.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewXcomic(g) }, fixtures, []linkCase{
		{link: origin + "/chapter/blrd367", wantID: "blrd367"},
		{link: origin + "/chapter/blrd367/?x=1#frag", wantID: "blrd367"},
		{link: origin + "/source/m7jej8", wantID: ""},
	})
}

// TestXcomicTitleKeepsSource picks with a kept source: it's taken again while the
// settings select it, and a source gone from the page fails while the scanlator is
// the one it was kept under, and re-picks once the scanlator changed
func TestXcomicTitleKeepsSource(t *testing.T) {
	body := xcomicTitleFixture(t)
	cases := []struct {
		name     string
		kept     string
		recorded string
		settings Settings
		want     string
	}{
		{"kept source over the longer one", "#aaa111", "", Settings{}, "aaa111"},
		{"kept source in a group", "#ddd444", "Alpha Scans", Settings{Scanlator: "Alpha Scans"}, "ddd444"},
		{"kept source outside a changed scanlator", "#aaa111", "", Settings{Scanlator: "Beta Team"}, "bbb222"},
		{"kept source in another language", "#eee555", "", Settings{}, "eee555"},
		{"kept source in another language outside a changed scanlator", "#eee555", "", Settings{Scanlator: "Alpha Scans"}, "aaa111"},
		{"gone with a changed scanlator re-picks", "#zzz999", "Beta Team", Settings{Scanlator: "Alpha Scans"}, "aaa111"},
		{"gone with all re-picks", "#zzz999", "", Settings{Scanlator: "all"}, "bbb222"},
	}
	for _, c := range cases {
		choice, err := xcomicPinnedPick(t, body, c.settings, c.kept, c.recorded)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if choice.source.token != c.want {
			t.Errorf("%s: picked %q, want %q", c.name, choice.source.token, c.want)
		}
	}
}

// a kept source gone from the page fails while the scanlator is the one it was
// kept under, whatever that is, and its advice names a #token and offers "all" only
// when the scanlator isn't already "all"
func TestXcomicTitleGoneKeptSourceFails(t *testing.T) {
	body := xcomicTitleFixture(t)
	cases := []struct {
		name     string
		recorded string
		settings Settings
		wantAll  bool
	}{
		{"same group", "Alpha Scans", Settings{Scanlator: "Alpha Scans"}, true},
		{"default", "", Settings{}, true},
		{"all", "all", Settings{Scanlator: "all"}, false},
	}
	for _, c := range cases {
		_, err := xcomicPinnedPick(t, body, c.settings, "#zzz999", c.recorded)
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, "#zzz999") || !strings.Contains(msg, "#ccc333") || !strings.Contains(msg, "a group or #token") {
			t.Errorf("%s: error %q, want #zzz999, the options and the #token advice", c.name, msg)
		}
		if strings.Contains(msg, `"all"`) != c.wantAll {
			t.Errorf("%s: error %q, want the all advice %t", c.name, msg, c.wantAll)
		}
	}
}

// TestXcomicTitleSourceAfterListing checks the source a listing took is what
// Source reports, and that the kept one is listed again
func TestXcomicTitleSourceAfterListing(t *testing.T) {
	x, _, _ := xcomicTitleFetch(t, Settings{}, "")
	if got := x.Source(); got != "#bbb222" {
		t.Errorf("Source() = %q, want #bbb222", got)
	}

	x, _, _ = xcomicTitleFetch(t, Settings{}, "#aaa111")
	if got := x.Source(); got != "#aaa111" {
		t.Errorf("kept Source() = %q, want #aaa111", got)
	}
	if got := x.ScanlatorOptions().Current; got != "Alpha Scans" {
		t.Errorf("kept Current = %q, want Alpha Scans", got)
	}
}

var _ SourceKeeper = (*XcomicTitle)(nil)
