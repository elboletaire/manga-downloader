// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/http"
)

// MyReadingManga is a grabber for myreadingmanga.info, a WordPress site behind a
// Cloudflare check that only a visible browser passes. A post is a series: its
// gallery pages are read over plain HTTP with the browser's clearance.
type MyReadingManga struct {
	*Grabber
	series *myreadingmangaSeries
	// images holds the page images of each gallery the listing read, by URL
	images map[string][]string
}

// headless never passes its Cloudflare check, so skip the doomed probe
func init() {
	browser.RequireVisible("myreadingmanga.info")
}

// NewMyReadingManga returns a new MyReadingManga grabber
func NewMyReadingManga(g *Grabber) *MyReadingManga {
	return &MyReadingManga{Grabber: g}
}

// MyReadingMangaChapter is a chapter of a post: the gallery pages it spans, in order
type MyReadingMangaChapter struct {
	Chapter
	Galleries []string
}

// myreadingmangaSeries is what the post gives: its title and its gallery pages
type myreadingmangaSeries struct {
	title     string
	galleries []myreadingmangaGallery
}

// myreadingmangaGallery is one gallery page of a post, with the chapter marker
// it opens with ("Chapter 1.1", "Epilogue"), "" when it has none
type myreadingmangaGallery struct {
	url    string
	marker string
}

// myreadingmangaPostRe matches a post's URL, or one of its gallery pages, and
// captures the post's URL and its slug
var myreadingmangaPostRe = regexp.MustCompile(`(?i)^(https?://[^/]+/([^/?#]+))(?:/[0-9]+)?/?(?:[?#].*)?$`)

// myreadingmangaSections are the first segments of the site's own pages, not posts
var myreadingmangaSections = map[string]bool{
	"page": true, "tag": true, "category": true, "author": true, "search": true,
}

// myreadingmangaMarkerRe matches the chapter marker a gallery page opens with: its
// number is the first capture, and the words after a numbered chapter are not part of it
var myreadingmangaMarkerRe = regexp.MustCompile(`^Chapter ([0-9]+(?:\.[0-9]+)?)(?: \([^)]*\))?$|^(?:Prologue|Epilogue|Extra)$`)

// myreadingmangaUpdateRe matches the "(update c.8)" note a title carries once the post is updated
var myreadingmangaUpdateRe = regexp.MustCompile(`\s*\(update[^)]*\)`)

// myreadingmangaContent is what a post page holds and a challenge page never does
const myreadingmangaContent = `class="entry-content"`

// Test returns true if the URL is a myreadingmanga.info URL. It only checks the
// hostname (no fetch), since starting a browser is expensive.
func (m *MyReadingManga) Test() (bool, error) {
	return hostMatchesDomain(m.URL, "myreadingmanga.info"), nil
}

// resolveSeriesURL rewrites a gallery page to its post. A URL that isn't a post
// (the home page, a tag or a listing page) names no series.
func (m *MyReadingManga) resolveSeriesURL() error {
	match := myreadingmangaPostRe.FindStringSubmatch(m.URL)
	if match == nil || myreadingmangaSections[strings.ToLower(match[2])] {
		return errSeriesNotFound(m.URL)
	}
	m.URL = match[1] + "/"

	return nil
}

// LinkedID returns the chapter a gallery link names: the one its page belongs to,
// so /post/4/ names the chapter that /post/3/ opens when page 4 continues it. ""
// for the post's own URL, or before the listing has read the galleries.
func (m *MyReadingManga) LinkedID() string {
	link := m.pasted()
	if m.series == nil || samePath(link, m.URL) {
		return ""
	}

	id := ""
	for _, g := range m.series.galleries {
		if g.marker != "" || id == "" {
			id = chapterURLID(g.url)
		}
		if samePath(link, g.url) {
			return id
		}
	}

	return ""
}

// FetchTitle fetches and returns the post's title
func (m *MyReadingManga) FetchTitle() (string, error) {
	if err := m.resolveSeriesURL(); err != nil {
		return "", err
	}
	series, err := m.fetchSeries()
	if err != nil {
		return "", err
	}

	return series.title, nil
}

// FetchChapters returns the chapters of the post. A gallery page with a marker
// starts one, a page without one continues the chapter before it, and a post
// with no marker at all is a single unnumbered chapter.
func (m *MyReadingManga) FetchChapters() (Filterables, []error) {
	if err := m.resolveSeriesURL(); err != nil {
		return nil, []error{err}
	}
	series, err := m.fetchSeries()
	if err != nil {
		return nil, []error{err}
	}

	var chapters Filterables
	var current *MyReadingMangaChapter
	for _, g := range series.galleries {
		if g.marker != "" || current == nil {
			current = newMyReadingMangaChapter(g)
			chapters = append(chapters, current)
		}
		current.Galleries = append(current.Galleries, g.url)
	}

	return chapters, nil
}

// newMyReadingMangaChapter starts a chapter at a gallery page: a numbered marker
// gives its number, any other marker its title, and no marker an unnumbered chapter
func newMyReadingMangaChapter(g myreadingmangaGallery) *MyReadingMangaChapter {
	c := &MyReadingMangaChapter{
		Chapter: Chapter{
			ID:    chapterURLID(g.url),
			Label: Label{Style: LabelUnnumbered},
		},
	}
	if m := myreadingmangaMarkerRe.FindStringSubmatch(g.marker); m != nil && m[1] != "" {
		c.Number, _ = strconv.ParseFloat(m[1], 64)
		c.Label = Label{Style: LabelNumbered}
	} else if g.marker != "" {
		c.Title = g.marker
	}

	return c
}

// FetchChapter returns the page images of the chapter's gallery pages, in order
func (m *MyReadingManga) FetchChapter(f Filterable) (*Chapter, error) {
	galleries, err := m.chapterGalleries(f)
	if err != nil {
		return nil, err
	}

	var pages []Page
	for _, u := range galleries {
		images, err := m.galleryImages(u)
		if err != nil {
			return nil, err
		}
		for _, img := range images {
			pages = append(pages, Page{Number: int64(len(pages) + 1), URL: img})
		}
	}
	if len(pages) == 0 {
		return nil, errors.New("no pages found for this chapter, the post may need a login")
	}

	return &Chapter{
		Title:      f.GetTitle(),
		Number:     f.GetNumber(),
		Label:      labelOf(f),
		ID:         filterableID(f),
		Pages:      pages,
		PagesCount: int64(len(pages)),
	}, nil
}

// chapterGalleries returns the gallery pages of a chapter. A chapter from this
// grabber's listing carries them; a plain *Chapter, one given by its ID alone,
// gets them from the post's galleries, which the listing reads once.
func (m *MyReadingManga) chapterGalleries(f Filterable) ([]string, error) {
	if mchap, ok := f.(*MyReadingMangaChapter); ok {
		return mchap.Galleries, nil
	}

	series, err := m.fetchSeries()
	if err != nil {
		return nil, err
	}
	var galleries []string
	opener := ""
	for _, g := range series.galleries {
		if g.marker != "" || opener == "" {
			if len(galleries) > 0 {
				break // the next chapter starts here
			}
			opener = chapterURLID(g.url)
		}
		if opener == filterableID(f) {
			galleries = append(galleries, g.url)
		}
	}
	if len(galleries) == 0 {
		return nil, errors.New("this chapter is not in the post's listing")
	}

	return galleries, nil
}

// galleryImages returns the page images of a gallery, from what the listing read
// or else by reading the page again
func (m *MyReadingManga) galleryImages(u string) ([]string, error) {
	if images, ok := m.images[u]; ok {
		return images, nil
	}
	body, err := m.page(u)
	if err != nil {
		return nil, err
	}
	_, images, err := myreadingmangaReadGallery(body)

	return images, err
}

// fetchSeries reads the post's title and every gallery page, once: only the
// markers on the pages tell the chapters apart
func (m *MyReadingManga) fetchSeries() (*myreadingmangaSeries, error) {
	if m.series != nil {
		return m.series, nil
	}

	first, err := m.page(m.URL)
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(first))
	if err != nil {
		return nil, err
	}

	series := &myreadingmangaSeries{
		title: myreadingmangaTitle(doc.Find("h1.entry-title").First().Text()),
	}
	m.images = make(map[string][]string)
	total := 0
	last := myreadingmangaLastPage(doc)
	for n := 1; n <= last; n++ {
		u := m.URL
		body := first
		if n > 1 {
			u = m.URL + strconv.Itoa(n) + "/"
			if body, err = m.page(u); err != nil {
				return nil, err
			}
		}
		marker, images, err := myreadingmangaReadGallery(body)
		if err != nil {
			return nil, err
		}
		m.images[u] = images
		total += len(images)
		series.galleries = append(series.galleries, myreadingmangaGallery{url: u, marker: marker})
	}
	if total == 0 {
		return nil, errors.New("the post has no pages (a video, or a post behind a login)")
	}
	m.series = series

	return series, nil
}

// myreadingmangaLastPage returns the highest gallery page the post's pagination names
func myreadingmangaLastPage(doc *goquery.Document) int {
	last := 1
	doc.Find(".entry-pagination a.page-numbers").Each(func(_ int, a *goquery.Selection) {
		if n, err := strconv.Atoi(strings.TrimSpace(a.Text())); err == nil && n > last {
			last = n
		}
	})

	return last
}

// myreadingmangaReadGallery returns the chapter marker and the page images of a
// gallery page. The first paragraph that is a marker wins: others are taglines.
func myreadingmangaReadGallery(body string) (marker string, images []string, err error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return "", nil, err
	}

	doc.Find(".entry-content p").EachWithBreak(func(_ int, p *goquery.Selection) bool {
		if myreadingmangaMarkerRe.MatchString(strings.TrimSpace(p.Text())) {
			marker = strings.TrimSpace(p.Text())
			return false
		}
		return true
	})

	doc.Find(".entry-content img.img-myreadingmanga").Each(func(_ int, img *goquery.Selection) {
		if src := strings.TrimSpace(img.AttrOr("src", "")); src != "" {
			images = append(images, src)
		}
	})

	return marker, images, nil
}

// page returns the HTML of a post page. Plain HTTP with the browser's clearance
// is enough; a 403 or 503, or a challenge page served with a 200, means the
// clearance is missing or has expired, so the page is rendered in the browser.
func (m *MyReadingManga) page(rawURL string) (string, error) {
	body, err := http.GetText(http.RequestParams{URL: rawURL, Referer: m.URL})
	var status *http.StatusError
	if err != nil && !(errors.As(err, &status) && (status.Code == 403 || status.Code == 503)) {
		return "", err
	}
	if err == nil && !myreadingmangaChallenged(body) {
		return body, nil
	}

	return browser.GetHTML(rawURL, ".entry-content", 0)
}

// myreadingmangaChallenged reports whether a plain response is a challenge page
// rather than the post: a post page always holds its content
func myreadingmangaChallenged(body string) bool {
	return !strings.Contains(body, myreadingmangaContent)
}

// myreadingmangaTitle returns a post's title without its "(update c.8)" note, which
// changes with each update, wherever the title puts it
func myreadingmangaTitle(raw string) string {
	return sanitizeTitle(myreadingmangaUpdateRe.ReplaceAllString(raw, " "))
}

// filterableID returns the Chapter.ID of a chapter, "" for one that has none
func filterableID(f Filterable) string {
	if r, ok := f.(interface{ GetID() string }); ok {
		return r.GetID()
	}

	return ""
}
