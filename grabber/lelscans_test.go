// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// lelScansReaderPage is a reader page whose JSON block lists pages pages of a
// chapter, the way the site writes it
func lelScansReaderPage(pages int) string {
	var list strings.Builder
	for n := 1; n <= pages; n++ {
		if n > 1 {
			list.WriteString(",")
		}
		fmt.Fprintf(&list, `{"n":%d,"src":"/mangas/one-piece/1100/%02d.jpg"}`, n, n-1)
	}
	return fmt.Sprintf(`<html><body><h1 class="hero-title">One Piece</h1>
		<script type="application/json" id="reader-data">{"chapter":"1100","pages":[%s]}</script>
		</body></html>`, list.String())
}

func TestLelScansTest(t *testing.T) {
	cases := map[string]bool{
		"https://lelscan.net/one-piece/":                    true,
		"https://lelscan.net/lecture-en-ligne-one-piece":    true,
		"https://www.lelscan.net/one-piece/chapitre-1202/2": true,
		"https://lelscanfr.com/manga/one-piece":             false,
		"https://example.com/one-piece/":                    false,
	}
	for url, want := range cases {
		got, err := NewLelScans(&Grabber{URL: url}).Test()
		if err != nil {
			t.Fatalf("Test(%q) error = %v", url, err)
		}
		if got != want {
			t.Errorf("Test(%q) = %v, want %v", url, got, want)
		}
	}
}

func TestLelScansFetchChapters(t *testing.T) {
	series := `<html><body><h1 class="hero-title">One Piece</h1>
		<ol class="chap-list" id="chap-list">
		<li class="chap" data-c="1202"><a href="/one-piece/chapitre-1202/"><span class="chap-num">Chapitre 1202</span></a></li>
		<li class="chap is-extra" data-c="1000.5"><a href="/one-piece/chapitre-1000.5/"><span class="chap-num">Chapitre 1000.5</span></a></li>
		<li class="chap is-extra" data-c="680"><a href="/one-piece/chapitre-680/"><span class="chap-num">Chapitre 680</span></a></li>
		</ol></body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/one-piece/" {
			_, _ = w.Write([]byte(series))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	m := NewLelScans(&Grabber{URL: srv.URL + "/one-piece/"})
	if title, err := m.FetchTitle(); err != nil || title != "One Piece" {
		t.Errorf("FetchTitle() = %q, %v, want One Piece", title, err)
	}
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors = %v", errs)
	}
	if len(chapters) != 3 {
		t.Fatalf("FetchChapters() = %d chapters, want 3", len(chapters))
	}
	if c := chapters[1].(*LelScansChapter); c.GetNumber() != 1000.5 || c.ID != "/one-piece/chapitre-1000.5/" || c.URL != srv.URL+"/one-piece/chapitre-1000.5/" {
		t.Errorf("chapter 1000.5 = {number %v, ID %q, URL %q}", c.GetNumber(), c.ID, c.URL)
	}
}

func TestLelScansFetchChapter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/one-piece/chapitre-1100/" {
			_, _ = w.Write([]byte(lelScansReaderPage(3)))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	listed := &LelScansChapter{
		Chapter: Chapter{Number: 1100, Title: "Chapter 1100", ID: "/one-piece/chapitre-1100/"},
		URL:     srv.URL + "/one-piece/chapitre-1100/",
	}
	chapter, err := NewLelScans(&Grabber{URL: srv.URL + "/one-piece/"}).FetchChapter(listed)
	if err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}
	if len(chapter.Pages) != 3 {
		t.Fatalf("FetchChapter() pages = %d, want 3", len(chapter.Pages))
	}
	if got := chapter.Pages[2].URL; got != srv.URL+"/mangas/one-piece/1100/02.jpg" {
		t.Errorf("page 3 URL = %q", got)
	}
}

func TestLelScansResolveSeriesURL(t *testing.T) {
	cases := map[string]string{
		"https://lelscan.net/one-piece/chapitre-1202/":      "https://lelscan.net/one-piece/",
		"https://www.lelscan.net/one-piece/chapitre-1202/2": "https://www.lelscan.net/one-piece/",
		"https://lelscan.net/scan-one-piece/1100":           "https://lelscan.net/one-piece/",
		"https://lelscan.net/one-piece/":                    "https://lelscan.net/one-piece/",
	}
	for link, want := range cases {
		m := NewLelScans(&Grabber{URL: link})
		if err := m.resolveSeriesURL(); err != nil {
			t.Fatalf("resolveSeriesURL(%q) error = %v", link, err)
		}
		if m.URL != want {
			t.Errorf("resolveSeriesURL(%q) URL = %q, want %q", link, m.URL, want)
		}
	}
}

func TestLelScansLinkedID(t *testing.T) {
	cases := map[string]string{
		"https://lelscan.net/one-piece/chapitre-1202/":              "/one-piece/chapitre-1202/",
		"https://lelscan.net/one-piece/chapitre-1202":               "/one-piece/chapitre-1202/",
		"https://lelscan.net/one-piece/chapitre-1202/2":             "/one-piece/chapitre-1202/",
		"https://www.lelscan.net/one-piece/chapitre-1000.5/3?x=1#p": "/one-piece/chapitre-1000.5/",
		"https://lelscan.net/scan-one-piece/1200/3":                 "/one-piece/chapitre-1200/",
		"https://lelscan.net/one-piece/":                            "",
		"https://lelscan.net/lecture-en-ligne-one-piece":            "",
	}
	for link, want := range cases {
		if got := NewLelScans(&Grabber{URL: link}).LinkedID(); got != want {
			t.Errorf("LinkedID(%q) = %q, want %q", link, got, want)
		}
	}
}

// TestLelScansLinkRoundTrip lands pasted chapter links, pages and decimal
// chapters on the chapter they name, against the site's series page
func TestLelScansLinkRoundTrip(t *testing.T) {
	const series = "https://lelscan.net/one-piece/"
	fixtures := map[string]string{
		series:                               "lelscans/series.html",
		"https://www.lelscan.net/one-piece/": "lelscans/series.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewLelScans(g) }, fixtures, []linkCase{
		{link: "https://lelscan.net/one-piece/chapitre-1202/", wantID: "/one-piece/chapitre-1202/"},
		{link: "https://lelscan.net/one-piece/chapitre-1202", wantID: "/one-piece/chapitre-1202/"},
		{link: "https://lelscan.net/one-piece/chapitre-1202/2", wantID: "/one-piece/chapitre-1202/"},
		{link: "https://www.lelscan.net/one-piece/chapitre-1000.5/?x=1#p", wantID: "/one-piece/chapitre-1000.5/"},
		{link: "https://lelscan.net/scan-one-piece/1201", wantID: "/one-piece/chapitre-1201/"},
		{link: series, wantID: ""},
	})
}
