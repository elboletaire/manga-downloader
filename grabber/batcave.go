// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/elboletaire/manga-downloader/http"
	// the decoders batcaveTransform reads the pages with
	_ "golang.org/x/image/webp"
	_ "image/jpeg"
	_ "image/png"
)

// Batcave is a grabber for batcave.biz, whose series and reader pages carry
// their data as a window.__DATA__ JSON blob. The pages sit behind the site's own
// guard, which authorizeBatcave gets past with a proof of work.
type Batcave struct {
	*Grabber
	series *batcaveSeries
}

func NewBatcave(g *Grabber) *Batcave {
	return &Batcave{Grabber: g}
}

// BatcaveChapter is a Batcave chapter, with the series id its reader page sits under
type BatcaveChapter struct {
	Chapter
	// NewsID is the series id the reader page is served under
	NewsID int
}

// The guard's cookie name and paths look build-specific: they may change when
// the site is redeployed, and the handshake would fail until they're updated.
const (
	batcaveTokenCookie = "g3d8a14111bda"
	batcaveVerifyPath  = "/_v"
	// batcaveAuthTTL renews the handshake before the guard's trust cookie (about
	// a day) runs out; a page the guard still turns away redoes it at once
	batcaveAuthTTL = 20 * time.Hour
)

// batcaveChapterDataPath is the API the reader's script asks for a chapter's pages
const batcaveChapterDataPath = "/engine/ajax/controller.php?mod=api&action=reader/getChapterData"

// batcaveMaxBits caps the proof's difficulty, so a bad reader page can't make the search spin
const batcaveMaxBits = 24

// Decoys are thin grey stripes that change from row to row, unlike art, a fade or a
// banded page: nearly every row is flat, the rows' averages spread, many adjacent rows
// differ, and the stripes have no colour.
const (
	batcaveDecoyWidth   = 1000
	batcaveDecoyHeight  = 1500
	batcaveFlatRowSD    = 20
	batcaveFlatRows     = 0.95
	batcaveRowMeansSD   = 5
	batcaveRowJumpLevel = 2
	batcaveRowJumps     = 0.2
	batcaveColouredMax  = 0.01
)

// batcaveOrigin is the site's origin. A variable so tests can point it at a fake
var batcaveOrigin = "https://batcave.biz"

var (
	batcaveHostRe   = regexp.MustCompile(`(?i)^(?:https?://)?(?:www\.)?batcave\.biz(?:[/?#]|$)`)
	batcaveReaderRe = regexp.MustCompile(`^/reader/(\d+)/`)
	// kept apart from batcaveReaderRe, which resolveSeriesURL relies on for reader paths without a chapter id
	batcaveReaderIDRe   = regexp.MustCompile(`^/reader/\d+/(\d+)(?:/|$)`)
	batcaveSeriesDataRe = regexp.MustCompile(`(?s)window\.__DATA__ = (\{.*?\});</script>`)
	batcaveReaderDataRe = regexp.MustCompile(`(?s)window\.__DATA__ = (\{.*?\});\s*if\(window\.__DATA__\.images`)
	// batcaveIssueRe matches a title that ends in its issue number ("#15", "Issue 15")
	batcaveIssueRe = regexp.MustCompile(`(?:#|Issue )(\d+(?:\.\d+)?)$`)
	// batcaveIssueOnlyRe matches a title that is nothing but its issue number
	batcaveIssueOnlyRe = regexp.MustCompile(`^(?:Issue )?#?\d+(?:\.\d+)?$`)
	// batcaveYearPrefixRe is a leading "Name (1963-2018)" style series name
	batcaveYearPrefixRe = regexp.MustCompile(`^.*?\(\d{4}[^)]*\)\s*`)

	batcaveMu sync.Mutex
	// batcaveDone holds when each origin's handshake last ran
	batcaveDone = map[string]time.Time{}
)

// Test returns true if the URL is a batcave.biz URL
func (b *Batcave) Test() (bool, error) {
	return batcaveHostRe.MatchString(b.URL), nil
}

// resolveSeriesURL moves the URL onto the site's origin, so http and www links
// work, and rewrites a reader URL (/reader/{news_id}/{chapter_id}) to the series
// page of that news_id, which the site redirects to its canonical slug.
func (b *Batcave) resolveSeriesURL() {
	raw := b.URL
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return
	}
	if m := batcaveReaderRe.FindStringSubmatch(u.Path); m != nil {
		b.URL = batcaveOrigin + "/" + m[1] + "-series.html"
		return
	}
	b.URL = batcaveOrigin + u.Path
}

// LinkedID returns the chapter a reader link (/reader/{news_id}/{chapter_id}) names, "" for a series link
func (b *Batcave) LinkedID() string {
	u, err := url.Parse(b.pasted())
	if err != nil {
		return ""
	}
	return submatch(batcaveReaderIDRe, u.Path, 1)
}

// FetchTitle fetches and returns the manga title
func (b *Batcave) FetchTitle() (string, error) {
	b.resolveSeriesURL()
	series, err := b.fetchSeries()
	if err != nil {
		return "", err
	}

	return sanitizeTitle(series.Title), nil
}

// FetchChapters returns the chapters of the manga, newest first as the site lists them
func (b *Batcave) FetchChapters() (chapters Filterables, errs []error) {
	b.resolveSeriesURL()
	series, err := b.fetchSeries()
	if err != nil {
		return nil, []error{err}
	}

	seriesTitle := sanitizeTitle(series.Title)
	numbers := batcaveNumbers(series.Chapters)
	for _, c := range series.Chapters {
		if c.Broken {
			continue
		}
		label := Label{Style: LabelUnnumbered}
		if _, ok := batcaveIssue(c.Title); ok {
			label.Style = LabelNumbered
		}
		chapters = append(chapters, &BatcaveChapter{
			Chapter{
				Title:    batcaveTrimTitle(c.Title, seriesTitle),
				Number:   numbers[c.ID],
				ID:       strconv.Itoa(c.ID),
				Language: "en",
				Label:    label,
			},
			series.NewsID,
		})
	}

	return
}

// FetchChapter fetches a chapter and its pages. The reader page's own image list
// is decoys from page 2 on, so the pages come from the API its script calls.
func (b *Batcave) FetchChapter(f Filterable) (*Chapter, error) {
	bchap := f.(*BatcaveChapter)

	uri := fmt.Sprintf("%s/reader/%d/%s", batcaveOrigin, bchap.NewsID, bchap.ID)
	images, guarded, err := batcaveChapterPages(uri)
	if guarded {
		// the guard's trust lapsed: the handshake runs again, and the reader is
		// fetched afresh, so the API gets a new rk, once more
		if err := authorizeBatcave(uri, true); err != nil {
			return nil, err
		}
		images, _, err = batcaveChapterPages(uri)
	}
	if err != nil {
		return nil, err
	}

	chapter := &Chapter{
		Title:      f.GetTitle(),
		Label:      labelOf(f),
		Number:     f.GetNumber(),
		PagesCount: int64(len(images)),
		Language:   "en",
		ID:         bchap.ID,
	}
	for i, image := range images {
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    image,
			// the image host answers 403 to the site's root as Referer
			Headers:   map[string]string{"Referer": uri},
			Transform: batcaveTransform,
		})
	}

	return chapter, nil
}

// batcaveChapterPages reads the reader page for a fresh rk and asks the chapter API
// for the pages. guarded reports that the API turned the request away with a 404.
func batcaveChapterPages(uri string) (images []string, guarded bool, err error) {
	page, err := batcaveGet(uri)
	if err != nil {
		return nil, false, err
	}

	reader := &batcaveReader{}
	if err := batcaveData(page, batcaveReaderDataRe, uri, reader); err != nil {
		return nil, false, err
	}

	images, err = batcaveChapterImages(uri, reader)
	var statusErr *http.StatusError
	guarded = errors.As(err, &statusErr) && statusErr.Code == 404

	return images, guarded, err
}

// batcaveChapterImages asks the chapter API for the pages, with a proof of work
// the reader's rk and rv ask for. The request is never retried: rk is single use.
func batcaveChapterImages(uri string, reader *batcaveReader) ([]string, error) {
	if reader.Rk == "" || reader.Rp == "" {
		return nil, fmt.Errorf("the reader page of %s has no proof data, so batcave.biz may have changed", uri)
	}
	rn, rs, err := batcaveReaderProof(reader.Rk, reader.Rp, reader.Rv)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", uri, err)
	}
	payload, err := json.Marshal(map[string]any{
		"news_id":    reader.NewsID,
		"chapter_id": reader.ChapterID,
		"rk":         reader.Rk,
		"rn":         rn,
		"rs":         rs,
		"rp":         reader.Rp,
		"hydrate":    1,
	})
	if err != nil {
		return nil, err
	}

	resp, err := http.Post(http.RequestParams{
		URL:          batcaveOrigin + batcaveChapterDataPath,
		Referer:      uri,
		Origin:       batcaveOrigin,
		Body:         string(payload),
		Headers:      map[string]string{"Content-Type": "application/json"},
		Accept:       "application/json, text/plain, */*",
		DisableRetry: true,
	})
	if err != nil {
		return nil, fmt.Errorf("chapter data of %s: %w", uri, err)
	}
	defer resp.Close()

	var api batcaveChapterData
	if err := json.NewDecoder(resp).Decode(&api); err != nil {
		return nil, fmt.Errorf("chapter data of %s: %w", uri, err)
	}
	if !api.Success {
		return nil, fmt.Errorf("batcave.biz refused the pages of %s", uri)
	}
	images := api.Data.Images
	if api.Data.Pages > 0 && len(images) > api.Data.Pages {
		images = images[:api.Data.Pages]
	}
	if len(images) == 0 {
		return nil, fmt.Errorf("no pages in %s", uri)
	}

	return images, nil
}

// batcaveReaderProof draws a random nonce and solves it for the reader's rk, rp and rv
func batcaveReaderProof(rk, rp string, rv int) (string, string, error) {
	if rv < 0 || rv > batcaveMaxBits {
		return "", "", fmt.Errorf("the reader asks for %d proof bits, outside 0 to %d", rv, batcaveMaxBits)
	}
	nonce := make([]byte, 8)
	if _, err := rand.Read(nonce); err != nil {
		return "", "", err
	}
	rn := hex.EncodeToString(nonce)

	return rn, batcaveSolve(rk, rn, rp, rv), nil
}

// batcaveSolve returns the first n from 0 for which sha256("rk|rn|rp|n") starts with rv zero bits
func batcaveSolve(rk, rn, rp string, rv int) string {
	prefix := rk + "|" + rn + "|" + rp + "|"
	for n := 0; ; n++ {
		sum := sha256.Sum256([]byte(prefix + strconv.Itoa(n)))
		if binary.BigEndian.Uint32(sum[:4])>>(32-rv) == 0 {
			return strconv.Itoa(n)
		}
	}
}

// batcaveTransform fails a decoy page, which the API serves when it doubts the
// proof. Only a page of the decoys' size is decoded, so the others cost nothing.
func batcaveTransform(data []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != batcaveDecoyWidth || cfg.Height != batcaveDecoyHeight {
		return data, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return data, nil
	}
	if batcaveIsDecoy(img) {
		return nil, errors.New("batcave.biz served a fake page instead of the comic's")
	}

	return data, nil
}

// batcaveIsDecoy reports whether img is a decoy: greyscale, nearly every row flat,
// the rows' averages spread, and many adjacent rows differing (see the constants)
func batcaveIsDecoy(img image.Image) bool {
	b := img.Bounds()
	var coloured, flat, jumps int
	var sumMeans, sumSquaredMeans float64
	prev := math.NaN()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		var sum, squares float64
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			red, green, blue := float64(r>>8), float64(g>>8), float64(bl>>8)
			if max(red, green, blue)-min(red, green, blue) > 2 {
				coloured++
			}
			luma := 0.299*red + 0.587*green + 0.114*blue
			sum += luma
			squares += luma * luma
		}
		width := float64(b.Dx())
		mean := sum / width
		if math.Sqrt(math.Max(0, squares/width-mean*mean)) <= batcaveFlatRowSD {
			flat++
		}
		if !math.IsNaN(prev) && math.Abs(mean-prev) > batcaveRowJumpLevel {
			jumps++
		}
		prev = mean
		sumMeans += mean
		sumSquaredMeans += mean * mean
	}

	rows := float64(b.Dy())
	meansMean := sumMeans / rows
	meansSD := math.Sqrt(math.Max(0, sumSquaredMeans/rows-meansMean*meansMean))
	pixels := float64(b.Dx()) * rows

	return float64(coloured) <= batcaveColouredMax*pixels &&
		float64(flat) >= batcaveFlatRows*rows &&
		meansSD >= batcaveRowMeansSD &&
		float64(jumps) >= batcaveRowJumps*(rows-1)
}

// fetchSeries fetches and caches the series info from the series page
func (b *Batcave) fetchSeries() (*batcaveSeries, error) {
	if b.series != nil {
		return b.series, nil
	}

	page, err := batcaveGet(b.URL)
	if err != nil {
		return nil, err
	}

	series := &batcaveSeries{}
	if err := batcaveData(page, batcaveSeriesDataRe, b.URL, series); err != nil {
		return nil, err
	}

	b.series = series

	return series, nil
}

// batcaveIssue returns the issue a title ends with, false when it names none
// or something follows the number ("#27 Special Edition", "#Annual 2026")
func batcaveIssue(title string) (float64, bool) {
	m := batcaveIssueRe.FindStringSubmatch(strings.TrimSpace(title))
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseFloat(m[1], 64)
	return n, err == nil
}

// batcaveNumbers numbers the listed chapters by their issues. An unnumbered one
// (a special, an annual, a TPB) takes the previous issue plus a hundredth per
// step, as globalcomix does, so it never shares a number with an issue.
func batcaveNumbers(chapters []batcaveSeriesChapter) map[int]float64 {
	ordered := make([]batcaveSeriesChapter, 0, len(chapters))
	for _, c := range chapters {
		if !c.Broken {
			ordered = append(ordered, c)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Posi < ordered[j].Posi })

	numbers := map[int]float64{}
	var previous float64
	var unnumbered int
	for _, c := range ordered {
		if n, ok := batcaveIssue(c.Title); ok {
			numbers[c.ID] = n
			previous, unnumbered = n, 0
			continue
		}
		unnumbered++
		numbers[c.ID] = previous + float64(unnumbered)/100
	}
	return numbers
}

// batcaveTrimTitle drops the series name a chapter title starts with (the
// series' own or an older "Name (1963)" one) and the site's "_" sorting prefix,
// so "Batman (2025-) _TPB 1" reads "TPB 1". A title that is only its issue
// number ("Batman (2025-) #1") becomes empty, as the label names it "Chapter 1".
// A title that would be left empty otherwise is kept whole.
func batcaveTrimTitle(title, series string) string {
	trimmed := strings.TrimSpace(title)
	rest := batcaveYearPrefixRe.ReplaceAllString(trimmed, "")
	if series != "" && strings.HasPrefix(trimmed, series) {
		rest = trimmed[len(series):]
	}
	rest = strings.TrimLeft(strings.TrimSpace(rest), "_ ")
	switch {
	case rest == "":
		return trimmed
	case batcaveIssueOnlyRe.MatchString(rest):
		return ""
	}
	return rest
}

// batcaveData decodes the JSON of a window.__DATA__ assignment matched by re
func batcaveData(page []byte, re *regexp.Regexp, uri string, v any) error {
	m := re.FindSubmatch(page)
	if m == nil {
		return fmt.Errorf("could not find the page data in %s", uri)
	}
	return json.Unmarshal(m[1], v)
}

// batcaveGet fetches a page past the guard. A 404 means the guard turned the
// request away, so the handshake runs again and the page is fetched once more.
func batcaveGet(uri string) ([]byte, error) {
	if err := authorizeBatcave(uri, false); err != nil {
		return nil, err
	}
	body, err := http.Get(http.RequestParams{URL: uri})
	var statusErr *http.StatusError
	if errors.As(err, &statusErr) && statusErr.Code == 404 {
		if err := authorizeBatcave(uri, true); err != nil {
			return nil, err
		}
		body, err = http.Get(http.RequestParams{URL: uri})
	}
	if err != nil {
		return nil, err
	}
	defer body.Close()

	return io.ReadAll(body)
}

// authorizeBatcave runs the guard's handshake for uri's origin once per TTL, or
// every time when force is set, so the session holds the trust cookie. A site
// that answers without the guard needs nothing.
func authorizeBatcave(uri string, force bool) error {
	u, err := url.Parse(uri)
	if err != nil {
		return err
	}
	origin := u.Scheme + "://" + u.Host

	batcaveMu.Lock()
	defer batcaveMu.Unlock()
	if at, ok := batcaveDone[origin]; ok && !force && time.Since(at) < batcaveAuthTTL {
		return nil
	}

	// the guard's 302 to /_c is followed, leaving its token in the session
	body, err := http.Get(http.RequestParams{URL: origin + "/", DisableRetry: true})
	if err == nil {
		body.Close()
		batcaveDone[origin] = time.Now()
		return nil
	}
	var statusErr *http.StatusError
	if !errors.As(err, &statusErr) || statusErr.Code != 404 {
		return err
	}

	token := http.SessionCookie(u.Hostname(), batcaveTokenCookie)
	if token == "" {
		return fmt.Errorf("no guard token from %s", origin)
	}
	nonce, hash := batcavePoW(token)
	body, err = http.Post(http.RequestParams{
		URL: origin + batcaveVerifyPath,
		Form: url.Values{
			"token":      {token},
			"mode":       {"modern"},
			"workTime":   {"300"},
			"iterations": {strconv.Itoa(nonce + 1)},
			"pow_nonce":  {strconv.Itoa(nonce)},
			"pow_hash":   {hash},
			"webdriver":  {"0"},
			"screen_w":   {"1920"},
			"screen_h":   {"1080"},
			"screen_cd":  {"24"},
			"nan":        {"0"},
			"dm":         {"8"},
		},
	})
	if err != nil {
		return fmt.Errorf("handshake with %s failed: %w", origin, err)
	}
	answer, _ := io.ReadAll(io.LimitReader(body, 64))
	body.Close()
	// "TS <sitekey>" is a demand for a Turnstile check, which can't be answered here
	switch answer := string(answer); {
	case strings.HasPrefix(answer, "OK "):
	case strings.HasPrefix(answer, "TS "):
		return fmt.Errorf("%s's guard asks for a Turnstile check, which the grabber can't solve", origin)
	default:
		return fmt.Errorf("%s's guard refused the handshake, answering %q", origin, answer)
	}
	batcaveDone[origin] = time.Now()

	return nil
}

// batcaveMinNonce is the first nonce tried. The guard refuses a proof with fewer
// than about 40 iterations (the site's own small-nonce proofs fail too), so the
// search starts past that.
const batcaveMinNonce = 64

// batcavePoW returns the first nonce from batcaveMinNonce on for which the hex
// sha256 of "token:nonce" starts with "00", and that hash
func batcavePoW(token string) (int, string) {
	for n := batcaveMinNonce; ; n++ {
		sum := sha256.Sum256([]byte(token + ":" + strconv.Itoa(n)))
		if hash := hex.EncodeToString(sum[:]); strings.HasPrefix(hash, "00") {
			return n, hash
		}
	}
}

// batcaveSeries is the series info in the series page's window.__DATA__
type batcaveSeries struct {
	NewsID   int                    `json:"news_id"`
	Title    string                 `json:"title"`
	Chapters []batcaveSeriesChapter `json:"chapters"`
}

type batcaveSeriesChapter struct {
	ID     int    `json:"id"`
	Posi   int    `json:"posi"`
	Title  string `json:"title"`
	Broken bool   `json:"broken"`
}

// batcaveReader is the reader page's window.__DATA__ subset: the proof's inputs
// and the ids the chapter API is called with
type batcaveReader struct {
	NewsID    int    `json:"news_id"`
	ChapterID int    `json:"chapter_id"`
	Rk        string `json:"rk"`
	Rv        int    `json:"rv"`
	Rp        string `json:"rp"`
}

// batcaveChapterData is the chapter API's answer
type batcaveChapterData struct {
	Success bool `json:"success"`
	Data    struct {
		Images []string `json:"images"`
		Pages  int      `json:"pages"`
	} `json:"data"`
}
