// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"testing"
)

// asmoriSeriesHTML is a trimmed copy of a series page: each chapter is one
// series-chapter-row link, its number in the strong of the name
const asmoriSeriesHTML = `<html><head><title>It All Starts With Trillions Of Nether Currency - Asmori</title></head><body>
<h1 class="series-detail-title">It All Starts With Trillions Of Nether Currency</h1>
<div class="series-chapter-list">
<a class="series-chapter-row" data-chapter-id="15207" href="https://asmori.my.id/baca/it-all-starts-with-trillions-of-nether-currency-chapter-293/" data-label="chapter 293" data-date="1797858022">
<span class="series-chapter-name"><strong>Chapter 293</strong><small>21/12/2026</small></span>
<span class="series-chapter-open">Baca <span aria-hidden="true">→</span></span>
</a>
<a class="series-chapter-row" data-chapter-id="15206" href="https://asmori.my.id/baca/it-all-starts-with-trillions-of-nether-currency-chapter-292/" data-label="chapter 292" data-date="1797771622">
<span class="series-chapter-name"><strong>Chapter 292</strong><small>20/12/2026</small></span>
<span class="series-chapter-open">Baca <span aria-hidden="true">→</span></span>
</a>
</div>
</body></html>`

// asmoriReaderHTML is a trimmed copy of a reader page: the pages are lazy
// images with no src, their URL in data-reader-src, behind a link back to
// the series
const asmoriReaderHTML = `<html><body>
<a class="reader-top-action reader-return-series" href="https://asmori.my.id/komik/it-all-starts-with-trillions-of-nether-currency/" aria-label="Kembali ke Series">Series</a>
<article class="reader-content entry-content" id="comic-reader-content">
<p><img data-reader-src="https://blogger.googleusercontent.com/img/b/AAA111" alt=""></p>
<p><img data-reader-src="https://blogger.googleusercontent.com/img/b/BBB222" alt=""></p>
</article>
</body></html>`

func TestAsmoriSeries(t *testing.T) {
	m := NewPlainHTML(&Grabber{URL: "https://asmori.my.id/komik/it-all-starts-with-trillions-of-nether-currency/", Settings: &Settings{}})
	m.doc = docFromHTML(t, asmoriSeriesHTML)
	for _, sel := range plainHTMLSelectors {
		if sel.Title == "h1.series-detail-title" {
			m.site = sel
		}
	}
	if m.site.Rows == "" {
		t.Fatal("no asmori entry")
	}
	m.rows = m.doc.Find(m.site.Rows)

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error: %v", err)
	}
	if title != "It All Starts With Trillions Of Nether Currency" {
		t.Errorf("FetchTitle() = %q", title)
	}

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	if len(chapters) != 2 || chapters[0].GetNumber() != 293 || chapters[1].GetNumber() != 292 {
		t.Fatalf("FetchChapters() = %d chapters, want 293 and 292", len(chapters))
	}
}

func TestAsmoriReaderPages(t *testing.T) {
	var site SiteSelector
	for _, sel := range plainHTMLSelectors {
		if sel.Title == "h1.series-detail-title" {
			site = sel
		}
	}
	m := PlainHTML{site: site}
	chapter := m.chapterFromDoc(&PlainHTMLChapter{Chapter: Chapter{Number: 293, Title: "Chapter 293"}}, docFromHTML(t, asmoriReaderHTML))

	if len(chapter.Pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(chapter.Pages))
	}
	if chapter.Pages[0].URL != "https://blogger.googleusercontent.com/img/b/AAA111" {
		t.Errorf("page 0 = %q", chapter.Pages[0].URL)
	}
}
