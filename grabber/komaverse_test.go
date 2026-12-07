// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// komaVerseShell is the page every URL of a KomaVerse site answers with: an
// empty root the app fills, and the theme script every page carries
const komaVerseShell = `<html lang="id"><head><script>localStorage.getItem('komaverse_theme')</script></head><body><div id="root"></div></body></html>`

// komaVerseSeriesJSON is the API's answer for mom-eat-first, newest first
const komaVerseSeriesJSON = `{"series":{"title":"Mom Eat First"},"chapters":[` +
	`{"chapter_number":"141 End","title":"Mom Eat First Chapter 141 End"},` +
	`{"chapter_number":"62 Fix","title":"Mom Eat First Chapter 62"},` +
	`{"chapter_number":"1","title":"Mom Eat First Chapter 1"},` +
	`{"chapter_number":"Oneshot","title":"Mom Eat First Oneshot"}]}`

// komaVerseTestServer answers the shell and the two API routes the app reads,
// under one host, which the grabber's API calls use too
func komaVerseTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/series/mom-eat-first":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(komaVerseSeriesJSON))
		case r.URL.EscapedPath() == "/api/read/mom-eat-first/62%20Fix":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"chapter":{"images":["https://cdn.uqni.net/images/105/mom-eat-first/chapter-62/00.jpg","https://cdn.uqni.net/images/105/mom-eat-first/chapter-62/01.jpg"]}}`))
		case r.URL.EscapedPath() == "/api/read/mom-eat-first/1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"chapter":{"images":[]}}`))
		case strings.HasPrefix(r.URL.Path, "/manga/"), strings.HasPrefix(r.URL.Path, "/read/"):
			_, _ = w.Write([]byte(komaVerseShell))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	return srv
}

func TestKomaVerseTest(t *testing.T) {
	srv := komaVerseTestServer(t)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><head><title>Other</title></head><body><div id="root"></div></body></html>`))
	}))
	t.Cleanup(other.Close)

	cases := map[string]bool{
		srv.URL + "/manga/mom-eat-first/":          true,
		srv.URL + "/read/mom-eat-first/chapter-71": true,
		other.URL + "/manga/mom-eat-first/":        false,
		"http://127.0.0.1:1/manga/mom-eat-first/":  false,
	}
	for url, want := range cases {
		got, err := NewKomaVerse(&Grabber{URL: url, Settings: &Settings{}, identifyPages: newPageCache()}).Test()
		if err != nil {
			t.Fatalf("Test(%q) error = %v", url, err)
		}
		if got != want {
			t.Errorf("Test(%q) = %v, want %v", url, got, want)
		}
	}
}

func TestKomaVerseMoved(t *testing.T) {
	cases := map[string]string{
		"https://kumapoi.info/manga/mom-eat-first/":                  "https://kumapoi.cc/manga/mom-eat-first/",
		"https://www.kumapoi.info/read/mom-eat-first/chapter-71?x=1": "https://kumapoi.cc/read/mom-eat-first/chapter-71?x=1",
		"https://KUMAPOI.INFO/manga/mom-eat-first":                   "https://kumapoi.cc/manga/mom-eat-first",
		"https://kumapoi.cc/manga/mom-eat-first/":                    "https://kumapoi.cc/manga/mom-eat-first/",
		"https://kumapoi.info.example.com/manga/mom-eat-first/":      "https://kumapoi.info.example.com/manga/mom-eat-first/",
	}
	for in, want := range cases {
		if got := komaVerseMoved(in); got != want {
			t.Errorf("komaVerseMoved(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKomaVerseFetchChapters(t *testing.T) {
	srv := komaVerseTestServer(t)

	k := NewKomaVerse(&Grabber{URL: srv.URL + "/manga/mom-eat-first/", Settings: &Settings{}})
	if title, err := k.FetchTitle(); err != nil || title != "Mom Eat First" {
		t.Fatalf("FetchTitle() = %q, %v, want Mom Eat First", title, err)
	}

	chapters, errs := k.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors = %v", errs)
	}
	wantNumbers := []float64{141, 62, 1, 0}
	wantIDs := []string{"141 End", "62 Fix", "1", "Oneshot"}
	if len(chapters) != len(wantIDs) {
		t.Fatalf("FetchChapters() = %d chapters, want %d", len(chapters), len(wantIDs))
	}
	for i, c := range chapters {
		ch := c.(*KomaVerseChapter)
		if ch.GetNumber() != wantNumbers[i] || ch.ID != wantIDs[i] {
			t.Errorf("chapter %d = number %v, ID %q, want %v, %q", i, ch.GetNumber(), ch.ID, wantNumbers[i], wantIDs[i])
		}
		if ch.Language != "id" {
			t.Errorf("chapter %d = language %q, want id", i, ch.Language)
		}
		// the one without a number is unnumbered and titled as the site names it
		if i == 3 && (!Unnumbered(ch) || ch.Title != "Oneshot") {
			t.Errorf("chapter %d = unnumbered %v, title %q, want unnumbered Oneshot", i, Unnumbered(ch), ch.Title)
		}
		if i < 3 && (Unnumbered(ch) || ch.Title != "") {
			t.Errorf("chapter %d = unnumbered %v, title %q, want numbered with no title", i, Unnumbered(ch), ch.Title)
		}
	}
}

func TestKomaVerseFetchChapter(t *testing.T) {
	srv := komaVerseTestServer(t)

	k := NewKomaVerse(&Grabber{URL: srv.URL + "/manga/mom-eat-first/", Settings: &Settings{}})
	chapters, errs := k.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors = %v", errs)
	}

	chapter, err := k.FetchChapter(chapters[1])
	if err != nil {
		t.Fatalf("FetchChapter(62 Fix) error = %v", err)
	}
	if chapter.ID != "62 Fix" || chapter.GetNumber() != 62 || chapter.PagesCount != 2 {
		t.Fatalf("FetchChapter(62 Fix) = ID %q, number %v, pages %d", chapter.ID, chapter.GetNumber(), chapter.PagesCount)
	}
	if chapter.Pages[0].Number != 1 || chapter.Pages[1].Number != 2 ||
		chapter.Pages[0].URL != "https://cdn.uqni.net/images/105/mom-eat-first/chapter-62/00.jpg" {
		t.Errorf("FetchChapter(62 Fix) pages = %+v", chapter.Pages)
	}

	// a release whose API answers no images has nothing to pack
	if _, err := k.FetchChapter(chapters[2]); err == nil {
		t.Error("FetchChapter(a chapter with no images) error = nil, want an error")
	}
}

func TestKomaVerseResolveSeriesURL(t *testing.T) {
	srv := komaVerseTestServer(t)

	cases := []string{
		srv.URL + "/manga/mom-eat-first/",
		srv.URL + "/manga/mom-eat-first",
		srv.URL + "/manga/mom-eat-first?x=1",
		srv.URL + "/read/mom-eat-first/chapter-71",
		srv.URL + "/read/mom-eat-first/chapter-62%20Fix/",
	}
	for _, u := range cases {
		k := NewKomaVerse(&Grabber{URL: u, Settings: &Settings{}})
		if title, err := k.FetchTitle(); err != nil || title != "Mom Eat First" {
			t.Errorf("FetchTitle(%q) = %q, %v, want Mom Eat First", u, title, err)
		}
	}

	// a page of the site that names no series can't be one
	k := NewKomaVerse(&Grabber{URL: srv.URL + "/library", Settings: &Settings{}})
	if _, err := k.FetchTitle(); err == nil || !strings.Contains(err.Error(), "couldn't find the series") {
		t.Errorf("FetchTitle(library) error = %v, want a series not found error", err)
	}
}

func TestKomaVerseLinkedID(t *testing.T) {
	srv := komaVerseTestServer(t)

	cases := map[string]string{
		srv.URL + "/manga/mom-eat-first/":                     "",
		srv.URL + "/read/mom-eat-first/chapter-62%20Fix":      "62 Fix",
		srv.URL + "/read/mom-eat-first/chapter-62%20Fix/":     "62 Fix",
		srv.URL + "/read/mom-eat-first/chapter-62%20Fix?x=1":  "62 Fix",
		srv.URL + "/read/mom-eat-first/chapter-62%20Fix#frag": "62 Fix",
		srv.URL + "/read/mom-eat-first/chapter-1":             "1",
		srv.URL + "/read/mom-eat-first/chapter-Oneshot":       "Oneshot",
		// a chapter the listing lacks names nothing
		srv.URL + "/read/mom-eat-first/chapter-5": "",
	}
	for u, want := range cases {
		k := NewKomaVerse(&Grabber{URL: u, Settings: &Settings{}})
		if _, errs := k.FetchChapters(); len(errs) > 0 {
			t.Fatalf("FetchChapters(%q) errors = %v", u, errs)
		}
		if got := k.LinkedID(); got != want {
			t.Errorf("LinkedID(%q) = %q, want %q", u, got, want)
		}
	}

	// before the listing is read nothing is named
	k := NewKomaVerse(&Grabber{URL: srv.URL + "/read/mom-eat-first/chapter-62%20Fix", Settings: &Settings{}})
	if got := k.LinkedID(); got != "" {
		t.Errorf("LinkedID() before FetchChapters = %q, want none", got)
	}
}

func TestKomaVerseLinkRoundTrip(t *testing.T) {
	const origin = "https://kumapoi.cc"
	fixtures := map[string]string{
		origin + "/manga/mom-eat-first/":                 "komaverse/series.html",
		origin + "/api/series/mom-eat-first":             "komaverse/series.json",
		origin + "/read/mom-eat-first/chapter-62%20Fix":  "komaverse/reader.html",
		origin + "/read/mom-eat-first/chapter-62%20Fix/": "komaverse/reader.html",
		origin + "/read/mom-eat-first/chapter-1":         "komaverse/reader.html",
		origin + "/read/mom-eat-first/chapter-Oneshot":   "komaverse/reader.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewKomaVerse(g) }, fixtures, []linkCase{
		{link: origin + "/read/mom-eat-first/chapter-62%20Fix", wantID: "62 Fix"},
		{link: origin + "/read/mom-eat-first/chapter-62%20Fix/", wantID: "62 Fix"},
		{link: origin + "/read/mom-eat-first/chapter-62%20Fix?x=1#top", wantID: "62 Fix"},
		// the old host moves to the new one, with the path kept
		{link: "https://kumapoi.info/read/mom-eat-first/chapter-62%20Fix", wantID: "62 Fix"},
		{link: origin + "/read/mom-eat-first/chapter-1", wantID: "1"},
		{link: origin + "/read/mom-eat-first/chapter-Oneshot", wantID: "Oneshot"},
		// a series link names nothing
		{link: origin + "/manga/mom-eat-first/", wantID: ""},
	})
}
