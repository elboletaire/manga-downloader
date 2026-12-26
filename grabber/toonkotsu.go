// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// Toonkotsu is a grabber for toonkotsu.com, a Next.js site. The series page
// lists every release in its payload, and each page is a plain GET by release id.
type Toonkotsu struct {
	*Grabber
	series *toonkotsuSeries
}

// toonkotsuImageHost serves the pages of a release, by its id
const toonkotsuImageHost = "https://img.toonkotsu.com"

// toonkotsuDomain is the site's domain: its pages and images share one Cloudflare challenge
const toonkotsuDomain = "toonkotsu.com"

// toonkotsuCleared is set once a visible window cleared the challenge in this
// process. Its clearance can expire, so chapters then check their first page.
var toonkotsuCleared atomic.Bool

// NewToonkotsu returns a new Toonkotsu grabber
func NewToonkotsu(g *Grabber) *Toonkotsu {
	return &Toonkotsu{Grabber: g}
}

// ToonkotsuChapter represents a Toonkotsu release; its ID is the release's id
type ToonkotsuChapter struct {
	Chapter
}

// toonkotsuPathRe gates Test to the paths the site serves: a series, a reader,
// or a /title/ link from before the rebuild, which redirects to a series or reader
var toonkotsuPathRe = regexp.MustCompile(`^/(manga|read|title)/`)

// toonkotsuReaderRe captures the series id from a reader path, /read/{id}~…
var toonkotsuReaderRe = regexp.MustCompile(`^/read/([^~/]+)~`)

// toonkotsuReadRe captures the release id of a reader link
var toonkotsuReadRe = regexp.MustCompile(`^/read/([^/]+)/?$`)

// LinkedID returns the id of the release a reader link names, "" for any other
// URL: old /title/ chapter links carry numeric ids the listing doesn't have
func (t *Toonkotsu) LinkedID() string {
	return submatch(toonkotsuReadRe, t.pastedURL().Path, 1)
}

// Test returns true if the page is a toonkotsu.com series or reader. Both are
// told apart by their payload, and a reader URL moves to its series.
func (t *Toonkotsu) Test() (bool, error) {
	u, err := url.Parse(t.URL)
	if err != nil || !toonkotsuPathRe.MatchString(u.Path) {
		return false, nil
	}
	body, finalURL, err := t.identifyPageFinal(t.URL)
	if err != nil {
		// the challenge is the site's own answer: a challenged link is recognised
		// here, and the browser clears it only when the series is fetched
		if !toonkotsuChallenged(err) || !hostMatchesDomain(t.URL, toonkotsuDomain) {
			return false, nil
		}
		if m := toonkotsuReaderRe.FindStringSubmatch(u.Path); m != nil {
			t.URL = u.Scheme + "://" + u.Host + "/manga/" + m[1]
		}
		return true, nil
	}
	stream, err := nextFlightStream(body)
	if err != nil {
		return false, nil
	}

	isSeries := strings.Contains(body, `data-chapter-key=`) && strings.Contains(stream, `{"heads":[`)
	isReader := strings.Contains(stream, `"chapter":{"id":"`) && strings.Contains(body, `/api/page/`)
	// checked first, so a series URL never falls through to the reader branch
	if isSeries {
		t.URL = finalURL
		return true, nil
	}
	if !isReader {
		return false, nil
	}

	final, err := url.Parse(finalURL)
	if err != nil {
		return false, nil
	}
	m := toonkotsuReaderRe.FindStringSubmatch(final.Path)
	if m == nil {
		return false, nil
	}
	t.URL = final.Scheme + "://" + final.Host + "/manga/" + m[1]

	return true, nil
}

// FetchTitle returns the series title
func (t *Toonkotsu) FetchTitle() (string, error) {
	series, err := t.fetchSeries()
	if err != nil {
		return "", err
	}

	return series.title, nil
}

// FetchChapters returns every release of every chapter, one chapter per release
func (t *Toonkotsu) FetchChapters() (Filterables, []error) {
	series, err := t.fetchSeries()
	if err != nil {
		return nil, []error{err}
	}

	// a release that doesn't state its volume takes the one its number's other releases state
	volumes := map[string]int{}
	for _, r := range series.Chapters {
		if vol := int(r.Volume); vol > 0 && volumes[r.Number] == 0 {
			volumes[r.Number] = vol
		}
	}

	var chapters Filterables
	for _, r := range series.Chapters {
		vol := int(r.Volume)
		if vol == 0 {
			vol = volumes[r.Number]
		}
		chapter, err := series.toonkotsuChapter(r, vol)
		if err != nil {
			return nil, []error{err}
		}
		chapters = append(chapters, chapter)
	}

	return chapters, nil
}

// FetchChapter returns a release with its pages, each one fetched by the release's id
func (t *Toonkotsu) FetchChapter(f Filterable) (*Chapter, error) {
	tc, ok := f.(*ToonkotsuChapter)
	if !ok {
		return nil, errors.New("invalid chapter type")
	}

	chapter := &Chapter{
		Title:      f.GetTitle(),
		Label:      labelOf(f),
		Number:     f.GetNumber(),
		PagesCount: tc.PagesCount,
		Language:   "en",
		ID:         tc.ID,
		Volume:     tc.Volume,
	}
	chapter.SetGroups(tc.GetGroups()...)
	for i := range tc.PagesCount {
		chapter.Pages = append(chapter.Pages, Page{
			Number: i + 1,
			URL:    fmt.Sprintf("%s/api/page/%s/data/%d", toonkotsuImageHost, tc.ID, i),
		})
	}
	// the clearance can lapse between chapters, so the first page is checked before the rest
	if toonkotsuCleared.Load() && len(chapter.Pages) > 0 {
		first := chapter.Pages[0].URL
		err := withClearance(first, func() error {
			body, _, err := http.GetFinal(http.RequestParams{URL: first, DisableRetry: true})
			if err != nil {
				return err
			}
			return body.Close()
		})
		if err != nil {
			return nil, err
		}
	}

	return chapter, nil
}

// fetchSeries fetches and caches the series page: its title and its release list
func (t *Toonkotsu) fetchSeries() (*toonkotsuSeries, error) {
	if t.series != nil {
		return t.series, nil
	}

	var body string
	err := withClearance(t.URL, func() error {
		var err error
		body, err = http.GetText(http.RequestParams{URL: t.URL, Referer: t.BaseUrl() + "/"})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("toonkotsu %s: %w", t.URL, err)
	}
	stream, err := nextFlightStream(body)
	if err != nil {
		return nil, err
	}
	// the release list starts at its own object, so the decoder reads from there
	start := strings.Index(stream, `{"heads":[`)
	if start < 0 {
		return nil, fmt.Errorf("toonkotsu: no release list in %s", t.URL)
	}
	series := &toonkotsuSeries{}
	if err := json.NewDecoder(strings.NewReader(stream[start:])).Decode(series); err != nil {
		return nil, fmt.Errorf("toonkotsu: bad release list in %s: %w", t.URL, err)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	series.title = sanitizeTitle(doc.Find(`meta[property="og:title"]`).AttrOr("content", ""))

	t.series = series

	return series, nil
}

// toonkotsuSeries is a series page: its title and the releases its payload lists
type toonkotsuSeries struct {
	title    string
	Heads    []string           `json:"heads"`
	Names    []string           `json:"names"`
	Chapters []toonkotsuRelease `json:"chapters"`
}

// toonkotsuRelease is one release of a chapter. Its ID is "{head}|{rest}", the
// head an index into the series' heads, and its groups are indexes into its names.
type toonkotsuRelease struct {
	ID     string     `json:"id"`
	Number string     `json:"number"`
	Volume jsonVolume `json:"volume"`
	Pages  int64      `json:"pages"`
	Title  string     `json:"title"`
	Groups []int      `json:"groups"`
}

// toonkotsuNoGroup is the name the site gives a release with no scanlation group
const toonkotsuNoGroup = "No group"

// toonkotsuChapter builds the chapter of one release, with the volume it was given
func (s *toonkotsuSeries) toonkotsuChapter(r toonkotsuRelease, volume int) (*ToonkotsuChapter, error) {
	head, rest, ok := strings.Cut(r.ID, "|")
	idx, err := strconv.Atoi(head)
	if !ok || err != nil || idx < 0 || idx >= len(s.Heads) {
		return nil, fmt.Errorf("toonkotsu: bad release id %q", r.ID)
	}

	c := &ToonkotsuChapter{Chapter{
		ID:         s.Heads[idx] + rest,
		Title:      sanitizeTitle(r.Title),
		Volume:     volume,
		Language:   "en",
		PagesCount: r.Pages,
	}}
	if r.Number == "" {
		c.Label = Label{Style: LabelUnnumbered}
	} else {
		n, err := strconv.ParseFloat(r.Number, 64)
		if err != nil {
			return nil, fmt.Errorf("toonkotsu: bad chapter number %q", r.Number)
		}
		c.Number = n
		c.Label = Label{Style: LabelPrefixed}
	}

	var groups []string
	for _, g := range r.Groups {
		if g < 0 || g >= len(s.Names) {
			return nil, fmt.Errorf("toonkotsu: release %s names group %d of %d", r.ID, g, len(s.Names))
		}
		if name := s.Names[g]; name != toonkotsuNoGroup {
			groups = append(groups, name)
		}
	}
	c.SetGroups(groups...)

	return c, nil
}

// toonkotsuChallenged reports whether err is the Cloudflare challenge the site answers plain HTTP with
func toonkotsuChallenged(err error) bool {
	var se *http.StatusError
	return errors.As(err, &se) && se.Code == 403 && se.Challenge
}

// withClearance runs get over plain HTTP. A challenge clears the site once in a
// visible window and runs get again, so a clearance that lapsed is renewed; a
// challenge after that is an error, not another window.
func withClearance(rawURL string, get func() error) error {
	err := get()
	if !toonkotsuChallenged(err) {
		return err
	}
	// a visible window at once: headless never passes this challenge
	browserRequireVisible(toonkotsuDomain)
	if _, err := browserGetHTML(rawURL, "main", 0); err != nil {
		return err
	}
	toonkotsuCleared.Store(true)
	return get()
}
