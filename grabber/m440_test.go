// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import "testing"

func TestM440ResolveSeriesURL(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"https://m440.in/manga/sakamoto-days/283-zzx38/5?x=1#p", "https://m440.in/manga/sakamoto-days"},
		{"https://m440.in/manga/sakamoto-days/", "https://m440.in/manga/sakamoto-days"},
		{"https://m440.in/manga/sakamoto-days", "https://m440.in/manga/sakamoto-days"},
	}

	for _, c := range cases {
		m := &M440{Grabber: &Grabber{URL: c.input}}
		m.resolveSeriesURL()
		if m.URL != c.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", c.input, m.URL, c.want)
		}
	}
}

func TestM440Test(t *testing.T) {
	base, hits := newFixtureServer(t, "https://m440.in", map[string]string{
		"/manga/sakamoto-days":             "m440_series.html",
		"/manga/sakamoto-days/284-4dua0":   "m440_reader.html",
		"/manga/sakamoto-days/284-4dua0/3": "m440_reader.html",
		"/manga/other":                     "m440_mmrcms_reader.html",
	})

	cases := []struct {
		path string
		want bool
	}{
		{"/manga/sakamoto-days", true},
		{"/manga/sakamoto-days/284-4dua0", true},
		{"/manga/sakamoto-days/284-4dua0/3", true},
		// a plain MyMangaReaderCMS reader has no add_read_chapters() call
		{"/manga/other", false},
		// outside /manga/ the page is never fetched
		{"/read/x", false},
	}

	for _, c := range cases {
		m := NewM440(&Grabber{URL: base + c.path})
		got, err := m.Test()
		if err != nil {
			t.Fatalf("Test(%s): %v", c.path, err)
		}
		if got != c.want {
			t.Errorf("Test(%s) = %v, want %v", c.path, got, c.want)
		}
	}

	if n := hits.count("/read/x"); n != 0 {
		t.Errorf("a non-/manga/ URL was fetched %d times", n)
	}
}

func TestM440FetchTitle(t *testing.T) {
	base, _ := newFixtureServer(t, "https://m440.in", map[string]string{
		"/manga/sakamoto-days": "m440_series.html",
	})

	m := NewM440(&Grabber{URL: base + "/manga/sakamoto-days/284-4dua0"})
	title, err := m.FetchTitle()
	if err != nil {
		t.Fatal(err)
	}
	if title != "Sakamoto Days" {
		t.Errorf("title = %q", title)
	}
}

func TestM440FetchChapters(t *testing.T) {
	base, _ := newFixtureServer(t, "https://m440.in", map[string]string{
		"/manga/sakamoto-days":           "m440_series.html",
		"/manga/sakamoto-days/284-4dua0": "m440_reader.html",
	})

	m := NewM440(&Grabber{URL: base + "/manga/sakamoto-days"})
	filterables, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}

	wantNumbers := []float64{284, 283, 282, 281.5, 1}
	wantIDs := []string{
		"/manga/sakamoto-days/284-4dua0",
		"/manga/sakamoto-days/283-zzx38",
		"/manga/sakamoto-days/282-vorvf",
		"/manga/sakamoto-days/281_5-abcde",
		"/manga/sakamoto-days/1-dkokw",
	}
	if len(filterables) != len(wantNumbers) {
		t.Fatalf("got %d chapters, want %d", len(filterables), len(wantNumbers))
	}
	for i, f := range filterables {
		c := f.(*M440Chapter)
		if c.Number != wantNumbers[i] || c.ID != wantIDs[i] {
			t.Errorf("chapter %d = number %v ID %q, want %v %q", i, c.Number, c.ID, wantNumbers[i], wantIDs[i])
		}
		if c.Language != "es" || c.Title != "" {
			t.Errorf("chapter %d = language %q title %q, want es and no title", i, c.Language, c.Title)
		}
	}
}

func TestM440FetchChapter(t *testing.T) {
	base, _ := newFixtureServer(t, "https://m440.in", map[string]string{
		"/manga/sakamoto-days/284-4dua0": "m440_reader.html",
	})

	m := NewM440(&Grabber{URL: base + "/manga/sakamoto-days"})
	f := &M440Chapter{
		Chapter: Chapter{ID: "/manga/sakamoto-days/284-4dua0", Number: 284, Language: "es", Label: Label{Style: LabelNumbered}},
		URL:     base + "/manga/sakamoto-days/284-4dua0",
	}
	chapter, err := m.FetchChapter(f)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"https://s2.m440.in/uploads/manga/sakamoto-days/chapters/284-4dua0/34629_1.webp",
		"https://s2.m440.in/uploads/manga/sakamoto-days/chapters/284-4dua0/34629_2.webp",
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

func TestM440PageURL(t *testing.T) {
	cases := map[string]string{
		"https://aHR0cHMlM0ElMkYlMkZwNG5kNDIwMTcuZmlsZXMud29yZHByZXNzLmNvbSUyRjIwMTclMkYxMSUyRjEwMDBvbmVwaWVjZV9wYWdlMTZfaW1hZ2UyLmpwZw==": "https://p4nd42017.files.wordpress.com/2017/11/1000onepiece_page16_image2.jpg",
		"https://s2.m440.in/uploads/manga/sakamoto-days/chapters/284-4dua0/34629_1.webp":                                                   "https://s2.m440.in/uploads/manga/sakamoto-days/chapters/284-4dua0/34629_1.webp",
	}
	for src, want := range cases {
		if got := m440PageURL(src); got != want {
			t.Errorf("m440PageURL(%q) = %q, want %q", src, got, want)
		}
	}
}

func TestM440LinkedID(t *testing.T) {
	const series = "https://m440.in/manga/sakamoto-days"
	cases := map[string]string{
		series + "/283-zzx38":                               "/manga/sakamoto-days/283-zzx38",
		series + "/283-zzx38/":                              "/manga/sakamoto-days/283-zzx38",
		series + "/283-zzx38/5":                             "/manga/sakamoto-days/283-zzx38",
		series + "/283-zzx38?x=1#p":                         "/manga/sakamoto-days/283-zzx38",
		"https://www.m440.in/manga/sakamoto-days/283-zzx38": "/manga/sakamoto-days/283-zzx38",
		series:       "",
		series + "/": "",
	}
	for link, want := range cases {
		m := NewM440(resolvedGrabber(link, series))
		if got := m.LinkedID(); got != want {
			t.Errorf("LinkedID(%q) = %q, want %q", link, got, want)
		}
	}
}

// TestM440LinkRoundTrip lands pasted reader links on their chapter through the
// series' latest reader, and a series link on nothing
func TestM440LinkRoundTrip(t *testing.T) {
	const series = "https://m440.in/manga/sakamoto-days"
	fixtures := map[string]string{
		series:                  "m440/m440_series.html",
		series + "/":            "m440/m440_series.html",
		series + "/284-4dua0":   "m440/m440_reader.html",
		series + "/283-zzx38":   "m440/m440_reader.html",
		series + "/283-zzx38/":  "m440/m440_reader.html",
		series + "/283-zzx38/5": "m440/m440_reader.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewM440(g) }, fixtures, []linkCase{
		{link: series + "/283-zzx38", wantID: "/manga/sakamoto-days/283-zzx38"},
		{link: series + "/283-zzx38/", wantID: "/manga/sakamoto-days/283-zzx38"},
		{link: series + "/283-zzx38/5", wantID: "/manga/sakamoto-days/283-zzx38"},
		{link: series + "/283-zzx38?x=1#p", wantID: "/manga/sakamoto-days/283-zzx38"},
		{link: series + "/", wantID: ""},
		{link: series, wantID: ""},
	})
}
