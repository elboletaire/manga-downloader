// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/http"
)

// LectorXD is a grabber for lectorxd.com, an Astro site behind Cloudflare. Its
// full release list, every group's included, is in the ChapterList island's props
// (the DOM pages it 20 at a time). Readers are fetched over HTTP with the browser's clearance.
type LectorXD struct {
	*Grabber
	series   *lectorxdSeries
	chapters Filterables
}

// headless never passes its Cloudflare check, so skip the doomed probe
func init() {
	browser.RequireVisible("lectorxd.com")
}

// NewLectorXD returns a new LectorXD grabber
func NewLectorXD(g *Grabber) *LectorXD {
	return &LectorXD{Grabber: g}
}

// LectorXDChapter represents a lectorxd.com release of a chapter
type LectorXDChapter struct {
	Chapter
	URL string
}

// lectorxdComicTypes are the sections that hold comics; novela is refused
var lectorxdComicTypes = map[string]bool{
	"manga":     true,
	"manhwa":    true,
	"manhua":    true,
	"one_shot":  true,
	"doujinshi": true,
}

// lectorxdSeriesRe matches a series or reader URL and captures the series URL
var lectorxdSeriesRe = regexp.MustCompile(`(?i)^(https?://[^/]+/(?:manga|manhwa|manhua|one_shot|doujinshi)/[^/?#]+)`)

// lectorxdSeries is what the series page gives: the title and the releases
type lectorxdSeries struct {
	title    string
	mangaID  int64
	chapters []lectorxdListed
}

// lectorxdListed is one release in the ChapterList island's chapters
type lectorxdListed struct {
	ID      int64                `json:"id"`
	MangaID int64                `json:"mangaId"`
	GroupID *int64               `json:"groupId"`
	Chapter string               `json:"chapter"`
	Title   *string              `json:"title"`
	Volume  jsonVolume           `json:"volume"`
	Group   *lectorxdListedGroup `json:"group"`
}

// lectorxdListedGroup is the scanlation group of a release, null for the site's own uploads
type lectorxdListedGroup struct {
	Name string `json:"name"`
}

// lectorxdPayload is the ChapterList island's props, once unwrapped from Astro's encoding
type lectorxdPayload struct {
	Chapters   []lectorxdListed `json:"chapters"`
	MangaID    int64            `json:"mangaId"`
	MangaTitle string           `json:"mangaTitle"`
	MangaType  string           `json:"mangaType"`
}

// Test returns true if the URL is a comic series or reader URL of lectorxd.com.
// It only checks the URL (no fetch), since starting a browser is expensive.
func (l *LectorXD) Test() (bool, error) {
	if !hostMatchesDomain(l.URL, "lectorxd.com") {
		return false, nil
	}

	section := lectorxdSection(l.URL)
	if section == "novela" {
		return false, errNovel
	}

	return lectorxdComicTypes[section], nil
}

// lectorxdSection returns the first path segment of rawURL (its section), lower-cased
func lectorxdSection(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	section, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")

	return strings.ToLower(section)
}

// resolveSeriesURL rewrites a reader URL to the series URL. No-op for series URLs.
func (l *LectorXD) resolveSeriesURL() {
	if m := lectorxdSeriesRe.FindStringSubmatch(l.URL); m != nil {
		l.URL = m[1]
	}
}

// FetchTitle fetches and returns the manga title
func (l *LectorXD) FetchTitle() (string, error) {
	l.resolveSeriesURL()
	series, err := l.fetchSeries()
	if err != nil {
		return "", err
	}

	return series.title, nil
}

// FetchChapters returns the chapters of the manga, one per listed release
func (l *LectorXD) FetchChapters() (Filterables, []error) {
	l.resolveSeriesURL()
	series, err := l.fetchSeries()
	if err != nil {
		return nil, []error{err}
	}

	chapters := make(Filterables, 0, len(series.chapters))
	for _, c := range series.chapters {
		if c.MangaID != series.mangaID {
			continue
		}
		number, err := strconv.ParseFloat(c.Chapter, 64)
		if err != nil {
			continue
		}

		// the reader path uses the listing's own number, which the float would
		// change ("1.10" is "1.1")
		readerURL := l.URL + "/leer/" + c.Chapter
		var title string
		if c.Title != nil {
			title = strings.TrimSpace(ChapterTitlePrefix.ReplaceAllString(sanitizeTitle(*c.Title), ""))
		}
		chapter := &LectorXDChapter{
			Chapter: Chapter{
				Number:   number,
				Title:    title,
				Language: "es",
				Label:    Label{Style: LabelNumbered},
				ID:       strconv.FormatInt(c.ID, 10),
				Volume:   int(c.Volume),
			},
			URL: readerURL,
		}
		if c.GroupID != nil {
			chapter.URL += "?g=" + strconv.FormatInt(*c.GroupID, 10)
		}
		if c.Group != nil && c.Group.Name != "" {
			chapter.SetGroups(c.Group.Name)
		}
		chapters = append(chapters, chapter)
	}
	if len(chapters) == 0 {
		return nil, []error{errors.New("the site lists no chapters for this series")}
	}
	l.chapters = chapters

	return chapters, nil
}

// LinkedID returns the release a reader link names: the listed one at the same
// path with the same ?g= group, so /leer/18 is the site's own upload and
// /leer/18?g=112 the group's release
func (l *LectorXD) LinkedID() string {
	link := l.pasted()
	group := lectorxdGroup(link)
	return listedID(l.chapters, func(f Filterable) bool {
		c, ok := f.(*LectorXDChapter)
		return ok && samePath(link, c.URL) && lectorxdGroup(c.URL) == group
	})
}

// lectorxdGroup returns the ?g= group of a reader URL, "" when it has none
func lectorxdGroup(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}

	return u.Query().Get("g")
}

// FetchChapter fetches the reader page and returns the pages of that release
func (l *LectorXD) FetchChapter(f Filterable) (*Chapter, error) {
	lchap, ok := f.(*LectorXDChapter)
	if !ok {
		return nil, errors.New("invalid chapter type")
	}

	html, err := l.readerPage(lchap.URL)
	if err != nil {
		return nil, err
	}

	if err := lectorxdCheckRelease(html, lchap.ID); err != nil {
		return nil, err
	}

	urls, err := lectorxdPages(html)
	if err != nil {
		return nil, err
	}

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   f.GetNumber(),
		Language: "es",
		ID:       lchap.ID,
	}
	chapter.SetGroups(lchap.GetGroups()...)
	for _, u := range urls {
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(len(chapter.Pages) + 1),
			URL:    u,
		})
	}

	if len(chapter.Pages) == 0 {
		return nil, fmt.Errorf("no pages found for chapter %s", formatChapterNumber(f.GetNumber()))
	}

	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}

// readerPage returns the HTML of a reader page. Plain HTTP with the session
// the series page harvested is enough; a challenge means the clearance is
// missing or expired, so the reader is rendered in the browser instead.
func (l *LectorXD) readerPage(rawURL string) (string, error) {
	body, err := lectorxdGet(rawURL, l.URL)
	if err != nil && !lectorxdChallenged(err) {
		return "", err
	}
	if err == nil && !strings.Contains(body, "<title>Just a moment") {
		return body, nil
	}

	return browser.GetHTML(rawURL, "img.page-image", 0)
}

// lectorxdGet fetches a URL over plain HTTP and returns its body
func lectorxdGet(rawURL, referer string) (string, error) {
	body, err := http.Get(http.RequestParams{URL: rawURL, Referer: referer})
	if err != nil {
		return "", err
	}
	defer body.Close()

	data, err := io.ReadAll(body)

	return string(data), err
}

// lectorxdChallenged reports whether err is a response the Cloudflare clearance would fix
func lectorxdChallenged(err error) bool {
	var status *http.StatusError
	return errors.As(err, &status) && (status.Code == 403 || status.Code == 503)
}

// fetchSeries fetches (and caches) the series page, reading its title and releases.
// It waits on a release row inside the island: the island has no box to be visible.
func (l *LectorXD) fetchSeries() (*lectorxdSeries, error) {
	if l.series != nil {
		return l.series, nil
	}

	body, err := browser.GetHTML(l.URL, `astro-island[component-url*="ChapterList"] a[href*="/leer/"]`, 0)
	if err != nil {
		return nil, err
	}

	series, err := parseLectorXDSeries(body)
	if err != nil {
		return nil, err
	}
	l.series = series

	return series, nil
}

// parseLectorXDSeries reads the title and the releases out of a series page's
// ChapterList island, refusing a novel
func parseLectorXDSeries(html string) (*lectorxdSeries, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}

	island := doc.Find(`astro-island[component-url*="ChapterList"]`).First()
	if island.Length() == 0 {
		return nil, errors.New("could not find the chapter list")
	}

	var props any
	if err := json.Unmarshal([]byte(island.AttrOr("props", "")), &props); err != nil {
		return nil, err
	}
	data, err := json.Marshal(astroUnwrap(props))
	if err != nil {
		return nil, err
	}

	var payload lectorxdPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	if payload.MangaType == "novela" {
		return nil, errNovel
	}

	title := sanitizeTitle(payload.MangaTitle)
	if title == "" {
		title = sanitizeTitle(doc.Find("h1").First().Text())
	}

	return &lectorxdSeries{
		title:    title,
		mangaID:  payload.MangaID,
		chapters: payload.Chapters,
	}, nil
}

// lectorxdPages returns the image URLs of a reader page, in order. Images past
// the first few ship an SVG placeholder in src and the real URL in data-src.
func lectorxdPages(html string) ([]string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}

	var urls []string
	doc.Find("img.page-image").Each(func(_ int, img *goquery.Selection) {
		for _, attr := range []string{"data-src", "data-original-src", "src"} {
			u := strings.TrimSpace(img.AttrOr(attr, ""))
			if u != "" && !strings.HasPrefix(u, "data:") {
				urls = append(urls, u)
				return
			}
		}
	})

	return urls, nil
}

// lectorxdCheckRelease fails a reader page whose ReaderComments island names
// another release than the listed one, so a wrong release is never packed
func lectorxdCheckRelease(html, id string) error {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return err
	}

	island := doc.Find(`astro-island[component-url*="ReaderComments"]`).First()
	if island.Length() == 0 {
		return nil
	}

	var props any
	if err := json.Unmarshal([]byte(island.AttrOr("props", "")), &props); err != nil {
		return err
	}
	obj, _ := astroUnwrap(props).(map[string]any)
	chapterID, ok := obj["chapterId"].(float64)
	if !ok {
		return errors.New("could not read the release the reader shows")
	}
	if got := strconv.FormatFloat(chapterID, 'f', -1, 64); got != id {
		return fmt.Errorf("the reader shows release %s, not %s", got, id)
	}

	return nil
}
