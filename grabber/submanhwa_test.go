// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSubmanhwaConfig(t *testing.T) {
	page := `<script>var C = {"url":"https://submanhwa.com/lista-capitulos/serie/13616","manga":13616,"offset":30,"total":49,"order":"desc"};</script>`
	if !submanhwaConfigRe.MatchString(page) {
		t.Fatal("submanhwaConfigRe did not match the series page's config")
	}
	if submanhwaConfigRe.MatchString(`<html><body>search</body></html>`) {
		t.Fatal("submanhwaConfigRe matched a page without the config")
	}
}

func TestSubmanhwaSeriesURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://submanhwa.com/serie/el-mesias/1", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias/12.5", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias/12/", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias/12?page=1", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias/12#page", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias/", "https://submanhwa.com/serie/el-mesias/"},
		{"https://mirror.example/serie/el-mesias/1", "https://mirror.example/serie/el-mesias"},
		{"https://mirror.example/search", ""},
	}

	for _, tc := range cases {
		if got := submanhwaSeriesURL(tc.in); got != tc.want {
			t.Errorf("submanhwaSeriesURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

const submanhwaFixturePath = "/serie/el-mesias-y-sus-seguidoras-sin-censura"

func submanhwaLinkCases() []linkCase {
	series := "https://submanhwa.com" + submanhwaFixturePath
	reader := series + "/1"
	want := submanhwaFixturePath + "/1"
	return []linkCase{
		{link: series},
		{link: series + "/"},
		{link: series + "?x=1"},
		{link: series + "#frag"},
		{link: "https://www.submanhwa.com" + submanhwaFixturePath},
		{link: reader, wantID: want},
		{link: reader + "/", wantID: want},
		{link: reader + "?x=1", wantID: want},
		{link: reader + "#frag", wantID: want},
		{link: "https://www.submanhwa.com" + want, wantID: want},
	}
}

func TestSubmanhwaLinkedID(t *testing.T) {
	for _, tc := range submanhwaLinkCases() {
		t.Run(tc.link, func(t *testing.T) {
			m := NewSubmanhwa(&Grabber{URL: tc.link, link: tc.link})
			m.resolveSeriesURL()
			// LinkedIndex matches the ID as sameRelease does, so a trailing slash or query may stay in it
			if got := m.LinkedID(); got != tc.wantID && (tc.wantID == "" || !sameRelease(got, tc.wantID, nil)) {
				t.Fatalf("LinkedID() = %q, want %q", got, tc.wantID)
			}
		})
	}
}

func TestSubmanhwaLinkRoundTrip(t *testing.T) {
	const series = "https://submanhwa.com" + submanhwaFixturePath
	// The recorded listing is trimmed to chapters 49 and 1, with total set to 2.
	const reader = series + "/1"
	linkRoundTrip(t, func(g *Grabber) Site { return NewSubmanhwa(g) }, map[string]string{
		series:       "submanhwa/series.html",
		series + "/": "submanhwa/series.html",
		"https://www.submanhwa.com" + submanhwaFixturePath:                                               "submanhwa/series.html",
		"https://submanhwa.com/lista-capitulos/serie/13616?dl=0&limit=50&offset=0&orden=desc&up=0&vol=0": "submanhwa/chapters.json",
		// the pasted reader has no chapter config, so Test falls back to the series
		reader:       "submanhwa/reader.html",
		reader + "/": "submanhwa/reader.html",
		"https://www.submanhwa.com" + submanhwaFixturePath + "/1": "submanhwa/reader.html",
	}, submanhwaLinkCases())
}

func TestSubManhwaChapterLink(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/serie/title", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<h1 class="serie-title">Title</h1><script>var C = {"url":"/lista-capitulos/serie/12","total":2};</script>`)
	})
	mux.HandleFunc("/lista-capitulos/serie/12", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("offset") {
		case "0":
			fmt.Fprint(w, `{"ok":true,"html":"<div class='lc-row' data-num='2'><a class='lc-n' href='/serie/title/2'>2</a></div>"}`)
		case "1":
			fmt.Fprint(w, `{"ok":true,"html":"<div class='lc-row' data-num='1'><a class='lc-n' href='/serie/title/1'>1</a></div>"}`)
		default:
			http.Error(w, "unexpected offset", http.StatusBadRequest)
		}
	})
	mux.HandleFunc("/serie/title/1", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<div id="all"><img class="img-responsive" data-src="/pages/1.jpg"><img class="img-responsive" data-src="pages/2.jpg"><img src="/wp-content/themes/logo.png"><span class="rd-sb-av"><img src="https://media3.submanhwa.net/avatar.webp" alt="Grupo - NTR"></span></div>`)
	})
	mux.HandleFunc("/serie/title/2", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<div id="all"><img src="/wp-content/themes/logo.png"></div>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	// The host is deliberately absent from the project's registered domains.
	site, issues := NewSite(server.URL+"/serie/title/1?share=1", &Settings{})
	grabber, ok := site.(*SubManhwa)
	if !ok {
		t.Fatalf("NewSite() = %T, want *SubManhwa; issues: %v", site, issues)
	}

	chapters, issues := grabber.FetchChapters()
	if len(issues) != 0 || len(chapters) != 2 {
		t.Fatalf("FetchChapters() = %d chapters, issues: %v", len(chapters), issues)
	}
	if got := grabber.LinkedID(); got != "/serie/title/1?share=1" {
		t.Fatalf("LinkedID() = %q, want /serie/title/1?share=1", got)
	}
	if chapter, err := grabber.FetchChapter(chapters[0]); err == nil || chapter != nil {
		t.Fatalf("FetchChapter() with only a theme image = %+v, %v; want nil and an error", chapter, err)
	}
	chapter, err := grabber.FetchChapter(chapters[1])
	if err != nil {
		t.Fatal(err)
	}
	if chapter.PagesCount != 2 || len(chapter.Pages) != 2 {
		t.Fatalf("expected two valid pages, got %+v", chapter)
	}
	for i, want := range []string{"/pages/1.jpg", "/serie/title/pages/2.jpg"} {
		if got := strings.TrimPrefix(chapter.Pages[i].URL, server.URL); got != want {
			t.Errorf("page %d URL = %q, want %q", i, chapter.Pages[i].URL, server.URL+want)
		}
	}
}

func TestSubManhwaRedirects(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/serie/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/serie/canonical/", http.StatusFound)
	})
	mux.HandleFunc("/serie/canonical/{$}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<h1>Title</h1><script>var C = {"url":"lista-capitulos/serie/13","total":1};</script>`)
	})
	mux.HandleFunc("/serie/canonical/lista-capitulos/serie/13", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"ok":true,"html":"<div class='lc-row' data-num='3'><a class='lc-n' href='3'>3</a></div>"}`)
	})
	mux.HandleFunc("/serie/canonical/3", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/serie/canonical/3/", http.StatusFound)
	})
	mux.HandleFunc("/serie/canonical/3/{$}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<div id="all"><img class="img-responsive" data-src="pages/1.jpg"></div>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	for _, path := range []string{"/serie/redirect", "/serie/canonical/"} {
		site, issues := NewSite(server.URL+path, &Settings{})
		grabber, ok := site.(*SubManhwa)
		if !ok {
			t.Fatalf("NewSite(%q) = %T; issues: %v", path, site, issues)
		}
		// Verify that FetchTitle and FetchChapters share the cached final URL.
		if title, err := grabber.FetchTitle(); title != "Title" || err != nil {
			t.Fatalf("FetchTitle() = %q, %v", title, err)
		}
		chapters, issues := grabber.FetchChapters()
		if len(issues) != 0 || len(chapters) != 1 {
			t.Fatalf("FetchChapters() = %d chapters, issues: %v", len(chapters), issues)
		}
		chapter, err := grabber.FetchChapter(chapters[0])
		if err != nil || len(chapter.Pages) != 1 {
			t.Fatalf("FetchChapter() = %+v, %v", chapter, err)
		}
		if got, want := chapter.Pages[0].URL, server.URL+"/serie/canonical/3/pages/1.jpg"; got != want {
			t.Errorf("page URL = %q, want %q", got, want)
		}
	}
}

func TestSubManhwaRejectsUnrelatedMarkup(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/serie/sample", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<pre>var C = {"url":"/lista-capitulos/serie/13"};</pre><script>var C = {"name":"lista-capitulos"};</script>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	site := NewSubmanhwa(&Grabber{URL: server.URL + "/serie/sample"})
	if ok, err := site.Test(); ok || err != nil {
		t.Fatalf("Test() = %v, %v; want false, nil", ok, err)
	}
}

func TestSubManhwaForeignReaderSkipsSeries(t *testing.T) {
	var seriesHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/serie/x/1", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<h1>Other</h1><div id="all"><img src="/pages/1.jpg"></div>`)
	})
	mux.HandleFunc("/serie/x", func(w http.ResponseWriter, r *http.Request) {
		seriesHits.Add(1)
		fmt.Fprint(w, `<script>var C = {"url":"/lista-capitulos/serie/1"};</script>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	site := NewSubmanhwa(&Grabber{URL: server.URL + "/serie/x/1"})
	if ok, err := site.Test(); ok || err != nil {
		t.Fatalf("Test() = %v, %v; want false, nil", ok, err)
	}
	if n := seriesHits.Load(); n != 0 {
		t.Fatalf("series page fetched %d times, want 0", n)
	}
}

func TestSubManhwaMissingReaderSkipsSeries(t *testing.T) {
	var seriesHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/serie/x", func(w http.ResponseWriter, r *http.Request) {
		seriesHits.Add(1)
		fmt.Fprint(w, `<script>var C = {"url":"/lista-capitulos/serie/1"};</script>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	site := NewSubmanhwa(&Grabber{URL: server.URL + "/serie/x/1"})
	if ok, _ := site.Test(); ok {
		t.Fatal("Test() = true for a reader that answers 404")
	}
	if n := seriesHits.Load(); n != 0 {
		t.Fatalf("series page fetched %d times, want 0", n)
	}
}
