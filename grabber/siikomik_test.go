// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSiikomikTest(t *testing.T) {
	cases := []struct {
		url     string
		want    bool
		wantURL string
	}{
		{"https://siikomik.com/komik/reverse-try/", true, "https://siikomik.com/komik/reverse-try/"},
		{"https://siikomik.com/komik/reverse-try/chapter-1", true, "https://siikomik.com/komik/reverse-try/"},
		{"https://www.siikomik.com/komik/reverse-try", true, "https://siikomik.com/komik/reverse-try/"},
		{"https://siikomik.id/komik/reverse-try/", true, "https://siikomik.com/komik/reverse-try/"},
		{"https://siikomik.com/", true, "https://siikomik.com/"},
		{"https://notsiikomik.com/komik/reverse-try/", false, "https://notsiikomik.com/komik/reverse-try/"},
		{"https://example.com/komik/reverse-try/", false, "https://example.com/komik/reverse-try/"},
	}

	for _, c := range cases {
		s := &Siikomik{Grabber: &Grabber{URL: c.url}}
		got, err := s.Test()
		if err != nil {
			t.Errorf("Test(%q) unexpected error: %v", c.url, err)
			continue
		}
		if got != c.want {
			t.Errorf("Test(%q) = %v, want %v", c.url, got, c.want)
		}
		if s.URL != c.wantURL {
			t.Errorf("Test(%q) rewrote URL to %q, want %q", c.url, s.URL, c.wantURL)
		}
	}
}

// siikomikSeriesFixture is the series page's RSC payload as the site streams
// it: the chapter list is JSON escaped inside a JavaScript string.
const siikomikSeriesFixture = `self.__next_f.push([1,"25:[\"$\",\"div\",null,{\"initialChapters\":[` +
	`{\"id\":\"96786c20-bf98-4492-b5f9-ba75ec4e5034\",\"slug\":\"chapter-9\",\"name\":\"Chapter 9\",\"title\":null,\"number\":9,\"publishedAt\":\"2026-11-29T14:18:07.134Z\",\"price\":50,\"freeAt\":null,\"locked\":true,\"access\":\"LOCKED\"},` +
	`{\"id\":\"d8802cc3-1256-48c8-b179-a8e8171f7aa4\",\"slug\":\"chapter-8\",\"name\":\"Chapter 8\",\"title\":null,\"number\":8,\"publishedAt\":\"2026-11-19T15:12:26.35Z\",\"price\":50,\"freeAt\":null,\"locked\":true,\"access\":\"LOCKED\"},` +
	`{\"id\":\"11111111-0000-0000-0000-000000000003\",\"slug\":\"chapter-3\",\"name\":\"Chapter 3\",\"title\":\"Part \\\"two\\\"\",\"number\":3,\"publishedAt\":\"2026-10-16T11:11:20Z\",\"price\":0,\"freeAt\":\"2026-11-01T00:00:00Z\",\"locked\":true,\"access\":\"LOCKED\"},` +
	`{\"id\":\"11111111-0000-0000-0000-000000000001\",\"slug\":\"chapter-1\",\"name\":\"Chapter 1\",\"title\":null,\"number\":1,\"publishedAt\":\"2026-10-16T11:11:20Z\",\"price\":0,\"freeAt\":null,\"locked\":false,\"access\":\"FREE\"}]}]\n"])`

func TestSiikomikChapters(t *testing.T) {
	listed, err := siikomikChapters(siikomikSeriesFixture)
	if err != nil {
		t.Fatalf("siikomikChapters() error = %v", err)
	}
	if len(listed) != 4 {
		t.Fatalf("siikomikChapters() = %d chapters, want 4", len(listed))
	}

	if listed[0].Slug != "chapter-9" || listed[0].Number != 9 || listed[0].ID != "96786c20-bf98-4492-b5f9-ba75ec4e5034" {
		t.Errorf("first chapter = %+v", listed[0])
	}
	if listed[2].Title == nil || *listed[2].Title != `Part "two"` {
		t.Errorf("escaped title = %v, want %q", listed[2].Title, `Part "two"`)
	}

	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	want := map[string]bool{
		"chapter-9": true,  // locked, no early access
		"chapter-8": true,  // locked, no early access
		"chapter-3": false, // early access ran out on 2026-11-01
		"chapter-1": false, // free
	}
	for _, c := range listed {
		if got := c.isLocked(now); got != want[c.Slug] {
			t.Errorf("isLocked(%s) = %v, want %v", c.Slug, got, want[c.Slug])
		}
	}
}

func TestSiikomikChaptersMissing(t *testing.T) {
	if _, err := siikomikChapters(`<html><body>Halaman tidak ditemukan</body></html>`); err == nil {
		t.Error("siikomikChapters() without initialChapters should fail")
	}
}

// TestSiikomikReaderPages checks that a chapter's pages are the "Halaman" images
// of its reader page, and not the logo next to them
func TestSiikomikReaderPages(t *testing.T) {
	const reader = `<html><body>
<img src="https://siikomik.com/api/media/legacy/manga/1-1.webp?exp=1&amp;sig=a" alt="Halaman 1" class="block">
<img src="https://siikomik.com/api/media/legacy/manga/1-2.webp?exp=1&amp;sig=b" alt="Halaman 2" class="block">
<img src="https://siikomik.com/logo.png" alt="Logo">
</body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/komik/reverse-try/chapter-1" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(reader))
	}))
	t.Cleanup(srv.Close)

	s := &Siikomik{Grabber: &Grabber{URL: srv.URL + "/komik/reverse-try/", Settings: &Settings{}}}
	ch, err := s.FetchChapter(&SiikomikChapter{Chapter: Chapter{Number: 1, ID: "id-1", Label: Label{Style: LabelNumbered}}, Slug: "chapter-1"})
	if err != nil {
		t.Fatalf("FetchChapter() error: %v", err)
	}
	if len(ch.Pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(ch.Pages))
	}
	if got := ch.Pages[0].URL; got != "https://siikomik.com/api/media/legacy/manga/1-1.webp?exp=1&sig=a" {
		t.Errorf("first page URL = %q", got)
	}
	if ch.Pages[0].Number != 1 {
		t.Errorf("first page Number = %d, want 1", ch.Pages[0].Number)
	}
	if ch.ID != "id-1" {
		t.Errorf("ID = %q, want id-1", ch.ID)
	}
}

func TestSiikomikChaptersEdgeCases(t *testing.T) {
	// an empty list is an empty result, not the data after it
	empty := `self.__next_f.push([1,"25:[\"$\",\"div\",null,{\"initialChapters\":[],\"initialCount\":3}]"])`
	listed, err := siikomikChapters(empty)
	if err != nil {
		t.Fatalf("siikomikChapters(empty) error = %v", err)
	}
	if len(listed) != 0 {
		t.Errorf("siikomikChapters(empty) = %d chapters, want 0", len(listed))
	}

	// a title holding "}]" is data inside a string, not the end of the array
	tricky := `self.__next_f.push([1,"25:[\"$\",\"div\",null,{\"initialChapters\":[` +
		`{\"id\":\"a\",\"slug\":\"chapter-2\",\"name\":\"Chapter 2\",\"title\":\"Arc }] end\",\"number\":2,\"price\":0,\"freeAt\":null,\"locked\":false,\"access\":\"FREE\"},` +
		`{\"id\":\"b\",\"slug\":\"chapter-1\",\"name\":\"Chapter 1\",\"title\":null,\"number\":1,\"price\":0,\"freeAt\":null,\"locked\":false,\"access\":\"FREE\"}],\"initialCount\":3}]"])`
	listed, err = siikomikChapters(tricky)
	if err != nil {
		t.Fatalf("siikomikChapters(tricky) error = %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("siikomikChapters(tricky) = %d chapters, want 2", len(listed))
	}
	if listed[0].Title == nil || *listed[0].Title != "Arc }] end" {
		t.Errorf("title = %v, want %q", listed[0].Title, "Arc }] end")
	}
	if listed[1].Slug != "chapter-1" {
		t.Errorf("second chapter = %q, want chapter-1", listed[1].Slug)
	}
}

// TestSiikomikLinkRoundTrip lands reader links on the release their chapter slug
// names in the series listing
func TestSiikomikLinkRoundTrip(t *testing.T) {
	const series = "https://siikomik.com/komik/reverse-try/"
	fixtures := map[string]string{
		series: "siikomik/series.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewSiikomik(g) }, fixtures, []linkCase{
		{link: "https://siikomik.com/komik/reverse-try/chapter-1", wantID: "95273f7c-cc51-5b6f-9c77-580cbb3c3695"},
		{link: "https://siikomik.id/komik/reverse-try/chapter-5/", wantID: "955fbcbc-6428-539a-a43a-72b9e3ba8781"},
		{link: "https://www.siikomik.com/komik/reverse-try/chapter-5?x=1#p", wantID: "955fbcbc-6428-539a-a43a-72b9e3ba8781"},
		// a chapter the listing lacks names nothing
		{link: "https://siikomik.com/komik/reverse-try/chapter-99", wantID: ""},
		{link: series, wantID: ""},
		{link: "https://siikomik.com/komik/reverse-try", wantID: ""},
	})
}
