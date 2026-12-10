// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

var (
	mangagoRe           = regexp.MustCompile(`(?i)//(?:www\.)?mangago\.me(?:[:/?#]|$)`)
	mangagoSeriesPathRe = regexp.MustCompile(`^/read-manga/[^/?#]+(?:/|$)`)
	mangagoImgsRe       = regexp.MustCompile(`var imgsrcs = '([^']+)'`)
	mangagoPageSuffixRe = regexp.MustCompile(`/pg-\d+/?$`)
)

// mangagoHost is the host the site serves its series from; a bare mangago.me link is moved to it
const mangagoHost = "www.mangago.me"

// mangagoKey and mangagoIV are the reader script's AES key and IV for imgsrcs,
// hex encoded as it has them
var (
	mangagoKey, _ = hex.DecodeString("e11adc3949ba59abbe56e057f20f883e")
	mangagoIV, _  = hex.DecodeString("1234567890abcdef1234567890abcdef")
)

// mangagoMaxConcurrency runs one chapter at a time, to keep requests near the
// pace of a reader.
var mangagoMaxConcurrency = MaxConcurrency{Chapters: 1, Pages: 2}

// mangagoPagePacer spaces page requests out, shared by every Mangago instance
// so concurrent downloads pace together.
var mangagoPagePacer = &pacer{interval: time.Second / 2}

// Mangago is a grabber for mangago.me, a single-service site: its series pages
// list the chapters in a table, and each reader page carries its whole page list
// encrypted in a script
type Mangago struct {
	*Grabber
	// byMarkup also detects the series and reader pages of other hosts (NewMangagoByMarkup)
	byMarkup bool
	series   *goquery.Document
}

func NewMangago(g *Grabber) *Mangago {
	return &Mangago{Grabber: g}
}

// NewMangagoByMarkup returns a Mangago grabber that also matches a series or
// chapter URL on any host whose page has the site's markup.
func NewMangagoByMarkup(g *Grabber) *Mangago {
	return &Mangago{Grabber: g, byMarkup: true}
}

// MangagoChapter represents a Mangago chapter
type MangagoChapter struct {
	Chapter
	URL string
}

// LinkedID returns the chapter a chapter link names, "" for a series link. A
// link to any page of a chapter names the chapter's first page path, as listed.
func (m *Mangago) LinkedID() string {
	u := m.pastedURL()
	u.Path = mangagoPageSuffixRe.ReplaceAllString(u.Path, "/pg-1/")
	return pathLinkedIDOf(u.String(), m.URL)
}

// Test returns true for a mangago.me URL. The by-markup instance also reads a
// series or chapter page on another host, once, to check its markup.
func (m *Mangago) Test() (bool, error) {
	if mangagoRe.MatchString(m.URL) {
		return true, nil
	}
	if !m.byMarkup {
		return false, nil
	}
	_, path, ok := chapterPath(m.URL)
	if !ok || !mangagoSeriesPathRe.MatchString(path) {
		return false, nil
	}
	page, err := m.identifyPage(m.URL)
	if err != nil {
		return false, nil
	}
	return strings.Contains(page, `id="chapter_table"`) || mangagoImgsRe.MatchString(page), nil
}

// GetMaxConcurrency caps the configured concurrency at what the site tolerates;
// lower settings are kept.
func (m *Mangago) GetMaxConcurrency() MaxConcurrency {
	mc := m.Grabber.GetMaxConcurrency()
	mc.Chapters = min(mc.Chapters, mangagoMaxConcurrency.Chapters)
	mc.Pages = min(mc.Pages, mangagoMaxConcurrency.Pages)
	return mc
}

// WaitPage paces page downloads (PagePacer)
func (m *Mangago) WaitPage() {
	mangagoPagePacer.wait()
}

// resolveSeriesURL turns a chapter link into its series URL, on the host the
// link was pasted with, or the canonical one for a bare mangago.me link
func (m *Mangago) resolveSeriesURL() {
	pasted := m.pastedURL()
	series := mangagoSeriesPathRe.FindString(pasted.Path)
	if series == "" {
		return
	}
	host := pasted.Host
	if mangagoRe.MatchString(m.pasted()) {
		host = mangagoHost
	}
	m.URL = pasted.Scheme + "://" + host + strings.TrimSuffix(series, "/") + "/"
}

// fetchSeries fetches the series page once; a chapter link is resolved to its series first.
func (m *Mangago) fetchSeries() (*goquery.Document, error) {
	if m.series != nil {
		return m.series, nil
	}
	m.resolveSeriesURL()
	if !mangagoSeriesPathRe.MatchString(m.pastedURL().Path) {
		return nil, errSeriesNotFound(m.pasted())
	}

	body, err := http.Get(http.RequestParams{
		URL:     m.URL,
		Referer: m.BaseUrl() + "/",
	})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return nil, err
	}
	m.series = doc

	return doc, nil
}

// FetchTitle returns the series title
func (m *Mangago) FetchTitle() (string, error) {
	doc, err := m.fetchSeries()
	if err != nil {
		return "", err
	}

	title := strings.TrimSpace(doc.Find("h1").First().Text())
	if title == "" {
		return "", errors.New("no title found in the series page (is the URL a series page?)")
	}

	return sanitizeTitle(title), nil
}

// FetchChapters returns the chapters listed in the series' chapter table
func (m *Mangago) FetchChapters() (chapters Filterables, errs []error) {
	doc, err := m.fetchSeries()
	if err != nil {
		return nil, []error{err}
	}

	// scoped to the chapter table: the page links other series with the same class
	doc.Find("#chapter_table a.chico").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		if href == "" {
			return
		}

		// the label is "<b>Ch.36</b> : Season 1 Finale", or "<b>ch.oneshot</b>"
		word := strings.TrimSpace(a.Find("b").Text())
		title := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(a.Text()), word))
		title = strings.TrimSpace(strings.TrimPrefix(title, ":"))

		chapter := Chapter{
			ID:       chapterURLID(href),
			Language: "en",
			Label:    Label{Style: LabelNumbered},
		}
		if number, ok := parseChapterNumber(word); ok {
			chapter.Number = number
		} else {
			chapter.Label.Style = LabelUnnumbered
			// a one-shot has no title of its own, so it's named by its word: "Oneshot"
			if name := strings.TrimPrefix(strings.ToLower(word), "ch."); title == "" && name != "" {
				title = strings.ToUpper(name[:1]) + name[1:]
			}
		}
		chapter.Title = sanitizeTitle(title)

		// the uploader's profile link is the row's first cell that has one
		uploader := strings.TrimSpace(a.Closest("tr").Find(`td.no a[href*="/home/people/"]`).First().Text())
		if uploader != "" {
			chapter.SetGroups(uploader)
		}
		chapters = append(chapters, &MangagoChapter{chapter, href})
	})

	return
}

// FetchChapter fetches a chapter and its pages
func (m *Mangago) FetchChapter(f Filterable) (*Chapter, error) {
	mchap := f.(*MangagoChapter)

	body, err := http.Get(http.RequestParams{
		URL:     mchap.URL,
		Referer: m.BaseUrl() + "/",
	})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	page, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}

	urls, err := mangagoPages(page)
	if err != nil {
		return nil, err
	}

	chapter := &Chapter{
		Title:      f.GetTitle(),
		Number:     f.GetNumber(),
		Label:      mchap.Label,
		Group:      mchap.Group,
		Groups:     mchap.Groups,
		PagesCount: int64(len(urls)),
		Language:   "en",
		ID:         chapterURLID(mchap.URL),
	}
	for i, u := range urls {
		// cspiclink marks the site's scrambled pages, which would pack unreadable images
		if strings.Contains(u, "cspiclink") {
			return nil, errors.New("the pages of this chapter are scrambled (cspiclink), which isn't supported")
		}
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    u,
		})
	}

	return chapter, nil
}

// mangagoPages decodes the page list of a reader page: base64 of AES-128-CBC
// over the comma-separated image URLs, zero padded
func mangagoPages(page []byte) ([]string, error) {
	m := mangagoImgsRe.FindSubmatch(page)
	if m == nil {
		return nil, errors.New("no page list found in the chapter page")
	}

	enc, err := base64.StdEncoding.DecodeString(string(m[1]))
	if err != nil {
		return nil, err
	}
	if len(enc) == 0 || len(enc)%aes.BlockSize != 0 {
		return nil, errors.New("the page list isn't a whole number of AES blocks")
	}
	block, err := aes.NewCipher(mangagoKey)
	if err != nil {
		return nil, err
	}
	plain := make([]byte, len(enc))
	cipher.NewCBCDecrypter(block, mangagoIV).CryptBlocks(plain, enc)

	var urls []string
	for _, u := range strings.Split(strings.TrimRight(string(plain), "\x00"), ",") {
		// the list ends with tracking tokens ("1", "2") that aren't images
		if strings.HasPrefix(u, "http") {
			urls = append(urls, u)
		}
	}
	if len(urls) == 0 {
		return nil, errors.New("the page list of the chapter is empty")
	}

	return urls, nil
}
