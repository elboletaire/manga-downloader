// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"testing"

	mhttp "github.com/elboletaire/manga-downloader/http"
)

// sushiscan.net has no grabber of its own: PlainHTML's themesia entry reads it

// sushiscanRT serves the given fixtures by URL and answers 403 to anything else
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

func sushiscanSite(t *testing.T, pasted string, routes sushiscanRT) *PlainHTML {
	t.Helper()
	mhttp.SetRoundTripper(routes)
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })
	site, errs := NewSite(pasted, &Settings{})
	m, ok := site.(*PlainHTML)
	if !ok {
		t.Fatalf("NewSite(%s) = %T, %v, want *PlainHTML", pasted, site, errs)
	}
	return m
}

func TestSushiscanIdentify(t *testing.T) {
	const series = "https://sushiscan.net/catalogue/berserk/"
	routes := sushiscanRT{
		series: "series.html",
		"https://sushiscan.net/berserk-chapitre-383/": "chapter.html",
		"https://sushiscan.net/berserk-volume-42/":    "volume.html",
		"http://sushiscan.net/catalogue/berserk/":     "series.html",
	}
	for _, pasted := range []string{
		series,
		"https://sushiscan.net/berserk-chapitre-383/",
		"https://sushiscan.net/berserk-volume-42/",
		// the image host 403s an http Referer, so it takes the listing's origin
		"http://sushiscan.net/catalogue/berserk/",
	} {
		t.Run(pasted, func(t *testing.T) {
			m := sushiscanSite(t, pasted, routes)
			if m.URL != series {
				t.Errorf("URL = %q, want %q", m.URL, series)
			}
		})
	}
}

// its listing holds whole volumes ("Volume 42") where a chapter would be: the
// row is that volume, and its number is the volume
func TestSushiscanChaptersAndPages(t *testing.T) {
	m := sushiscanSite(t, "https://sushiscan.net/catalogue/berserk/", sushiscanRT{
		"https://sushiscan.net/catalogue/berserk/":    "series.html",
		"https://sushiscan.net/berserk-chapitre-383/": "chapter.html",
	})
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
}

func TestSushiscanLinkRoundTrip(t *testing.T) {
	linkRoundTrip(t, func(g *Grabber) Site { return NewPlainHTML(g) }, map[string]string{
		"https://sushiscan.net/catalogue/berserk/":    "sushiscan/series.html",
		"https://sushiscan.net/catalogue/berserk":     "sushiscan/series.html",
		"https://sushiscan.net/berserk-chapitre-383/": "sushiscan/chapter.html",
		"https://sushiscan.net/berserk-volume-42/":    "sushiscan/volume.html",
		"https://sushiscan.net/berserk-volume-42":     "sushiscan/volume.html",
	}, []linkCase{
		{link: "https://sushiscan.net/catalogue/berserk/", wantID: ""},
		{link: "https://sushiscan.net/catalogue/berserk", wantID: ""},
		{link: "https://sushiscan.net/berserk-chapitre-383/", wantID: "/berserk-chapitre-383/"},
		{link: "https://sushiscan.net/berserk-chapitre-383/?x=1", wantID: "/berserk-chapitre-383/"},
		{link: "https://sushiscan.net/berserk-volume-42/#top", wantID: "/berserk-volume-42/"},
		{link: "https://sushiscan.net/berserk-volume-42", wantID: "/berserk-volume-42/"},
	})
}
