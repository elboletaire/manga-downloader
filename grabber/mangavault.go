// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// Mangavault is a grabber for mangavault.lat. Its series page renders the
// chapter list through an API, and its reader through another, and both answer
// only after a proof-of-work shield sets a cookie.
type Mangavault struct {
	*Grabber
}

// NewMangavault returns a new Mangavault grabber
func NewMangavault(g *Grabber) *Mangavault {
	return &Mangavault{Grabber: g}
}

// mangavaultPathRe matches a series or chapter path and captures the series slug and the chapter number
var mangavaultPathRe = regexp.MustCompile(`^/manga/([^/?#]+)(?:/([^/?#]+))?/?$`)

// mangavaultShieldTTL is how long a solved shield lasts: as long as the site's
// cookie, 5400 seconds. A 403 renews it sooner.
const mangavaultShieldTTL = 5400 * time.Second

// mangavaultMaxTries caps the shield search, as the site's own client does
const mangavaultMaxTries = 200000

// mangavaultMu guards mangavaultShieldAt, the time the shield was last solved
var (
	mangavaultMu       sync.Mutex
	mangavaultShieldAt time.Time
)

// mangavaultSolve returns the first sol whose SHA-256 of nonce:sol starts with
// difficulty zero hex digits
func mangavaultSolve(nonce string, difficulty int) (int, error) {
	prefix := strings.Repeat("0", difficulty)
	for sol := range mangavaultMaxTries {
		sum := sha256.Sum256([]byte(nonce + ":" + strconv.Itoa(sol)))
		if strings.HasPrefix(hex.EncodeToString(sum[:]), prefix) {
			return sol, nil
		}
	}
	return 0, fmt.Errorf("mangavault shield: no solution in %d tries", mangavaultMaxTries)
}

// mangavaultSolvedAt returns when the shield was last solved, zero when it wasn't
func mangavaultSolvedAt() time.Time {
	mangavaultMu.Lock()
	defer mangavaultMu.Unlock()
	return mangavaultShieldAt
}

// mangavaultShield solves the shield at base and posts the answer, which sets
// the cookie the APIs check. It's skipped when another caller solved it after
// seen, the time the caller read, so concurrent 403s solve it once. Otherwise
// it's skipped while the solve is fresh, unless force is set.
func mangavaultShield(base string, seen time.Time, force bool) error {
	mangavaultMu.Lock()
	defer mangavaultMu.Unlock()
	if mangavaultShieldAt != seen {
		return nil
	}
	if !force && time.Since(seen) < mangavaultShieldTTL {
		return nil
	}

	var shield struct {
		Nonce      string          `json:"nonce"`
		Ts         json.RawMessage `json:"ts"`
		Difficulty int             `json:"difficulty"`
		Sig        string          `json:"sig"`
	}
	text, err := http.GetText(http.RequestParams{URL: base + "/api/v1/shield", Referer: base + "/"})
	if err != nil {
		return fmt.Errorf("mangavault shield: %w", err)
	}
	if err := json.Unmarshal([]byte(text), &shield); err != nil {
		return fmt.Errorf("mangavault shield: %w", err)
	}
	if shield.Difficulty <= 0 {
		shield.Difficulty = 3
	}
	sol, err := mangavaultSolve(shield.Nonce, shield.Difficulty)
	if err != nil {
		return err
	}

	payload, err := json.Marshal(map[string]any{"nonce": shield.Nonce, "ts": shield.Ts, "sol": strconv.Itoa(sol), "sig": shield.Sig})
	if err != nil {
		return err
	}
	answer, err := http.PostText(http.RequestParams{
		URL:     base + "/api/v1/shield",
		Referer: base + "/",
		Body:    string(payload),
		Headers: map[string]string{"Content-Type": "application/json"},
	})
	if err != nil {
		return fmt.Errorf("mangavault shield: %w", err)
	}
	if !strings.Contains(answer, `"ok":true`) {
		return fmt.Errorf("mangavault shield refused the answer: %s", answer)
	}
	mangavaultShieldAt = time.Now()
	return nil
}

// mangavaultAPI reads an API endpoint behind the shield into dst. A 403 means
// the shield lapsed, so it's solved again and the request sent once more.
func mangavaultAPI(base, endpoint, referer string, dst any) error {
	seen := mangavaultSolvedAt()
	if err := mangavaultShield(base, seen, false); err != nil {
		return err
	}
	seen = mangavaultSolvedAt()
	text, err := http.GetText(http.RequestParams{URL: base + endpoint, Referer: referer})
	var status *http.StatusError
	if errors.As(err, &status) && status.Code == 403 {
		if err := mangavaultShield(base, seen, true); err != nil {
			return err
		}
		text, err = http.GetText(http.RequestParams{URL: base + endpoint, Referer: referer})
	}
	if err != nil {
		return fmt.Errorf("mangavault %s: %w", endpoint, err)
	}
	if err := json.Unmarshal([]byte(text), dst); err != nil {
		return fmt.Errorf("mangavault %s: %w", endpoint, err)
	}
	return nil
}

// mangavaultDoc fetches a page of the site, parsed
func mangavaultDoc(rawURL string) (*goquery.Document, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	body, err := http.GetText(http.RequestParams{URL: rawURL, Referer: u.Scheme + "://" + u.Host + "/"})
	if err != nil {
		return nil, fmt.Errorf("mangavault %s: %w", rawURL, err)
	}
	return goquery.NewDocumentFromReader(strings.NewReader(body))
}

// mangavaultIslandProp returns a string prop of the Astro island that renders
// component, "" when the page has no such island or prop
func mangavaultIslandProp(doc *goquery.Document, component, prop string) string {
	props := doc.Find(`astro-island[component-url*="/_astro/`+component+`."]`).First().AttrOr("props", "")
	var all map[string]json.RawMessage
	if json.Unmarshal([]byte(props), &all) != nil {
		return ""
	}
	// Astro wraps each prop as [type, value]
	var pair []json.RawMessage
	if json.Unmarshal(all[prop], &pair) != nil || len(pair) != 2 {
		return ""
	}
	var value string
	_ = json.Unmarshal(pair[1], &value)
	return value
}

// Test returns true if the URL is a series or reader page of mangavault.lat,
// matched by the Astro island that renders its chapter list or its reader.
// The page is shared with the other markup testers.
func (m *Mangavault) Test() (bool, error) {
	u, err := url.Parse(m.URL)
	if err != nil || !mangavaultPathRe.MatchString(u.Path) {
		return false, nil
	}
	body, err := m.identifyPage(m.URL)
	if err != nil {
		return false, nil
	}
	isSeries := strings.Contains(body, "/_astro/SeriesChapters.") && strings.Contains(body, "chaptersToken&quot;")
	isReader := strings.Contains(body, "/_astro/ReaderViewer.") && strings.Contains(body, "readerToken&quot;")
	return isSeries || isReader, nil
}

// resolveSeriesURL rewrites a chapter URL to its series URL
func (m *Mangavault) resolveSeriesURL() {
	u, err := url.Parse(m.URL)
	if err != nil {
		return
	}
	if s := mangavaultPathRe.FindStringSubmatch(u.Path); s != nil {
		m.URL = m.BaseUrl() + "/manga/" + s[1] + "/"
	}
}

// FetchTitle returns the series title
func (m *Mangavault) FetchTitle() (string, error) {
	m.resolveSeriesURL()
	doc, err := mangavaultDoc(m.URL)
	if err != nil {
		return "", err
	}
	title := strings.TrimSpace(doc.Find("h1").First().Text())
	if title == "" {
		return "", fmt.Errorf("mangavault %s: no title", m.URL)
	}
	return title, nil
}

// mangavaultChapter is a row of the series chapter list
type mangavaultChapter struct {
	ChapterNumber json.Number `json:"chapter_number"`
	Title         string      `json:"title"`
}

// FetchChapters returns the chapters of the series, read from its chapter list API
func (m *Mangavault) FetchChapters() (Filterables, []error) {
	m.resolveSeriesURL()
	u, err := url.Parse(m.URL)
	if err != nil {
		return nil, []error{err}
	}
	doc, err := mangavaultDoc(m.URL)
	if err != nil {
		return nil, []error{err}
	}
	token := mangavaultIslandProp(doc, "SeriesChapters", "chaptersToken")
	if token == "" {
		return nil, []error{fmt.Errorf("mangavault chapters %s: no chapter list on the series page", m.URL)}
	}

	var list struct {
		Chapters []mangavaultChapter `json:"chapters"`
	}
	endpoint := "/api/v1/series-chapters?t=" + url.QueryEscape(token)
	if err := mangavaultAPI(m.BaseUrl(), endpoint, m.URL, &list); err != nil {
		return nil, []error{err}
	}
	if len(list.Chapters) == 0 {
		return nil, []error{fmt.Errorf("mangavault chapters %s: no chapters listed", m.URL)}
	}

	slug := submatch(mangavaultPathRe, u.Path, 1)
	var chapters Filterables
	for _, row := range list.Chapters {
		number, err := strconv.ParseFloat(row.ChapterNumber.String(), 64)
		if err != nil {
			return nil, []error{fmt.Errorf("mangavault chapters %s: chapter number %q: %w", m.URL, row.ChapterNumber, err)}
		}
		chapters = append(chapters, &Chapter{
			ID:       "/manga/" + slug + "/" + row.ChapterNumber.String(),
			Title:    strings.TrimSpace(row.Title),
			Number:   number,
			Language: "es",
			Label:    Label{Style: LabelNumbered},
		})
	}
	return chapters, nil
}

// FetchChapter returns the pages of a chapter, read from its reader's API
func (m *Mangavault) FetchChapter(f Filterable) (*Chapter, error) {
	chap, ok := f.(*Chapter)
	if !ok {
		return nil, errors.New("invalid chapter type")
	}
	readerURL := m.BaseUrl() + chap.ID
	doc, err := mangavaultDoc(readerURL)
	if err != nil {
		return nil, err
	}
	token := mangavaultIslandProp(doc, "ReaderViewer", "readerToken")
	if token == "" {
		return nil, fmt.Errorf("chapter %s: no reader on the page", readerURL)
	}

	var reader struct {
		Pages []string `json:"pages"`
	}
	endpoint := "/api/v1/reader-pages?t=" + url.QueryEscape(token)
	if err := mangavaultAPI(m.BaseUrl(), endpoint, readerURL, &reader); err != nil {
		return nil, err
	}
	if len(reader.Pages) == 0 {
		return nil, fmt.Errorf("chapter %s: no pages", readerURL)
	}

	chapter := &Chapter{
		ID:       chap.ID,
		Title:    chap.Title,
		Label:    labelOf(f),
		Number:   chap.GetNumber(),
		Language: "es",
	}
	for i, page := range reader.Pages {
		chapter.Pages = append(chapter.Pages, Page{Number: int64(i + 1), URL: page})
	}
	chapter.PagesCount = int64(len(chapter.Pages))
	return chapter, nil
}

// LinkedID is the Chapter.ID of the chapter a /manga/{slug}/{n} link names,
// "" for a series link
func (m *Mangavault) LinkedID() string {
	if s := mangavaultPathRe.FindStringSubmatch(m.pastedURL().Path); s != nil && s[2] != "" {
		return "/manga/" + s[1] + "/" + s[2]
	}
	return ""
}
