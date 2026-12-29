// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/base64"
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

// ComicWorld is a grabber for the ComicWorld WordPress theme (rinkocomics.com).
// The series page renders the newest 20 chapters and loads the rest through
// admin-ajax.php; a reader's pages are an XOR-encoded list in its page.
type ComicWorld struct {
	*Grabber
}

// ComicWorldChapter is a chapter of a ComicWorld site, with its reader URL
type ComicWorldChapter struct {
	Chapter
	URL string
}

// comicWorldAjaxRe captures the theme's ajax config from the series page
var comicWorldAjaxRe = regexp.MustCompile(`comicworld_ajax\s*=\s*(\{[^}]*\})`)

// comicWorldNumberRe captures the number of a row's label, "Chapter 9" → 9
var comicWorldNumberRe = regexp.MustCompile(`(?i)\bchapter\s+(\d+(?:\.\d+)?)`)

// comicWorldRadarAction is the action of the stricter mode that refuses this client
const comicWorldRadarAction = "action=cw_radar_page"

// NewComicWorld returns a ComicWorld grabber, matched by the theme's markup
func NewComicWorld(g *Grabber) *ComicWorld {
	return &ComicWorld{Grabber: g}
}

// Test returns true when the page carries the theme's ajax config and either the
// chapter list or the reader's page list
func (c *ComicWorld) Test() (bool, error) {
	page, err := c.identifyPage(c.URL)
	if err != nil {
		return false, nil
	}
	return strings.Contains(page, "comicworld_ajax") &&
		(strings.Contains(page, `id="cwChapters"`) || strings.Contains(page, `id="cwPages"`)), nil
}

// resolveSeriesURL moves a chapter URL to the series its reader links back to:
// a chapter's slug can differ from its series' (the reader is the only source)
func (c *ComicWorld) resolveSeriesURL() error {
	u, err := url.Parse(c.URL)
	if err != nil || !strings.HasPrefix(u.Path, "/chapter/") {
		return nil
	}
	page, err := http.GetText(http.RequestParams{URL: c.URL, Referer: c.BaseUrl()})
	if err != nil {
		return err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	if err != nil {
		return err
	}
	href := doc.Find(`a[aria-label="Back to the series"]`).First().AttrOr("href", "")
	series, err := u.Parse(href)
	if href == "" || err != nil || strings.TrimPrefix(series.Host, "www.") != strings.TrimPrefix(u.Host, "www.") {
		return errSeriesNotFound(c.URL)
	}
	c.URL = series.String()
	return nil
}

// LinkedID returns the chapter ID of a chapter link, "" for a series link
func (c *ComicWorld) LinkedID() string {
	return c.pathLinkedID(c.URL)
}

// seriesPage fetches the series page, returning its body and parsed document
func (c *ComicWorld) seriesPage() (string, *goquery.Document, error) {
	if err := c.resolveSeriesURL(); err != nil {
		return "", nil, err
	}
	body, err := http.GetText(http.RequestParams{URL: c.URL, Referer: c.BaseUrl()})
	if err != nil {
		return "", nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	return body, doc, err
}

// FetchTitle returns the series title, the first of the page's two identical h1s
func (c *ComicWorld) FetchTitle() (string, error) {
	_, doc, err := c.seriesPage()
	if err != nil {
		return "", err
	}

	return sanitizeTitle(doc.Find("h1").First().Text()), nil
}

// FetchChapters returns the chapters of the series: the rows of the page, then
// the rest the theme's load-more endpoint returns
func (c *ComicWorld) FetchChapters() (chapters Filterables, errs []error) {
	body, doc, err := c.seriesPage()
	if err != nil {
		return nil, []error{err}
	}

	seen := map[string]bool{}
	add := func(rows []*ComicWorldChapter) int {
		added := 0
		for _, row := range rows {
			if seen[row.ID] {
				continue
			}
			seen[row.ID] = true
			chapters = append(chapters, row)
			added++
		}
		return added
	}
	add(comicWorldRows(doc.Find("#cwChapters")))

	more := doc.Find("#cwMoreChapters")
	if more.Length() == 0 {
		return chapters, nil
	}
	ajax := c.BaseUrl() + "/wp-admin/admin-ajax.php"
	config := comicWorldAjaxRe.FindStringSubmatch(body)
	var theme struct {
		Nonce string `json:"nonce"`
	}
	if len(config) < 2 || json.Unmarshal([]byte(config[1]), &theme) != nil || theme.Nonce == "" {
		return chapters, append(errs, fmt.Errorf("could not find the chapter nonce in %s", c.URL))
	}

	comicID := more.AttrOr("data-comic-id", "")
	offset, err := strconv.Atoi(more.AttrOr("data-offset", "0"))
	if err != nil {
		return chapters, append(errs, err)
	}
	for {
		reply, err := http.PostText(http.RequestParams{
			URL:     ajax,
			Referer: c.URL,
			Form: url.Values{
				"action":   {"load_more_chapters"},
				"nonce":    {theme.Nonce},
				"comic_id": {comicID},
				"offset":   {strconv.Itoa(offset)},
				"order":    {"desc"},
				"ui":       {"v2"},
			},
		})
		if err != nil {
			return chapters, append(errs, err)
		}
		var answer struct {
			Success bool `json:"success"`
			Data    struct {
				HTML  string `json:"html"`
				Count int    `json:"count"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(reply), &answer); err != nil {
			return chapters, append(errs, err)
		}
		if !answer.Success {
			return chapters, append(errs, fmt.Errorf("the chapter list of %s failed to load at offset %d", c.URL, offset))
		}
		if answer.Data.Count == 0 || strings.TrimSpace(answer.Data.HTML) == "" {
			return chapters, nil
		}

		rowsDoc, err := goquery.NewDocumentFromReader(strings.NewReader(answer.Data.HTML))
		if err != nil {
			return chapters, append(errs, err)
		}
		// a reply that counts rows but adds none repeats the list, which
		// would otherwise be a silently short listing
		if add(comicWorldRows(rowsDoc.Selection)) == 0 {
			return chapters, append(errs, fmt.Errorf("the chapter list of %s repeated at offset %d", c.URL, offset))
		}
		offset += answer.Data.Count
	}
}

// comicWorldRows returns a chapter per a.chapter-item under sel. A locked row links
// to "#" and carries its real URL in data-permalink.
func comicWorldRows(sel *goquery.Selection) []*ComicWorldChapter {
	var rows []*ComicWorldChapter
	sel.Find("a.chapter-item").Each(func(_ int, s *goquery.Selection) {
		href := s.AttrOr("data-permalink", "")
		if href == "" {
			href = s.AttrOr("href", "")
		}
		if href == "" {
			return
		}
		label := sanitizeTitle(s.Find("span.font-semibold").First().Text())
		chapter := &ComicWorldChapter{
			Chapter: Chapter{
				ID:       chapterURLID(href),
				Language: "en",
				Locked:   s.HasClass("is-locked"),
				Label:    Label{Style: LabelNumbered},
			},
			URL: href,
		}
		if match := comicWorldNumberRe.FindStringSubmatch(label); match != nil {
			chapter.Number, _ = strconv.ParseFloat(match[1], 64)
		} else {
			chapter.Title = label
			chapter.Label = Label{Style: LabelUnnumbered}
		}
		rows = append(rows, chapter)
	})
	return rows
}

// FetchChapter fetches the chapter's reader and its page list
func (c *ComicWorld) FetchChapter(f Filterable) (*Chapter, error) {
	listed := f.(*ComicWorldChapter)
	body, err := http.GetText(http.RequestParams{URL: listed.URL, Referer: c.URL})
	if err != nil {
		return nil, err
	}
	pages, err := comicWorldPages(body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ChapterLabel(f), err)
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("%s has no pages", ChapterLabel(f))
	}

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   f.GetNumber(),
		Language: "en",
		ID:       listed.ID,
	}
	for i, image := range pages {
		chapter.Pages = append(chapter.Pages, Page{Number: int64(i + 1), URL: image})
	}
	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}

// comicWorldPages decodes a reader's script#cwPages: base64 of a 16-byte key then
// the JSON list of image URLs XORed with the key, repeated every 16 bytes
func comicWorldPages(html string) ([]string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}
	script := doc.Find("script#cwPages")
	if script.Length() == 0 {
		return nil, errors.New("no page list in the reader")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(script.Text()), ""))
	if err != nil {
		return nil, fmt.Errorf("the page list is not base64: %w", err)
	}
	if len(raw) <= 16 {
		return nil, errors.New("the page list is too short")
	}
	key, data := raw[:16], raw[16:]
	plain := make([]byte, len(data))
	for i := range data {
		plain[i] = data[i] ^ key[i%16]
	}

	var urls []string
	if err := json.Unmarshal(plain, &urls); err != nil {
		return nil, fmt.Errorf("the page list is not JSON: %w", err)
	}
	for _, u := range urls {
		if strings.Contains(u, comicWorldRadarAction) {
			return nil, errors.New("the site refused this client (its radar mode); the pages can't be read")
		}
	}
	return urls, nil
}
