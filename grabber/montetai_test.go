// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// montetaiPageOneHTML is a trimmed copy of the first page of a series: its
// chapter rows are mtv-chapter links, and the pagination links the second page
const montetaiPageOneHTML = `<html><head><title>O Recluso Supremo - Monte Tai</title></head><body>
<h1 id="mtv-work-title">O Recluso Supremo</h1>
<section class="mtv-work-chapters">
<a class="mtv-chapter" href="https://montetaiscanlator.xyz/obra/o-recluso-supremo/capitulo-110/">
<span class="mtv-work-chapter-copy"><span class="mtv-chapter-title">
Capitulo 110
<time datetime="2026-12-18T20:33:22+00:00">18/12/2026</time>
</span></span></a>
<a class="mtv-chapter" href="https://montetaiscanlator.xyz/obra/o-recluso-supremo/capitulo-109/">
<span class="mtv-work-chapter-copy"><span class="mtv-chapter-title">
Capitulo 109
<time datetime="2026-12-19T05:04:53+00:00">19/12/2026</time>
</span></span></a>
<nav class="mtv-pagination" aria-label="Paginação"><span>Página 1 de 2</span><a class="mtv-button mtv-secondary" href="/obra/o-recluso-supremo/?mt_chapter_page=2">Próxima</a></nav>
</section>
</body></html>`

// montetaiPageTwoHTML is the second page: its last chapter, with no link on.
const montetaiPageTwoHTML = `<html><body><h1 id="mtv-work-title">O Recluso Supremo</h1>
<section class="mtv-work-chapters">
<a class="mtv-chapter" href="https://montetaiscanlator.xyz/obra/o-recluso-supremo/capitulo-1/">
<span class="mtv-work-chapter-copy"><span class="mtv-chapter-title">
Capitulo 1
<time datetime="2026-01-01T00:00:00+00:00">01/01/2026</time>
</span></span></a>
</section></body></html>`

func TestMontetaiPagedSeries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("mt_chapter_page") {
		case "":
			_, _ = w.Write([]byte(montetaiPageOneHTML))
		case "2":
			_, _ = w.Write([]byte(montetaiPageTwoHTML))
		default:
			// past the last page the list is empty, which ends the walk
			_, _ = w.Write([]byte(`<html><body><h1 id="mtv-work-title">O Recluso Supremo</h1></body></html>`))
		}
	}))
	t.Cleanup(srv.Close)

	m := NewPlainHTML(&Grabber{URL: srv.URL + "/obra/o-recluso-supremo/", Settings: &Settings{}})
	ok, err := m.Test()
	if err != nil || !ok {
		t.Fatalf("Test() = %v, %v; want the series to match", ok, err)
	}
	if m.site.Rows != "a.mtv-chapter[href]" {
		t.Errorf("Test() matched with selector %q, want the montetai one (an earlier entry shadows it)", m.site.Rows)
	}

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error: %v", err)
	}
	if title != "O Recluso Supremo" {
		t.Errorf("FetchTitle() = %q", title)
	}

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	wantNumbers := []float64{110, 109, 1}
	if len(chapters) != len(wantNumbers) {
		t.Fatalf("FetchChapters() returned %d chapters, want %d", len(chapters), len(wantNumbers))
	}
	for i, want := range wantNumbers {
		if got := chapters[i].GetNumber(); got != want {
			t.Errorf("chapter %d number = %v, want %v", i, got, want)
		}
	}
}

// TestMontetaiMovedSeriesPaged pastes the old /manga/ link: it redirects to
// /obra/ and drops the query, so the chapters' second page is read from the
// URL the redirect ended at
func TestMontetaiMovedSeriesPaged(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/manga/o-recluso-supremo/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/obra/o-recluso-supremo/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/obra/o-recluso-supremo/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("mt_chapter_page") == "2" {
			_, _ = w.Write([]byte(montetaiPageTwoHTML))
			return
		}
		_, _ = w.Write([]byte(montetaiPageOneHTML))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	m := NewPlainHTML(&Grabber{URL: srv.URL + "/manga/o-recluso-supremo/", Settings: &Settings{}})
	if ok, err := m.Test(); err != nil || !ok {
		t.Fatalf("Test() = %v, %v; want the series to match", ok, err)
	}

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	if len(chapters) != 3 {
		t.Fatalf("FetchChapters() returned %d chapters, want 3 (the second page was not read)", len(chapters))
	}
}
