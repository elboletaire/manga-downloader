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
	"github.com/elboletaire/manga-downloader/http"
)

// Xcomic is a grabber for xcomic.me, a Qwik site. A source is one scanlation
// of a title in one language, and its listing is paginated with ?page=N.
type Xcomic struct {
	*Grabber
}

// NewXcomic returns a new Xcomic grabber
func NewXcomic(g *Grabber) *Xcomic {
	return &Xcomic{Grabber: g}
}

// XcomicChapter is a chapter of xcomic.me, listed by its token
type XcomicChapter struct {
	Chapter
}

// xcomicPathRe matches a source, chapter or title path and captures its slug or token
var xcomicPathRe = regexp.MustCompile(`^/(?:source|chapter|title)/([^/?#]+)/?$`)

// xcomicChapterRe matches a chapter path and captures its token
var xcomicChapterRe = regexp.MustCompile(`^/chapter/([^/?#]+)/?$`)

// xcomicLabelRe reads a row's link text, "Volume 10 Chapter 83" or "Vol.2 Ch.12"
var xcomicLabelRe = regexp.MustCompile(`^(?:Vol(?:ume)?\.?\s*(\d+)\s+)?Ch(?:apter)?\.?\s*(\d+(?:\.\d+)?)$`)

// xcomicRestatedRe matches the number and volume a row's title restates
var xcomicRestatedRe = regexp.MustCompile(`^Chapter [0-9.]+(?: - Volume \d+)?`)

// xcomicTagsRe matches the scanlator tags ending a row's title, "(1r0n)", "[1r0n]", "{pre}":
// a bracket group with a letter and no space, so "(2)" or "(Part 2)" stays in the title
var xcomicTagsRe = regexp.MustCompile(`(?:\s*[(\[{][^\s()\[\]{}]*\pL[^\s()\[\]{}]*[)\]}])+\s*$`)

// xcomicTotalRe reads the series' own chapter count from "Chapters 281", and
// xcomicItemsRe the listing's row count from "Showing 1 to 198 of 281 items"
var (
	xcomicTotalRe = regexp.MustCompile(`Chapters ([\d,.\s]+)`)
	xcomicItemsRe = regexp.MustCompile(`of ([\d,.\s]+) items`)
)

// xcomicCount parses a count that may carry thousands separators
func xcomicCount(text string) (int, error) {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, text)
	return strconv.Atoi(digits)
}

// Test returns true if the URL is a source, chapter or title page of xcomic.me,
// matched by its Qwik state. Only a page on those paths is fetched.
func (x *Xcomic) Test() (bool, error) {
	u, err := url.Parse(x.URL)
	if err != nil || !xcomicPathRe.MatchString(u.Path) {
		return false, nil
	}
	body, err := x.identifyPage(x.URL)
	if err != nil {
		return false, nil
	}
	if !strings.Contains(body, `<script type="qwik/state"`) {
		return false, nil
	}
	isTitle := strings.HasPrefix(u.Path, "/title/") && strings.Contains(body, `href="/source/`)
	return isTitle || strings.Contains(body, `id="chapters"`) || strings.Contains(body, `"imageUrls"`), nil
}

// resolveSeriesURL moves a chapter URL to its source, read from the chapter
// page's "Back to Comic" link. A title lists several languages, so it's refused.
func (x *Xcomic) resolveSeriesURL() error {
	u, err := url.Parse(x.URL)
	if err != nil {
		return err
	}
	if strings.HasPrefix(u.Path, "/title/") {
		return fmt.Errorf("xcomic %s: a title lists its sources in several languages, paste one of its /source/ links", x.URL)
	}
	if s := submatch(xcomicPathRe, u.Path, 1); s != "" && strings.HasPrefix(u.Path, "/source/") {
		x.URL = x.BaseUrl() + "/source/" + s
		return nil
	}
	if !strings.HasPrefix(u.Path, "/chapter/") {
		return errSeriesNotFound(x.URL)
	}
	body, err := http.GetText(http.RequestParams{URL: x.URL, Referer: x.BaseUrl() + "/"})
	if err != nil {
		return fmt.Errorf("xcomic %s: %w", x.URL, err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return err
	}
	href := doc.Find(`a[href^="/source/"]`).First().AttrOr("href", "")
	if !strings.HasPrefix(href, "/source/") {
		return errSeriesNotFound(x.URL)
	}
	x.URL = x.BaseUrl() + href
	return nil
}

// LinkedID is the Chapter.ID of the chapter a /chapter/{token} link names, "" otherwise
func (x *Xcomic) LinkedID() string {
	return submatch(xcomicChapterRe, x.pastedURL().Path, 1)
}

// xcomicPage fetches a page of the site, its body as text
func xcomicPage(rawURL, referer string) (string, error) {
	body, err := http.GetText(http.RequestParams{URL: rawURL, Referer: referer})
	if err != nil {
		return "", fmt.Errorf("xcomic %s: %w", rawURL, err)
	}
	return body, nil
}

// FetchTitle returns the title, the page's <title> before " :: "
func (x *Xcomic) FetchTitle() (string, error) {
	if err := x.resolveSeriesURL(); err != nil {
		return "", err
	}
	body, err := xcomicPage(x.URL, x.BaseUrl()+"/")
	if err != nil {
		return "", err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return "", err
	}
	title, _, _ := strings.Cut(doc.Find("title").Text(), " :: ")
	title = sanitizeTitle(title)
	if title == "" {
		return "", fmt.Errorf("xcomic title %s: no title on the page", x.URL)
	}
	return title, nil
}

// xcomicRow is a chapter row of a listing page
type xcomicRow struct {
	token  string
	volume int
	number float64
	title  string
}

// xcomicRows reads the chapter rows of a listing page, in the order shown
func xcomicRows(doc *goquery.Document) ([]xcomicRow, error) {
	var rows []xcomicRow
	var err error
	doc.Find(`a[href^="/chapter/"]`).EachWithBreak(func(_ int, a *goquery.Selection) bool {
		token := strings.TrimPrefix(a.AttrOr("href", ""), "/chapter/")
		m := xcomicLabelRe.FindStringSubmatch(strings.TrimSpace(a.Text()))
		if m == nil {
			err = fmt.Errorf("xcomic chapter %s: no number in %q", token, a.Text())
			return false
		}
		row := xcomicRow{token: token, title: xcomicTitle(a.Next().Text())}
		row.volume, _ = strconv.Atoi(m[1])
		row.number, _ = strconv.ParseFloat(m[2], 64)
		rows = append(rows, row)
		return true
	})
	return rows, err
}

// xcomicTitle returns a row's title from its span, which restates the number
// and volume and may end with a scanlator tag, as "Chapter 83 - Volume 10 (1r0n)"
func xcomicTitle(span string) string {
	title := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(span), ":"))
	restated := xcomicRestatedRe.FindString(title)
	if restated == "" {
		return title
	}
	rest := xcomicTagsRe.ReplaceAllString(title[len(restated):], "")
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), "-"))
}

// FetchChapters returns the chapters of every listing page. The site counts
// its chapters by number, so the listing must hold that many distinct ones.
func (x *Xcomic) FetchChapters() (Filterables, []error) {
	if err := x.resolveSeriesURL(); err != nil {
		return nil, []error{err}
	}

	var rows []xcomicRow
	seen := map[string]bool{}
	total, items := -1, -1
	for page := 1; ; page++ {
		body, err := xcomicPage(fmt.Sprintf("%s?page=%d", x.URL, page), x.BaseUrl()+"/")
		if err != nil {
			return nil, []error{err}
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		if err != nil {
			return nil, []error{err}
		}
		if total < 0 {
			if m := xcomicTotalRe.FindStringSubmatch(doc.Find("#chapters").Text()); m != nil {
				total, _ = xcomicCount(m[1])
			}
			if m := xcomicItemsRe.FindStringSubmatch(doc.Text()); m != nil {
				items, _ = xcomicCount(m[1])
			}
			if total < 0 && items < 0 {
				return nil, []error{fmt.Errorf("xcomic chapters %s: no chapter count on the page", x.URL)}
			}
		}
		pageRows, err := xcomicRows(doc)
		if err != nil {
			return nil, []error{err}
		}
		fresh := 0
		for _, row := range pageRows {
			if seen[row.token] {
				continue
			}
			seen[row.token] = true
			rows = append(rows, row)
			fresh++
		}
		// an empty page ends the walk, and so does one with nothing new
		if fresh == 0 {
			break
		}
	}

	// the listing's own row count is the check; the distinct numbers are the fallback
	if items >= 0 {
		if len(rows) != items {
			return nil, []error{fmt.Errorf("xcomic chapters %s: listed %d chapters, the site lists %d", x.URL, len(rows), items)}
		}
	} else {
		numbers := map[float64]bool{}
		for _, row := range rows {
			numbers[row.number] = true
		}
		if len(numbers) != total {
			return nil, []error{fmt.Errorf("xcomic chapters %s: listed %d chapters, the site counts %d", x.URL, len(numbers), total)}
		}
	}

	var chapters Filterables
	for _, row := range rows {
		chapters = append(chapters, &XcomicChapter{Chapter: Chapter{
			ID:     row.token,
			Title:  row.title,
			Number: row.number,
			Volume: row.volume,
			Label:  Label{Style: LabelNumbered},
		}})
	}
	return chapters, nil
}

// FetchChapter returns the pages of the chapter, from the URLs its Qwik state lists
func (x *Xcomic) FetchChapter(f Filterable) (*Chapter, error) {
	chap, ok := f.(*XcomicChapter)
	if !ok {
		return nil, errors.New("invalid chapter type")
	}
	chapterURL := x.BaseUrl() + "/chapter/" + chap.ID
	body, err := xcomicPage(chapterURL, x.BaseUrl()+"/")
	if err != nil {
		return nil, err
	}
	urls, err := xcomicPageURLs(body)
	if err != nil {
		return nil, fmt.Errorf("chapter %s: %w", chapterURL, err)
	}

	chapter := &Chapter{
		ID:     chap.ID,
		Title:  f.GetTitle(),
		Label:  labelOf(f),
		Number: f.GetNumber(),
		Volume: chap.Volume,
	}
	for i, u := range urls {
		chapter.Pages = append(chapter.Pages, Page{Number: int64(i + 1), URL: u})
	}
	chapter.PagesCount = int64(len(chapter.Pages))
	return chapter, nil
}

// xcomicPageURLs reads the page URLs of a chapter page's Qwik state, following
// the references a repeated value is stored as
func xcomicPageURLs(body string) ([]string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	var root []any
	if err := json.Unmarshal([]byte(doc.Find(`script[type="qwik/state"]`).First().Text()), &root); err != nil {
		return nil, fmt.Errorf("xcomic state: %w", err)
	}
	pairs := xcomicImageUrls(root)
	if pairs == nil {
		return nil, errors.New("xcomic state: no imageUrls")
	}
	if len(pairs)%2 != 0 {
		return nil, errors.New("xcomic state: imageUrls is not a list of pairs")
	}

	state := xcomicState(root)
	var urls []string
	for i := 0; i < len(pairs)/2; i++ {
		tag, value, err := xcomicPair(pairs, i)
		if err != nil {
			return nil, fmt.Errorf("xcomic state: page %d: %w", i+1, err)
		}
		resolved, err := state.decode(tag, value, 0)
		if err != nil {
			return nil, fmt.Errorf("xcomic state: page %d: %w", i+1, err)
		}
		u, ok := resolved.(string)
		if !ok || !strings.HasPrefix(u, "https://") {
			return nil, fmt.Errorf("xcomic state: page %d is not a URL", i+1)
		}
		urls = append(urls, u)
	}
	if len(urls) == 0 {
		return nil, errors.New("xcomic state: imageUrls is empty")
	}
	return urls, nil
}

// xcomicState is a Qwik state, its root a flat list read as (tag, value) pairs
type xcomicState []any

// xcomicMaxRefDepth bounds the references a value may chain through, so a
// reference cycle in a broken page fails instead of recursing forever
const xcomicMaxRefDepth = 32

// xcomicPair returns pair i of a flat list of (tag, value) pairs
func xcomicPair(flat []any, i int) (float64, any, error) {
	if i < 0 || 2*i+1 >= len(flat) {
		return 0, nil, fmt.Errorf("pair %d outside %d pairs", i, len(flat)/2)
	}
	tag, ok := flat[2*i].(float64)
	if !ok {
		return 0, nil, fmt.Errorf("pair %d has no tag", i)
	}
	return tag, flat[2*i+1], nil
}

// decode returns the value of a pair. Literals (tags 0 and 3) come back as they
// are, containers (tags 4, 5 and 35) as their flat list, and a reference (tag 1)
// as the value its path names.
func (s xcomicState) decode(tag float64, value any, depth int) (any, error) {
	if depth > xcomicMaxRefDepth {
		return nil, errors.New("references nest too deep")
	}
	switch tag {
	case 0, 3:
		return value, nil
	case 1:
		// a root pair holds its path as a string, while a reference nested in a
		// container is the bare number of a root pair
		switch ref := value.(type) {
		case string:
			return s.resolve(ref, depth+1)
		case float64:
			return s.resolve(strconv.FormatFloat(ref, 'f', -1, 64), depth+1)
		}
		return nil, errors.New("reference without a path or index")
	case 4, 5, 35:
		flat, ok := value.([]any)
		if !ok {
			return nil, fmt.Errorf("container tag %v holds no list", tag)
		}
		return flat, nil
	}
	return nil, fmt.Errorf("unsupported tag %v", tag)
}

// resolve follows a reference path: its first index is a pair of the root, and
// each later one a pair of the container the path has reached
func (s xcomicState) resolve(path string, depth int) (any, error) {
	var cur any
	for n, field := range strings.Fields(path) {
		i, err := strconv.Atoi(field)
		if err != nil {
			return nil, fmt.Errorf("reference %q: %w", path, err)
		}
		flat := []any(s)
		if n > 0 {
			container, ok := cur.([]any)
			if !ok {
				return nil, fmt.Errorf("reference %q indexes a literal", path)
			}
			flat = container
		}
		tag, value, err := xcomicPair(flat, i)
		if err != nil {
			return nil, fmt.Errorf("reference %q: %w", path, err)
		}
		if cur, err = s.decode(tag, value, depth); err != nil {
			return nil, err
		}
	}
	if cur == nil {
		return nil, fmt.Errorf("reference %q is empty", path)
	}
	return cur, nil
}

// xcomicImageUrls returns the (tag, value) pairs after the "imageUrls" key of
// the state, nil when there is none
func xcomicImageUrls(node []any) []any {
	for i := 0; i+2 < len(node); i++ {
		if key, _ := node[i].(string); key == "imageUrls" {
			if kind, _ := node[i+1].(float64); kind == 4 {
				pairs, _ := node[i+2].([]any)
				return pairs
			}
		}
	}
	for _, item := range node {
		if list, ok := item.([]any); ok {
			if pairs := xcomicImageUrls(list); pairs != nil {
				return pairs
			}
		}
	}
	return nil
}
