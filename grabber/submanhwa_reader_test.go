package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
		fmt.Fprint(w, `<div id="all"><img class="img-responsive" data-src="/pages/1.jpg"><img class="img-responsive" data-src="pages/2.jpg"><img src="/wp-content/themes/logo.png"></div>`)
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
	if got := grabber.LinkedID(); got != "/serie/title/1" {
		t.Fatalf("LinkedID() = %q, want /serie/title/1", got)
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
		fmt.Fprint(w, `<div id="all"><img data-src="pages/1.jpg"></div>`)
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
