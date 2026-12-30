// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"errors"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/browser"
	mhttp "github.com/elboletaire/manga-downloader/http"
)

const (
	manhuatopSeries     = "https://manhuatop.org/manhua/infinite-evolution-starting-from-zero/"
	manhuatopSeriesBare = "https://manhuatop.org/manhua/infinite-evolution-starting-from-zero"
	manhuatopChapter    = "https://manhuatop.org/manhua/infinite-evolution-starting-from-zero/chapter-154/"
)

// manhuatopFixtures maps the listing's pages to their fixtures, under the series
// URL with and without its slash: the site 308s the slashless form, which a chapter
// link's rebuilt series URL is, and a client follows it to the same page
func manhuatopFixtures() map[string]string {
	pages := map[string]string{
		"?tab=chapters":                "series.html",
		"?chapter_page=2&tab=chapters": "series-2.html",
		"?chapter_page=3&tab=chapters": "series-3.html",
		"?chapter_page=4&tab=chapters": "series-empty.html",
	}
	fixtures := map[string]string{}
	for query, name := range pages {
		fixtures[manhuatopSeries+query] = "manhuatop/" + name
		fixtures[manhuatopSeriesBare+query] = "manhuatop/" + name
	}
	return fixtures
}

// manhuatopRT serves fixtures by URL. A URL mapped to "" answers 503, the way a
// failing page does, "404" answers 404, and any other URL 403s, as a challenge does.
type manhuatopRT map[string]string

func (rt manhuatopRT) RoundTrip(req *nethttp.Request) (*nethttp.Response, error) {
	rec := httptest.NewRecorder()
	name, ok := rt[req.URL.String()]
	switch {
	case !ok:
		rec.WriteHeader(nethttp.StatusForbidden)
	case name == "":
		rec.WriteHeader(nethttp.StatusServiceUnavailable)
	case name == "404":
		rec.WriteHeader(nethttp.StatusNotFound)
	default:
		body, err := os.ReadFile("testdata/linked/" + name)
		if err != nil {
			return nil, err
		}
		rec.Write(body)
	}
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// manhuatopBrowser stubs the browser seams, recording each call. It renders the
// series' listing for a listing URL and the reader for any other page.
type manhuatopBrowser struct {
	calls []string
}

// stubManhuatopBrowser replaces the browser seams for the test
func stubManhuatopBrowser(t *testing.T) *manhuatopBrowser {
	t.Helper()
	b := &manhuatopBrowser{}
	origHTML, origScroll, origVisible := browserGetHTML, browserGetHTMLWithScroll, browserRequireVisible
	t.Cleanup(func() {
		browserGetHTML, browserGetHTMLWithScroll, browserRequireVisible = origHTML, origScroll, origVisible
	})
	browserGetHTML = func(rawURL, _ string, _ time.Duration) (string, error) {
		b.calls = append(b.calls, "html "+rawURL)
		name := "reader.html"
		if strings.Contains(rawURL, "tab=chapters") {
			name = "series.html"
		}
		body, err := os.ReadFile("testdata/linked/manhuatop/" + name)
		return string(body), err
	}
	browserGetHTMLWithScroll = func(rawURL, _ string, _ browser.Scroll, _ time.Duration) (string, error) {
		b.calls = append(b.calls, "scroll "+rawURL)
		return "", errors.New("manhuatop has no scrolling reader")
	}
	browserRequireVisible = func(host string) {
		b.calls = append(b.calls, "visible "+host)
	}
	return b
}

// manhuatopSite identifies the pasted link over the routes, with no browser
func manhuatopSite(t *testing.T, pasted string, routes manhuatopRT) *PlainHTMLBrowser {
	t.Helper()
	mhttp.SetRoundTripper(routes)
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })
	site, errs := NewSite(pasted, &Settings{})
	m, ok := site.(*PlainHTMLBrowser)
	if !ok {
		t.Fatalf("NewSite(%s) = %T, %v, want *PlainHTMLBrowser", pasted, site, errs)
	}
	return m
}

// TestManhuatopWalksListingPages reads every page of the listing over plain HTTP
// until one has no rows: 3 + 2 + 1 chapters, the empty page ending the walk
func TestManhuatopWalksListingPages(t *testing.T) {
	b := stubManhuatopBrowser(t)
	m := manhuatopSite(t, manhuatopSeries, manhuatopFixtures())
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 || len(chapters) != 6 {
		t.Fatalf("FetchChapters() = %d chapters, %v, want 6", len(chapters), errs)
	}
	if last := chapters[5].(*PlainHTMLChapter).URL; !strings.HasSuffix(last, "/chapter-56/") {
		t.Errorf("last chapter URL = %q, want chapter 56", last)
	}
	if len(b.calls) != 0 {
		t.Errorf("browser calls = %v, want none", b.calls)
	}
}

// TestManhuatopFailingLaterPage keeps a later page's failure an error, never a
// list cut short at the page before it
func TestManhuatopFailingLaterPage(t *testing.T) {
	stubManhuatopBrowser(t)
	routes := manhuatopFixtures()
	for url := range routes {
		if strings.Contains(url, "chapter_page=3") {
			routes[url] = ""
		}
	}
	m := manhuatopSite(t, manhuatopSeries, routes)
	if _, errs := m.FetchChapters(); len(errs) == 0 {
		t.Fatal("FetchChapters() = no errors, want the failing page 3 reported")
	}
}

// TestManhuatopShortListing fails a walk that ends early, whether the page after
// the last one read answers 200 with no rows or 404: the first page states 6 chapters
func TestManhuatopShortListing(t *testing.T) {
	for name, answer := range map[string]string{"empty page": "manhuatop/series-empty.html", "404": "404"} {
		t.Run(name, func(t *testing.T) {
			stubManhuatopBrowser(t)
			routes := manhuatopFixtures()
			for url := range routes {
				if strings.Contains(url, "chapter_page=3") {
					routes[url] = answer
				}
			}
			m := manhuatopSite(t, manhuatopSeries, routes)
			chapters, errs := m.FetchChapters()
			if len(errs) == 0 {
				t.Fatalf("FetchChapters() = %d chapters, no errors; want the short list reported", len(chapters))
			}
		})
	}
}

// TestManhuatopPages reads the reader's pages, and fails a set shorter than its pageCount
func TestManhuatopPages(t *testing.T) {
	body, err := os.ReadFile("testdata/linked/manhuatop/reader.html")
	if err != nil {
		t.Fatal(err)
	}
	pages, err := manhuatopPages(string(body), nil)
	if err != nil {
		t.Fatalf("manhuatopPages() error = %v", err)
	}
	want := []string{
		"https://s3.manhuatop.org/manga_8a8dabaf0c91101a1c329d5e69777a9b/chapter_0/ch_0_1.jpg",
		"https://s3.manhuatop.org/manga_8a8dabaf0c91101a1c329d5e69777a9b/chapter_0/ch_0_2.jpg",
		"https://s3.manhuatop.org/manga_8a8dabaf0c91101a1c329d5e69777a9b/chapter_0/ch_0_3.jpg",
	}
	if strings.Join(pages, "\n") != strings.Join(want, "\n") {
		t.Errorf("manhuatopPages() = %q, want %q", pages, want)
	}

	// a payload that counts five pages over three figures is a short set
	short := strings.Replace(string(body), `\"pageCount\":3`, `\"pageCount\":5`, 1)
	if _, err := manhuatopPages(short, nil); err == nil {
		t.Error("manhuatopPages() on 3 of 5 pages = no error, want one")
	}
}

// TestManhuatopFallsBackToBrowser: a challenge on the plain requests renders the
// page in the visible browser instead
func TestManhuatopFallsBackToBrowser(t *testing.T) {
	t.Run("series challenged", func(t *testing.T) {
		b := stubManhuatopBrowser(t)
		m := manhuatopSite(t, manhuatopSeries, manhuatopRT{})
		if want := "visible manhuatop.org|html " + manhuatopSeries + "?tab=chapters"; strings.Join(b.calls, "|") != want {
			t.Errorf("browser calls = %v, want %s", b.calls, want)
		}
		if m.URL != manhuatopSeries+"?tab=chapters" {
			t.Errorf("URL = %q, want the series listing", m.URL)
		}
	})

	t.Run("reader challenged", func(t *testing.T) {
		b := stubManhuatopBrowser(t)
		m := manhuatopSite(t, manhuatopSeries, manhuatopFixtures())
		chapters, errs := m.FetchChapters()
		if len(errs) > 0 || len(chapters) != 6 {
			t.Fatalf("FetchChapters() = %d chapters, %v, want 6", len(chapters), errs)
		}
		chap, err := m.FetchChapter(chapters[0])
		if err != nil || len(chap.Pages) != 3 {
			t.Fatalf("FetchChapter() = %v, %v, want 3 pages", chap, err)
		}
		if n := len(b.calls); n == 0 || !strings.HasPrefix(b.calls[n-1], "html ") {
			t.Errorf("browser calls = %v, want the reader rendered", b.calls)
		}
	})

	t.Run("on a phone", func(t *testing.T) {
		stubManhuatopBrowser(t)
		browserGetHTML = func(string, string, time.Duration) (string, error) { return "", browser.ErrMobileNoBrowser }
		mhttp.SetRoundTripper(manhuatopRT{})
		t.Cleanup(func() { mhttp.SetRoundTripper(nil) })
		_, errs := NewSite(manhuatopSeries, &Settings{})
		joined := errors.Join(errs...)
		if !errors.Is(joined, browser.ErrMobileNoBrowser) {
			t.Errorf("NewSite() errors = %v, want ErrMobileNoBrowser", errs)
		}
		if !strings.Contains(joined.Error(), "plain HTTP") {
			t.Errorf("NewSite() error = %q, want the plain HTTP reason", joined)
		}
	})
}

// TestManhuatopPastedChapter finds the series from a pasted chapter link over
// plain HTTP, listed with its tab, without the browser
func TestManhuatopPastedChapter(t *testing.T) {
	b := stubManhuatopBrowser(t)
	m := manhuatopSite(t, manhuatopChapter, manhuatopFixtures())
	if want := manhuatopSeriesBare + "?tab=chapters"; m.URL != want {
		t.Errorf("URL = %q, want %q", m.URL, want)
	}
	if len(b.calls) != 0 {
		t.Errorf("browser calls = %v, want none", b.calls)
	}
}

func TestManhuatopLinkRoundTrip(t *testing.T) {
	linkRoundTrip(t, func(g *Grabber) Site { return NewPlainHTMLBrowser(g) }, manhuatopFixtures(), []linkCase{
		{link: manhuatopSeries, wantID: ""},
		{link: manhuatopChapter, wantID: "/manhua/infinite-evolution-starting-from-zero/chapter-154/"},
		{link: manhuatopChapter + "?x=1", wantID: "/manhua/infinite-evolution-starting-from-zero/chapter-154/"},
	})
}
