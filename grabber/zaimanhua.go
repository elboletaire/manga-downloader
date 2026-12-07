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

	"github.com/elboletaire/manga-downloader/http"
)

// Zaimanhua is a grabber for the 再漫画 platform: a JS-only Nuxt shell over an
// open JSON API (v4api.zaimanhua.com) whose pages are plain images. It needs a
// grabber because chapter numbers live in Chinese titles ("第N话").
type Zaimanhua struct {
	*Grabber
	title string
	// info caches the comic detail feed (title + chapter list) so FetchTitle
	// and FetchChapters share a single api call
	info *zaimanhuaComicInfo
}

func NewZaimanhua(g *Grabber) *Zaimanhua {
	return &Zaimanhua{Grabber: g}
}

// ZaimanhuaChapter represents a Zaimanhua Chapter
type ZaimanhuaChapter struct {
	Chapter
	// chapterId and comicId address the chapter in the content api (a chapter
	// is fetched by id pair, there is no chapter page URL to scrape)
	chapterID int64
	comicID   int64
}

// the content api lives on v4api.zaimanhua.com; an anonymous `id=` or
// `chapter_id=&comic_id=` call answers with errno 0.
const zaimanhuaAPI = "https://v4api.zaimanhua.com/api/v1/comic2/"

// zaimanhuaIDRe pulls the comic id out of any of the site's series-url shapes:
// /details/{id}, /details2/{id}, /detail/{id}/{name} and the reader deep link
// /view/{comicPy}/{id}/{chapterId} (all on the same content platform).
var zaimanhuaIDRe = regexp.MustCompile(`/(?:details2?|detail|view/[^/]+)/(\d+)`)

// Test matches by domain only: the v4api JSON API serves no markup to check.
func (m *Zaimanhua) Test() (bool, error) {
	u, err := url.Parse(m.URL)
	if err != nil {
		return false, err
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if host != "zaimanhua.com" && host != "manhua.zaimanhua.com" {
		return false, nil
	}
	if _, err := m.comicID(); err != nil {
		return false, nil
	}
	return true, nil
}

// comicID parses the comic id out of the series URL
func (m *Zaimanhua) comicID() (int64, error) {
	u, err := url.Parse(m.URL)
	if err != nil {
		return 0, err
	}
	matches := zaimanhuaIDRe.FindStringSubmatch(u.Path)
	if len(matches) != 2 {
		return 0, fmt.Errorf("could not find comic id in url %s", m.URL)
	}
	return strconv.ParseInt(matches[1], 10, 64)
}

var zaimanhuaReaderPath = regexp.MustCompile(`^/view/[^/]+/\d+/(\d+)/?$`)

func (m *Zaimanhua) LinkedID() string {
	u, err := url.Parse(m.pasted())
	if err == nil {
		if match := zaimanhuaReaderPath.FindStringSubmatch(u.Path); match != nil {
			return match[1]
		}
	}
	return ""
}

// FetchTitle fetches and returns the manga title
func (m *Zaimanhua) FetchTitle() (string, error) {
	if m.title != "" {
		return m.title, nil
	}

	info, err := m.mangaInfo()
	if err != nil {
		return "", err
	}

	m.title = sanitizeTitle(info.Title)
	return m.title, nil
}

// mangaInfo fetches (and caches) the comic detail feed: title plus the full
// chapter list, returned in one uncapped call
func (m *Zaimanhua) mangaInfo() (*zaimanhuaComicInfo, error) {
	if m.info != nil {
		return m.info, nil
	}

	comicID, err := m.comicID()
	if err != nil {
		return nil, err
	}

	body, err := http.GetText(http.RequestParams{
		URL: zaimanhuaAPI + "comic/detail?id=" + strconv.FormatInt(comicID, 10),
	})
	if err != nil {
		return nil, err
	}

	feed := struct {
		Errno  int    `json:"errno"`
		Errmsg string `json:"errmsg"`
		Data   struct {
			ComicInfo zaimanhuaComicInfo `json:"comicInfo"`
		} `json:"data"`
	}{}
	if err = json.Unmarshal([]byte(body), &feed); err != nil {
		return nil, err
	}
	if feed.Errno != 0 {
		return nil, fmt.Errorf("zaimanhua api: %s", feed.Errmsg)
	}

	m.info = &feed.Data.ComicInfo
	return m.info, nil
}

// FetchChapters returns the chapters of the manga
func (m *Zaimanhua) FetchChapters() (chapters Filterables, errs []error) {
	info, err := m.mangaInfo()
	if err != nil {
		return nil, []error{err}
	}
	comicID, err := m.comicID()
	if err != nil {
		return nil, []error{err}
	}

	// Tabs can repeat a release. Deduplicate by ID, preserving distinct
	// releases of the same chapter number.
	seen := map[int64]bool{}
	for _, group := range info.ChapterList {
		for _, entry := range group.Data {
			if entry.ChapterID <= 0 || seen[entry.ChapterID] {
				continue
			}
			seen[entry.ChapterID] = true
			title := sanitizeTitle(entry.ChapterTitle)
			number, numbered := baozimhChapterNumber(title)
			chapter := Chapter{
				ID: strconv.FormatInt(entry.ChapterID, 10), Number: number,
				Title: title, Language: "zh", Locked: entry.IsFee,
			}
			if !numbered {
				chapter.Label.Style = LabelUnnumbered
			}
			chapters = append(chapters, &ZaimanhuaChapter{
				Chapter: chapter, chapterID: entry.ChapterID, comicID: comicID,
			})
		}
	}
	if len(chapters) == 0 {
		return nil, []error{errors.New("no chapters found in zaimanhua API feed")}
	}

	return chapters, errs
}

// FetchChapter fetches a chapter and its pages. The content api returns the
// full list of page image URLs (page_url) in reading order; the images are
// plain files on images.zaimanhua.com.
func (m *Zaimanhua) FetchChapter(f Filterable) (*Chapter, error) {
	mchap := f.(*ZaimanhuaChapter)

	uri := fmt.Sprintf("%schapter/detail?chapter_id=%d&comic_id=%d",
		zaimanhuaAPI, mchap.chapterID, mchap.comicID)
	body, err := http.GetText(http.RequestParams{URL: uri})
	if err != nil {
		return nil, err
	}

	feed := struct {
		Errno  int    `json:"errno"`
		Errmsg string `json:"errmsg"`
		Data   struct {
			ChapterInfo struct {
				PageURL []string `json:"page_url"`
			} `json:"chapterInfo"`
		} `json:"data"`
	}{}
	if err = json.Unmarshal([]byte(body), &feed); err != nil {
		return nil, err
	}
	if feed.Errno != 0 {
		return nil, fmt.Errorf("zaimanhua api: %s", feed.Errmsg)
	}

	if len(feed.Data.ChapterInfo.PageURL) == 0 {
		// a chapter that yields no pages is broken (fee/premium locked, or the
		// api changed) - fail loudly instead of archiving an empty chapter
		return nil, fmt.Errorf("chapter %q has no pages (fee/premium locked?)", f.GetTitle())
	}

	chapter := mchap.Chapter
	chapter.PagesCount = int64(len(feed.Data.ChapterInfo.PageURL))
	for i, img := range feed.Data.ChapterInfo.PageURL {
		chapter.Pages = append(chapter.Pages, Page{
			Number: int64(i + 1),
			URL:    img,
		})
	}

	return &chapter, nil
}

// zaimanhuaComicInfo mirrors the data.comicInfo of the comic/detail feed
type zaimanhuaComicInfo struct {
	Id          int64  `json:"id"`
	Title       string `json:"title"`
	ChapterList []struct {
		Title string `json:"title"`
		Data  []struct {
			ChapterID    int64  `json:"chapter_id"`
			ChapterTitle string `json:"chapter_title"`
			IsFee        bool   `json:"is_fee"`
		} `json:"data"`
	} `json:"chapterList"`
}
