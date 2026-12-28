// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// newKomikuServer serves the site's series, reader and chapter list fixtures,
// redirecting a trailing slash as the site does
func newKomikuServer(t *testing.T) string {
	t.Helper()

	routes := map[string]string{
		"/manga/albus-changes-the-world":               "series.html",
		"/albus-changes-the-world-chapter-103":         "reader.html",
		"/api/comics/albus-changes-the-world/chapters": "chapters.json",
		// a listing page names series in its payload too
		"/pustaka": "series.html",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.Redirect(w, r, strings.TrimRight(r.URL.Path, "/"), http.StatusMovedPermanently)
			return
		}
		file, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		body, err := os.ReadFile("testdata/linked/komiku/" + file)
		if err != nil {
			t.Error(err)
		}
		w.Write(body)
	}))
	t.Cleanup(srv.Close)

	return srv.URL
}

func TestKomikuIdentified(t *testing.T) {
	base := newKomikuServer(t)
	series := base + "/manga/albus-changes-the-world"

	for _, path := range []string{"/manga/albus-changes-the-world", "/manga/albus-changes-the-world/", "/albus-changes-the-world-chapter-103/"} {
		site, _ := NewSite(base+path, &Settings{})
		k, ok := site.(*Komiku)
		if !ok {
			t.Fatalf("NewSite(%s) = %T, want *Komiku", path, site)
		}
		if k.URL != series {
			t.Errorf("NewSite(%s) moved the URL to %q, want %q", path, k.URL, series)
		}
		if title, err := k.FetchTitle(); err != nil || title != "Albus Changes the World" {
			t.Errorf("FetchTitle() = %q, %v", title, err)
		}
	}

	if ok, _ := NewKomiku(&Grabber{URL: base + "/pustaka"}).Test(); ok {
		t.Error("Test() on a listing page = true, want false")
	}
}

// the chapters come from the API, since the page only renders the newest 60
func TestKomikuFetchChapters(t *testing.T) {
	base := newKomikuServer(t)
	site, _ := NewSite(base+"/manga/albus-changes-the-world", &Settings{})
	k, ok := site.(*Komiku)
	if !ok {
		t.Fatalf("NewSite() = %T, want *Komiku", site)
	}

	chapters, errs := k.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	want := []struct {
		number float64
		locked bool
	}{{1, false}, {103, false}, {111, true}}
	if len(chapters) != len(want) {
		t.Fatalf("got %d chapters, want %d", len(chapters), len(want))
	}
	for i, w := range want {
		if chapters[i].GetNumber() != w.number || LockedOf(chapters[i]) != w.locked {
			t.Errorf("chapter %d = %v locked %v, want %v locked %v", i, chapters[i].GetNumber(), LockedOf(chapters[i]), w.number, w.locked)
		}
	}

	chapter, err := k.FetchChapter(chapters[1])
	if err != nil {
		t.Fatal(err)
	}
	if len(chapter.Pages) != 3 || chapter.PagesCount != 3 {
		t.Fatalf("got %d pages (count %d), want 3", len(chapter.Pages), chapter.PagesCount)
	}
	if got, want := chapter.Pages[0].URL, "https://img.mangaku.top/upload5/albus-changes-the-world/103/2026-10-14/1.webp"; got != want {
		t.Errorf("page 1 = %q, want %q", got, want)
	}

	// a reader with fewer pages than the listing says must not pass as whole
	chapters[1].(*KomikuChapter).PagesCount = 4
	if _, err := k.FetchChapter(chapters[1]); err == nil {
		t.Error("FetchChapter() on a short reader succeeded, want an error")
	}
}

func TestKomikuLinkRoundTrip(t *testing.T) {
	const base = "https://komiku.to"
	const reader = base + "/albus-changes-the-world-chapter-103"
	fixtures := map[string]string{
		base + "/manga/albus-changes-the-world": "komiku/series.html",
		reader:                                  "komiku/reader.html",
		reader + "/":                            "komiku/reader.html",
		base + "/api/comics/albus-changes-the-world/chapters": "komiku/chapters.json",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewKomiku(g) }, fixtures, []linkCase{
		{link: reader, wantID: "/albus-changes-the-world-chapter-103"},
		{link: reader + "/", wantID: "/albus-changes-the-world-chapter-103"},
		{link: reader + "?x=1#p", wantID: "/albus-changes-the-world-chapter-103"},
		{link: base + "/manga/albus-changes-the-world", wantID: ""},
	})
}
