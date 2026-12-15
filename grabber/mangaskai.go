// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// Mangaskai is a grabber for mangaskai.com, formerly mangas-origines.fr. The
// Nuxt rebuild shows only the newest 40 chapters in the series page, the full
// list is in its __NUXT_DATA__ payload.
type Mangaskai struct {
	*Grabber
}

// NewMangaskai returns a new Mangaskai grabber
func NewMangaskai(g *Grabber) *Mangaskai {
	return &Mangaskai{Grabber: g}
}

// MangaskaiChapter is a chapter of mangaskai.com, from the series payload
type MangaskaiChapter struct {
	Chapter
	URL string
}

// mangaskaiPathRe matches a series or reader path and captures the series slug and the chapter slug
var mangaskaiPathRe = regexp.MustCompile(`^/manga/([^/?#]+)(?:/(chapitre-[^/?#]+))?/?$`)

// mangaskaiOldRe matches a series or chapter link on the former domain
var mangaskaiOldRe = regexp.MustCompile(`(?i)^https?://(?:www\.)?mangas-origines\.fr/oeuvre/([^/?#]+)`)

// mangaskaiOldURL rewrites a link on the former domain to the series on the new one, other URLs unchanged
func mangaskaiOldURL(rawURL string) string {
	if s := mangaskaiOldRe.FindStringSubmatch(rawURL); s != nil {
		return "https://mangaskai.com/manga/" + s[1] + "/"
	}
	return rawURL
}

// Test returns true if the URL is a series or reader page of mangaskai.com,
// matched by its Nuxt payload. The page is shared with the other markup
// testers, and only a /manga/ URL is fetched.
func (m *Mangaskai) Test() (bool, error) {
	// the old site's /oeuvre/ links name a series the new one serves under /manga/
	m.URL = mangaskaiOldURL(m.URL)
	u, err := url.Parse(m.URL)
	if err != nil || !mangaskaiPathRe.MatchString(u.Path) {
		return false, nil
	}
	body, err := m.identifyPage(m.URL)
	if err != nil {
		return false, nil
	}
	isSeries := strings.Contains(body, `"fiche-`) && strings.Contains(body, `"chapitres":`)
	isReader := strings.Contains(body, `alt="Planche `)
	return strings.Contains(body, `id="__NUXT_DATA__"`) && (isSeries || isReader), nil
}

// resolveSeriesURL rewrites a reader URL to its series URL. Series URLs are
// unchanged, apart from the trailing slash.
func (m *Mangaskai) resolveSeriesURL() {
	u, err := url.Parse(m.URL)
	if err != nil {
		return
	}
	if s := mangaskaiPathRe.FindStringSubmatch(u.Path); s != nil {
		m.URL = m.BaseUrl() + "/manga/" + s[1] + "/"
	}
}

// mangaskaiSeriesSlug returns the series slug of a series or reader URL, "" for any other
func mangaskaiSeriesSlug(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return submatch(mangaskaiPathRe, u.Path, 1)
}

// LinkedID is the Chapter.ID of the chapter a /manga/{slug}/chapitre-{n} link
// names, "" for a series link
func (m *Mangaskai) LinkedID() string {
	if s := mangaskaiPathRe.FindStringSubmatch(m.pastedURL().Path); s != nil && s[2] != "" {
		return "/manga/" + s[1] + "/" + s[2]
	}
	return ""
}

// mangaskaiPage fetches a page of the site, its body as text
func mangaskaiPage(rawURL, referer string) (string, error) {
	body, err := http.GetText(http.RequestParams{URL: rawURL, Referer: referer})
	if err != nil {
		return "", fmt.Errorf("mangaskai %s: %w", rawURL, err)
	}
	return body, nil
}

// FetchTitle returns the series title
func (m *Mangaskai) FetchTitle() (string, error) {
	m.resolveSeriesURL()
	body, err := mangaskaiPage(m.URL, m.BaseUrl()+"/")
	if err != nil {
		return "", err
	}
	payloadTitle, _, err := mangaskaiSeries(body, mangaskaiSeriesSlug(m.URL))
	if err != nil {
		return "", fmt.Errorf("mangaskai title %s: %w", m.URL, err)
	}

	title := sanitizeTitle(payloadTitle)
	if title == "" {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		if err != nil {
			return "", err
		}
		title = sanitizeTitle(doc.Find(`meta[property="og:title"]`).AttrOr("content", ""))
	}
	if title == "" {
		return "", fmt.Errorf("mangaskai title %s: no title on the page", m.URL)
	}
	return title, nil
}

// FetchChapters returns the chapters of the series payload, which lists all of
// them while the page shows the newest 40
func (m *Mangaskai) FetchChapters() (Filterables, []error) {
	m.resolveSeriesURL()
	seriesSlug := mangaskaiSeriesSlug(m.URL)
	if seriesSlug == "" {
		return nil, []error{fmt.Errorf("mangaskai chapters %s: not a series URL", m.URL)}
	}
	body, err := mangaskaiPage(m.URL, m.BaseUrl()+"/")
	if err != nil {
		return nil, []error{err}
	}
	_, rows, err := mangaskaiSeries(body, seriesSlug)
	if err != nil {
		return nil, []error{fmt.Errorf("mangaskai chapters %s: %w", m.URL, err)}
	}
	if len(rows) == 0 {
		return nil, []error{fmt.Errorf("mangaskai chapters %s: no chapters listed", m.URL)}
	}

	var chapters Filterables
	for _, row := range rows {
		id := "/manga/" + seriesSlug + "/" + row.slug
		chapter := Chapter{
			ID:       id,
			Title:    strings.TrimSpace(row.ext),
			Language: "fr",
			Label:    Label{Style: LabelNumbered},
		}
		if number, ok := parseChapterNumber(row.nom); ok {
			chapter.Number = number
		} else {
			// a one-shot or prologue has no number: listed unnumbered, its name as the title
			chapter.Label.Style = LabelUnnumbered
			if chapter.Title == "" {
				chapter.Title = strings.TrimSpace(row.nom)
			}
		}
		chapters = append(chapters, &MangaskaiChapter{
			Chapter: chapter,
			URL:     m.BaseUrl() + id + "/",
		})
	}

	return chapters, nil
}

// FetchChapter returns the pages of the reader. Its first three pages carry
// their image in src, the rest in data-u while src holds a placeholder.
func (m *Mangaskai) FetchChapter(f Filterable) (*Chapter, error) {
	chap, ok := f.(*MangaskaiChapter)
	if !ok {
		return nil, errors.New("invalid chapter type")
	}
	body, err := mangaskaiPage(chap.URL, m.BaseUrl()+"/")
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	reader, err := url.Parse(chap.URL)
	if err != nil {
		return nil, err
	}

	chapter := &Chapter{
		ID:       chap.ID,
		Title:    f.GetTitle(),
		Label:    labelOf(f),
		Number:   f.GetNumber(),
		Language: "fr",
	}
	doc.Find(`img[alt^="Planche "]`).Each(func(_ int, img *goquery.Selection) {
		src := strings.TrimSpace(img.AttrOr("data-u", ""))
		if src == "" {
			src = strings.TrimSpace(img.AttrOr("src", ""))
		}
		if src == "" || strings.HasPrefix(src, "data:") {
			return
		}
		link, err := reader.Parse(src)
		if err != nil {
			return
		}
		chapter.Pages = append(chapter.Pages, Page{Number: int64(len(chapter.Pages) + 1), URL: link.String()})
	})
	if len(chapter.Pages) == 0 {
		return nil, fmt.Errorf("chapter %s: no pages on the reader", chap.URL)
	}
	chapter.PagesCount = int64(len(chapter.Pages))

	return chapter, nil
}

// mangaskaiRow is a chapter row of the series payload
type mangaskaiRow struct {
	nom, ext, slug string
}

// mangaskaiPayload is the flat array of a Nuxt payload: every value inside an
// object or a list is an index into this array
type mangaskaiPayload []json.RawMessage

// mangaskaiObject is a payload object, each value an index into the payload
type mangaskaiObject map[string]int

// index returns the element at position i, checked against the payload's length
func (p mangaskaiPayload) index(i int) (json.RawMessage, error) {
	if i < 0 || i >= len(p) {
		return nil, fmt.Errorf("mangaskai payload: index %d outside %d values", i, len(p))
	}
	return p[i], nil
}

// ref decodes a raw value holding an index into the payload
func (p mangaskaiPayload) ref(raw json.RawMessage) (int, error) {
	var i int
	if err := json.Unmarshal(raw, &i); err != nil {
		return 0, fmt.Errorf("mangaskai payload: %s is not an index", raw)
	}
	return i, nil
}

// object returns the object at position i
func (p mangaskaiPayload) object(i int) (mangaskaiObject, error) {
	raw, err := p.index(i)
	if err != nil {
		return nil, err
	}
	var obj mangaskaiObject
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("mangaskai payload: value %d is not an object", i)
	}
	return obj, nil
}

// list returns the list at position i
func (p mangaskaiPayload) list(i int) ([]json.RawMessage, error) {
	raw, err := p.index(i)
	if err != nil {
		return nil, err
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("mangaskai payload: value %d is not a list", i)
	}
	return items, nil
}

// text returns the string at position i
func (p mangaskaiPayload) text(i int) (string, error) {
	raw, err := p.index(i)
	if err != nil {
		return "", err
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", fmt.Errorf("mangaskai payload: value %d is not a string", i)
	}
	return s, nil
}

// field returns the string a key of obj holds
func (p mangaskaiPayload) field(obj mangaskaiObject, key string) (string, error) {
	i, err := obj.get(key)
	if err != nil {
		return "", err
	}
	return p.text(i)
}

// get returns the index a key holds, an error when the object lacks it
func (o mangaskaiObject) get(key string) (int, error) {
	i, ok := o[key]
	if !ok {
		return 0, fmt.Errorf("mangaskai payload: no %q key", key)
	}
	return i, nil
}

// fiche returns the index of the series entry, keyed "fiche-{slug}". The URL's
// own slug is looked up first; the sorted prefix scan only covers a missing key.
func (o mangaskaiObject) fiche(slug string) (int, error) {
	if i, ok := o["fiche-"+slug]; ok {
		return i, nil
	}
	for _, key := range slices.Sorted(maps.Keys(o)) {
		if strings.HasPrefix(key, "fiche-") {
			return o[key], nil
		}
	}
	return 0, errors.New("mangaskai payload: no series entry")
}

// row reads a chapter row. A missing, null or non-string ext reads as "" (devalue
// writes null as a literal and undefined as -1), and a row whose object, nom or
// slug won't decode is an error for the caller to skip.
func (p mangaskaiPayload) row(ref json.RawMessage) (mangaskaiRow, error) {
	i, err := p.ref(ref)
	if err != nil {
		return mangaskaiRow{}, err
	}
	obj, err := p.object(i)
	if err != nil {
		return mangaskaiRow{}, err
	}
	var row mangaskaiRow
	if row.nom, err = p.field(obj, "nom"); err != nil {
		return mangaskaiRow{}, err
	}
	if row.slug, err = p.field(obj, "slug"); err != nil {
		return mangaskaiRow{}, err
	}
	if row.slug == "" {
		return mangaskaiRow{}, errors.New("mangaskai payload: row without a slug")
	}
	// field returns "" on any failure, which is the ext of a row without one
	row.ext, _ = p.field(obj, "ext")
	return row, nil
}

// mangaskaiSeries returns the title and the chapter rows of a series page,
// read from its __NUXT_DATA__ payload. The payload has cycles, so the walk
// follows the fixed path to the chapters rather than resolving every reference;
// only that path is an error, a malformed row is skipped.
func mangaskaiSeries(body, slug string) (string, []mangaskaiRow, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return "", nil, err
	}
	var p mangaskaiPayload
	if err := json.Unmarshal([]byte(doc.Find(`script[id="__NUXT_DATA__"]`).First().Text()), &p); err != nil {
		return "", nil, fmt.Errorf("mangaskai payload: %w", err)
	}

	// index 1 is {"data": i}, and i is ["ShallowReactive", j], j being the keys of the page
	page, err := p.object(1)
	if err != nil {
		return "", nil, err
	}
	dataIdx, err := page.get("data")
	if err != nil {
		return "", nil, err
	}
	wrapper, err := p.list(dataIdx)
	if err != nil {
		return "", nil, err
	}
	if len(wrapper) < 2 {
		return "", nil, errors.New("mangaskai payload: short data wrapper")
	}
	keysIdx, err := p.ref(wrapper[1])
	if err != nil {
		return "", nil, err
	}
	keys, err := p.object(keysIdx)
	if err != nil {
		return "", nil, err
	}
	ficheIdx, err := keys.fiche(slug)
	if err != nil {
		return "", nil, err
	}
	fiche, err := p.object(ficheIdx)
	if err != nil {
		return "", nil, err
	}
	seriesRefIdx, err := fiche.get("s")
	if err != nil {
		return "", nil, err
	}
	seriesObj, err := p.object(seriesRefIdx)
	if err != nil {
		return "", nil, err
	}
	titleIdx, err := seriesObj.get("t")
	if err != nil {
		return "", nil, err
	}
	title, err := p.text(titleIdx)
	if err != nil {
		return "", nil, err
	}

	chaptersIdx, err := seriesObj.get("chapitres")
	if err != nil {
		return "", nil, err
	}
	refs, err := p.list(chaptersIdx)
	if err != nil {
		return "", nil, err
	}
	var rows []mangaskaiRow
	for _, ref := range refs {
		row, err := p.row(ref)
		if err != nil {
			continue
		}
		rows = append(rows, row)
	}

	return title, rows, nil
}
