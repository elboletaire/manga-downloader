// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/elboletaire/manga-downloader/http"
)

// magustoonApi is the API the site's Angular app reads its series and chapters from
var magustoonApi = "https://api.magustoon.org"

// magustoonStateRe matches the server-rendered state script that names the API,
// which every page of the app carries
var magustoonStateRe = regexp.MustCompile(`<script id="ng-state"[^>]*>[^<]*api\.magustoon\.org`)

// magustoonPathRe captures the slug of a series path, /series/{slug}, and the
// chapter slug of a chapter's path after it
var magustoonPathRe = regexp.MustCompile(`^/series/([^/?#]+)(?:/([^/?#]+))?/?$`)

// Magustoon is a grabber for magustoon.org, an Angular SSR app whose series and
// chapters come from its API, so the pages only identify the site
type Magustoon struct {
	*Grabber
	// slug is the series' slug, set by resolveSeriesURL
	slug string
	// listed holds the ID of every chapter FetchChapters listed
	listed map[string]bool
}

// NewMagustoon returns a Magustoon grabber, matched by the markup of its app
func NewMagustoon(g *Grabber) *Magustoon {
	return &Magustoon{Grabber: g}
}

// MagustoonChapter is a chapter of magustoon, named by its slug (chapter-128)
type MagustoonChapter struct {
	Chapter
}

// magustoonSeries is the API's /api/v1/series/{slug} answer
type magustoonSeries struct {
	Title string `json:"title"`
}

// magustoonChapters is one page of the API's /api/v2/series/{slug}/chapters answer
type magustoonChapters struct {
	Data       []magustoonRow `json:"data"`
	NextCursor string         `json:"nextCursor"`
	HasMore    bool           `json:"hasMore"`
}

type magustoonRow struct {
	Slug             string  `json:"slug"`
	Number           float64 `json:"number"`
	Title            string  `json:"title"`
	RequiresPurchase bool    `json:"requiresPurchase"`
}

// magustoonChapter is the API's /api/v1/series/{slug}/chapters/{chapter} answer
type magustoonChapter struct {
	Images []magustoonImage `json:"images"`
}

// magustoonImage is a page of a chapter, Order its place among the others
type magustoonImage struct {
	URL   string `json:"url"`
	Order int    `json:"order"`
}

// Test returns true when the page is a magustoon app page, by its markup
func (m *Magustoon) Test() (bool, error) {
	page, err := m.identifyPage(m.URL)
	if err != nil {
		return false, nil
	}
	return strings.Contains(page, `<app-root ng-version=`) && magustoonStateRe.MatchString(page), nil
}

// resolveSeriesURL reads the slug from a series or chapter URL, the only thing
// the API needs. It's a no-op once the slug is set.
func (m *Magustoon) resolveSeriesURL() error {
	if m.slug != "" {
		return nil
	}
	match := magustoonPathRe.FindStringSubmatch(m.pastedURL().Path)
	if match == nil {
		return errSeriesNotFound(m.URL)
	}
	m.slug = match[1]

	return nil
}

// LinkedID returns the chapter a chapter link names when the listing holds it,
// "" for a series link or a chapter the listing lacks
func (m *Magustoon) LinkedID() string {
	match := magustoonPathRe.FindStringSubmatch(m.pastedURL().Path)
	if match == nil || match[2] == "" || !m.listed[match[2]] {
		return ""
	}
	return match[2]
}

// getJSON fetches one route of the API and decodes its answer into v
func (m *Magustoon) getJSON(route string, v any) error {
	body, err := http.Get(http.RequestParams{URL: magustoonApi + route, Accept: "application/json"})
	if err != nil {
		return err
	}
	defer body.Close()

	return json.NewDecoder(body).Decode(v)
}

// FetchTitle returns the series title
func (m *Magustoon) FetchTitle() (string, error) {
	if err := m.resolveSeriesURL(); err != nil {
		return "", err
	}

	var series magustoonSeries
	if err := m.getJSON("/api/v1/series/"+url.PathEscape(m.slug), &series); err != nil {
		return "", err
	}

	return sanitizeTitle(series.Title), nil
}

// FetchChapters walks the chapter list's cursor pages until the API says it has no
// more. A repeated or empty cursor is an error, as the rest of the list would be missing.
func (m *Magustoon) FetchChapters() (chapters Filterables, errs []error) {
	if err := m.resolveSeriesURL(); err != nil {
		return nil, []error{err}
	}

	m.listed = map[string]bool{}
	walked := map[string]bool{}
	cursor := ""
	for {
		if walked[cursor] {
			return nil, []error{fmt.Errorf("the chapter list is incomplete: the API repeated the cursor %q", cursor)}
		}
		walked[cursor] = true

		route := "/api/v2/series/" + url.PathEscape(m.slug) + "/chapters"
		if cursor != "" {
			route += "?cursor=" + url.QueryEscape(cursor)
		}
		var page magustoonChapters
		if err := m.getJSON(route, &page); err != nil {
			return nil, []error{err}
		}

		for _, row := range page.Data {
			// locked rows are listed too, so the app can show and skip them
			chapter := &MagustoonChapter{Chapter{
				Number:   row.Number,
				Title:    sanitizeTitle(row.Title),
				ID:       row.Slug,
				Language: "en",
				Label:    Label{Style: LabelNumbered},
				Locked:   row.RequiresPurchase,
			}}
			m.listed[row.Slug] = true
			chapters = append(chapters, chapter)
		}

		if !page.HasMore {
			return chapters, nil
		}
		cursor = page.NextCursor
	}
}

// FetchChapter fetches the chapter's images from the API, in their order
func (m *Magustoon) FetchChapter(f Filterable) (*Chapter, error) {
	listed := f.(*MagustoonChapter)
	if err := m.resolveSeriesURL(); err != nil {
		return nil, err
	}

	var record magustoonChapter
	if err := m.getJSON("/api/v1/series/"+url.PathEscape(m.slug)+"/chapters/"+url.PathEscape(listed.ID), &record); err != nil {
		return nil, err
	}
	if len(record.Images) == 0 {
		return nil, fmt.Errorf("%s has no pages", ChapterLabel(f))
	}
	slices.SortStableFunc(record.Images, func(a, b magustoonImage) int {
		return cmp.Compare(a.Order, b.Order)
	})

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   listed.Number,
		Language: "en",
		ID:       listed.ID,
	}
	for i, image := range record.Images {
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    image.URL,
		})
	}
	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}
