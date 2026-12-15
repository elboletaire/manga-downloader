// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

const myreadingmangaSeriesURL = "https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/"

// myreadingmangaFixture reads a recorded page from testdata/linked/myreadingmanga
func myreadingmangaFixture(t *testing.T, name string) string {
	t.Helper()

	body, err := os.ReadFile("testdata/linked/myreadingmanga/" + name)
	if err != nil {
		t.Fatal(err)
	}

	return string(body)
}

func TestMyReadingMangaResolveSeriesURL(t *testing.T) {
	cases := []struct {
		input string
		want  string
		fails bool
	}{
		{"https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/", "https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/", false},
		{"https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/15/", "https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/", false},
		{"https://www.myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/3?x=1#a", "https://www.myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/", false},
		{"https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng", "https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/", false},
		{"https://myreadingmanga.info/", "", true},
		{"https://myreadingmanga.info/tag/yaoi/", "", true},
		{"https://myreadingmanga.info/tag/yaoi/2/", "", true},
		{"https://myreadingmanga.info/page/2/", "", true},
		{"https://myreadingmanga.info/category/manga/", "", true},
	}

	for _, c := range cases {
		m := &MyReadingManga{Grabber: &Grabber{URL: c.input}}
		err := m.resolveSeriesURL()
		if c.fails {
			if err == nil {
				t.Errorf("resolveSeriesURL(%q) = %q, want an error", c.input, m.URL)
			}
			continue
		}
		if err != nil {
			t.Errorf("resolveSeriesURL(%q) error: %v", c.input, err)
			continue
		}
		if m.URL != c.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", c.input, m.URL, c.want)
		}
	}
}

func TestMyReadingMangaTest(t *testing.T) {
	m := NewMyReadingManga(&Grabber{URL: myreadingmangaSeriesURL})
	ok, err := m.Test()
	if err != nil || !ok {
		t.Errorf("Test() = %v, %v, want a match on the domain", ok, err)
	}

	m = NewMyReadingManga(&Grabber{URL: "https://example.com/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/"})
	if ok, _ := m.Test(); ok {
		t.Error("Test() matched another domain")
	}
}

func TestMyReadingMangaReadGallery(t *testing.T) {
	cases := []struct {
		file   string
		marker string
		images int
	}{
		{"post.html", "Chapter 1", 2},
		{"chapter-1-1.html", "Chapter 1.1", 2},
		{"epilogue.html", "Epilogue", 1},
		{"untitled.html", "", 2},
	}

	for _, c := range cases {
		marker, images, err := myreadingmangaReadGallery(myreadingmangaFixture(t, c.file))
		if err != nil {
			t.Fatal(err)
		}
		if marker != c.marker {
			t.Errorf("%s: marker = %q, want %q", c.file, marker, c.marker)
		}
		if len(images) != c.images {
			t.Errorf("%s: got %d images, want %d (the unclassed ad is not a page)", c.file, len(images), c.images)
		}
	}
}

func TestMyReadingMangaLastPage(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(myreadingmangaFixture(t, "post.html")))
	if err != nil {
		t.Fatal(err)
	}
	if got := myreadingmangaLastPage(doc); got != 4 {
		t.Errorf("myreadingmangaLastPage() = %d, want 4", got)
	}
}

func TestMyReadingMangaChallengePage(t *testing.T) {
	// the challenge page has no post content, so page() renders it in the browser
	body, err := os.ReadFile("testdata/myreadingmanga/challenge.html")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), myreadingmangaContent) {
		t.Error("the challenge page holds post content")
	}
}

func TestMyReadingMangaNewChapter(t *testing.T) {
	cases := []struct {
		gallery    myreadingmangaGallery
		number     float64
		title      string
		numbered   bool
		idWantPath string
	}{
		{myreadingmangaGallery{url: "https://myreadingmanga.info/x/", marker: "Chapter 1"}, 1, "", true, "/x/"},
		{myreadingmangaGallery{url: "https://myreadingmanga.info/x/2/", marker: "Chapter 5.5"}, 5.5, "", true, "/x/2/"},
		{myreadingmangaGallery{url: "https://myreadingmanga.info/x/3/", marker: "Epilogue"}, 0, "Epilogue", false, "/x/3/"},
		{myreadingmangaGallery{url: "https://myreadingmanga.info/x/4/"}, 0, "", false, "/x/4/"},
	}

	for _, c := range cases {
		got := newMyReadingMangaChapter(c.gallery)
		if got.Number != c.number || got.Title != c.title || got.ID != c.idWantPath {
			t.Errorf("newMyReadingMangaChapter(%+v) = number %v, title %q, ID %q", c.gallery, got.Number, got.Title, got.ID)
		}
		if numbered := got.Label.Style == LabelNumbered; numbered != c.numbered {
			t.Errorf("newMyReadingMangaChapter(%+v) numbered = %v, want %v", c.gallery, numbered, c.numbered)
		}
	}
}

func TestMyReadingMangaFetchChaptersGroupsGalleries(t *testing.T) {
	// a marker starts a chapter, a page without one continues the chapter before it
	m := NewMyReadingManga(&Grabber{URL: "https://myreadingmanga.info/x/"})
	m.images = map[string][]string{}
	m.series = &myreadingmangaSeries{galleries: []myreadingmangaGallery{
		{url: "https://myreadingmanga.info/x/", marker: "Chapter 1"},
		{url: "https://myreadingmanga.info/x/2/", marker: "Chapter 2"},
		{url: "https://myreadingmanga.info/x/3/", marker: ""},
		{url: "https://myreadingmanga.info/x/4/", marker: "Epilogue"},
	}}

	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if len(chapters) != 3 {
		t.Fatalf("got %d chapters, want 3", len(chapters))
	}
	second := chapters[1].(*MyReadingMangaChapter)
	if len(second.Galleries) != 2 || second.Number != 2 {
		t.Errorf("chapter 2 = %+v, want its gallery and the unmarked one after it", second)
	}
}

func TestMyReadingMangaFetchChaptersNoMarker(t *testing.T) {
	// a post with no marker is one unnumbered chapter over all its pages
	m := NewMyReadingManga(&Grabber{URL: "https://myreadingmanga.info/x/"})
	m.images = map[string][]string{}
	m.series = &myreadingmangaSeries{galleries: []myreadingmangaGallery{
		{url: "https://myreadingmanga.info/x/"},
		{url: "https://myreadingmanga.info/x/2/"},
	}}

	chapters, _ := m.FetchChapters()
	if len(chapters) != 1 {
		t.Fatalf("got %d chapters, want 1", len(chapters))
	}
	c := chapters[0].(*MyReadingMangaChapter)
	if c.Label.Style != LabelUnnumbered || len(c.Galleries) != 2 {
		t.Errorf("chapter = %+v, want an unnumbered chapter over 2 galleries", c)
	}
}

func TestMyReadingMangaFetchChapter(t *testing.T) {
	m := NewMyReadingManga(&Grabber{URL: "https://myreadingmanga.info/x/"})
	m.images = map[string][]string{
		"https://myreadingmanga.info/x/3/": {"https://i6.example/3-1.webp"},
		"https://myreadingmanga.info/x/4/": {"https://i6.example/4-1.webp", "https://i6.example/4-2.webp"},
	}
	chapter := &MyReadingMangaChapter{
		Chapter:   Chapter{ID: "/x/3/", Title: "Epilogue", Label: Label{Style: LabelUnnumbered}},
		Galleries: []string{"https://myreadingmanga.info/x/3/", "https://myreadingmanga.info/x/4/"},
	}

	got, err := m.FetchChapter(chapter)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Pages) != 3 {
		t.Fatalf("got %d pages, want 3", len(got.Pages))
	}
	for i, p := range got.Pages {
		if p.Number != int64(i+1) {
			t.Errorf("page %d numbered %d", i, p.Number)
		}
	}
	if got.Pages[2].URL != "https://i6.example/4-2.webp" {
		t.Errorf("last page = %s", got.Pages[2].URL)
	}
}

func TestMyReadingMangaLinkedID(t *testing.T) {
	cases := []struct {
		link string
		want string
	}{
		{"https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/", ""},
		{"https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng", ""},
		{"https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/3/", "/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/3/"},
		{"https://www.myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/3/?x=1#frag", "/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/3/?x=1"},
	}

	for _, c := range cases {
		m := &MyReadingManga{Grabber: &Grabber{URL: myreadingmangaSeriesURL, link: c.link}}
		if got := m.LinkedID(); got != c.want {
			t.Errorf("LinkedID(%q) = %q, want %q", c.link, got, c.want)
		}
	}
}

func TestMyReadingMangaLinkRoundTrip(t *testing.T) {
	fixtures := map[string]string{
		"https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/":   "myreadingmanga/post.html",
		"https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/2/": "myreadingmanga/chapter-1-1.html",
		"https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/3/": "myreadingmanga/epilogue.html",
		"https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/4/": "myreadingmanga/untitled.html",
	}
	base := "https://myreadingmanga.info/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng"
	cases := []linkCase{
		{link: base + "/", wantID: ""},
		{link: base + "/2/", wantID: "/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/2/"},
		{link: base + "/3/?x=1", wantID: "/sanshou-uo-kimi-ga-iu-ni-wa-inu-no-koi-eng/3/"},
	}

	linkRoundTrip(t, func(g *Grabber) Site { return NewMyReadingManga(g) }, fixtures, cases)
}

func TestMyReadingMangaTitleDropsUpdateNote(t *testing.T) {
	got := sanitizeTitle(myreadingmangaUpdateRe.ReplaceAllString("[SANSHOU Uo] Kimi ga Iu ni wa Inu no Koi [Eng] (update c.8)", ""))
	if want := "[SANSHOU Uo] Kimi ga Iu ni wa Inu no Koi [Eng]"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
}
