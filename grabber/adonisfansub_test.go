// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"testing"
)

// adonisSeriesHTML is a trimmed copy of a series page: each chapter is an
// am-chapter-row whose link holds the number and the date
const adonisSeriesHTML = `<html><head><title>Tensei Shitara Ken Deshita - Adonis Fansub</title></head><body>
<h1 class="am-series__title">Tensei Shitara Ken Deshita</h1>
<ul class="am-chapter-list">
<li class="am-chapter-row" data-chapter-id="484" data-search="28  tensei shitara ken deshita bolum 28">
<a class="am-chapter-row__link" href="https://manga.adonisfansub.com/tensei-shitara-ken-deshita-bolum-28/">
<span class="am-chapter-row__main"><span class="am-chapter-row__num">Bölüm 28</span></span>
<time class="am-chapter-row__date" datetime="2026-12-01T16:38:00+00:00" title="01.12.2026">21 gün önce</time>
</a>
</li>
<li class="am-chapter-row" data-chapter-id="482" data-search="27  tensei shitara ken deshita bolum 27">
<a class="am-chapter-row__link" href="https://manga.adonisfansub.com/tensei-shitara-ken-deshita-bolum-27/">
<span class="am-chapter-row__main"><span class="am-chapter-row__num">Bölüm 27</span></span>
<time class="am-chapter-row__date" datetime="2026-12-01T16:38:00+00:00" title="01.12.2026">21 gün önce</time>
</a>
</li>
</ul>
</body></html>`

// adonisReaderHTML is a trimmed copy of a reader page: the pages are plain
// images in .am-pages, behind a back link to the series
const adonisReaderHTML = `<html><body>
<a class="am-reader-bar__back" href="https://manga.adonisfansub.com/manga/tensei-shitara-ken-deshita/">Geri</a>
<div class="am-pages" data-am-pages>
<figure class="am-page" data-page-index="0"><img src="https://lh3.googleusercontent.com/d/AAA111" alt=""></figure>
<figure class="am-page" data-page-index="1"><img src="https://lh3.googleusercontent.com/d/BBB222" alt=""></figure>
</div>
</body></html>`

func TestAdonisfansubSeries(t *testing.T) {
	m := NewPlainHTML(&Grabber{URL: "https://manga.adonisfansub.com/manga/tensei-shitara-ken-deshita/", Settings: &Settings{}})
	m.doc = docFromHTML(t, adonisSeriesHTML)
	for _, sel := range plainHTMLSelectors {
		if sel.Title == "h1.am-series__title" {
			m.site = sel
		}
	}
	if m.site.Rows == "" {
		t.Fatal("no adonisfansub entry")
	}
	m.rows = m.doc.Find(m.site.Rows)

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error: %v", err)
	}
	if title != "Tensei Shitara Ken Deshita" {
		t.Errorf("FetchTitle() = %q", title)
	}

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	if len(chapters) != 2 || chapters[0].GetNumber() != 28 || chapters[1].GetNumber() != 27 {
		t.Fatalf("FetchChapters() = %d chapters, want 28 and 27", len(chapters))
	}
}

func TestAdonisfansubReaderPages(t *testing.T) {
	var site SiteSelector
	for _, sel := range plainHTMLSelectors {
		if sel.Title == "h1.am-series__title" {
			site = sel
		}
	}
	m := PlainHTML{site: site}
	chapter := m.chapterFromDoc(&PlainHTMLChapter{Chapter: Chapter{Number: 28, Title: "Bölüm 28"}}, docFromHTML(t, adonisReaderHTML))

	if len(chapter.Pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(chapter.Pages))
	}
	if chapter.Pages[0].URL != "https://lh3.googleusercontent.com/d/AAA111" {
		t.Errorf("page 0 = %q", chapter.Pages[0].URL)
	}
}
