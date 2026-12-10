// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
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

// TestMangaOniLinkRoundTrip lands pasted reader links on the chapter they are a
// page of, the cascade view and the host variants included.
func TestMangaOniLinkRoundTrip(t *testing.T) {
	const series = "https://manga-oni.com/manga/tokyo-ghoul/"
	const reader = "https://manga-oni.com/lector/tokyo-ghoul/433/"
	const want = "/lector/tokyo-ghoul/433"
	fixtures := map[string]string{
		series: "mangaoni/series.html",
		reader: "mangaoni/reader.html",
		"https://manga-oni.com/lector/tokyo-ghoul/433":          "mangaoni/reader.html",
		"https://manga-oni.com/lector/tokyo-ghoul/433/cascada/": "mangaoni/reader.html",
		"https://www.manga-oni.com/lector/tokyo-ghoul/433/":     "mangaoni/reader.html",
		"https://manga-oni.com/manga/tokyo-ghoul":               "mangaoni/series.html",
		"https://www.manga-oni.com/manga/tokyo-ghoul/":          "mangaoni/series.html",
		"https://www.manga-oni.com/manga/tokyo-ghoul":           "mangaoni/series.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewPlainHTML(g) }, fixtures, []linkCase{
		{link: reader, wantID: want},
		{link: reader + "?x=1", wantID: want},
		{link: reader + "#p", wantID: want},
		{link: "https://manga-oni.com/lector/tokyo-ghoul/433", wantID: want},
		{link: "https://manga-oni.com/lector/tokyo-ghoul/433/cascada/", wantID: want},
		{link: "https://www.manga-oni.com/lector/tokyo-ghoul/433/", wantID: want},
		{link: series, wantID: ""},
	})
}

func TestMangaOniDoesNotClaimNoraNoFansub(t *testing.T) {
	html, err := os.ReadFile("testdata/volumes/noranofansub_series.html")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(html)
	}))
	defer server.Close()

	site := NewPlainHTML(&Grabber{URL: server.URL + "/lector/series/your-royal-highness-is-happy/"})
	if ok, err := site.Test(); !ok || err != nil {
		t.Fatalf("Test() = %v, %v", ok, err)
	}
	if got := site.site.Rows; got != ".list .element" {
		t.Fatalf("matched %q instead of NoraNoFansub's rows", got)
	}
	chapters, errs := site.FetchChapters()
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	found := map[float64]bool{}
	for _, ch := range chapters {
		found[ch.GetNumber()] = true
	}
	if !found[40] || !found[41] {
		t.Fatalf("missing NoraNoFansub chapters 40 and 41, got %v", found)
	}
}

func TestUnicapImages(t *testing.T) {
	raw := base64.StdEncoding.EncodeToString([]byte(`https://oni.example/manga/261/||["001.jpg","002.webp"]||262`))
	html := `<script>var unicap = '` + raw + `';</script>`
	want := []string{
		"https://oni.example/manga/261/001.jpg",
		"https://oni.example/manga/261/002.webp",
	}
	if got := unicapImages(html); !reflect.DeepEqual(got, want) {
		t.Fatalf("unicapImages() = %#v, want %#v", got, want)
	}
	if got := unicapImages(`<html></html>`); got != nil {
		t.Fatalf("unicapImages() = %#v, want nil", got)
	}
}
