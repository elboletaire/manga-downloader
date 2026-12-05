// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// MangaOni is a grabber for manga-oni.com (Spanish scanlation site). Series
// and reader pages are server-rendered HTML; the reader embeds its page list
// as a base64 payload (unicap), which the site's JavaScript decodes client-side.
type MangaOni struct {
	*Grabber
	doc *goquery.Document
}

// mangaOniChapterRe matches a chapter URL, optionally its /cascada/ reader,
// and captures the base URL, series slug and chapter ID. Series URLs
// (/manga/{slug}/) don't match.
var mangaOniChapterRe = regexp.MustCompile(`^(https?://(?:www\.)?manga-oni\.com)/lector/([^/?#]+)/([^/?#]+)(?:/cascada)?/?(?:[?#].*)?$`)

// mangaOniUnicapRe captures the base64 payload the reader page embeds as
// var unicap = '...';
var mangaOniUnicapRe = regexp.MustCompile(`var unicap = ['"]([^'"]+)['"]`)

func NewMangaOni(g *Grabber) *MangaOni {
	return &MangaOni{Grabber: g}
}

// MangaOniChapter represents a MangaOni Chapter
type MangaOniChapter struct {
	Chapter
	URL string
}

// LinkedID returns the chapter a chapter link names, "" for a series link
func (m *MangaOni) LinkedID() string {
	matches := mangaOniChapterRe.FindStringSubmatch(m.URL)
	if len(matches) < 4 {
		return ""
	}
	return "/lector/" + matches[2] + "/" + matches[3] + "/"
}

// Test returns true if the URL is a manga-oni.com URL
func (m *MangaOni) Test() (bool, error) {
	u, err := url.Parse(m.URL)
	if err != nil {
		return false, err
	}
	return strings.TrimPrefix(u.Hostname(), "www.") == "manga-oni.com", nil
}

// resolveSeriesURL resolves a chapter URL to the series URL if needed.
func (m *MangaOni) resolveSeriesURL() error {
	matches := mangaOniChapterRe.FindStringSubmatch(m.URL)
	if len(matches) < 3 {
		return nil
	}
	seriesURL := matches[1] + "/manga/" + matches[2] + "/"
	if m.URL != seriesURL {
		m.URL = seriesURL
		m.doc = nil
	}
	return nil
}

// fetchDoc fetches and caches the manga series page
func (m *MangaOni) fetchDoc() (*goquery.Document, error) {
	if m.doc != nil {
		return m.doc, nil
	}

	body, err := http.Get(http.RequestParams{URL: m.URL})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}
	m.doc = doc
	return doc, nil
}

// FetchTitle fetches and returns the manga title
func (m *MangaOni) FetchTitle() (string, error) {
	if err := m.resolveSeriesURL(); err != nil {
		return "", err
	}

	doc, err := m.fetchDoc()
	if err != nil {
		return "", err
	}

	title := sanitizeTitle(doc.Find("h1.post-title").First().Text())
	if title == "" {
		title = sanitizeTitle(doc.Find(`meta[property="og:title"]`).AttrOr("content", ""))
	}
	return title, nil
}

// FetchChapters returns the chapters of the manga. The listing is
// server-rendered; every row links to /lector/{slug}/{id}/ and carries the
// chapter number in data-num.
func (m *MangaOni) FetchChapters() (chapters Filterables, errs []error) {
	if err := m.resolveSeriesURL(); err != nil {
		return nil, []error{err}
	}

	doc, err := m.fetchDoc()
	if err != nil {
		return nil, []error{err}
	}

	seen := make(map[string]bool)
	doc.Find(`a[href*="/lector/"]`).Each(func(i int, a *goquery.Selection) {
		heading := a.Find("h3.entry-title-h2").First()
		if heading.Length() == 0 {
			return
		}

		href := strings.TrimSpace(a.AttrOr("href", ""))
		if href == "" {
			return
		}
		if !strings.HasPrefix(href, "http") {
			href = m.BaseUrl() + href
		}
		if seen[href] {
			return
		}

		numberText := strings.TrimSpace(a.Find("span.timeago").First().AttrOr("data-num", ""))
		number, err := strconv.ParseFloat(numberText, 64)
		if err != nil {
			var ok bool
			number, ok = parseChapterNumber(heading.Text())
			if !ok {
				return
			}
		}

		title := sanitizeTitle(heading.Text())
		if title == "" {
			title = fmt.Sprintf("%g", number)
		}

		seen[href] = true
		chapters = append(chapters, &MangaOniChapter{
			Chapter{
				Number:   number,
				Title:    title,
				Language: "es",
				ID:       chapterURLID(href),
			},
			href,
		})
	})

	return
}

// mangaOniPageURLs decodes unicap, which is base64 of
// "{directory}||[{page names}]||{next chapter id}".
func mangaOniPageURLs(raw string) ([]string, error) {
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, err
	}

	parts := strings.SplitN(string(decoded), "||", 3)
	if len(parts) < 2 {
		return nil, fmt.Errorf("mangaoni: malformed chapter payload")
	}

	dir := strings.TrimSpace(parts[0])
	var names []string
	if err := json.Unmarshal([]byte(parts[1]), &names); err != nil {
		return nil, err
	}

	urls := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		urls = append(urls, strings.TrimRight(dir, "/")+"/"+strings.TrimLeft(name, "/"))
	}
	if len(urls) == 0 {
		return nil, fmt.Errorf("mangaoni: no pages found")
	}
	return urls, nil
}

// FetchChapter fetches the chapter reader page and decodes its embedded page
// list. The image paths are already complete in the payload.
func (m *MangaOni) FetchChapter(f Filterable) (*Chapter, error) {
	chap := f.(*MangaOniChapter)

	body, err := http.Get(http.RequestParams{URL: chap.URL})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}

	raw := ""
	doc.Find("script").EachWithBreak(func(i int, s *goquery.Selection) bool {
		matches := mangaOniUnicapRe.FindStringSubmatch(s.Text())
		if len(matches) < 2 {
			return true
		}
		raw = matches[1]
		return false
	})
	if raw == "" {
		return nil, fmt.Errorf("mangaoni: chapter payload not found")
	}

	pages, err := mangaOniPageURLs(raw)
	if err != nil {
		return nil, err
	}

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Number:   f.GetNumber(),
		Language: "es",
		ID:       chapterURLID(chap.URL),
	}
	for i, pageURL := range pages {
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    pageURL,
		})
	}
	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}
