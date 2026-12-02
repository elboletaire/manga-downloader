// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// Utoon is a grabber for the WordPress "mangaverse" theme (utoon.us,
// resetscans.net). The series page lists only ~10 chapters; the rest come from
// admin-ajax.php's "mangaverse_load_more", with a category id and nonce scraped from it.
type Utoon struct {
	*Grabber
}

// utoonChapterRe matches chapter URLs like
// https://www.utoon.us/en/gachiakuta/gachiakuta-chapter-167.html
// It requires -chapter- in the filename to avoid matching series URLs like
// https://www.utoon.us/en/manga/gachiakuta.html
// Query strings and fragments after .html are tolerated.
var utoonChapterRe = regexp.MustCompile(`^https?://[^/]+/en/([^/]+)/[^/]+-chapter-\d[^/]*\.html(?:[?#].*)?$`)

func NewUtoon(g *Grabber) *Utoon {
	return &Utoon{Grabber: g}
}

// UtoonChapter is a chapter for Utoon
type UtoonChapter struct {
	Chapter
	URL string
}

// LinkedID returns the chapter a chapter link names, "" for a series link
func (u *Utoon) LinkedID() string {
	return u.pathLinkedID(u.URL)
}

// Test returns true if the URL is a utoon.us or resetscans.net URL
func (u *Utoon) Test() (bool, error) {
	re := regexp.MustCompile(`utoon\.us|resetscans\.net`)
	return re.MatchString(u.URL), nil
}

// utoonChapterURL checks if the URL is a chapter URL.
func utoonChapterURL(url string) bool {
	return utoonChapterRe.MatchString(url)
}

// utoonResolveSeriesURL finds the series URL from a chapter page by querying
// the <a class="manga-series"> link, which is distinct from sidebar links.
func utoonResolveSeriesURL(chapterURL string) (string, error) {
	if !utoonChapterURL(chapterURL) {
		return "", nil
	}

	body, err := http.Get(http.RequestParams{
		URL: chapterURL,
	})
	if err != nil {
		return "", err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return "", err
	}

	href, ok := doc.Find("a.manga-series").First().Attr("href")
	if !ok || href == "" {
		return "", errSeriesNotFound(chapterURL)
	}

	return href, nil
}

// resolveSeriesURL resolves a chapter URL to the series URL if needed.
func (u *Utoon) resolveSeriesURL() error {
	if !utoonChapterURL(u.URL) {
		return nil
	}

	seriesURL, err := utoonResolveSeriesURL(u.URL)
	if err != nil {
		return err
	}

	u.URL = seriesURL
	return nil
}

// FetchTitle fetches and returns the manga title
func (u *Utoon) FetchTitle() (string, error) {
	if err := u.resolveSeriesURL(); err != nil {
		return "", err
	}

	doc, err := u.seriesDoc()
	if err != nil {
		return "", err
	}

	return sanitizeTitle(doc.Find("h1.series-title").First().Text()), nil
}

// utoonAjaxConfigRe extracts the ajax url and per-page nonce the theme's own
// JS uses to call admin-ajax.php (var mangaverse_ajax = {"ajax_url":"...","nonce":"..."})
var utoonAjaxConfigRe = regexp.MustCompile(`var mangaverse_ajax = \{"ajax_url":"([^"]+)","nonce":"([^"]+)"`)

// FetchChapters returns the chapters of the manga, starting with the ones
// already rendered in the series page and paginating through the theme's
// "load more" ajax endpoint until it reports no more pages. Some duplicate
// entries (same chapter URL) turn up in the tail pages due to what looks
// like an off-by-one in the theme's own pagination query, so entries are
// deduplicated by URL as they're collected.
func (u *Utoon) FetchChapters() (chapters Filterables, errs []error) {
	if err := u.resolveSeriesURL(); err != nil {
		return nil, []error{err}
	}

	doc, err := u.seriesDoc()
	if err != nil {
		return nil, []error{err}
	}

	html, _ := doc.Html()
	m := utoonAjaxConfigRe.FindStringSubmatch(html)
	if len(m) < 3 {
		errs = append(errs, fmt.Errorf("could not find mangaverse ajax config in %s", u.URL))
		return
	}
	ajaxURL, nonce := m[1], m[2]

	list := doc.Find(".chapters-list")
	categoryID := list.AttrOr("data-category", "")
	if categoryID == "" {
		errs = append(errs, fmt.Errorf("could not find chapter category id in %s", u.URL))
		return
	}

	seriesTitle := sanitizeTitle(doc.Find("h1.series-title").First().Text())
	seen := map[string]bool{}
	collect := func(sel *goquery.Selection) {
		sel.Find(".chapter-item").Each(func(i int, s *goquery.Selection) {
			link := s.Find("a.chapter-link")
			href := link.AttrOr("href", "")
			if href == "" || seen[href] {
				return
			}
			// the titles repeat the series name ("Series, Chapter 5"), which
			// the filename already carries; a title that is only the name stays
			title := sanitizeTitle(link.Find(".chapter-title").Text())
			if stripped := stripSeriesTitle(title, seriesTitle); stripped != "" {
				title = stripped
			}
			number, ok := parseChapterNumber(title)
			if !ok {
				return
			}
			seen[href] = true
			chapters = append(chapters, &UtoonChapter{
				Chapter{Title: title, Number: number, ID: chapterURLID(href)},
				href,
			})
		})
	}

	// the ~10 most recent chapters are already rendered server-side
	collect(list)

	for page := 2; ; page++ {
		body := fmt.Sprintf(
			"action=mangaverse_load_more&nonce=%s&page=%d&type=series&category_id=%s&order=desc&lang=en",
			url.QueryEscape(nonce), page, url.QueryEscape(categoryID),
		)
		resp, err := http.PostText(http.RequestParams{
			URL:     ajaxURL,
			Referer: u.URL,
			Body:    body,
		})
		if err != nil {
			errs = append(errs, err)
			return
		}

		feed := utoonLoadMoreResponse{}
		if err = json.Unmarshal([]byte(resp), &feed); err != nil {
			errs = append(errs, err)
			return
		}
		if strings.TrimSpace(feed.Data.HTML) == "" {
			return
		}

		frag, err := goquery.NewDocumentFromReader(strings.NewReader(feed.Data.HTML))
		if err != nil {
			errs = append(errs, err)
			return
		}
		collect(frag.Selection)

		if !feed.Data.HasMore {
			return
		}
	}
}

// FetchChapter fetches a chapter and its pages
func (u *Utoon) FetchChapter(f Filterable) (*Chapter, error) {
	uchap := f.(*UtoonChapter)

	body, err := http.Get(http.RequestParams{
		URL:     uchap.URL,
		Referer: u.URL,
	})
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
		Language: "en",
		ID:       chapterURLID(uchap.URL),
	}

	pimages := getPlainHTMLImageURL(".entry-content img", doc)
	for i, img := range pimages {
		if img == "" {
			continue
		}
		if !strings.HasPrefix(img, "http") {
			img = u.BaseUrl() + img
		}
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    img,
		})
	}
	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}

// seriesDoc fetches and parses the series page
func (u *Utoon) seriesDoc() (*goquery.Document, error) {
	body, err := http.Get(http.RequestParams{
		URL: u.URL,
	})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	return goquery.NewDocumentFromReader(body)
}

// utoonLoadMoreResponse is the JSON response of the mangaverse_load_more ajax action
type utoonLoadMoreResponse struct {
	Success bool `json:"success"`
	Data    struct {
		HTML    string `json:"html"`
		HasMore bool   `json:"has_more"`
	} `json:"data"`
}
