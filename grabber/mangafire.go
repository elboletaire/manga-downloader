// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const mangafireBase = "https://mangafire.to"

// mangafireMaxListPages caps how many pages of a title's chapters or volumes
// are walked, which bounds a runaway loop if has_more ever stays true
const mangafireMaxListPages = 100

// Mangafire is a grabber for mangafire.to. Its /api/v2 signs every call with a
// vrf made from keys the series page's script holds, so the browser only
// harvests those keys (see mangafireAPI); every call after that is plain HTTP.
type Mangafire struct {
	*Grabber
	// api makes the signed calls, made on first use (see client)
	api *mangafireAPI
	// cached by load() after the first call
	loaded    bool
	loadErr   error
	title     string
	chapters  Filterables
	languages FilterOptions // the title's languages, and the one listed by default as Current
	// linkReader and linkID are what a reader or volume link named (see resolveSeriesURL)
	linkReader, linkID string
}

func NewMangafire(g *Grabber) *Mangafire {
	return &Mangafire{Grabber: g}
}

// MangafireChapter represents a Mangafire chapter
type MangafireChapter struct {
	Chapter
	// Id is the API id of the chapter, or of the volume
	Id string
	// reader is the reader the release opens in, mangafireChapter when empty
	reader string
}

// The site serves a title chapter by chapter and, for some titles, as whole
// volumes too. A volume is a release of its own, not a group of the chapters:
// it has its own id and its own pages call.
const (
	mangafireChapter = "chapter"
	mangafireVolume  = "volume"
)

// pagesPath is the call the release's pages come from: /api/v2/chapters/{id}
// or /api/v2/volumes/{id}
func (c *MangafireChapter) pagesPath() string {
	reader := c.reader
	if reader == "" {
		reader = mangafireChapter
	}
	return "/api/v2/" + reader + "s/" + c.Id
}

// mangafireReaderRe matches reader URLs: /title/{slug}/chapter/{id}, the legacy
// /manga/{slug}/chapter/{id}, and a volume's /title/{slug}/volume/{id}. The
// capturing groups are the series URL prefix, the reader and the id.
var mangafireReaderRe = regexp.MustCompile(`(?i)^(https?://(?:www\.)?mangafire\.to/(?:title|manga)/[^/?#]+)/(chapter|volume)/([a-z0-9]*)`)

// parseMangafireLink splits a reader or volume link into its series URL, its
// reader and its id, both lowercased. ok is false for any other URL.
func parseMangafireLink(raw string) (series, reader, id string, ok bool) {
	match := mangafireReaderRe.FindStringSubmatch(raw)
	if match == nil {
		return "", "", "", false
	}
	return match[1], strings.ToLower(match[2]), strings.ToLower(match[3]), true
}

// resolveSeriesURL rewrites m.URL to the series URL when it is a reader URL,
// keeping what the link named. Series URLs are unchanged, so it's idempotent.
func (m *Mangafire) resolveSeriesURL() {
	series, reader, id, ok := parseMangafireLink(m.URL)
	if !ok {
		return
	}
	m.URL = series
	m.linkReader = reader
	m.linkID = id
}

// LinkedID returns the Chapter.ID of the volume or chapter the pasted reader
// link names, "" for a series URL or a reader link without an id
func (m *Mangafire) LinkedID() string {
	_, reader, id, ok := parseMangafireLink(m.pasted())
	if !ok || id == "" {
		return ""
	}
	if reader == mangafireVolume {
		return mangafireVolumeID(id)
	}
	return id
}

// mangafireVolumeID is a volume's Chapter.ID: chapters have ids of their own,
// so it says what it is
func mangafireVolumeID(id string) string {
	return mangafireVolume + "-" + id
}

// Test returns true if the URL is a mangafire.to series URL
func (m *Mangafire) Test() (bool, error) {
	re := regexp.MustCompile(`mangafire\.to/(title|manga)/`)
	return re.MatchString(m.URL), nil
}

// FetchTitle returns the manga title
func (m *Mangafire) FetchTitle() (string, error) {
	if err := m.load(); err != nil {
		return "", err
	}
	return m.title, nil
}

// LanguageOptions returns the languages the title offers, as load read them
func (m *Mangafire) LanguageOptions() FilterOptions {
	return m.languages
}

// FetchChapters returns the chapters of the manga
func (m *Mangafire) FetchChapters() (Filterables, []error) {
	if err := m.load(); err != nil {
		return nil, []error{err}
	}
	return m.chapters, nil
}

// FetchChapter fetches a chapter's pages from the call its release names
func (m *Mangafire) FetchChapter(f Filterable) (*Chapter, error) {
	mchap := f.(*MangafireChapter)

	var feed struct {
		Data struct {
			Pages struct {
				Items []mangafirePage `json:"items"`
			} `json:"pages"`
		} `json:"data"`
	}
	if err := m.client().get(mchap.pagesPath(), &feed); err != nil {
		return nil, err
	}
	pages := feed.Data.Pages.Items
	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages found for chapter %s", ChapterLabel(f))
	}

	chapter := &Chapter{
		Title:      f.GetTitle(),
		Label:      labelOf(f),
		Number:     f.GetNumber(),
		Language:   mchap.Language,
		ID:         mchap.ID,
		Volume:     mchap.Volume,
		PagesCount: int64(len(pages)),
	}
	chapter.SetGroups(mchap.GetGroups()...)
	for i, p := range pages {
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    p.Url,
		})
	}

	return chapter, nil
}

// client returns the API client, made on first use. Its keys are harvested from
// the series page, or from the title's page when the URL is not one.
func (m *Mangafire) client() *mangafireAPI {
	if m.api == nil {
		page := m.URL
		if !strings.Contains(m.URL, "/title/") {
			hid, _ := m.hid()
			page = mangafireBase + "/title/" + hid
		}
		m.api = &mangafireAPI{base: mangafireBase, page: page}
	}
	return m.api
}

// load reads the title, its languages and its chapters (or volumes) once, and
// caches the result: FetchTitle and FetchChapters both go through it
func (m *Mangafire) load() error {
	if m.loaded {
		return m.loadErr
	}
	m.loaded = true
	m.loadErr = m.read()
	return m.loadErr
}

// read makes the calls load caches
func (m *Mangafire) read() error {
	m.resolveSeriesURL()
	hid, err := m.hid()
	if err != nil {
		return err
	}
	api := m.client()

	var title struct {
		Data struct {
			Title     string   `json:"title"`
			Languages []string `json:"languages"`
		} `json:"data"`
	}
	if err := api.get("/api/v2/titles/"+hid, &title); err != nil {
		return fmt.Errorf("error fetching %s: %w", m.URL, err)
	}
	m.title = title.Data.Title
	m.languages = FilterOptions{Values: title.Data.Languages, All: true}

	want := mangafireLanguage(m.Settings.Language)
	if want != "" && want != FilterAll && !slices.Contains(m.languages.Values, want) {
		return &UnavailableFilterError{Filter: "language", Value: m.Settings.Language, Available: m.languages.Values}
	}

	// the code is what the listing asks for: the requested language, else the
	// language of the release the link names, else the site's default
	code := want
	volume := m.linkReader == mangafireVolume && m.linkID != ""
	if volume {
		var v struct {
			Data struct {
				Language string `json:"language"`
			} `json:"data"`
		}
		if err := api.get("/api/v2/volumes/"+m.linkID, &v); err != nil {
			return fmt.Errorf("volume %s not found in %s (old numeric links no longer work): %w", m.linkID, m.URL, err)
		}
		if want == "" {
			code = v.Data.Language
		}
	} else if m.linkReader == mangafireChapter && m.linkID != "" && want == "" {
		// a chapter link's language is only a default, so a miss keeps the site's
		var c struct {
			Data struct {
				Language string `json:"language"`
			} `json:"data"`
		}
		if err := api.get("/api/v2/chapters/"+m.linkID, &c); err == nil {
			code = c.Data.Language
		}
	}

	kind := "chapters"
	if volume {
		kind = "volumes"
	}
	items, listed, err := m.list(hid, kind, code)
	if err != nil {
		return fmt.Errorf("error fetching %s: %w", m.URL, err)
	}
	if m.Settings.Language == "" {
		m.languages.Current = code
		if code == "" {
			m.languages.Current = listed
		}
	}

	for _, it := range items {
		if volume {
			m.chapters = append(m.chapters, &MangafireChapter{
				Chapter: Chapter{
					Number:   it.Number,
					Title:    it.Name,
					Language: it.Language,
					ID:       mangafireVolumeID(it.Id),
					Volume:   mangafireVolumeNumber(it.Number),
					Label:    Label{Style: LabelVolume},
				},
				Id:     it.Id,
				reader: mangafireVolume,
			})
			continue
		}
		c := &MangafireChapter{
			Chapter: Chapter{
				Number:   it.Number,
				Title:    it.Name,
				Language: it.Language,
				ID:       it.Id,
				Volume:   int(it.Volume),
				Label:    Label{Style: LabelNumbered},
			},
			Id: it.Id,
		}
		c.SetGroups(mangafireGroup(it.Type))
		m.chapters = append(m.chapters, c)
	}

	if len(items) == 0 {
		if volume {
			return fmt.Errorf("no volumes found for %s", m.URL)
		}
		if want != "" && want != FilterAll {
			return fmt.Errorf("no chapters found for %s in language %q", m.URL, m.Settings.Language)
		}
		return fmt.Errorf("no chapters found for %s", m.URL)
	}

	return nil
}

// list fetches every page of a title's chapters or volumes (kind) in code's
// language: the site's default when code is "", every language for "all". It
// also returns the language the first page reports, the default listing's.
func (m *Mangafire) list(hid, kind, code string) ([]mangafireItem, string, error) {
	var items []mangafireItem
	listed := ""
	for page := 1; page <= mangafireMaxListPages; page++ {
		var feed mangafireList
		if err := m.client().get(mangafireListPath(hid, kind, code, page), &feed); err != nil {
			return nil, "", err
		}
		if page == 1 {
			listed = feed.Meta.Language
		}
		items = append(items, feed.Data...)
		if !feed.Meta.HasMore || len(feed.Data) == 0 {
			break
		}
	}
	return items, listed, nil
}

// mangafireListPath is the call that lists one page of a title's chapters or
// volumes (kind), in code's language when it's set
func mangafireListPath(hid, kind, code string, page int) string {
	path := fmt.Sprintf("/api/v2/titles/%s/chapters?order=desc&page=%d&limit=200&with_total=1", hid, page)
	if kind == "volumes" {
		path = fmt.Sprintf("/api/v2/titles/%s/volumes?page=%d&limit=200", hid, page)
	}
	if code != "" {
		path += "&language=" + code
	}
	return path
}

// hid returns the title id from the URL, e.g. "dkw" for both the current
// https://mangafire.to/title/dkw-one-piece format and the legacy
// https://mangafire.to/manga/one-piecee.dkw one
func (m *Mangafire) hid() (string, error) {
	re := regexp.MustCompile(`/title/([^/-]+)-`)
	if matches := re.FindStringSubmatch(m.URL); len(matches) == 2 {
		return matches[1], nil
	}
	re = regexp.MustCompile(`/manga/[^/]+\.([^/.]+)`)
	if matches := re.FindStringSubmatch(m.URL); len(matches) == 2 {
		return matches[1], nil
	}
	return "", fmt.Errorf("could not find title id in url %s", m.URL)
}

// mangafireGroup returns the group a chapter item names for its upload type.
// The listing has no group of its own, so the two kinds of release are the
// groups --scanlator picks between.
func mangafireGroup(uploadType string) string {
	switch uploadType {
	case "official":
		return "Official"
	case "unofficial":
		return "Unofficial"
	}
	return ""
}

// mangafireItem is one chapter or volume of a listing
type mangafireItem struct {
	Id       string     `json:"id"`
	Number   float64    `json:"number"`
	Name     string     `json:"name"`
	Volume   jsonVolume `json:"volume"`
	Language string     `json:"language"`
	Type     string     `json:"type"` // "official" or "unofficial"; a volume has none
}

// mangafireList is one page of a listing
type mangafireList struct {
	Data []mangafireItem `json:"data"`
	Meta struct {
		HasMore  bool   `json:"has_more"`
		Language string `json:"language"`
	} `json:"meta"`
}

// mangafirePage is one entry of the reader's pages list
type mangafirePage struct {
	Url string `json:"url"`
}

// mangafireLangAliases maps what users type for --language to a site code:
// ISO-ish codes and the country-style ones (br, mx, jp) the other grabbers'
// help text hints at
var mangafireLangAliases = map[string]string{
	"br": "pt-br", "pt_br": "pt-br", "ptbr": "pt-br",
	"mx": "es-la", "es-mx": "es-la", "es_la": "es-la", "latam": "es-la",
	"jp": "ja",
}

// mangafireLanguage resolves the --language value to the site's code: "" stays
// "" (the site's default), and "all" stays "all"
func mangafireLanguage(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if a, ok := mangafireLangAliases[v]; ok {
		return a
	}
	return v
}

// mangafireVolumeNumber returns a volume's number as Chapter.Volume takes it:
// whole, 0 (unknown) for anything else
func mangafireVolumeNumber(number float64) int {
	if number < 1 || number != float64(int(number)) {
		return 0
	}
	return int(number)
}
