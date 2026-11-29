// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/elboletaire/manga-downloader/http"
)

const (
	doujinDesuAppSecret = "dfdf72051dbfdc7d76889ebd31324e74"
	doujinDesuSalt      = "doujindesu-scrapers-cannot-read-this-super-secret-salt-2026-v2"
	doujinDesuBucketMs  = 3600000
)

// doujinDesuNow is overridden in tests to supply deterministic time buckets.
var doujinDesuNow = time.Now

var (
	doujinDesuURLRe    = regexp.MustCompile(`(?i)^https?://(?:www\.)?doujin\.desu\.xxx/(manga|reader)/([^/?#]+)`)
	doujinDesuMangaRe  = regexp.MustCompile(`/manga/([^/?#]+)`)
	doujinDesuReaderRe = regexp.MustCompile(`/reader/([^/?#]+)`)
)

// DoujinDesu is a grabber for doujin.desu.xxx. Both series pages (/manga/{slug})
// and reader pages (/reader/{uuid}) are served by a React SPA backed by JSON endpoints
// (/api/manga/{slug} and /api/chapters/{uuid}) whose payloads are wrapped in an
// hourly XOR-encoded _enc_resp_ envelope.
type DoujinDesu struct {
	*Grabber
	title string
	info  *doujinDesuManga
}

// NewDoujinDesu returns a new DoujinDesu site grabber.
func NewDoujinDesu(g *Grabber) *DoujinDesu {
	return &DoujinDesu{Grabber: g}
}

// DoujinDesuChapter represents a single chapter on doujin.desu.xxx.
type DoujinDesuChapter struct {
	Chapter
	Id string
}

type doujinDesuManga struct {
	ID         string                 `json:"id"`
	Title      string                 `json:"title"`
	Slug       string                 `json:"slug"`
	IsHoneypot bool                   `json:"is_honeypot"`
	Chapters   []doujinDesuAPIChapter `json:"chapters"`
}

type doujinDesuAPIChapter struct {
	ID            string      `json:"id"`
	ChapterNumber json.Number `json:"chapter_number"`
	Title         string      `json:"title"`
	IsHoneypot    bool        `json:"is_honeypot"`
}

type doujinDesuChapterDetail struct {
	ID          string   `json:"id"`
	MangaSlug   string   `json:"manga_slug"`
	ContentURLs []string `json:"content_urls"`
}

// Test reports whether d.URL is a doujin.desu.xxx series or reader URL.
func (d *DoujinDesu) Test() (bool, error) {
	return doujinDesuURLRe.MatchString(d.URL), nil
}

// resolveSeriesURL rewrites a reader URL (/reader/{id}) to its series URL (/manga/{slug}).
// Series URLs are left unchanged.
func (d *DoujinDesu) resolveSeriesURL() error {
	if doujinDesuMangaRe.MatchString(d.URL) {
		return nil
	}

	m := doujinDesuReaderRe.FindStringSubmatch(d.URL)
	if len(m) != 2 {
		return errSeriesNotFound(d.URL)
	}

	origURL := d.URL
	detail, err := d.fetchChapterData(m[1])
	if err != nil {
		return err
	}
	if strings.TrimSpace(detail.MangaSlug) == "" {
		return errSeriesNotFound(origURL)
	}

	u, err := url.Parse(d.URL)
	if err != nil {
		return err
	}
	u.Path = "/manga/" + detail.MangaSlug
	u.RawQuery = ""
	u.Fragment = ""
	d.URL = u.String()

	return nil
}

// FetchTitle fetches and returns the sanitized series title.
func (d *DoujinDesu) FetchTitle() (string, error) {
	if d.title != "" {
		return d.title, nil
	}

	if err := d.resolveSeriesURL(); err != nil {
		return "", err
	}

	info, err := d.mangaInfo()
	if err != nil {
		return "", err
	}

	d.title = sanitizeTitle(info.Title)
	return d.title, nil
}

// FetchChapters returns the series chapters, filtering out honeypot entries.
func (d *DoujinDesu) FetchChapters() (chapters Filterables, errs []error) {
	if err := d.resolveSeriesURL(); err != nil {
		return nil, []error{err}
	}

	info, err := d.mangaInfo()
	if err != nil {
		return nil, []error{err}
	}

	for _, c := range info.Chapters {
		// Normal chapters returned by /api/manga/{slug} omit is_honeypot
		// completely (the site strips traps from public listings and leaves
		// them in the sitemap); still guard defensively like the SPA's
		// is_honeypot !== true filter.
		if c.IsHoneypot {
			continue
		}

		num, err := strconv.ParseFloat(strings.TrimSpace(c.ChapterNumber.String()), 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("couldn't parse number %q for %s: %w", c.ChapterNumber.String(), c.ID, err))
			continue
		}

		listed := &DoujinDesuChapter{
			Chapter: Chapter{
				Number:   num,
				Title:    sanitizeTitle(c.Title),
				ID:       c.ID,
				Language: "id",
				Label:    Label{Style: LabelNumbered},
			},
			Id: c.ID,
		}
		chapters = append(chapters, listed)
	}

	return chapters, errs
}

// FetchChapter fetches the page image URLs for the specified chapter.
func (d *DoujinDesu) FetchChapter(f Filterable) (*Chapter, error) {
	chap := f.(*DoujinDesuChapter)

	detail, err := d.fetchChapterData(chap.Id)
	if err != nil {
		return nil, err
	}

	var pages []Page
	for _, raw := range detail.ContentURLs {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		pages = append(pages, Page{
			Number: int64(len(pages) + 1),
			URL:    u,
		})
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("%s: no pages found", ChapterLabel(chap))
	}

	return &Chapter{
		Title:      chap.GetTitle(),
		Label:      labelOf(chap),
		Number:     chap.GetNumber(),
		Language:   "id",
		ID:         chap.ID,
		Pages:      pages,
		PagesCount: int64(len(pages)),
	}, nil
}

func (d *DoujinDesu) mangaSlug() (string, error) {
	m := doujinDesuMangaRe.FindStringSubmatch(d.URL)
	if len(m) != 2 {
		return "", fmt.Errorf("could not find manga slug in url %s", d.URL)
	}
	return m[1], nil
}

func (d *DoujinDesu) mangaInfo() (*doujinDesuManga, error) {
	if d.info != nil {
		return d.info, nil
	}

	slug, err := d.mangaSlug()
	if err != nil {
		return nil, err
	}

	var info doujinDesuManga
	if err := d.getAPI("/api/manga/"+url.PathEscape(slug), &info); err != nil {
		return nil, err
	}
	if info.IsHoneypot {
		return nil, errors.New("doujin.desu.xxx marked this series as a honeypot")
	}

	d.info = &info
	return d.info, nil
}

func (d *DoujinDesu) fetchChapterData(id string) (*doujinDesuChapterDetail, error) {
	var detail doujinDesuChapterDetail
	if err := d.getAPI("/api/chapters/"+url.PathEscape(id), &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (d *DoujinDesu) getAPI(path string, out any) error {
	body, err := http.GetText(http.RequestParams{
		URL:     d.BaseUrl() + path,
		Referer: d.URL,
		Accept:  "application/json",
		Headers: map[string]string{
			"X-App-Secret": doujinDesuAppSecret,
		},
	})
	if err != nil {
		return err
	}

	return doujinDesuDecodeBody([]byte(body), out)
}

func doujinDesuDecodeBody(raw []byte, out any) error {
	var env struct {
		EncResp string `json:"_enc_resp_"`
	}
	if err := json.Unmarshal(raw, &env); err == nil && env.EncResp != "" {
		decoded, err := doujinDesuDecrypt(env.EncResp, doujinDesuNow())
		if err != nil {
			return err
		}
		return json.Unmarshal(decoded, out)
	}
	return json.Unmarshal(raw, out)
}

// doujinDesuDecrypt decodes the hex-encoded XOR stream produced by the site API,
// trying the current, previous, and next hourly key buckets.
func doujinDesuDecrypt(hexPayload string, now time.Time) ([]byte, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(hexPayload))
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, errors.New("empty doujin.desu.xxx encrypted payload")
	}

	bucket := now.UnixMilli() / doujinDesuBucketMs
	for _, b := range []int64{bucket, bucket - 1, bucket + 1} {
		key := doujinDesuKey(b)
		buf := make([]byte, len(raw))
		l := 42
		klen := len(key)
		for m, g := range raw {
			f := int(key[m%klen])
			v := (int(g) ^ f ^ (m * 13) ^ l) & 0xff
			buf[m] = byte(v)
			l = (l + int(g)) % 256
		}

		// decodeURIComponent preserves '+' whereas url.QueryUnescape maps it to space.
		unescaped, err := url.PathUnescape(string(buf))
		if err != nil {
			continue
		}
		trimmed := bytes.TrimSpace([]byte(unescaped))
		if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid(trimmed) {
			return trimmed, nil
		}
	}

	return nil, errors.New("failed to decode doujin.desu.xxx API response")
}

// doujinDesuKey mirrors the site bundle's hourly key derivation (32-bit signed hash + LCG).
func doujinDesuKey(bucket int64) string {
	s := fmt.Sprintf("%s_%d", doujinDesuSalt, bucket)
	var h int32
	for i := 0; i < len(s); i++ {
		h = (h<<5 - h) + int32(s[i])
	}
	seed := int64(h)
	if seed < 0 {
		seed = -seed
	}
	if seed == 0 {
		seed = 123456789
	}

	c := uint64(seed)
	var key [32]byte
	for i := 0; i < 32; i++ {
		c = (c*1664525 + 1013904223) % 4294967296
		key[i] = byte(33 + c%93)
	}
	return string(key[:])
}
