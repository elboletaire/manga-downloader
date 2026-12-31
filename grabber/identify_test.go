// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// identifyFixtureDir holds the trimmed pages the identification tests serve.
const identifyFixtureDir = "testdata/identify"

// identifyServer serves fixture files by path. Each fixture is captured from a
// real site, so its links point at that site's origin; ServeHTTP swaps the
// origin for the test server, which keeps every follow-up request offline.
type identifyServer struct {
	// origin is the real site's origin as written in the fixtures
	origin string
	// base is the test server's URL, set once it is started
	base string
	// routes maps a request path to the fixture file that answers it
	routes map[string]string
}

func (s *identifyServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	file, ok := s.routes[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	body, err := os.ReadFile(filepath.Join(identifyFixtureDir, file))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	contentType := "text/html; charset=utf-8"
	if strings.HasSuffix(file, ".json") {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write([]byte(strings.ReplaceAll(string(body), s.origin, s.base)))
}

// requestCounter counts the requests a test server receives, per path
type requestCounter struct {
	mu   sync.Mutex
	hits map[string]int
}

// count returns how many requests path has received
func (c *requestCounter) count(path string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits[path]
}

// newCountingServer starts a test server that answers with handler and counts
// each request by its path
func newCountingServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *requestCounter) {
	t.Helper()

	counter := &requestCounter{hits: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		counter.mu.Lock()
		counter.hits[r.URL.Path]++
		counter.mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(srv.Close)

	return srv, counter
}

// newIdentifyServer starts a test server answering routes from origin's fixtures.
func newIdentifyServer(t *testing.T, origin string, routes map[string]string) *httptest.Server {
	t.Helper()

	handler := &identifyServer{origin: origin, routes: routes}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	handler.base = srv.URL

	return srv
}

// newFixtureServer serves routes from origin's fixtures and counts the requests
// per path, returning the server's URL
func newFixtureServer(t *testing.T, origin string, routes map[string]string) (string, *requestCounter) {
	t.Helper()

	ident := &identifyServer{origin: origin, routes: routes}
	srv, hits := newCountingServer(t, ident.ServeHTTP)
	ident.base = srv.URL

	return srv.URL, hits
}

// countingRoundTripper counts the requests it receives, answering each with
// body, or failing it with err when set
type countingRoundTripper struct {
	body string
	err  error
	hits atomic.Int32
}

func (c *countingRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	c.hits.Add(1)
	if c.err != nil {
		return nil, c.err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(c.body)), Header: http.Header{}, Request: req}, nil
}

// TestIdentifySiteOrder checks which grabber IdentifySite hands each kind of
// page to. The domain-matched grabbers can't run against 127.0.0.1, so these
// cases cover the markup-matched ones and the order they're tried in.
func TestIdentifySiteOrder(t *testing.T) {
	cases := []struct {
		name   string
		origin string
		// path is the page to identify, relative to the test server
		path   string
		routes map[string]string
		// want is a typed nil of the grabber expected to win, or nil for none
		want Site
		// rows is the Rows selector of the PlainHTML entry expected to win, when set
		rows string
	}{
		{
			name:   "asmotoon series page",
			origin: "https://asmotoon.com",
			path:   "/tadaima-taikichuu-nitsuki",
			routes: map[string]string{
				"/tadaima-taikichuu-nitsuki": "asmotoon_series.html",
			},
			want: (*Meowing)(nil),
		},
		{
			name:   "asmotoon reader page",
			origin: "https://asmotoon.com",
			path:   "/tadaima-taikichuu-nitsuki-chapter-1",
			routes: map[string]string{
				"/tadaima-taikichuu-nitsuki-chapter-1": "asmotoon_reader.html",
			},
			want: (*Meowing)(nil),
		},
		{
			name:   "lunatoons reader page",
			origin: "https://lunatoons.net",
			path:   "/rita-the-oracles-chosen-chapter-1",
			routes: map[string]string{
				"/rita-the-oracles-chosen-chapter-1": "lunatoons_reader.html",
			},
			want: (*Meowing)(nil),
		},
		{
			name:   "toonkotsu series page",
			origin: "https://toonkotsu.com",
			path:   "/manga/wzgnh5s5k",
			routes: map[string]string{
				"/manga/wzgnh5s5k": "toonkotsu_series.html",
			},
			want: (*Toonkotsu)(nil),
		},
		{
			name:   "toonkotsu reader page",
			origin: "https://toonkotsu.com",
			path:   "/read/wzgnh5s5k~x~usgmbaimj3qf~ch0038",
			routes: map[string]string{
				"/read/wzgnh5s5k~x~usgmbaimj3qf~ch0038": "toonkotsu_reader.html",
			},
			want: (*Toonkotsu)(nil),
		},
		{
			name:   "themesia series page",
			origin: "https://kingofshojo.com",
			path:   "/manga/although-i-was-a-condemned-witch-everyone-dotes-on-me-after-regressing/",
			routes: map[string]string{
				"/manga/although-i-was-a-condemned-witch-everyone-dotes-on-me-after-regressing/": "themesia_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			// The chapter page is a WordPress post with a posts REST link, so
			// WordPressCategory would claim it if it ran before the fallback.
			// PlainHTML only wins by resolving the chapter to its series.
			name:   "themesia chapter page",
			origin: "https://kingofshojo.com",
			path:   "/although-i-was-a-condemned-witch-everyone-dotes-on-me-after-regressing-chapter-28/",
			routes: map[string]string{
				"/although-i-was-a-condemned-witch-everyone-dotes-on-me-after-regressing-chapter-28/": "themesia_chapter.html",
				"/wp-json/wp/v2/posts/464264": "themesia_chapter_rest.json",
				"/manga/although-i-was-a-condemned-witch-everyone-dotes-on-me-after-regressing/": "themesia_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "mangaread series page",
			origin: "https://www.mangaread.org",
			path:   "/manga/all-hail-the-sect-leader/",
			routes: map[string]string{
				"/manga/all-hail-the-sect-leader/": "mangaread_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "mangaread chapter page",
			origin: "https://www.mangaread.org",
			path:   "/manga/all-hail-the-sect-leader/chapter-560/",
			routes: map[string]string{
				"/manga/all-hail-the-sect-leader/chapter-560/": "mangaread_chapter.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "manhuaplus series page",
			origin: "https://manhuaplus.com",
			path:   "/manga/apotheosis/",
			routes: map[string]string{
				"/manga/apotheosis/": "manhuaplus_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "manhuaplus.top series page",
			origin: "https://manhuaplus.top",
			path:   "/manga/a-flame-reborn",
			routes: map[string]string{
				"/manga/a-flame-reborn": "manhuaplus_top_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: "#nt_listchapter .chapter a",
		},
		{
			name:   "manhuaplus.top chapter page",
			origin: "https://manhuaplus.top",
			path:   "/manga/a-flame-reborn/chapter-159",
			routes: map[string]string{
				"/manga/a-flame-reborn/chapter-159": "manhuaplus_top_chapter.html",
				"/manga/a-flame-reborn":             "manhuaplus_top_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: "#nt_listchapter .chapter a",
		},
		{
			name:   "kiru series page",
			origin: "https://kiru.example",
			path:   "/manga/5-ji-kara-heroine/",
			routes: map[string]string{
				"/manga/5-ji-kara-heroine/": "kiru_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: "#chapter-list [data-chapter-number]",
		},
		{
			name:   "kiru chapter page",
			origin: "https://kiru.example",
			path:   "/manga/5-ji-kara-heroine/chapter-13.1.410817/",
			routes: map[string]string{
				"/manga/5-ji-kara-heroine/chapter-13.1.410817/": "kiru_chapter.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "rawkuma series page",
			origin: "https://rawkuma.net",
			path:   "/series/jujutsu-kaisen",
			routes: map[string]string{
				"/series/jujutsu-kaisen": "rawkuma_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: ".chapterRowV11",
		},
		{
			name:   "rawkuma chapter page",
			origin: "https://rawkuma.net",
			path:   "/series/jujutsu-kaisen/chapter/271",
			routes: map[string]string{
				"/series/jujutsu-kaisen/chapter/271": "rawkuma_chapter.html",
				"/series/jujutsu-kaisen":             "rawkuma_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: ".chapterRowV11",
		},
		{
			name:   "madarascans series page",
			origin: "https://madarascans.net",
			path:   "/comics/arcane-sniper/",
			routes: map[string]string{
				"/comics/arcane-sniper/": "madarascans_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			// The reader's back-link to the series is what identifies it.
			name:   "madarascans chapter page",
			origin: "https://madarascans.net",
			path:   "/arcane-sniper-chapter-218/",
			routes: map[string]string{
				"/arcane-sniper-chapter-218/": "madarascans_chapter.html",
				"/series/arcane-sniper/":      "madarascans_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "coffeemanga series page",
			origin: "https://coffeemanga.net",
			path:   "/manga/under-the-oak-tree/",
			routes: map[string]string{
				"/manga/under-the-oak-tree/": "coffeemanga_series.html",
			},
			want: (*Coffeemanga)(nil),
		},
		{
			name:   "fansubs.cat series page",
			origin: "https://manga.fansubs.cat",
			path:   "/jojo-s-bizarre-adventure-part-1-phantom-blood/jojo-s-en-catala",
			routes: map[string]string{
				"/jojo-s-bizarre-adventure-part-1-phantom-blood/jojo-s-en-catala": "fansubscat_series.html",
			},
			want: (*FansubsCat)(nil),
		},
		{
			name:   "coffeemanga reader page",
			origin: "https://coffeemanga.net",
			path:   "/manga/under-the-oak-tree/chapter-74/",
			routes: map[string]string{
				"/manga/under-the-oak-tree/chapter-74/": "coffeemanga_reader.html",
			},
			want: (*Coffeemanga)(nil),
		},
		{
			name:   "m440 series page",
			origin: "https://m440.in",
			path:   "/manga/sakamoto-days",
			routes: map[string]string{
				"/manga/sakamoto-days": "m440_series.html",
			},
			want: (*M440)(nil),
		},
		{
			name:   "m440 reader page",
			origin: "https://m440.in",
			path:   "/manga/sakamoto-days/284-4dua0",
			routes: map[string]string{
				"/manga/sakamoto-days/284-4dua0": "m440_reader.html",
			},
			want: (*M440)(nil),
		},
		{
			name:   "mangaskai series page",
			origin: "https://mangaskai.com",
			path:   "/manga/some-series/",
			routes: map[string]string{
				"/manga/some-series/": "mangaskai_series.html",
			},
			want: (*Mangaskai)(nil),
		},
		{
			name:   "mangaskai reader page",
			origin: "https://mangaskai.com",
			path:   "/manga/some-series/chapitre-1/",
			routes: map[string]string{
				"/manga/some-series/chapitre-1/": "mangaskai_reader.html",
			},
			want: (*Mangaskai)(nil),
		},
		{
			name:   "xcomic series page",
			origin: "https://xcomic.me",
			path:   "/source/m7jej8",
			routes: map[string]string{
				"/source/m7jej8": "xcomic_series.html",
			},
			want: (*Xcomic)(nil),
		},
		{
			name:   "xcomic chapter page",
			origin: "https://xcomic.me",
			path:   "/chapter/blrd367",
			routes: map[string]string{
				"/chapter/blrd367": "xcomic_chapter.html",
			},
			want: (*Xcomic)(nil),
		},
		{
			name:   "xcomic title page",
			origin: "https://xcomic.me",
			path:   "/title/doelw",
			routes: map[string]string{
				"/title/doelw": "xcomic_title.html",
			},
			want: (*XcomicTitle)(nil),
		},
		{
			name:   "pizzareader series page",
			origin: "https://lupiteam.net",
			path:   "/comics/area-no-kishi",
			routes: map[string]string{
				"/comics/area-no-kishi": "pizzareader_series.html",
			},
			want: (*PizzaReader)(nil),
		},
		{
			name:   "rizzfables series page",
			origin: "https://rizzfables.com",
			path:   "/series/r2311170-all-hail-the-sect-leader",
			routes: map[string]string{
				"/series/r2311170-all-hail-the-sect-leader": "rizzfables_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "rizzfables chapter page",
			origin: "https://rizzfables.com",
			path:   "/chapter/r2311170-all-hail-the-sect-leader-chapter-440",
			routes: map[string]string{
				"/chapter/r2311170-all-hail-the-sect-leader-chapter-440": "rizzfables_chapter.html",
				"/series/r2311170-all-hail-the-sect-leader":              "rizzfables_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "mangacatalog series page",
			origin: "https://ww13.readonepiece.com",
			path:   "/manga/one-piece/",
			routes: map[string]string{
				"/manga/one-piece/": "mangacatalog_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: `div.grid-cols-4 a.font-bold.mb-1[href*="/chapter/"]`,
		},
		{
			name:   "yiimadara series page",
			origin: "https://manga18fx.com",
			path:   "/manga/regressed-warriors-female-dominance",
			routes: map[string]string{
				"/manga/regressed-warriors-female-dominance": "yiimadara_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: `a.chapter-name, div.list-items li.item > a[href*="/chapter-"]`,
		},
		{
			name:   "readopm series page",
			origin: "https://ww7.readopm.com",
			path:   "/manga/one-punch-man/",
			routes: map[string]string{
				"/manga/one-punch-man/": "readopm_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: `table.table-borderless tbody tr:has(a[href*="/chapter/"])`,
		},
		{
			name:   "arventoons series page",
			origin: "https://arventoons.com",
			path:   "/series/damn-reincarnation",
			routes: map[string]string{
				"/series/damn-reincarnation": "arventoons_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: `ol li a[href^="/series/"][href*="/chapter-"]`,
		},
		{
			name:   "arventoons chapter page",
			origin: "https://arventoons.com",
			path:   "/series/damn-reincarnation/chapter-3",
			routes: map[string]string{
				"/series/damn-reincarnation/chapter-3": "arventoons_chapter.html",
				"/series/damn-reincarnation":           "arventoons_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: `ol li a[href^="/series/"][href*="/chapter-"]`,
		},
		{
			// a WordPress post too: the reader's own series link must win over WordPressCategory
			name:   "leer lectovela reader page",
			origin: "https://leer.lectovela.com",
			path:   "/condicion-matrimoni4l-capitulo-49/",
			routes: map[string]string{
				"/condicion-matrimoni4l-capitulo-49/": "leer_chapter.html",
				"/manga/condicion-matrimoni4l/":       "leer_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: ".eplister li a.lm4-chapter-link[href]",
		},
		{
			name:   "lagoonscans series page",
			origin: "https://lagoonscans.com",
			path:   "/manga/crimson-reset/",
			routes: map[string]string{
				"/manga/crimson-reset/": "lagoon_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: "ul#cl li:has(span.n):has(a[href])",
		},
		{
			name:   "juinjutsu series page",
			origin: "https://www.juinjutsureader.ovh",
			path:   "/series/one-piece/",
			routes: map[string]string{
				"/series/one-piece/": "juinjutsu_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: ".list_chapter .element",
		},
		{
			name:   "leer lectovela series page",
			origin: "https://leer.lectovela.com",
			path:   "/manga/condicion-matrimoni4l/",
			routes: map[string]string{
				"/manga/condicion-matrimoni4l/": "leer_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: ".eplister li a.lm4-chapter-link[href]",
		},
		{
			name:   "mangacatalog chapter page",
			origin: "https://ww13.readonepiece.com",
			path:   "/chapter/one-piece-chapter-1190/",
			routes: map[string]string{
				"/chapter/one-piece-chapter-1190/": "mangacatalog_chapter.html",
				"/manga/one-piece/":                "mangacatalog_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: `div.grid-cols-4 a.font-bold.mb-1[href*="/chapter/"]`,
		},
		{
			name:   "readopm chapter page",
			origin: "https://ww7.readopm.com",
			path:   "/chapter/one-punch-man-chapter-241/",
			routes: map[string]string{
				"/chapter/one-punch-man-chapter-241/": "readopm_chapter.html",
				"/manga/one-punch-man/":               "readopm_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: `table.table-borderless tbody tr:has(a[href*="/chapter/"])`,
		},
		{
			name:   "fenixproject series page",
			origin: "https://fenixproject.website",
			path:   "/manga/em-louvor-a-sua-sobrevivencia/",
			routes: map[string]string{
				"/manga/em-louvor-a-sua-sobrevivencia/": "fenixproject_series.html",
			},
			want: (*PlainHTML)(nil),
			rows: `div[id^="chapter-card-"] > a[href*="/capitulo-"]`,
		},
		// matched by the earlier mangareader entry, which shares its li[data-num] rows
		{
			name:   "en-thunderscans series page",
			origin: "https://en-thunderscans.com",
			path:   "/comics/a-night-at-the-crossroads/",
			routes: map[string]string{
				"/comics/a-night-at-the-crossroads/": "en_thunderscans_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "en-thunderscans chapter page",
			origin: "https://en-thunderscans.com",
			path:   "/a-night-at-the-crossroads-chapter-12/",
			routes: map[string]string{
				"/a-night-at-the-crossroads-chapter-12/": "en_thunderscans_chapter.html",
				"/comics/a-night-at-the-crossroads/":     "en_thunderscans_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "manhwaonline series page",
			origin: "https://manhwaonline.org",
			path:   "/manga/all-hail-the-sect-leader/",
			routes: map[string]string{
				"/manga/all-hail-the-sect-leader/": "manhwaonline_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "manhwaonline chapter page",
			origin: "https://manhwaonline.org",
			path:   "/manga/all-hail-the-sect-leader/chapter-560/",
			routes: map[string]string{
				"/manga/all-hail-the-sect-leader/chapter-560/": "manhwaonline_chapter.html",
				"/manga/all-hail-the-sect-leader/":             "manhwaonline_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "komikindo series page",
			origin: "https://komikindo.ch",
			path:   "/komik/990492-a-disaster-class-hero-has-returned/",
			routes: map[string]string{
				"/komik/990492-a-disaster-class-hero-has-returned/": "komikindo_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			// The reader's short chapter list is only a dropdown, so the
			// series link is followed to the full list.
			name:   "komikindo chapter page",
			origin: "https://komikindo.ch",
			path:   "/a-disaster-class-hero-has-returned-chapter-190/",
			routes: map[string]string{
				"/a-disaster-class-hero-has-returned-chapter-190/":  "komikindo_chapter.html",
				"/komik/990492-a-disaster-class-hero-has-returned/": "komikindo_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "maid series page",
			origin: "https://www.maid.my.id",
			path:   "/manga/hana-wa-saku-shura-no-gotoku/",
			routes: map[string]string{
				"/manga/hana-wa-saku-shura-no-gotoku/": "maid_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "maid chapter page",
			origin: "https://www.maid.my.id",
			path:   "/hana-wa-saku-shura-no-gotoku-chapter-35-bahasa-indonesia/",
			routes: map[string]string{
				"/hana-wa-saku-shura-no-gotoku-chapter-35-bahasa-indonesia/": "maid_chapter.html",
				"/manga/hana-wa-saku-shura-no-gotoku/":                       "maid_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "mangareadercms series page",
			origin: "https://onma.me",
			path:   "/manga/black-clover",
			routes: map[string]string{
				"/manga/black-clover": "mangareadercms_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "mangareadercms chapter page",
			origin: "https://onma.me",
			path:   "/manga/black-clover/391",
			routes: map[string]string{
				"/manga/black-clover/391": "mangareadercms_chapter.html",
				"/manga/black-clover":     "mangareadercms_series.html",
			},
			want: (*PlainHTML)(nil),
		},
		{
			name:   "madara series page",
			origin: "https://mangasushi.org",
			path:   "/manga/lonely-attack-on-the-different-world/",
			routes: map[string]string{
				"/manga/lonely-attack-on-the-different-world/":              "madara_series.html",
				"/manga/lonely-attack-on-the-different-world/ajax/chapters": "madara_chapters.html",
			},
			want: (*Tcb)(nil),
		},
		{
			// The reader has no chapter list, so PlainHTML declines and the
			// Madara ajax list makes it Tcb.
			name:   "madara chapter page",
			origin: "https://manhuaplus.com",
			path:   "/manga/apotheosis/chapter-1300/",
			routes: map[string]string{
				"/manga/apotheosis/chapter-1300/": "manhuaplus_chapter.html",
				"/manga/apotheosis/ajax/chapters": "manhuaplus_chapters.html",
			},
			want: (*Tcb)(nil),
		},
		{
			name:   "wordpress category archive",
			origin: "https://animeallstar30.com",
			path:   "/category/one-piece-espanol/",
			routes: map[string]string{
				"/category/one-piece-espanol/": "wp_category.html",
			},
			want: (*WordPressCategory)(nil),
		},
		{
			name:   "wordpress chapter post",
			origin: "https://animeallstar30.com",
			path:   "/one-piece-1180-esp/",
			routes: map[string]string{
				"/one-piece-1180-esp/":      "wp_chapter.html",
				"/wp-json/wp/v2/posts/4727": "wp_chapter_rest.json",
			},
			want: (*WordPressCategory)(nil),
		},
		{
			name:   "blogger search page",
			origin: "https://www.animeallstar1.com",
			path:   "/search?q=One+Piece",
			routes: map[string]string{
				"/search": "blogger_search.html",
			},
			want: (*Blogger)(nil),
		},
		{
			name:   "blogger chapter post",
			origin: "https://www.animeallstar1.com",
			path:   "/2025/10/one-piece-manga-1164-espanol.html",
			routes: map[string]string{
				"/2025/10/one-piece-manga-1164-espanol.html": "blogger_post.html",
			},
			want: (*Blogger)(nil),
		},
		{
			// Documents current behaviour: a WordPress post with a REST link
			// and a category is claimed by WordPressCategory, since nothing
			// tells a chapter post from any other post in a category.
			name:   "wordpress blog post, not manga",
			origin: "https://wordpress.org/news",
			path:   "/2026/10/wordpress-7-1-3-maintenance-and-security-release/",
			routes: map[string]string{
				"/2026/10/wordpress-7-1-3-maintenance-and-security-release/": "wp_blog_post.html",
				"/wp-json/wp/v2/posts/21753":                                 "wp_blog_post_rest.json",
			},
			want: (*WordPressCategory)(nil),
		},
		{
			// Documents current behaviour: any Blogger post is claimed by the
			// Blogger grabber, whatever its topic.
			name:   "blogger post, not manga",
			origin: "https://android-developers.googleblog.com",
			path:   "/2026/10/android-cli-device-streaming-and-skills.html",
			routes: map[string]string{
				"/2026/10/android-cli-device-streaming-and-skills.html": "blogger_nonmanga_post.html",
			},
			want: (*Blogger)(nil),
		},
		{
			name:   "page without platform markers",
			origin: "https://example.com",
			path:   "/",
			routes: map[string]string{
				"/": "unrelated_page.html",
			},
			want: nil,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := newIdentifyServer(t, c.origin, c.routes)

			site, errs := NewSite(srv.URL+c.path, &Settings{})
			for _, err := range errs {
				t.Logf("IdentifySite() err = %v", err)
			}

			if c.want == nil {
				if site != nil {
					t.Fatalf("IdentifySite() = %T, want nil", site)
				}
				return
			}
			if site == nil {
				t.Fatalf("IdentifySite() = nil, want %T", c.want)
			}
			if got, want := reflect.TypeOf(site), reflect.TypeOf(c.want); got != want {
				t.Fatalf("IdentifySite() = %v, want %v", got, want)
			}
			if p, ok := site.(*PlainHTML); ok && c.rows != "" && p.site.Rows != c.rows {
				t.Fatalf("PlainHTML matched rows %q, want %q", p.site.Rows, c.rows)
			}
		})
	}
}
