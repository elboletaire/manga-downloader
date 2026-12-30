// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/http"
)

// mangadotBase is the site's base URL, for its API and its images (a var so
// tests can point it at a local server)
var mangadotBase = "https://mangadot.net"

// mangadotRender renders a page in the browser, which harvests the Cloudflare
// clearance into the http session; a var so tests don't start a browser. The
// wait selector is the header's logo link: the challenge page lacks it, and it
// shows at any window width, unlike the series page's first /manga/ links.
var mangadotRender = func(pageURL string) error {
	_, err := browser.GetHTML(pageURL, `a[href="/"]`, 0)
	return err
}

// Cloudflare's check never passes headless
func init() {
	browser.RequireVisible("mangadot.net")
}

// mangadotSeriesRe matches series URLs like https://mangadot.net/manga/229
var mangadotSeriesRe = regexp.MustCompile(`(?i)^https?://[^/]+/manga/(\d+)`)

// mangadotChapterRe matches chapter and whole-volume URLs like
// https://mangadot.net/chapter/39688?source=user or /volume/1807006
var mangadotChapterRe = regexp.MustCompile(`(?i)^https?://[^/]+/(chapter|volume)/(\d+)`)

// Mangadot reads mangadot.net's JSON API: one call lists every release of a
// series, and another its pages. The API only needs a Referer, but the images
// need the browser's clearance (see FetchChapter).
type Mangadot struct {
	*Grabber
	title string
	// languages are the languages of every release the series lists, before
	// the --language filter
	languages []string

	// sessionMu guards the session fields below; generation counts the renders,
	// so calls that saw an older one share the newer render
	sessionMu  sync.Mutex
	generation int
	// err is kept once a render fails or a render doesn't clear a 403, and
	// returned to every later call instead of rendering again
	err error
}

// MangadotChapter is a release of a chapter. The site keeps two tables with
// overlapping ids, so the source tells which one UploadID belongs to.
type MangadotChapter struct {
	Chapter
	// Source is the release's table: "user" for group uploads, "scraper" for
	// the site's own chapters
	Source string
	// UploadID is the release's id within its source's table
	UploadID string
}

// mangadotListedChapter is a release as the chapter list API sends it
type mangadotListedChapter struct {
	ID            int64      `json:"id"`
	Number        float64    `json:"chapter_number"`
	Volume        jsonVolume `json:"volume_number"`
	Title         *string    `json:"chapter_title"`
	Language      string     `json:"language"`
	Source        string     `json:"source"`
	GroupName     *string    `json:"group_name"`
	ScanlatorName *string    `json:"scanlator_name"`
	Groups        []struct {
		Name string `json:"name"`
	} `json:"groups"`
}

// mangadotPages is the page list of a release. Image URLs are relative to the
// site.
type mangadotPages struct {
	Chapter struct {
		MangaID int64 `json:"manga_id"`
	} `json:"chapter"`
	Images []struct {
		URL string `json:"url"`
	} `json:"images"`
}

func NewMangadot(g *Grabber) *Mangadot {
	return &Mangadot{Grabber: g}
}

// LanguageOptions lists the languages the series has releases in. FetchChapters
// fills the list, so this is valid after it.
func (m *Mangadot) LanguageOptions() FilterOptions {
	return FilterOptions{
		Values: uniqueValues(m.languages),
		All:    true,
	}
}

// mangadotSource returns the table a chapter or volume link's release is in:
// "user" for a volume or a ?source=user chapter, "scraper" otherwise
func mangadotSource(u *url.URL, kind string) string {
	if strings.EqualFold(kind, "volume") || u.Query().Get("source") == "user" {
		return "user"
	}
	return "scraper"
}

// LinkedID returns the release a chapter link names, as the listing writes it
// ({source}:{id}), "" for any other URL. A volume link names nothing yet.
func (m *Mangadot) LinkedID() string {
	match := mangadotChapterRe.FindStringSubmatch(m.pasted())
	if match == nil || !strings.EqualFold(match[1], "chapter") {
		return ""
	}
	return mangadotSource(m.pastedURL(), match[1]) + ":" + match[2]
}

// Test returns true if the URL is a mangadot.net series, chapter or volume URL.
// It matches by domain: the images need a browser session, so no page is fetched to identify it.
func (m *Mangadot) Test() (bool, error) {
	if !hostMatchesDomain(m.URL, "mangadot.net") {
		return false, nil
	}
	return mangadotSeriesRe.MatchString(m.URL) || mangadotChapterRe.MatchString(m.URL), nil
}

// resolveSeriesURL turns a chapter or volume URL into its series URL, which the
// API names through the release's own pages
func (m *Mangadot) resolveSeriesURL() error {
	if mangadotSeriesRe.MatchString(m.URL) {
		return nil
	}

	match := mangadotChapterRe.FindStringSubmatch(m.URL)
	if match == nil {
		return errSeriesNotFound(m.URL)
	}

	u, err := url.Parse(m.URL)
	if err != nil {
		return errSeriesNotFound(m.URL)
	}
	pages, err := m.pages(mangadotSource(u, match[1]), match[2])
	if err != nil {
		return err
	}
	if pages.Chapter.MangaID == 0 {
		return errSeriesNotFound(m.URL)
	}

	m.URL = mangadotBase + "/manga/" + strconv.FormatInt(pages.Chapter.MangaID, 10)
	return nil
}

// seriesID returns the series id of the (resolved) series URL
func (m *Mangadot) seriesID() (string, error) {
	match := mangadotSeriesRe.FindStringSubmatch(m.URL)
	if match == nil {
		return "", errSeriesNotFound(m.URL)
	}
	return match[1], nil
}

// FetchTitle fetches and returns the manga title
func (m *Mangadot) FetchTitle() (string, error) {
	if m.title != "" {
		return m.title, nil
	}

	if err := m.resolveSeriesURL(); err != nil {
		return "", err
	}

	id, err := m.seriesID()
	if err != nil {
		return "", err
	}

	res := struct {
		Manga struct {
			Title string `json:"title"`
		} `json:"manga"`
	}{}
	if err := m.get(mangadotBase+"/api/manga/"+id, &res); err != nil {
		return "", err
	}
	if res.Manga.Title == "" {
		return "", errors.New("could not find the title in the API response")
	}
	m.title = sanitizeTitle(res.Manga.Title)

	return m.title, nil
}

// FetchChapters returns one chapter per release of the language filter
func (m *Mangadot) FetchChapters() (chapters Filterables, errs []error) {
	if err := m.resolveSeriesURL(); err != nil {
		errs = append(errs, err)
		return
	}

	id, err := m.seriesID()
	if err != nil {
		errs = append(errs, err)
		return
	}

	var rows []mangadotListedChapter
	if err := m.get(mangadotBase+"/api/manga/"+id+"/chapters/list", &rows); err != nil {
		errs = append(errs, err)
		return
	}

	for _, row := range rows {
		m.languages = append(m.languages, row.Language)
	}

	// the default is English, or every language when the series has none
	language := m.Settings.Language
	if language == "" {
		language = "en"
		if !slices.Contains(m.languages, language) {
			language = FilterAll
		}
	}

	for _, row := range rows {
		if language != FilterAll && row.Language != language {
			continue
		}
		listedID := strconv.FormatInt(row.ID, 10)
		listed := &MangadotChapter{
			Chapter: Chapter{
				Number:   row.Number,
				Title:    strings.TrimSpace(derefString(row.Title)),
				Language: row.Language,
				ID:       row.Source + ":" + listedID,
				Volume:   int(row.Volume),
				Label:    Label{Style: LabelNumbered},
			},
			Source:   row.Source,
			UploadID: listedID,
		}
		listed.SetGroups(mangadotGroups(row)...)
		chapters = append(chapters, listed)
	}

	return
}

// FetchChapter fetches a release and its pages. The site is rendered before the
// first chapter's pages are read, and the first image is probed afterwards, so
// a clearance that expired in a long run is renewed before the downloads.
func (m *Mangadot) FetchChapter(f Filterable) (*Chapter, error) {
	listed := f.(*MangadotChapter)

	if err := m.render(0); err != nil {
		return nil, err
	}
	pages, err := m.pages(listed.Source, listed.UploadID)
	if err != nil {
		return nil, err
	}
	if len(pages.Images) == 0 {
		return nil, fmt.Errorf("no pages found for chapter %s", listed.ID)
	}

	chapter := &Chapter{
		Title:      f.GetTitle(),
		Number:     f.GetNumber(),
		Language:   listed.Language,
		ID:         listed.ID,
		Volume:     listed.Volume,
		PagesCount: int64(len(pages.Images)),
		Label:      labelOf(f),
	}
	chapter.SetGroups(listed.GetGroups()...)
	for i, img := range pages.Images {
		imgURL := img.URL
		if strings.HasPrefix(imgURL, "/") {
			imgURL = mangadotBase + imgURL
		}
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    imgURL,
		})
	}

	// The downloader fetches this image again: the probe is what notices that a
	// long run's clearance expired.
	first := chapter.Pages[0].URL
	if err := m.retry(func() error { return mangadotProbe(first) }); err != nil {
		return nil, err
	}

	return chapter, nil
}

// pages reads the page list of a release: group uploads live in their own
// table, the site's chapters in the other one
func (m *Mangadot) pages(source, id string) (*mangadotPages, error) {
	endpoint := "chapters"
	if source == "user" {
		endpoint = "uploads"
	}

	pages := &mangadotPages{}
	if err := m.get(mangadotBase+"/api/"+endpoint+"/"+id+"/images", pages); err != nil {
		return nil, err
	}

	return pages, nil
}

// mangadotGroups returns the groups of a release: its groups list, else the
// group name, else the scanlator name it was uploaded under
func mangadotGroups(row mangadotListedChapter) []string {
	names := make([]string, 0, len(row.Groups))
	for _, g := range row.Groups {
		names = append(names, g.Name)
	}
	if len(names) > 0 {
		return names
	}

	for _, name := range []*string{row.GroupName, row.ScanlatorName} {
		if name != nil && strings.TrimSpace(*name) != "" {
			return []string{strings.TrimSpace(*name)}
		}
	}

	return nil
}

// get decodes the API's JSON at uri into v over plain HTTP
func (m *Mangadot) get(uri string, v any) error {
	return m.retry(func() error { return mangadotDecode(uri, v) })
}

// retry runs call, and when a 403 says the clearance expired, renders the
// session again and runs call once more
func (m *Mangadot) retry(call func() error) error {
	seen := m.current()
	err := call()
	if !mangadotForbidden(err) {
		return err
	}
	if err := m.render(seen); err != nil {
		return err
	}

	err = call()
	if mangadotForbidden(err) {
		return m.refuse(err)
	}
	return err
}

// current returns the generation a call starts from
func (m *Mangadot) current() int {
	m.sessionMu.Lock()
	defer m.sessionMu.Unlock()

	return m.generation
}

// render renders the site unless a render since seen already did, so calls
// that expire together render once. The first call (seen 0) renders the site.
func (m *Mangadot) render(seen int) error {
	m.sessionMu.Lock()
	defer m.sessionMu.Unlock()

	if m.err != nil || m.generation != seen {
		return m.err
	}
	err := mangadotRender(m.URL)
	if errors.Is(err, browser.ErrClosed) {
		// the browser was closed under this load (the app quitting or a new run), not a failed check
		return err
	}
	m.generation++
	m.err = err

	return m.err
}

// refuse keeps a 403 that a render didn't clear, so the chapters after it fail
// at once instead of rendering the site again for each
func (m *Mangadot) refuse(err error) error {
	m.sessionMu.Lock()
	defer m.sessionMu.Unlock()

	if m.err == nil {
		m.err = fmt.Errorf("mangadot.net still refuses plain HTTP after a browser render: %w", err)
	}

	return m.err
}

// mangadotForbidden reports whether err is the 403 an expired clearance answers
func mangadotForbidden(err error) bool {
	var status *http.StatusError
	return errors.As(err, &status) && status.Code == 403
}

// mangadotDecode GETs uri over plain HTTP and decodes its JSON into v. The API
// refuses a Referer without the trailing slash.
func mangadotDecode(uri string, v any) error {
	rbody, err := http.Get(http.RequestParams{URL: uri, Referer: mangadotBase + "/"})
	if err != nil {
		return err
	}
	defer rbody.Close()

	return json.NewDecoder(rbody).Decode(v)
}

// mangadotProbe GETs an image over plain HTTP, to tell whether the clearance
// still holds
func mangadotProbe(uri string) error {
	body, err := http.Get(http.RequestParams{URL: uri, Referer: mangadotBase + "/", Accept: http.ImageAccept})
	if err != nil {
		return err
	}

	return body.Close()
}

// derefString returns the string a pointer holds, "" for nil
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
