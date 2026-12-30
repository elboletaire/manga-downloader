// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

const rawkumaSeriesPath = "/series/jujutsu-kaisen"

// rawkumaSeriesHTML is a trimmed copy of a series page (Nuxt, since Dec 2026):
// each chapter is a chapterRowV11 whose chapterMainLink names it
const rawkumaSeriesHTML = `<html><head><title>Jujutsu Kaisen | Rawkuma</title></head><body>
<div class="mangaDetailIdentity"><nav class="detailBreadcrumb" aria-label="Breadcrumb"><a href="/">Manga</a><span>›</span><span>completed</span></nav><h1>Jujutsu Kaisen</h1></div>
<div id="v11ChapterList"><!--[-->
<div class="chapterRowV11"><span class="chapterReadDot" title="Unread">○</span><a href="/series/jujutsu-kaisen/chapter/271" class="chapterMainLink">Chapter 271</a><span class="chapterViews" title="21,246 views">21.2K<span class="sr-only"> views</span></span><span class="chapterAge">15 months ago</span><button class="chapterDownloadV11" title="Download">⇩</button></div>
<div class="chapterRowV11"><span class="chapterReadDot" title="Unread">○</span><a href="/series/jujutsu-kaisen/chapter/270" class="chapterMainLink">Chapter 270</a><span class="chapterViews" title="11,591 views">11.6K<span class="sr-only"> views</span></span><span class="chapterAge">15 months ago</span><button class="chapterDownloadV11" title="Download">⇩</button></div>
</div></body></html>`

// rawkumaReaderHTML is a trimmed copy of a reader page: the pages are
// server-rendered img.readerPage tags, and the logo is no page
const rawkumaReaderHTML = `<html><head><title>Jujutsu Kaisen Chapter 271 | Rawkuma</title></head><body>
<h1><span class="sr-only">Jujutsu Kaisen </span>Chapter 271</h1>
<img src="/logo.png" alt="Rawkuma" width="1156" height="318" loading="eager">
<img class="fitWidth readerPage" src="https://cdn.rawkuma.com/j/jujutsu-kaisen/chapter-271/1.jpg" alt="Jujutsu Kaisen Chapter 271 page 1" loading="lazy" referrerpolicy="no-referrer" width="1403" height="2048">
<img class="fitWidth readerPage" src="https://cdn.rawkuma.com/j/jujutsu-kaisen/chapter-271/2.jpg" alt="Jujutsu Kaisen Chapter 271 page 2" loading="lazy" referrerpolicy="no-referrer" width="1403" height="2048">
<img class="fitWidth readerPage" src="https://cdn.rawkuma.com/j/jujutsu-kaisen/chapter-271/3.jpg" alt="Jujutsu Kaisen Chapter 271 page 3" loading="lazy" referrerpolicy="no-referrer" width="1403" height="2048">
</body></html>`

func TestRawkuma(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(rawkumaSeriesPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(rawkumaSeriesHTML))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	m := NewPlainHTML(&Grabber{URL: srv.URL + rawkumaSeriesPath, Settings: &Settings{}})
	ok, err := m.Test()
	if err != nil || !ok {
		t.Fatalf("Test() = %v, %v; want the series to match", ok, err)
	}
	if m.site.Rows != ".chapterRowV11" {
		t.Errorf("Test() matched with selector %q, want the rawkuma one", m.site.Rows)
	}

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error: %v", err)
	}
	if title != "Jujutsu Kaisen" {
		t.Errorf("FetchTitle() = %q, want %q", title, "Jujutsu Kaisen")
	}

	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	if len(chapters) != 2 {
		t.Fatalf("FetchChapters() returned %d chapters, want 2", len(chapters))
	}
	if n := chapters[0].GetNumber(); n != 271 {
		t.Errorf("first chapter number = %v, want 271", n)
	}
	if u := chapters[0].(*PlainHTMLChapter).URL; !strings.HasSuffix(u, "/series/jujutsu-kaisen/chapter/271") {
		t.Errorf("first chapter URL = %q, want the chapter 271 reader", u)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rawkumaReaderHTML))
	if err != nil {
		t.Fatalf("parsing reader fixture: %v", err)
	}
	chapter := m.chapterFromDoc(chapters[0], doc)
	if chapter.PagesCount != 3 || len(chapter.Pages) != 3 {
		t.Fatalf("chapterFromDoc() has %d pages (count %d), want 3", len(chapter.Pages), chapter.PagesCount)
	}
	if u := chapter.Pages[2].URL; !strings.HasSuffix(u, "/chapter-271/3.jpg") {
		t.Errorf("last page URL = %q, want .../chapter-271/3.jpg", u)
	}
}
