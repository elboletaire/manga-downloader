// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/elboletaire/manga-downloader/http"
)

// komaVerseMovedHosts maps the hosts a KomaVerse site left to the one it moved
// to: the old host 301s every URL to the new homepage, dropping the path
var komaVerseMovedHosts = map[string]string{"kumapoi.info": "kumapoi.cc"}

// KomaVerse is a grabber for sites running the KomaVerse app, an Express API
// behind a Vite SPA. Every page is the same empty shell, so the listing and the
// pages are read from its JSON API.
type KomaVerse struct {
	*Grabber
	// slug is the series' slug, set by resolveSeriesURL
	slug string
	// record is the series as its API answered it, fetched once
	record *komaVerseSeries
	// listed holds the ID of every chapter FetchChapters listed
	listed map[string]bool
}

// komaVerseSeriesRe captures the slug of a series URL, /manga/{slug}
var komaVerseSeriesRe = regexp.MustCompile(`^/manga/([^/?#]+)/?$`)

// komaVerseReaderRe captures the slug and the chapter number of a reader URL,
// /read/{slug}/chapter-{number}; the number is the listing's chapter_number
var komaVerseReaderRe = regexp.MustCompile(`^/read/([^/?#]+)/chapter-([^/?#]+)/?$`)

// komaVerseNumberRe captures the leading number of a chapter_number, "141 End" → 141
var komaVerseNumberRe = regexp.MustCompile(`^\s*(\d+(?:\.\d+)?)`)

// NewKomaVerse returns a KomaVerse grabber, matched by the markup of its shell
func NewKomaVerse(g *Grabber) *KomaVerse {
	return &KomaVerse{Grabber: g}
}

// KomaVerseChapter is a chapter of a KomaVerse site, named by its chapter_number
type KomaVerseChapter struct {
	Chapter
}

// komaVerseSeries is the API's /api/series/{slug} answer
type komaVerseSeries struct {
	Series struct {
		Title string `json:"title"`
	} `json:"series"`
	Chapters []komaVerseRow `json:"chapters"`
}

type komaVerseRow struct {
	ChapterNumber string `json:"chapter_number"`
}

// komaVerseReader is the API's /api/read/{slug}/{chapter_number} answer
type komaVerseReader struct {
	Chapter struct {
		Images []string `json:"images"`
	} `json:"chapter"`
}

// komaVerseMoved returns rawURL on the host its site moved to, with the same
// path and query; a URL on any other host comes back unchanged
func komaVerseMoved(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	to, ok := komaVerseMovedHosts[host]
	if !ok {
		return rawURL
	}
	u.Host = to
	return u.String()
}

// Test returns true when the page is a KomaVerse shell, by its markup. A host the
// site moved from is rewritten first, so the markup is read where the site lives.
func (k *KomaVerse) Test() (bool, error) {
	k.URL = komaVerseMoved(k.URL)
	return pageHasMarkup(k.Grabber, k.URL, "komaverse_theme", `<div id="root">`), nil
}

// resolveSeriesURL reads the slug from a series or reader URL, the only thing
// the API needs. It's a no-op once the slug is set.
func (k *KomaVerse) resolveSeriesURL() error {
	if k.slug != "" {
		return nil
	}
	p := k.pastedURL().Path
	if match := komaVerseSeriesRe.FindStringSubmatch(p); match != nil {
		k.slug = match[1]
		return nil
	}
	if match := komaVerseReaderRe.FindStringSubmatch(p); match != nil {
		k.slug = match[1]
		return nil
	}

	return errSeriesNotFound(k.URL)
}

// LinkedID returns the chapter ID of a reader link whose chapter the listing
// holds, "" for any other URL or a chapter the listing lacks
func (k *KomaVerse) LinkedID() string {
	match := komaVerseReaderRe.FindStringSubmatch(k.pastedURL().Path)
	if match == nil {
		return ""
	}
	id := match[2]
	if !k.listed[id] {
		return ""
	}
	return id
}

// series returns the series as its API answers it, fetching it once
func (k *KomaVerse) series() (*komaVerseSeries, error) {
	if k.record != nil {
		return k.record, nil
	}
	if err := k.resolveSeriesURL(); err != nil {
		return nil, err
	}

	body, err := http.Get(http.RequestParams{
		URL:    k.BaseUrl() + "/api/series/" + url.PathEscape(k.slug),
		Accept: "application/json",
	})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	var record komaVerseSeries
	if err := json.NewDecoder(body).Decode(&record); err != nil {
		return nil, err
	}
	k.record = &record

	return k.record, nil
}

// FetchTitle returns the series title
func (k *KomaVerse) FetchTitle() (string, error) {
	record, err := k.series()
	if err != nil {
		return "", err
	}

	return sanitizeTitle(record.Series.Title), nil
}

// komaVerseNumber returns the leading number of a chapter_number, false when it has none
func komaVerseNumber(chapterNumber string) (float64, bool) {
	match := komaVerseNumberRe.FindStringSubmatch(chapterNumber)
	if match == nil {
		return 0, false
	}
	number, err := strconv.ParseFloat(match[1], 64)
	return number, err == nil
}

// FetchChapters returns one chapter per listed row, numbered by its leading number
// or unnumbered when it has none
func (k *KomaVerse) FetchChapters() (chapters Filterables, errs []error) {
	record, err := k.series()
	if err != nil {
		return nil, []error{err}
	}

	k.listed = map[string]bool{}
	for _, row := range record.Chapters {
		// a row with no number of its own is a special, kept as the site names it
		// (PlainHTML's KeepUnnumbered), numbered 0
		chapter := &KomaVerseChapter{Chapter{
			ID:       row.ChapterNumber,
			Language: "id", // the sites run in Indonesian (<html lang="id">)
			Label:    Label{Style: LabelNumbered},
		}}
		if number, ok := komaVerseNumber(row.ChapterNumber); ok {
			chapter.Number = number
		} else {
			chapter.Title = sanitizeTitle(row.ChapterNumber)
			chapter.Label = Label{Style: LabelUnnumbered}
		}
		k.listed[chapter.ID] = true
		chapters = append(chapters, chapter)
	}

	return chapters, nil
}

// FetchChapter fetches the chapter's page list from the API
func (k *KomaVerse) FetchChapter(f Filterable) (*Chapter, error) {
	listed := f.(*KomaVerseChapter)
	if err := k.resolveSeriesURL(); err != nil {
		return nil, err
	}

	body, err := http.Get(http.RequestParams{
		URL:    k.BaseUrl() + "/api/read/" + url.PathEscape(k.slug) + "/" + url.PathEscape(listed.ID),
		Accept: "application/json",
	})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	var reader komaVerseReader
	if err := json.NewDecoder(body).Decode(&reader); err != nil {
		return nil, err
	}
	if len(reader.Chapter.Images) == 0 {
		return nil, fmt.Errorf("%s has no pages", ChapterLabel(f))
	}

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   listed.Number,
		Language: "id",
		ID:       listed.ID,
	}
	for i, image := range reader.Chapter.Images {
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    image,
		})
	}
	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}
