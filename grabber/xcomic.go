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

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
	"github.com/elboletaire/manga-downloader/notice"
)

// Xcomic is a grabber for xcomic.me, a Qwik site. A source is one scanlation
// of a title in one language, and its listing is paginated with ?page=N. A title
// link belongs to XcomicTitle.
type Xcomic struct {
	*Grabber
}

// NewXcomic returns a new Xcomic grabber
func NewXcomic(g *Grabber) *Xcomic {
	return &Xcomic{Grabber: g}
}

// XcomicChapter is a chapter of xcomic.me, listed by its token
type XcomicChapter struct {
	Chapter
}

// xcomicPathRe matches a source, chapter or title path and captures its slug or token
var xcomicPathRe = regexp.MustCompile(`^/(?:source|chapter|title)/([^/?#]+)/?$`)

// xcomicChapterRe matches a chapter path and captures its token
var xcomicChapterRe = regexp.MustCompile(`^/chapter/([^/?#]+)/?$`)

// xcomicLabelRe reads a row's link text, "Volume 10 Chapter 83" or "Vol.2 Ch.12"
var xcomicLabelRe = regexp.MustCompile(`^(?:Vol(?:ume)?\.?\s*(\d+)\s+)?Ch(?:apter)?\.?\s*(\d+(?:\.\d+)?)$`)

// xcomicRestatedRe matches the number and volume a row's title restates
var xcomicRestatedRe = regexp.MustCompile(`^Chapter [0-9.]+(?: - Volume \d+)?`)

// xcomicTagsRe matches the scanlator tags ending a row's title, "(1r0n)", "[1r0n]", "{pre}":
// a bracket group with a letter and no space, so "(2)" or "(Part 2)" stays in the title
var xcomicTagsRe = regexp.MustCompile(`(?:\s*[(\[{][^\s()\[\]{}]*\pL[^\s()\[\]{}]*[)\]}])+\s*$`)

// xcomicTotalRe reads the series' own chapter count from "Chapters 281", and
// xcomicItemsRe the listing's row count from "Showing 1 to 198 of 281 items"
var (
	xcomicTotalRe = regexp.MustCompile(`Chapters ([\d,.\s]+)`)
	xcomicItemsRe = regexp.MustCompile(`of ([\d,.\s]+) items`)
)

// xcomicCount parses a count that may carry thousands separators
func xcomicCount(text string) (int, error) {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, text)
	return strconv.Atoi(digits)
}

// Test returns true if the URL is a source or chapter page of xcomic.me, matched
// by its Qwik state. Title pages are XcomicTitle's, so a /title/ path isn't fetched.
func (x *Xcomic) Test() (bool, error) {
	u, err := url.Parse(x.URL)
	if err != nil || strings.HasPrefix(u.Path, "/title/") || !xcomicPathRe.MatchString(u.Path) {
		return false, nil
	}
	body, err := x.identifyPage(x.URL)
	if err != nil {
		return false, nil
	}
	if !strings.Contains(body, `<script type="qwik/state"`) {
		return false, nil
	}
	return strings.Contains(body, `id="chapters"`) || strings.Contains(body, `"imageUrls"`), nil
}

// resolveSeriesURL moves a chapter URL to its source, read from the chapter
// page's "Back to Comic" link. A title lists several languages, so it's refused.
func (x *Xcomic) resolveSeriesURL() error {
	u, err := url.Parse(x.URL)
	if err != nil {
		return err
	}
	if strings.HasPrefix(u.Path, "/title/") {
		return fmt.Errorf("xcomic %s: a title lists its sources in several languages, paste one of its /source/ links", x.URL)
	}
	if s := submatch(xcomicPathRe, u.Path, 1); s != "" && strings.HasPrefix(u.Path, "/source/") {
		x.URL = x.BaseUrl() + "/source/" + s
		return nil
	}
	if !strings.HasPrefix(u.Path, "/chapter/") {
		return errSeriesNotFound(x.URL)
	}
	body, err := http.GetText(http.RequestParams{URL: x.URL, Referer: x.BaseUrl() + "/"})
	if err != nil {
		return fmt.Errorf("xcomic %s: %w", x.URL, err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return err
	}
	href := doc.Find(`a[href^="/source/"]`).First().AttrOr("href", "")
	if !strings.HasPrefix(href, "/source/") {
		return errSeriesNotFound(x.URL)
	}
	x.URL = x.BaseUrl() + href
	return nil
}

// LinkedID is the Chapter.ID of the chapter a /chapter/{token} link names, "" otherwise
func (x *Xcomic) LinkedID() string {
	return submatch(xcomicChapterRe, x.pastedURL().Path, 1)
}

// xcomicPage fetches a page of the site, its body as text
func xcomicPage(rawURL, referer string) (string, error) {
	body, err := http.GetText(http.RequestParams{URL: rawURL, Referer: referer})
	if err != nil {
		return "", fmt.Errorf("xcomic %s: %w", rawURL, err)
	}
	return body, nil
}

// FetchTitle returns the title, the page's <title> before " :: "
func (x *Xcomic) FetchTitle() (string, error) {
	if err := x.resolveSeriesURL(); err != nil {
		return "", err
	}
	body, err := xcomicPage(x.URL, x.BaseUrl()+"/")
	if err != nil {
		return "", err
	}
	return xcomicPageTitle(body, x.URL)
}

// xcomicPageTitle returns the title of a page, its <title> before " :: "
func xcomicPageTitle(body, pageURL string) (string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return "", err
	}
	title, _, _ := strings.Cut(doc.Find("title").Text(), " :: ")
	title = sanitizeTitle(title)
	if title == "" {
		return "", fmt.Errorf("xcomic title %s: no title on the page", pageURL)
	}
	return title, nil
}

// xcomicRow is a chapter row of a listing page
type xcomicRow struct {
	token  string
	volume int
	number float64
	title  string
}

// xcomicRows reads the chapter rows of a listing page, in the order shown
func xcomicRows(doc *goquery.Document) ([]xcomicRow, error) {
	var rows []xcomicRow
	var err error
	doc.Find(`a[href^="/chapter/"]`).EachWithBreak(func(_ int, a *goquery.Selection) bool {
		token := strings.TrimPrefix(a.AttrOr("href", ""), "/chapter/")
		m := xcomicLabelRe.FindStringSubmatch(strings.TrimSpace(a.Text()))
		if m == nil {
			err = fmt.Errorf("xcomic chapter %s: no number in %q", token, a.Text())
			return false
		}
		row := xcomicRow{token: token, title: xcomicTitle(a.Next().Text())}
		row.volume, _ = strconv.Atoi(m[1])
		row.number, _ = strconv.ParseFloat(m[2], 64)
		rows = append(rows, row)
		return true
	})
	return rows, err
}

// xcomicTitle returns a row's title from its span, which restates the number
// and volume and may end with a scanlator tag, as "Chapter 83 - Volume 10 (1r0n)"
func xcomicTitle(span string) string {
	title := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(span), ":"))
	restated := xcomicRestatedRe.FindString(title)
	if restated == "" {
		return title
	}
	rest := xcomicTagsRe.ReplaceAllString(title[len(restated):], "")
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), "-"))
}

// FetchChapters returns the chapters of every listing page of the source
func (x *Xcomic) FetchChapters() (Filterables, []error) {
	if err := x.resolveSeriesURL(); err != nil {
		return nil, []error{err}
	}

	return x.listChapters(x.URL)
}

// listChapters returns the chapters of every listing page of sourceURL. The site
// counts its chapters by number, so the listing must hold that many distinct ones.
func (x *Xcomic) listChapters(sourceURL string) (Filterables, []error) {
	var rows []xcomicRow
	seen := map[string]bool{}
	total, items := -1, -1
	for page := 1; ; page++ {
		body, err := xcomicPage(fmt.Sprintf("%s?page=%d", sourceURL, page), x.BaseUrl()+"/")
		if err != nil {
			return nil, []error{err}
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		if err != nil {
			return nil, []error{err}
		}
		if total < 0 {
			if m := xcomicTotalRe.FindStringSubmatch(doc.Find("#chapters").Text()); m != nil {
				total, _ = xcomicCount(m[1])
			}
			if m := xcomicItemsRe.FindStringSubmatch(doc.Text()); m != nil {
				items, _ = xcomicCount(m[1])
			}
			if total < 0 && items < 0 {
				return nil, []error{fmt.Errorf("xcomic chapters %s: no chapter count on the page", sourceURL)}
			}
		}
		pageRows, err := xcomicRows(doc)
		if err != nil {
			return nil, []error{err}
		}
		fresh := 0
		for _, row := range pageRows {
			if seen[row.token] {
				continue
			}
			seen[row.token] = true
			rows = append(rows, row)
			fresh++
		}
		// an empty page ends the walk, and so does one with nothing new
		if fresh == 0 {
			break
		}
	}

	// the listing's own row count is the check; the distinct numbers are the fallback
	if items >= 0 {
		if len(rows) != items {
			return nil, []error{fmt.Errorf("xcomic chapters %s: listed %d chapters, the site lists %d", sourceURL, len(rows), items)}
		}
	} else {
		numbers := map[float64]bool{}
		for _, row := range rows {
			numbers[row.number] = true
		}
		if len(numbers) != total {
			return nil, []error{fmt.Errorf("xcomic chapters %s: listed %d chapters, the site counts %d", sourceURL, len(numbers), total)}
		}
	}

	var chapters Filterables
	for _, row := range rows {
		chapters = append(chapters, &XcomicChapter{Chapter: Chapter{
			ID:     row.token,
			Title:  row.title,
			Number: row.number,
			Volume: row.volume,
			Label:  Label{Style: LabelNumbered},
		}})
	}
	return chapters, nil
}

// FetchChapter returns the pages of the chapter, from the URLs its Qwik state lists
func (x *Xcomic) FetchChapter(f Filterable) (*Chapter, error) {
	chap, ok := f.(*XcomicChapter)
	if !ok {
		return nil, errors.New("invalid chapter type")
	}
	chapterURL := x.BaseUrl() + "/chapter/" + chap.ID
	body, err := xcomicPage(chapterURL, x.BaseUrl()+"/")
	if err != nil {
		return nil, err
	}
	urls, err := xcomicPageURLs(body)
	if err != nil {
		return nil, fmt.Errorf("chapter %s: %w", chapterURL, err)
	}

	chapter := &Chapter{
		ID:     chap.ID,
		Title:  f.GetTitle(),
		Label:  labelOf(f),
		Number: f.GetNumber(),
		Volume: chap.Volume,
	}
	for i, u := range urls {
		chapter.Pages = append(chapter.Pages, Page{Number: int64(i + 1), URL: u})
	}
	chapter.PagesCount = int64(len(chapter.Pages))
	return chapter, nil
}

// xcomicPageURLs reads the page URLs of a chapter page's Qwik state, following
// the references a repeated value is stored as
func xcomicPageURLs(body string) ([]string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	var root []any
	if err := json.Unmarshal([]byte(doc.Find(`script[type="qwik/state"]`).First().Text()), &root); err != nil {
		return nil, fmt.Errorf("xcomic state: %w", err)
	}
	pairs := xcomicImageUrls(root)
	if pairs == nil {
		return nil, errors.New("xcomic state: no imageUrls")
	}
	if len(pairs)%2 != 0 {
		return nil, errors.New("xcomic state: imageUrls is not a list of pairs")
	}

	state := xcomicState(root)
	var urls []string
	for i := 0; i < len(pairs)/2; i++ {
		tag, value, err := xcomicPair(pairs, i)
		if err != nil {
			return nil, fmt.Errorf("xcomic state: page %d: %w", i+1, err)
		}
		resolved, err := state.decode(tag, value, 0)
		if err != nil {
			return nil, fmt.Errorf("xcomic state: page %d: %w", i+1, err)
		}
		u, ok := resolved.(string)
		if !ok || !strings.HasPrefix(u, "https://") {
			return nil, fmt.Errorf("xcomic state: page %d is not a URL", i+1)
		}
		urls = append(urls, u)
	}
	if len(urls) == 0 {
		return nil, errors.New("xcomic state: imageUrls is empty")
	}
	return urls, nil
}

// xcomicState is a Qwik state, its root a flat list read as (tag, value) pairs
type xcomicState []any

// xcomicMaxRefDepth bounds the references a value may chain through, so a
// reference cycle in a broken page fails instead of recursing forever
const xcomicMaxRefDepth = 32

// xcomicPair returns pair i of a flat list of (tag, value) pairs
func xcomicPair(flat []any, i int) (float64, any, error) {
	if i < 0 || 2*i+1 >= len(flat) {
		return 0, nil, fmt.Errorf("pair %d outside %d pairs", i, len(flat)/2)
	}
	tag, ok := flat[2*i].(float64)
	if !ok {
		return 0, nil, fmt.Errorf("pair %d has no tag", i)
	}
	return tag, flat[2*i+1], nil
}

// decode returns the value of a pair. Literals (tags 0 and 3) come back as they
// are, containers (tags 4, 5 and 35) as their flat list, and a reference (tag 1)
// as the value its path names.
func (s xcomicState) decode(tag float64, value any, depth int) (any, error) {
	if depth > xcomicMaxRefDepth {
		return nil, errors.New("references nest too deep")
	}
	switch tag {
	case 0, 3:
		return value, nil
	case 1:
		// a root pair holds its path as a string, while a reference nested in a
		// container is the bare number of a root pair
		switch ref := value.(type) {
		case string:
			return s.resolve(ref, depth+1)
		case float64:
			return s.resolve(strconv.FormatFloat(ref, 'f', -1, 64), depth+1)
		}
		return nil, errors.New("reference without a path or index")
	case 4, 5, 35:
		flat, ok := value.([]any)
		if !ok {
			return nil, fmt.Errorf("container tag %v holds no list", tag)
		}
		return flat, nil
	}
	return nil, fmt.Errorf("unsupported tag %v", tag)
}

// resolve follows a reference path: its first index is a pair of the root, and
// each later one a pair of the container the path has reached
func (s xcomicState) resolve(path string, depth int) (any, error) {
	var cur any
	for n, field := range strings.Fields(path) {
		i, err := strconv.Atoi(field)
		if err != nil {
			return nil, fmt.Errorf("reference %q: %w", path, err)
		}
		flat := []any(s)
		if n > 0 {
			container, ok := cur.([]any)
			if !ok {
				return nil, fmt.Errorf("reference %q indexes a literal", path)
			}
			flat = container
		}
		tag, value, err := xcomicPair(flat, i)
		if err != nil {
			return nil, fmt.Errorf("reference %q: %w", path, err)
		}
		if cur, err = s.decode(tag, value, depth); err != nil {
			return nil, err
		}
	}
	if cur == nil {
		return nil, fmt.Errorf("reference %q is empty", path)
	}
	return cur, nil
}

// xcomicImageUrls returns the (tag, value) pairs after the "imageUrls" key of
// the state, nil when there is none
func xcomicImageUrls(node []any) []any {
	for i := 0; i+2 < len(node); i++ {
		if key, _ := node[i].(string); key == "imageUrls" {
			if kind, _ := node[i+1].(float64); kind == 4 {
				pairs, _ := node[i+2].([]any)
				return pairs
			}
		}
	}
	for _, item := range node {
		if list, ok := item.([]any); ok {
			if pairs := xcomicImageUrls(list); pairs != nil {
				return pairs
			}
		}
	}
	return nil
}

// XcomicTitle is a grabber for a title link of xcomic.me or comik.to
// (/title/{slug}). The title page lists every source of the title, and one of
// them is loaded: the language's source with the most distinct chapter numbers.
type XcomicTitle struct {
	*Xcomic
	// body is the title page, read by Test or fetched by page
	body string
	// sources are the sources of the page, parsed once by page
	sources    []xcomicSource
	sourcesErr error
	parsed     bool
	// kept is the #token a library pinned (KeepSource) and keptScanlator the
	// --scanlator value it was pinned under; taken is the #token Source reports
	kept, keptScanlator, taken string
}

// NewXcomicTitle returns a new XcomicTitle grabber
func NewXcomicTitle(g *Grabber) *XcomicTitle {
	return &XcomicTitle{Xcomic: NewXcomic(g)}
}

// xcomicSource is one source of a title, as the title page's state lists it
type xcomicSource struct {
	token    string
	group    string
	language string
	// rows are the source's listing rows, numbers its distinct chapter numbers
	rows    int
	numbers int
}

// xcomicChoice is the source pick takes: the one it chose, whether that's the kept
// one, the candidates it chose from and the sources of the language
type xcomicChoice struct {
	source     *xcomicSource
	kept       bool
	candidates []xcomicSource
	language   []xcomicSource
}

// xcomicSourcesRe reads the "Sources N" count of the title page's heading
var xcomicSourcesRe = regexp.MustCompile(`<h2[^>]*>\s*Sources ([\d,.]+)\s*</h2>`)

// xcomicBracketRe matches the "[Group]" a source's name may end with
var xcomicBracketRe = regexp.MustCompile(`\[([^\[\]]+)\]\s*$`)

// Test returns true if the URL is a title page of xcomic.me or comik.to. Any
// other path is never fetched.
func (x *XcomicTitle) Test() (bool, error) {
	u, err := url.Parse(x.URL)
	if err != nil || !strings.HasPrefix(u.Path, "/title/") || !xcomicPathRe.MatchString(u.Path) {
		return false, nil
	}
	body, err := x.identifyPage(x.URL)
	if err != nil {
		return false, nil
	}
	if !strings.Contains(body, `<script type="qwik/state"`) || !strings.Contains(body, `href="/source/`) {
		return false, nil
	}
	x.body = body

	return true, nil
}

// page returns the sources of the title page, which is fetched once unless Test read it
func (x *XcomicTitle) page() ([]xcomicSource, error) {
	if x.parsed {
		return x.sources, x.sourcesErr
	}
	x.parsed = true
	if x.body == "" {
		x.body, x.sourcesErr = xcomicPage(x.URL, x.BaseUrl()+"/")
	}
	if x.sourcesErr == nil {
		x.sources, x.sourcesErr = xcomicSources(x.body)
	}

	return x.sources, x.sourcesErr
}

// xcomicSources reads the sources of a title page from its Qwik state, in page order
func xcomicSources(body string) ([]xcomicSource, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	var root []any
	if err := json.Unmarshal([]byte(doc.Find(`script[type="qwik/state"]`).First().Text()), &root); err != nil {
		return nil, fmt.Errorf("xcomic title state: %w", err)
	}
	state := xcomicState(root)

	var sources []xcomicSource
	seen := map[string]bool{}
	var walk func(list []any)
	walk = func(list []any) {
		if src, ok := xcomicSourceOf(state, list); ok && !seen[src.token] {
			seen[src.token] = true
			sources = append(sources, src)
		}
		for _, item := range list {
			if nested, ok := item.([]any); ok {
				walk(nested)
			}
		}
	}
	walk(root)

	if len(sources) == 0 {
		return nil, errors.New("xcomic title: no sources in the page's state")
	}
	m := xcomicSourcesRe.FindStringSubmatch(body)
	if m == nil {
		return nil, errors.New("xcomic title: no source count on the page")
	}
	if want, _ := xcomicCount(m[1]); want != len(sources) {
		return nil, fmt.Errorf("xcomic title: the page counts %d sources, its state lists %d", want, len(sources))
	}

	return sources, nil
}

// xcomicSourceOf reads a list as a Qwik object, a flat list of key and value
// pairs each as a tag and a value, and returns it as a source when it has a
// /source/ urlPath and a language. An entry that doesn't decode is skipped.
func xcomicSourceOf(state xcomicState, list []any) (xcomicSource, bool) {
	if len(list) < 8 || len(list)%4 != 0 {
		return xcomicSource{}, false
	}
	fields := map[string]any{}
	for j := 0; j < len(list); j += 4 {
		keyTag, okKey := list[j].(float64)
		valueTag, okValue := list[j+2].(float64)
		if !okKey || !okValue {
			return xcomicSource{}, false
		}
		key, err := state.decode(keyTag, list[j+1], 0)
		if err != nil {
			continue
		}
		name, isName := key.(string)
		if !isName {
			continue
		}
		if value, err := state.decode(valueTag, list[j+3], 0); err == nil {
			fields[name] = value
		}
	}

	token, found := strings.CutPrefix(xcomicText(fields["urlPath"]), "/source/")
	language := strings.ToLower(strings.ReplaceAll(xcomicText(fields["translatedLanguage"]), "_", "-"))
	if !found || token == "" || language == "" {
		return xcomicSource{}, false
	}

	// the group badge is the source's own; a src-site: badge is internal, so the
	// "[Group]" a source's name may end with stands in for it
	group := xcomicText(fields["subName"])
	if group == "" || strings.HasPrefix(group, "src-site:") {
		group = ""
		if m := xcomicBracketRe.FindStringSubmatch(xcomicText(fields["name"])); m != nil {
			group = strings.TrimSpace(m[1])
		}
	}

	return xcomicSource{
		token:    token,
		group:    group,
		language: language,
		rows:     xcomicNumber(fields["chaps_normal"]),
		numbers:  xcomicNumber(fields["chaNums_count"]),
	}, true
}

// xcomicText reads a Qwik value as text, "" when it isn't one. Qwik stores the
// string "id" as the constant 20, so the number 20 reads as "id".
func xcomicText(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case float64:
		if v == 20 {
			return "id"
		}
	}

	return ""
}

// xcomicNumber reads a Qwik value as a count, 0 when it isn't a number
func xcomicNumber(value any) int {
	n, _ := value.(float64)

	return int(n)
}

// xcomicLongest returns the source with the most distinct chapter numbers, the
// first of them on a tie. It needs at least one source.
func xcomicLongest(sources []xcomicSource) *xcomicSource {
	best := &sources[0]
	for i := range sources {
		if sources[i].numbers > best.numbers {
			best = &sources[i]
		}
	}

	return best
}

// xcomicInLanguage returns the sources in one language
func xcomicInLanguage(sources []xcomicSource, language string) []xcomicSource {
	var found []xcomicSource
	for _, s := range sources {
		if s.language == language {
			found = append(found, s)
		}
	}

	return found
}

// xcomicLanguages returns the languages of the sources, in page order
func xcomicLanguages(sources []xcomicSource) []string {
	languages := make([]string, 0, len(sources))
	for _, s := range sources {
		languages = append(languages, s.language)
	}

	return uniqueValues(languages)
}

// xcomicDefaultLanguage is English when the title has it, else the language of its longest source
func xcomicDefaultLanguage(sources []xcomicSource) string {
	if len(xcomicInLanguage(sources, "en")) > 0 {
		return "en"
	}

	return xcomicLongest(sources).language
}

// xcomicScanlator is the value that names a source: its group, else its #token
func xcomicScanlator(s xcomicSource) string {
	if s.group != "" {
		return s.group
	}

	return "#" + s.token
}

// xcomicScanlators returns the value of each group and ungrouped source, a group
// once whatever its case, in page order
func xcomicScanlators(sources []xcomicSource) []string {
	var values []string
	seen := map[string]bool{}
	for _, s := range sources {
		v := xcomicScanlator(s)
		if key := strings.ToLower(v); !seen[key] {
			seen[key] = true
			values = append(values, v)
		}
	}

	return values
}

// xcomicMatching returns the sources a --scanlator value names
func xcomicMatching(sources []xcomicSource, scanlator string) []xcomicSource {
	var matches []xcomicSource
	for _, s := range sources {
		if xcomicSelects(s, scanlator) {
			matches = append(matches, s)
		}
	}

	return matches
}

// xcomicSelects reports whether a --scanlator value takes a source: a #token, a
// group ignoring case, or any source for the default
func xcomicSelects(s xcomicSource, scanlator string) bool {
	if xcomicDefaultScanlator(scanlator) {
		return true
	}
	if token, isToken := strings.CutPrefix(scanlator, "#"); isToken {
		return s.token == token
	}

	return strings.EqualFold(s.group, scanlator)
}

// xcomicDefaultScanlator reports whether a --scanlator value takes the default source
func xcomicDefaultScanlator(scanlator string) bool {
	return scanlator == "" || strings.EqualFold(scanlator, FilterAll)
}

// xcomicGroup is the group a listed chapter of a title link carries: the source's
// group, else its #token, so file names tell the sources apart. A #token scanlator
// adds the token to the group, since the person named that source.
func xcomicGroup(s xcomicSource, scanlator string) string {
	if s.group == "" {
		return "#" + s.token
	}
	if strings.HasPrefix(scanlator, "#") {
		return s.group + " #" + s.token
	}

	return s.group
}

// xcomicDescribe names a source for a notice, "#token (Group, 378 chapters)"
func xcomicDescribe(s xcomicSource) string {
	if s.group == "" {
		return fmt.Sprintf("#%s (%d chapters)", s.token, s.numbers)
	}

	return fmt.Sprintf("#%s (%s, %d chapters)", s.token, s.group, s.numbers)
}

// pick chooses the source the settings name, or the kept one while the settings
// still select it. A kept source that's gone from the page is an error while the
// scanlator is the one it was pinned under, and otherwise a fresh pick. A language
// the title lacks, or a scanlator no source of it has, is an UnavailableFilterError.
func (x *XcomicTitle) pick() (xcomicChoice, error) {
	sources, err := x.page()
	if err != nil {
		return xcomicChoice{}, err
	}
	scanlator := strings.TrimSpace(x.Settings.Scanlator)
	token, _ := strings.CutPrefix(x.kept, "#")
	kept := xcomicByToken(sources, token)
	keptSelected := kept != nil && xcomicSelects(*kept, scanlator)

	language := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(x.Settings.Language), "_", "-"))
	if language == "" || language == FilterAll {
		language = xcomicDefaultLanguage(sources)
		// a title that gained English keeps the kept source in its own language
		if keptSelected {
			language = kept.language
		}
	}
	inLanguage := xcomicInLanguage(sources, language)
	if len(inLanguage) == 0 {
		return xcomicChoice{}, &UnavailableFilterError{Filter: "language", Value: x.Settings.Language, Available: xcomicLanguages(sources)}
	}

	candidates := inLanguage
	if !xcomicDefaultScanlator(scanlator) {
		candidates = xcomicMatching(inLanguage, scanlator)
	}
	if x.kept != "" {
		if s := xcomicByToken(candidates, token); s != nil {
			return xcomicChoice{source: s, kept: true, candidates: candidates, language: inLanguage}, nil
		}
		if strings.EqualFold(scanlator, strings.TrimSpace(x.keptScanlator)) {
			return xcomicChoice{language: inLanguage}, xcomicGone(x.kept, scanlator, xcomicScanlators(inLanguage))
		}
	}
	if len(candidates) == 0 {
		return xcomicChoice{language: inLanguage}, &UnavailableFilterError{Filter: "scanlator", Value: x.Settings.Scanlator, Available: xcomicScanlators(inLanguage)}
	}

	return xcomicChoice{source: xcomicLongest(candidates), candidates: candidates, language: inLanguage}, nil
}

// xcomicGone is the error for a kept source missing from the page under the scanlator
// it was pinned with. Its advice names a group or #token, and "all" only when unset.
func xcomicGone(kept, scanlator string, options []string) error {
	advice := fmt.Sprintf("set scanlator to a group or #token of its sources (%s)", strings.Join(options, ", "))
	if !strings.EqualFold(scanlator, FilterAll) {
		advice += `, or to "all" for the longest`
	}

	return fmt.Errorf("xcomic: source %s, which this library follows, is no longer on the title's page; %s", kept, advice)
}

// xcomicByToken returns the source with a token, nil when there is none
func xcomicByToken(sources []xcomicSource, token string) *xcomicSource {
	if token == "" {
		return nil
	}
	for i := range sources {
		if sources[i].token == token {
			return &sources[i]
		}
	}

	return nil
}

// KeepSource names the #token of the source an earlier update of the library took,
// and the --scanlator value it took it under. The listing takes it again while
// the settings still select it.
func (x *XcomicTitle) KeepSource(source, scanlator string) {
	x.kept, x.keptScanlator = source, scanlator
}

// Source returns the #token of the source the last listing came from, "" before one
func (x *XcomicTitle) Source() string {
	return x.taken
}

// LanguageOptions lists the languages of the title's sources, with the default one as Current
func (x *XcomicTitle) LanguageOptions() FilterOptions {
	sources, err := x.page()
	if err != nil {
		return FilterOptions{}
	}

	return FilterOptions{Values: xcomicLanguages(sources), Current: xcomicDefaultLanguage(sources)}
}

// ScanlatorOptions lists the groups of the language's sources, and #token for an
// ungrouped one. Current is the source the settings take.
func (x *XcomicTitle) ScanlatorOptions() FilterOptions {
	choice, _ := x.pick()
	if len(choice.language) == 0 {
		return FilterOptions{}
	}

	options := FilterOptions{Values: xcomicScanlators(choice.language)}
	if choice.source != nil {
		options.Current = xcomicScanlator(*choice.source)
	}

	return options
}

// FetchTitle returns the title, the title page's <title> before " :: "
func (x *XcomicTitle) FetchTitle() (string, error) {
	if _, err := x.pick(); err != nil {
		return "", err
	}

	return xcomicPageTitle(x.body, x.URL)
}

// FetchChapters lists the chapters of the source pick takes, and says which one
// it took when the settings left the choice to it
func (x *XcomicTitle) FetchChapters() (Filterables, []error) {
	choice, err := x.pick()
	if err != nil {
		return nil, []error{err}
	}

	chapters, errs := x.listChapters(x.BaseUrl() + "/source/" + choice.source.token)
	if len(errs) > 0 {
		return nil, errs
	}
	group := xcomicGroup(*choice.source, strings.TrimSpace(x.Settings.Scanlator))
	for _, c := range chapters {
		c.(*XcomicChapter).SetGroups(group)
	}
	x.taken = "#" + choice.source.token
	x.notify(choice)

	return chapters, nil
}

// notify says which source a title link took, when that wasn't the person's own pick
func (x *XcomicTitle) notify(choice xcomicChoice) {
	longest := xcomicLongest(choice.candidates)
	switch {
	case choice.kept:
		if longest.numbers > choice.source.numbers {
			notice.Info("xcomic: kept source %s, the one this library follows; %s is longer now, set scanlator to move",
				xcomicDescribe(*choice.source), xcomicDescribe(*longest))
		}
	case xcomicDefaultScanlator(strings.TrimSpace(x.Settings.Scanlator)) && len(choice.language) > 1:
		notice.Info("xcomic: took source %s, the longest of this title's %d %q sources; pick another by scanlation group",
			xcomicDescribe(*choice.source), len(choice.language), choice.source.language)
	}
}

// FetchChapter returns the pages of the chapter, keeping the group it was listed with
func (x *XcomicTitle) FetchChapter(f Filterable) (*Chapter, error) {
	chapter, err := x.Xcomic.FetchChapter(f)
	if err != nil {
		return nil, err
	}
	chapter.SetGroups(GroupsOf(f)...)

	return chapter, nil
}
