// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// Oremanga is oremanga.net (Thai, Next.js): chapters from
// api/v1/series/{slug}/chapter-list, pages from the reader's RSC payload
type Oremanga struct {
	*Grabber
	title string
}

// oremangaURLRe matches a series or chapter URL on oremanga.net and captures
// the series slug, e.g. "blue-lock" from https://www.oremanga.net/manga/blue-lock
var oremangaURLRe = regexp.MustCompile(`(?i)^https?://(?:www\.)?oremanga\.net/(?:manga|series)/([^/?#]+)`)

// NewOremanga returns a grabber for oremanga.net
func NewOremanga(g *Grabber) *Oremanga {
	return &Oremanga{Grabber: g}
}

// Test returns true if the URL is an oremanga.net series or chapter URL. It
// only reads the URL (no fetch) so it can be tried early.
func (o *Oremanga) Test() (bool, error) {
	return oremangaURLRe.MatchString(o.URL), nil
}

// FetchTitle fetches and returns the manga title
func (o *Oremanga) FetchTitle() (string, error) {
	if o.title != "" {
		return o.title, nil
	}

	slug, err := o.slug()
	if err != nil {
		return "", err
	}

	body, err := http.Get(http.RequestParams{
		URL: o.seriesURL(slug),
	})
	if err != nil {
		return "", err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return "", err
	}

	o.title = sanitizeTitle(doc.Find("h1").First().Text())

	return o.title, nil
}

// FetchChapters returns the chapters of the manga, one per listed number
func (o *Oremanga) FetchChapters() (chapters Filterables, errs []error) {
	slug, err := o.slug()
	if err != nil {
		return nil, []error{err}
	}

	uri, _ := url.JoinPath(o.BaseUrl(), "api", "v1", "series", slug, "chapter-list")
	body, err := http.GetText(http.RequestParams{
		URL:     uri,
		Referer: o.URL,
	})
	if err != nil {
		return nil, []error{err}
	}

	feed := oremangaChaptersFeed{}
	if err = json.Unmarshal([]byte(body), &feed); err != nil {
		return nil, []error{err}
	}

	for _, c := range feed.Chapters {
		number, err := strconv.ParseFloat(string(c.Number), 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("could not parse chapter number %q: %w", c.Number, err))
			continue
		}

		chapters = append(chapters, &Chapter{
			Number:   number,
			Title:    c.Title,
			Language: "th",
			Label:    Label{Style: LabelNumbered},
			ID:       chapterURLID(o.chapterURL(slug, number)),
		})
	}

	return
}

// FetchChapter fetches a chapter and its pages. A chapter whose access isn't
// "free" is paid, and its reader gives no pages to a logged-out reader.
func (o *Oremanga) FetchChapter(f Filterable) (*Chapter, error) {
	slug, err := o.slug()
	if err != nil {
		return nil, err
	}

	uri := o.chapterURL(slug, f.GetNumber())
	body, err := http.GetText(http.RequestParams{
		URL:     uri,
		Referer: o.seriesURL(slug),
	})
	if err != nil {
		return nil, err
	}

	access, pageCount, pages, err := oremangaReaderPages(body)
	if err != nil {
		return nil, err
	}
	if err := oremangaCheckReader(ChapterLabel(f), access, pageCount, pages); err != nil {
		return nil, err
	}

	chapter := &Chapter{
		Title:      f.GetTitle(),
		Label:      labelOf(f),
		Number:     f.GetNumber(),
		Language:   "th",
		PagesCount: int64(len(pages)),
		ID:         chapterURLID(uri),
	}
	for i, p := range pages {
		if p.Puzzle != nil {
			return nil, fmt.Errorf("page %d of %s is scrambled, which isn't supported", i+1, ChapterLabel(f))
		}
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    p.Src,
		})
	}

	return chapter, nil
}

// slug returns the series slug from the URL, e.g. "blue-lock" for
// https://www.oremanga.net/manga/blue-lock/chapter-367
func (o *Oremanga) slug() (string, error) {
	matches := oremangaURLRe.FindStringSubmatch(o.URL)
	if len(matches) != 2 {
		return "", fmt.Errorf("could not find series slug in url %s", o.URL)
	}
	return matches[1], nil
}

// LinkedID returns the chapter a reader link names, by its path. A /series/
// link reads as /manga/, the form the listing's IDs take.
func (o *Oremanga) LinkedID() string {
	slug, err := o.slug()
	if err != nil {
		return ""
	}
	link := strings.Replace(o.pasted(), "/series/", "/manga/", 1)
	return pathLinkedIDOf(link, o.seriesURL(slug))
}

// seriesURL returns the series page of the slug on the grabber's host
func (o *Oremanga) seriesURL(slug string) string {
	uri, _ := url.JoinPath(o.BaseUrl(), "manga", slug)
	return uri
}

// chapterURL returns the reader page of a chapter number, written as the site
// does: 340.2 for 340.20, 367 for 367.00
func (o *Oremanga) chapterURL(slug string, number float64) string {
	uri, _ := url.JoinPath(o.BaseUrl(), "manga", slug, "chapter-"+strconv.FormatFloat(number, 'f', -1, 64))
	return uri
}

// oremangaChaptersFeed is the chapter-list endpoint's answer. Title is null
// when the site gives none.
type oremangaChaptersFeed struct {
	Chapters []struct {
		Number oremangaNumber `json:"number"`
		Title  string         `json:"title"`
	} `json:"chapters"`
}

// oremangaNumber is a chapter number as the site's JSON sends it: text with
// two decimals ("340.20") or a bare number. Anything else reads as empty, and
// that chapter's ParseFloat error is reported instead of failing the listing.
type oremangaNumber string

func (n *oremangaNumber) UnmarshalJSON(b []byte) error {
	*n = ""

	var raw any
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil
	}
	switch x := raw.(type) {
	case string:
		*n = oremangaNumber(x)
	case float64:
		*n = oremangaNumber(strconv.FormatFloat(x, 'f', -1, 64))
	}
	return nil
}

// oremangaPage is a page of a reader. Puzzle is set when the page is scrambled
// into tiles, which the grabber doesn't put back together.
type oremangaPage struct {
	Src    string          `json:"src"`
	Puzzle *oremangaPuzzle `json:"puzzle"`
}

// oremangaPuzzle is the tile map of a scrambled page
type oremangaPuzzle struct {
	W     int      `json:"w"`
	H     int      `json:"h"`
	TW    int      `json:"tw"`
	TH    int      `json:"th"`
	Tiles [][4]int `json:"tiles"`
}

// oremangaCheckReader fails a chapter the reader won't give: a paid one first
// (it lists no pages), then one whose page list is shorter than its pageCount
func oremangaCheckReader(label, access string, pageCount int, pages []oremangaPage) error {
	if access != "" && access != "free" {
		return fmt.Errorf("%s is %s, only free chapters can be downloaded", label, access)
	}
	if len(pages) < pageCount {
		return fmt.Errorf("%s: the reader lists %d of the chapter's %d pages", label, len(pages), pageCount)
	}
	if len(pages) == 0 {
		return fmt.Errorf("no pages found for %s", label)
	}
	return nil
}

// oremangaReaderPages reads a reader page's access ("" when it doesn't state
// one), its pageCount and its ordered pages from the RSC payload. The caller
// checks access before the page count, since a paid chapter lists no pages.
func oremangaReaderPages(html string) (string, int, []oremangaPage, error) {
	stream, err := nextFlightStream(html)
	if err != nil {
		return "", 0, nil, err
	}

	raw, err := extractBalancedJSON(stream, `"chapter":`)
	if err != nil {
		return "", 0, nil, err
	}
	chapter := struct {
		Access    string `json:"access"`
		PageCount int    `json:"pageCount"`
	}{}
	if err := json.Unmarshal([]byte(raw), &chapter); err != nil {
		return "", 0, nil, err
	}

	// a paid chapter may ship no page list at all: the caller reports its access
	raw, err = extractBalancedJSON(stream, `"pages":`)
	if err != nil {
		return chapter.Access, chapter.PageCount, nil, nil
	}
	var pages []oremangaPage
	if err := json.Unmarshal([]byte(raw), &pages); err != nil {
		return "", 0, nil, err
	}

	return chapter.Access, chapter.PageCount, pages, nil
}
