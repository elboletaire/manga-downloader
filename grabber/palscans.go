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

// PalScans is the Next.js App Router reader at palscans.org, in English, German
// and Portuguese (BR). Its chapter lists and reader pages ship in the RSC
// payload, so plain HTTP gets both. Matched by markup, since nothing but the
// platform's own payload names it.
type PalScans struct {
	*Grabber
	// series caches the series page of each language, by code
	series map[string]*palScansSeriesPage
	// languages are the language codes the series lists
	languages []string
	// listed holds the Chapter.ID of every chapter the listing holds
	listed map[string]bool
}

// palScansDefaultLang is the language whose URLs carry no lang query
const palScansDefaultLang = "en"

// palScansSeriesMarkers are the keys a series page carries in its payload: the
// early-access timer and each chapter's canRead
var palScansSeriesMarkers = []string{`\"earlyAccessMinutes\":`, `\"canRead\":`}

// palScansReaderMarkers are the keys a reader page carries: each page's blur
// hash and its resized variants
var palScansReaderMarkers = []string{`\"blurHash\":`, `\"variants\":[{\"w\":`}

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

// palScansChapter is one entry of a series page's chapter list
type palScansChapter struct {
	Number  float64        `json:"number"`
	Title   string         `json:"title"`
	Groups  palScansGroups `json:"groups"`
	CanRead bool           `json:"canRead"`
	// set while the chapter is early access, nil otherwise
	EarlyAccessUntil *time.Time `json:"earlyAccessUntil"`
	PageCount        int        `json:"pageCount"`
}

// palScansGroups are a release's groups, listed as objects {"name": …}. Any
// other shape reads as no groups, so one odd entry never fails the listing.
type palScansGroups []string

// UnmarshalJSON reads the group names, leaving the groups empty on any other shape
func (g *palScansGroups) UnmarshalJSON(b []byte) error {
	*g = nil
	var raw []struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(b, &raw) != nil {
		return nil
	}
	for _, r := range raw {
		*g = append(*g, r.Name)
	}
	return nil
}

// palScansSeriesPage is a series page: its chapter list in one language, and
// the languages the series has
type palScansSeriesPage struct {
	Languages []string
	Chapters  []palScansChapter
}

// palScansPage is one page of a chapter's reader
type palScansPage struct {
	URL string `json:"url"`
}

// Test returns true if a series or chapter URL's page carries the platform's
// payload, fetching it once through identifyPage
func (p *PalScans) Test() (bool, error) {
	u := p.pastedURL()
	if !palScansSeriesRe.MatchString(u.Path) && !palScansChapterRe.MatchString(u.Path) {
		return false, nil
	}
	return pageHasMarkup(p.Grabber, p.URL, palScansSeriesMarkers...) ||
		pageHasMarkup(p.Grabber, p.URL, palScansReaderMarkers...), nil
}

// LinkedID returns the chapter a chapter link names: its reader path, with the
// language's lang query. A link to another language names its chapter only
// when that language is listed, since the English chapter shares the path.
func (p *PalScans) LinkedID() string {
	u := p.pastedURL()
	if !palScansChapterRe.MatchString(u.Path) {
		return ""
	}
	u.Path = strings.TrimRight(u.Path, "/")
	query := u.Query()
	lang := query.Get("lang")
	if lang == palScansDefaultLang {
		query.Del("lang")
	}
	u.RawQuery = query.Encode()

	id := chapterURLID(u.String())
	if lang != "" && lang != palScansDefaultLang && !p.listed[id] {
		return ""
	}
	return id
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

// FetchChapters returns the chapters of the series in each language --language
// names, or in every language the series has when it's unset or all
func (p *PalScans) FetchChapters() (Filterables, []error) {
	p.resolveSeriesURL()
	langs, err := p.languagesToFetch()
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
	p.listed = map[string]bool{}
	for _, lang := range langs {
		page, err := p.fetchSeries(lang)
		if err != nil {
			return nil, []error{err}
		}
		for _, c := range page.Chapters {
			// reader URLs are keyed by chapter number, so one number is one release
			uri, err := url.JoinPath(p.BaseUrl(), "series", slug, "chapter-"+formatChapterNumber(c.Number))
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if lang != palScansDefaultLang {
				uri += "?lang=" + url.QueryEscape(lang)
			}
			chapter := &PalScansChapter{
				Chapter: Chapter{
					Number:   c.Number,
					Title:    sanitizeTitle(c.Title),
					ID:       chapterURLID(uri),
					Locked:   palScansLocked(c, now),
					Language: lang,
					Label:    Label{Style: LabelNumbered},
				},
				URL:       uri,
				PageCount: c.PageCount,
			}
			chapter.SetGroups(c.Groups...)
			p.listed[chapter.ID] = true
			chapters = append(chapters, chapter)
		}
	}

	return chapters, errs
}

// languagesToFetch returns the languages to list: the one --language names, or
// every language of the series when it's unset or all
func (p *PalScans) languagesToFetch() ([]string, error) {
	if lang := p.Settings.Language; lang != "" && lang != FilterAll {
		return []string{lang}, nil
	}
	page, err := p.fetchSeries(palScansDefaultLang)
	if err != nil {
		return nil, err
	}
	return page.Languages, nil
}

// LanguageOptions lists the languages the series has, valid once FetchChapters ran
func (p *PalScans) LanguageOptions() FilterOptions {
	return FilterOptions{
		Values: uniqueValues(p.languages),
		All:    true,
	}
}

// fetchSeries fetches (and caches) the series page in lang, its chapter list
// and the languages it lists
func (p *PalScans) fetchSeries(lang string) (*palScansSeriesPage, error) {
	if cached, ok := p.series[lang]; ok {
		return cached, nil
	}

	uri := p.URL
	if lang != palScansDefaultLang {
		parsed, err := url.Parse(p.URL)
		if err != nil {
			return nil, err
		}
		parsed.RawQuery = url.Values{"lang": {lang}}.Encode()
		uri = parsed.String()
	}

	body, err := http.GetText(http.RequestParams{URL: uri, Referer: p.BaseUrl()})
	if err != nil {
		return nil, err
	}

	page, err := parsePalScansSeriesPage(body)
	if err != nil {
		return nil, err
	}

	if p.series == nil {
		p.series = map[string]*palScansSeriesPage{}
	}
	p.series[lang] = page
	p.languages = page.Languages

	return page, nil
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
		Language: pc.Language,
		ID:       pc.ID,
	}
	chapter.SetGroups(pc.GetGroups()...)

	for _, page := range pages {
		// the credit card is a relative path on the site, not one of the
		// chapter's pages; the reader's url is its largest webp variant
		if !strings.HasPrefix(page.URL, "http") {
			continue
		}
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(len(chapter.Pages) + 1),
			URL:    page.URL,
		})
	}

	if len(chapter.Pages) == 0 {
		return nil, fmt.Errorf("no pages found for chapter %s", formatChapterNumber(f.GetNumber()))
	}
	// a page short of the listed count is a broken chapter, never a short archive
	if pc.PageCount > 0 && len(chapter.Pages) != pc.PageCount {
		return nil, fmt.Errorf("chapter %s has %d pages, the listing says %d", formatChapterNumber(f.GetNumber()), len(chapter.Pages), pc.PageCount)
	}

	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}

// palScansLocked reports whether a logged-out reader can't open the chapter. The
// listing's lock is none, early_access or premium, and canRead is computed for a
// logged-out visitor, so it decides; an early-access window that has ended frees it.
func palScansLocked(c palScansChapter, now time.Time) bool {
	if c.CanRead {
		return false
	}
	return c.EarlyAccessUntil == nil || c.EarlyAccessUntil.After(now)
}

// parsePalScansSeriesPage extracts a series page's chapter list and languages
// out of its RSC payload. A page without a readable language list is English only.
func parsePalScansSeriesPage(html string) (*palScansSeriesPage, error) {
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

	page := &palScansSeriesPage{Chapters: chapters}
	if raw, err := extractBalancedJSON(stream, `"languages":`); err == nil {
		var languages []struct {
			Language string `json:"language"`
		}
		if json.Unmarshal([]byte(raw), &languages) == nil {
			for _, l := range languages {
				if l.Language != "" {
					page.Languages = append(page.Languages, l.Language)
				}
			}
		}
	}
	if len(page.Languages) == 0 {
		page.Languages = []string{palScansDefaultLang}
	}

	return page, nil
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
