// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/http"
)

func init() {
	// hivetoons' managed challenge never passes headless
	browser.RequireVisible("hivetoons.org")
}

// tanstackDomains are the TanStack Start comic sites matched by domain, with
// no fetch. Other hosts are detected by markup (NewTanstackComicByMarkup).
var tanstackDomains = []string{
	"en-hijala.com",
	"hivetoons.org",
	"vortexscans.org",
	"azorafly.com",
}

// tanstackSeriesURLRe is the path of a series page or one of its chapters,
// the only shapes the markup is fetched for
var tanstackSeriesURLRe = regexp.MustCompile(`^/series/[^/]+(/chapter-[^/]+)?/?$`)

// tanstackPageImage selects a reader's page images: tagged with
// data-reader-page-image on some deployments, only wrapped in the strip's
// figures on others (vortexscans, nyxscans)
const tanstackPageImage = "img[data-reader-page-image], .comic-images-wrapper figure.image-container img"

// TanstackComic is the shared implementation for the TanStack Start comic
// platform (en-hijala.com, hivetoons.org, vortexscans.org, azorafly.com and
// its clones). Their series pages only server-render the ~20 most recent
// chapters as DOM rows (the rest sits behind a client-side "Load more"), but
// the FULL chapter list ships in the page's seroval stream: an
// `initialChapters:$R[n]=[...]` literal followed by `,totalChapterCount:N`.
// Reader pages are fully server rendered too: page images are plain <img> tags
// (tanstackPageImage), no browser needed. Recently released
// chapters can be paywalled (coins/early access); those render zero reader
// images. A Cloudflare challenge on hivetoons.org (403) is cleared in a visible
// browser first, then the page is read over plain HTTP again (getChallengedPage).
type TanstackComic struct {
	*Grabber
	// byMarkup also detects the hosts not in tanstackDomains (NewTanstackComicByMarkup)
	byMarkup bool
	series   *tanstackSeries
}

// NewTanstackComic returns a TanstackComic grabber, matching the listed domains.
func NewTanstackComic(g *Grabber) *TanstackComic {
	return &TanstackComic{Grabber: g}
}

// NewTanstackComicByMarkup returns a TanstackComic grabber that also matches a
// series or chapter URL on any host whose page has the TanStack markup.
func NewTanstackComicByMarkup(g *Grabber) *TanstackComic {
	return &TanstackComic{Grabber: g, byMarkup: true}
}

// isChallenge reports whether err, from fetching rawURL, is a Cloudflare
// challenge. On a host declared visible any 403 counts.
func isChallenge(rawURL string, err error) bool {
	var se *http.StatusError
	if !errors.As(err, &se) {
		return false
	}
	return se.Challenge || se.Code == 403 && browser.NeedsVisible(rawURL)
}

// getPage returns the body of rawURL over plain HTTP, clearing a challenge first
// (see getChallengedPage)
func (t *TanstackComic) getPage(rawURL, referer, wait string) (string, error) {
	return getChallengedPage(rawURL, referer, rawURL, wait)
}

// getChallengedPage returns the body of rawURL over plain HTTP. A challenge
// (isChallenge) declares its host visible and renders warmURL until wait shows,
// then retries; the rendered DOM is discarded, as it can lack the scripts.
func getChallengedPage(rawURL, referer, warmURL, wait string) (string, error) {
	body, err := http.GetText(http.RequestParams{URL: rawURL, Referer: referer})
	if err == nil || !isChallenge(rawURL, err) {
		return body, err
	}
	u, perr := url.Parse(rawURL)
	if perr != nil {
		return "", perr
	}
	browserRequireVisible(u.Hostname())
	if _, berr := browserGetHTML(warmURL, wait, 0); berr != nil {
		// keep berr so browser.ErrNeedsPerson still reaches the callers
		return "", plainFailed(berr, err)
	}
	return http.GetText(http.RequestParams{URL: rawURL, Referer: referer})
}

// tanstackChapterSlugRe captures the chapter slug of a chapter path,
// /series/{series}/chapter-{n}
var tanstackChapterSlugRe = regexp.MustCompile(`^/series/[^/]+/(chapter-[^/]+)/?$`)

// LinkedID returns the chapter slug of a chapter link, "" for any other URL
func (t *TanstackComic) LinkedID() string {
	return submatch(tanstackChapterSlugRe, t.pastedURL().Path, 1)
}

// Test returns true for a listed domain, or for a series or chapter page of
// another host carrying the platform's markup
func (t *TanstackComic) Test() (bool, error) {
	for _, domain := range tanstackDomains {
		if hostMatchesDomain(t.URL, domain) {
			return true, nil
		}
	}
	if !t.byMarkup {
		return false, nil
	}
	u, err := url.Parse(t.URL)
	if err != nil || !tanstackSeriesURLRe.MatchString(u.Path) {
		return false, nil
	}
	// one fetch for both marker sets, so a reader page isn't GETted twice
	// when there's no cache
	page, err := t.identifyPage(t.URL)
	if err != nil {
		return false, nil
	}
	series := strings.Contains(page, "initialChapters:$R[") && strings.Contains(page, "totalChapterCount")
	reader := (strings.Contains(page, "data-reader-page-image") || strings.Contains(page, "comic-images-wrapper")) && strings.Contains(page, "$_TSR")
	return series || reader, nil
}

// TanstackChapter represents a chapter of a TanstackComic site
type TanstackChapter struct {
	Chapter
	Slug string
}

// tanstackSeries is the series title and the full chapter list embedded in
// its page
type tanstackSeries struct {
	Title             string
	Chapters          []tanstackChapter
	TotalChapterCount int
}

type tanstackChapter struct {
	Number float64 `json:"number"`
	Slug   string  `json:"slug"`
	Title  string  `json:"title"`
	// IsLocked is the site's own lock summary (coins, early access, short link)
	IsLocked          bool `json:"isLocked"`
	IsShortLinkLocked bool `json:"isShortLinkLocked"`
}

var (
	tanstackChaptersRe   = regexp.MustCompile(`initialChapters:\$R\[\d+\]=`)
	tanstackTitleRe      = regexp.MustCompile(`^postTitle:"((?:[^"\\]|\\.)*)"`)
	tanstackTotalRe      = regexp.MustCompile(`^,totalChapterCount:(\d+)`)
	serovalDefRe         = regexp.MustCompile(`^\$R\[\d+\]=`)
	tanstackChapterURLRe = regexp.MustCompile(`/series/([^/?#]+)/chapter-`)
)

// resolveSeriesURL converts a chapter URL to a series URL if needed.
func (t *TanstackComic) resolveSeriesURL() {
	if !tanstackChapterURLRe.MatchString(t.URL) {
		return
	}
	matches := tanstackChapterURLRe.FindStringSubmatch(t.URL)
	if len(matches) >= 2 {
		slug := matches[1]
		t.URL = fmt.Sprintf("%s/series/%s", t.BaseUrl(), slug)
	}
}

// FetchTitle fetches and returns the manga title
func (t *TanstackComic) FetchTitle() (string, error) {
	t.resolveSeriesURL()
	series, err := t.fetchSeries()
	if err != nil {
		return "", err
	}

	return sanitizeTitle(series.Title), nil
}

// FetchChapters returns the chapters of the manga
func (t *TanstackComic) FetchChapters() (chapters Filterables, errs []error) {
	t.resolveSeriesURL()
	series, err := t.fetchSeries()
	if err != nil {
		return nil, []error{err}
	}

	// the marker only proves the list was found, not that it has entries; the
	// whole point of parsing it is getting the full list, so if the site ever
	// starts paginating it fail loudly instead of silently truncating
	if len(series.Chapters) == 0 {
		return nil, []error{errors.New("could not find the chapter list in the series page")}
	}
	if len(series.Chapters) < series.TotalChapterCount {
		return nil, []error{fmt.Errorf(
			"the embedded chapter list is incomplete (%d of %d chapters): the site may have started paginating it",
			len(series.Chapters), series.TotalChapterCount,
		)}
	}

	for _, c := range series.Chapters {
		chapters = append(chapters, &TanstackChapter{
			Chapter{
				Number: c.Number,
				Title:  strings.TrimSpace(c.Title),
				ID:     c.Slug,
				Label:  Label{Style: LabelNumbered},
				// a short-link lock may still open to a reader (none is live to
				// check), so only the other locks fail a chapter unfetched
				Locked: c.IsLocked && !c.IsShortLinkLocked,
			},
			c.Slug,
		})
	}

	return
}

// FetchChapter fetches a chapter and its pages
func (t *TanstackComic) FetchChapter(f Filterable) (*Chapter, error) {
	tchap := f.(*TanstackChapter)

	slug, err := t.seriesSlug()
	if err != nil {
		return nil, err
	}
	uri, err := url.JoinPath(t.BaseUrl(), "series", slug, tchap.Slug)
	if err != nil {
		return nil, err
	}

	body, err := t.getPage(uri, t.URL, tanstackPageImage)
	if err != nil {
		return nil, err
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return nil, err
	}

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   f.GetNumber(),
		Language: "en",
		ID:       tchap.Slug,
		Locked:   tchap.Locked,
	}

	doc.Find(tanstackPageImage).Each(func(i int, s *goquery.Selection) {
		src := strings.TrimSpace(s.AttrOr("src", ""))
		if src == "" {
			return
		}
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    src,
		})
	})
	chapter.PagesCount = int64(len(chapter.Pages))

	if chapter.PagesCount == 0 {
		return nil, errors.New("no pages found for this chapter (it might be locked behind coins/paid early access)")
	}

	return chapter, nil
}

// seriesSlug returns the series slug from the URL (i.e. "some-manga" for
// https://vortexscans.org/series/some-manga)
func (t TanstackComic) seriesSlug() (string, error) {
	re := regexp.MustCompile(`/series/([^/?#]+)`)
	matches := re.FindStringSubmatch(t.URL)
	if len(matches) != 2 {
		return "", fmt.Errorf("could not find series slug in url %s", t.URL)
	}
	return matches[1], nil
}

// fetchSeries fetches and caches the series page (see parseTanstackSeries)
func (t *TanstackComic) fetchSeries() (*tanstackSeries, error) {
	if t.series != nil {
		return t.series, nil
	}

	body, err := t.getPage(t.URL, t.BaseUrl(), "a[href*=\"/chapter-\"]")
	if err != nil {
		return nil, err
	}

	series, err := parseTanstackSeries(body)
	if err != nil {
		return nil, err
	}

	t.series = series

	return series, nil
}

// parseTanstackSeries extracts the series title and its full chapter list out
// of a series page's seroval stream. The chapter list must be followed by the
// site's own totalChapterCount, which is what the guards in FetchChapters
// compare against.
func parseTanstackSeries(body string) (*tanstackSeries, error) {
	loc := tanstackChaptersRe.FindStringIndex(body)
	if loc == nil {
		return nil, errors.New("could not find the chapter list in the series page")
	}

	// the series object is serialized right before its chapter list, so the
	// last postTitle before it is the series' own
	idx := strings.LastIndex(body[:loc[0]], `postTitle:"`)
	if idx == -1 {
		return nil, errors.New("could not find the series title in the series page")
	}
	title := tanstackTitleRe.FindStringSubmatch(body[idx:])
	if len(title) != 2 {
		return nil, errors.New("could not parse the series title in the series page")
	}
	var decoded string
	if err := json.Unmarshal([]byte(`"`+title[1]+`"`), &decoded); err != nil {
		return nil, err
	}

	// body[loc[1]:] starts right at the array's "["
	raw, err := extractBalancedJSON(body[loc[1]:], "")
	if err != nil {
		return nil, err
	}

	total := tanstackTotalRe.FindStringSubmatch(body[loc[1]+len(raw):])
	if len(total) != 2 {
		return nil, errors.New("could not find totalChapterCount after the chapter list")
	}
	totalCount, err := strconv.Atoi(total[1])
	if err != nil {
		return nil, err
	}

	js, err := serovalToJSON(raw)
	if err != nil {
		return nil, err
	}

	series := &tanstackSeries{Title: decoded, TotalChapterCount: totalCount}
	if err := json.Unmarshal([]byte(js), &series.Chapters); err != nil {
		return nil, err
	}

	return series, nil
}

// serovalToJSON rewrites a seroval-serialized JavaScript literal (the form
// TanStack Start embeds its page data in) as JSON. Seroval writes object keys
// unquoted, booleans as !0/!1, undefined as void 0, and prefixes every object
// or array it defines with $R[n]= (a reference index, not data). String
// contents are copied verbatim. A bare $R[n] reference would need the rest of
// the graph, so it fails instead of being guessed at.
func serovalToJSON(lit string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(lit); {
		c := lit[i]
		switch {
		case c == '"':
			end := i + 1
			for end < len(lit) && lit[end] != '"' {
				if lit[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(lit) {
				return "", errors.New("unterminated string in the page data")
			}
			b.WriteString(lit[i : end+1])
			i = end + 1
		case c == '$':
			def := serovalDefRe.FindString(lit[i:])
			if def == "" {
				return "", errors.New("unsupported reference in the page data")
			}
			i += len(def)
		case strings.HasPrefix(lit[i:], "void 0"):
			b.WriteString("null")
			i += len("void 0")
		case c == '!' && i+1 < len(lit) && (lit[i+1] == '0' || lit[i+1] == '1'):
			if lit[i+1] == '0' {
				b.WriteString("true")
			} else {
				b.WriteString("false")
			}
			i += 2
		case c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			end := i
			for end < len(lit) && (lit[end] == '_' || (lit[end] >= 'a' && lit[end] <= 'z') || (lit[end] >= 'A' && lit[end] <= 'Z') || (lit[end] >= '0' && lit[end] <= '9')) {
				end++
			}
			word := lit[i:end]
			switch {
			case end < len(lit) && lit[end] == ':':
				b.WriteString(`"` + word + `"`)
			case word == "null" || word == "true" || word == "false":
				b.WriteString(word)
			default:
				return "", fmt.Errorf("unsupported identifier %q in the page data", word)
			}
			i = end
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), nil
}
