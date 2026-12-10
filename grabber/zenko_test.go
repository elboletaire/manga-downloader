// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestZenkoTest(t *testing.T) {
	cases := []struct {
		url  string
		want bool
		id   string
	}{
		{"https://zenko.online/titles/1225", true, "1225"},
		// a reader URL (the second number is a chapter id) loads its series
		{"https://zenko.online/titles/1225/20377", true, "1225"},
		{"https://www.zenko.online/titles/1225?x=1", true, "1225"},
		{"https://zenko.online/", false, ""},
		{"https://zenko.online/titles/abc", false, ""},
		{"https://notzenko.online/titles/1225", false, ""},
	}

	for _, c := range cases {
		z := &Zenko{Grabber: &Grabber{URL: c.url}}
		got, err := z.Test()
		if err != nil || got != c.want {
			t.Errorf("Test(%q) = %v, %v, want %v", c.url, got, err, c.want)
			continue
		}
		if !c.want {
			continue
		}
		if id, err := z.seriesID(); err != nil || id != c.id {
			t.Errorf("seriesID(%q) = %q, %v, want %q", c.url, id, err, c.id)
		}
	}
}

func TestZenkoLinkedID(t *testing.T) {
	cases := []struct {
		url  string
		want string
	}{
		{"https://zenko.online/titles/1225", ""},
		{"https://zenko.online/titles/1225/", ""},
		{"https://zenko.online/titles/1225/20377", "20377"},
		{"https://zenko.online/titles/1225/20377/", "20377"},
		{"https://zenko.online/titles/1225/20377?x=1", "20377"},
		{"https://zenko.online/titles/1225/20377#frag", "20377"},
		{"https://www.zenko.online/titles/1225/20377", "20377"},
	}

	for _, c := range cases {
		z := NewZenko(&Grabber{URL: c.url})
		if got := z.LinkedID(); got != c.want {
			t.Errorf("LinkedID(%q) = %q, want %q", c.url, got, c.want)
		}
	}
}

const zenkoSep = "@#%&;№%#&**#!@"

// zenkoServer serves a fake api in the shapes the Zenko reader extension
// (keiyoushi) reads: a title, a flat chapter list, and a chapter's pages
func zenkoServer(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	withReferer := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Referer") != "https://zenko.online/" {
				t.Errorf("%s: Referer %q", r.URL, r.Header.Get("Referer"))
			}
			next(w, r)
		}
	}
	mux.HandleFunc("/titles/1225", withReferer(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"id":1225,"name":"Назва","engName":"Name","coverImg":"c.jpg","ageLimit":16,"author":{"ageLimit":"18"}}`)
	}))
	mux.HandleFunc("/titles/1225/chapters", withReferer(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[`+
			`{"id":20378,"name":"2`+zenkoSep+`12.5`+zenkoSep+`Кінець","titleId":1225,"publisher":{"name":"Team"}},`+
			`{"id":20377,"name":"1`+zenkoSep+`1","titleId":1225,"publisher":null},`+
			`{"id":20375,"name":" 3 `+zenkoSep+` 3,5 `+zenkoSep+`Спецвипуск","titleId":1225},`+
			`{"id":20376,"name":"Анонс","titleId":1225}]`)
	}))
	mux.HandleFunc("/chapters/20377", withReferer(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"id":20377,"name":"1`+zenkoSep+`1","titleId":1225,"pages":[`+
			`{"order":2,"content":"b.webp"},{"order":1,"content":"a.webp"},{"order":3,"content":"https://cdn.example/c.webp"},{"order":4,"content":""}]}`)
	}))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestZenkoSeries(t *testing.T) {
	server := zenkoServer(t)
	oldApi, oldStorage := zenkoApi, zenkoStorage
	zenkoApi, zenkoStorage = server.URL, "https://storage.example"
	defer func() { zenkoApi, zenkoStorage = oldApi, oldStorage }()

	z := NewZenko(&Grabber{URL: "https://zenko.online/titles/1225/20377", Settings: &Settings{}})

	title, err := z.FetchTitle()
	if err != nil || title != "Назва" {
		t.Fatalf("FetchTitle() = %q, %v", title, err)
	}

	chapters, errs := z.FetchChapters()
	if len(errs) != 0 {
		t.Errorf("FetchChapters() errors = %v, want none", errs)
	}
	want := []struct {
		id     string
		number float64
		volume int
		label  string
		group  string
	}{
		{"20378", 12.5, 2, "Кінець", "Team"},
		{"20377", 1, 1, "Chapter 1", ""},
		{"20375", 3.5, 3, "Спецвипуск", ""},
		// the announcement has no number: listed unnumbered, under its name
		{"20376", 0, 0, "Анонс", ""},
	}
	if len(chapters) != len(want) {
		t.Fatalf("FetchChapters() = %d chapters, want %d", len(chapters), len(want))
	}
	for i, w := range want {
		c := chapters[i].(*ZenkoChapter)
		if c.ID != w.id || c.Number != w.number || c.Volume != w.volume || ChapterLabel(c) != w.label || c.Group != w.group || c.Language != "uk" {
			t.Errorf("chapter %d = (%q, %v, vol %d, %q, %q, %q), want %+v", i, c.ID, c.Number, c.Volume, ChapterLabel(c), c.Group, c.Language, w)
		}
	}

	if style := labelOf(chapters[3]).Style; style != LabelUnnumbered {
		t.Errorf("announcement style = %v, want unnumbered", style)
	}

	chapter, err := z.FetchChapter(chapters[1])
	if err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}
	if chapter.ID != "20377" || chapter.PagesCount != 3 || ChapterLabel(chapter) != "Chapter 1" {
		t.Errorf("FetchChapter() = ID %q, %d pages, label %q", chapter.ID, chapter.PagesCount, ChapterLabel(chapter))
	}
	// a page with an empty content is dropped, one with a full URL is kept as it is
	for i, url := range []string{"https://storage.example/a.webp", "https://storage.example/b.webp", "https://cdn.example/c.webp"} {
		if p := chapter.Pages[i]; p.URL != url || p.Number != int64(i+1) {
			t.Errorf("page %d = %d %q, want %q", i, p.Number, p.URL, url)
		}
	}
}
