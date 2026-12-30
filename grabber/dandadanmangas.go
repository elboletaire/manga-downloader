// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/PuerkitoBio/goquery"
)

const dandadanMangasDomain = "dandadanmangas.online"

// DandadanMangas is a grabber for dandadanmangas.online, a single-series site
// with an Alpine.js reader. Its chapters come from the XML sitemap (see
// SitemapSeries).
type DandadanMangas struct {
	SitemapSeries
}

// dandadanMangasSite reads the reader's page images; chapter slugs are
// "/chapter/dandadan-chapter-N" with "-read" variants and "N-D" for N.D.
var dandadanMangasSite = SitemapSite{
	TitleSelector: "h1",
	ChapterPath:   "/chapter/",
	Pages:         dandadanMangasPages,
}

// dandadanTotalPagesRe reads the page count from the reader's Alpine config.
var dandadanTotalPagesRe = regexp.MustCompile(`totalPages:\s*(\d+)`)

// NewDandadanMangas returns a new DandadanMangas grabber.
func NewDandadanMangas(g *Grabber) *DandadanMangas {
	return &DandadanMangas{SitemapSeries{Grabber: g, site: dandadanMangasSite}}
}

// Test returns true if the URL is a dandadanmangas.online URL (host check, no
// fetch). Its theme is a one-off with no platform markup to match, so the host
// decides.
func (d *DandadanMangas) Test() (bool, error) {
	return hostMatchesDomain(d.URL, dandadanMangasDomain), nil
}

// dandadanMangasPages reads one image per .reader-page and checks the count
// against the reader's totalPages, so a short set fails the chapter.
func dandadanMangasPages(doc *goquery.Document, chapterTitle string) ([]Page, error) {
	var pages []Page
	doc.Find(".reader-page img[data-src]").Each(func(i int, s *goquery.Selection) {
		src, _ := s.Attr("data-src")
		pages = append(pages, Page{
			Number: int64(len(pages) + 1),
			URL:    src,
		})
	})

	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages found for %s", chapterTitle)
	}

	config, _ := doc.Find("[x-data^='readerComponent']").Attr("x-data")
	m := dandadanTotalPagesRe.FindStringSubmatch(config)
	if m == nil {
		return nil, fmt.Errorf("%s: no page count in the reader", chapterTitle)
	}
	if want, _ := strconv.Atoi(m[1]); want != len(pages) {
		return nil, fmt.Errorf("%s: read %d pages, the reader has %d", chapterTitle, len(pages), want)
	}

	return pages, nil
}
