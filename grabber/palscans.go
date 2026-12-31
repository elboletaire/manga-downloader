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
	"github.com/elboletaire/manga-downloader/notice"
)

// PalScans is the Next.js App Router reader at palscans.org. Its chapter lists
// and reader pages ship in the RSC payload, so plain HTTP gets both. Matched by
// markup, since nothing but the platform's own payload names it.
type PalScans struct {
	*Grabber
	// languages are the codes the series lists, in the site's spelling
	languages []string
	// defaultLang is the language of the series page with no lang query
	defaultLang string
	// listed holds every listed Chapter.ID, listedLangs their languages
	listed, listedLangs map[string]bool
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
	// the language a series page's chapter list is in
	palScansLanguageRe = regexp.MustCompile(`"language":"([^"]+)"`)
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

// palScansSeriesPage is a series page: its chapter list, the language it's in,
// and the languages the series has, empty when the page doesn't say
type palScansSeriesPage struct {
	Language  string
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

// LinkedID returns the chapter a chapter link names, in the link's language (the
// site's default without a lang query). "" when that language isn't listed, since
// every language shares the reader path.
func (p *PalScans) LinkedID() string {
	u := p.pastedURL()
	if !palScansChapterRe.MatchString(u.Path) {
		return ""
	}
	lang := p.defaultLang
	if asked := u.Query().Get("lang"); asked != "" {
		code, ok := p.language(asked)
		if !ok {
			return ""
		}
		lang = code
	}

	id := strings.TrimRight(u.Path, "/") + palScansLangQuery(lang)
	// an English ID has no query, so a missing one can't match another language's
	if !p.listed[id] && (lang != palScansDefaultLang || !p.listedLangs[lang]) {
		return ""
	}
	return id
}

// palScansLangQuery is the query of a URL in lang, none for English
func palScansLangQuery(lang string) string {
	if lang == palScansDefaultLang {
		return ""
	}
	return "?" + url.Values{"lang": {lang}}.Encode()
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

// FetchChapters returns the chapters of the series in the language --language
// names, else the pasted link's, else English; all lists every language
func (p *PalScans) FetchChapters() (Filterables, []error) {
	p.resolveSeriesURL()
	seriesURL, err := url.Parse(p.URL)
	if err != nil {
		return nil, []error{err}
	}
	slug := submatch(palScansSeriesRe, seriesURL.Path, 1)

	first, err := p.fetchSeries("")
	if err != nil {
		return nil, []error{err}
	}
	p.defaultLang = first.Language
	p.languages = first.Languages
	if len(p.languages) == 0 {
		notice.Warn("palscans: the series page doesn't list its languages, so only the %q chapters are available", first.Language)
		p.languages = []string{first.Language}
	}
	langs, err := p.languagesToFetch()
	if err != nil {
		return nil, []error{err}
	}

	now := time.Now()
	var chapters Filterables
	var errs []error
	p.listed, p.listedLangs = map[string]bool{}, map[string]bool{}
	for _, lang := range langs {
		page := first
		if lang != first.Language {
			if page, err = p.fetchSeries(lang); err != nil {
				return nil, []error{err}
			}
			// the site answers a language it lacks with the English list
			if page.Language != lang {
				return nil, []error{fmt.Errorf("palscans answered the %q chapter list with the %q one", lang, page.Language)}
			}
		}
		for _, c := range page.Chapters {
			// reader URLs are keyed by chapter number, so one number is one release
			uri, err := url.JoinPath(p.BaseUrl(), "series", slug, "chapter-"+formatChapterNumber(c.Number))
			if err != nil {
				errs = append(errs, err)
				continue
			}
			uri += palScansLangQuery(page.Language)
			chapter := &PalScansChapter{
				Chapter: Chapter{
					Number:   c.Number,
					Title:    sanitizeTitle(c.Title),
					ID:       chapterURLID(uri),
					Locked:   palScansLocked(c, now),
					Language: page.Language,
					Label:    Label{Style: LabelNumbered},
				},
				URL:       uri,
				PageCount: c.PageCount,
			}
			chapter.SetGroups(c.Groups...)
			p.listed[chapter.ID] = true
			p.listedLangs[page.Language] = true
			chapters = append(chapters, chapter)
		}
	}

	return chapters, errs
}

// languagesToFetch returns the languages to list, out of the ones the series has
func (p *PalScans) languagesToFetch() ([]string, error) {
	switch want := p.Settings.Language; {
	case want == FilterAll:
		return p.languages, nil
	case want != "":
		if code, ok := p.language(want); ok {
			return []string{code}, nil
		}
		return nil, &UnavailableFilterError{Filter: "language", Value: want, Available: p.LanguageOptions().Values}
	}
	for _, want := range []string{p.pastedURL().Query().Get("lang"), palScansDefaultLang} {
		if code, ok := p.language(want); ok {
			return []string{code}, nil
		}
	}
	return []string{p.defaultLang}, nil
}

// language returns the site's spelling of a language code the series has
func (p *PalScans) language(code string) (string, bool) {
	for _, l := range p.languages {
		if strings.EqualFold(l, code) {
			return l, true
		}
	}
	return "", false
}

// LanguageOptions lists the languages the series has, valid once FetchChapters ran
func (p *PalScans) LanguageOptions() FilterOptions {
	return FilterOptions{
		Values: uniqueValues(p.languages),
		All:    true,
	}
}

// fetchSeries fetches the series page in lang, "" for the site's default
func (p *PalScans) fetchSeries(lang string) (*palScansSeriesPage, error) {
	uri, err := url.Parse(p.URL)
	if err != nil {
		return nil, err
	}
	uri.RawQuery, uri.Fragment = "", ""
	if lang != "" {
		uri.RawQuery = strings.TrimPrefix(palScansLangQuery(lang), "?")
	}

	body, err := http.GetText(http.RequestParams{URL: uri.String(), Referer: p.BaseUrl()})
	if err != nil {
		return nil, err
	}

	return parsePalScansSeriesPage(body)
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

// parsePalScansSeriesPage extracts a series page's chapter list, its language and
// the series' languages out of its RSC payload
func parsePalScansSeriesPage(html string) (*palScansSeriesPage, error) {
	stream, err := nextFlightStream(html)
	if err != nil {
		return nil, err
	}

	raw, err := extractBalancedJSON(stream, `"chapters":`)
	if err != nil {
		return nil, err
	}

	page := &palScansSeriesPage{}
	if err := json.Unmarshal([]byte(raw), &page.Chapters); err != nil {
		return nil, err
	}

	// the page's own "language" is read with both lists cut out, as they may hold the key
	rest := strings.Replace(stream, raw, "", 1)
	if raw, err := extractBalancedJSON(rest, `"languages":`); err == nil {
		rest = strings.Replace(rest, raw, "", 1)
		page.Languages = palScansLanguages(raw)
	}
	page.Language = submatch(palScansLanguageRe, rest, 1)
	if page.Language == "" {
		return nil, errors.New("the series page doesn't say which language its chapters are in")
	}

	return page, nil
}

// palScansLanguages reads the codes of a [{"language": …}] list, nil on any other
// shape, so a list is never read in part
func palScansLanguages(raw string) []string {
	var list []struct {
		Language string `json:"language"`
	}
	if json.Unmarshal([]byte(raw), &list) != nil {
		return nil
	}
	var codes []string
	for _, l := range list {
		if l.Language == "" {
			return nil
		}
		codes = append(codes, l.Language)
	}
	return codes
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
