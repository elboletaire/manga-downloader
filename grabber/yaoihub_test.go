// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// yaoihubSeriesHTML is a trimmed copy of a yaoihub.io series page: the "Start
// reading" link sits outside the chapter list, each row's "Chapter N" label
// holds a comment node, and the second span is the row's view count.
const yaoihubSeriesHTML = `<html><head><title>My Sadistic Master - yaoihub</title></head><body>
<h1>My Sadistic Master</h1>
<a href="/read/my-sadistic-master-official/chapter-0">Start reading</a>
<ul class="divide-y divide-line">
<li class="group flex items-center"><a class="min-w-0 flex-1" href="/read/my-sadistic-master-official/chapter-48-03"><div><span class="font-semibold">Chapter <!-- -->48.03</span></div><div><time>2 weeks ago</time><span class="flex items-center gap-1">4</span></div></a></li>
<li class="group flex items-center"><a class="min-w-0 flex-1" href="/read/my-sadistic-master-official/chapter-45"><div><span class="font-semibold">Chapter <!-- -->45</span></div><div><time>3 weeks ago</time><span class="flex items-center gap-1">13</span></div></a></li>
</ul>
</body></html>`

// yaoihubReaderHTML is a trimmed copy of a reader page: plain <img> tags on
// the blmanhwa.io host, next to a cover image that must not be read as a page.
const yaoihubReaderHTML = `<html><head><title>My Sadistic Master chapter 45</title></head><body>
<img alt="Hold Over You cover image" src="/cover.webp">
<img src="https://blmanhwa.io/uploads/m/x/c/y/0001.webp" alt="My Sadistic Master chapter 45 image 1" draggable="false">
<img src="https://blmanhwa.io/uploads/m/x/c/y/0002.webp" alt="My Sadistic Master chapter 45 image 2" draggable="false">
</body></html>`

func TestYaoihub(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/read/my-sadistic-master-official", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(yaoihubSeriesHTML))
	})
	mux.HandleFunc("/read/my-sadistic-master-official/chapter-45", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(yaoihubReaderHTML))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	m := NewPlainHTML(&Grabber{URL: srv.URL + "/read/my-sadistic-master-official", Settings: &Settings{}})
	ok, err := m.Test()
	if err != nil || !ok {
		t.Fatalf("Test() = %v, %v; want the series to match", ok, err)
	}
	if m.site.Rows != `ul.divide-y li.group > a[href^="/read/"][href*="/chapter-"]` {
		t.Errorf("Test() matched with selector %q, want the yaoihub one (an earlier entry shadows it)", m.site.Rows)
	}

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error: %v", err)
	}
	if title != "My Sadistic Master" {
		t.Errorf("FetchTitle() = %q, want %q", title, "My Sadistic Master")
	}

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	if len(chapters) != 2 {
		t.Fatalf("FetchChapters() returned %d chapters, want 2", len(chapters))
	}
	for i, want := range []float64{48.03, 45} {
		if got := chapters[i].GetNumber(); got != want {
			t.Errorf("chapter %d number = %v, want %v (the view count must not join the label)", i, got, want)
		}
		if title := chapters[i].(*PlainHTMLChapter).Title; title != "" {
			t.Errorf("chapter %d title = %q, want empty (the label names the chapter)", i, title)
		}
	}
	if label := ChapterLabel(chapters[1]); label != "Chapter 45" {
		t.Errorf("ChapterLabel() = %q, want %q", label, "Chapter 45")
	}

	chapter, err := m.FetchChapter(chapters[1])
	if err != nil {
		t.Fatalf("FetchChapter() error: %v", err)
	}
	if len(chapter.Pages) != 2 {
		t.Fatalf("FetchChapter() returned %d pages, want 2", len(chapter.Pages))
	}
	if chapter.Pages[0].URL != "https://blmanhwa.io/uploads/m/x/c/y/0001.webp" {
		t.Errorf("first page URL = %q", chapter.Pages[0].URL)
	}
}
