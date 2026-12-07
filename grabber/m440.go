// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// M440 is a grabber for m440.in, a Laravel fork of MyMangaReaderCMS. The series
// page's chapter list is encrypted, but a reader's "Otros capítulos" dropdown
// carries the whole list, so chapters come from the latest chapter's reader.
type M440 struct {
	*Grabber
}

// NewM440 returns a new M440 grabber
func NewM440(g *Grabber) *M440 {
	return &M440{Grabber: g}
}

// M440Chapter is a chapter of m440.in, from its reader's dropdown
type M440Chapter struct {
	Chapter
	URL string
}

// m440PathRe matches a series or reader URL and captures the series URL
var m440PathRe = regexp.MustCompile(`(?i)^(https?://[^/]+/manga/[^/?#]+)`)

// m440ChapterPathRe captures the series and chapter slugs of a reader path
var m440ChapterPathRe = regexp.MustCompile(`^/manga/([^/?#]+)/([^/?#]+)`)

// m440NumberRe reads the number off a dropdown row's "Cap. N" label
var m440NumberRe = regexp.MustCompile(`(?i)^cap\.?\s*(\d+(?:\.\d+)?)$`)

// Test returns true if the URL is a series or reader page of m440.in, matched by
// the Mangas.in fork of MyMangaReaderCMS markup. The page is shared with the
// other markup testers, and only a /manga/ URL is fetched.
func (m *M440) Test() (bool, error) {
	if !m440PathRe.MatchString(m.URL) {
		return false, nil
	}
	body, err := m.identifyPage(m.URL)
	if err != nil {
		return false, nil
	}
	// the series page's own script variables, and the reader's add_read_chapters()
	// call, which plain MyMangaReaderCMS readers don't have
	isSeries := strings.Contains(body, `const jsmangaslug = "`) && strings.Contains(body, "jschaptertemp")
	isReader := strings.Contains(body, `id="chapter-list"`) && strings.Contains(body, "var pages = [") && strings.Contains(body, "add_read_chapters(")
	return isSeries || isReader, nil
}

// resolveSeriesURL rewrites a reader URL to its series URL. Series URLs are unchanged.
func (m *M440) resolveSeriesURL() {
	if s := m440PathRe.FindStringSubmatch(m.URL); s != nil {
		m.URL = s[1]
	}
}

// LinkedID is the Chapter.ID of the chapter a /manga/{slug}/{chapter} link names,
// "" for a series link
func (m *M440) LinkedID() string {
	if s := m440ChapterPathRe.FindStringSubmatch(m.pastedURL().Path); s != nil {
		return "/manga/" + s[1] + "/" + s[2]
	}
	return ""
}

// FetchTitle returns the series title
func (m *M440) FetchTitle() (string, error) {
	m.resolveSeriesURL()
	doc, err := m440Page(m.URL, m.BaseUrl()+"/")
	if err != nil {
		return "", err
	}

	title := sanitizeTitle(doc.Find("h2#title").First().Text())
	if title == "" {
		return "", fmt.Errorf("m440 title %s: no title on the page", m.URL)
	}
	return title, nil
}

// m440Page fetches a page of the site and parses it
func m440Page(rawURL, referer string) (*goquery.Document, error) {
	body, err := http.GetText(http.RequestParams{URL: rawURL, Referer: referer})
	if err != nil {
		return nil, fmt.Errorf("m440 %s: %w", rawURL, err)
	}
	return goquery.NewDocumentFromReader(strings.NewReader(body))
}

// FetchChapters returns the chapters listed in the dropdown of the latest
// chapter's reader. The series page's shortcut buttons link to it.
func (m *M440) FetchChapters() (Filterables, []error) {
	m.resolveSeriesURL()
	doc, err := m440Page(m.URL, m.BaseUrl()+"/")
	if err != nil {
		return nil, []error{err}
	}

	// the shortcuts are relative to /manga/, and the last one is the latest chapter
	href := doc.Find("#shortcut a.btn-block[href]").Last().AttrOr("href", "")
	if href == "" {
		return nil, []error{fmt.Errorf("m440 chapters %s: no chapters listed", m.URL)}
	}
	reader, err := url.Parse(m.BaseUrl() + "/manga/")
	if err != nil {
		return nil, []error{err}
	}
	readerURL, err := reader.Parse(href)
	if err != nil {
		return nil, []error{err}
	}

	doc, err = m440Page(readerURL.String(), m.URL)
	if err != nil {
		return nil, []error{err}
	}

	var chapters Filterables
	doc.Find("li#chapter-list ul.dropdown-menu li a[href]").Each(func(_ int, a *goquery.Selection) {
		match := m440NumberRe.FindStringSubmatch(sanitizeTitle(a.Text()))
		if match == nil {
			return
		}
		number, err := strconv.ParseFloat(match[1], 64)
		if err != nil {
			return
		}
		link, err := readerURL.Parse(a.AttrOr("href", ""))
		if err != nil {
			return
		}

		chapters = append(chapters, &M440Chapter{
			Chapter: Chapter{
				ID:       chapterURLID(link.String()),
				Number:   number,
				Language: "es",
				Label:    Label{Style: LabelNumbered},
			},
			URL: link.String(),
		})
	})

	return chapters, nil
}

// m440PageURL returns the image URL of a page. External pages come base64
// encoded, with the URL percent-encoded, behind an https:// prefix. Base64 of
// percent-encoded bytes never yields a "/", so one there marks a plain URL.
func m440PageURL(src string) string {
	rest := strings.TrimPrefix(src, "https://")
	if strings.Contains(rest, "/") {
		return src
	}
	decoded, err := base64.StdEncoding.DecodeString(rest)
	if err != nil {
		return src
	}
	unescaped, err := url.QueryUnescape(string(decoded))
	if err != nil || !strings.HasPrefix(unescaped, "http") {
		return src
	}
	return unescaped
}

// FetchChapter returns the pages of the reader
func (m *M440) FetchChapter(f Filterable) (*Chapter, error) {
	chap, ok := f.(*M440Chapter)
	if !ok {
		return nil, errors.New("invalid chapter type")
	}

	doc, err := m440Page(chap.URL, m.BaseUrl()+"/")
	if err != nil {
		return nil, err
	}

	chapter := &Chapter{
		ID:       chap.ID,
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   f.GetNumber(),
		Language: "es",
	}
	doc.Find("div#all img[data-src]").Each(func(_ int, img *goquery.Selection) {
		src := m440PageURL(strings.TrimSpace(img.AttrOr("data-src", "")))
		chapter.Pages = append(chapter.Pages, Page{Number: int64(len(chapter.Pages) + 1), URL: src})
	})
	if len(chapter.Pages) == 0 {
		return nil, fmt.Errorf("chapter %s: no pages on the reader", chap.URL)
	}
	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}
