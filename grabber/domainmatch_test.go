// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"bufio"
	"maps"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	mhttp "github.com/elboletaire/manga-downloader/http"
)

// domainMatchedGrabbers lists the grabbers whose Test() may match by domain or
// URL alone, with the reason (see the markup rule in the grabbers skill).
var domainMatchedGrabbers = map[string]string{
	"AnimeSama":         "single-service API (its own site API)",
	"Atsumaru":          "single-service API (its own site API)",
	"Baozimh":           "predates the rule; a markup tester is owed",
	"Batcave":           "markup hidden (proof-of-work guard)",
	"Bigsolo":           "single-service API (its own site API)",
	"ChainsawManOnline": "predates the rule; a markup tester is owed",
	"Chikari":           "single-service API (its own site API)",
	"ComicWalker":       "single-service API (its own site API)",
	"Comici":            "no-fetch fast path next to its markup tester",
	"Comix":             "browser-gated (Chrome renders the page)",
	"DandadanMangas":    "can't tell it apart from other Alpine.js readers (no platform markup); the host decides",
	"DoujinDesu":        "single-service API (its own site API)",
	"Fanfox":            "markup hidden (age gate; mobile hosts rewritten)",
	"Flamecomics":       "predates the rule; a markup tester is owed",
	"Fmteam":            "single-service API (its own site API)",
	"Gigaviewer":        "no-fetch fast path next to its markup tester",
	"Globalcomix":       "single-service API (its own site API)",
	"Guya":              "single-service API (cubari/guya API)",
	"HeavenManga":       "predates the rule; a markup tester is owed",
	"HeavenlyDelusion":  "predates the rule; a markup tester is owed",
	"Inmanga":           "predates the rule; a markup tester is owed",
	"Japscan":           "browser-gated (Chrome renders the page)",
	"Jestful":           "predates the rule; a markup tester is owed",
	"Komikmanga":        "single-service API (its own site API)",
	"LectorXD":          "browser-gated (Chrome renders the page)",
	"LeerCapitulo":      "predates the rule; a markup tester is owed",
	"LelScans":          "predates the rule; a markup tester is owed",
	"Luascans":          "no-fetch fast path next to its markup tester",
	"Mangaball":         "markup hidden (Turnstile; API)",
	"Mangadenizi":       "single-service API (its own site API)",
	"Mangadex":          "single-service API (its own site API)",
	"Mangadot":          "browser-gated (the images need Chrome's session; the API needs only a Referer)",
	"Mangafire":         "browser-gated (Chrome harvests its API keys)",
	"Mangago":           "no-fetch fast path next to its markup tester",
	"Mangahere":         "markup shared with fanfox (can't tell apart); mobile hosts rewritten",
	"Mangak":            "predates the rule; a markup tester is owed",
	"Mangalib":          "single-service API (its own site API)",
	"Mangamoins":        "browser-gated (Chrome renders the page)",
	"Manganelo":         "no-fetch fast path next to its markup tester",
	"Mangapark":         "predates the rule; a markup tester is owed",
	"Mangaplus":         "single-service API (its own site API)",
	"Mangataro":         "single-service API (its own site API)",
	"Mangatown":         "Mangahere family; other markup than its siblings; mobile hosts rewritten",
	"Mangitto":          "predates the rule; a markup tester is owed",
	"Manhwa18":          "predates the rule; a markup tester is owed",
	"Meowing":           "no-fetch fast path and URL rewrite (old Genz Toon hosts) next to its markup tester",
	"Mgeko":             "predates the rule; a markup tester is owed",
	"Mkissa":            "browser-gated (Chrome renders the page)",
	"MyReadingManga":    "browser-gated (a visible Chrome clears its Cloudflare check)",
	"Naver":             "single-service API (its own site API)",
	"Oremanga":          "single-service API (its own site API)",
	"PlainHTMLBrowser":  "browser-gated (Chrome renders the page)",
	"Pornhwareader":     "predates the rule; a markup tester is owed",
	"Projectsuki":       "predates the rule; a markup tester is owed",
	"Qimanga":           "predates the rule; a markup tester is owed",
	"RSCComic":          "no-fetch fast path next to its markup tester",
	"Remanga":           "single-service API (its own site API)",
	"Roliascan":         "predates the rule; a markup tester is owed",
	"Sacachispa":        "single-service API (its own site API)",
	"Senkuro":           "single-service API (its own site API)",
	"Shademanga":        "single-service API (its own site API)",
	"Siikomik":          "predates the rule; a markup tester is owed",
	"Stonescape":        "single-service API (its own site API)",
	"Taiyo":             "predates the rule; a markup tester is owed",
	"TanstackComic":     "no-fetch fast path next to its markup tester",
	"Teamshadowi":       "browser-gated (Chrome renders the page)",
	"ToivoLite":         "no-fetch fast path next to its markup tester",
	"Toonz":             "browser-gated (Chrome renders the page)",
	"Utoon":             "predates the rule; a markup tester is owed",
	"Webtoons":          "single-service API (its own site API)",
	"WeebCentral":       "predates the rule; a markup tester is owed",
	"Zaimanhua":         "single-service API (v4api.zaimanhua.com)",
	"Zenko":             "single-service API (its own site API)",
	"Zinmanga":          "predates the rule; a markup tester is owed",
}

// smokeURLRe matches the URL a smoke target passes to `go run .`
var smokeURLRe = regexp.MustCompile(`https?://[^\s'"]+`)

// smokeURLs returns the distinct URLs the makefile's smoke targets run against
func smokeURLs(t *testing.T) []string {
	t.Helper()

	f, err := os.Open("../makefile")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	seen := map[string]bool{}
	var urls []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "\t") || !strings.Contains(line, "go run .") {
			continue
		}
		for _, u := range smokeURLRe.FindAllString(line, -1) {
			if !seen[u] {
				seen[u] = true
				urls = append(urls, u)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if len(urls) < 100 {
		t.Fatalf("found %d smoke URLs in the makefile, want at least 100", len(urls))
	}
	return urls
}

// TestDomainMatchedGrabbers fails when a grabber recognises a smoke URL without
// reading its markup and isn't in domainMatchedGrabbers. Every request gets an
// empty page, so a markup tester declines and only a domain match can say yes.
func TestDomainMatchedGrabbers(t *testing.T) {
	rt := &countingRoundTripper{}
	mhttp.SetRoundTripper(rt)
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	// matched maps each grabber that recognised a URL without reading its
	// markup to the first such URL
	matched := map[string]string{}
	for _, u := range smokeURLs(t) {
		parsed, err := url.Parse(u)
		if err != nil {
			t.Fatal(err)
		}
		g := &Grabber{URL: u, link: u, Settings: &Settings{}, identifyPages: newPageCache()}
		sites := append(registeredSites(g, NewPlainHTML(g)), lastResortSites(g)...)
		for _, s := range sites {
			name := reflect.TypeOf(s).Elem().Name()
			// a Test() that rewrites the URL would leak into the next grabber
			g.URL, g.link = u, u

			// starting a browser to answer is too expensive for a test, so the
			// browser grabber is matched by its selectors alone
			if _, ok := s.(*PlainHTMLBrowser); ok {
				if _, ok := matchBrowserSelector(parsed.Hostname()); ok {
					if _, seen := matched[name]; !seen {
						matched[name] = u
					}
				}
				continue
			}

			ok, _ := s.Test()
			if _, seen := matched[name]; ok && !seen {
				matched[name] = u
			}
		}
	}

	for _, name := range slices.Sorted(maps.Keys(matched)) {
		if _, ok := domainMatchedGrabbers[name]; !ok {
			t.Errorf("%s recognises %s without reading its markup: make its Test() read the page through g.identifyPage (grabbers skill), or, when the skill allows a domain match, add it to domainMatchedGrabbers with the reason and say why in a one-line comment on its Test()", name, matched[name])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(domainMatchedGrabbers)) {
		if _, ok := matched[name]; !ok {
			t.Errorf("%s listed in domainMatchedGrabbers but matched no smoke URL without a fetch; remove it", name)
		}
		if reason := domainMatchedGrabbers[name]; reason == "" || strings.ContainsAny(reason, "\r\n") {
			t.Errorf("%s has an empty or multi-line reason in domainMatchedGrabbers: %q", name, reason)
		}
	}
}

// TestIdentifySiteDomainMatched pins the grabber IdentifySite hands each
// domain-matched smoke URL to, since TestIdentifySiteOrder can't reach those.
func TestIdentifySiteDomainMatched(t *testing.T) {
	mhttp.SetRoundTripper(&countingRoundTripper{})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	cases := []struct {
		name string
		url  string
		// want is a typed nil of the grabber expected to win
		want Site
	}{
		{"mangadex", "https://mangadex.org/title/a1c7c817-4e59-43b7-9365-09675a149a6f/one-piece", (*Mangadex)(nil)},
		{"mangaplus", "https://mangaplus.shueisha.co.jp/titles/100274", (*Mangaplus)(nil)},
		{"webtoons", "https://www.webtoons.com/en/fantasy/tower-of-god/list?title_no=95", (*Webtoons)(nil)},
		{"naver", "https://comic.naver.com/webtoon/list?titleId=183559", (*Naver)(nil)},
		{"comicwalker", "https://comic-walker.com/detail/KC_000061_S", (*ComicWalker)(nil)},
		{"mangalib", "https://mangalib.me/ru/manga/206--one-piece", (*Mangalib)(nil)},
		{"mangahere", "https://www.mangahere.cc/manga/kengan_omega/", (*Mangahere)(nil)},
		{"fanfox", "https://fanfox.net/manga/ao_ashi_1/", (*Fanfox)(nil)},
		{"mangatown", "https://www.mangatown.com/manga/koi_wa_amaagari_no_you_ni/", (*Mangatown)(nil)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// built as NewSite does, so IdentifySite sees the same fields
			g := &Grabber{URL: c.url, Settings: &Settings{}, link: c.url}
			site, _ := g.IdentifySite()
			if site == nil {
				t.Fatalf("IdentifySite() = nil, want %T", c.want)
			}
			if got, want := reflect.TypeOf(site), reflect.TypeOf(c.want); got != want {
				t.Fatalf("IdentifySite() = %v, want %v", got, want)
			}
		})
	}
}
