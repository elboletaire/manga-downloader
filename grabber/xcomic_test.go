// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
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
		{"/title/mgo5j", true},
		// a page without the site's Qwik state is not xcomic, whatever its path
		{"/source/x", false},
		// outside the source, chapter and title paths the page is never fetched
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

	for _, path := range []string{"/", "/about"} {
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
