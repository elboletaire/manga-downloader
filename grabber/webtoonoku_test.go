package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebtoonOkuChapterTitles(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/manhwa/title/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<h1 class="manga-title-main">Title</h1><div id="chapterList">
<a class="chapter-box" href="/title-chapter-1/"><span class="chapter-num">Ch 1</span></a>
<a class="chapter-box" href="/title-chapter-12.5/"><span class="chapter-num">Ch 12.5</span></a></div>`)
	})
	mux.HandleFunc("/title-chapter-12.5/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<h1 class="reader-title"><a href="/manhwa/title/">Title</a></h1>
<div id="readerImages"><img data-src="/pages/1.jpg"></div>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	for _, tc := range []struct{ name, path, id string }{
		{"series", "/manhwa/title/", ""},
		{"chapter", "/title-chapter-12.5/", "/title-chapter-12.5/"},
		{"no trailing slash", "/title-chapter-12.5", "/title-chapter-12.5/"},
		{"query", "/title-chapter-12.5/?x=1", "/title-chapter-12.5/"},
		{"fragment", "/title-chapter-12.5/#frag", "/title-chapter-12.5/"},
		{"share query", "/title-chapter-12.5/?share=1", "/title-chapter-12.5/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site, issues := NewSite(server.URL+tc.path, &Settings{})
			plain, ok := site.(*PlainHTML)
			if !ok {
				t.Fatalf("NewSite() = %T, issues: %v", site, issues)
			}
			chapters, issues := plain.FetchChapters()
			if len(chapters) != 2 || len(issues) != 0 {
				t.Fatalf("FetchChapters() = %d chapters, issues: %v", len(chapters), issues)
			}
			for i, want := range []float64{1, 12.5} {
				if ch := chapters[i]; ch.GetNumber() != want || ch.GetTitle() != "" {
					t.Errorf("chapter %d = %v %q, want %v and no title", i, ch.GetNumber(), ch.GetTitle(), want)
				}
			}
			if got := plain.LinkedID(); got != tc.id {
				t.Errorf("LinkedID() = %q, want %q", got, tc.id)
			}
		})
	}

	// the www. spelling of the same chapter names it too
	site, _ := NewSite(server.URL+"/title-chapter-12.5/", &Settings{})
	plain := site.(*PlainHTML)
	if _, issues := plain.FetchChapters(); len(issues) != 0 {
		t.Fatalf("FetchChapters() issues: %v", issues)
	}
	plain.link = "https://www.webtoonoku.org/title-chapter-12.5/"
	if got := plain.LinkedID(); got != "/title-chapter-12.5/" {
		t.Errorf("LinkedID(www) = %q, want %q", got, "/title-chapter-12.5/")
	}
}
