// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/elboletaire/manga-downloader/http"
)

// RSCComic is the shared implementation for the Next.js App Router comic
// platform behind witchtoons.net, kaynscans.com, drakecomic.net and
// elftoon.net. It's fully server rendered, so plain HTTP gets both the chapter
// list and the reader pages — they just ship inside the RSC flight payload
// instead of the DOM (the series page only renders a single "start reading"
// chapter link, so a selector-driven grabber would silently see 1 chapter and
// look like it works). Series live under /series/comic/{slug}, the chapter list is
// paginated at 100 chapters per page through a plain ?page=N query param, and
// reader pages embed their images as a "pages":[{imageUrl}] array.
type RSCComic struct {
	*Grabber
	pages map[int]*rscComicSeriesPage
	// byMarkup also detects the hosts not in rscComicDomains (NewRSCComicByMarkup)
	byMarkup bool
}

// rscComicDomains are the platform's hosts, matched without a fetch
var rscComicDomains = []string{"witchtoons.net", "kaynscans.com", "drakecomic.net", "elftoon.net"}

// rscComicMoves are the old hosts that redirect into the platform. Test
// rewrites their URLs in code, so the grabber builds URLs on the live host:
// the path prefix from is swapped for to (kaynscan's already-new paths are left alone)
var rscComicMoves = []struct {
	domain, host, from, to string
}{
	{"kaynscan.org", "kaynscans.com", "/series/", "/series/comic/"},
	{"drakecomic.org", "drakecomic.net", "/manga/", "/series/comic/"},
	{"elftoon.com", "elftoon.net", "/manga/", "/series/comic/"},
}

// rscComicMarkers are the keys every page of the platform carries in its flight payload
var rscComicMarkers = []string{"self.__next_f.push", `\"isTeamMember\":`, `\"coinPrice\":`}

// rscComicSeriesRe is the URL shape of a series or chapter on the platform
var rscComicSeriesRe = regexp.MustCompile(`^/series/comic/[^/]+`)

// NewRSCComic returns a new RSCComic grabber, matching the listed hosts.
func NewRSCComic(g *Grabber) *RSCComic {
	return &RSCComic{Grabber: g}
}

// NewRSCComicByMarkup returns an RSCComic grabber that also matches a series or
// chapter URL on any host whose page has the platform's markup.
func NewRSCComicByMarkup(g *Grabber) *RSCComic {
	return &RSCComic{Grabber: g, byMarkup: true}
}

// LinkedID returns the chapter a chapter link names, read on the path the site
// moved to, "" for any other URL
func (r *RSCComic) LinkedID() string {
	u := r.pastedURL()
	for _, move := range rscComicMoves {
		if hostMatchesDomain(r.pasted(), move.domain) {
			u.Path = rscComicMovedPath(u.Path, move.from, move.to)
		}
	}
	if !rscComicChapterURLRe.MatchString(u.Path) {
		return ""
	}
	return chapterURLID(u.String())
}

// Test returns true if the URL is on one of the platform's hosts (host check,
// no fetch), rewriting an old host's URL first. The by-markup instance also
// fetches a series or chapter URL on another host, once, to check its markup.
func (r *RSCComic) Test() (bool, error) {
	for _, move := range rscComicMoves {
		if hostMatchesDomain(r.URL, move.domain) {
			return true, r.moveURL(move.host, move.from, move.to)
		}
	}
	for _, domain := range rscComicDomains {
		if hostMatchesDomain(r.URL, domain) {
			return true, nil
		}
	}
	if !r.byMarkup || !rscComicURLShape(r.URL) {
		return false, nil
	}
	return pageHasMarkup(r.Grabber, r.URL, rscComicMarkers...), nil
}

// moveURL points the URL at the live host, swapping the path prefix from for to
// unless it already starts with to
func (r *RSCComic) moveURL(host, from, to string) error {
	uri, err := url.Parse(r.URL)
	if err != nil {
		return err
	}
	uri.Scheme = "https"
	uri.Host = host
	uri.Path = rscComicMovedPath(uri.Path, from, to)
	r.URL = uri.String()

	return nil
}

// rscComicMovedPath returns path as a moved site writes it, from's prefix
// swapped for to's
func rscComicMovedPath(path, from, to string) string {
	if strings.HasPrefix(path, from) && !strings.HasPrefix(path, to) {
		return to + strings.TrimPrefix(path, from)
	}
	return path
}

// rscComicURLShape reports whether rawURL is a series or chapter of the platform
func rscComicURLShape(rawURL string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && rscComicSeriesRe.MatchString(u.Path)
}

// RSCComicChapter represents an RSCComic chapter
type RSCComicChapter struct {
	Chapter
	URL string
}

// FetchTitle fetches and returns the manga title
func (r *RSCComic) FetchTitle() (string, error) {
	r.resolveSeriesURL()
	page, err := r.fetchSeriesPage(1)
	if err != nil {
		return "", err
	}

	return sanitizeTitle(page.Series.Title), nil
}

// FetchChapters returns the chapters of the manga
func (r *RSCComic) FetchChapters() (chapters Filterables, errs []error) {
	r.resolveSeriesURL()
	first, err := r.fetchSeriesPage(1)
	if err != nil {
		return nil, []error{err}
	}

	pages := []*rscComicSeriesPage{first}
	for i := 2; i <= first.TotalPages; i++ {
		page, err := r.fetchSeriesPage(i)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		pages = append(pages, page)
	}

	// cross-check against the site's own chapterCount, in case totalPages
	// undercounts or a page silently fails
	total := 0
	for _, page := range pages {
		total += len(page.Chapters)
	}
	if first.Series.ChapterCount > 0 && total < first.Series.ChapterCount {
		errs = append(errs, fmt.Errorf(
			"the chapter list is incomplete (%d of %d chapters): a page may have failed to load or the site started paginating differently",
			total, first.Series.ChapterCount,
		))
		return nil, errs
	}

	for _, page := range pages {
		for _, c := range page.Chapters {
			// reader URLs are keyed by chapter number, not by the chapter id
			uri, err := url.JoinPath(r.BaseUrl(), "series", "comic", first.Series.Slug, "chapter", formatChapterNumber(c.Number))
			if err != nil {
				errs = append(errs, err)
				continue
			}
			chapters = append(chapters, &RSCComicChapter{
				Chapter{
					Number: c.Number,
					Title:  strings.TrimSpace(c.Title),
					ID:     chapterURLID(uri),
					Locked: c.IsLocked,
					Label:  Label{Style: LabelNumbered},
				},
				uri,
			})
		}
	}

	return
}

// FetchChapter fetches a chapter and its pages
func (r *RSCComic) FetchChapter(f Filterable) (*Chapter, error) {
	rchap := f.(*RSCComicChapter)

	body, err := http.GetText(http.RequestParams{
		URL:     rchap.URL,
		Referer: r.URL,
	})
	if err != nil {
		return nil, err
	}

	pages, err := rscComicChapterPages(body)
	if err != nil {
		return nil, err
	}

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   f.GetNumber(),
		Language: "en",
		ID:       chapterURLID(rchap.URL),
	}

	for _, p := range pages {
		src := strings.TrimSpace(p.ImageURL)
		if src == "" {
			continue
		}
		// page URLs are relative and signed (?sig=...&exp=...), valid for
		// about an hour, which is plenty since they're downloaded right away
		if !strings.HasPrefix(src, "http") {
			src = r.BaseUrl() + src
		}
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(len(chapter.Pages) + 1),
			URL:    src,
		})
	}

	if len(chapter.Pages) == 0 {
		// the platform coin-locks its most recent chapters; those still list
		// but their reader ships no images at all, so fail loudly instead of
		// packing an empty archive
		return nil, fmt.Errorf("no pages found for chapter %s (it may be premium/coin locked)", formatChapterNumber(f.GetNumber()))
	}

	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}

// rscComicChapterPages extracts the reader's `"pages":[...]` array out of a
// chapter page's RSC flight payload
func rscComicChapterPages(html string) ([]rscComicPage, error) {
	stream, err := nextFlightStream(html)
	if err != nil {
		return nil, err
	}

	raw, err := extractBalancedJSON(stream, `"pages":`)
	if err != nil {
		return nil, err
	}

	var pages []rscComicPage
	if err := json.Unmarshal([]byte(raw), &pages); err != nil {
		return nil, err
	}

	return pages, nil
}

// fetchSeriesPage fetches (and caches) the given page of the series' chapter
// list, extracting the series info and chapters out of its RSC payload
func (r *RSCComic) fetchSeriesPage(page int) (*rscComicSeriesPage, error) {
	if r.pages == nil {
		r.pages = map[int]*rscComicSeriesPage{}
	}
	if cached, ok := r.pages[page]; ok {
		return cached, nil
	}

	uri := r.URL
	if page > 1 {
		parsed, err := url.Parse(uri)
		if err != nil {
			return nil, err
		}
		query := parsed.Query()
		query.Set("page", strconv.Itoa(page))
		parsed.RawQuery = query.Encode()
		uri = parsed.String()
	}

	body, err := http.GetText(http.RequestParams{
		URL:     uri,
		Referer: r.BaseUrl(),
	})
	if err != nil {
		return nil, err
	}

	parsed, err := parseRSCComicSeriesPage(body)
	if err != nil {
		return nil, err
	}

	r.pages[page] = parsed

	return parsed, nil
}

// parseRSCComicSeriesPage extracts the series info, its chapters and the
// chapter list pagination out of a series page's RSC flight payload. They're
// sibling keys of the same object, but that object is a react element tuple
// (`["$","$L6c",null,{...}]`), so each key is extracted on its own instead of
// unmarshalling a single wrapper.
func parseRSCComicSeriesPage(html string) (*rscComicSeriesPage, error) {
	stream, err := nextFlightStream(html)
	if err != nil {
		return nil, err
	}

	page := &rscComicSeriesPage{TotalPages: 1}

	raw, err := extractBalancedJSON(stream, `"series":`)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(raw), &page.Series); err != nil {
		return nil, err
	}

	raw, err = extractBalancedJSON(stream, `"chapters":`)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(raw), &page.Chapters); err != nil {
		return nil, err
	}

	if m := rscComicTotalPagesRe.FindStringSubmatch(stream); len(m) > 1 {
		if total, err := strconv.Atoi(m[1]); err == nil && total > 0 {
			page.TotalPages = total
		}
	}

	return page, nil
}

var (
	rscComicTotalPagesRe = regexp.MustCompile(`"totalPages":(\d+)`)
	rscComicChapterURLRe = regexp.MustCompile(`/series/comic/([^/?#]+)/chapter/`)
)

// resolveSeriesURL converts a chapter URL to a series URL if needed.
func (r *RSCComic) resolveSeriesURL() {
	if !rscComicChapterURLRe.MatchString(r.URL) {
		return
	}
	matches := rscComicChapterURLRe.FindStringSubmatch(r.URL)
	if len(matches) >= 2 {
		slug := matches[1]
		r.URL = fmt.Sprintf("%s/series/comic/%s", r.BaseUrl(), slug)
	}
}

// rscComicSeriesPage is one page of a series' chapter list
type rscComicSeriesPage struct {
	Series struct {
		Title        string `json:"title"`
		Slug         string `json:"slug"`
		ChapterCount int    `json:"chapterCount"`
	}
	Chapters []struct {
		Number float64 `json:"number"`
		// null for most chapters, in which case the site renders "Chapter N"
		Title string `json:"title"`
		// coin-priced chapter a logged-out reader can't open
		IsLocked bool `json:"isLocked"`
	}
	TotalPages int
}

// rscComicPage is a single page of a chapter, as embedded in the reader
type rscComicPage struct {
	ImageURL string `json:"imageUrl"`
}
