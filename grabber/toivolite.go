// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// toivoLiteSites lists the single-manga "Toivo Lite" WordPress sites. Add a
// domain here plus makefile and README to support a new site.
// heavenly-delusion.com uses HeavenlyDelusion (sitemap-based, not the widget).
var toivoLiteSites = []string{
	"jojolandsmanga.com",
	"the-apothecary-diaries.com",
}

// ToivoLite is a grabber for single-manga WordPress blogs running the "Toivo
// Lite" theme. The "#Chapters_List" sidebar widget, or the "All Chapters" table
// some sites put on their root instead, lists every released chapter; pages
// are plain <img> tags in div.entry-content.
type ToivoLite struct {
	*Grabber
	// byMarkup also matches the hosts not in toivoLiteSites (NewToivoLiteByMarkup)
	byMarkup    bool
	chapters    Filterables
	title       string
	rootFetched bool
}

// toivoLiteThemeMarker and toivoLiteWidgetMarker are on every Toivo Lite page:
// the theme's asset path and the chapter sidebar widget
const (
	toivoLiteThemeMarker  = "/wp-content/themes/toivo-lite/"
	toivoLiteWidgetMarker = "Chapters_List"
	// toivoLiteTableMarker is the "All Chapters" table some Toivo Lite sites list
	// instead of the widget (fireforcemanga.org); its CSS is on every page.
	toivoLiteTableMarker = "comics-table-wrap"
)

// NewToivoLite creates a new ToivoLite grabber, matching the listed hosts.
func NewToivoLite(g *Grabber) *ToivoLite {
	return &ToivoLite{Grabber: g}
}

// NewToivoLiteByMarkup returns a ToivoLite grabber that also matches a page on
// any host carrying the Toivo Lite markup. It runs after HeavenlyDelusion's
// domain match, which keeps heavenly-delusion.com on its own grabber.
func NewToivoLiteByMarkup(g *Grabber) *ToivoLite {
	return &ToivoLite{Grabber: g, byMarkup: true}
}

// ToivoLiteChapter is a chapter fetched by the ToivoLite grabber.
type ToivoLiteChapter struct {
	Chapter
	URL string
}

// LinkedID returns the chapter a chapter link names, "" for the site root the
// chapters are listed on or another page of the site
func (t *ToivoLite) LinkedID() string {
	return t.listedPathLinkedID(t.BaseUrl(), t.chapters)
}

// Test returns true if the URL is a listed Toivo Lite host (no fetch). The
// NewToivoLiteByMarkup instance also fetches any other URL once and checks its
// markup for the theme and a chapter list, with no URL gate as every page has
// the theme.
func (t *ToivoLite) Test() (bool, error) {
	for _, d := range toivoLiteSites {
		if hostMatchesDomain(t.URL, d) {
			return true, nil
		}
	}
	if !t.byMarkup {
		return false, nil
	}
	page, err := t.identifyPage(t.URL)
	if err != nil {
		return false, nil
	}
	return strings.Contains(page, toivoLiteThemeMarker) &&
		(strings.Contains(page, toivoLiteWidgetMarker) || strings.Contains(page, toivoLiteTableMarker)), nil
}

// fetchRoot fetches the site root, parses the title and chapter list, and
// caches them. FetchTitle and FetchChapters share this single fetch.
func (t *ToivoLite) fetchRoot() error {
	if t.rootFetched {
		return nil
	}

	body, err := http.Get(http.RequestParams{
		URL: t.BaseUrl() + "/",
	})
	if err != nil {
		return err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return err
	}

	// h1.entry-title to avoid matching chapter page <h1> titles
	t.title = strings.TrimSpace(doc.Find("h1.entry-title").Text())

	entries := toivoLiteChapterList(doc, t.BaseUrl())

	t.chapters = make(Filterables, 0, len(entries))
	for _, e := range entries {
		t.chapters = append(t.chapters, &ToivoLiteChapter{
			Chapter{
				Title:  e.Title,
				Number: e.Number,
				ID:     chapterURLID(e.URL),
				Label:  e.Label,
			},
			e.URL,
		})
	}

	t.rootFetched = true
	return nil
}

// FetchTitle returns the manga title.
func (t *ToivoLite) FetchTitle() (string, error) {
	if err := t.fetchRoot(); err != nil {
		return "", err
	}
	return t.title, nil
}

// FetchChapters returns the full chapter list.
func (t *ToivoLite) FetchChapters() (Filterables, []error) {
	if err := t.fetchRoot(); err != nil {
		return nil, []error{err}
	}
	return t.chapters, nil
}

// FetchChapter fetches a chapter and returns its pages.
func (t *ToivoLite) FetchChapter(f Filterable) (*Chapter, error) {
	tchap := f.(*ToivoLiteChapter)

	body, err := http.Get(http.RequestParams{
		URL:     tchap.URL,
		Referer: t.BaseUrl() + "/",
	})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}

	pages, err := toivoLiteEntryContentPages(doc, ChapterLabel(f))
	if err != nil {
		return nil, err
	}
	// NoReferer applies to every image off the site's domain, since a CDN
	// answers 403 to the site's Referer (mangafreak does)
	for i := range pages {
		pages[i].NoReferer = !toivoLiteSameSite(pages[i].URL, t.BaseUrl())
	}

	return &Chapter{
		Title:      f.GetTitle(),
		Label:      labelOf(f),
		Number:     f.GetNumber(),
		PagesCount: int64(len(pages)),
		Language:   "en",
		Pages:      pages,
		ID:         chapterURLID(tchap.URL),
	}, nil
}

// toivoLiteChapterEntry is one chapter as listed in the sidebar widget.
type toivoLiteChapterEntry struct {
	Title  string
	Label  Label
	Number float64
	URL    string
}

// toivoLiteChapterNumRe pulls the chapter number from widget link text
// ("The Apothecary Diaries, Chapter 63.2" → "63.2").
var toivoLiteChapterNumRe = regexp.MustCompile(`(?i)chapter\s*(\d+(?:\.\d+)?)`)

// toivoLiteColonNumRe reads the word and number before a colon, as in
// "Tokyo Manji Revengers 204: Give me a Hand" (the word is "Revengers")
var toivoLiteColonNumRe = regexp.MustCompile(`^(?:.*\s)?(\S+)\s(\d+(?:\.\d+)?):\s*(.*)$`)

// toivoLiteColonNum reads a number written without the chapter word, returning
// it with the title after the colon. "Volume 3: X" and the like are no chapter.
func toivoLiteColonNum(raw string) (num, title string, ok bool) {
	if strings.Contains(strings.ToLower(raw), "chapter") {
		return "", "", false
	}
	m := toivoLiteColonNumRe.FindStringSubmatch(raw)
	if m == nil {
		return "", "", false
	}
	switch strings.ToLower(strings.TrimSuffix(m[1], ".")) {
	case "volume", "vol", "season", "part", "arc":
		return "", "", false
	}
	return m[2], m[3], true
}

// toivoLiteChapterList reads the widget's inner <ul> (not the outer <li>), or
// the root's "All Chapters" table when the widget has no rows. Numbers come
// from the link text, not the slug; a post with none stays unnumbered.
func toivoLiteChapterList(doc *goquery.Document, baseURL string) (entries []toivoLiteChapterEntry) {
	rows := doc.Find("#Chapters_List .ceo_latest_comics_widget ul li")
	if rows.Length() == 0 {
		rows = doc.Find(".comics-table-wrap td")
	}
	rows.Each(func(i int, s *goquery.Selection) {
		link := s.Find("a")
		if link.HasClass("disabled-link") { // greyed-out row a reader can't open
			return
		}
		rawTitle := strings.TrimSpace(link.Text())

		u := link.AttrOr("href", "")
		if u == "" {
			return
		}
		if !strings.HasPrefix(u, "http") {
			u = baseURL + u
		}

		num, ok := toivoLiteChapterNum(rawTitle, u)
		title, label := toivoLiteChapterTitle(rawTitle)
		if !ok {
			label = Label{Style: LabelUnnumbered}
		}

		entries = append(entries, toivoLiteChapterEntry{
			Title:  title,
			Label:  label,
			Number: num,
			URL:    u,
		})
	})

	return
}

// toivoLiteChapterTitle strips the series-name prefix, keeping from the
// chapter word onwards ("JOJOLands, Chapter 41: X" → "Chapter 41: X"), or no
// title when only the number follows, which the label gives as written.
func toivoLiteChapterTitle(raw string) (string, Label) {
	idx := strings.Index(strings.ToLower(raw), "chapter")
	if idx < 0 {
		if num, title, ok := toivoLiteColonNum(raw); ok {
			return title, Label{Style: LabelPrefixed, Number: num}
		}
		return raw, Label{}
	}
	if m := toivoLiteNumberOnlyRe.FindStringSubmatch(raw[idx+len("chapter"):]); m != nil {
		return "", Label{Style: LabelNumbered, Number: m[1]}
	}
	return raw[idx:], Label{}
}

// toivoLiteNumberOnlyRe matches what follows the chapter word when it's just the number
var toivoLiteNumberOnlyRe = regexp.MustCompile(`^ (\d+(?:\.\d+)?)$`)

// toivoLiteChapterNum resolves a chapter number from widget link text,
// falling back to the URL slug.
func toivoLiteChapterNum(title, url string) (float64, bool) {
	if m := toivoLiteChapterNumRe.FindStringSubmatch(title); m != nil {
		if num, err := strconv.ParseFloat(m[1], 64); err == nil {
			return num, true
		}
	}
	if num, _, ok := toivoLiteColonNum(title); ok {
		if n, err := strconv.ParseFloat(num, 64); err == nil {
			return n, true
		}
	}
	if num, _, ok := parseChapterSlugNum(url); ok {
		return num, true
	}
	return 0, false
}

// toivoLiteEntryContentPages extracts page images from a Toivo Lite chapter
// post (plain <img src> in div.entry-content). Returns an error if the post
// contains "not available yet" text to avoid silently accepting a placeholder.
func toivoLiteEntryContentPages(doc *goquery.Document, chapterTitle string) ([]Page, error) {
	content := doc.Find("div.entry-content")

	if strings.Contains(strings.ToLower(content.Text()), "not available yet") {
		return nil, fmt.Errorf("chapter %s is not available yet", chapterTitle)
	}

	var pages []Page
	content.Find("img").Each(func(i int, s *goquery.Selection) {
		src := toivoLitePageURL(s)
		if src == "" {
			return
		}
		pages = append(pages, Page{
			Number: int64(len(pages) + 1),
			URL:    src,
		})
	})

	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages found for %s", chapterTitle)
	}

	return pages, nil
}

// toivoLiteMirrorRe is the wNN. label Toivo Lite sites put on their host
var toivoLiteMirrorRe = regexp.MustCompile(`^w\d+\.`)

// toivoLiteSameSite reports whether imageURL is on the site's own domain: the
// site's host without its wNN. label, or a subdomain of it
func toivoLiteSameSite(imageURL, siteURL string) bool {
	host := toivoLiteHost(imageURL)
	domain := toivoLiteMirrorRe.ReplaceAllString(toivoLiteHost(siteURL), "")
	return host != "" && domain != "" && (host == domain || strings.HasSuffix(host, "."+domain))
}

// toivoLiteHost returns a URL's lowercase host, "" when it doesn't parse
func toivoLiteHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// toivoLiteLazyRe matches the placeholder GIFs of the lazy-load plugins
// ("lazy_placeholder.gif", "a3-lazy-load/assets")
var toivoLiteLazyRe = regexp.MustCompile(`(?i)lazy[_-](placeholder|load)`)

// toivoLitePageURL returns a page image's real URL. Lazy readers keep a data:
// URI or a placeholder GIF in src and the image in a data-* attribute, so those
// win over src; "" when the image has nothing but placeholders.
func toivoLitePageURL(s *goquery.Selection) string {
	for _, attr := range []string{"data-src", "data-lazy-src", "src"} {
		u := strings.TrimSpace(s.AttrOr(attr, ""))
		if u == "" || strings.HasPrefix(u, "data:") || toivoLiteLazyRe.MatchString(u) {
			continue
		}
		return u
	}
	return ""
}
