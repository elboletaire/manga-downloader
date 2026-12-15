// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import "testing"

func TestMangaskaiOldURL(t *testing.T) {
	cases := map[string]string{
		"https://mangas-origines.fr/oeuvre/girl-crush/":     "https://mangaskai.com/manga/girl-crush/",
		"https://www.mangas-origines.fr/oeuvre/girl-crush/": "https://mangaskai.com/manga/girl-crush/",
		"https://mangas-origines.fr/oeuvre/girl-crush?x=1":  "https://mangaskai.com/manga/girl-crush/",
		"https://mangaskai.com/manga/girl-crush/":           "https://mangaskai.com/manga/girl-crush/",
	}
	for in, want := range cases {
		if got := mangaskaiOldURL(in); got != want {
			t.Errorf("mangaskaiOldURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMangaskaiResolveSeriesURL(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"https://mangaskai.com/manga/girl-crush/chapitre-1/?x=1#p", "https://mangaskai.com/manga/girl-crush/"},
		{"https://mangaskai.com/manga/girl-crush/", "https://mangaskai.com/manga/girl-crush/"},
		{"https://mangaskai.com/manga/girl-crush", "https://mangaskai.com/manga/girl-crush/"},
	}

	for _, c := range cases {
		m := &Mangaskai{Grabber: &Grabber{URL: c.input}}
		m.resolveSeriesURL()
		if m.URL != c.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", c.input, m.URL, c.want)
		}
	}
}

func TestMangaskaiTest(t *testing.T) {
	base, hits := newFixtureServer(t, "https://mangaskai.com", map[string]string{
		"/manga/some-series/":              "mangaskai_series.html",
		"/manga/some-series/chapitre-1/":   "mangaskai_reader.html",
		"/manga/some-series/chapitre-2-5/": "mangaskai_reader.html",
	})

	cases := []struct {
		path string
		want bool
	}{
		{"/manga/some-series/", true},
		{"/manga/some-series/chapitre-1/", true},
		{"/manga/some-series/chapitre-2-5/?x=1", true},
		// outside /manga/ the page is never fetched
		{"/", false},
		{"/catalogue/", false},
	}

	for _, c := range cases {
		m := NewMangaskai(&Grabber{URL: base + c.path})
		got, err := m.Test()
		if err != nil {
			t.Fatalf("Test(%s): %v", c.path, err)
		}
		if got != c.want {
			t.Errorf("Test(%s) = %v, want %v", c.path, got, c.want)
		}
	}

	for _, path := range []string{"/", "/catalogue/"} {
		if n := hits.count(path); n != 0 {
			t.Errorf("%s was fetched %d times", path, n)
		}
	}
}

func TestMangaskaiFetchTitle(t *testing.T) {
	base, _ := newFixtureServer(t, "https://mangaskai.com", map[string]string{
		"/manga/some-series/": "mangaskai_series.html",
	})

	m := NewMangaskai(&Grabber{URL: base + "/manga/some-series/chapitre-1/"})
	title, err := m.FetchTitle()
	if err != nil {
		t.Fatal(err)
	}
	if title != "Some Series" {
		t.Errorf("title = %q", title)
	}
}

func TestMangaskaiFetchChapters(t *testing.T) {
	base, _ := newFixtureServer(t, "https://mangaskai.com", map[string]string{
		"/manga/some-series/": "mangaskai_series.html",
	})

	m := NewMangaskai(&Grabber{URL: base + "/manga/some-series/"})
	filterables, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}

	// the row with a dangling index is skipped, the others are listed in order:
	// an ext of -1 or null reads as no title, and a one-shot has no number
	wantNumbers := []float64{3, 0, 2.5, 1}
	wantIDs := []string{
		"/manga/some-series/chapitre-3",
		"/manga/some-series/oneshot",
		"/manga/some-series/chapitre-2-5",
		"/manga/some-series/chapitre-1",
	}
	wantStyles := []LabelStyle{LabelNumbered, LabelUnnumbered, LabelNumbered, LabelNumbered}
	if len(filterables) != len(wantNumbers) {
		t.Fatalf("got %d chapters, want %d", len(filterables), len(wantNumbers))
	}
	for i, f := range filterables {
		c := f.(*MangaskaiChapter)
		if c.Number != wantNumbers[i] || c.ID != wantIDs[i] {
			t.Errorf("chapter %d = number %v ID %q, want %v %q", i, c.Number, c.ID, wantNumbers[i], wantIDs[i])
		}
		if c.Label.Style != wantStyles[i] {
			t.Errorf("chapter %d label style = %v, want %v", i, c.Label.Style, wantStyles[i])
		}
		if c.Language != "fr" || c.URL != base+wantIDs[i]+"/" {
			t.Errorf("chapter %d = language %q URL %q", i, c.Language, c.URL)
		}
	}
	if c := filterables[1].(*MangaskaiChapter); c.Title != "Oneshot" {
		t.Errorf("one-shot title = %q, want its name", c.Title)
	}
	if c := filterables[0].(*MangaskaiChapter); c.Title != "" {
		t.Errorf("chapter 3 title = %q, want none", c.Title)
	}
}

func TestMangaskaiFetchChapter(t *testing.T) {
	base, _ := newFixtureServer(t, "https://mangaskai.com", map[string]string{
		"/manga/some-series/chapitre-1/": "mangaskai_reader.html",
	})

	m := NewMangaskai(&Grabber{URL: base + "/manga/some-series/"})
	f := &MangaskaiChapter{
		Chapter: Chapter{ID: "/manga/some-series/chapitre-1", Number: 1, Language: "fr", Label: Label{Style: LabelNumbered}},
		URL:     base + "/manga/some-series/chapitre-1/",
	}
	chapter, err := m.FetchChapter(f)
	if err != nil {
		t.Fatal(err)
	}

	// the fixture's origin is swapped for the test server's, so the wanted URLs are its own
	want := []string{
		base + "/i/w/WP-manga/data/some-series/chapitre-1/01.jpg",
		base + "/i/w/WP-manga/data/some-series/chapitre-1/02.jpg",
		base + "/i/w/WP-manga/data/some-series/chapitre-1/03.jpg",
	}
	if len(chapter.Pages) != len(want) || chapter.PagesCount != int64(len(want)) {
		t.Fatalf("got %d pages (count %d), want %d", len(chapter.Pages), chapter.PagesCount, len(want))
	}
	for i, p := range chapter.Pages {
		if p.URL != want[i] || p.Number != int64(i+1) {
			t.Errorf("page %d = %d %q, want %d %q", i, p.Number, p.URL, i+1, want[i])
		}
	}
}

func TestMangaskaiLinkedID(t *testing.T) {
	cases := map[string]string{
		"https://mangaskai.com/manga/girl-crush/":                    "",
		"https://mangaskai.com/manga/girl-crush":                     "",
		"https://mangaskai.com/manga/girl-crush/chapitre-538-6/":     "/manga/girl-crush/chapitre-538-6",
		"https://mangaskai.com/manga/girl-crush/chapitre-538-6":      "/manga/girl-crush/chapitre-538-6",
		"https://mangaskai.com/manga/girl-crush/chapitre-538-6/?x=1": "/manga/girl-crush/chapitre-538-6",
		"https://mangaskai.com/manga/girl-crush/chapitre-538-6#frag": "/manga/girl-crush/chapitre-538-6",
		"https://www.mangaskai.com/manga/girl-crush/chapitre-538-6/": "/manga/girl-crush/chapitre-538-6",
	}
	for in, want := range cases {
		m := NewMangaskai(&Grabber{URL: in, link: in})
		if got := m.LinkedID(); got != want {
			t.Errorf("LinkedID(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestMangaskaiLinkRoundTrip lands pasted chapter links on their chapter, in each
// spelling and on both hosts, and a series link on nothing
func TestMangaskaiLinkRoundTrip(t *testing.T) {
	const series = "https://mangaskai.com/manga/girl-crush"
	const reader = series + "/chapitre-30"
	const wwwSeries = "https://www.mangaskai.com/manga/girl-crush"
	const wwwReader = wwwSeries + "/chapitre-30"
	fixtures := map[string]string{
		series:          "mangaskai/series.html",
		series + "/":    "mangaskai/series.html",
		wwwSeries:       "mangaskai/series.html",
		wwwSeries + "/": "mangaskai/series.html",
		reader:          "mangaskai/reader.html",
		reader + "/":    "mangaskai/reader.html",
		wwwReader:       "mangaskai/reader.html",
		wwwReader + "/": "mangaskai/reader.html",
	}
	const want = "/manga/girl-crush/chapitre-30"
	linkRoundTrip(t, func(g *Grabber) Site { return NewMangaskai(g) }, fixtures, []linkCase{
		{link: series + "/"},
		{link: series},
		{link: wwwSeries + "/"},
		{link: reader + "/", wantID: want},
		{link: reader, wantID: want},
		{link: reader + "/?x=1", wantID: want},
		{link: reader + "/#frag", wantID: want},
		{link: wwwReader + "/", wantID: want},
	})
}
