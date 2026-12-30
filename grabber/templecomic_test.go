// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	nethttp "net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/browser"
	mhttp "github.com/elboletaire/manga-downloader/http"
)

// templecomicFake serves templecomic.com's series, reader and chapter-images API
type templecomicFake struct {
	// challenge answers every page request without navigation headers, and
	// the pages with them too, with a redirect to the Cloudflare challenge
	challenge bool
	// chapterChallenge answers the reader with the challenge page itself
	chapterChallenge bool
	// noImages answers the API with an empty list
	noImages bool
	// apiReferer is the Referer of the last API request
	apiReferer string
}

func (f *templecomicFake) ServeHTTP(w nethttp.ResponseWriter, req *nethttp.Request) {
	switch req.URL.Path {
	case "/api/chapter-images":
		f.apiReferer = req.Header.Get("Referer")
		if f.noImages {
			w.Write([]byte(`{"images":[]}`))
			return
		}
		w.Write(templecomicFixture("chapter-images.json"))
	case "/challenge":
		w.Write(templecomicFixture("challenge.html"))
	case "/comic/bl-antidote":
		f.page(w, req, "series.html")
	case "/comic/a-wolf-has-appeared":
		f.page(w, req, "series-cards.html")
	case "/comic/a-wolf-has-appeared/chapter-5":
		f.page(w, req, "chapter-early.html")
	case "/comic/a-wolf-has-appeared/chapter-4", "/comic/bl-antidote/chapter-88":
		if f.chapterChallenge {
			w.Write(templecomicFixture("challenge.html"))
			return
		}
		f.page(w, req, "chapter.html")
	default:
		w.WriteHeader(nethttp.StatusNotFound)
	}
}

// page serves a page to a browser's top-level navigation, and redirects any
// other request to the challenge
func (f *templecomicFake) page(w nethttp.ResponseWriter, req *nethttp.Request, name string) {
	navigation := req.Header.Get("Sec-Fetch-Dest") == "document" &&
		req.Header.Get("Sec-Fetch-Mode") == "navigate" &&
		req.Header.Get("Sec-Fetch-Site") == "none" &&
		!strings.Contains(req.Header.Get("Accept"), "image/")
	if f.challenge || !navigation {
		w.Header().Set("Location", "/challenge?redirect="+req.URL.Path)
		w.WriteHeader(nethttp.StatusTemporaryRedirect)
		return
	}
	w.Write(templecomicFixture(name))
}

// templecomicFixture reads a file from testdata/templecomic, and panics when it's missing
func templecomicFixture(name string) []byte {
	body, err := os.ReadFile("testdata/templecomic/" + name)
	if err != nil {
		panic(err)
	}
	return body
}

// templecomicSession points the HTTP session at a fresh fake site
func templecomicSession(t *testing.T, fake *templecomicFake) {
	t.Helper()
	mhttp.SetRoundTripper(batcaveRoundTripper{fake})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })
}

// templecomicBrowser stubs the browser calls, recording each one
type templecomicBrowser struct {
	calls []string
}

// stubTemplecomicBrowser replaces the browser seams for the test
func stubTemplecomicBrowser(t *testing.T) *templecomicBrowser {
	t.Helper()
	b := &templecomicBrowser{}
	series := string(templecomicFixture("series.html"))
	reader := string(templecomicFixture("chapter.html"))

	origHTML, origVisible := browserGetHTML, browserRequireVisible
	t.Cleanup(func() {
		browserGetHTML, browserRequireVisible = origHTML, origVisible
	})
	// the browser renders the series, or the reader, whose pages come from the API
	browserGetHTML = func(url, _ string, _ time.Duration) (string, error) {
		b.calls = append(b.calls, "html "+url)
		if strings.HasSuffix(url, "/chapter-88") {
			return reader, nil
		}
		return series, nil
	}
	browserRequireVisible = func(host string) {
		b.calls = append(b.calls, "visible "+host)
	}
	return b
}

// templecomicPageList returns the pages the chapter-images fixture lists
func templecomicPageList(t *testing.T) []string {
	t.Helper()
	var reply struct {
		Images []string `json:"images"`
	}
	if err := json.Unmarshal(templecomicFixture("chapter-images.json"), &reply); err != nil {
		t.Fatal(err)
	}
	return reply.Images
}

func TestTemplecomicPages(t *testing.T) {
	t.Run("the reply's images are the pages, asked for with the chapter's token", func(t *testing.T) {
		var asked string
		get := func(ref string) (string, error) {
			asked = ref
			return string(templecomicFixture("chapter-images.json")), nil
		}
		got, err := templecomicPages(string(templecomicFixture("chapter.html")), get)
		if err != nil {
			t.Fatalf("templecomicPages() error = %v", err)
		}
		if !strings.HasPrefix(asked, "/api/chapter-images?t=YmwtYW50aWRvdGU6") {
			t.Errorf("asked %q, want the chapter-images API with the token", asked)
		}
		want := templecomicPageList(t)
		if len(got) != len(want) {
			t.Fatalf("pages = %d, want %d", len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("page %d = %q, want %q", i+1, got[i], want[i])
			}
		}
	})

	t.Run("no images is an error", func(t *testing.T) {
		get := func(string) (string, error) { return `{"images":[]}`, nil }
		_, err := templecomicPages(string(templecomicFixture("chapter.html")), get)
		if err == nil || !strings.Contains(err.Error(), "no pages") {
			t.Errorf("templecomicPages() error = %v, want no pages", err)
		}
	})

	t.Run("a reply that isn't JSON is an error", func(t *testing.T) {
		get := func(string) (string, error) { return "<html>challenge</html>", nil }
		if _, err := templecomicPages(string(templecomicFixture("chapter.html")), get); err == nil {
			t.Error("templecomicPages() error = nil, want a decode error")
		}
	})

	t.Run("early access has no token to read", func(t *testing.T) {
		_, err := templecomicPages(string(templecomicFixture("chapter-early.html")), nil)
		if !errors.Is(err, errEarlyAccess) {
			t.Errorf("templecomicPages() error = %v, want errEarlyAccess", err)
		}
	})

	t.Run("no chapter token", func(t *testing.T) {
		html := `<html><script>self.__next_f.push([1,"nothing here"])</script></html>`
		_, err := templecomicPages(html, nil)
		if err == nil || !strings.Contains(err.Error(), "no chapter token") {
			t.Errorf("templecomicPages() error = %v, want no chapter token", err)
		}
	})
}

func TestTemplecomicPlainHTTP(t *testing.T) {
	fake := &templecomicFake{}
	templecomicSession(t, fake)
	b := stubTemplecomicBrowser(t)

	m := NewPlainHTMLBrowser(&Grabber{URL: "https://templecomic.com/comic/bl-antidote/chapter-88", link: "https://templecomic.com/comic/bl-antidote/chapter-88", Settings: &Settings{}})
	ok, err := m.Test()
	if err != nil || !ok {
		t.Fatalf("Test() = %v, %v", ok, err)
	}
	if m.URL != "https://templecomic.com/comic/bl-antidote" {
		t.Errorf("URL = %q", m.URL)
	}
	title, err := m.FetchTitle()
	if err != nil || title != "(BL) Antidote" {
		t.Errorf("FetchTitle() = %q, %v", title, err)
	}
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 || len(chapters) != 5 {
		t.Fatalf("FetchChapters() = %d chapters, errs %v; want 5", len(chapters), errs)
	}
	for _, c := range chapters {
		if locked := c.(*PlainHTMLChapter).Locked; locked != (c.GetNumber() == 99) {
			t.Errorf("chapter %v locked = %v, want only chapter 99 locked", c.GetNumber(), locked)
		}
	}

	var chap Filterable
	for _, c := range chapters {
		if c.GetNumber() == 88 {
			chap = c
		}
	}
	if chap == nil {
		t.Fatal("no chapter 88 listed")
	}
	chapter, err := m.FetchChapter(chap)
	if err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}
	want := templecomicPageList(t)
	if len(chapter.Pages) != len(want) {
		t.Fatalf("pages = %d, want %d", len(chapter.Pages), len(want))
	}
	for j, p := range chapter.Pages {
		if p.URL != want[j] {
			t.Errorf("page %d = %q, want %q", j+1, p.URL, want[j])
		}
		if got := p.Headers["Accept"]; got != "image/*,*/*;q=0.8" {
			t.Errorf("page %d Accept = %q", j+1, got)
		}
		if got := p.Headers["Sec-Fetch-Dest"]; got != "image" {
			t.Errorf("page %d Sec-Fetch-Dest = %q", j+1, got)
		}
	}
	if fake.apiReferer != "https://templecomic.com/comic/bl-antidote/chapter-88" {
		t.Errorf("API Referer = %q, want the reader", fake.apiReferer)
	}

	if len(b.calls) != 0 {
		t.Errorf("browser calls = %v, want none", b.calls)
	}
	if browser.NeedsVisible("https://templecomic.com/comic/bl-antidote") {
		t.Error("templecomic.com needs a visible window before any fallback")
	}
}

func TestTemplecomicFallsBackToBrowser(t *testing.T) {
	seriesURL := "https://templecomic.com/comic/bl-antidote"
	chapterURL := seriesURL + "/chapter-88"

	t.Run("challenge everywhere", func(t *testing.T) {
		templecomicSession(t, &templecomicFake{challenge: true})
		b := stubTemplecomicBrowser(t)

		m := NewPlainHTMLBrowser(&Grabber{URL: chapterURL, link: chapterURL, Settings: &Settings{}})
		if ok, err := m.Test(); err != nil || !ok {
			t.Fatalf("Test() = %v, %v", ok, err)
		}
		chap := &PlainHTMLChapter{Chapter: Chapter{Number: 88, Title: "Chapter 88"}, URL: chapterURL}
		chapter, err := m.FetchChapter(chap)
		if err != nil {
			t.Fatalf("FetchChapter() error = %v", err)
		}
		if want := templecomicPageList(t); len(chapter.Pages) != len(want) {
			t.Fatalf("pages = %d, want %d", len(chapter.Pages), len(want))
		}
		if got := chapter.Pages[0].Headers["Accept"]; got != "image/*,*/*;q=0.8" {
			t.Errorf("page Accept = %q", got)
		}
		// the series falls back first, then the reader declares and scrolls again
		want := []string{
			"visible templecomic.com", "visible templetoons.com", "html " + seriesURL,
			"visible templecomic.com", "visible templetoons.com", "html " + chapterURL,
		}
		if strings.Join(b.calls, "|") != strings.Join(want, "|") {
			t.Errorf("browser calls = %v, want %v", b.calls, want)
		}
	})

	t.Run("reader challenge", func(t *testing.T) {
		templecomicSession(t, &templecomicFake{chapterChallenge: true})
		b := stubTemplecomicBrowser(t)

		m := NewPlainHTMLBrowser(&Grabber{URL: seriesURL, link: seriesURL, Settings: &Settings{}})
		if ok, err := m.Test(); err != nil || !ok {
			t.Fatalf("Test() = %v, %v", ok, err)
		}
		if len(b.calls) != 0 {
			t.Fatalf("Test() used the browser: %v", b.calls)
		}
		if _, err := m.FetchChapter(&PlainHTMLChapter{Chapter: Chapter{Number: 88}, URL: chapterURL}); err != nil {
			t.Fatalf("FetchChapter() error = %v", err)
		}
		if !strings.Contains(strings.Join(b.calls, "|"), "html "+chapterURL) {
			t.Errorf("browser calls = %v, want the reader rendered", b.calls)
		}
		if !strings.Contains(strings.Join(b.calls, "|"), "visible templecomic.com") {
			t.Errorf("browser calls = %v, want templecomic.com declared visible", b.calls)
		}
	})

	t.Run("an empty reply fails rather than packing nothing", func(t *testing.T) {
		templecomicSession(t, &templecomicFake{noImages: true})
		b := stubTemplecomicBrowser(t)

		m := NewPlainHTMLBrowser(&Grabber{URL: seriesURL, link: seriesURL, Settings: &Settings{}})
		if ok, err := m.Test(); err != nil || !ok {
			t.Fatalf("Test() = %v, %v", ok, err)
		}
		_, err := m.FetchChapter(&PlainHTMLChapter{Chapter: Chapter{Number: 88}, URL: chapterURL})
		if err == nil || !strings.Contains(err.Error(), "no pages") {
			t.Errorf("FetchChapter() error = %v, want no pages", err)
		}
		if !strings.Contains(strings.Join(b.calls, "|"), "html "+chapterURL) {
			t.Errorf("browser calls = %v, want the reader rendered", b.calls)
		}
	})
}

// a short series lists its chapters as cards, not the "All chapters" nav
func TestTemplecomicShortSeries(t *testing.T) {
	seriesURL := "https://templecomic.com/comic/a-wolf-has-appeared"

	t.Run("the cards list each chapter with its name only", func(t *testing.T) {
		templecomicSession(t, &templecomicFake{})
		stubTemplecomicBrowser(t)

		m := NewPlainHTMLBrowser(&Grabber{URL: seriesURL, link: seriesURL, Settings: &Settings{}})
		if ok, err := m.Test(); err != nil || !ok {
			t.Fatalf("Test() = %v, %v", ok, err)
		}
		chapters, errs := m.FetchChapters()
		if len(errs) > 0 || len(chapters) != 6 {
			t.Fatalf("FetchChapters() = %d chapters, errs %v; want 6", len(chapters), errs)
		}
		// the dash-form link names 77.5; the early-access card is locked, with no title
		want := map[float64]string{45: "Special Side Story 15", 77.5: "Regular Hiatus Christmas Special", 5: "", 4: "", 3: "", 2: ""}
		for _, c := range chapters {
			title, ok := want[c.GetNumber()]
			if !ok {
				t.Errorf("chapter %v listed, want %v", c.GetNumber(), want)
				continue
			}
			if got := c.(*PlainHTMLChapter).Title; got != title {
				t.Errorf("chapter %v title = %q, want %q", c.GetNumber(), got, title)
			}
			if locked := c.(*PlainHTMLChapter).Locked; locked != (c.GetNumber() == 5) {
				t.Errorf("chapter %v locked = %v, want only chapter 5 locked", c.GetNumber(), locked)
			}
		}
	})

	t.Run("a pasted chapter link names its series and release", func(t *testing.T) {
		templecomicSession(t, &templecomicFake{})
		stubTemplecomicBrowser(t)
		chapterURL := seriesURL + "/chapter-4"

		m := NewPlainHTMLBrowser(&Grabber{URL: chapterURL, link: chapterURL, Settings: &Settings{}})
		if ok, err := m.Test(); err != nil || !ok {
			t.Fatalf("Test() = %v, %v", ok, err)
		}
		if m.URL != seriesURL {
			t.Errorf("URL = %q, want the series", m.URL)
		}
		chapters, _ := m.FetchChapters()
		var four *PlainHTMLChapter
		for _, c := range chapters {
			if c.GetNumber() == 4 {
				four = c.(*PlainHTMLChapter)
			}
		}
		if four == nil {
			t.Fatal("chapter 4 not listed")
		}
		if got := m.LinkedID(); got != four.ID {
			t.Errorf("LinkedID() = %q, want chapter 4's %q", got, four.ID)
		}
		chapter, err := m.FetchChapter(four)
		if err != nil {
			t.Fatalf("FetchChapter() error = %v", err)
		}
		if len(chapter.Pages) != len(templecomicPageList(t)) {
			t.Errorf("pages = %d, want %d", len(chapter.Pages), len(templecomicPageList(t)))
		}
	})

	t.Run("early access is not tried in the browser", func(t *testing.T) {
		templecomicSession(t, &templecomicFake{})
		b := stubTemplecomicBrowser(t)

		m := NewPlainHTMLBrowser(&Grabber{URL: seriesURL, link: seriesURL, Settings: &Settings{}})
		if ok, err := m.Test(); err != nil || !ok {
			t.Fatalf("Test() = %v, %v", ok, err)
		}
		_, err := m.FetchChapter(&PlainHTMLChapter{Chapter: Chapter{Number: 5}, URL: seriesURL + "/chapter-5"})
		if !errors.Is(err, errEarlyAccess) {
			t.Errorf("FetchChapter() error = %v, want errEarlyAccess", err)
		}
		if len(b.calls) != 0 {
			t.Errorf("browser calls = %v, want none", b.calls)
		}
	})
}
