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
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/browser"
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

// toonkotsuRenewAfter is how old the clearance may get before a chapter checks it again
const toonkotsuRenewAfter = 20 * time.Minute

// toonkotsuPagePacer paces page requests, shared by every Toonkotsu instance: the
// site lets about 400 pages through at once, then about 2 a second, else 429
var toonkotsuPagePacer = &pacer{interval: 600 * time.Millisecond, burst: 250}

// toonkotsuNow is the clock the clearance is aged by, a var for the tests
var toonkotsuNow = time.Now

// errToonkotsuBlocked is returned once a window cleared the challenge but plain HTTP still gets it
var errToonkotsuBlocked = errors.New("Cloudflare still refuses the downloads after the browser passed its check: load the series again to retry")

// toonkotsuSession is what the process knows of the clearance: whether a window
// cleared it, when that was (or the last unchallenged load), and whether clearing
// it didn't help, which fails the requests after it at once
var toonkotsuSession struct {
	mu      sync.Mutex
	cleared bool
	blocked bool
	checked time.Time
}

// NewToonkotsu returns a new Toonkotsu grabber
func NewToonkotsu(g *Grabber) *Toonkotsu {
	return &Toonkotsu{Grabber: g}
}

// WaitPage paces page downloads to the site's rate limit (PagePacer)
func (t *Toonkotsu) WaitPage() {
	toonkotsuPagePacer.wait()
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
		if series := toonkotsuSeriesOf(t.URL); series != "" {
			t.URL = series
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
	if err := t.checkClearance(); err != nil {
		return nil, err
	}

	return chapter, nil
}

// fetchSeries fetches and caches the series page: its title and its release list
func (t *Toonkotsu) fetchSeries() (*toonkotsuSeries, error) {
	if t.series != nil {
		return t.series, nil
	}

	// a new load tries the site again, whatever an earlier one found
	toonkotsuSession.mu.Lock()
	toonkotsuSession.blocked = false
	toonkotsuSession.mu.Unlock()

	body, err := t.seriesPage()
	if err != nil {
		return nil, err
	}
	noteUnchallenged()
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

// withClearance runs get over plain HTTP. A challenge clears the site in a visible
// window and runs get again, so a clearance that lapsed is renewed; a challenge after that is an error.
func withClearance(rawURL string, get func() error) error {
	err := get()
	if !toonkotsuChallenged(err) {
		return err
	}
	if err := clearToonkotsu(rawURL, get); err != nil {
		return err
	}
	return get()
}

// clearToonkotsu opens a visible window on rawURL, a page that renders main, then
// checks plain HTTP through plain. A check still challenged blocks the site for the
// process; a window that may not open (NoWindow) fails before one starts.
func clearToonkotsu(rawURL string, plain func() error) error {
	toonkotsuSession.mu.Lock()
	blocked := toonkotsuSession.blocked
	toonkotsuSession.mu.Unlock()
	if blocked {
		return errToonkotsuBlocked
	}
	if browser.NoWindow() {
		return fmt.Errorf("%s: %w", toonkotsuDomain, browser.ErrNeedsPerson)
	}
	// a visible window at once: headless never passes this challenge
	browserRequireVisible(toonkotsuDomain)
	if _, err := browserGetHTML(rawURL, "main", 0); err != nil {
		return err
	}
	if err := plain(); toonkotsuChallenged(err) {
		toonkotsuSession.mu.Lock()
		toonkotsuSession.blocked = true
		toonkotsuSession.mu.Unlock()
		return errToonkotsuBlocked
	}
	toonkotsuSession.mu.Lock()
	toonkotsuSession.cleared = true
	toonkotsuSession.checked = toonkotsuNow()
	toonkotsuSession.mu.Unlock()
	return nil
}

// checkClearance checks the clearance once it's older than toonkotsuRenewAfter, through
// the series page: unlike an image, that page renders main, so a challenge clears on it
func (t *Toonkotsu) checkClearance() error {
	toonkotsuSession.mu.Lock()
	blocked := toonkotsuSession.blocked
	due := !toonkotsuSession.checked.IsZero() && toonkotsuNow().Sub(toonkotsuSession.checked) > toonkotsuRenewAfter
	toonkotsuSession.mu.Unlock()
	if blocked {
		return errToonkotsuBlocked
	}
	if !due {
		return nil
	}

	referer := t.BaseUrl() + "/"
	_, _, err := toonkotsuGet(t.URL, referer)
	if toonkotsuChallenged(err) {
		return clearToonkotsu(t.URL, func() error {
			_, _, err := toonkotsuGet(t.URL, referer)
			return err
		})
	}
	// any other error is left to the downloader, which reports what matters
	noteUnchallenged()
	return nil
}

// noteUnchallenged restarts the clock of a site that asked for no clearance. A cleared
// one keeps its time, as a request doesn't extend the clearance.
func noteUnchallenged() {
	toonkotsuSession.mu.Lock()
	defer toonkotsuSession.mu.Unlock()
	if !toonkotsuSession.cleared {
		toonkotsuSession.checked = toonkotsuNow()
	}
}

// seriesPage reads the series page. A link that redirects to a reader (an old /title/
// link) is read as the series the reader belongs to, as Test() does for an unchallenged one.
func (t *Toonkotsu) seriesPage() (string, error) {
	var body, finalURL string
	fetch := func(rawURL string) error {
		return withClearance(rawURL, func() error {
			var err error
			body, finalURL, err = toonkotsuGet(rawURL, t.BaseUrl()+"/")
			return err
		})
	}
	if err := fetch(t.URL); err != nil {
		return "", fmt.Errorf("toonkotsu %s: %w", t.URL, err)
	}
	if series := toonkotsuSeriesOf(finalURL); series != "" {
		t.URL = series
		if err := fetch(series); err != nil {
			return "", fmt.Errorf("toonkotsu %s: %w", series, err)
		}
	}
	return body, nil
}

// toonkotsuGet reads rawURL over plain HTTP, and returns its body with the URL it was served from
func toonkotsuGet(rawURL, referer string) (string, string, error) {
	body, finalURL, err := http.GetFinal(http.RequestParams{URL: rawURL, Referer: referer})
	if err != nil {
		return "", "", err
	}
	defer body.Close()
	text, err := io.ReadAll(body)
	return string(text), finalURL, err
}

// toonkotsuSeriesOf returns the series URL of a reader URL, "" for any other
func toonkotsuSeriesOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	m := toonkotsuReaderRe.FindStringSubmatch(u.Path)
	if m == nil {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/manga/" + m[1]
}
