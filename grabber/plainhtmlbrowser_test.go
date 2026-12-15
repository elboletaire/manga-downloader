// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestMatchBrowserSelector(t *testing.T) {
	cases := []struct {
		host      string
		wantMatch bool
	}{
		{"toongod.org", true},
		{"www.toongod.org", true}, // www. prefix is stripped
		{"dragontea.ink", true},
		{"kappabeast.com", true},
		{"drakecomic.org", false},  // handled by the RSCComic grabber
		{"mangakakalot.gg", false}, // handled by the Manganelo grabber
		{"natomanga.com", false},   // handled by the Manganelo grabber
		{"manhuaus.com", true},
		{"toonily.com", true},
		{"www.toonily.com", true}, // www. prefix is stripped
		{"manhuatop.org", true},
		{"www.manhuatop.org", true}, // www. prefix is stripped
		{"vermanhwa.com", true},
		{"www.vermanhwa.com", true}, // www. prefix is stripped
		{"setsuscans.com", true},
		{"www.setsuscans.com", true}, // www. prefix is stripped
		{"readcomicsonline.ru", true},
		{"www.readcomicsonline.ru", true},  // www. prefix is stripped
		{"cdn.readcomicsonline.ru", false}, // the image CDN is no series host
		{"example.com", false},
		{"notatoongod.org", false}, // must be an exact host match
	}

	for _, c := range cases {
		_, ok := matchBrowserSelector(c.host)
		if ok != c.wantMatch {
			t.Errorf("matchBrowserSelector(%q) matched = %v, want %v", c.host, ok, c.wantMatch)
		}
	}
}

// TestBrowserSelectorsAreComplete guards against a selector entry missing the
// fields the grabber relies on.
func TestBrowserSelectorsAreComplete(t *testing.T) {
	for _, s := range browserSelectors {
		if len(s.Domains) == 0 {
			t.Error("a browser selector has no domains")
		}
		if s.Title == "" || s.Rows == "" || s.Image == "" {
			t.Errorf("browser selector for %v is missing a required selector", s.Domains)
		}
		if s.ChaptersWait == "" || s.ImageWait == "" {
			t.Errorf("browser selector for %v is missing a wait selector", s.Domains)
		}
		if _, err := url.ParseQuery(s.SeriesQuery); err != nil {
			t.Errorf("browser selector for %v has a bad SeriesQuery: %v", s.Domains, err)
		}
	}
}

func TestBrowserPathSeriesURL(t *testing.T) {
	cases := []struct {
		name  string
		url   string
		depth int
		want  string
	}{
		// chapter URL resolved to series URL
		{"toonily chapter", "https://toonily.com/serie/the-beginning-after-the-end-ea2130e6/chapter-244/", 2, "https://toonily.com/serie/the-beginning-after-the-end-ea2130e6"},
		// series URL with trailing slash — already at depth, no change
		{"toonily series trailing slash", "https://toonily.com/serie/the-beginning-after-the-end-ea2130e6/", 2, ""},
		// series URL without trailing slash — already at depth, no change
		{"toonily series", "https://toonily.com/serie/the-beginning-after-the-end-ea2130e6", 2, ""},
		// www. prefix is preserved in the result
		{"toongod www chapter", "https://www.toongod.org/webtoon/solo-leveling/chapter-200/", 2, "https://www.toongod.org/webtoon/solo-leveling"},
		// kappabeast reader adds two extra segments
		{"kappabeast chapter", "https://kappabeast.com/series/tekkarian/reader/chapter-2", 2, "https://kappabeast.com/series/tekkarian"},
		// depth 0 disables reconstruction
		{"depth 0 disabled", "https://toonily.com/serie/slug/chapter-1/", 0, ""},
		// query and fragment are stripped
		{"query stripped", "https://sushiscan.net/catalogue/mushoku-tensei/chapter-17/?style=list", 2, "https://sushiscan.net/catalogue/mushoku-tensei"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := &PlainHTMLBrowser{
				PlainHTML: NewPlainHTML(&Grabber{URL: c.url}),
				selector:  BrowserSiteSelector{SeriesPathDepth: c.depth},
			}
			got := m.pathSeriesURL()
			if got != c.want {
				t.Errorf("pathSeriesURL() = %q, want %q", got, c.want)
			}
		})
	}
}

func asmotoonEntry(t *testing.T) BrowserSiteSelector {
	t.Helper()
	sel, ok := matchBrowserSelector("asmotoon.com")
	if !ok {
		t.Fatal("no asmotoon.com entry")
	}
	return sel
}

const asmotoonSeriesHTML = `<html><body><h1>My Son's Ex-Girlfriend Became My Subordinate</h1>
<div class="flex-1"><div class="text-xs">Type</div><div><span class="w-2"></span><span class="text-sm font-bold text-violet-400">%s</span></div></div>
<div id="chapters-list">
<a href="/my-son-chapter-5" class="chapter-row flex" data-ch-label="Chapter 5" data-ch-locked="1">
  <div class="ch-info"><div class="ch-title ch-title-full text-sm">Chapter 5                </div></div>
  <div class="ch-meta"><span data-lock-chip=""><img alt="Coins"><span>100</span></span></div></a>
<a href="/my-son-chapter-4" class="chapter-row flex" data-ch-label="Chapter 4" data-ch-locked="0">
  <div class="ch-info"><div class="ch-title ch-title-full text-sm">Chapter 4                </div></div>
  <div class="ch-meta"></div></a>
</div></body></html>`

func TestAsmotoonChapters(t *testing.T) {
	sel := asmotoonEntry(t)
	m := PlainHTML{Grabber: &Grabber{URL: "https://asmotoon.com/my-son"}, site: sel.SiteSelector}
	m.doc = docFromHTML(t, strings.Replace(asmotoonSeriesHTML, "%s", "MANGA", 1))
	m.rows = m.doc.Find(m.site.Rows)

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 || len(chapters) != 2 {
		t.Fatalf("chapters = %d, errs = %v", len(chapters), errs)
	}
	if chapters[0].GetNumber() != 5 || chapters[1].GetNumber() != 4 {
		t.Errorf("numbers = %v, %v", chapters[0].GetNumber(), chapters[1].GetNumber())
	}
	if !LockedOf(chapters[0]) || LockedOf(chapters[1]) {
		t.Errorf("locked = [%v %v], want [true false]", LockedOf(chapters[0]), LockedOf(chapters[1]))
	}
	if got := chapters[1].(*PlainHTMLChapter).URL; got != "https://asmotoon.com/my-son-chapter-4" {
		t.Errorf("url = %q", got)
	}
}

func TestAsmotoonNovelMarker(t *testing.T) {
	sel := asmotoonEntry(t)
	for typ, want := range map[string]bool{"NOVEL": true, "MANGA": false} {
		doc := docFromHTML(t, strings.Replace(asmotoonSeriesHTML, "%s", typ, 1))
		if got := doc.Find(sel.Novel).Length() > 0; got != want {
			t.Errorf("Novel marker on a %s series = %v, want %v", typ, got, want)
		}
	}
}

func TestAsmotoonReaderImages(t *testing.T) {
	sel := asmotoonEntry(t)
	doc := docFromHTML(t, `<html><body><a href="/my-son" title="Back to series">x</a>
<div id="strip-reader">
<div class="reader-page reader-note" data-page="1"><div class="prose-note">credits</div></div>
<div class="reader-page-ph"><img class="reader-page w-full" data-page="1" src="https://cdn.meowing.org/uploads/a.avif"></div>
<div class="reader-page-ph"><img class="reader-page w-full" data-page="2" src="https://cdn.meowing.org/uploads/b.avif"></div>
</div></body></html>`)
	want := []string{"https://cdn.meowing.org/uploads/a.avif", "https://cdn.meowing.org/uploads/b.avif"}
	if got := getPlainHTMLImageURL(sel.Image, doc); !reflect.DeepEqual(got, want) {
		t.Errorf("images = %v, want %v", got, want)
	}
	if doc.Find(sel.SeriesLink).AttrOr("href", "") != "/my-son" {
		t.Error("SeriesLink does not find the back link")
	}
}

func ravenscansFixture(t *testing.T, name string) *goquery.Document {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "ravenscans", name))
	if err != nil {
		t.Fatal(err)
	}
	return docFromHTML(t, string(data))
}

func TestRavenscansChapters(t *testing.T) {
	sel, ok := matchBrowserSelector("ravenscans.org")
	if !ok {
		t.Fatal("no ravenscans.org entry")
	}
	m := PlainHTML{Grabber: &Grabber{URL: "https://ravenscans.org/manga/click-me-all-over/"}, site: sel.SiteSelector}
	m.doc = ravenscansFixture(t, "series.html")
	m.rows = m.doc.Find(m.site.Rows)

	if got := m.doc.Find(m.site.Title).Text(); got != "Click Me All Over" {
		t.Errorf("title = %q", got)
	}
	chapters, errs := m.FetchChapters()
	if len(errs) != 0 || len(chapters) != 2 {
		t.Fatalf("chapters = %d, errs = %v", len(chapters), errs)
	}
	if chapters[0].GetNumber() != 84 || chapters[1].GetNumber() != 75 {
		t.Errorf("numbers = %v, %v", chapters[0].GetNumber(), chapters[1].GetNumber())
	}
	if got := chapters[1].(*PlainHTMLChapter).URL; got != "https://ravenscans.org/click-me-all-over-chapter-75/" {
		t.Errorf("url = %q", got)
	}
}

func TestRavenscansReaderImagesAndSeriesLink(t *testing.T) {
	sel, ok := matchBrowserSelector("ravenscans.org")
	if !ok {
		t.Fatal("no ravenscans.org entry")
	}
	doc := ravenscansFixture(t, "chapter.html")
	want := []string{
		"https://cdn5.ravenscans.org/click-me-all-over/chapter-75/0.webp",
		"https://cdn5.ravenscans.org/click-me-all-over/chapter-75/1.webp",
		"https://cdn5.ravenscans.org/click-me-all-over/chapter-75/2.webp",
	}
	if got := getPlainHTMLImageURL(sel.Image, doc); !reflect.DeepEqual(got, want) {
		t.Errorf("images = %v, want %v", got, want)
	}
	if got := doc.Find(sel.SeriesLink).AttrOr("href", ""); got != "https://ravenscans.org/manga/click-me-all-over/" {
		t.Errorf("SeriesLink href = %q", got)
	}
}

// templetoonsReader returns a PlainHTMLBrowser for the templetoons.com entry
// and a chapter, with no browser: readerChapter only reads the parsed reader
func templetoonsReader(t *testing.T) (*PlainHTMLBrowser, *PlainHTMLChapter) {
	t.Helper()
	sel, ok := matchBrowserSelector("templetoons.com")
	if !ok {
		t.Fatal("no templetoons.com entry")
	}
	m := &PlainHTMLBrowser{
		PlainHTML: &PlainHTML{Grabber: &Grabber{URL: "https://templetoons.com/comic/bl-antidote"}, site: sel.SiteSelector},
		selector:  sel,
	}
	f := &PlainHTMLChapter{Chapter: Chapter{Title: "Chapter 88", Number: 88}, URL: "https://templetoons.com/comic/bl-antidote/chapter-88"}
	return m, f
}

func TestReaderChapterPageSlots(t *testing.T) {
	m, f := templetoonsReader(t)
	page := func(n string) string {
		return `<div data-index="` + n + `"><img src="https://media.templetoons.com/file/t/uploads/series/s/1/0` + n + `.jpg"/></div>`
	}

	t.Run("every slot mounted", func(t *testing.T) {
		chapter, err := m.readerChapter(f, docFromHTML(t, page("0")+page("1")))
		if err != nil {
			t.Fatalf("readerChapter() error = %v", err)
		}
		if len(chapter.Pages) != 2 {
			t.Fatalf("pages = %d, want 2", len(chapter.Pages))
		}
		for _, p := range chapter.Pages {
			if got := p.Headers["Accept"]; got != m.selector.PageAccept {
				t.Errorf("page %s Accept = %q, want %q", p.URL, got, m.selector.PageAccept)
			}
			if got := p.Headers["Sec-Fetch-Dest"]; got != "image" {
				t.Errorf("page %s Sec-Fetch-Dest = %q, want image", p.URL, got)
			}
		}
	})

	t.Run("a stalled scroll fails instead of packing a short chapter", func(t *testing.T) {
		html := page("0") + page("1") + `<div data-index="2"></div>`
		_, err := m.readerChapter(f, docFromHTML(t, html))
		if err == nil || !strings.Contains(err.Error(), "only 2 of 3 pages loaded in the reader") {
			t.Errorf("readerChapter() error = %v, want only 2 of 3 pages", err)
		}
	})
}

// TestSushiscanVolumeRows covers sushiscan's listing, which has whole volumes
// ("Volume 18") where a chapter would be: the row is that volume, its number
// is the volume, and the reader keeps it. No browser: the fixtures are parsed.
func TestSushiscanVolumeRows(t *testing.T) {
	sel, ok := matchBrowserSelector("sushiscan.net")
	if !ok {
		t.Fatal("no sushiscan.net entry")
	}
	list := `<ul id="chapterlist">
		<li><div class="chapternum">Volume 18</div><a href="https://sushiscan.net/mushoku-tensei-volume-18/">link</a></li>
		<li><div class="chapternum">Volume 2</div><a href="https://sushiscan.net/mushoku-tensei-volume-2/">link</a></li>
	</ul>`
	doc := docFromHTML(t, list)
	m := &PlainHTMLBrowser{
		PlainHTML: &PlainHTML{Grabber: &Grabber{URL: "https://sushiscan.net/catalogue/mushoku-tensei/"}, doc: doc, rows: doc.Find(sel.Rows), site: sel.SiteSelector},
		selector:  sel,
	}

	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	want := []struct {
		number float64
		volume int
	}{{18, 18}, {2, 2}}
	if len(chapters) != len(want) {
		t.Fatalf("got %d chapters, want %d", len(chapters), len(want))
	}
	for i, c := range chapters {
		if c.GetNumber() != want[i].number || VolumeOf(c) != want[i].volume {
			t.Errorf("listed %d: number %v volume %d, want %v, %d", i, c.GetNumber(), VolumeOf(c), want[i].number, want[i].volume)
		}
	}

	reader := `<div id="readerarea"><img src="https://img.sushiscan.net/p/1.jpg"></div>`
	chapter, err := m.readerChapter(chapters[0], docFromHTML(t, reader))
	if err != nil {
		t.Fatalf("readerChapter() error = %v", err)
	}
	if chapter.Volume != 18 || chapter.Number != 18 || chapter.Title != chapters[0].GetTitle() {
		t.Errorf("fetched = volume %d, number %v, title %q; want 18, 18, %q", chapter.Volume, chapter.Number, chapter.Title, chapters[0].GetTitle())
	}
}

// readcomicsonline reads its series from testdata, rendered by the browser:
// the rows are the series' chapter list, its specials included
func readcomicsonlineSelector(t *testing.T) BrowserSiteSelector {
	t.Helper()
	sel, ok := matchBrowserSelector("readcomicsonline.ru")
	if !ok {
		t.Fatal("no readcomicsonline.ru entry")
	}
	return sel
}

const readcomicsonlineSeries = "https://readcomicsonline.ru/comic/the-amazing-spiderman-2025"

func readcomicsonlineFixture(t *testing.T, name string) *goquery.Document {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "readcomicsonline", name))
	if err != nil {
		t.Fatal(err)
	}
	return docFromHTML(t, string(data))
}

func TestReadcomicsonlineChapters(t *testing.T) {
	sel := readcomicsonlineSelector(t)
	m := PlainHTML{Grabber: &Grabber{URL: readcomicsonlineSeries}, site: sel.SiteSelector}
	m.doc = readcomicsonlineFixture(t, "series.html")
	m.rows = m.doc.Find(m.site.Rows)

	if title, err := m.FetchTitle(); err != nil || title != "The Amazing Spider-Man (2025-)" {
		t.Errorf("FetchTitle() = %q, %v", title, err)
	}
	chapters, errs := m.FetchChapters()
	if len(errs) != 0 || len(chapters) != 7 {
		t.Fatalf("chapters = %d, errs = %v", len(chapters), errs)
	}
	want := []struct {
		number float64
		style  LabelStyle
		title  string
		id     string
	}{
		{0, LabelUnnumbered, "Halloween Special 2026", "the-amazing-spiderman-2025/halloween-special-2026"},
		{0, LabelUnnumbered, "Giant 2025", "the-amazing-spiderman-2025/Giant2025"},
		{0, LabelUnnumbered, "Annual 2026", "the-amazing-spiderman-2025/Annual2026"},
		{1004, LabelNumbered, "", "the-amazing-spiderman-2025/1004"},
		{35, LabelNumbered, "", "the-amazing-spiderman-2025/35"},
		{2, LabelNumbered, "", "the-amazing-spiderman-2025/2"},
		{1, LabelNumbered, "", "the-amazing-spiderman-2025/1"},
	}
	for i, c := range chapters {
		listed := c.(*PlainHTMLChapter)
		if listed.GetNumber() != want[i].number || listed.Label.Style != want[i].style || listed.GetTitle() != want[i].title || listed.ID != want[i].id {
			t.Errorf("chapter %d = number %v, style %v, title %q, id %q; want %v, %v, %q, %q", i,
				listed.GetNumber(), listed.Label.Style, listed.GetTitle(), listed.ID,
				want[i].number, want[i].style, want[i].title, want[i].id)
		}
	}
	if got := ChapterLabel(chapters[0]); got != "Halloween Special 2026" {
		t.Errorf("label of the special = %q", got)
	}
	if got := ChapterLabel(chapters[3]); got != "Chapter 1004" {
		t.Errorf("label of chapter 1004 = %q", got)
	}
	if got := chapters[3].(*PlainHTMLChapter).URL; got != readcomicsonlineSeries+"/1004" {
		t.Errorf("url of chapter 1004 = %q", got)
	}
}

func TestReadcomicsonlineReader(t *testing.T) {
	sel := readcomicsonlineSelector(t)
	m := &PlainHTMLBrowser{
		PlainHTML: &PlainHTML{Grabber: &Grabber{URL: readcomicsonlineSeries}, site: sel.SiteSelector},
		selector:  sel,
	}
	listed := &PlainHTMLChapter{
		Chapter: Chapter{Number: 1, ID: "the-amazing-spiderman-2025/1", Label: Label{Style: LabelNumbered}},
		URL:     readcomicsonlineSeries + "/1",
	}

	chapter, err := m.readerChapter(listed, readcomicsonlineFixture(t, "reader.html"))
	if err != nil {
		t.Fatalf("readerChapter() error = %v", err)
	}
	want := []string{
		"https://cdn.readcomicsonline.ru/uploads/manga/the-amazing-spiderman-2025/chapters/1/01.jpg",
		"https://cdn.readcomicsonline.ru/uploads/manga/the-amazing-spiderman-2025/chapters/1/02.jpg",
		"https://cdn.readcomicsonline.ru/uploads/manga/the-amazing-spiderman-2025/chapters/1/03.jpg",
	}
	if len(chapter.Pages) != len(want) {
		t.Fatalf("pages = %d, want %d", len(chapter.Pages), len(want))
	}
	for i, p := range chapter.Pages {
		if p.URL != want[i] {
			t.Errorf("page %d = %q, want %q", i, p.URL, want[i])
		}
		if !p.NoReferer {
			t.Errorf("page %d sends a Referer, the CDN 403s it", i)
		}
		if _, ok := p.Headers["Accept"]; ok {
			t.Errorf("page %d has an Accept header, the entry sets no PageAccept", i)
		}
	}
	if chapter.ID != listed.ID {
		t.Errorf("ID = %q, want %q", chapter.ID, listed.ID)
	}
}

// linkRoundTrip can't drive this one: Test renders the page in a browser, so
// the pasted link goes through pathSeriesURL and the listing read from testdata
func TestReadcomicsonlineLinked(t *testing.T) {
	sel := readcomicsonlineSelector(t)
	cases := []struct {
		name, link, want string
	}{
		{"series", readcomicsonlineSeries, ""},
		{"series with a trailing slash", readcomicsonlineSeries + "/", ""},
		{"chapter", readcomicsonlineSeries + "/1", "the-amazing-spiderman-2025/1"},
		{"paged reader", readcomicsonlineSeries + "/1/3", "the-amazing-spiderman-2025/1"},
		{"query and fragment", "https://www.readcomicsonline.ru/comic/the-amazing-spiderman-2025/1004/?ref=x#p2", "the-amazing-spiderman-2025/1004"},
		{"special", readcomicsonlineSeries + "/halloween-special-2026", "the-amazing-spiderman-2025/halloween-special-2026"},
		{"unlisted", readcomicsonlineSeries + "/9999", "the-amazing-spiderman-2025/9999"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := &PlainHTMLBrowser{PlainHTML: NewPlainHTML(&Grabber{URL: c.link, link: c.link}), selector: sel}
			m.site = sel.SiteSelector
			if s := m.pathSeriesURL(); s != "" {
				m.URL = s
			}
			if path := strings.TrimSuffix(mustParseURL(t, m.URL).Path, "/"); path != "/comic/the-amazing-spiderman-2025" {
				t.Fatalf("series path = %q", path)
			}

			m.doc = readcomicsonlineFixture(t, "series.html")
			m.rows = m.doc.Find(m.site.Rows)
			chapters, errs := m.FetchChapters()
			if len(errs) != 0 {
				t.Fatalf("errs = %v", errs)
			}
			if got := m.LinkedID(); got != c.want {
				t.Errorf("LinkedID() = %q, want %q", got, c.want)
			}
			index, named := LinkedIndex(m, chapters)
			switch c.name {
			case "unlisted":
				if index != -1 || !named {
					t.Errorf("LinkedIndex() = %d, %v; want -1, true", index, named)
				}
			case "series", "series with a trailing slash":
				if index != -1 || named {
					t.Errorf("LinkedIndex() = %d, %v; want -1, false", index, named)
				}
			default:
				if index < 0 || chapters[index].(*PlainHTMLChapter).ID != c.want {
					t.Errorf("LinkedIndex() = %d, want the chapter %q", index, c.want)
				}
			}
		})
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func manhwareadFixture(t *testing.T, name string) *goquery.Document {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "manhwaread", name))
	if err != nil {
		t.Fatal(err)
	}
	return docFromHTML(t, string(data))
}

func TestManhwareadChapters(t *testing.T) {
	sel, ok := matchBrowserSelector("manhwaread.com")
	if !ok {
		t.Fatal("no manhwaread.com entry")
	}
	m := PlainHTML{Grabber: &Grabber{URL: "https://manhwaread.com/manhwa/on-a-leash/"}, site: sel.SiteSelector}
	m.doc = manhwareadFixture(t, "series.html")
	m.rows = m.doc.Find(m.site.Rows)

	if got := m.doc.Find(m.site.Title).Text(); got != "On a Leash" {
		t.Errorf("title = %q", got)
	}
	chapters, errs := m.FetchChapters()
	if len(errs) != 0 || len(chapters) != 4 {
		t.Fatalf("chapters = %d, errs = %v", len(chapters), errs)
	}
	if got := chapters[0].(*PlainHTMLChapter).ID; got != "/manhwa/on-a-leash/chapter-001/" {
		t.Errorf("ID = %q", got)
	}
	// "064x5" is an afterword between 64 and 65, not a second chapter 64
	for i, want := range []float64{1, 2, 64.5, 154} {
		if got := chapters[i].GetNumber(); got != want {
			t.Errorf("chapter %d number = %v, want %v", i, got, want)
		}
	}
}

// the pasted link names its listed release however it's spelt, and the series names nothing
func TestManhwareadLinkedID(t *testing.T) {
	const series = "https://manhwaread.com/manhwa/on-a-leash/"
	const release = "/manhwa/on-a-leash/chapter-154-epilogue-15-the-end/"
	cases := []struct {
		name string
		link string
		want string
	}{
		{"a listed chapter", "https://manhwaread.com" + release, release},
		{"www.", "https://www.manhwaread.com" + release, release},
		{"no trailing slash", "https://manhwaread.com" + strings.TrimSuffix(release, "/"), release},
		{"a query", "https://manhwaread.com" + release + "?x=1", release},
		{"a fragment", "https://manhwaread.com" + release + "#top", release},
		{"the series", series, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sel, _ := matchBrowserSelector("manhwaread.com")
			g := &Grabber{URL: series, Settings: &Settings{}, link: c.link}
			m := PlainHTML{Grabber: g, site: sel.SiteSelector}
			m.doc = manhwareadFixture(t, "series.html")
			m.rows = m.doc.Find(m.site.Rows)
			if _, errs := m.FetchChapters(); len(errs) != 0 {
				t.Fatal(errs)
			}
			if got := m.LinkedID(); got != c.want {
				t.Errorf("LinkedID() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestManhwareadReaderImages(t *testing.T) {
	sel, ok := matchBrowserSelector("manhwaread.com")
	if !ok {
		t.Fatal("no manhwaread.com entry")
	}
	doc := manhwareadFixture(t, "chapter.html")
	want := []string{
		"https://manread.xyz/4170/80767/mr_001.jpg",
		"https://manread.xyz/4170/80767/mr_002.jpg",
		"https://manread.xyz/4170/80767/mr_003.jpg",
	}
	if got := getPlainHTMLImageURL(sel.Image, doc); !reflect.DeepEqual(got, want) {
		t.Errorf("images = %v, want %v", got, want)
	}
}
