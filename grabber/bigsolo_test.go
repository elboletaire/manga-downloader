// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// the series page's placeholder, with the chapter volumes the site writes: a
// string, "" for none, one with spaces around it, and mistyped ones (a decimal, a
// negative, null, a bare number), which must not fail the whole series
const bigsoloTestPage = `<html><body>
<script id="series-data-placeholder" type="application/json">
{"title":"Some Series","chapters":{
	"1":{"title":"One","volume":"1","source":{"service":"imgchest","id":"a1"}},
	"2":{"title":"Two","volume":"","source":{"service":"imgchest","id":"a2"}},
	"3":{"title":"Three","volume":" 2 ","source":{"service":"imgchest","id":"a3"}},
	"4":{"title":"Four","source":{"service":"imgchest","id":"a4"}},
	"5":{"title":"Five","volume":10.5,"source":{"service":"imgchest","id":"a5"}},
	"6":{"title":"Six","volume":-1,"source":{"service":"imgchest","id":"a6"}},
	"7":{"title":"Seven","volume":null,"source":{"service":"imgchest","id":"a7"}},
	"8":{"title":"Eight","volume":3,"source":{"service":"imgchest","id":"a8"}}
}}
</script></body></html>`

// the chapters' volumes come from the series JSON, 0 when it's empty or missing
func TestBigsoloVolumes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(bigsoloTestPage))
	}))
	defer srv.Close()

	b := NewBigsolo(&Grabber{URL: srv.URL + "/manga/some-series", Settings: &Settings{}})
	chapters, errs := b.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors = %v", errs)
	}

	want := map[float64]int{1: 1, 2: 0, 3: 2, 4: 0, 5: 0, 6: 0, 7: 0, 8: 3}
	if len(chapters) != len(want) {
		t.Fatalf("FetchChapters() got %d chapters, want %d", len(chapters), len(want))
	}
	for _, c := range chapters {
		if got := VolumeOf(c); got != want[c.GetNumber()] {
			t.Errorf("chapter %v volume = %d, want %d", c.GetNumber(), got, want[c.GetNumber()])
		}
	}
}

// the old single-segment series links move to /manga/{slug}; the rest are left alone
func TestBigsoloSeriesURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"https://bigsolo.org/wind-breaker", "https://bigsolo.org/manga/wind-breaker"},
		{"https://bigsolo.org/wind-breaker/", "https://bigsolo.org/manga/wind-breaker"},
		{"https://www.bigsolo.org/wind-breaker", "https://www.bigsolo.org/manga/wind-breaker"},
		{"https://bigsolo.org/manga/wind-breaker", "https://bigsolo.org/manga/wind-breaker"},
		{"https://bigsolo.org/manga/wind-breaker/episodes", "https://bigsolo.org/manga/wind-breaker/episodes"},
		{"https://bigsolo.org/manga", "https://bigsolo.org/manga"},
		{"https://bigsolo.org/", "https://bigsolo.org/"},
		{"https://bigsolo.org", "https://bigsolo.org"},
		{"https://example.org/wind-breaker", "https://example.org/wind-breaker"},
		// chapter links, with a page, a decimal key, a trailing slash or a query
		{"https://bigsolo.org/manga/wind-breaker/222", "https://bigsolo.org/manga/wind-breaker"},
		{"https://bigsolo.org/manga/wind-breaker/222/1", "https://bigsolo.org/manga/wind-breaker"},
		{"https://bigsolo.org/manga/osananananajimi/18.5", "https://bigsolo.org/manga/osananananajimi"},
		{"https://bigsolo.org/manga/wind-breaker/222/", "https://bigsolo.org/manga/wind-breaker"},
		{"https://bigsolo.org/manga/wind-breaker/222/1/?x=1", "https://bigsolo.org/manga/wind-breaker?x=1"},
	}
	for _, tt := range tests {
		if got := bigsoloSeriesURL(tt.in); got != tt.want {
			t.Errorf("bigsoloSeriesURL(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// the series page's chapters from /data/reader: a bigsolo source, a decimal key,
// and a licensed chapter with no source at all
const bigsoloReaderSeriesPage = `<html><body>
<script id="series-data-placeholder" type="application/json">
{"title":"Some Series","slug":"some-series","chapters":{
	"1":{"title":"One","source":{"service":"bigsolo","id":"c1"}},
	"18.5":{"title":"Eighteen and a half","source":{"service":"bigsolo","id":"c185"}},
	"2":{"title":"Two","licensed":true}
}}
</script></body></html>`

// the chapter's images come shuffled; the third has no url, so it's built from the CDN path
const bigsoloReaderChapter = `{"work":{"id":"w1"},"chapter":{"id":"c1","number":1,"images":[
	{"filename":"003.jpeg","position":3},
	{"filename":"001.jpeg","position":1,"url":"https://cdn.bigsolo.org/works/w1/chapters/c1/001.jpeg"},
	{"filename":"002.jpeg","position":2,"url":"https://cdn.bigsolo.org/works/w1/chapters/c1/002.jpeg"}
]}}`

// the chapter 18.5 reader, requested by its decimal key as the series JSON writes it
const bigsoloReaderDecimal = `{"work":{"id":"w1"},"chapter":{"id":"c185","images":[
	{"filename":"001.jpeg","position":1,"url":"https://cdn.bigsolo.org/works/w1/chapters/c185/001.jpeg"}
]}}`

// bigsolo chapters are read from /data/reader, licensed ones are listed locked
func TestBigsoloReaderChapters(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manga/some-series":
			w.Write([]byte(bigsoloReaderSeriesPage))
		case "/data/reader/some-series/1":
			w.Write([]byte(bigsoloReaderChapter))
		case "/data/reader/some-series/18.5":
			w.Write([]byte(bigsoloReaderDecimal))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	b := NewBigsolo(&Grabber{URL: srv.URL + "/manga/some-series", Settings: &Settings{}})
	chapters, errs := b.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors = %v", errs)
	}
	if len(chapters) != 3 {
		t.Fatalf("FetchChapters() got %d chapters, want 3", len(chapters))
	}

	locked := map[float64]bool{}
	for _, c := range chapters {
		locked[c.GetNumber()] = c.(*BigsoloChapter).Locked
	}
	if !locked[2] || locked[1] || locked[18.5] {
		t.Errorf("locked = %v, want only chapter 2 locked", locked)
	}

	for _, c := range chapters {
		if c.GetNumber() == 2 {
			if _, err := b.FetchChapter(c); err == nil {
				t.Error("FetchChapter of a licensed chapter = nil error, want one")
			}
		}
	}

	first := findBigsoloChapter(t, chapters, 1)
	chapter, err := b.FetchChapter(first)
	if err != nil {
		t.Fatalf("FetchChapter(1) error: %v", err)
	}
	wantURLs := []string{
		"https://cdn.bigsolo.org/works/w1/chapters/c1/001.jpeg",
		"https://cdn.bigsolo.org/works/w1/chapters/c1/002.jpeg",
		"https://cdn.bigsolo.org/works/w1/chapters/c1/003.jpeg",
	}
	if len(chapter.Pages) != len(wantURLs) {
		t.Fatalf("FetchChapter(1) got %d pages, want %d", len(chapter.Pages), len(wantURLs))
	}
	for i, p := range chapter.Pages {
		if p.URL != wantURLs[i] || p.Number != int64(i+1) {
			t.Errorf("page %d = {%d %q}, want {%d %q}", i, p.Number, p.URL, i+1, wantURLs[i])
		}
	}

	decimal, err := b.FetchChapter(findBigsoloChapter(t, chapters, 18.5))
	if err != nil {
		t.Fatalf("FetchChapter(18.5) error: %v", err)
	}
	if len(decimal.Pages) != 1 || decimal.Pages[0].URL != "https://cdn.bigsolo.org/works/w1/chapters/c185/001.jpeg" {
		t.Errorf("FetchChapter(18.5) pages = %+v", decimal.Pages)
	}
}

func findBigsoloChapter(t *testing.T, chapters Filterables, number float64) Filterable {
	t.Helper()
	for _, c := range chapters {
		if c.GetNumber() == number {
			return c
		}
	}
	t.Fatalf("no chapter %v", number)
	return nil
}

// a site's flags decode as bools, numbers or strings, and anything else is false
func TestJSONBool(t *testing.T) {
	tests := []struct {
		json string
		want bool
	}{
		{`true`, true}, {`false`, false}, {`1`, true}, {`0`, false}, {`2.5`, true},
		{`"true"`, true}, {`"false"`, false}, {`"1"`, false}, {`""`, false},
		{`null`, false}, {`[]`, false}, {`{}`, false},
	}
	for _, tt := range tests {
		var b jsonBool
		if err := json.Unmarshal([]byte(tt.json), &b); err != nil {
			t.Errorf("Unmarshal(%s) error = %v", tt.json, err)
			continue
		}
		if bool(b) != tt.want {
			t.Errorf("Unmarshal(%s) = %v, want %v", tt.json, b, tt.want)
		}
	}
}

// a position decodes as a number or a numeric string, and anything else is 0
func TestJSONInt(t *testing.T) {
	tests := []struct {
		json string
		want int
	}{
		{`3`, 3}, {`3.9`, 3}, {`"7"`, 7}, {`" 7 "`, 7}, {`"7.5"`, 7},
		{`"abc"`, 0}, {`""`, 0}, {`"NaN"`, 0}, {`"Inf"`, 0},
		{`null`, 0}, {`true`, 0}, {`[]`, 0},
	}
	for _, tt := range tests {
		var n jsonInt
		if err := json.Unmarshal([]byte(tt.json), &n); err != nil {
			t.Errorf("Unmarshal(%s) error = %v", tt.json, err)
			continue
		}
		if int(n) != tt.want {
			t.Errorf("Unmarshal(%s) = %d, want %d", tt.json, n, tt.want)
		}
	}
}

// the series slug is the segment after /manga/, for series and chapter paths alike
func TestBigsoloSlug(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/manga/wind-breaker", "wind-breaker"},
		{"/manga/wind-breaker/", "wind-breaker"},
		{"/manga/wind-breaker/222/1", "wind-breaker"},
		{"/manga/osananananajimi/18.5", "osananananajimi"},
		{"/wind-breaker", "wind-breaker"},
	}
	for _, tt := range tests {
		if got := bigsoloSlug(tt.in); got != tt.want {
			t.Errorf("bigsoloSlug(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
