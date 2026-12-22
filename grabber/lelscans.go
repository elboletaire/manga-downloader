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

// LelScans is a grabber for lelscan.net (French). The series page lists every
// chapter in #chap-list, and a reader page carries all its pages in a JSON block,
// so a chapter costs one fetch.
type LelScans struct {
	*Grabber
}

// lelScansChapterRe captures the series slug and the chapter number of a reader
// path, /{slug}/chapitre-{n}, whichever of its pages follows
var lelScansChapterRe = regexp.MustCompile(`^/([^/]+)/chapitre-([\d.]+)(?:/\d+)?/?$`)

// lelScansOldRe is the reader path of the site's former layout, /scan-{slug}/{n}
// (it 301s to the current one), still followed for links saved from it
var lelScansOldRe = regexp.MustCompile(`^/scan-([^/]+)/([\d.]+)(?:/\d+)?/?$`)

func NewLelScans(g *Grabber) *LelScans {
	return &LelScans{Grabber: g}
}

// LelScansChapter represents a LelScans chapter
type LelScansChapter struct {
	Chapter
	URL string
}

// lelScansReader is the reader's JSON block: the chapter's pages, in order
type lelScansReader struct {
	Pages []struct {
		N   int64  `json:"n"`
		Src string `json:"src"`
	} `json:"pages"`
}

// lelScansChapterOf returns the series slug and the chapter number of a reader
// path, both empty when the path is none
func lelScansChapterOf(p string) (slug, number string) {
	if match := lelScansChapterRe.FindStringSubmatch(p); match != nil {
		return match[1], match[2]
	}
	if match := lelScansOldRe.FindStringSubmatch(p); match != nil {
		return match[1], match[2]
	}
	return "", ""
}

// LinkedID returns the chapter a reader link (a chapter's, or one of its pages')
// names, in the form the listing's hrefs take, "" for any other URL
func (m *LelScans) LinkedID() string {
	slug, number := lelScansChapterOf(m.pastedURL().Path)
	if slug == "" {
		return ""
	}
	return "/" + slug + "/chapitre-" + number + "/"
}

// Test returns true if the URL is a lelscan.net URL
func (m *LelScans) Test() (bool, error) {
	u, err := url.Parse(m.URL)
	if err != nil {
		return false, err
	}
	return strings.TrimPrefix(u.Hostname(), "www.") == "lelscan.net", nil
}

// resolveSeriesURL turns a reader URL into its series URL, /{slug}/, which is
// read from the path alone; any other URL is left as it is
func (m *LelScans) resolveSeriesURL() error {
	u, err := url.Parse(m.URL)
	if err != nil {
		return err
	}
	if slug, _ := lelScansChapterOf(u.Path); slug != "" {
		m.URL = m.BaseUrl() + "/" + slug + "/"
	}

	return nil
}

// fetchDoc fetches a page of the site as a parsed document
func (m *LelScans) fetchDoc(pageURL string) (*goquery.Document, error) {
	body, err := http.Get(http.RequestParams{URL: pageURL})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	return goquery.NewDocumentFromReader(body)
}

// FetchTitle returns the series title, from its heading
func (m *LelScans) FetchTitle() (string, error) {
	if err := m.resolveSeriesURL(); err != nil {
		return "", err
	}

	doc, err := m.fetchDoc(m.URL)
	if err != nil {
		return "", err
	}

	return sanitizeTitle(doc.Find("h1.hero-title").First().Text()), nil
}

// FetchChapters returns the chapters listed in the series page
func (m *LelScans) FetchChapters() (chapters Filterables, errs []error) {
	if err := m.resolveSeriesURL(); err != nil {
		return nil, []error{err}
	}

	doc, err := m.fetchDoc(m.URL)
	if err != nil {
		return nil, []error{err}
	}

	doc.Find("ol#chap-list li.chap").Each(func(_ int, s *goquery.Selection) {
		number, err := strconv.ParseFloat(strings.TrimSpace(s.AttrOr("data-c", "")), 64)
		if err != nil {
			return
		}
		href := s.Find("a").First().AttrOr("href", "")
		if href == "" {
			return
		}

		chapters = append(chapters, &LelScansChapter{
			Chapter{
				Number: number,
				ID:     chapterURLID(href),
				Label:  Label{Style: LabelNumbered},
			},
			m.absoluteURL(href),
		})
	})

	return
}

// absoluteURL returns href on the site, which the listing writes as a path
func (m *LelScans) absoluteURL(href string) string {
	if strings.HasPrefix(href, "http") {
		return href
	}
	return m.BaseUrl() + href
}

// FetchChapter reads the chapter's reader, whose JSON block lists every page
func (m *LelScans) FetchChapter(f Filterable) (*Chapter, error) {
	chap := f.(*LelScansChapter)

	doc, err := m.fetchDoc(chap.URL)
	if err != nil {
		return nil, err
	}

	var reader lelScansReader
	if err := json.Unmarshal([]byte(doc.Find("script#reader-data").First().Text()), &reader); err != nil {
		return nil, fmt.Errorf("%s: reader data: %w", ChapterLabel(f), err)
	}

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   f.GetNumber(),
		Language: "fr",
		ID:       chap.ID,
	}
	for _, page := range reader.Pages {
		src := strings.TrimSpace(page.Src)
		if src == "" {
			continue
		}
		chapter.Pages = append(chapter.Pages, Page{
			Number: page.N,
			URL:    m.absoluteURL(src),
		})
	}
	if len(chapter.Pages) == 0 {
		return nil, fmt.Errorf("%s has no pages", ChapterLabel(f))
	}
	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}
