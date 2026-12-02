// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"

	"github.com/elboletaire/manga-downloader/http"
)

// mangalibApi is the JSON api host for mangalib.me. The site itself
// (mangalib.me) is a Vue/Nuxt SPA sitting behind a passive DDoS-Guard (it
// just sets cookies, it doesn't challenge plain GETs), but both the chapters
// list and the chapter pages are served anonymously by this separate api
// host, no cloudflare/browser needed. A var so tests can point it at a server.
var mangalibApi = "https://api2.mangalib.me/api"

// mangalibImageServer is the CDN base url for page images (mangalib.me is
// site id 1 on the api's /constants?fields[]=imageServers endpoint, whose
// "main"/"secondary" entries both currently point here). Images must be
// requested with a Referer but *without* an Origin header, or the CDN 403s -
// see http.RequestParams.Origin, which mangalib deliberately never sets.
const mangalibImageServer = "https://img2.imglib.info"

// mangalibReaderRe matches the path of a chapter's reader URL, /{slug}/read/v{vol}/c{num}
var mangalibReaderRe = regexp.MustCompile(`/([^/?#]+)/read/v[^/?#]+/c[^/?#]+`)

// mangalibReaderTokensRe captures the volume and number tokens a reader URL holds, verbatim
var mangalibReaderTokensRe = regexp.MustCompile(`/read/v([^/?#]+)/c([^/?#]+)`)

// Mangalib is a grabber for mangalib.me
type Mangalib struct {
	*Grabber
	title string
	// chapters is the listing FetchChapters returned, which LinkedID names a release from
	chapters Filterables
}

func NewMangalib(g *Grabber) *Mangalib {
	return &Mangalib{Grabber: g}
}

// MangalibChapter represents a Mangalib Chapter
type MangalibChapter struct {
	Chapter
	// VolumeRaw and Num are the raw "volume"/"number" fields as returned by the
	// chapters list api, needed verbatim to requery the single chapter (the
	// parsed Number float64 isn't precise/safe enough to rebuild them, e.g.
	// leading zeros or non-numeric suffixes some series use for extras).
	VolumeRaw string
	Num       string
	// BranchID is the translation branch this release's pages come from (0 when none
	// is listed). Without it the api returns the oldest branch.
	BranchID int
}

// Test returns true if the URL is a mangalib.me URL
func (m *Mangalib) Test() (bool, error) {
	re := regexp.MustCompile(`mangalib\.me`)
	return re.MatchString(m.URL), nil
}

// FetchTitle fetches and returns the manga title
func (m *Mangalib) FetchTitle() (string, error) {
	if m.title != "" {
		return m.title, nil
	}

	slug, err := m.seriesSlug()
	if err != nil {
		return "", err
	}

	body, err := http.GetText(http.RequestParams{
		URL:     mangalibApi + "/manga/" + slug,
		Referer: m.BaseUrl(),
	})
	if err != nil {
		return "", err
	}

	feed := struct {
		Data struct {
			Name    string `json:"name"`
			RusName string `json:"rus_name"`
		} `json:"data"`
	}{}
	if err = json.Unmarshal([]byte(body), &feed); err != nil {
		return "", err
	}

	title := feed.Data.RusName
	if title == "" {
		title = feed.Data.Name
	}
	m.title = sanitizeTitle(title)

	return m.title, nil
}

// FetchChapters returns the chapters of the manga
func (m *Mangalib) FetchChapters() (chapters Filterables, errs []error) {
	slug, err := m.seriesSlug()
	if err != nil {
		return nil, []error{err}
	}

	body, err := http.GetText(http.RequestParams{
		URL:     mangalibApi + "/manga/" + slug + "/chapters",
		Referer: m.BaseUrl(),
	})
	if err != nil {
		return nil, []error{err}
	}

	feed := mangalibChaptersFeed{}
	if err = json.Unmarshal([]byte(body), &feed); err != nil {
		return nil, []error{err}
	}

	for _, c := range feed.Data {
		num, err := strconv.ParseFloat(c.Number, 64)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		// one chapter per translation branch, a branch being one group's release
		branches := c.Branches
		if len(branches) == 0 {
			branches = append(branches, mangalibBranch{})
		}
		for _, b := range branches {
			chapter := &MangalibChapter{
				Chapter: Chapter{
					Number:   num,
					Title:    c.Name,
					Language: "ru",
					Volume:   parseVolume(c.Volume),
				},
				VolumeRaw: c.Volume,
				Num:       c.Number,
			}
			chapter.SetGroups(mangalibGroups(b.Teams)...)
			if b.ID != 0 {
				chapter.ID = strconv.Itoa(b.ID)
			}
			if b.BranchID != nil {
				chapter.BranchID = *b.BranchID
			}
			chapters = append(chapters, chapter)
		}
	}

	m.chapters = chapters
	return chapters, errs
}

// FetchChapter fetches a chapter and its pages
func (m Mangalib) FetchChapter(f Filterable) (*Chapter, error) {
	mchap := f.(*MangalibChapter)
	slug, err := m.seriesSlug()
	if err != nil {
		return nil, err
	}

	// A chapter with several translation branches needs its branch_id: without
	// it the api answers with the oldest branch, not the first one listed.
	params := url.Values{}
	params.Add("number", mchap.Num)
	params.Add("volume", mchap.VolumeRaw)
	if mchap.BranchID != 0 {
		params.Add("branch_id", strconv.Itoa(mchap.BranchID))
	}

	body, err := http.GetText(http.RequestParams{
		URL:     fmt.Sprintf("%s/manga/%s/chapter?%s", mangalibApi, slug, params.Encode()),
		Referer: m.BaseUrl(),
	})
	if err != nil {
		return nil, err
	}

	feed := struct {
		Data struct {
			Pages []struct {
				Url string `json:"url"`
			} `json:"pages"`
		} `json:"data"`
	}{}
	if err = json.Unmarshal([]byte(body), &feed); err != nil {
		return nil, err
	}

	chapter := &Chapter{
		Title:      f.GetTitle(),
		Number:     f.GetNumber(),
		Language:   "ru",
		ID:         mchap.ID,
		PagesCount: int64(len(feed.Data.Pages)),
	}
	chapter.SetGroups(mchap.GetGroups()...)
	for i, p := range feed.Data.Pages {
		// p.Url is a server-relative path starting with "//" (e.g.
		// "//manga/one-piece/chapters/123/abc.jpg"); it is *not* a
		// protocol-relative URL (there's no host after the "//"), it's just
		// concatenated directly onto the image server's base url.
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    mangalibImageServer + p.Url,
		})
	}

	return chapter, nil
}

// seriesSlug returns the manga slug of a series URL (/manga/{slug}) or a reader
// URL ([/ru]/{slug}/read/v{vol}/c{num}). The "{id}--{slug}" and bare slug forms
// both work against the api as-is, so it's returned verbatim.
func (m Mangalib) seriesSlug() (string, error) {
	re := regexp.MustCompile(`/manga/([^/?#]+)`)
	matches := re.FindStringSubmatch(m.URL)
	if len(matches) != 2 {
		matches = mangalibReaderRe.FindStringSubmatch(m.URL)
	}
	if len(matches) != 2 {
		return "", fmt.Errorf("could not find manga slug in url %s", m.URL)
	}
	return matches[1], nil
}

// LinkedID is the release a /read/v{vol}/c{num}?bid={branch} link names, "" without a bid.
func (m *Mangalib) LinkedID() string {
	tokens := mangalibReaderTokensRe.FindStringSubmatch(m.pasted())
	bid := m.pastedURL().Query().Get("bid")
	if len(tokens) != 3 {
		return ""
	}
	return listedID(m.chapters, func(f Filterable) bool {
		c, ok := f.(*MangalibChapter)
		// bid is compared as typed (007 names nothing), and a branch of 0 is no release
		return ok && c.VolumeRaw == tokens[1] && c.Num == tokens[2] && c.BranchID != 0 && strconv.Itoa(c.BranchID) == bid
	})
}

// mangalibGroups returns the names of a branch's teams. The api's placeholder
// team (id 0, "Неизвестный") is no group, so it's left out.
func mangalibGroups(teams []mangalibTeam) []string {
	var names []string
	for _, t := range teams {
		if t.ID == 0 {
			continue
		}
		names = append(names, t.Name)
	}

	return names
}

// mangalibChaptersFeed is the JSON feed for the chapters list. Each entry is
// one unique (volume, number) chapter, and its "branches" are the translation
// teams' releases of it.
type mangalibChaptersFeed struct {
	Data []struct {
		Volume   string           `json:"volume"`
		Number   string           `json:"number"`
		Name     string           `json:"name"`
		Branches []mangalibBranch `json:"branches"`
	} `json:"data"`
}

// mangalibBranch is one translation branch of a chapter. ID identifies the
// release; BranchID is what the chapter endpoint takes to return its pages,
// null for a release that has none.
type mangalibBranch struct {
	ID       int            `json:"id"`
	BranchID *int           `json:"branch_id"`
	Teams    []mangalibTeam `json:"teams"`
}

// mangalibTeam is a translation team of a branch
type mangalibTeam struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}
