// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// yaoiflixSeriesHTML is a trimmed copy of a yaoiflix.nl series page: rows are
// links under /bolum-N, the number in a span with an HTML comment after
// "Bölüm ", and the rows sit inside a ul.divide-y, a list a loose selector
// would also match.
const yaoiflixSeriesHTML = `<html><head><title>A Guide Thicker Than Blood Bölüm 65 Oku</title></head><body>
<h1 class="mt-3">A Guide Thicker Than Blood</h1>
<ul class="divide-y divide-line"><li class="group flex"><a class="min-w-0" href="/manga/a-guide-thicker-than-blood-1/bolum-65"><div><span class="font-semibold">Bölüm <!-- -->65</span></div><div><time>4 Kasım 2026</time><span class="flex items-center gap-1"><svg class="lucide lucide-eye size-3" aria-hidden="true"></svg>3</span></div></a></li>
<li class="group flex"><a class="min-w-0" href="/manga/a-guide-thicker-than-blood-1/bolum-64"><div><span class="font-semibold">Bölüm <!-- -->64</span></div><div><time>4 Kasım 2026</time><span class="flex items-center gap-1"><svg class="lucide lucide-eye size-3" aria-hidden="true"></svg>3</span></div></a></li></ul>
</body></html>`

// yaoiflixReaderHTML is a trimmed copy of a reader page: plain <img> tags on
// yaoicdn.xyz next to the site's logo.
const yaoiflixReaderHTML = `<html><head><title>A Guide Thicker Than Blood Bölüm 65 Oku</title></head><body>
<img src="/logo.svg" alt="yaoiflix">
<img src="https://yaoicdn.xyz/mindafansub/manga_6aeb07c3d0d2a/bolum-65/0000.jpg" alt="A Guide Thicker Than Blood bölüm 65 görsel 1" loading="eager">
<img src="https://yaoicdn.xyz/mindafansub/manga_6aeb07c3d0d2a/bolum-65/0001.jpg" alt="A Guide Thicker Than Blood bölüm 65 görsel 2" loading="lazy">
</body></html>`

func TestYaoiflix(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/manga/a-guide-thicker-than-blood-1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(yaoiflixSeriesHTML))
	})
	mux.HandleFunc("/manga/a-guide-thicker-than-blood-1/bolum-65", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(yaoiflixReaderHTML))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	m := NewPlainHTML(&Grabber{URL: srv.URL + "/manga/a-guide-thicker-than-blood-1", Settings: &Settings{}})
	ok, err := m.Test()
	if err != nil || !ok {
		t.Fatalf("Test() = %v, %v; want the series to match", ok, err)
	}
	if m.site.Rows != `ul.divide-y li.group > a[href*="/bolum-"]` {
		t.Errorf("Test() matched with selector %q, want the yaoiflix one (a loose ul.divide-y a entry shadows it)", m.site.Rows)
	}

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error: %v", err)
	}
	if title != "A Guide Thicker Than Blood" {
		t.Errorf("FetchTitle() = %q, want %q", title, "A Guide Thicker Than Blood")
	}

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	if len(chapters) != 2 {
		t.Fatalf("FetchChapters() returned %d chapters, want 2", len(chapters))
	}
	for i, want := range []float64{65, 64} {
		if got := chapters[i].GetNumber(); got != want {
			t.Errorf("chapter %d number = %v, want %v", i, got, want)
		}
	}
	if chapters[0].(*PlainHTMLChapter).Title != "" {
		t.Errorf("chapter 0 title = %q, want none (the number labels it)", chapters[0].(*PlainHTMLChapter).Title)
	}

	chapter, err := m.FetchChapter(chapters[0])
	if err != nil {
		t.Fatalf("FetchChapter() error: %v", err)
	}
	if len(chapter.Pages) != 2 {
		t.Fatalf("FetchChapter() returned %d pages, want 2", len(chapter.Pages))
	}
	if chapter.Pages[0].URL != "https://yaoicdn.xyz/mindafansub/manga_6aeb07c3d0d2a/bolum-65/0000.jpg" {
		t.Errorf("first page URL = %q", chapter.Pages[0].URL)
	}
}
