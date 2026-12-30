// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// SitemapSeries is the part single-series sites read from their XML sitemap
// share: the chapters from the sitemap, the title from the site's root and the
// pages from each chapter. A site embeds it and adds its own Test().
type SitemapSeries struct {
	*Grabber
	site     SitemapSite
	chapters Filterables
	title    string
}

// SitemapSite is what tells one sitemap-read site from another.
type SitemapSite struct {
	// TitleSelector finds the series title on the site's root page.
	TitleSelector string
	// ChapterPath is a part every chapter URL holds; tag archives and
	// static pages don't, so they never become chapters.
	ChapterPath string
	// Pages reads a chapter's page URLs from its reader page.
	Pages func(doc *goquery.Document, chapterTitle string) ([]Page, error)
}

// SitemapChapter is a chapter of a sitemap-read site.
type SitemapChapter struct {
	Chapter
	URL string
}

// LinkedID returns the chapter a chapter link names, "" for the site root or
// another page of the site
func (s *SitemapSeries) LinkedID() string {
	return s.listedPathLinkedID(s.BaseUrl(), s.chapters)
}

// fetchChapterList returns all chapters from the site's XML sitemap.
// Candidates (robots.txt first, then well-known paths) are tried in order;
// errors are skipped.
func (s *SitemapSeries) fetchChapterList() (Filterables, error) {
	candidates := s.sitemapCandidates()

	var errs []string
	for _, sm := range candidates {
		locs, err := collectSitemapURLs(sm, 0)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", sm, err))
			continue
		}
		if chapters := s.chaptersFromLocs(locs); len(chapters) > 0 {
			return chapters, nil
		}
		errs = append(errs, fmt.Sprintf("%s: no chapter URLs", sm))
	}

	return nil, fmt.Errorf("no chapters found in any sitemap (tried %d: %s)",
		len(candidates), strings.Join(errs, "; "))
}

// sitemapCandidates lists sitemap URLs to probe, most authoritative first.
func (s *SitemapSeries) sitemapCandidates() []string {
	base := strings.TrimSuffix(s.BaseUrl(), "/")

	var out []string
	seen := map[string]bool{}
	add := func(u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}

	for _, u := range robotsSitemaps(base) {
		add(u)
	}
	add(base + "/sitemap.xml")
	add(base + "/wp-sitemap.xml")

	return out
}

// chaptersFromLocs extracts chapters from sitemap URLs, filtering out
// tag archives and other non-chapter pages.
func (s *SitemapSeries) chaptersFromLocs(locs []string) Filterables {
	var chapters Filterables
	seen := map[string]bool{}

	for _, loc := range locs {
		if !strings.Contains(loc, s.site.ChapterPath) {
			continue
		}
		// dandadanmangas ends some slugs in "-read", which isn't part of the number
		num, numStr, ok := parseChapterSlugNum(strings.TrimSuffix(loc, "-read"))
		if !ok || seen[loc] {
			continue
		}
		seen[loc] = true

		chapters = append(chapters, &SitemapChapter{
			Chapter{
				Number: num,
				ID:     chapterURLID(loc),
				Label:  Label{Style: LabelNumbered, Number: numStr},
			},
			loc,
		})
	}

	return chapters
}

// FetchTitle returns the series title from the site's root page.
func (s *SitemapSeries) FetchTitle() (string, error) {
	if s.title != "" {
		return s.title, nil
	}

	rbody, err := http.Get(http.RequestParams{URL: s.BaseUrl()})
	if err != nil {
		return "", err
	}
	doc, err := goquery.NewDocumentFromReader(rbody)
	rbody.Close()
	if err != nil {
		return "", err
	}
	s.title = strings.TrimSpace(doc.Find(s.site.TitleSelector).First().Text())
	return s.title, nil
}

// FetchChapters returns the chapter list from the site's XML sitemap.
func (s *SitemapSeries) FetchChapters() (chapters Filterables, errs []error) {
	if _, err := s.FetchTitle(); err != nil {
		return nil, []error{err}
	}
	if s.chapters != nil {
		return s.chapters, nil
	}
	var err error
	s.chapters, err = s.fetchChapterList()
	if err != nil {
		return nil, []error{err}
	}
	return s.chapters, nil
}

// FetchChapter fetches a chapter and its pages.
func (s *SitemapSeries) FetchChapter(f Filterable) (*Chapter, error) {
	schap := f.(*SitemapChapter)

	rbody, err := http.Get(http.RequestParams{
		URL:     schap.URL,
		Referer: s.BaseUrl(),
	})
	if err != nil {
		return nil, err
	}
	defer rbody.Close()

	doc, err := goquery.NewDocumentFromReader(rbody)
	if err != nil {
		return nil, err
	}

	pages, err := s.site.Pages(doc, ChapterLabel(f))
	if err != nil {
		return nil, err
	}

	return &Chapter{
		Title:      f.GetTitle(),
		Label:      labelOf(f),
		Number:     f.GetNumber(),
		PagesCount: int64(len(pages)),
		Language:   "en",
		Pages:      pages,
		ID:         chapterURLID(schap.URL),
	}, nil
}
