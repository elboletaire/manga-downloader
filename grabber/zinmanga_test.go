// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const zinmangaSeriesURL = "https://www.zinmanga.net/manga/academy-idolmaster-gold-rush"

func TestZinmangaTest(t *testing.T) {
	cases := map[string]bool{
		zinmangaSeriesURL:                  true,
		"https://zinmanga.net/manga/x":     true,
		zinmangaSeriesURL + "/chapter-1":   true,
		"https://example.com/zinmanga.net": false,
	}
	for input, want := range cases {
		z := &Zinmanga{Grabber: &Grabber{URL: input}}
		got, err := z.Test()
		if err != nil || got != want {
			t.Errorf("Test(%q) = %v, %v; want %v", input, got, err, want)
		}
	}
}

func TestZinmangaResolveSeriesURL(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		// chapter URL → series URL
		{zinmangaSeriesURL + "/chapter-1", zinmangaSeriesURL},
		{zinmangaSeriesURL + "/chapter-1/", zinmangaSeriesURL},
		{zinmangaSeriesURL + "/chapter-1?foo=bar#top", zinmangaSeriesURL},
		{"https://ZINMANGA.net/Manga/academy-idolmaster-gold-rush/chapter-1", "https://ZINMANGA.net/Manga/academy-idolmaster-gold-rush"},
		// series URLs unchanged
		{zinmangaSeriesURL, zinmangaSeriesURL},
		{zinmangaSeriesURL + "/", zinmangaSeriesURL + "/"},
	}

	for _, c := range cases {
		z := &Zinmanga{Grabber: &Grabber{URL: c.input}}
		z.resolveSeriesURL()
		if z.URL != c.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", c.input, z.URL, c.want)
		}
	}
}

// newTestZinmanga serves the fixtures as the site, and returns a grabber for
// the given series or chapter URL on that server
func newTestZinmanga(t *testing.T, path string) *Zinmanga {
	t.Helper()

	files := map[string]string{
		"/manga/academy-idolmaster-gold-rush": "series.html",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/comics/academy-idolmaster-gold-rush/chapters" {
			name := "chapters-" + r.URL.Query().Get("page") + ".json"
			b, err := os.ReadFile("testdata/zinmanga/" + name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write(b)
			return
		}
		name, ok := files[r.URL.Path]
		if strings.HasPrefix(r.URL.Path, "/manga/academy-idolmaster-gold-rush/chapter-") {
			name, ok = "chapter.html", true
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		b, err := os.ReadFile("testdata/zinmanga/" + name)
		if err != nil {
			t.Error(err)
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)

	return &Zinmanga{Grabber: &Grabber{URL: srv.URL + path, Settings: &Settings{}}}
}

func TestZinmangaFetch(t *testing.T) {
	z := newTestZinmanga(t, "/manga/academy-idolmaster-gold-rush/chapter-24")

	title, err := z.FetchTitle()
	if err != nil || title != "Academy Idolmaster: Gold Rush" {
		t.Fatalf("FetchTitle() = %q, %v; want the series title", title, err)
	}

	chapters, errs := z.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	// the three fixture pages hold two chapters each, walked in order
	var numbers []string
	for _, c := range chapters {
		numbers = append(numbers, ChapterLabel(c))
	}
	if got, want := strings.Join(numbers, ", "), "Chapter 24, Chapter 23, Chapter 14, Chapter 13, Chapter 4, Chapter 3"; got != want {
		t.Fatalf("chapters = %q, want %q", got, want)
	}

	if s := chapters[0].(*ZinmangaChapter).Slug; s != "chapter-24" {
		t.Errorf("chapters[0] slug = %q, want chapter-24", s)
	}

	chapter, err := z.FetchChapter(chapters[0])
	if err != nil {
		t.Fatalf("FetchChapter() error: %v", err)
	}
	if chapter.PagesCount != 2 || len(chapter.Pages) != 2 {
		t.Fatalf("FetchChapter() got %d pages, want 2", len(chapter.Pages))
	}
	// the logo image is not a reader page, and each page is numbered by position
	for i, want := range []string{
		"https://img-r1.2xstorage.com/academy-idolmaster-gold-rush/1/0.webp",
		"https://img-r1.2xstorage.com/academy-idolmaster-gold-rush/1/1.webp",
	} {
		if chapter.Pages[i].URL != want || chapter.Pages[i].Number != int64(i+1) {
			t.Errorf("page[%d] = {Number %d, URL %q}, want {%d, %q}", i, chapter.Pages[i].Number, chapter.Pages[i].URL, i+1, want)
		}
	}
}

func TestZinmangaSlug(t *testing.T) {
	cases := map[string]string{
		zinmangaSeriesURL:                "academy-idolmaster-gold-rush",
		zinmangaSeriesURL + "/chapter-1": "academy-idolmaster-gold-rush",
		"https://www.zinmanga.net/MANGA/Academy-Idolmaster-Gold-Rush/": "Academy-Idolmaster-Gold-Rush",
		zinmangaSeriesURL + "/?tab=chapters":                           "academy-idolmaster-gold-rush",
	}
	for input, want := range cases {
		z := &Zinmanga{Grabber: &Grabber{URL: input}}
		got, err := z.slug()
		if err != nil || got != want {
			t.Errorf("slug(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
}

// newStaticZinmanga serves body for every path, and returns a grabber for the
// series URL on that server
func newStaticZinmanga(t *testing.T, body string) *Zinmanga {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return &Zinmanga{Grabber: &Grabber{URL: srv.URL + "/manga/academy-idolmaster-gold-rush", Settings: &Settings{}}}
}

func TestZinmangaFetchTitleWithoutHeading(t *testing.T) {
	z := newStaticZinmanga(t, `<html><body><div class="post-title"></div></body></html>`)

	if title, err := z.FetchTitle(); err == nil {
		t.Errorf("FetchTitle() = %q, nil; want an error when the page has no title", title)
	}
}

func TestZinmangaFetchChapterWithoutPages(t *testing.T) {
	z := newStaticZinmanga(t, `<html><body><div class="reading-content"></div></body></html>`)

	chapter, err := z.FetchChapter(&ZinmangaChapter{
		Chapter: Chapter{Number: 1, Label: Label{Style: LabelNumbered}},
		Slug:    "chapter-1",
	})
	if err == nil {
		t.Errorf("FetchChapter() = %d pages, nil; want an error when the reader has no images", len(chapter.Pages))
	}
}

// TestZinmangaLinkRoundTrip lands pasted chapter links on their chapter through
// the chapters api, and a series link on nothing
func TestZinmangaLinkRoundTrip(t *testing.T) {
	fixtures := map[string]string{}
	for _, host := range []string{"https://www.zinmanga.net", "https://zinmanga.net"} {
		fixtures[host+"/manga/academy-idolmaster-gold-rush"] = "zinmanga/series.html"
		fixtures[host+"/manga/academy-idolmaster-gold-rush/"] = "zinmanga/series.html"
		for page := 1; page <= 3; page++ {
			key := fmt.Sprintf("%s/api/comics/academy-idolmaster-gold-rush/chapters?page=%d", host, page)
			fixtures[key] = fmt.Sprintf("zinmanga/chapters-%d.json", page)
		}
	}
	const series = "https://www.zinmanga.net/manga/academy-idolmaster-gold-rush"
	const id = "/manga/academy-idolmaster-gold-rush/chapter-24"
	linkRoundTrip(t, func(g *Grabber) Site { return NewZinmanga(g) }, fixtures, []linkCase{
		{link: series + "/chapter-24", wantID: id},
		{link: series + "/chapter-24/", wantID: id},
		{link: series + "/chapter-24/?x=1#p", wantID: id},
		{link: "https://zinmanga.net/manga/academy-idolmaster-gold-rush/chapter-24", wantID: id},
		{link: series, wantID: ""},
		{link: series + "/", wantID: ""},
	})
}

// TestZinmangaLinkedID checks the pasted links that name nothing or a chapter
// before any request is made
func TestZinmangaLinkedID(t *testing.T) {
	const series = "https://www.zinmanga.net/manga/academy-idolmaster-gold-rush"
	cases := map[string]string{
		series + "/chapter-24":      "/manga/academy-idolmaster-gold-rush/chapter-24",
		series + "/chapter-24/?x=1": "/manga/academy-idolmaster-gold-rush/chapter-24/?x=1",
		series + "/":                "",
		series:                      "",
	}
	for link, want := range cases {
		z := NewZinmanga(resolvedGrabber(link, series))
		if got := z.LinkedID(); got != want {
			t.Errorf("LinkedID(%q) = %q, want %q", link, got, want)
		}
	}
}
