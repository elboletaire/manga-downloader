// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/elboletaire/manga-downloader/http"
)

// PalScans is the English Next.js App Router reader at palscans.org. Its chapter
// list and reader pages ship in the RSC payload, so plain HTTP gets both. Matched
// by markup, since nothing but the markup names the platform.
type PalScans struct {
	*Grabber
}

// palScansMarkers are on every page of the platform: its images live on one
// CDN host and its social cards on the site's own API
var palScansMarkers = []string{"img.palscans.org/", "palscans.org/api/og/"}

var (
	palScansSeriesRe  = regexp.MustCompile(`^/series/([^/]+)/?$`)
	palScansChapterRe = regexp.MustCompile(`^/series/([^/]+)/chapter-[^/]+/?$`)
	palScansTitleRe   = regexp.MustCompile(`<h1[^>]*>([^<]+)</h1>`)
)

// NewPalScans returns a new PalScans grabber
func NewPalScans(g *Grabber) *PalScans {
	return &PalScans{Grabber: g}
}

// PalScansChapter is a chapter of the series, with the reader's page count
type PalScansChapter struct {
	Chapter
	URL       string
	PageCount int
}

// palScansChapter is one entry of the series page's chapter list
type palScansChapter struct {
	Number  float64  `json:"number"`
	Title   string   `json:"title"`
	Groups  []string `json:"groups"`
	CanRead bool     `json:"canRead"`
	// set while the chapter is early access, nil otherwise
	EarlyAccessUntil *time.Time `json:"earlyAccessUntil"`
	PageCount        int        `json:"pageCount"`
}

// palScansPage is one page of a chapter's reader
type palScansPage struct {
	URL string `json:"url"`
}

// Test returns true if the page of a series or chapter URL carries the
// platform's markup, fetching it once through identifyPage
func (p *PalScans) Test() (bool, error) {
	u := p.pastedURL()
	if !palScansSeriesRe.MatchString(u.Path) && !palScansChapterRe.MatchString(u.Path) {
		return false, nil
	}
	return pageHasMarkup(p.Grabber, p.URL, palScansMarkers...), nil
}

// LinkedID returns the reader path of the chapter a chapter link names, which
// is the Chapter.ID of the listed chapter; "" for a series link
func (p *PalScans) LinkedID() string {
	u := p.pastedURL()
	if !palScansChapterRe.MatchString(u.Path) {
		return ""
	}
	return chapterURLID(u.String())
}

// resolveSeriesURL turns a chapter URL into its series URL
func (p *PalScans) resolveSeriesURL() {
	u := p.pastedURL()
	if m := palScansChapterRe.FindStringSubmatch(u.Path); m != nil {
		p.URL = fmt.Sprintf("%s/series/%s", p.BaseUrl(), m[1])
	}
}

// FetchTitle returns the series title, the page's <h1>
func (p *PalScans) FetchTitle() (string, error) {
	p.resolveSeriesURL()
	body, err := http.GetText(http.RequestParams{URL: p.URL, Referer: p.BaseUrl()})
	if err != nil {
		return "", err
	}

	m := palScansTitleRe.FindStringSubmatch(body)
	if m == nil {
		return "", errors.New("no series title found on the page")
	}

	return sanitizeTitle(html.UnescapeString(m[1])), nil
}

// FetchChapters returns the English chapters of the series, the whole list the
// series page ships
func (p *PalScans) FetchChapters() (Filterables, []error) {
	p.resolveSeriesURL()
	body, err := http.GetText(http.RequestParams{URL: p.URL, Referer: p.BaseUrl()})
	if err != nil {
		return nil, []error{err}
	}

	listed, err := parsePalScansChapters(body)
	if err != nil {
		return nil, []error{err}
	}

	seriesURL, err := url.Parse(p.URL)
	if err != nil {
		return nil, []error{err}
	}
	slug := submatch(palScansSeriesRe, seriesURL.Path, 1)

	now := time.Now()
	var chapters Filterables
	var errs []error
	for _, c := range listed {
		// reader URLs are keyed by chapter number, so one number is one release
		uri, err := url.JoinPath(p.BaseUrl(), "series", slug, "chapter-"+formatChapterNumber(c.Number))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		chapter := &PalScansChapter{
			Chapter: Chapter{
				Number:   c.Number,
				Title:    sanitizeTitle(c.Title),
				ID:       chapterURLID(uri),
				Locked:   palScansLocked(c, now),
				Language: "en",
				Label:    Label{Style: LabelNumbered},
			},
			URL:       uri,
			PageCount: c.PageCount,
		}
		chapter.SetGroups(c.Groups...)
		chapters = append(chapters, chapter)
	}

	return chapters, errs
}

// FetchChapter fetches a chapter's pages, in the order the reader serves them
func (p *PalScans) FetchChapter(f Filterable) (*Chapter, error) {
	pc := f.(*PalScansChapter)

	body, err := http.GetText(http.RequestParams{URL: pc.URL, Referer: p.BaseUrl()})
	if err != nil {
		return nil, err
	}

	pages, err := palScansPages(body)
	if err != nil {
		return nil, err
	}

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   f.GetNumber(),
		Language: "en",
		ID:       pc.ID,
	}
	chapter.SetGroups(pc.GetGroups()...)

	for _, page := range pages {
		src := strings.TrimSpace(page.URL)
		if src == "" {
			continue
		}
		// the reader's own credit card is a relative path on the site, not the CDN
		if !strings.HasPrefix(src, "http") {
			src = p.BaseUrl() + src
		}
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(len(chapter.Pages) + 1),
			URL:    src,
		})
	}

	if len(chapter.Pages) == 0 {
		return nil, fmt.Errorf("no pages found for chapter %s", formatChapterNumber(f.GetNumber()))
	}
	// a short page list is a broken chapter, never a short archive
	if pc.PageCount > 0 && len(chapter.Pages) < pc.PageCount {
		return nil, fmt.Errorf("chapter %s has %d pages, the listing says %d", formatChapterNumber(f.GetNumber()), len(chapter.Pages), pc.PageCount)
	}

	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}

// palScansLocked reports whether a logged-out reader can't open the chapter:
// its canRead says so, unless its early-access window has already ended
func palScansLocked(c palScansChapter, now time.Time) bool {
	if c.CanRead {
		return false
	}
	return c.EarlyAccessUntil == nil || c.EarlyAccessUntil.After(now)
}

// parsePalScansChapters extracts the chapter list out of a series page's RSC
// payload. The series page's own chapter array is the first "chapters" key of
// its stream.
func parsePalScansChapters(html string) ([]palScansChapter, error) {
	stream, err := nextFlightStream(html)
	if err != nil {
		return nil, err
	}

	raw, err := extractBalancedJSON(stream, `"chapters":`)
	if err != nil {
		return nil, err
	}

	var chapters []palScansChapter
	if err := json.Unmarshal([]byte(raw), &chapters); err != nil {
		return nil, err
	}

	return chapters, nil
}

// palScansPages extracts the reader's "pages" array out of a chapter page's
// RSC payload
func palScansPages(html string) ([]palScansPage, error) {
	stream, err := nextFlightStream(html)
	if err != nil {
		return nil, err
	}

	raw, err := extractBalancedJSON(stream, `"pages":`)
	if err != nil {
		return nil, err
	}

	var pages []palScansPage
	if err := json.Unmarshal([]byte(raw), &pages); err != nil {
		return nil, err
	}

	return pages, nil
}
