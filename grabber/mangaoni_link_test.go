package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMangaOniChapterLink(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/manga/title", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<h1 class="post-title">Title</h1>
<a href="/lector/title/261/"><h3 class="entry-title-h2">Capítulo 1</h3></a>
<a href="/lector/title/261-extra/"><h3 class="entry-title-h2">Capítulo 1.5</h3></a>
<a href="/lector/title/262/"><h3 class="entry-title-h2">Capítulo 2</h3></a>`)
	})
	mux.HandleFunc("/lector/title/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<a class="ajp" href="/manga/title">Title</a><div id="chapter-images"></div>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	for _, tc := range []struct{ path, want string }{
		{"/lector/title/261/", "/lector/title/261"},
		{"/lector/title/261/cascada/?share=1", "/lector/title/261"},
		{"/lector/title/261-extra/", "/lector/title/261-extra"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			site, issues := NewSite(server.URL+tc.path, &Settings{})
			plain, ok := site.(*PlainHTML)
			if !ok {
				t.Fatalf("NewSite() = %T, want *PlainHTML; issues: %v", site, issues)
			}
			if chapters, issues := plain.FetchChapters(); len(chapters) != 3 || len(issues) != 0 {
				t.Fatalf("FetchChapters() = %d chapters, issues: %v", len(chapters), issues)
			}
			if got := plain.LinkedID(); got != tc.want {
				t.Fatalf("LinkedID() = %q, want %q", got, tc.want)
			}
		})
	}
}
