// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mhttp "github.com/elboletaire/manga-downloader/http"
)

func TestOremangaTest(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://www.oremanga.net/manga/blue-lock", true},
		{"https://www.oremanga.net/series/blue-lock/", true},
		{"https://www.oremanga.net/manga/blue-lock/chapter-340.2", true},
		{"https://oremanga.net/manga/blue-lock", true},
		{"https://www.oremanga.net/", false},
		{"https://example.com/manga/blue-lock", false},
	}
	for _, c := range cases {
		o := NewOremanga(&Grabber{URL: c.url})
		got, _ := o.Test()
		if got != c.want {
			t.Errorf("Test(%q) = %v, want %v", c.url, got, c.want)
		}
	}
}

func TestOremangaSlug(t *testing.T) {
	o := NewOremanga(&Grabber{URL: "https://www.oremanga.net/manga/blue-lock/chapter-367"})
	if slug, err := o.slug(); err != nil || slug != "blue-lock" {
		t.Errorf("slug() = %q, %v; want blue-lock", slug, err)
	}
}

func TestOremangaChapterURL(t *testing.T) {
	o := NewOremanga(&Grabber{URL: "https://www.oremanga.net/manga/blue-lock"})
	cases := []struct {
		number float64
		want   string
	}{
		{367, "https://www.oremanga.net/manga/blue-lock/chapter-367"},
		{340.2, "https://www.oremanga.net/manga/blue-lock/chapter-340.2"},
	}
	for _, c := range cases {
		if got := o.chapterURL("blue-lock", c.number); got != c.want {
			t.Errorf("chapterURL(%v) = %q, want %q", c.number, got, c.want)
		}
	}
}

func TestOremangaChaptersFeed(t *testing.T) {
	const body = `{"chapters":[{"number":"340.20","title":null,"publishedAt":"2026-01-01T00:00:00.000Z"},{"number":"1.00","title":"Start","publishedAt":null}]}`
	var feed oremangaChaptersFeed
	if err := json.Unmarshal([]byte(body), &feed); err != nil {
		t.Fatalf("decoding feed: %v", err)
	}
	if len(feed.Chapters) != 2 || feed.Chapters[0].Number != "340.20" || feed.Chapters[1].Title != "Start" {
		t.Errorf("feed = %+v, unexpected", feed)
	}
}

// oremangaPush wraps an RSC stream the way the reader's page ships it: one
// self.__next_f.push call whose argument is the stream as a JSON string
func oremangaPush(stream string) string {
	raw, _ := json.Marshal(stream)
	return "<script>self.__next_f.push([1," + string(raw) + "])</script>"
}

// the first page has its puzzle before its src, and the third page has no
// saver or puzzle, so the reader is read by key, not by position
const oremangaReaderStream = `{"chapter":{"number":"246.00","access":"free","pageCount":3},"pages":[{"index":0,"src":"https://img.oremanga.net/a.jpg","saver":"https://img.oremanga.net/a.jpg","puzzle":null},{"index":1,"puzzle":{"w":1000,"h":2901,"tw":500,"th":580,"tiles":[[0,0,500,0],[0,580,0,0]]},"src":"https://img.oremanga.net/b.jpg"},{"index":2,"src":"https://img.oremanga.net/c.jpg"}],"prev":"245.00","next":null}`

func TestOremangaReaderPages(t *testing.T) {
	access, pageCount, pages, err := oremangaReaderPages(oremangaPush(oremangaReaderStream))
	if err != nil {
		t.Fatalf("oremangaReaderPages() error = %v", err)
	}
	if access != "free" || pageCount != 3 {
		t.Errorf("access, pageCount = %q, %d; want free, 3", access, pageCount)
	}
	if len(pages) != 3 {
		t.Fatalf("got %d pages, want 3", len(pages))
	}
	if pages[0].Src != "https://img.oremanga.net/a.jpg" || pages[0].Puzzle != nil {
		t.Errorf("pages[0] = %+v, unexpected", pages[0])
	}
	if pages[1].Src != "https://img.oremanga.net/b.jpg" || pages[1].Puzzle == nil || len(pages[1].Puzzle.Tiles) != 2 {
		t.Errorf("pages[1] = %+v, want a puzzle with its tiles", pages[1])
	}
	if pages[2].Src != "https://img.oremanga.net/c.jpg" {
		t.Errorf("pages[2].Src = %q", pages[2].Src)
	}
}

// a reader that lists fewer pages than its pageCount fails the chapter
func TestOremangaCheckReader(t *testing.T) {
	one := []oremangaPage{{Src: "https://img.oremanga.net/a.jpg"}}

	// a paid chapter states its pageCount but serves no pages: the access
	// error wins over the page count
	err := oremangaCheckReader("Chapter 400", "paid", 10, nil)
	if err == nil || !strings.Contains(err.Error(), "only free chapters can be downloaded") {
		t.Errorf("paid chapter error = %v, want the access error", err)
	}
	err = oremangaCheckReader("Chapter 3", "free", 4, one)
	if err == nil || !strings.Contains(err.Error(), "lists 1 of the chapter's 4 pages") {
		t.Errorf("short chapter error = %v, want the short page list error", err)
	}
	if err := oremangaCheckReader("Chapter 1", "free", 1, one); err != nil {
		t.Errorf("complete free chapter error = %v", err)
	}
}

// a paid reader from the payload gives its access and count with no pages
func TestOremangaReaderPagesPaid(t *testing.T) {
	access, pageCount, pages, err := oremangaReaderPages(oremangaPush(`{"chapter":{"number":"400.00","access":"paid","pageCount":10}}`))
	if err != nil {
		t.Fatalf("oremangaReaderPages() error = %v", err)
	}
	if access != "paid" || pageCount != 10 || len(pages) != 0 {
		t.Errorf("got %q, %d, %d pages; want paid, 10, none", access, pageCount, len(pages))
	}
}

func TestOremangaReaderPagesNoChapter(t *testing.T) {
	if _, _, _, err := oremangaReaderPages(oremangaPush(`{"pages":[]}`)); err == nil {
		t.Error("oremangaReaderPages() with no chapter object should error")
	}
	if _, _, _, err := oremangaReaderPages("no data here"); err == nil {
		t.Error("oremangaReaderPages() with no payload should error")
	}
}

func TestOremangaChaptersFeedNumbers(t *testing.T) {
	const body = `{"chapters":[{"number":340.2,"title":null},{"number":"367.00","title":"Last"},{"number":null}]}`
	var feed oremangaChaptersFeed
	if err := json.Unmarshal([]byte(body), &feed); err != nil {
		t.Fatalf("decoding feed: %v", err)
	}
	want := []string{"340.2", "367.00", ""}
	if len(feed.Chapters) != len(want) {
		t.Fatalf("got %d chapters, want %d", len(feed.Chapters), len(want))
	}
	for i, w := range want {
		if got := string(feed.Chapters[i].Number); got != w {
			t.Errorf("chapters[%d].Number = %q, want %q", i, got, w)
		}
	}
}

// TestOremangaLinkRoundTrip lands pasted links on the chapter they name through
// the listing. A /series/ link reads as the /manga/ form the listing uses.
func TestOremangaLinkRoundTrip(t *testing.T) {
	fixtures := map[string]string{}
	for _, host := range []string{"https://www.oremanga.net", "https://oremanga.net"} {
		fixtures[host+"/manga/blue-lock"] = "oremanga/series.html"
		fixtures[host+"/api/v1/series/blue-lock/chapter-list"] = "oremanga/chapter-list.json"
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewOremanga(g) }, fixtures, []linkCase{
		{link: "https://www.oremanga.net/manga/blue-lock/chapter-367", wantID: "/manga/blue-lock/chapter-367"},
		{link: "https://www.oremanga.net/manga/blue-lock/chapter-367/", wantID: "/manga/blue-lock/chapter-367"},
		{link: "https://www.oremanga.net/manga/blue-lock/chapter-367?x=1#p", wantID: "/manga/blue-lock/chapter-367"},
		{link: "https://oremanga.net/series/blue-lock/chapter-340.2", wantID: "/manga/blue-lock/chapter-340.2"},
		{link: "https://www.oremanga.net/series/blue-lock", wantID: ""},
		{link: "https://www.oremanga.net/manga/blue-lock/", wantID: ""},
	})
}

// TestOremangaFetchChapterKeepsID checks the chapter FetchChapter returns carries
// the reader path as its ID, the one the pasted link is matched by
func TestOremangaFetchChapterKeepsID(t *testing.T) {
	const stream = `{"chapter":{"access":"free","pageCount":1},"pages":[{"src":"https://img.oremanga.net/a.jpg","puzzle":null}]}`
	rt := roundTripFunc(func(req *nethttp.Request) (*nethttp.Response, error) {
		rec := httptest.NewRecorder()
		if req.URL.String() != "https://www.oremanga.net/manga/blue-lock/chapter-246" {
			rec.WriteHeader(nethttp.StatusNotFound)
		} else {
			rec.WriteString(oremangaPush(stream))
		}
		resp := rec.Result()
		resp.Request = req
		return resp, nil
	})
	mhttp.SetRoundTripper(rt)
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	o := NewOremanga(&Grabber{URL: "https://www.oremanga.net/manga/blue-lock", Settings: &Settings{}})
	chapter, err := o.FetchChapter(&Chapter{Number: 246, ID: "/manga/blue-lock/chapter-246"})
	if err != nil {
		t.Fatal(err)
	}
	if chapter.ID != "/manga/blue-lock/chapter-246" || len(chapter.Pages) != 1 {
		t.Errorf("FetchChapter() ID %q, %d pages; want /manga/blue-lock/chapter-246, 1 page", chapter.ID, len(chapter.Pages))
	}
}

// roundTripFunc is an http.RoundTripper that answers each request with f
type roundTripFunc func(*nethttp.Request) (*nethttp.Response, error)

func (f roundTripFunc) RoundTrip(req *nethttp.Request) (*nethttp.Response, error) {
	return f(req)
}
