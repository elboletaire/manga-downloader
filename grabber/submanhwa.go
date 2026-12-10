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
	doc       *goquery.Document
	seriesURL *url.URL
}

// submanhwaSeriesRe matches a series URL and an optional chapter number after
// it, so a pasted chapter link can be resolved to its series.
var submanhwaSeriesRe = regexp.MustCompile(`^(/serie/[^/]+)(?:/([\d.]+))?/?$`)

// submanhwaReaderImages selects a reader's page images, which share the #all
// block with the group avatar.
const submanhwaReaderImages = "#all img.img-responsive"

// submanhwaConfigRe captures the chapter-list config embedded in the series
// page: var C = {"url":".../lista-capitulos/serie/13616",...,"total":49,...};
var submanhwaConfigRe = regexp.MustCompile(`\bvar\s+C\s*=\s*(\{[^}]*\})\s*;`)
var submanhwaEndpointRe = regexp.MustCompile(`(?:^|/)lista-capitulos/serie/[^/]+/?$`)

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

// Test recognises the chapter-list config on the pasted page, or on its series
// page when the pasted one is a reader that doesn't repeat it.
func (m *SubManhwa) Test() (bool, error) {
	if submanhwaSeriesURL(m.URL) == "" {
		return false, nil
	}
	doc, err := m.identifyDoc(m.URL)
	if err != nil {
		return false, err
	}
	if _, ok := submanhwaChapterConfig(doc); ok {
		return true, nil
	}
	// only submanhwa's own reader markup sends a foreign host's reader page to its series
	if !submanhwaIsReader(m.URL) || doc.Find(submanhwaReaderImages).Length() == 0 {
		return false, nil
	}
	series, err := m.identifyDoc(submanhwaSeriesURL(m.URL))
	if err != nil {
		return false, err
	}
	_, ok := submanhwaChapterConfig(series)
	return ok, nil
}

// identifyDoc parses the page at rawURL from the identify cache
func (m *SubManhwa) identifyDoc(rawURL string) (*goquery.Document, error) {
	body, err := m.identifyPage(rawURL)
	if err != nil {
		return nil, err
	}
	return goquery.NewDocumentFromReader(strings.NewReader(body))
}

// submanhwaIsReader reports whether rawURL's path names a chapter after its series
func submanhwaIsReader(rawURL string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && submatch(submanhwaSeriesRe, u.EscapedPath(), 2) != ""
}

// LinkedID names the chapter a pasted chapter URL points at.
func (m *SubManhwa) LinkedID() string {
	return m.pathLinkedID(m.URL)
}

// submanhwaSeriesURL resolves a series or reader link to its series URL.
func submanhwaSeriesURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	path := u.EscapedPath()
	seriesPath := submatch(submanhwaSeriesRe, path, 1)
	if seriesPath != "" && seriesPath == strings.TrimSuffix(path, "/") {
		seriesPath = path
	}
	return resolveURLRelative(seriesPath, u)
}

func (m *SubManhwa) resolveSeriesURL() {
	if series := submanhwaSeriesURL(m.URL); series != "" && series != m.URL {
		m.URL = series
		m.doc, m.seriesURL = nil, nil
	}
}

// fetchDoc fetches and caches the manga series page
func (m *SubManhwa) fetchDoc() (*goquery.Document, error) {
	if m.doc != nil {
		return m.doc, nil
	}

	body, finalURL, err := http.GetFinal(http.RequestParams{URL: m.URL})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}
	seriesURL, err := url.Parse(finalURL)
	if err != nil {
		return nil, err
	}
	m.doc, m.seriesURL = doc, seriesURL
	return doc, nil
}

// FetchTitle fetches and returns the manga title
func (m *SubManhwa) FetchTitle() (string, error) {
	m.resolveSeriesURL()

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
func submanhwaChapterConfig(doc *goquery.Document) (submanhwaConfig, bool) {
	var cfg submanhwaConfig
	found := false
	doc.Find("script").EachWithBreak(func(i int, s *goquery.Selection) bool {
		matches := submanhwaConfigRe.FindStringSubmatch(s.Text())
		if len(matches) < 2 {
			return true
		}
		var candidate submanhwaConfig
		if err := json.Unmarshal([]byte(matches[1]), &candidate); err != nil {
			return true
		}
		endpoint, err := url.Parse(candidate.URL)
		if err != nil || !submanhwaEndpointRe.MatchString(endpoint.Path) {
			return true
		}
		if endpoint.Scheme != "" && (endpoint.Host == "" || (endpoint.Scheme != "http" && endpoint.Scheme != "https")) {
			return true
		}
		cfg = candidate
		found = true
		return false
	})
	return cfg, found
}

// FetchChapters returns the chapters of the manga. The series page renders
// only the newest rows; the rest come from the offset-paginated JSON endpoint.
func (m *SubManhwa) FetchChapters() (chapters Filterables, errs []error) {
	m.resolveSeriesURL()

	doc, err := m.fetchDoc()
	if err != nil {
		return nil, []error{err}
	}

	cfg, ok := submanhwaChapterConfig(doc)
	if !ok {
		return nil, []error{fmt.Errorf("submanhwa: chapter-list config not found")}
	}

	seriesURL := m.seriesURL
	endpoint, err := seriesURL.Parse(cfg.URL)
	if err != nil {
		return nil, []error{err}
	}
	query := endpoint.Query()
	query.Set("limit", "50")
	query.Set("orden", "desc")
	query.Set("vol", "0")
	query.Set("dl", "0")
	query.Set("up", "0")

	seen := make(map[string]bool)
	for offset := 0; ; {
		query.Set("offset", strconv.Itoa(offset))
		endpoint.RawQuery = query.Encode()
		body, err := http.Get(http.RequestParams{URL: endpoint.String()})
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
			href = resolveURLRelative(href, seriesURL)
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

	body, finalURL, err := http.GetFinal(http.RequestParams{URL: chap.URL})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}

	readerURL, err := url.Parse(finalURL)
	if err != nil {
		return nil, err
	}

	// the group's avatar sits in #all too, but without the page class
	images := getPlainHTMLImageURL(submanhwaReaderImages, doc)
	filtered := images[:0]
	for _, src := range images {
		src = strings.TrimSpace(src)
		if src == "" {
			continue
		}
		imageURL, err := readerURL.Parse(src)
		if err == nil && (imageURL.Scheme == "http" || imageURL.Scheme == "https") && imageURL.Host != "" {
			filtered = append(filtered, imageURL.String())
		}
	}

	plain := PlainHTML{Grabber: m.Grabber}
	chapter := plain.chapterFromImages(f, filtered)
	chapter.Language = "es"
	chapter.ID = chapterURLID(chap.URL)
	chapter.PagesCount = int64(len(chapter.Pages))
	if len(chapter.Pages) == 0 {
		return nil, fmt.Errorf("submanhwa: no pages found for chapter %s", chap.URL)
	}

	return chapter, nil
}
