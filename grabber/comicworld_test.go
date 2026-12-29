// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// comicWorldRow is a chapter row of the series page or of the load-more reply
func comicWorldRow(n int, locked bool) string {
	open := fmt.Sprintf(`<a href="https://rinkocomics.com/chapter/serims-iron-rules-chapter-%d/" class="chapter-item">`, n)
	if locked {
		open = fmt.Sprintf(`<a href="#" class="chapter-item is-locked" data-permalink="https://rinkocomics.com/chapter/serims-iron-rules-chapter-%d/">`, n)
	}
	return fmt.Sprintf(`%s<span class="text-sm font-semibold">Chapter %d</span></a>`, open, n)
}

// comicWorldEncode encodes a page list the way a reader's cwPages holds it
func comicWorldEncode(t *testing.T, plain string) string {
	t.Helper()
	key := []byte("0123456789abcdef")
	data := []byte(plain)
	raw := append([]byte{}, key...)
	for i := range data {
		raw = append(raw, data[i]^key[i%16])
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// comicWorldServer serves the routes by path; an unknown one is a 404
func comicWorldServer(t *testing.T, routes map[string]http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// comicWorldFile serves a testdata file
func comicWorldFile(t *testing.T, name string) http.HandlerFunc {
	t.Helper()
	body, err := os.ReadFile("testdata/linked/comicworld/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(body)
	}
}

// TestComicWorldTest checks the theme's markup is matched on the series and the
// reader, and another WordPress page is not
func TestComicWorldTest(t *testing.T) {
	srv := comicWorldServer(t, map[string]http.HandlerFunc{
		"/comic/serims-iron-rules/":             comicWorldFile(t, "series.html"),
		"/chapter/serims-iron-rules-chapter-2/": comicWorldFile(t, "chapter.html"),
		"/about/": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<html><head><title>About</title></head><body><script>var x = 1;</script></body></html>`))
		},
	})

	cases := map[string]bool{
		"/comic/serims-iron-rules/":             true,
		"/chapter/serims-iron-rules-chapter-2/": true,
		"/about/":                               false,
	}
	for path, want := range cases {
		got, err := NewComicWorld(&Grabber{URL: srv.URL + path}).Test()
		if err != nil {
			t.Fatalf("Test(%s) error = %v", path, err)
		}
		if got != want {
			t.Errorf("Test(%s) = %v, want %v", path, got, want)
		}
	}
}

// TestComicWorldListing checks the series page's rows, their numbers and the locked row
func TestComicWorldListing(t *testing.T) {
	srv := comicWorldServer(t, map[string]http.HandlerFunc{
		"/comic/serims-iron-rules/": comicWorldFile(t, "series.html"),
	})

	site := NewComicWorld(&Grabber{URL: srv.URL + "/comic/serims-iron-rules/"})
	title, err := site.FetchTitle()
	if err != nil {
		t.Fatal(err)
	}
	if title != "Serim’s Iron Rules" {
		t.Errorf("FetchTitle() = %q, want the series title once", title)
	}

	chapters, errs := site.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	if len(chapters) != 3 {
		t.Fatalf("FetchChapters() = %d chapters, want 3", len(chapters))
	}
	locked := chapters[0].(*ComicWorldChapter)
	if !locked.Locked || locked.Number != 3 || locked.ID != "/chapter/serims-iron-rules-chapter-3/" {
		t.Errorf("locked row = %+v, want chapter 3 at its permalink, locked", locked)
	}
	if locked.URL != "https://rinkocomics.com/chapter/serims-iron-rules-chapter-3/" {
		t.Errorf("locked row URL = %q, want its permalink", locked.URL)
	}
	if free := chapters[1].(*ComicWorldChapter); free.Locked || free.Number != 2 {
		t.Errorf("free row = %+v, want chapter 2 unlocked", free)
	}
}

// TestComicWorldPaging checks the rows past the first page come from load_more_chapters
// with the nonce, offsets walk on by the reply's count, and the walk stops on an empty reply
func TestComicWorldPaging(t *testing.T) {
	var offsets []string
	srv := comicWorldServer(t, map[string]http.HandlerFunc{
		"/comic/serims-iron-rules/": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<html><head><script>var comicworld_ajax = {"ajax_url":"x","nonce":"TESTNONCE"};</script></head><body>
<h1>Serim’s Iron Rules</h1>
<div id="cwChapters">` + comicWorldRow(3, false) + `</div>
<button id="cwMoreChapters" data-comic-id="21174" data-offset="1" data-order="desc">Show more chapters (2)</button>
</body></html>`))
		},
		"/wp-admin/admin-ajax.php": func(w http.ResponseWriter, r *http.Request) {
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm() error = %v", err)
			}
			if r.PostForm.Get("nonce") != "TESTNONCE" || r.PostForm.Get("action") != "load_more_chapters" || r.PostForm.Get("comic_id") != "21174" {
				t.Errorf("ajax form = %v, want the nonce, action and comic id", r.PostForm)
			}
			offset := r.PostForm.Get("offset")
			offsets = append(offsets, offset)
			html, count := "", 0
			if offset == "1" {
				html, count = comicWorldRow(2, false)+comicWorldRow(1, false), 2
			}
			body, _ := json.Marshal(map[string]any{
				"success": true,
				"data":    map[string]any{"html": html, "count": count},
			})
			_, _ = w.Write(body)
		},
	})

	site := NewComicWorld(&Grabber{URL: srv.URL + "/comic/serims-iron-rules/"})
	chapters, errs := site.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	if len(chapters) != 3 {
		t.Fatalf("FetchChapters() = %d chapters, want 3", len(chapters))
	}
	if strings.Join(offsets, ",") != "1,3" {
		t.Errorf("load-more offsets = %v, want 1 then 3", offsets)
	}
}

// TestComicWorldAjaxFailure checks a load-more reply with success false is an error, not a short list
func TestComicWorldAjaxFailure(t *testing.T) {
	srv := comicWorldServer(t, map[string]http.HandlerFunc{
		"/comic/serims-iron-rules/": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<html><head><script>var comicworld_ajax = {"ajax_url":"x","nonce":"TESTNONCE"};</script></head><body>
<div id="cwChapters">` + comicWorldRow(3, false) + `</div>
<button id="cwMoreChapters" data-comic-id="21174" data-offset="1"></button>
</body></html>`))
		},
		"/wp-admin/admin-ajax.php": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"success":false,"data":{"message":"bad nonce"}}`))
		},
	})

	site := NewComicWorld(&Grabber{URL: srv.URL + "/comic/serims-iron-rules/"})
	_, errs := site.FetchChapters()
	if len(errs) == 0 {
		t.Fatal("FetchChapters() returned no error for a failed load-more reply")
	}
}

// TestComicWorldRepeatedReply checks a reply that counts rows but adds none is an
// error, not a short list
func TestComicWorldRepeatedReply(t *testing.T) {
	srv := comicWorldServer(t, map[string]http.HandlerFunc{
		"/comic/serims-iron-rules/": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<html><head><script>var comicworld_ajax = {"ajax_url":"x","nonce":"TESTNONCE"};</script></head><body>
<div id="cwChapters">` + comicWorldRow(3, false) + `</div>
<button id="cwMoreChapters" data-comic-id="21174" data-offset="1"></button>
</body></html>`))
		},
		"/wp-admin/admin-ajax.php": func(w http.ResponseWriter, _ *http.Request) {
			body, _ := json.Marshal(map[string]any{
				"success": true,
				"data":    map[string]any{"html": comicWorldRow(3, false), "count": 1},
			})
			_, _ = w.Write(body)
		},
	})

	site := NewComicWorld(&Grabber{URL: srv.URL + "/comic/serims-iron-rules/"})
	_, errs := site.FetchChapters()
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "repeated at offset 1") {
		t.Fatalf("FetchChapters() errors = %v, want one repeated-at-offset-1 error", errs)
	}
}

// TestComicWorldDecode checks the reader's page list decodes, and refuses each broken form
func TestComicWorldDecode(t *testing.T) {
	page := func(payload string) string {
		return `<script type="text/plain" id="cwPages">` + payload + `</script>`
	}
	valid := comicWorldEncode(t, `["https://cdn.rinkocomics.com/a/01.webp","https://cdn.rinkocomics.com/a/02.webp"]`)

	cases := []struct {
		name    string
		html    string
		want    int
		wantErr bool
	}{
		{"valid", page(valid), 2, false},
		{"missing cwPages", `<html></html>`, 0, true},
		{"reordered tag", `<script id='cwPages' type="text/plain">` + valid + `</script>`, 2, false},
		{"too short", page(base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))), 0, true},
		{"bad base64", page("!!!not base64!!!"), 0, true},
		{"bad JSON", page(comicWorldEncode(t, `["unterminated`)), 0, true},
		{"radar URLs", page(comicWorldEncode(t, `["https://rinkocomics.com/wp-admin/admin-ajax.php?action=cw_radar_page&p=1"]`)), 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			urls, err := comicWorldPages(c.html)
			if (err != nil) != c.wantErr {
				t.Fatalf("comicWorldPages() error = %v, wantErr %v", err, c.wantErr)
			}
			if len(urls) != c.want {
				t.Errorf("comicWorldPages() = %d pages, want %d", len(urls), c.want)
			}
		})
	}
}

// TestComicWorldLinkRoundTrip checks a pasted chapter or series link lands on its listed chapter
func TestComicWorldLinkRoundTrip(t *testing.T) {
	const series = "https://rinkocomics.com/comic/serims-iron-rules/"
	const chapter2 = "https://rinkocomics.com/chapter/serims-iron-rules-chapter-2/"
	const chapter3 = "https://rinkocomics.com/chapter/serims-iron-rules-chapter-3/"
	fixtures := map[string]string{
		series:   "comicworld/series.html",
		chapter2: "comicworld/chapter.html",
		"https://rinkocomics.com/chapter/serims-iron-rules-chapter-2": "comicworld/chapter.html",
		chapter3: "comicworld/chapter.html",
		"https://www.rinkocomics.com/chapter/serims-iron-rules-chapter-2/": "comicworld/chapter.html",
	}
	cases := []linkCase{
		{link: series, wantID: ""},
		{link: chapter2, wantID: "/chapter/serims-iron-rules-chapter-2/"},
		{link: "https://rinkocomics.com/chapter/serims-iron-rules-chapter-2", wantID: "/chapter/serims-iron-rules-chapter-2/"},
		{link: chapter2 + "?ref=share", wantID: "/chapter/serims-iron-rules-chapter-2/"},
		{link: "https://www.rinkocomics.com/chapter/serims-iron-rules-chapter-2/", wantID: "/chapter/serims-iron-rules-chapter-2/"},
		{link: chapter3, wantID: "/chapter/serims-iron-rules-chapter-3/"},
	}
	const mismatch = "https://rinkocomics.com/chapter/dont-look-for-the-revived-villainess-chapter-30/"
	const villainess = "https://rinkocomics.com/comic/dont-look-for-the-resurrected-villainess/"
	fixtures[mismatch] = "comicworld/mismatch-chapter.html"
	fixtures[villainess] = "comicworld/villainess-series.html"
	cases = append(cases, linkCase{link: mismatch, wantID: "/chapter/dont-look-for-the-revived-villainess-chapter-30/"})
	linkRoundTrip(t, func(g *Grabber) Site { return NewComicWorld(g) }, fixtures, cases)
}

// TestComicWorldSeriesOfChapter checks a chapter link loads the series its reader
// links back to, even when the chapter's slug names another series
func TestComicWorldSeriesOfChapter(t *testing.T) {
	const chapterPath = "/chapter/dont-look-for-the-revived-villainess-chapter-30/"
	const seriesPath = "/comic/dont-look-for-the-resurrected-villainess/"
	cases := []struct {
		name   string
		reader string
		want   string // the series path, "" for an error
	}{
		{"back link", "mismatch", seriesPath},
		{"no back link", "", ""},
		{"back link on another host", "other", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := comicWorldServer(t, map[string]http.HandlerFunc{
				chapterPath: func(w http.ResponseWriter, _ *http.Request) {
					switch c.reader {
					case "mismatch":
						_, _ = w.Write(comicWorldReader(t, "mismatch-chapter.html"))
					case "other":
						_, _ = w.Write([]byte(`<html><body>comicworld_ajax<div id="cwPages"></div><a href="https://example.com/comic/x/" aria-label="Back to the series">x</a></body></html>`))
					default:
						_, _ = w.Write([]byte(`<html><body>comicworld_ajax<div id="cwPages"></div></body></html>`))
					}
				},
			})

			site := &ComicWorld{Grabber: &Grabber{URL: srv.URL + chapterPath}}
			err := site.resolveSeriesURL()
			if c.want == "" {
				if err == nil {
					t.Fatalf("resolveSeriesURL() = nil, want an error (URL %s)", site.URL)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if want := srv.URL + c.want; site.URL != want {
				t.Errorf("resolveSeriesURL() = %s, want %s", site.URL, want)
			}
		})
	}
}

// comicWorldReader returns a testdata reader page's body
func comicWorldReader(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/linked/comicworld/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
