// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/http"
	"github.com/elboletaire/manga-downloader/notice"
)

// Cloudflare blocks the headless browser on these sites outright
func init() {
	browser.RequireVisible("dragontea.ink")
	browser.RequireVisible("toongod.org")
	browser.RequireVisible("manhuaus.com")
	browser.RequireVisible("setsuscans.com")
	browser.RequireVisible("ravenscans.org")
	browser.RequireVisible("vermanhwa.com")
	browser.RequireVisible("gaiatoon.com")
	browser.RequireVisible("arcurafansub.com")
	browser.RequireVisible("amangaplanet.com.tr")
	browser.RequireVisible("manhwadesu.email")
	browser.RequireVisible("manhwadesu.wiki")
	browser.RequireVisible("paradise-bl.com")
	browser.RequireVisible("linkmanga.com")
	browser.RequireVisible("readcomicsonline.ru")
	browser.RequireVisible("manhwaread.com")
	// joilmang.com (Vercel's Security Checkpoint) isn't declared: a headless
	// browser passes it, checked 2026-11-21
}

// BrowserSiteSelector is a SiteSelector for sites that need a real browser
// (javascript rendering, TLS-fingerprint blocks or cloudflare challenges).
// Unlike plain SiteSelector entries, these are matched by domain instead of
// by fetching the page, since starting a browser is expensive.
type BrowserSiteSelector struct {
	SiteSelector
	// Domains that this selector applies to (matched without the www. prefix)
	Domains []string
	// ChaptersWait is the CSS selector to wait for on the series page
	ChaptersWait string
	// ImageWait is the CSS selector to wait for on the reader page
	ImageWait string
	// Settle is an extra wait applied after ChaptersWait/ImageWait first
	// match, for pages that keep appending content afterwards (e.g.
	// mangahub.io's reader, which progressively appends more page <img>
	// elements to the DOM after the first one shows up). Zero means no
	// extra wait, matching every other site's immediate-render behavior.
	Settle time.Duration
	// SeriesPathDepth is the number of non-empty path segments in a series
	// URL (e.g. 2 for /serie/{slug}). When > 0, Test() reconstructs the
	// series URL by trimming any extra path segments, so chapter URLs like
	// /serie/{slug}/chapter-N are resolved without a wasted browser render.
	// 0 disables reconstruction.
	SeriesPathDepth int
	// SeriesQuery is a query string added to the series URL Test renders and
	// lists from, for sites whose chapter list sits behind a tab (e.g. "tab=chapters")
	SeriesQuery string
	// Novel is a CSS selector for a marker that the series page is a novel,
	// which has no images to download; Test refuses such a series.
	Novel string
	// ReaderScroll scrolls the reader page before its HTML is taken, for
	// readers that mount their page images only as they scroll into view.
	ReaderScroll *browser.Scroll
	// PageSlots is a selector matching one element per page of the reader. A
	// chapter with fewer pages than slots fails rather than packing a short set.
	PageSlots string
	// PageAccept overrides the Accept header the pages download with, for an
	// image host that refuses the browser's image Accept (it lists image/webp).
	// The pages also send Sec-Fetch-Dest: image, which that host requires.
	PageAccept string
	// Plain reads the series and reader over plain HTTP first; the browser
	// renders a page only when that fails
	Plain *PlainReader
}

// PlainReader reads a browser site over plain HTTP first; the browser renders
// a page only when that fails (a challenge, or a reader it can't decode)
type PlainReader struct {
	// Pages returns a reader's page URLs from its HTML; get fetches another
	// URL of the site, resolved against the reader's
	Pages func(html string, get func(ref string) (string, error)) ([]string, error)
	// VisibleFallback declares the entry's Domains with browser.RequireVisible
	// when the browser is first needed, so a run that stays on plain HTTP opens no window
	VisibleFallback bool
}

// Seams for the browser calls, swapped out by the tests
var (
	browserGetHTML           = browser.GetHTML
	browserGetHTMLWithScroll = browser.GetHTMLWithScroll
	browserRequireVisible    = browser.RequireVisible
)

// templetoonsPagesMountedJS counts the reader's page slots that have their image
const templetoonsPagesMountedJS = `(function(){var s=document.querySelectorAll("[data-index]"),n=0;` +
	`for(var i=0;i<s.length;i++)if(s[i].querySelector('img[src*="/uploads/"]'))n++;return n})()`

// templetoonsReaderReadyJS is true once every page slot of the reader has its image
const templetoonsReaderReadyJS = `(function(){var s=document.querySelectorAll("[data-index]");` +
	`return s.length > 0 && ` + templetoonsPagesMountedJS + ` === s.length})()`

// errNovel refuses a series whose Novel selector matches: its chapters are text
var errNovel = errors.New("this is a novel, which manga-downloader can't download")

// browserSelectors is the list of sites that need browser rendering. Their
// series & reader pages are rendered in Chrome, but images are downloaded
// via plain HTTP reusing the browser cookies & user agent.
var browserSelectors = []BrowserSiteSelector{
	// Madara-based wordpress sites behind a cloudflare challenge, they
	// usually need --browser-visible
	{
		SiteSelector: SiteSelector{
			Title:        "div.post-title h1",
			Rows:         "li.wp-manga-chapter",
			Chapter:      "a",
			ChapterTitle: "a",
			Link:         "a",
			Image:        "div.reading-content img",
		},
		Domains:         []string{"toongod.org", "dragontea.ink", "manhuaus.com", "toonily.com", "linkmanga.com"},
		ChaptersWait:    "li.wp-manga-chapter",
		ImageWait:       "div.reading-content",
		SeriesPathDepth: 2,
	},
	// setsuscans.com: Madara wordpress theme behind a cloudflare challenge
	// (chapter list loads via an admin-ajax call the browser must run, so a
	// plain-HTTP Tcb/PlainHTML Test() never even sees it). Reader images are
	// lazy-loaded (data-src) but sit on the same domain and download fine via
	// plain HTTP once the browser has cleared the challenge once.
	{
		SiteSelector: SiteSelector{
			Title:        "h1",
			Rows:         "li.wp-manga-chapter",
			Chapter:      "a",
			ChapterTitle: "a",
			Link:         "a",
			Image:        "div.reading-content img",
		},
		Domains:         []string{"setsuscans.com"},
		ChaptersWait:    "li.wp-manga-chapter",
		ImageWait:       "div.reading-content img",
		SeriesPathDepth: 2,
	},
	// kappabeast.com: react SPA behind a cloudflare challenge, usually
	// needs --browser-visible. Images are hosted on blogger/strapi CDNs.
	// Chapter links nest one level deeper than the series (/series/{slug}/reader/…)
	// so depth 2 trims them correctly.
	{
		SiteSelector: SiteSelector{
			Title:        "h1",
			Rows:         `a[href*="/reader/"]`,
			Chapter:      "h4",
			ChapterTitle: "p",
			Image:        `img[alt^="Page"]`,
		},
		Domains:         []string{"kappabeast.com"},
		ChaptersWait:    `a[href*="/reader/"]`,
		ImageWait:       `img[alt^="Page"]`,
		SeriesPathDepth: 2,
	},
	// sushiscan.net (french): themesia theme read over plain HTTP; the browser
	// is the fallback for its cloudflare challenge. Chapter URLs
	// (/{slug}-volume-N/) don't hold the series path, so SeriesLink finds it.
	{
		SiteSelector: SiteSelector{
			Title:        "h1.entry-title",
			Rows:         "#chapterlist li",
			Chapter:      ".chapternum",
			ChapterTitle: ".chapternum",
			Link:         "a",
			Image:        "#readerarea img",
			SeriesLink:   ".allc a",
		},
		Domains:         []string{"sushiscan.net"},
		ChaptersWait:    "#chapterlist li",
		ImageWait:       "#readerarea img",
		SeriesPathDepth: 2,
		Plain:           &PlainReader{Pages: readerScriptPages("#readerarea img"), VisibleFallback: true},
	},
	// lavascans.com (Arabic, custom theme): a Cloudflare challenge on plain HTTP
	// is cleared by a visible window; paid rows carry a lock icon in span.ch-num
	{
		SiteSelector: SiteSelector{
			Title:      "h1",
			Rows:       `a.ch-main-anchor[href*="-chapter-"]`,
			Chapter:    "span.ch-num",
			Image:      "img.ts-main-image",
			SeriesLink: "a.reader-back-btn",
			Locked:     "i.fa-lock",
		},
		Domains:         []string{"lavascans.com"},
		ChaptersWait:    `a.ch-main-anchor[href*="-chapter-"]`,
		ImageWait:       "img.ts-main-image",
		SeriesPathDepth: 2,
		Plain:           &PlainReader{Pages: readerScriptPages("img.ts-main-image"), VisibleFallback: true},
	},
	// vermanhwa.com: Madara behind cloudflare, usually visible-only. The reader
	// mixes banner images in with the pages' class, so id^="image-" keeps only the real pages.
	{
		SiteSelector: SiteSelector{
			Title:        "div.post-title h1",
			Rows:         "li.wp-manga-chapter",
			Chapter:      "a",
			ChapterTitle: "a",
			Link:         "a",
			Image:        `div.reading-content img[id^="image-"]`,
		},
		Domains:         []string{"vermanhwa.com"},
		ChaptersWait:    "li.wp-manga-chapter",
		ImageWait:       `div.reading-content img[id^="image-"]`,
		SeriesPathDepth: 2,
	},
	// manhuatop.org: Next.js, its chapter list a tab (?tab=chapters) with the rest
	// on ?chapter_page=N. Plain HTTP reads it and the reader; the browser is the fallback.
	{
		SiteSelector: SiteSelector{
			Title:        "h1",
			Rows:         "article.chapter-item",
			Chapter:      "strong",
			ChapterTitle: "strong",
			Link:         "a",
			Image:        "figure.reader-image img",
			Paginated:    true,
			PageParam:    "chapter_page",
			Total:        `Showing \d+ of (\d+) chapters`,
		},
		Domains:         []string{"manhuatop.org"},
		ChaptersWait:    "article.chapter-item",
		ImageWait:       "figure.reader-image img",
		SeriesPathDepth: 2,
		SeriesQuery:     "tab=chapters",
		Plain:           &PlainReader{Pages: manhuatopPages, VisibleFallback: true},
	},
	// templecomic.com (Temple Scan, formerly templetoons.com): plain HTTP with a
	// browser's navigation headers, pages decoded from the flight payload
	// (templecomic.go); the browser fields are the fallback for its Cloudflare
	// challenge, which only a visible window clears.
	{
		SiteSelector: SiteSelector{
			Title:        "h1#series-title",
			Rows:         `a[id^="chapter-link-"]`,
			Chapter:      "span.font-semibold",
			ChapterTitle: "span.font-semibold",
			Image:        `img[src*="/uploads/"]`,
		},
		Domains:         []string{"templecomic.com", "templetoons.com"},
		ChaptersWait:    `a[id^="chapter-link-"]`,
		ImageWait:       "img",
		SeriesPathDepth: 2,
		Plain:           &PlainReader{Pages: templecomicPages, VisibleFallback: true},
		ReaderScroll: &browser.Scroll{
			Done:     templetoonsReaderReadyJS,
			Progress: templetoonsPagesMountedJS,
			Pause:    500 * time.Millisecond,
		},
		PageSlots:  "[data-index]",
		PageAccept: "image/*,*/*;q=0.8",
	},
	// ravenscans.org: Themesia behind a cloudflare challenge only a visible window
	// clears; chapters sit at one path segment, so they find their series through .allc.
	{
		SiteSelector: SiteSelector{
			Title:        "h1.entry-title",
			Rows:         "#chapterlist li[data-num]",
			Chapter:      ".chapternum",
			ChapterTitle: ".chapternum",
			Link:         "a",
			Image:        "#readerarea img",
			SeriesLink:   ".allc a",
		},
		Domains:      []string{"ravenscans.org"},
		ChaptersWait: "#chapterlist li[data-num]",
		ImageWait:    "#readerarea img",
	},
	// gaiatoon.com, arcurafansub.com and manhwadesu: the same Themesia theme
	// behind a cloudflare challenge, with chapters one segment deep, so they
	// find their series through .allc like ravenscans.
	{
		SiteSelector: SiteSelector{
			Title:        "h1.entry-title",
			Rows:         "#chapterlist li",
			Chapter:      ".chapternum",
			ChapterTitle: ".chapternum",
			Link:         "a",
			Image:        "#readerarea img",
			SeriesLink:   ".allc a",
		},
		Domains:      []string{"gaiatoon.com", "arcurafansub.com", "amangaplanet.com.tr", "manhwadesu.email", "manhwadesu.wiki"},
		ChaptersWait: "#chapterlist li",
		ImageWait:    "#readerarea img",
	},
	// paradise-bl.com: Madara with its own theme (mn-* markup) behind a
	// cloudflare challenge; chapter links sit one segment below the series.
	{
		SiteSelector: SiteSelector{
			Title:        "h1.mn-hero__title",
			Rows:         "li.wp-manga-chapter",
			Chapter:      "a",
			ChapterTitle: "a",
			Link:         "a",
			Image:        "div.reading-content img",
			// the row text is Arabic ("الفصل 78"), so the number comes from the URL (/78--/)
			NumberRe: `/(\d+(?:\.\d+)?)-+/?$`,
		},
		Domains:         []string{"paradise-bl.com"},
		ChaptersWait:    "li.wp-manga-chapter",
		ImageWait:       "div.reading-content",
		SeriesPathDepth: 2,
	},
	// joilmang.com (Russian, Next.js on Vercel): its pages sit behind Vercel's
	// Security Checkpoint, which answers plain HTTP with a 429 challenge
	// page (X-Vercel-Mitigated: challenge), so the site is rendered in Chrome,
	// which passes the check as any visitor's browser does. The
	// images (jm-img.lexa86218.workers.dev) aren't behind it. The series page
	// lists every chapter in <details><ol> blocks, a bare number in <b>
	// ("80.1", which parseChapterNumber doesn't read without a keyword), so
	// the number comes from the link, /manga/{slug}/{volume}/{number}.
	// Readers carry every page as an <img> in picture[data-reader-page].
	{
		SiteSelector: SiteSelector{
			Title:        "h1",
			Rows:         `details > ol > li > a[href^="/manga/"]`,
			Chapter:      "b",
			ChapterTitle: "b",
			NumberRe:     `^/manga/[^/]+/[^/]+/(\d+(?:\.\d+)?)$`,
			Image:        "picture[data-reader-page] img",
		},
		Domains:         []string{"joilmang.com"},
		ChaptersWait:    `details > ol > li > a[href^="/manga/"]`,
		ImageWait:       "picture[data-reader-page] img",
		SeriesPathDepth: 2,
	},
	// lecturacelestialmoon.site (formerly celestialmoonscan.es): a client-rendered
	// app, so the series and reader are rendered in Chrome. Readers link back to
	// their series, and their page images are plain HTTP once rendered.
	{
		SiteSelector: SiteSelector{
			Title:             "h1",
			Rows:              "a.chapter-row",
			Chapter:           "span",
			ChapterTitleStrip: `^Capítulo\s*\d+(\.\d+)?(\s*·\s*)?`,
			Image:             "img.reading-page",
			SeriesLink:        `a[href^="/obra/"]`,
		},
		Domains: []string{"lecturacelestialmoon.site"},
		// the rows first paint as bare text, so wait for their label span
		ChaptersWait: "a.chapter-row span",
		ImageWait:    "img.reading-page",
	},
	// readcomicsonline.ru: Cloudflare-challenged comics whose number is only in the URL
	// (/comic/{slug}/{n}), so specials (/comic/{slug}/Annual2026) are kept unnumbered.
	// IDRe names a paged reader link's chapter; the image CDN 403s any Referer.
	{
		SiteSelector: SiteSelector{
			Title:             "h1",
			Rows:              "section div.divide-y > a",
			Chapter:           "span.text-brand-400",
			ChapterTitle:      "span.text-brand-400",
			ChapterTitleStrip: `^#\s*`,
			NumberRe:          `/comic/[^/]+/(\d+(?:\.\d+)?)/?$`,
			IDRe:              `/comic/([^/?#]+/[^/?#]+)`,
			Image:             `img[loading="lazy"][src*="/chapters/"]`,
			NoReferer:         true,
			KeepUnnumbered:    true,
		},
		Domains:      []string{"readcomicsonline.ru"},
		ChaptersWait: "section div.divide-y > a",
		// the all-pages list is hidden in single-page mode, and the wait needs a visible element
		ImageWait:       "img#reader-img",
		SeriesPathDepth: 2,
	},
	// manhwaread.com: Cloudflare's managed challenge passes on its own in a visible
	// window only. Its reader's <img>s are blob: URLs; the pages come from the
	// chapterData script, read by getPlainHTMLImageURL.
	{
		SiteSelector: SiteSelector{
			Title:        "h1.text-3xl.text-primary",
			Rows:         "#chaptersList a.chapter-item",
			Chapter:      ".chapter-item__name",
			ChapterTitle: ".chapter-item__name",
			Image:        "img.reading-image",
			// an "x5" after the number is an extra between two chapters (an afterword), read as .5
			NumberRe: `/chapter-(\d+)(?:x(\d+))?(?:[-/]|$)`,
		},
		Domains:         []string{"manhwaread.com"},
		ChaptersWait:    "#chaptersList a.chapter-item",
		ImageWait:       "img.reading-image",
		SeriesPathDepth: 2,
	},
	// kencomics.com: Next.js, and its reader API is Cloudflare-blocked for plain HTTP.
	{
		SiteSelector: SiteSelector{
			Title:    "h1",
			Rows:     "article.sr-only nav ul li a",
			Image:    `img[alt^="Page "]`,
			LockedRe: `\\?"chapter_number\\?":([\d.]+),\\?"is_locked\\?":true`,
		},
		Domains:         []string{"kencomics.com"},
		ChaptersWait:    "h1",
		ImageWait:       `img[alt^="Page "]`,
		SeriesPathDepth: 2,
	},
}

// PlainHTMLBrowser is the browser-rendered variant of PlainHTML: pages are
// fetched with a local Chrome instead of plain HTTP requests, then parsed
// with the same selector-driven logic.
type PlainHTMLBrowser struct {
	*PlainHTML
	selector BrowserSiteSelector
	// fellBack notes the first fallback to the browser, once per grabber
	fellBack sync.Once
}

// NewPlainHTMLBrowser returns a new PlainHTMLBrowser grabber
func NewPlainHTMLBrowser(g *Grabber) *PlainHTMLBrowser {
	return &PlainHTMLBrowser{PlainHTML: NewPlainHTML(g)}
}

// matchBrowserSelector returns the registered browser selector for the given
// host (matched without the www. prefix), if any
func matchBrowserSelector(host string) (BrowserSiteSelector, bool) {
	host = strings.TrimPrefix(host, "www.")
	for _, selector := range browserSelectors {
		for _, domain := range selector.Domains {
			if host == domain {
				return selector, true
			}
		}
	}
	return BrowserSiteSelector{}, false
}

// pathSeriesURL returns the series URL derived from m.URL's path when it
// looks like a chapter URL (more path segments than m.selector.SeriesPathDepth).
// Returns "" when no reconstruction is needed: the URL is already at series
// depth, or SeriesPathDepth is 0 (disabled). Query and fragment are stripped
// from the result.
func (m *PlainHTMLBrowser) pathSeriesURL() string {
	depth := m.selector.SeriesPathDepth
	if depth == 0 {
		return ""
	}
	u, err := url.Parse(m.URL)
	if err != nil {
		return ""
	}
	parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	if len(parts) <= depth {
		return ""
	}
	seriesU := *u
	seriesU.Path = "/" + strings.Join(parts[:depth], "/")
	seriesU.RawQuery = ""
	seriesU.Fragment = ""
	return seriesU.String()
}

// Test matches the URL against the registered browser-based site domains and,
// on match, renders the series page (an entry with Plain reads it over plain
// HTTP first). A chapter URL is trimmed to its series URL and rendered directly,
// avoiding a timeout while waiting for chapter-list rows on a reader page.
func (m *PlainHTMLBrowser) Test() (bool, error) {
	u, err := url.Parse(m.URL)
	if err != nil {
		return false, err
	}
	host := strings.TrimPrefix(u.Hostname(), "www.")

	selector, matched := matchBrowserSelector(host)
	if !matched {
		return false, nil
	}
	m.selector = selector
	m.site = selector.SiteSelector
	browser.SetSettle(m.selector.Settle)
	var plainErr error

	// Prefer path reconstruction: when the URL has more segments than the
	// series depth, trim the extras to get the series URL without rendering.
	// This avoids a multi-minute timeout from waiting for chapter-list rows
	// on a reader page.
	renderURL := m.URL
	if reconstructed := m.pathSeriesURL(); reconstructed != "" {
		renderURL = reconstructed
	}
	if m.selector.SeriesQuery != "" && m.selector.SeriesPathDepth > 0 {
		// with a depth set, renderURL is always at series depth by now
		if u, err := url.Parse(renderURL); err == nil {
			u.RawQuery = m.selector.SeriesQuery
			renderURL = u.String()
		}
	}

	// When we know the render target is a series URL (reconstruction worked),
	// wait only for chapter rows. Otherwise use a combined selector so both
	// series and reader pages resolve quickly.
	waitSel := m.selector.ChaptersWait
	if renderURL == m.URL && m.selector.ImageWait != "" {
		waitSel = m.selector.ChaptersWait + ", " + m.selector.ImageWait
	}

	if m.selector.Plain != nil {
		seriesURL, err := m.plainSeries(renderURL)
		if err == nil {
			m.URL = seriesURL
			m.adoptListingOrigin()
			return true, nil
		}
		if errors.Is(err, errNovel) {
			return false, err
		}
		plainErr = err
		m.fallBack(err)
	}

	// GetHTML tries headless first and, if the page is behind a challenge,
	// automatically reopens a visible window and retries — no flag needed.
	html, err := browserGetHTML(renderURL, waitSel, 0)
	if err != nil {
		return false, plainFailed(err, plainErr)
	}

	m.doc, err = goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return false, err
	}
	m.rows = m.doc.Find(m.site.Rows)

	if m.rows.Length() > 0 {
		if m.selector.Novel != "" && m.doc.Find(m.selector.Novel).Length() > 0 {
			return false, errNovel
		}
		m.URL = renderURL
		return true, nil
	}

	// No chapter rows on the rendered page. If a SeriesLink is defined and the
	// Image selector (when set) confirms this is a reader page, follow the
	// link and render the series URL (one extra render). The Image guard
	// mirrors PlainHTML's seriesURLCandidates to prevent a loose SeriesLink
	// from firing on unrelated pages.
	if m.site.SeriesLink != "" &&
		(m.site.Image == "" || m.doc.Find(m.site.Image).Length() > 0) {
		parsedURL, _ := url.Parse(renderURL)
		if link := m.doc.Find(m.site.SeriesLink).First(); link.Length() > 0 {
			if href, ok := link.Attr("href"); ok {
				seriesURL := resolveURLRelative(href, parsedURL)
				if seriesURL != "" && seriesURL != renderURL {
					seriesHTML, serr := browserGetHTML(seriesURL, m.selector.ChaptersWait, 0)
					if serr == nil {
						seriesDoc, serr := goquery.NewDocumentFromReader(strings.NewReader(seriesHTML))
						if serr == nil {
							seriesRows := seriesDoc.Find(m.site.Rows)
							if seriesRows.Length() > 0 {
								if m.selector.Novel != "" && seriesDoc.Find(m.selector.Novel).Length() > 0 {
									return false, errNovel
								}
								m.URL = seriesURL
								m.doc = seriesDoc
								m.rows = seriesRows
								return true, nil
							}
						}
					}
				}
			}
		}
	}

	return false, nil
}

// FetchChapter renders the reader page in the browser and extracts its pages
func (m *PlainHTMLBrowser) FetchChapter(f Filterable) (*Chapter, error) {
	chap := f.(*PlainHTMLChapter)

	var plainErr error
	if m.selector.Plain != nil {
		chapter, err := m.plainChapter(f, chap.URL)
		if err == nil {
			return chapter, nil
		}
		plainErr = err
		m.fallBack(err)
	}

	var html string
	var err error
	if m.selector.ReaderScroll != nil {
		html, err = browserGetHTMLWithScroll(chap.URL, m.selector.ImageWait, *m.selector.ReaderScroll, 0)
	} else {
		html, err = browserGetHTML(chap.URL, m.selector.ImageWait, 0)
	}
	if err != nil {
		return nil, plainFailed(err, plainErr)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}

	return m.readerChapter(f, doc)
}

// readerChapter builds the chapter from a rendered reader. It fails when fewer
// pages than PageSlots are there, so a scroll that stalled can't pack a short chapter.
func (m *PlainHTMLBrowser) readerChapter(f Filterable, doc *goquery.Document) (*Chapter, error) {
	chapter := m.chapterFromDoc(f, doc)
	if m.selector.PageSlots != "" {
		if slots := doc.Find(m.selector.PageSlots).Length(); len(chapter.Pages) < slots {
			return nil, fmt.Errorf("only %d of %d pages loaded in the reader", len(chapter.Pages), slots)
		}
	}
	applyPageAccept(chapter, m.selector.PageAccept)
	return chapter, nil
}

// applyPageAccept sends the chapter's pages with the given Accept, when one is
// set, and with the Sec-Fetch-Dest: image a browser sends for an image
func applyPageAccept(chapter *Chapter, accept string) {
	if accept == "" {
		return
	}
	for i := range chapter.Pages {
		if chapter.Pages[i].Headers == nil {
			chapter.Pages[i].Headers = map[string]string{}
		}
		chapter.Pages[i].Headers["Accept"] = accept
		// the same host 403s a page request without the Sec-Fetch-Dest a browser sends
		chapter.Pages[i].Headers["Sec-Fetch-Dest"] = "image"
	}
}

// plainGet fetches rawURL as a browser's top-level navigation does: templecomic
// answers a request without these headers with a redirect to its challenge
func (m *PlainHTMLBrowser) plainGet(rawURL string, retry bool) (string, error) {
	body, _, err := http.GetFinal(http.RequestParams{
		URL:          rawURL,
		DisableRetry: !retry,
		Accept:       "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		Headers: map[string]string{
			"Sec-Fetch-Dest": "document",
			"Sec-Fetch-Mode": "navigate",
			"Sec-Fetch-Site": "none",
		},
	})
	if err != nil {
		return "", err
	}
	defer body.Close()
	html, err := io.ReadAll(body)
	return string(html), err
}

// plainSeries reads the series over plain HTTP, the way Test reads it in the
// browser, and returns the series URL. A reader page has no chapter list, so
// it follows its link back to the series.
func (m *PlainHTMLBrowser) plainSeries(renderURL string) (string, error) {
	doc, err := m.plainDoc(renderURL)
	if err != nil {
		return "", err
	}
	seriesURL := renderURL
	if doc.Find(m.site.Rows).Length() == 0 {
		seriesURL = m.plainSeriesLink(doc, renderURL)
		if seriesURL == "" {
			return "", errors.New("no chapter list in the page")
		}
		if doc, err = m.plainDoc(seriesURL); err != nil {
			return "", err
		}
	}
	rows := doc.Find(m.site.Rows)
	if rows.Length() == 0 {
		return "", errors.New("no chapter list in the page")
	}
	if m.selector.Novel != "" && doc.Find(m.selector.Novel).Length() > 0 {
		return "", errNovel
	}
	m.doc = doc
	m.rows = rows
	return seriesURL, nil
}

// plainDoc reads a page over plain HTTP into a document
func (m *PlainHTMLBrowser) plainDoc(rawURL string) (*goquery.Document, error) {
	html, err := m.plainGet(rawURL, false)
	if err != nil {
		return nil, err
	}
	return goquery.NewDocumentFromReader(strings.NewReader(html))
}

// plainSeriesLink returns the series URL a reader page links back to, or ""
// when the page isn't a reader. Over plain HTTP the reader's pages sit in its
// script, not its markup, so either its Image or its decoded pages mark one.
func (m *PlainHTMLBrowser) plainSeriesLink(doc *goquery.Document, pageURL string) string {
	if m.site.SeriesLink == "" {
		return ""
	}
	reader := m.site.Image != "" && doc.Find(m.site.Image).Length() > 0
	if !reader {
		html, _ := doc.Html()
		pages, err := m.plainReaderPages(pageURL, html)
		reader = err == nil && len(pages) > 0
	}
	if !reader {
		return ""
	}
	parsedURL, _ := url.Parse(pageURL)
	href, ok := doc.Find(m.site.SeriesLink).First().Attr("href")
	if !ok {
		return ""
	}
	seriesURL := resolveURLRelative(href, parsedURL)
	if seriesURL == pageURL {
		return ""
	}
	return seriesURL
}

// plainChapter reads the reader page over plain HTTP and decodes its pages
func (m *PlainHTMLBrowser) plainChapter(f Filterable, pageURL string) (*Chapter, error) {
	html, err := m.plainGet(pageURL, true)
	if err != nil {
		return nil, err
	}
	urls, err := m.plainReaderPages(pageURL, html)
	if err != nil {
		return nil, err
	}
	if len(urls) == 0 {
		return nil, errors.New("no pages in the reader")
	}
	chapter := m.chapterFromImages(f, urls)
	if len(chapter.Pages) == 0 {
		return nil, errors.New("no pages in the reader")
	}
	applyPageAccept(chapter, m.selector.PageAccept)
	return chapter, nil
}

// plainReaderPages returns the page URLs of a reader's HTML, through its
// Plain reader; the reader's scripts are fetched relative to pageURL
func (m *PlainHTMLBrowser) plainReaderPages(pageURL, html string) ([]string, error) {
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil, err
	}
	get := func(ref string) (string, error) {
		u, err := url.Parse(ref)
		if err != nil {
			return "", err
		}
		return http.GetText(http.RequestParams{URL: base.ResolveReference(u).String(), Referer: pageURL})
	}
	return m.selector.Plain.Pages(html, get)
}

// readerScriptPages returns a PlainReader's Pages for readers that carry
// their pages in the markup or a script (ts_reader and the like), as
// getPlainHTMLImageURL reads them; image is the reader's page selector
func readerScriptPages(image string) func(html string, get func(ref string) (string, error)) ([]string, error) {
	return func(html string, _ func(ref string) (string, error)) ([]string, error) {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			return nil, err
		}
		urls := getPlainHTMLImageURL(image, doc)
		if len(urls) == 0 {
			return nil, errors.New("no pages in the reader")
		}
		return urls, nil
	}
}

// plainFailed keeps the plain HTTP reason next to the browser's error, so the
// error still matches browser.ErrMobileNoBrowser and says why a browser was needed
func plainFailed(err, plainErr error) error {
	if plainErr == nil {
		return err
	}
	return fmt.Errorf("%w (plain HTTP: %w)", err, plainErr)
}

// fallBack moves a read that plain HTTP couldn't do to the browser. A visible
// window is declared only here, so a run that stays on plain HTTP opens none.
func (m *PlainHTMLBrowser) fallBack(err error) {
	if m.selector.Plain.VisibleFallback {
		for _, domain := range m.selector.Domains {
			browserRequireVisible(domain)
		}
	}
	m.fellBack.Do(func() {
		u, _ := url.Parse(m.URL)
		notice.Warn("%s couldn't be read over plain HTTP (%v): using the browser instead.", u.Host, err)
	})
}
