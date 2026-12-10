// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/elboletaire/manga-downloader/http"
)

// shademangaAPI is the JSON API the site's React pages call, on the www host
// they use. A var so tests can point it at a server.
var shademangaAPI = "https://www.shademanga.com/api"

// shademangaSite is the site's root, the base of the series URLs the grabber builds
const shademangaSite = "https://www.shademanga.com/"

var (
	shademangaRe         = regexp.MustCompile(`^https?://(?:www\.)?shademanga\.com/(?:serie|reader)/`)
	shademangaSerieRe    = regexp.MustCompile(`^https?://(?:www\.)?shademanga\.com/serie/([^/?#]+)`)
	shademangaReaderRe   = regexp.MustCompile(`^https?://(?:www\.)?shademanga\.com/reader/([^/?#]+)`)
	shademangaCapTitleRe = regexp.MustCompile(`^Cap\.\s*[\d.]+$`)
)

// shademangaMaxConcurrency reads one chapter at a time, with few pages in flight:
// the site's terms ask for no aggressive scraping
var shademangaMaxConcurrency = MaxConcurrency{Chapters: 1, Pages: 2}

// shademangaPagePacer spaces page requests out, shared by every Shademanga
// instance so concurrent downloads pace together.
var shademangaPagePacer = &pacer{interval: time.Second / 2}

// Shademanga is a grabber for shademanga.com, a React app over an unauthenticated
// JSON API: the series lists every chapter in one call, and each chapter lists
// its page images.
type Shademanga struct {
	*Grabber
	series *shademangaSeries
}

// shademangaSeries is the series' response, its title
type shademangaSeries struct {
	Titulo string `json:"titulo"`
}

// shademangaChapter is a row of the series' chapter list
type shademangaChapter struct {
	PublicID string  `json:"publicId"`
	Numero   float64 `json:"numeroCapitulo"`
	Titulo   *string `json:"titulo"`
	Visible  bool    `json:"visible"`
	// GrupoScan is the releasing group object, or null; kept raw so an unexpected shape can't fail the listing
	GrupoScan json.RawMessage `json:"grupoScan"`
}

// ShademangaChapter is a chapter, its ID being the chapter's publicId
type ShademangaChapter struct {
	Chapter
}

func NewShademanga(g *Grabber) *Shademanga {
	return &Shademanga{Grabber: g}
}

// Test returns true for a shademanga.com series or reader URL. It matches by
// domain: the site is a React shell with no markup to tell it apart by.
func (s *Shademanga) Test() (bool, error) {
	return shademangaRe.MatchString(s.URL), nil
}

// GetMaxConcurrency caps the configured concurrency at what the site tolerates;
// lower settings are kept.
func (s *Shademanga) GetMaxConcurrency() MaxConcurrency {
	mc := s.Grabber.GetMaxConcurrency()
	mc.Chapters = min(mc.Chapters, shademangaMaxConcurrency.Chapters)
	mc.Pages = min(mc.Pages, shademangaMaxConcurrency.Pages)
	return mc
}

// WaitPage paces page downloads (PagePacer)
func (s *Shademanga) WaitPage() {
	shademangaPagePacer.wait()
}

// LinkedID returns the chapter a reader link names, "" for a series link. The
// reader URL carries the chapter's publicId, which is its listed Chapter.ID.
func (s *Shademanga) LinkedID() string {
	return submatch(shademangaReaderRe, s.pasted(), 1)
}

// shademangaGroupName returns the name in a grupoScan value, "" when it has none
// or isn't an object with a name
func shademangaGroupName(raw json.RawMessage) string {
	var group struct {
		Nombre string `json:"nombre"`
	}
	if json.Unmarshal(raw, &group) != nil {
		return ""
	}
	return strings.TrimSpace(group.Nombre)
}

// shademangaGet fetches an API path and decodes its JSON response into v
func shademangaGet(path string, v any) error {
	body, err := http.GetText(http.RequestParams{
		URL:     shademangaAPI + path,
		Headers: map[string]string{"Accept": "application/json"},
	})
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	return json.Unmarshal([]byte(body), v)
}

// resolveSeriesURL turns a reader link into its series URL: the reader URL holds
// only the chapter, and the chapter's pages answer with the series it belongs to
func (s *Shademanga) resolveSeriesURL() error {
	if submatch(shademangaSerieRe, s.URL, 1) != "" {
		return nil
	}
	chapter := submatch(shademangaReaderRe, s.URL, 1)
	if chapter == "" {
		return errSeriesNotFound(s.pasted())
	}

	var feed struct {
		PublicSerieID string `json:"publicSerieId"`
	}
	if err := shademangaGet("/series-locales/capitulo/"+chapter+"/paginas", &feed); err != nil {
		return err
	}
	if feed.PublicSerieID == "" {
		return errSeriesNotFound(s.pasted())
	}
	s.URL = shademangaSite + "serie/" + feed.PublicSerieID

	return nil
}

// fetchSeries fetches the series once; a reader link is resolved to its series first
func (s *Shademanga) fetchSeries() (*shademangaSeries, error) {
	if s.series != nil {
		return s.series, nil
	}
	if err := s.resolveSeriesURL(); err != nil {
		return nil, err
	}

	var series shademangaSeries
	if err := shademangaGet("/series-locales/"+submatch(shademangaSerieRe, s.URL, 1), &series); err != nil {
		return nil, err
	}
	s.series = &series

	return s.series, nil
}

// FetchTitle returns the series title
func (s *Shademanga) FetchTitle() (string, error) {
	series, err := s.fetchSeries()
	if err != nil {
		return "", err
	}

	title := strings.TrimSpace(series.Titulo)
	if title == "" {
		return "", fmt.Errorf("no title found for %s", s.URL)
	}

	return sanitizeTitle(title), nil
}

// FetchChapters returns the visible chapters of the series, with the group the
// chapter list names for each
func (s *Shademanga) FetchChapters() (chapters Filterables, errs []error) {
	if _, err := s.fetchSeries(); err != nil {
		return nil, []error{err}
	}

	// the series page lists no groups, its chapter list does
	var list []shademangaChapter
	if err := shademangaGet("/series-locales/"+submatch(shademangaSerieRe, s.URL, 1)+"/capitulos", &list); err != nil {
		return nil, []error{err}
	}

	for _, c := range list {
		if !c.Visible {
			continue
		}
		chapter := Chapter{
			ID:       c.PublicID,
			Number:   c.Numero,
			Language: "es",
			Label:    Label{Style: LabelNumbered},
		}
		// the site titles most chapters "Cap. N", which only repeats their number
		if c.Titulo != nil {
			if title := strings.TrimSpace(*c.Titulo); !shademangaCapTitleRe.MatchString(title) {
				chapter.Title = sanitizeTitle(title)
			}
		}
		if name := shademangaGroupName(c.GrupoScan); name != "" {
			chapter.SetGroups(name)
		}
		chapters = append(chapters, &ShademangaChapter{chapter})
	}

	return chapters, nil
}

// FetchChapter fetches a chapter's pages, in the site's order
func (s *Shademanga) FetchChapter(f Filterable) (*Chapter, error) {
	schap := f.(*ShademangaChapter)

	serie := submatch(shademangaSerieRe, s.URL, 1)
	if serie == "" {
		return nil, errSeriesNotFound(s.pasted())
	}

	var feed struct {
		Paginas []string `json:"paginas"`
	}
	if err := shademangaGet(fmt.Sprintf("/series-locales/%s/capitulos/%s/paginas", serie, schap.ID), &feed); err != nil {
		return nil, err
	}
	if len(feed.Paginas) == 0 {
		return nil, fmt.Errorf("chapter %s: no pages", schap.ID)
	}

	chapter := &Chapter{
		Title:      schap.GetTitle(),
		Number:     schap.GetNumber(),
		Label:      schap.Label,
		Language:   schap.Language,
		ID:         schap.ID,
		PagesCount: int64(len(feed.Paginas)),
	}
	chapter.SetGroups(schap.GetGroups()...)
	for i, u := range feed.Paginas {
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    u,
		})
	}

	return chapter, nil
}
