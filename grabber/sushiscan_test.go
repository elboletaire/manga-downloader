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

// sushiscanPaths names the fixture each sushiscan page URL serves, for the browser stub
var sushiscanPaths = map[string]string{
	"https://sushiscan.net/catalogue/berserk/":    "series.html",
	"https://sushiscan.net/berserk-chapitre-383/": "chapter.html",
	"https://sushiscan.net/berserk-volume-42/":    "volume.html",
}

// sushiscanRT serves the given fixtures by URL and answers 403 to anything else,
// as a challenge does to a plain request
type sushiscanRT map[string]string

func (rt sushiscanRT) RoundTrip(req *nethttp.Request) (*nethttp.Response, error) {
	rec := httptest.NewRecorder()
	name, ok := rt[req.URL.String()]
	if !ok {
		rec.WriteHeader(nethttp.StatusForbidden)
	} else if body, err := os.ReadFile("testdata/linked/sushiscan/" + name); err != nil {
		return nil, err
	} else {
		rec.Write(body)
	}
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// sushiscanBrowser stubs the browser seams, recording each call and answering
// with the fixture of the URL
type sushiscanBrowser struct {
	calls []string
}

// stubSushiscanBrowser replaces the browser seams for the test
func stubSushiscanBrowser(t *testing.T) *sushiscanBrowser {
	t.Helper()
	b := &sushiscanBrowser{}
	origHTML, origScroll, origVisible := browserGetHTML, browserGetHTMLWithScroll, browserRequireVisible
	t.Cleanup(func() {
		browserGetHTML, browserGetHTMLWithScroll, browserRequireVisible = origHTML, origScroll, origVisible
	})
	browserGetHTML = func(rawURL, _ string, _ time.Duration) (string, error) {
		b.calls = append(b.calls, "html "+rawURL)
		name, ok := sushiscanPaths[rawURL]
		if !ok {
			return "", errors.New("no browser fixture for " + rawURL)
		}
		// the rendered reader has its page image in #readerarea, which the plain fixture leaves empty
		body := strings.Replace(sushiscanFixture(t, name), `<div id="readerarea"></div>`, `<div id="readerarea"><img src="https://c.sushiscan.net/p/1.webp"></div>`, 1)
		return body, nil
	}
	browserGetHTMLWithScroll = func(rawURL, _ string, _ browser.Scroll, _ time.Duration) (string, error) {
		b.calls = append(b.calls, "scroll "+rawURL)
		return "", errors.New("sushiscan has no scrolling reader")
	}
	browserRequireVisible = func(host string) {
		b.calls = append(b.calls, "visible "+host)
	}
	return b
}

// sushiscanFixture reads a file from testdata/linked/sushiscan
func sushiscanFixture(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile("testdata/linked/sushiscan/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// sushiscanSite identifies the pasted link over the routes, with no browser
func sushiscanSite(t *testing.T, pasted string, routes sushiscanRT) *PlainHTMLBrowser {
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

// sushiscanPlain serves every sushiscan fixture over plain HTTP
var sushiscanPlain = sushiscanRT{
	"https://sushiscan.net/catalogue/berserk/":    "series.html",
	"http://sushiscan.net/catalogue/berserk/":     "series.html",
	"http://www.sushiscan.net/catalogue/berserk/": "series.html",
	"https://sushiscan.net/berserk-chapitre-383/": "chapter.html",
	"https://sushiscan.net/berserk-volume-42/":    "volume.html",
}

func TestSushiscanIdentify(t *testing.T) {
	const series = "https://sushiscan.net/catalogue/berserk/"
	for _, pasted := range []string{
		series,
		"https://sushiscan.net/berserk-chapitre-383/",
		"https://sushiscan.net/berserk-volume-42/",
		// the image host 403s an http or www. Referer, so it takes the listing's origin
		"http://sushiscan.net/catalogue/berserk/",
		"http://www.sushiscan.net/catalogue/berserk/",
	} {
		t.Run(pasted, func(t *testing.T) {
			b := stubSushiscanBrowser(t)
			m := sushiscanSite(t, pasted, sushiscanPlain)
			if m.URL != series {
				t.Errorf("URL = %q, want %q", m.URL, series)
			}
			if len(b.calls) != 0 {
				t.Errorf("browser calls = %v, want none", b.calls)
			}
		})
	}
}

// its listing holds whole volumes ("Volume 42") where a chapter would be: the
// row is that volume, and its number is the volume
func TestSushiscanChaptersAndPages(t *testing.T) {
	b := stubSushiscanBrowser(t)
	m := sushiscanSite(t, "https://sushiscan.net/catalogue/berserk/", sushiscanPlain)
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 || len(chapters) != 4 {
		t.Fatalf("FetchChapters() = %d chapters, %v, want 4", len(chapters), errs)
	}
	for i, want := range []struct {
		number float64
		volume int
	}{{383, 0}, {382, 0}, {42, 42}, {41, 41}} {
		c := chapters[i]
		if c.GetNumber() != want.number || VolumeOf(c) != want.volume {
			t.Errorf("listed %d: number %v volume %d, want %v, %d", i, c.GetNumber(), VolumeOf(c), want.number, want.volume)
		}
	}
	chapter, err := m.FetchChapter(chapters[0])
	if err != nil || len(chapter.Pages) != 3 {
		t.Fatalf("FetchChapter() = %v, %v, want 3 pages", chapter, err)
	}
	if got := chapter.Pages[0].URL; got != "https://c.sushiscan.net/wp-content/uploads95/BerserkChap383-01.webp" {
		t.Errorf("page 1 = %q", got)
	}
	if len(b.calls) != 0 {
		t.Errorf("browser calls = %v, want none", b.calls)
	}
}

// a challenge answers the plain requests, so each read falls back to the browser
func TestSushiscanFallsBackToBrowser(t *testing.T) {
	const series = "https://sushiscan.net/catalogue/berserk/"
	const chapter = "https://sushiscan.net/berserk-chapitre-383/"

	t.Run("series challenged", func(t *testing.T) {
		b := stubSushiscanBrowser(t)
		m := sushiscanSite(t, series, sushiscanRT{})
		if m.URL != series {
			t.Errorf("URL = %q, want %q", m.URL, series)
		}
		if want := "visible sushiscan.net|html " + series; strings.Join(b.calls, "|") != want {
			t.Errorf("browser calls = %v, want %s", b.calls, want)
		}
	})

	t.Run("chapter link with the series challenged", func(t *testing.T) {
		b := stubSushiscanBrowser(t)
		m := sushiscanSite(t, chapter, sushiscanRT{chapter: "chapter.html"})
		if m.URL != series {
			t.Errorf("URL = %q, want %q", m.URL, series)
		}
		if !strings.Contains(strings.Join(b.calls, "|"), "html "+chapter) {
			t.Errorf("browser calls = %v, want the chapter rendered", b.calls)
		}
	})

	t.Run("reader challenged", func(t *testing.T) {
		b := stubSushiscanBrowser(t)
		m := sushiscanSite(t, series, sushiscanRT{series: "series.html"})
		chapters, errs := m.FetchChapters()
		if len(errs) > 0 || len(chapters) == 0 {
			t.Fatalf("FetchChapters() = %d chapters, %v", len(chapters), errs)
		}
		chap, err := m.FetchChapter(chapters[0])
		if err != nil || len(chap.Pages) != 3 {
			t.Fatalf("FetchChapter() = %v, %v, want 3 pages", chap, err)
		}
		if want := "visible sushiscan.net|html " + chapter; strings.Join(b.calls, "|") != want {
			t.Errorf("browser calls = %v, want %s", b.calls, want)
		}
	})

	t.Run("on a phone", func(t *testing.T) {
		stubSushiscanBrowser(t)
		browserGetHTML = func(string, string, time.Duration) (string, error) { return "", browser.ErrMobileNoBrowser }
		mhttp.SetRoundTripper(sushiscanRT{})
		t.Cleanup(func() { mhttp.SetRoundTripper(nil) })
		if _, errs := NewSite(series, &Settings{}); !errors.Is(errors.Join(errs...), browser.ErrMobileNoBrowser) {
			t.Errorf("NewSite() errors = %v, want ErrMobileNoBrowser", errs)
		}
	})

	t.Run("reader without pages falls back", func(t *testing.T) {
		b := stubSushiscanBrowser(t)
		m := sushiscanSite(t, series, sushiscanRT{series: "series.html", chapter: "reader-empty.html"})
		chapters, _ := m.FetchChapters()
		if _, err := m.FetchChapter(chapters[0]); err != nil {
			t.Fatalf("FetchChapter() error = %v", err)
		}
		if len(b.calls) == 0 || b.calls[len(b.calls)-1] != "html "+chapter {
			t.Errorf("browser calls = %v, want the reader rendered", b.calls)
		}
	})
}

func TestSushiscanLinkRoundTrip(t *testing.T) {
	linkRoundTrip(t, func(g *Grabber) Site { return NewPlainHTMLBrowser(g) }, map[string]string{
		"https://sushiscan.net/catalogue/berserk/":    "sushiscan/series.html",
		"https://sushiscan.net/catalogue/berserk":     "sushiscan/series.html",
		"http://www.sushiscan.net/catalogue/berserk/": "sushiscan/series.html",
		"https://sushiscan.net/berserk-chapitre-383/": "sushiscan/chapter.html",
		"https://sushiscan.net/berserk-volume-42/":    "sushiscan/volume.html",
		"https://sushiscan.net/berserk-volume-42":     "sushiscan/volume.html",
	}, []linkCase{
		{link: "https://sushiscan.net/catalogue/berserk/", wantID: ""},
		{link: "https://sushiscan.net/catalogue/berserk", wantID: ""},
		{link: "http://www.sushiscan.net/catalogue/berserk/", wantID: ""},
		{link: "https://sushiscan.net/berserk-chapitre-383/", wantID: "/berserk-chapitre-383/"},
		{link: "https://sushiscan.net/berserk-chapitre-383/?x=1", wantID: "/berserk-chapitre-383/"},
		{link: "https://sushiscan.net/berserk-volume-42/#top", wantID: "/berserk-volume-42/"},
		{link: "https://sushiscan.net/berserk-volume-42", wantID: "/berserk-volume-42/"},
	})
}
