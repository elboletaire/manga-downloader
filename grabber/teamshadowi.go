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

	"github.com/elboletaire/manga-downloader/browser"
)

// Teamshadowi is a grabber for teamshadowi.org (formerly team-shadowi.com), a
// French Next.js App Router site whose data is streamed in `self.__next_f.push`
// chunks, not __NEXT_DATA__. The series payload already holds every chapter's
// page images, so no reader-page fetch is needed.
type Teamshadowi struct {
	*Grabber
	data *teamshadowiPublicData
}

// headless never passes its Cloudflare challenge, so skip the doomed probe
func init() {
	browser.RequireVisible("team-shadowi.com")
	browser.RequireVisible("teamshadowi.org")
}

func NewTeamshadowi(g *Grabber) *Teamshadowi {
	return &Teamshadowi{Grabber: g}
}

// TeamshadowiChapter represents a teamshadowi.org chapter. Its pages are
// already known from the series page fetch, so FetchChapter needs no
// further network call.
type TeamshadowiChapter struct {
	Chapter
}

// teamshadowiChapterRe matches reader URLs like /read/{slug}/{chapter}
var teamshadowiChapterRe = regexp.MustCompile(`(?i)^https?://(?:www\.)?team-?shadowi\.(?:com|org)/read/([^/?#]+)/`)

// teamshadowiHostRe matches the current domain and the old one, with or without the dash
var teamshadowiHostRe = regexp.MustCompile(`(?i)team-?shadowi\.(?:com|org)`)

// teamshadowiOldHostRe matches the retired team-shadowi.com host, which now shows a static "moved" page
var teamshadowiOldHostRe = regexp.MustCompile(`(?i)^(?:www\.)?team-shadowi\.com$`)

// teamshadowiSeriesRe captures the slug of a series URL, /series/{slug}
var teamshadowiSeriesRe = regexp.MustCompile(`/series/([^/?#]+)`)

// LinkedID returns the chapter a reader link (/read/{slug}/{n}) names, by its path
func (t *Teamshadowi) LinkedID() string {
	return t.pathLinkedID(t.URL)
}

// Test returns true if the URL is a teamshadowi.org or team-shadowi.com URL.
// Domain-matched because the site is browser-gated, so its markup can't be read without one.
func (t *Teamshadowi) Test() (bool, error) {
	if !teamshadowiHostRe.MatchString(t.URL) {
		return false, nil
	}

	// the old host is a static "moved" page, so point the URL at the new one
	u, err := url.Parse(t.URL)
	if err == nil && teamshadowiOldHostRe.MatchString(u.Hostname()) {
		u.Scheme = "https"
		u.Host = "www.teamshadowi.org"
		u.RawQuery = ""
		u.Fragment = ""
		t.URL = u.String()
	}

	return true, nil
}

// resolveSeriesURL rewrites a reader URL (/read/{slug}/...) to the series URL
// (/series/{slug}). No-op for series URLs.
func (t *Teamshadowi) resolveSeriesURL() {
	m := teamshadowiChapterRe.FindStringSubmatch(t.URL)
	if m == nil {
		return
	}
	u, err := url.Parse(t.URL)
	if err != nil {
		return
	}
	u.Path = "/series/" + m[1]
	u.RawQuery = ""
	u.Fragment = ""
	t.URL = u.String()
}

// FetchTitle fetches and returns the manga title
func (t *Teamshadowi) FetchTitle() (string, error) {
	t.resolveSeriesURL()
	data, err := t.fetchData()
	if err != nil {
		return "", err
	}

	return sanitizeTitle(data.Series.Title), nil
}

// FetchChapters returns the chapters of the manga, including their page
// images (already embedded in the series page payload)
func (t *Teamshadowi) FetchChapters() (Filterables, []error) {
	t.resolveSeriesURL()
	data, err := t.fetchData()
	if err != nil {
		return nil, []error{err}
	}

	slug := submatch(teamshadowiSeriesRe, t.URL, 1)
	chapters := make(Filterables, 0, len(data.Chapters))
	for _, c := range data.Chapters {
		number, err := strconv.ParseFloat(c.Number, 64)
		if err != nil {
			continue
		}

		pages := make([]Page, 0, len(c.ImagePaths))
		for i, url := range c.ImagePaths {
			pages = append(pages, Page{
				Number: int64(i + 1),
				URL:    url,
			})
		}

		chapters = append(chapters, &TeamshadowiChapter{
			Chapter{
				Number:     number,
				Title:      c.Title,
				PagesCount: int64(len(pages)),
				Pages:      pages,
				Language:   "en",
				Label:      Label{Style: LabelPrefixed, Number: c.Number},
				ID:         "/read/" + slug + "/" + c.Number,
			},
		})
	}

	return chapters, nil
}

// FetchChapter returns the chapter and its pages. The series page fetch
// (FetchChapters) already carried every chapter's full image list, so
// there's nothing left to fetch here.
func (t Teamshadowi) FetchChapter(f Filterable) (*Chapter, error) {
	tchap, ok := f.(*TeamshadowiChapter)
	if !ok {
		return nil, errors.New("invalid chapter type")
	}

	chapter := tchap.Chapter

	return &chapter, nil
}

// fetchData fetches and caches the series page's embedded JSON payload
// (title, chapters and each chapter's page images)
func (t *Teamshadowi) fetchData() (*teamshadowiPublicData, error) {
	if t.data != nil {
		return t.data, nil
	}

	// the site is behind a cloudflare challenge that plain HTTP gets a 403 on.
	// Wait for the series title: WaitVisible never matches a <script> tag.
	body, err := browser.GetHTML(t.URL, "main h1", 0)
	if err != nil {
		return nil, err
	}

	data, err := parseTeamshadowiPublicData(body)
	if err != nil {
		return nil, err
	}

	t.data = data

	return t.data, nil
}

// nextFPushRe matches the string literal argument of every
// `self.__next_f.push([1,"..."])` call in a Next.js App Router page: the
// site streams its rendered page (including all fetched data) as a series
// of these escaped JSON string chunks. Since inner quotes are always
// backslash-escaped, the first unescaped `"])` is guaranteed to be the
// real end of the string literal.
var nextFPushRe = regexp.MustCompile(`(?s)self\.__next_f\.push\(\[1,"(.*?)"\]\)`)

// nextFlightStream concatenates every `self.__next_f.push([1,"..."])` chunk
// of a Next.js App Router page back into the single RSC stream they encode.
// The payload of interest is regularly split across chunks, so it can only be
// searched once they're joined.
func nextFlightStream(html string) (string, error) {
	matches := nextFPushRe.FindAllStringSubmatch(html, -1)
	if len(matches) == 0 {
		return "", errors.New("no __next_f payload found in the page (is the URL a series page?)")
	}

	var stream strings.Builder
	for _, m := range matches {
		var chunk string
		// each captured group is a JSON-escaped string (Next.js serializes
		// it with JSON.stringify), so wrapping it back in quotes and
		// decoding it as a JSON string unescapes \", \\, \/, \n, \uXXXX...
		if err := json.Unmarshal([]byte(`"`+m[1]+`"`), &chunk); err != nil {
			continue
		}
		stream.WriteString(chunk)
	}

	return stream.String(), nil
}

// parseTeamshadowiPublicData extracts the `"publicData":{...}` JSON object
// embedded in the page's Next.js RSC stream and unmarshals it
func parseTeamshadowiPublicData(html string) (*teamshadowiPublicData, error) {
	stream, err := nextFlightStream(html)
	if err != nil {
		return nil, err
	}

	raw, err := extractBalancedJSON(stream, `"publicData":`)
	if err != nil {
		return nil, err
	}

	data := &teamshadowiPublicData{}
	if err := json.Unmarshal([]byte(raw), data); err != nil {
		return nil, err
	}

	return data, nil
}

// extractBalancedJSON finds the given key marker in s and returns the JSON
// object or array that follows it, matching delimiters while respecting
// quoted strings (the marker sits inside a much larger, non-JSON RSC stream,
// so a naive "find the last }" wouldn't work)
func extractBalancedJSON(s, marker string) (string, error) {
	idx := strings.Index(s, marker)
	if idx == -1 {
		return "", fmt.Errorf("marker %q not found in the page data", marker)
	}

	start := idx + len(marker)
	for start < len(s) && s[start] != '{' && s[start] != '[' {
		start++
	}
	if start >= len(s) {
		return "", fmt.Errorf("no JSON object found after marker %q", marker)
	}

	open, close := byte('{'), byte('}')
	if s[start] == '[' {
		open, close = '[', ']'
	}

	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return s[start : i+1], nil
			}
		}
	}

	return "", fmt.Errorf("unbalanced JSON object after marker %q", marker)
}

// teamshadowiPublicData is the JSON payload embedded in team-shadowi.com
// series pages
type teamshadowiPublicData struct {
	Series struct {
		Title string `json:"title"`
	} `json:"series"`
	Chapters []struct {
		Number     string   `json:"number"`
		Title      string   `json:"title"`
		ImagePaths []string `json:"image_paths"`
	} `json:"chapters"`
}
