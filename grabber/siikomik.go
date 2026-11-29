// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// Siikomik is a grabber for siikomik.com: chapters come from the series page's RSC
// `initialChapters`, pages from the reader's `<img alt="Halaman N">` on signed URLs;
// no browser needed.
type Siikomik struct {
	*Grabber
	title string
}

// SiikomikChapter represents a Siikomik chapter. Slug is the chapter's path
// segment on the reader URL.
type SiikomikChapter struct {
	Chapter
	Slug string
}

// siikomikHostRe matches siikomik.com and siikomik.id, with or without www.
var siikomikHostRe = regexp.MustCompile(`(?i)^(?:www\.)?siikomik\.(?:com|id)$`)

// siikomikSeriesRe extracts the series slug from a path such as
// /komik/reverse-try/ or /komik/reverse-try/chapter-1
var siikomikSeriesRe = regexp.MustCompile(`^/komik/([^/?#]+)`)

// Test returns true if the URL is a siikomik.com or siikomik.id URL. It only
// checks the hostname and rewrites the URL to the series page on siikomik.com,
// so a chapter link or the old domain loads the whole series.
func (s *Siikomik) Test() (bool, error) {
	u, err := url.Parse(s.URL)
	if err != nil {
		return false, nil
	}
	if !siikomikHostRe.MatchString(u.Hostname()) {
		return false, nil
	}

	if matches := siikomikSeriesRe.FindStringSubmatch(u.Path); matches != nil {
		s.URL = "https://siikomik.com/komik/" + matches[1] + "/"
	}

	return true, nil
}

// NewSiikomik returns a new Siikomik grabber
func NewSiikomik(g *Grabber) *Siikomik {
	return &Siikomik{Grabber: g}
}

// FetchTitle fetches and returns the manga title
func (s *Siikomik) FetchTitle() (string, error) {
	if s.title != "" {
		return s.title, nil
	}

	doc, err := s.fetchDocument(s.URL)
	if err != nil {
		return "", err
	}

	s.title = sanitizeTitle(doc.Find("h1").First().Text())

	return s.title, nil
}

// FetchChapters returns the chapters of the manga
func (s *Siikomik) FetchChapters() (chapters Filterables, errs []error) {
	body, err := http.GetText(http.RequestParams{
		URL: s.URL,
	})
	if err != nil {
		return nil, []error{err}
	}

	listed, err := siikomikChapters(body)
	if err != nil {
		return nil, []error{err}
	}

	for _, c := range listed {
		chapters = append(chapters, &SiikomikChapter{
			Chapter: Chapter{
				Number:   c.Number,
				Title:    stringValue(c.Title),
				Language: "id",
				ID:       c.ID,
				Locked:   c.isLocked(time.Now()),
				Label:    Label{Style: LabelNumbered},
			},
			Slug: c.Slug,
		})
	}

	return
}

// FetchChapter fetches a chapter and its pages
func (s *Siikomik) FetchChapter(f Filterable) (*Chapter, error) {
	schap := f.(*SiikomikChapter)

	uri, _ := url.JoinPath(s.BaseUrl(), "komik", s.slug(), schap.Slug)
	doc, err := s.fetchDocument(uri)
	if err != nil {
		return nil, err
	}

	pages := doc.Find(`img[alt^="Halaman"]`)
	if pages.Length() == 0 {
		return nil, errors.New("no pages found in the chapter page")
	}

	chapter := &Chapter{
		Title:      f.GetTitle(),
		Label:      labelOf(f),
		Number:     f.GetNumber(),
		Language:   "id",
		PagesCount: int64(pages.Length()),
		ID:         schap.ID,
	}
	pages.Each(func(i int, img *goquery.Selection) {
		src, _ := img.Attr("src")
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    src,
		})
	})

	return chapter, nil
}

// slug returns the series slug from the URL, e.g. "reverse-try" for
// https://siikomik.com/komik/reverse-try/
func (s *Siikomik) slug() string {
	u, err := url.Parse(s.URL)
	if err != nil {
		return ""
	}

	matches := siikomikSeriesRe.FindStringSubmatch(u.Path)
	if matches == nil {
		return ""
	}
	return matches[1]
}

// fetchDocument GETs a page and parses it as HTML
func (s *Siikomik) fetchDocument(uri string) (*goquery.Document, error) {
	body, err := http.Get(http.RequestParams{
		URL: uri,
	})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	return goquery.NewDocumentFromReader(body)
}

// siikomikListed is one entry of the series page's `initialChapters`
type siikomikListed struct {
	ID     string  `json:"id"`
	Slug   string  `json:"slug"`
	Number float64 `json:"number"`
	Title  *string `json:"title"`
	FreeAt *string `json:"freeAt"`
	Locked bool    `json:"locked"`
	Access string  `json:"access"`
}

// isLocked reports whether a logged-out reader can't open the chapter: the
// listing marks it locked and its early-access timer (freeAt) hasn't run out.
func (c siikomikListed) isLocked(now time.Time) bool {
	if !c.Locked || c.Access == "FREE" {
		return false
	}
	if c.FreeAt != nil {
		if freeAt, err := time.Parse(time.RFC3339, *c.FreeAt); err == nil && !freeAt.After(now) {
			return false
		}
	}
	return true
}

// siikomikChapters decodes the `initialChapters` array of a series page's RSC
// payload. The array is JSON inside a JavaScript string, so it's unquoted first.
func siikomikChapters(body string) ([]siikomikListed, error) {
	const key = `\"initialChapters\":`
	at := strings.Index(body, key)
	if at < 0 {
		return nil, errors.New("could not find the chapter list in the series page")
	}

	// the rest of the JavaScript string is unescaped in one go, then the array
	// is decoded from its start, so it stops where the array really ends
	var raw string
	if err := json.NewDecoder(strings.NewReader(`"` + body[at+len(key):])).Decode(&raw); err != nil {
		return nil, fmt.Errorf("could not unescape the chapter list: %w", err)
	}

	var listed []siikomikListed
	if err := json.NewDecoder(strings.NewReader(raw)).Decode(&listed); err != nil {
		return nil, err
	}

	return listed, nil
}

// stringValue returns the string a nullable JSON string points to, or ""
func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
