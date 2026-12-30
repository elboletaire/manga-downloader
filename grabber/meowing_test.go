// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	mhttp "github.com/elboletaire/manga-downloader/http"
)

// meowingRoutes serves the Luna Toons fixtures: the series page, a free reader,
// a locked reader and the chapter list fragment (answered on "/")
func meowingRoutes() map[string]string {
	return map[string]string{
		"/rita-the-oracles-chosen":            "lunatoons_series.html",
		"/rita-the-oracles-chosen-chapter-1":  "lunatoons_reader.html",
		"/rita-the-oracles-chosen-chapter-31": "lunatoons_locked.html",
		"/":                                   "lunatoons_chapters.json",
		"/unrelated":                          "unrelated_page.html",
	}
}

func TestMeowingResolveSeriesURL(t *testing.T) {
	base, hits := newFixtureServer(t, "https://lunatoons.net", meowingRoutes())

	cases := []struct {
		input string
		want  string
	}{
		{base + "/rita-the-oracles-chosen-chapter-1", base + "/rita-the-oracles-chosen"},
		{base + "/rita-the-oracles-chosen-chapter-1?x=1#top", base + "/rita-the-oracles-chosen"},
		// a series URL is left alone, without a fetch
		{base + "/rita-the-oracles-chosen", base + "/rita-the-oracles-chosen"},
	}

	for _, c := range cases {
		m := &Meowing{Grabber: &Grabber{URL: c.input}}
		if err := m.resolveSeriesURL(); err != nil {
			t.Fatalf("resolveSeriesURL(%q): %v", c.input, err)
		}
		if m.URL != c.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", c.input, m.URL, c.want)
		}
	}
	if n := hits.count("/rita-the-oracles-chosen"); n != 0 {
		t.Errorf("series URL fetched %d times, want 0", n)
	}
}

func TestMeowingTest(t *testing.T) {
	base, _ := newFixtureServer(t, "https://lunatoons.net", meowingRoutes())

	cases := []struct {
		path string
		want bool
	}{
		{"/rita-the-oracles-chosen", true},
		{"/rita-the-oracles-chosen-chapter-1", true},
		{"/unrelated", false},
	}
	for _, c := range cases {
		m := NewMeowingByMarkup(&Grabber{URL: base + c.path})
		got, err := m.Test()
		if err != nil {
			t.Fatalf("Test(%s): %v", c.path, err)
		}
		if got != c.want {
			t.Errorf("Test(%s) = %v, want %v", c.path, got, c.want)
		}
	}

	// the listed host matches from its URL alone, with no fetch
	listed := NewMeowing(&Grabber{URL: "https://lunatoons.net/rita-the-oracles-chosen"})
	if got, _ := listed.Test(); !got {
		t.Error("Test() on lunatoons.net = false, want true")
	}
}

// TestMeowingTestMovedHosts rewrites Genz Toon's old hosts to genztoons.net
// without a fetch, dropping /series/ from a series URL and keeping other paths
func TestMeowingTestMovedHosts(t *testing.T) {
	cases := []struct {
		url     string
		wantURL string
	}{
		{"https://genztoons.org/series/the-return-of-the-legendary-genius-ranker/", "https://genztoons.net/the-return-of-the-legendary-genius-ranker/"},
		{"http://www.genztoons.org/series/the-return-of-the-legendary-genius-ranker", "https://genztoons.net/the-return-of-the-legendary-genius-ranker"},
		{"https://genzupdates.com/series/the-return-of-the-legendary-genius-ranker", "https://genztoons.net/the-return-of-the-legendary-genius-ranker"},
		// a chapter path is kept, as the old host redirects it
		{"https://genztoons.org/chapter/64e6219c89a-65d4180f01a/", "https://genztoons.net/chapter/64e6219c89a-65d4180f01a/"},
	}
	for _, c := range cases {
		m := NewMeowing(&Grabber{URL: c.url})
		got, err := m.Test()
		if err != nil || !got {
			t.Fatalf("Test(%q) = %v, %v; want true, nil", c.url, got, err)
		}
		if m.URL != c.wantURL {
			t.Errorf("Test(%q) rewrote URL to %q, want %q", c.url, m.URL, c.wantURL)
		}
	}

	// a look-alike host isn't an old one
	if got, _ := NewMeowing(&Grabber{URL: "https://genztoons.org.evil.com/series/x"}).Test(); got {
		t.Error("Test() on genztoons.org.evil.com = true, want false")
	}
}

func TestMeowingFetchChapters(t *testing.T) {
	base, _ := newFixtureServer(t, "https://lunatoons.net", meowingRoutes())
	m := NewMeowing(&Grabber{URL: base + "/rita-the-oracles-chosen"})

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle: %v", err)
	}
	if want := "Rita, the Oracle’s Chosen"; title != want {
		t.Errorf("FetchTitle() = %q, want %q", title, want)
	}

	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters: %v", errs)
	}

	cases := []struct {
		number float64
		id     string
		locked bool
		url    string
	}{
		{31, "660e4507a9e", true, base + "/rita-the-oracles-chosen-chapter-31"},
		{30, "66055a856fe", true, base + "/rita-the-oracles-chosen-chapter-30"},
		{1, "6582a084677", false, base + "/rita-the-oracles-chosen-chapter-1"},
	}
	if len(chapters) != len(cases) {
		t.Fatalf("got %d chapters, want %d", len(chapters), len(cases))
	}
	for i, c := range cases {
		chap := chapters[i].(*MeowingChapter)
		if chap.Number != c.number || chap.ID != c.id || chap.Locked != c.locked || chap.URL != c.url {
			t.Errorf("chapter %d = {%v %q %v %q}, want {%v %q %v %q}",
				i, chap.Number, chap.ID, chap.Locked, chap.URL, c.number, c.id, c.locked, c.url)
		}
		if chap.Title != "" {
			t.Errorf("chapter %d title = %q, want none (the label carries the chapter word)", i, chap.Title)
		}
	}
}

func TestMeowingFetchChapter(t *testing.T) {
	base, _ := newFixtureServer(t, "https://lunatoons.net", meowingRoutes())
	m := NewMeowing(&Grabber{URL: base + "/rita-the-oracles-chosen"})

	free := &MeowingChapter{
		Chapter: Chapter{Number: 1, Language: "en", ID: "6582a084677", Label: Label{Style: LabelNumbered}},
		URL:     base + "/rita-the-oracles-chosen-chapter-1",
	}
	chapter, err := m.FetchChapter(free)
	if err != nil {
		t.Fatalf("FetchChapter: %v", err)
	}
	want := []string{
		"https://cdn.meowing.org/uploads/6582a084677.avif",
		"https://cdn.meowing.org/uploads/6582a087b7a.avif",
		"https://cdn.meowing.org/uploads/6582a088bb2.avif",
	}
	if len(chapter.Pages) != len(want) || chapter.PagesCount != int64(len(want)) {
		t.Fatalf("got %d pages (count %d), want %d", len(chapter.Pages), chapter.PagesCount, len(want))
	}
	for i, p := range chapter.Pages {
		if p.Number != int64(i+1) || p.URL != want[i] {
			t.Errorf("page %d = {%d %q}, want {%d %q}", i, p.Number, p.URL, i+1, want[i])
		}
	}

	// a locked reader has no page images
	locked := &MeowingChapter{
		Chapter: Chapter{Number: 31, Language: "en", ID: "660e4507a9e", Label: Label{Style: LabelNumbered}, Locked: true},
		URL:     base + "/rita-the-oracles-chosen-chapter-31",
	}
	if _, err := m.FetchChapter(locked); err == nil {
		t.Error("FetchChapter on a locked reader succeeded, want an error")
	}
}

// TestMeowingLinkRoundTrip lands reader links on the release their listed row names,
// on the listed host and on its www. alias
func TestMeowingLinkRoundTrip(t *testing.T) {
	const series = "https://lunatoons.net/rita-the-oracles-chosen"
	fixtures := map[string]string{}
	for _, origin := range []string{"https://lunatoons.net", "https://www.lunatoons.net"} {
		fixtures[origin+"/rita-the-oracles-chosen"] = "meowing/series.html"
		fixtures[origin+"/rita-the-oracles-chosen/"] = "meowing/series.html"
		fixtures[origin+"/rita-the-oracles-chosen-chapter-1"] = "meowing/reader.html"
		fixtures[origin+"/rita-the-oracles-chosen-chapter-1/"] = "meowing/reader.html"
		fixtures[origin+"/?_chapters_html=1&series_slug=rita-the-oracles-chosen&series_uid=658278000f7"] = "meowing/chapters.json"
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewMeowing(g) }, fixtures, []linkCase{
		{link: "https://lunatoons.net/rita-the-oracles-chosen-chapter-1", wantID: "6582a084677"},
		{link: "https://lunatoons.net/rita-the-oracles-chosen-chapter-1/", wantID: "6582a084677"},
		{link: "https://www.lunatoons.net/rita-the-oracles-chosen-chapter-1", wantID: "6582a084677"},
		{link: "https://lunatoons.net/rita-the-oracles-chosen-chapter-1?x=1#top", wantID: "6582a084677"},
		// a series link names nothing, with or without its slash
		{link: series, wantID: ""},
		{link: series + "/", wantID: ""},
	})
}

// TestMeowingLinkedIDOldChapterLinks names the release of an old Genz Toon
// chapter link, /chapter/{series uid}-{row uid}, and nothing for a series link
func TestMeowingLinkedIDOldChapterLinks(t *testing.T) {
	const series = "https://genztoons.net/the-return-of-the-legendary-genius-ranker"
	chapters := Filterables{
		&MeowingChapter{Chapter: Chapter{Number: 45, ID: "65d4180f01a"}, URL: series + "-chapter-45"},
		&MeowingChapter{Chapter: Chapter{Number: 44, ID: "65d4180f01b"}, URL: series + "-chapter-44"},
	}
	cases := map[string]string{
		"https://genztoons.org/chapter/64e6219c89a-65d4180f01a/":                  "65d4180f01a",
		"https://genztoons.org/chapter/64e6219c89a-65d4180f01a":                   "65d4180f01a",
		"https://www.genztoons.org/chapter/64e6219c89a-65d4180f01a/":              "65d4180f01a",
		"https://genzupdates.com/chapter/64e6219c89a-65d4180f01a?x=1":             "65d4180f01a",
		"https://genztoons.org/Chapter/64e6219c89a-65d4180f01a/":                  "65d4180f01a",
		"https://genztoons.net/chapter/64e6219c89a-65d4180f01b/":                  "65d4180f01b",
		"https://genztoons.org/chapter/64e6219c89a-65d4180f0ff/":                  "",
		"https://genztoons.org/chapter/00000000000-65d4180f01a/":                  "",
		"https://genztoons.org/series/the-return-of-the-legendary-genius-ranker/": "",
	}
	for link, want := range cases {
		m := NewMeowing(&Grabber{URL: series, link: link})
		m.series = &meowingSeries{uid: "64e6219c89a", slug: "the-return-of-the-legendary-genius-ranker"}
		m.chapters = chapters
		if got := m.LinkedID(); got != want {
			t.Errorf("LinkedID(%q) = %q, want %q", link, got, want)
		}
	}
}

// TestMeowingResolveOldChapterURL reads the series of an old chapter path from
// the reader it redirects to
func TestMeowingResolveOldChapterURL(t *testing.T) {
	base, hits := newFixtureServer(t, "https://lunatoons.net", map[string]string{
		"/chapter/658278000f7-6582a084677": "lunatoons_reader.html",
	})
	m := &Meowing{Grabber: &Grabber{URL: base + "/chapter/658278000f7-6582a084677"}}
	if err := m.resolveSeriesURL(); err != nil {
		t.Fatalf("resolveSeriesURL: %v", err)
	}
	if want := base + "/rita-the-oracles-chosen"; m.URL != want {
		t.Errorf("resolveSeriesURL() = %q, want %q", m.URL, want)
	}
	if n := hits.count("/chapter/658278000f7-6582a084677"); n != 1 {
		t.Errorf("old chapter path fetched %d times, want 1", n)
	}
}

// challengedTransport answers every request with a 403 until cleared
type challengedTransport struct {
	next    http.RoundTripper
	cleared bool
}

func (c *challengedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !c.cleared {
		return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("Just a moment...")), Header: http.Header{"Cf-Mitigated": {"challenge"}}, Request: req}, nil
	}
	return c.next.RoundTrip(req)
}

// TestMeowingClearsChallenge opens the browser once, on the series page, when
// lunatoons.net answers plain HTTP with its challenge
func TestMeowingClearsChallenge(t *testing.T) {
	const series = "https://lunatoons.net/rita-the-oracles-chosen"
	body, err := os.ReadFile("testdata/linked/meowing/series.html")
	if err != nil {
		t.Fatal(err)
	}
	transport := &challengedTransport{next: &countingRoundTripper{body: string(body)}}
	mhttp.SetRoundTripper(transport)
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	getHTML := browserGetHTML
	t.Cleanup(func() { browserGetHTML = getHTML })
	var rendered []string
	browserGetHTML = func(rawURL, _ string, _ time.Duration) (string, error) {
		rendered = append(rendered, rawURL)
		transport.cleared = true
		return "", nil
	}

	m := NewMeowing(&Grabber{URL: series})
	title, err := m.FetchTitle()
	if err != nil {
		t.Fatal(err)
	}
	if want := "Rita, the Oracle’s Chosen"; title != want {
		t.Errorf("FetchTitle() = %q, want %q", title, want)
	}
	if len(rendered) != 1 || rendered[0] != series {
		t.Errorf("rendered %q, want only %q", rendered, series)
	}
}
