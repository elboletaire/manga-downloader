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

// SubManhwa is a grabber for submanhwa.com (Spanish manhwa site). Series and
// reader pages are server-rendered HTML, but the chapter list is paginated by
// offset through a JSON endpoint (/lista-capitulos/serie/{id}) that returns its
// rows as an HTML fragment.
type SubManhwa struct {
	*Grabber
	doc *goquery.Document
}

// submanhwaSeriesRe matches a series URL and an optional chapter number after
// it, so a pasted chapter link can be resolved to its series.
var submanhwaSeriesRe = regexp.MustCompile(`^(https?://(?:www\.)?submanhwa\.com/serie/[^/?#]+)(?:/[\d.]+)?/?(?:\?[^#]*)?(?:#.*)?$`)

// submanhwaConfigRe captures the chapter-list config embedded in the series
// page: var C = {"url":".../lista-capitulos/serie/13616",...,"total":49,...};
var submanhwaConfigRe = regexp.MustCompile(`var C = (\{[^}]*lista-capitulos[^}]*\});`)

func NewSubmanhwa(g *Grabber) *SubManhwa {
	return &SubManhwa{Grabber: g}
}

// SubManhwaChapter represents a SubManhwa Chapter
type SubManhwaChapter struct {
	Chapter
	URL string
}

// submanhwaConfig is the part of the series page's chapter-list config this
// grabber needs.
type submanhwaConfig struct {
	URL    string `json:"url"`
	Offset int    `json:"offset"`
	Total  int    `json:"total"`
}

// submanhwaListing is the JSON envelope of a chapter-list request.
type submanhwaListing struct {
	OK   bool   `json:"ok"`
	HTML string `json:"html"`
}

// Test returns true if the URL is a submanhwa.com URL
func (m *SubManhwa) Test() (bool, error) {
	u, err := url.Parse(m.URL)
	if err != nil {
		return false, err
	}
	return strings.TrimPrefix(u.Hostname(), "www.") == "submanhwa.com", nil
}

// resolveSeriesURL resolves a chapter URL to the series URL if needed.
func (m *SubManhwa) resolveSeriesURL() error {
	matches := submanhwaSeriesRe.FindStringSubmatch(m.URL)
	if len(matches) < 2 {
		return nil
	}
	if m.URL != matches[1] {
		m.URL = matches[1]
		m.doc = nil
	}
	return nil
}

// fetchDoc fetches and caches the manga series page
func (m *SubManhwa) fetchDoc() (*goquery.Document, error) {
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
func (m *SubManhwa) FetchTitle() (string, error) {
	if err := m.resolveSeriesURL(); err != nil {
		return "", err
	}

	doc, err := m.fetchDoc()
	if err != nil {
		return "", err
	}

	title := sanitizeTitle(doc.Find("h1").First().Text())
	if title == "" {
		title = sanitizeTitle(doc.Find(`meta[property="og:title"]`).AttrOr("content", ""))
	}
	return title, nil
}

// chapterConfig reads the chapter-list endpoint and total from the series page
func (m *SubManhwa) chapterConfig(doc *goquery.Document) (submanhwaConfig, error) {
	var cfg submanhwaConfig
	found := false
	doc.Find("script").EachWithBreak(func(i int, s *goquery.Selection) bool {
		matches := submanhwaConfigRe.FindStringSubmatch(s.Text())
		if len(matches) < 2 {
			return true
		}
		if err := json.Unmarshal([]byte(matches[1]), &cfg); err != nil {
			return true
		}
		found = true
		return false
	})
	if !found || cfg.URL == "" {
		return cfg, fmt.Errorf("submanhwa: chapter-list config not found")
	}
	return cfg, nil
}

// FetchChapters returns the chapters of the manga. The series page renders
// only the newest rows; the rest come from the offset-paginated JSON endpoint.
func (m *SubManhwa) FetchChapters() (chapters Filterables, errs []error) {
	if err := m.resolveSeriesURL(); err != nil {
		return nil, []error{err}
	}

	doc, err := m.fetchDoc()
	if err != nil {
		return nil, []error{err}
	}

	cfg, err := m.chapterConfig(doc)
	if err != nil {
		return nil, []error{err}
	}

	seen := make(map[string]bool)
	for offset := 0; ; {
		endpoint := fmt.Sprintf("%s?offset=%d&limit=50&orden=desc&vol=0&dl=0&up=0", cfg.URL, offset)
		body, err := http.Get(http.RequestParams{URL: endpoint})
		if err != nil {
			return chapters, []error{err}
		}

		var listing submanhwaListing
		decodeErr := json.NewDecoder(body).Decode(&listing)
		body.Close()
		if decodeErr != nil {
			return chapters, []error{decodeErr}
		}

		rows, err := goquery.NewDocumentFromReader(strings.NewReader(listing.HTML))
		if err != nil {
			return chapters, []error{err}
		}

		added := 0
		processed := 0
		rows.Find(".lc-row").Each(func(i int, row *goquery.Selection) {
			processed++
			href := strings.TrimSpace(row.Find("a.lc-n").First().AttrOr("href", ""))
			if href == "" {
				href = strings.TrimSpace(row.Find("a.lc-t").First().AttrOr("href", ""))
			}
			if href == "" || seen[href] {
				return
			}

			numberText := strings.TrimSpace(row.AttrOr("data-num", ""))
			if numberText == "" {
				numberText = row.Find("a.lc-n").First().Text()
			}
			number, err := strconv.ParseFloat(numberText, 64)
			if err != nil {
				var ok bool
				number, ok = parseChapterNumber(numberText)
				if !ok {
					return
				}
			}

			title := sanitizeTitle(row.Find("a.lc-t").First().Text())
			if title == "" {
				title = sanitizeTitle(row.Find("a.lc-n").First().Text())
			}

			seen[href] = true
			added++
			chapters = append(chapters, &SubManhwaChapter{
				Chapter{
					Number:   number,
					Title:    title,
					Language: "es",
					ID:       chapterURLID(href),
				},
				href,
			})
		})

		if added == 0 {
			break
		}
		offset += processed
		if cfg.Total > 0 && offset >= cfg.Total {
			break
		}
	}

	return
}

// FetchChapter fetches the chapter reader page, which already contains every
// page image (the later ones lazy-loaded through data-src)
func (m *SubManhwa) FetchChapter(f Filterable) (*Chapter, error) {
	chap := f.(*SubManhwaChapter)

	body, err := http.Get(http.RequestParams{URL: chap.URL})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Number:   f.GetNumber(),
		Language: "es",
		ID:       chapterURLID(chap.URL),
	}

	doc.Find("#all img").Each(func(i int, s *goquery.Selection) {
		src := strings.TrimSpace(s.AttrOr("data-src", ""))
		if src == "" {
			src = strings.TrimSpace(s.AttrOr("data-original", ""))
		}
		if src == "" {
			src = strings.TrimSpace(s.AttrOr("src", ""))
		}
		if src == "" || strings.HasPrefix(src, "data:") || strings.Contains(src, "/covers/") {
			return
		}

		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(len(chapter.Pages) + 1),
			URL:    src,
		})
	})
	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}
