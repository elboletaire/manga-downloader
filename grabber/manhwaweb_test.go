// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// manhwaWebShell is the empty page every URL of the site answers to a browser
const manhwaWebShell = `<!DOCTYPE html><html lang="es"><head><title>ManhwaWeb - Manhwa Web</title>` +
	`<script type="module" src="/assets/index-00b5fbdf.js"></script></head><body><div id="root"></div></body></html>`

// manhwaWebTestServer answers the site's shell and the two API routes its app
// reads, under one host: the test points the API at the same server
func manhwaWebTestServer(t *testing.T, series manhwaWebSeries, readers map[string]manhwaWebReader) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/manhwa/see/"):
			if r.Header.Get("Accept") != "application/json" {
				http.Error(w, "expected the app's JSON requests", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(series)
		case strings.HasPrefix(r.URL.Path, "/chapters/see_new/"):
			reader, ok := readers[strings.TrimPrefix(r.URL.Path, "/chapters/see_new/")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(reader)
		default:
			_, _ = w.Write([]byte(manhwaWebShell))
		}
	}))
	t.Cleanup(srv.Close)

	return srv
}

func manhwaWebTestAPI(t *testing.T, srv *httptest.Server) {
	t.Helper()
	old := manhwaWebAPI
	manhwaWebAPI = srv.URL
	t.Cleanup(func() { manhwaWebAPI = old })
}

// manhwaWebRelease writes a release link, /leer/{series}-{number}_{version}
func manhwaWebRelease(series string, number string, version int) string {
	return "https://manhwaweb.com/leer/" + series + "-" + number + "_0" + string(rune('0'+version))
}

func TestManhwaWebTest(t *testing.T) {
	srv := manhwaWebTestServer(t, manhwaWebSeries{}, nil)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><head><title>Other</title></head><body><div id="root"></div></body></html>`))
	}))
	t.Cleanup(other.Close)

	cases := map[string]bool{
		srv.URL + "/manhwa/luckyguy_1686059297358":              true,
		srv.URL + "/leer/luckyguy_1686059297358-5_01":           true,
		srv.URL + "/leer_18/secret_your_mom_1679371230456-1_01": true,
		// the same shell under another title is another site
		other.URL + "/manhwa/luckyguy_1686059297358": false,
		// an unreachable page is no site
		"http://127.0.0.1:1/manhwa/luckyguy_1686059297358": false,
	}
	for url, want := range cases {
		got, err := NewManhwaWeb(&Grabber{URL: url, Settings: &Settings{}, identifyPages: newPageCache()}).Test()
		if err != nil {
			t.Fatalf("Test(%q) error = %v", url, err)
		}
		if got != want {
			t.Errorf("Test(%q) = %v, want %v", url, got, want)
		}
	}
}

func TestManhwaWebResolveSeriesURL(t *testing.T) {
	series := manhwaWebSeries{Title: "Lucky Guy"}
	srv := manhwaWebTestServer(t, series, nil)
	manhwaWebTestAPI(t, srv)

	cases := []struct {
		url  string
		want string
	}{
		{srv.URL + "/manhwa/luckyguy_1686059297358", "Lucky Guy"},
		{srv.URL + "/manhwa/luckyguy_1686059297358/", "Lucky Guy"},
		{srv.URL + "/manhwa/luckyguy_1686059297358?x=1", "Lucky Guy"},
		// the id holds hyphens and digits of its own, and a number may be decimal
		{srv.URL + "/leer/luckyguy_1686059297358-5_01", "Lucky Guy"},
		{srv.URL + "/leer_18/secret_your_mom_1679371230456-100.5_02", "Lucky Guy"},
		{srv.URL + "/leer/una-serie-2024-12_556677-13_01", "Lucky Guy"},
	}
	for _, c := range cases {
		m := NewManhwaWeb(&Grabber{URL: c.url, Settings: &Settings{}})
		if got, err := m.FetchTitle(); err != nil || got != c.want {
			t.Errorf("FetchTitle(%q) = %q, %v, want %q", c.url, got, err, c.want)
		}
	}

	// a page of the site that names no series can't be one
	m := NewManhwaWeb(&Grabber{URL: srv.URL + "/library", Settings: &Settings{}})
	if _, err := m.FetchTitle(); err == nil {
		t.Error("FetchTitle(library) error = nil, want a series not found error")
	}
}

func TestManhwaWebFetchChapters(t *testing.T) {
	series := manhwaWebSeries{
		Title: "Secret Your Mom",
		Chapters: []manhwaWebListing{
			{
				Number: 2,
				Link:   manhwaWebRelease("secret_your_mom_1679371230456", "2", 1),
				Versions: []manhwaWebVersion{
					{Link: manhwaWebRelease("secret_your_mom_1679371230456", "2", 1)},
					{Link: manhwaWebRelease("secret_your_mom_1679371230456", "2", 2), Joint: []manhwaWebGroup{
						{Name: "  Raw  Manhwa  "}, {Name: "Escaneadores S.A."},
					}},
				},
			},
			// a number with no versions is one release of its own
			{Number: 1, Link: manhwaWebRelease("secret_your_mom_1679371230456", "1", 1)},
			{Number: 100.5, Link: manhwaWebRelease("secret_your_mom_1679371230456", "100.5", 1)},
			// a release without a link is left out
			{Number: 3, Versions: []manhwaWebVersion{{}}},
		},
	}
	srv := manhwaWebTestServer(t, series, nil)
	manhwaWebTestAPI(t, srv)

	m := NewManhwaWeb(&Grabber{URL: srv.URL + "/manhwa/secret_your_mom_1679371230456", Settings: &Settings{}})
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors = %v", errs)
	}
	if len(chapters) != 4 {
		t.Fatalf("FetchChapters() = %d chapters, want 4", len(chapters))
	}

	want := []struct {
		id     string
		number float64
		groups string
	}{
		{"secret_your_mom_1679371230456-2_01", 2, ""},
		{"secret_your_mom_1679371230456-2_02", 2, "Raw Manhwa, Escaneadores S.A."},
		{"secret_your_mom_1679371230456-1_01", 1, ""},
		{"secret_your_mom_1679371230456-100.5_01", 100.5, ""},
	}
	for i, w := range want {
		c := chapters[i].(*ManhwaWebChapter)
		if c.ID != w.id || c.GetNumber() != w.number || strings.Join(c.GetGroups(), ", ") != w.groups {
			t.Errorf("chapter %d = {ID %q, number %v, groups %q}, want {%q, %v, %q}",
				i, c.ID, c.GetNumber(), c.GetGroups(), w.id, w.number, w.groups)
		}
		if c.Language != "es" || c.Title != "" {
			t.Errorf("chapter %d = language %q, title %q, want es and no title", i, c.Language, c.Title)
		}
	}
}

func TestManhwaWebFetchChapter(t *testing.T) {
	series := manhwaWebSeries{Title: "Lucky Guy", Chapters: []manhwaWebListing{
		{Number: 5, Link: manhwaWebRelease("luckyguy_1686059297358", "5", 1)},
	}}
	readers := map[string]manhwaWebReader{
		"luckyguy_1686059297358-5_01": {Images: []string{
			"https://img1mw.xyz/manhwas/luckyguy_1686059297358/chapter_5/ver_01/001.jpg",
			"https://img1mw.xyz/manhwas/luckyguy_1686059297358/chapter_5/ver_01/002.jpg",
		}},
		// a release whose pages are gone lists none
		"luckyguy_1686059297358-6_01": {},
	}
	srv := manhwaWebTestServer(t, series, readers)
	manhwaWebTestAPI(t, srv)

	m := NewManhwaWeb(&Grabber{URL: srv.URL + "/leer/luckyguy_1686059297358-5_01", Settings: &Settings{}})
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors = %v", errs)
	}

	chapter, err := m.FetchChapter(chapters[0])
	if err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}
	if chapter.PagesCount != 2 || len(chapter.Pages) != 2 {
		t.Fatalf("FetchChapter() pages = %d, want 2", len(chapter.Pages))
	}
	if chapter.Pages[0].URL != "https://img1mw.xyz/manhwas/luckyguy_1686059297358/chapter_5/ver_01/001.jpg" {
		t.Errorf("page 1 URL = %q", chapter.Pages[0].URL)
	}
	if chapter.ID != "luckyguy_1686059297358-5_01" || chapter.GetNumber() != 5 {
		t.Errorf("fetched chapter = ID %q, number %v", chapter.ID, chapter.GetNumber())
	}

	gone := &ManhwaWebChapter{Chapter: Chapter{Number: 6, ID: "luckyguy_1686059297358-6_01", Label: Label{Style: LabelNumbered}}}
	if _, err := m.FetchChapter(gone); err == nil {
		t.Error("FetchChapter(a release with no pages) error = nil, want an error")
	}
}

func TestManhwaWebLinkedID(t *testing.T) {
	series := manhwaWebSeries{Title: "Lucky Guy", Chapters: []manhwaWebListing{
		{Number: 5, Link: manhwaWebRelease("luckyguy_1686059297358", "5", 1)},
	}}
	srv := manhwaWebTestServer(t, series, nil)
	manhwaWebTestAPI(t, srv)

	cases := map[string]string{
		srv.URL + "/manhwa/luckyguy_1686059297358":                                                    "",
		srv.URL + "/leer/luckyguy_1686059297358-5_01":                                                 "luckyguy_1686059297358-5_01",
		srv.URL + "/leer/luckyguy_1686059297358-5_01/":                                                "luckyguy_1686059297358-5_01",
		srv.URL + "/leer/luckyguy_1686059297358-5_01?x=1":                                             "luckyguy_1686059297358-5_01",
		srv.URL + "/leer/luckyguy_1686059297358-5_01#frag":                                            "luckyguy_1686059297358-5_01",
		"https://www." + strings.TrimPrefix(srv.URL, "http://") + "/leer/luckyguy_1686059297358-5_01": "luckyguy_1686059297358-5_01",
		// a release the listing lacks names nothing
		srv.URL + "/leer/luckyguy_1686059297358-6_01": "",
	}
	for url, want := range cases {
		m := NewManhwaWeb(&Grabber{URL: url, Settings: &Settings{}})
		if _, errs := m.FetchChapters(); len(errs) > 0 {
			t.Fatalf("FetchChapters(%q) errors = %v", url, errs)
		}
		if got := m.LinkedID(); got != want {
			t.Errorf("LinkedID(%q) = %q, want %q", url, got, want)
		}
	}

	// before the listing is read nothing is named
	m := NewManhwaWeb(&Grabber{URL: srv.URL + "/leer/luckyguy_1686059297358-5_01", Settings: &Settings{}})
	if got := m.LinkedID(); got != "" {
		t.Errorf("LinkedID() before FetchChapters = %q, want \"\"", got)
	}
}
