// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// Jjmhw is a grabber for 漫小肆 (jjmhw.cc and its rotating mirrors
// jjmhw2.top / mxshm.top). The site is a traditional-Chinese 韓漫 aggregator:
// the series page is server-rendered HTML listing every chapter, and the
// reader page embeds every page as a lazy <img data-original="..."> pointing
// at a CDN host (www.jjmhw13.one, or the mirror's own CDN). No browser, no
// pagination, no javascript and no cookies are involved; the images download
// over plain HTTP without a referer.
//
// It needs its own grabber instead of a PlainHTML selector because chapter
// numbers live in Chinese titles ("第1話-…"), which chapterNumberRe doesn't
// recognise - as with Baozimh. The site also ships two
// different series templates, so the selectors below cover both.
type Jjmhw struct {
	*Grabber
	title     string
	titleOnce sync.Once
	titleErr  error
	// the series page is fetched once and shared between FetchTitle and
	// FetchChapters, which would otherwise each re-fetch it
	docOnce   sync.Once
	doc       *goquery.Document
	docErr    error
	bookOnce  sync.Once
	bookErr   error
	seriesURL string
}

func NewJjmhw(g *Grabber) *Jjmhw {
	return &Jjmhw{Grabber: g}
}

// JjmhwChapter represents a Jjmhw chapter
type JjmhwChapter struct {
	Chapter
	URL string
}

// jjmhwBookRe matches the series route ("/book/{id}").
var jjmhwBookRe = regexp.MustCompile(`^/book/\d+/?$`)

// jjmhwChapterRe matches the reader route ("/chapter/{id}").
var jjmhwChapterRe = regexp.MustCompile(`^/chapter/\d+/?$`)

// Test returns true for the 漫小肆 cluster. Matching the hostname exactly
// after stripping "www." keeps lookalikes like "jjmhw.cc.evil.io" out.
func (m *Jjmhw) Test() (bool, error) {
	u, err := url.Parse(m.URL)
	if err != nil {
		return false, err
	}
	switch strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") {
	case "jjmhw.cc":
		if !jjmhwBookRe.MatchString(u.Path) && !jjmhwChapterRe.MatchString(u.Path) {
			// the homepage and listings carry no book; accepting them would
			// only make FetchChapters fail later
			return false, nil
		}
		return true, nil
	}
	return false, nil
}

func (m *Jjmhw) LinkedID() string {
	u, err := url.Parse(m.pasted())
	if err != nil || !jjmhwChapterRe.MatchString(u.Path) {
		return ""
	}
	return chapterURLID(strings.TrimSuffix(u.Path, "/"))
}

// seriesURLFor returns the series page URL for the URL the user passed: a
// /book/{id} URL is used as-is, while a /chapter/{id} reader URL is resolved
// through the chapter page's breadcrumb back to its book, so a reader link
// pasted into the CLI still lists the right chapters.
func (m *Jjmhw) seriesURLFor() (string, error) {
	m.bookOnce.Do(func() {
		u, err := url.Parse(m.URL)
		if err != nil {
			m.bookErr = err
			return
		}
		base := u.Scheme + "://" + u.Host
		if jjmhwBookRe.MatchString(u.Path) {
			m.seriesURL = base + strings.TrimSuffix(u.Path, "/")
			return
		}
		if !jjmhwChapterRe.MatchString(u.Path) {
			m.bookErr = fmt.Errorf("jjmhw: %q is neither a /book/ nor a /chapter/ url", m.URL)
			return
		}

		body, err := http.Get(http.RequestParams{URL: m.URL})
		if err != nil {
			m.bookErr = err
			return
		}
		defer body.Close()

		doc, err := goquery.NewDocumentFromReader(body)
		if err != nil {
			m.bookErr = err
			return
		}
		href := doc.Find(`a[href^="/book/"]`).First().AttrOr("href", "")
		if !jjmhwBookRe.MatchString(href) {
			m.bookErr = errors.New("jjmhw: no book link on the chapter page (selector drift?)")
			return
		}
		m.seriesURL = base + href
	})
	return m.seriesURL, m.bookErr
}

// seriesDoc fetches and parses the series page once.
func (m *Jjmhw) seriesDoc() (*goquery.Document, error) {
	m.docOnce.Do(func() {
		seriesURL, err := m.seriesURLFor()
		if err != nil {
			m.docErr = err
			return
		}
		body, err := http.Get(http.RequestParams{URL: seriesURL})
		if err != nil {
			m.docErr = err
			return
		}
		defer body.Close()

		m.doc, m.docErr = goquery.NewDocumentFromReader(body)
	})
	return m.doc, m.docErr
}

// FetchTitle fetches and returns the manga title. Template A (older series)
// carries it in p.detail-main-info-title, template B (newer series) in the
// banner's h1; the combined selector matches whichever the page uses.
func (m *Jjmhw) FetchTitle() (string, error) {
	m.titleOnce.Do(func() {
		doc, err := m.seriesDoc()
		if err != nil {
			m.titleErr = err
			return
		}

		title := sanitizeTitle(doc.Find(".detail-main-info-title, h1").First().Text())
		if title == "" {
			// both templates also put the series name first in <title>, before
			// the keyword list ("朋友媽媽我天菜,韩漫朋友媽媽我天菜最终话,...")
			raw := doc.Find("title").First().Text()
			if i := strings.Index(raw, ","); i > 0 {
				title = sanitizeTitle(raw[:i])
			}
		}
		if title == "" {
			m.titleErr = errors.New("no series title found (selector drift?)")
			return
		}
		m.title = title
	})
	return m.title, m.titleErr
}

// FetchChapters returns the chapters of the manga. Both series templates
// render the list as `<ul id="detail-list-select">` rows containing an anchor
// to /chapter/{id}; rows are deduped by URL and the paths identify the listed releases.
func (m *Jjmhw) FetchChapters() (chapters Filterables, errs []error) {
	doc, err := m.seriesDoc()
	if err != nil {
		return nil, []error{err}
	}

	base, err := m.seriesURLFor()
	if err != nil {
		return nil, []error{err}
	}
	baseURL, err := url.Parse(base)
	if err != nil {
		return nil, []error{err}
	}

	seen := map[string]bool{}
	doc.Find(`ul#detail-list-select li a[href]`).Each(func(i int, s *goquery.Selection) {
		title := sanitizeTitle(s.Text())
		number, ok := baozimhChapterNumber(title)
		if !ok {
			// unnumbered rows (previews, notices) are not chapters
			return
		}

		href := strings.TrimSpace(s.AttrOr("href", ""))
		if !jjmhwChapterRe.MatchString(href) {
			return
		}
		chapterURL := jjmhwResolveURL(baseURL, href)
		if seen[chapterURL] {
			return
		}
		seen[chapterURL] = true

		chapters = append(chapters, &JjmhwChapter{
			Chapter: Chapter{
				Number:   number,
				Title:    title,
				Language: "zh",
				ID:       chapterURLID(chapterURL),
			},
			URL: chapterURL,
		})
	})

	return chapters, errs
}

// FetchChapter fetches a chapter and its pages. Every page is a
// `div.comiclist img.lazy[data-original]` row; the attribute holds an absolute
// CDN URL, but a relative one is resolved against the chapter URL.
func (m *Jjmhw) FetchChapter(f Filterable) (*Chapter, error) {
	mchap := f.(*JjmhwChapter)

	body, err := http.Get(http.RequestParams{URL: mchap.URL})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}

	chapterURL, err := url.Parse(mchap.URL)
	if err != nil {
		return nil, err
	}

	pages := []Page{}
	doc.Find(`div.comiclist img.lazy[data-original]`).Each(func(i int, s *goquery.Selection) {
		raw := strings.TrimSpace(s.AttrOr("data-original", ""))
		if raw == "" {
			return
		}
		pages = append(pages, Page{
			Number:    int64(len(pages) + 1),
			URL:       jjmhwResolveURL(chapterURL, raw),
			NoReferer: true,
		})
	})

	if len(pages) == 0 {
		// a numbered chapter that yields no pages is broken (selector drift,
		// or the CDN moved and the reader renders a placeholder instead)
		return nil, fmt.Errorf("chapter %q has no pages (selector drift or premium lock?)", f.GetTitle())
	}

	chapter := mchap.Chapter
	chapter.Pages = pages
	chapter.PagesCount = int64(len(pages))
	return &chapter, nil
}

// jjmhwResolveURL turns a chapter-link or page-image reference into an
// absolute URL: protocol-relative, root-relative and plain relative forms are
// all tolerated because the mirrors differ in how they render CDN links.
func jjmhwResolveURL(base *url.URL, raw string) string {
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if strings.HasPrefix(raw, "//") {
		return base.Scheme + ":" + raw
	}
	if strings.HasPrefix(raw, "/") {
		return base.Scheme + "://" + base.Host + raw
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return base.ResolveReference(ref).String()
}
