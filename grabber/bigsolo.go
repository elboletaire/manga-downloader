// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// Bigsolo is a grabber for bigsolo.org. The series page embeds its chapters as
// JSON; pages come from /data/reader, served from cdn.bigsolo.org. imgchest.com
// posts are the legacy source that some chapters still carry.
type Bigsolo struct {
	*Grabber
	series *bigsoloSeries
}

func NewBigsolo(g *Grabber) *Bigsolo {
	return &Bigsolo{Grabber: g}
}

// BigsoloChapter represents a Bigsolo chapter
type BigsoloChapter struct {
	Chapter
	// ImgchestID is the imgchest.com post id hosting this chapter's pages (legacy)
	ImgchestID string
	// Service is the chapter's source service, "bigsolo" or "imgchest"
	Service string
	// Key is the chapter's key in the series JSON, e.g. "18.5"
	Key string
}

// Test returns true if the URL is a bigsolo.org URL
func (b *Bigsolo) Test() (bool, error) {
	re := regexp.MustCompile(`bigsolo\.org`)
	return re.MatchString(b.URL), nil
}

// FetchTitle fetches and returns the manga title
func (b *Bigsolo) FetchTitle() (string, error) {
	series, err := b.fetchSeries()
	if err != nil {
		return "", err
	}

	return sanitizeTitle(series.Title), nil
}

// FetchChapters returns the chapters of the manga
func (b *Bigsolo) FetchChapters() (chapters Filterables, errs []error) {
	series, err := b.fetchSeries()
	if err != nil {
		return nil, []error{err}
	}

	for key, c := range series.Chapters {
		number, err := strconv.ParseFloat(key, 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("could not parse chapter number %q: %w", key, err))
			continue
		}
		bchap := &BigsoloChapter{
			Chapter: Chapter{
				Number: number,
				Title:  c.Title,
				Volume: int(c.Volume),
				Label:  Label{Style: LabelNumbered, Number: key, Lang: "fr"},
			},
			Key: key,
		}
		switch {
		// licensed chapters have no pages on the site, so they can't be read
		case bool(c.Licensed) || c.Source.Service == "":
			bchap.Locked = true
		case c.Source.Service == "imgchest" && c.Source.Id != "":
			bchap.ID = c.Source.Id
			bchap.ImgchestID = c.Source.Id
			bchap.Service = "imgchest"
		case c.Source.Service == "bigsolo" && c.Source.Id != "":
			bchap.ID = c.Source.Id
			bchap.Service = "bigsolo"
		default:
			errs = append(errs, fmt.Errorf("chapter %q has no supported source", key))
			continue
		}
		chapters = append(chapters, bchap)
	}

	return
}

// FetchChapter fetches a chapter and its pages. It's a pointer method so the
// series cached by fetchSeries is shared by every chapter.
func (b *Bigsolo) FetchChapter(f Filterable) (*Chapter, error) {
	bchap := f.(*BigsoloChapter)
	if bchap.Locked {
		return nil, fmt.Errorf("chapter %v is locked", bchap.GetNumber())
	}
	if bchap.Service == "bigsolo" {
		return b.fetchReaderChapter(bchap)
	}
	if bchap.Service != "imgchest" {
		return nil, fmt.Errorf("chapter %v has no supported source", bchap.GetNumber())
	}

	uri := fmt.Sprintf("https://imgchest.com/p/%s", bchap.ImgchestID)
	body, err := http.Get(http.RequestParams{URL: uri})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}

	raw, ok := doc.Find("#app").Attr("data-page")
	if !ok || raw == "" {
		return nil, fmt.Errorf("could not find imgchest post data in %s", uri)
	}

	page := &imgchestPostPage{}
	if err := json.Unmarshal([]byte(raw), page); err != nil {
		return nil, err
	}

	files := page.Props.Post.Files
	sort.Slice(files, func(i, j int) bool {
		return files[i].Position < files[j].Position
	})

	chapter := &Chapter{
		Title:      f.GetTitle(),
		Label:      labelOf(f),
		Number:     f.GetNumber(),
		PagesCount: int64(len(files)),
		Language:   "fr",
		ID:         bchap.ImgchestID,
		Volume:     bchap.Volume,
	}
	for i, file := range files {
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    file.Link,
		})
	}

	return chapter, nil
}

// fetchReaderChapter reads a chapter's pages from the site's /data/reader JSON
func (b *Bigsolo) fetchReaderChapter(bchap *BigsoloChapter) (*Chapter, error) {
	series, err := b.fetchSeries()
	if err != nil {
		return nil, err
	}
	slug := series.Slug
	if slug == "" {
		u, _ := url.Parse(b.URL)
		slug = bigsoloSlug(u.Path)
	}

	uri := b.BaseUrl() + "/data/reader/" + url.PathEscape(slug) + "/" + url.PathEscape(bchap.Key)
	body, err := http.GetText(http.RequestParams{URL: uri})
	if err != nil {
		return nil, err
	}

	reader := &bigsoloReader{}
	if err := json.Unmarshal([]byte(body), reader); err != nil {
		return nil, err
	}

	images := reader.Chapter.Images
	if len(images) == 0 {
		return nil, fmt.Errorf("no pages for chapter %v in %s", bchap.GetNumber(), uri)
	}
	sort.Slice(images, func(i, j int) bool {
		return images[i].Position < images[j].Position
	})

	chapter := &Chapter{
		Title:      bchap.GetTitle(),
		Label:      labelOf(bchap),
		Number:     bchap.GetNumber(),
		PagesCount: int64(len(images)),
		Language:   "fr",
		ID:         bchap.ID,
		Volume:     bchap.Volume,
	}
	for i, image := range images {
		pageURL := image.URL
		if pageURL == "" {
			pageURL = fmt.Sprintf("https://cdn.bigsolo.org/works/%s/chapters/%s/%s", reader.Work.Id, reader.Chapter.Id, image.Filename)
		}
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    pageURL,
		})
	}

	return chapter, nil
}

// fetchSeries fetches and caches the series info from the series page
func (b *Bigsolo) fetchSeries() (*bigsoloSeries, error) {
	if b.series != nil {
		return b.series, nil
	}

	seriesURL := bigsoloSeriesURL(b.URL)
	body, err := http.Get(http.RequestParams{URL: seriesURL})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}

	raw := doc.Find("#series-data-placeholder").Text()
	if raw == "" {
		return nil, fmt.Errorf("could not find series data in %s (is the URL a series page?)", seriesURL)
	}

	series := &bigsoloSeries{}
	if err := json.Unmarshal([]byte(raw), series); err != nil {
		return nil, err
	}

	b.series = series

	return series, nil
}

// bigsoloSeriesURL moves the old single-segment series links (bigsolo.org/{slug},
// now 404) and the chapter links (/manga/{slug}/{key}[/{page}]) to their
// /manga/{slug} page. Anything else is returned as it is.
func bigsoloSeriesURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || strings.TrimPrefix(u.Hostname(), "www.") != "bigsolo.org" {
		return raw
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	var slug string
	switch {
	case len(segs) == 1 && segs[0] != "" && segs[0] != "manga":
		slug = segs[0]
	case len(segs) >= 3 && segs[0] == "manga" && bigsoloKeyRe.MatchString(segs[2]):
		slug = segs[1]
	default:
		return raw
	}
	u.Path = "/manga/" + slug
	return u.String()
}

// bigsoloKeyRe matches a chapter key in a chapter link, such as "222" or "18.5"
var bigsoloKeyRe = regexp.MustCompile(`^\d+(\.\d+)?$`)

// bigsoloSlug is the series slug, the segment after /manga/ in a series path
func bigsoloSlug(p string) string {
	slug, _, _ := strings.Cut(strings.TrimPrefix(strings.Trim(p, "/"), "manga/"), "/")
	return slug
}

// bigsoloSeries is the series info embedded in the series page's
// `#series-data-placeholder` script tag
type bigsoloSeries struct {
	Title    string `json:"title"`
	Slug     string `json:"slug"`
	Chapters map[string]struct {
		Title    string     `json:"title"`
		Volume   jsonVolume `json:"volume"`
		Licensed jsonBool   `json:"licensed"`
		Source   struct {
			Service string `json:"service"`
			Id      string `json:"id"`
		} `json:"source"`
	} `json:"chapters"`
}

// bigsoloReader is the relevant subset of a chapter's JSON from /data/reader
type bigsoloReader struct {
	Work struct {
		Id string `json:"id"`
	} `json:"work"`
	Chapter struct {
		Id     string `json:"id"`
		Images []struct {
			Filename string  `json:"filename"`
			Position jsonInt `json:"position"`
			URL      string  `json:"url"`
		} `json:"images"`
	} `json:"chapter"`
}

// imgchestPostPage is the relevant subset of the Inertia.js `data-page` JSON
// blob embedded in an imgchest.com post page
type imgchestPostPage struct {
	Props struct {
		Post struct {
			Files []struct {
				Link     string `json:"link"`
				Position int    `json:"position"`
			} `json:"files"`
		} `json:"post"`
	} `json:"props"`
}
