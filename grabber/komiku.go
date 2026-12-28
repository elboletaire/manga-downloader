// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// komikuEnvRe matches the platform's SvelteKit config and captures its series path.
// Only the "flat" chapter path (/{series}-{chapter}) is known, so no other matches.
var komikuEnvRe = regexp.MustCompile(`PUBLIC_COMIC_PATH:"([^"/]+)"[^}]*PUBLIC_CHAPTER_PATH:"flat"`)

// komikuComicRe captures the slug and the title (a JSON string) of the series in a
// series or reader page's payload
var komikuComicRe = regexp.MustCompile(`[{,]comic:\{id:\d+,slug:"([^"]+)",title:("(?:[^"\\]|\\.)*")`)

// Komiku is a grabber for komiku.to (Indonesian, former komiku.org), a SvelteKit
// site. The series page renders only its newest 60 chapters, so the listing comes
// from its API, and the reader renders every page.
type Komiku struct {
	*Grabber
	slug  string
	title string
}

// NewKomiku returns a Komiku grabber, matched by the platform's markup
func NewKomiku(g *Grabber) *Komiku {
	return &Komiku{Grabber: g}
}

// KomikuChapter is a chapter listed by the Komiku grabber
type KomikuChapter struct {
	Chapter
	URL string
}

// komikuChapterList is the API's answer to /api/comics/{slug}/chapters
type komikuChapterList struct {
	Chapters []struct {
		Number    float64 `json:"number"`
		Slug      string  `json:"slug"`
		IsPremium bool    `json:"is_premium"`
		PageCount int64   `json:"page_count"`
	} `json:"chapters"`
	Total int `json:"total"`
}

// Test returns true for a series or reader page of the platform, moving the URL to
// the series on the host that served it (komiku.org redirects to komiku.to)
func (k *Komiku) Test() (bool, error) {
	page, finalURL, err := k.identifyPageFinal(k.URL)
	if err != nil {
		return false, nil
	}
	env := komikuEnvRe.FindStringSubmatch(page)
	comic := komikuComicRe.FindStringSubmatch(page)
	if env == nil || comic == nil {
		return false, nil
	}
	final, err := url.Parse(finalURL)
	if err != nil {
		return false, nil
	}
	// other pages of the site list series too, so only these two name one
	isSeries := strings.TrimRight(final.Path, "/") == "/"+env[1]+"/"+comic[1]
	if !isSeries && !strings.Contains(page, `data-reader=`) {
		return false, nil
	}
	if err := json.Unmarshal([]byte(comic[2]), &k.title); err != nil {
		return false, nil
	}
	k.slug = comic[1]
	k.URL = final.Scheme + "://" + final.Host + "/" + env[1] + "/" + k.slug

	return true, nil
}

// LinkedID returns the reader path of a chapter link, "" for a series link
func (k *Komiku) LinkedID() string {
	return k.pathLinkedID(k.URL)
}

// FetchTitle returns the series title, read with the page that identified it
func (k *Komiku) FetchTitle() (string, error) {
	return sanitizeTitle(k.title), nil
}

// FetchChapters returns every chapter the API lists, the premium ones as Locked
func (k *Komiku) FetchChapters() (chapters Filterables, errs []error) {
	body, err := http.GetText(http.RequestParams{
		URL:     k.BaseUrl() + "/api/comics/" + url.PathEscape(k.slug) + "/chapters",
		Referer: k.URL,
		Accept:  "application/json",
	})
	if err != nil {
		return nil, []error{err}
	}
	var list komikuChapterList
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		return nil, []error{fmt.Errorf("komiku chapters %s: %w", k.URL, err)}
	}
	if len(list.Chapters) < list.Total {
		return nil, []error{fmt.Errorf("the chapter list is incomplete (%d of %d chapters)", len(list.Chapters), list.Total)}
	}

	for _, c := range list.Chapters {
		link := k.BaseUrl() + "/" + url.PathEscape(k.slug+"-"+c.Slug)
		chapters = append(chapters, &KomikuChapter{
			Chapter: Chapter{
				Number:     c.Number,
				Language:   "id",
				ID:         chapterURLID(link),
				Label:      Label{Style: LabelNumbered},
				PagesCount: c.PageCount,
				Locked:     c.IsPremium,
			},
			URL: link,
		})
	}

	return chapters, nil
}

// FetchChapter fetches a chapter's reader and returns its pages
func (k *Komiku) FetchChapter(f Filterable) (*Chapter, error) {
	listed := f.(*KomikuChapter)

	body, err := http.GetText(http.RequestParams{URL: listed.URL, Referer: k.URL})
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return nil, err
	}

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   f.GetNumber(),
		Language: listed.Language,
		ID:       listed.ID,
	}
	doc.Find("[data-reader] [data-page] img[src]").Each(func(i int, img *goquery.Selection) {
		// the reader asks the browser for no Referer either (referrerpolicy)
		chapter.Pages = append(chapter.Pages, Page{Number: int64(i + 1), URL: img.AttrOr("src", ""), NoReferer: true})
	})
	chapter.PagesCount = int64(len(chapter.Pages))

	if chapter.PagesCount == 0 {
		return nil, errors.New("no pages found")
	}
	// a reader that starts rendering only its first pages must not pass as whole
	if chapter.PagesCount < listed.PagesCount {
		return nil, fmt.Errorf("the reader shows %d of its %d pages", chapter.PagesCount, listed.PagesCount)
	}

	return chapter, nil
}
