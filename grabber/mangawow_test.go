// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// mangawowSeriesHTML is a trimmed copy of a series page: each chapter is an
// li with its index in data-idx, the title is the page's main <h1>, and the
// list ends with the "load more" row that fetches the next page
const mangawowSeriesHTML = `<html><head><title>MangaWOW - Eleceed oku</title></head><body>
<nav aria-label="Ana menü"><a href="/comics/eleceed?go=1" class="chip">Eleceed</a></nav>
<main class="mx-auto">
<h1 class="text-2xl leading-tight font-bold">Eleceed</h1>
<section class="tab-content pt-2" id="chapter-list">
<ul class="chapter-list">
<li data-idx="229"><a href="/comics/eleceed/bolum-229"><span>Bölüm 229</span><span id="new-9940"></span><time datetime="2023-06-11 13:28:13">11 Haz 2023</time></a></li>
<li data-idx="228"><a href="/comics/eleceed/bolum-228"><span>Bölüm 228</span><span id="new-9939"></span><time datetime="2023-06-04 13:28:13">4 Haz 2023</time></a></li>
<li class="col-span-full flex justify-center py-2" hx-get="/comics/eleceed?chapters=2" hx-trigger="revealed" hx-swap="outerHTML">
  <a class="btn btn-ghost btn-sm" href="/comics/eleceed?chapters=2#series-tabs"><span class="loading loading-spinner loading-xs"></span> Daha fazla yükle</a>
</li>
</ul>
</section>
</main>
</body></html>`

// mangawowReaderHTML is a trimmed copy of a reader page: the pages are img#page-N
// with an "alt" of "Sayfa N / total"; the back link to the series has an aria-label
const mangawowReaderHTML = `<html><head><title>Eleceed Bölüm 220 - MangaWOW</title></head><body>
<header><a href="/comics/eleceed" aria-label="Eleceed"><span class="icon"></span></a>
<h1 class="mr-auto min-w-0 leading-tight"><span class="block truncate text-xs">Eleceed</span> <span class="block truncate font-bold">Bölüm 220</span></h1></header>
<main>
<img id="page-1" src="/s3/manga/108/NCJ7XUDX6XZQ4MLBRE3FSQCMED/5KQDAAN37UCAV4TGHFX6IWTTJP.webp" width="900" height="5939" alt="Sayfa 1 / 33" fetchpriority="high">
<img id="page-2" src="/s3/manga/108/NCJ7XUDX6XZQ4MLBRE3FSQCMED/3H7VFTHWVVZEIZNGEADTUKLR4H.webp" width="900" height="5940" alt="Sayfa 2 / 33" loading="lazy">
</main>
</body></html>`

func TestMangawow(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/comics/eleceed", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(mangawowSeriesHTML))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	m := NewPlainHTML(&Grabber{URL: srv.URL + "/comics/eleceed", Settings: &Settings{}})
	ok, err := m.Test()
	if err != nil || !ok {
		t.Fatalf("Test() = %v, %v; want the series to match", ok, err)
	}
	if m.site.Rows != "ul.chapter-list li[data-idx] a[href]" {
		t.Errorf("Test() matched with selector %q, want the mangawow one", m.site.Rows)
	}

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error: %v", err)
	}
	if title != "Eleceed" {
		t.Errorf("FetchTitle() = %q, want %q", title, "Eleceed")
	}

	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	if len(chapters) != 2 {
		t.Fatalf("FetchChapters() returned %d chapters, want 2", len(chapters))
	}
	if n := chapters[0].GetNumber(); n != 229 {
		t.Errorf("first chapter number = %v, want 229", n)
	}
	if u := chapters[0].(*PlainHTMLChapter).URL; !strings.HasSuffix(u, "/comics/eleceed/bolum-229") {
		t.Errorf("first chapter URL = %q, want /comics/eleceed/bolum-229", u)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(mangawowReaderHTML))
	if err != nil {
		t.Fatalf("parsing reader fixture: %v", err)
	}
	chapter := m.chapterFromDoc(chapters[0], doc)
	if len(chapter.Pages) != 2 {
		t.Fatalf("chapterFromDoc() has %d pages, want 2", len(chapter.Pages))
	}
	if u := chapter.Pages[1].URL; !strings.HasSuffix(u, "/NCJ7XUDX6XZQ4MLBRE3FSQCMED/3H7VFTHWVVZEIZNGEADTUKLR4H.webp") {
		t.Errorf("last page URL = %q, unexpected", u)
	}
}
