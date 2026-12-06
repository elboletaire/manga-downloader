// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// manhwaWebAPI is the API host the site's single-page app reads. Every page of
// manhwaweb.com is the same empty shell, so the data never comes from the HTML
var manhwaWebAPI = "https://api.manhwaweb.com"

// ManhwaWeb is a grabber for manhwaweb.com (Spanish). The site is a Vite
// single-page app whose series page and reader are one empty shell each, so
// the listing and the pages are read from its JSON API, which needs no account.
type ManhwaWeb struct {
	*Grabber
	// id is the series id (/manhwa/{id}), set by resolveSeriesURL
	id string
	// record is the series as its API answered it, fetched once
	record *manhwaWebSeries
	// listed holds the ID of every release FetchChapters listed
	listed map[string]bool
}

// manhwaWebSeriesRe captures the id of a series URL, /manhwa/{id} or /manga/{id}
var manhwaWebSeriesRe = regexp.MustCompile(`^/(?:manhwa|manga)/([^/?#]+)/?$`)

// manhwaWebReaderRe captures the series id and the release token of a reader
// URL, /leer/{id}-{number}_{version}, which the site's router also serves
// under /leer_18/. The id may hold hyphens and digits of its own, so the
// greedy part takes them all
var manhwaWebReaderRe = regexp.MustCompile(`^/leer(?:_18)?/(.+)-([0-9]+(?:\.[0-9]+)?)_([0-9]+)/?$`)

// manhwaWebTitle is the shell's title, the only thing every page of the site says
const manhwaWebTitle = "ManhwaWeb - Manhwa Web"

func NewManhwaWeb(g *Grabber) *ManhwaWeb {
	return &ManhwaWeb{Grabber: g}
}

// ManhwaWebChapter represents a ManhwaWeb release: one link of a number's versions
type ManhwaWebChapter struct {
	Chapter
}

// manhwaWebSeries is the API's /manhwa/see/{id} answer. Each number lists its
// versions, and each version is one release, with the groups that made it
type manhwaWebSeries struct {
	// ID is the series' own id, and RealID the one the site reads its releases
	// by: the listing's links are written with ID, the chapter API answers
	// only RealID (the same as ID on most series)
	ID       string             `json:"_id"`
	RealID   string             `json:"real_id"`
	Title    string             `json:"the_real_name"`
	Chapters []manhwaWebListing `json:"chapters"`
}

// releaseToken returns the token the chapter API reads a release link by: the
// link's last segment, with the series' ID prefix swapped for its RealID, as
// the site does before using one of its links
func (s *manhwaWebSeries) releaseToken(link string) string {
	token := manhwaWebToken(link)
	if s.RealID != "" && s.ID != "" && strings.HasPrefix(token, s.ID) {
		return s.RealID + token[len(s.ID):]
	}
	return token
}

type manhwaWebListing struct {
	Number   float64            `json:"chapter"`
	Link     string             `json:"link"`
	Versions []manhwaWebVersion `json:"versions"`
}

type manhwaWebVersion struct {
	Link  string           `json:"link"`
	Joint []manhwaWebGroup `json:"joint"`
}

type manhwaWebGroup struct {
	Name string `json:"name"`
}

// manhwaWebReader is the API's /chapters/see_new/{token} answer
type manhwaWebReader struct {
	Images []string `json:"img"`
}

// Test returns true when the page is the site's shell, by its markup. The page
// is shared with the other markup testers.
func (m *ManhwaWeb) Test() (bool, error) {
	body, err := m.identifyPage(m.URL)
	if err != nil {
		return false, nil
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return false, nil
	}
	return doc.Find("title").Text() == manhwaWebTitle && doc.Find("#root").Length() == 1, nil
}

// resolveSeriesURL turns a reader URL into its series id, read from the URL
// alone, so a reader link costs the same one API call as a series link
func (m *ManhwaWeb) resolveSeriesURL() error {
	if m.id != "" {
		return nil
	}
	path := m.pastedURL().Path
	if match := manhwaWebSeriesRe.FindStringSubmatch(path); match != nil {
		m.id = match[1]
		return nil
	}
	if match := manhwaWebReaderRe.FindStringSubmatch(path); match != nil {
		m.id = match[1]
		return nil
	}

	return errSeriesNotFound(m.URL)
}

// manhwaWebToken returns the release token of a link's path, its last segment:
// the name the API reads a release by
func manhwaWebToken(link string) string {
	return strings.Trim(path.Base(link), "/")
}

// LinkedID returns the release token of a reader link, "" for any other URL.
// A link the site shows carries the series' RealID and one from the listing its
// ID, so both are read; the token is given only when the listing holds it, so
// a link to a release the series lacks names nothing
func (m *ManhwaWeb) LinkedID() string {
	p := m.pastedURL().Path
	if !manhwaWebReaderRe.MatchString(p) || m.record == nil {
		return ""
	}
	token := manhwaWebToken(p)
	if m.listed[token] {
		return token
	}
	if token = m.record.releaseToken(p); m.listed[token] {
		return token
	}
	return ""
}

// series returns the series as its API answers it, fetching it once
func (m *ManhwaWeb) series() (*manhwaWebSeries, error) {
	if m.record != nil {
		return m.record, nil
	}
	if err := m.resolveSeriesURL(); err != nil {
		return nil, err
	}

	body, err := http.Get(http.RequestParams{
		URL:    manhwaWebAPI + "/manhwa/see/" + url.PathEscape(m.id),
		Accept: "application/json",
	})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	var record manhwaWebSeries
	if err := json.NewDecoder(body).Decode(&record); err != nil {
		return nil, err
	}
	m.record = &record

	return m.record, nil
}

// FetchTitle returns the series title
func (m *ManhwaWeb) FetchTitle() (string, error) {
	record, err := m.series()
	if err != nil {
		return "", err
	}

	return sanitizeTitle(record.Title), nil
}

// FetchChapters returns one release per version link, with its groups
func (m *ManhwaWeb) FetchChapters() (chapters Filterables, errs []error) {
	record, err := m.series()
	if err != nil {
		return nil, []error{err}
	}

	m.listed = map[string]bool{}
	for _, listing := range record.Chapters {
		// a number whose versions are empty is one release of its own
		versions := listing.Versions
		if len(versions) == 0 {
			versions = []manhwaWebVersion{{Link: listing.Link}}
		}
		for _, version := range versions {
			link, err := url.Parse(version.Link)
			if err != nil {
				continue
			}
			id := record.releaseToken(link.Path)
			if id == "" || id == "/" || id == "." {
				continue
			}

			chapter := &ManhwaWebChapter{Chapter{
				Number:   listing.Number,
				ID:       id,
				Language: "es",
				Label:    Label{Style: LabelNumbered},
			}}
			var groups []string
			for _, group := range version.Joint {
				if name := sanitizeTitle(group.Name); name != "" {
					groups = append(groups, name)
				}
			}
			chapter.SetGroups(groups...)

			m.listed[id] = true
			chapters = append(chapters, chapter)
		}
	}

	return chapters, nil
}

// FetchChapter fetches the release's page list from the API
func (m *ManhwaWeb) FetchChapter(f Filterable) (*Chapter, error) {
	listed := f.(*ManhwaWebChapter)

	body, err := http.Get(http.RequestParams{
		URL:    manhwaWebAPI + "/chapters/see_new/" + url.PathEscape(listed.ID),
		Accept: "application/json",
	})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	var reader manhwaWebReader
	if err := json.NewDecoder(body).Decode(&reader); err != nil {
		return nil, err
	}
	if len(reader.Images) == 0 {
		return nil, fmt.Errorf("%s has no pages on manhwaweb.com", ChapterLabel(f))
	}

	chapter := &Chapter{
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   listed.Number,
		Language: "es",
		ID:       listed.ID,
	}
	chapter.SetGroups(listed.GetGroups()...)
	for i, image := range reader.Images {
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    image,
		})
	}
	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}
