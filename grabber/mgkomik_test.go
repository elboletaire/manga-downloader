// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"testing"
)

// mgkomikSeriesHTML is a trimmed copy of a series page: each chapter is a
// li[data-slug] in #chList, its number in the .ch-name text. The decimal and
// combined rows are kept as the site lists them.
const mgkomikSeriesHTML = `<html><head><title>Endless Gacha Bahasa Indonesia - MGKOMIK</title></head><body>
<h1 class="d-title">Endless Gacha</h1>
<ul class="ch-list" id="chList" data-live="1">
<li data-n="667.5" data-slug="chapter-667-5" data-t="chapter 667.5 ">
  <a href="/komik/god-of-martial-arts/chapter-667-5/">
    <span class="ch-name">Chapter 667.5</span>
    <time datetime="2024-12-14T23:19:10+07:00">2 tahun lalu</time>
  </a>
</li>
<li data-n="656" data-slug="chapter-656-657" data-t="chapter 656-657 ">
  <a href="/komik/god-of-martial-arts/chapter-656-657/">
    <span class="ch-name">Chapter 656-657</span>
  </a>
</li>
<li data-n="1.1" data-slug="chapter-01-1" data-t="chapter 01.1 ">
  <a href="/komik/god-of-martial-arts/chapter-01-1/">
    <span class="ch-name">Chapter 01.1</span>
  </a>
</li>
</ul>
<div class="ad-slot"><a href="https://injd.site/login"><img src="https://one.mgkomik.to/assets/banner/jud89.gif" alt="Sponsored"></a></div>
</body></html>`

// mgkomikReaderHTML is a trimmed copy of a chapter page: the pages are plain
// img tags inside #rdPages, and the banners and the cover sit outside it.
const mgkomikReaderHTML = `<html><body>
<img src="https://one.mgkomik.to/wp-content/uploads/2022/12/Pick-MeUp.webp" alt="">
<a class="rd-back-link" href="/komik/pick-me-up/">Endless Gacha</a>
<h1>Chapter 01</h1>
<div class="rd-pages" id="rdPages">
  <figure class="rd-page" data-i="0">
    <img src="https://static.downloader-app.eu.org/WP-manga/data/manga_x/abc/01.webp" alt="Endless Gacha Chapter 01 halaman 1">
  </figure>
  <figure class="rd-page" data-i="1">
    <img src="https://static.downloader-app.eu.org/WP-manga/data/manga_x/abc/02.webp" alt="Endless Gacha Chapter 01 halaman 2">
  </figure>
</div>
<img src="https://one.mgkomik.to/assets/banner/ratu89.gif" alt="Sponsored">
</body></html>`

func mgkomikEntry(t *testing.T) SiteSelector {
	t.Helper()
	for _, sel := range plainHTMLSelectors {
		if sel.Title == "h1.d-title" {
			return sel
		}
	}
	t.Fatal("no mgkomik entry")
	return SiteSelector{}
}

func TestMgkomikSeries(t *testing.T) {
	m := NewPlainHTML(&Grabber{URL: "https://one.mgkomik.to/komik/pick-me-up/", Settings: &Settings{}})
	m.doc = docFromHTML(t, mgkomikSeriesHTML)
	m.site = mgkomikEntry(t)
	m.rows = m.doc.Find(m.site.Rows)

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error: %v", err)
	}
	if title != "Endless Gacha" {
		t.Errorf("FetchTitle() = %q", title)
	}

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	want := []float64{667.5, 656, 1.1}
	if len(chapters) != len(want) {
		t.Fatalf("FetchChapters() = %d chapters, want %d", len(chapters), len(want))
	}
	for i, n := range want {
		if chapters[i].GetNumber() != n {
			t.Errorf("chapter %d number = %v, want %v", i, chapters[i].GetNumber(), n)
		}
	}
}

func TestMgkomikReaderPages(t *testing.T) {
	m := PlainHTML{site: mgkomikEntry(t)}
	chapter := m.chapterFromDoc(&PlainHTMLChapter{Chapter: Chapter{Number: 1, Title: "Chapter 01"}}, docFromHTML(t, mgkomikReaderHTML))

	if len(chapter.Pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(chapter.Pages))
	}
	if chapter.Pages[0].URL != "https://static.downloader-app.eu.org/WP-manga/data/manga_x/abc/01.webp" {
		t.Errorf("page 0 = %q", chapter.Pages[0].URL)
	}
	if chapter.Pages[1].URL != "https://static.downloader-app.eu.org/WP-manga/data/manga_x/abc/02.webp" {
		t.Errorf("page 1 = %q", chapter.Pages[1].URL)
	}
}

// TestMgkomikEntryFirst checks the series page is claimed by this entry and
// not by the loose #chapters one further down the list.
func TestMgkomikEntryFirst(t *testing.T) {
	doc := docFromHTML(t, mgkomikSeriesHTML)
	for _, sel := range plainHTMLSelectors {
		if doc.Find(sel.Rows).Length() > 0 {
			if sel.Title != "h1.d-title" {
				t.Errorf("first matching entry is %q, want h1.d-title", sel.Title)
			}
			return
		}
	}
	t.Fatal("no entry matched the series page")
}
