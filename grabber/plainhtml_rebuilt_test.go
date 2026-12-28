// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"slices"
	"testing"
)

// TestRebuiltThemes reads the sites whose rebuilt theme broke the entry (or the
// grabber) that read them before: the series, its chapters and a reader's pages,
// from both a series and a chapter link
func TestRebuiltThemes(t *testing.T) {
	cases := []struct {
		name, origin, series, chapter string
		routes                        map[string]string
		title                         string
		numbers                       []float64
		pages                         []string
	}{
		{
			name:    "hentai-origines.com",
			origin:  "https://hentai-origines.com",
			series:  "/manga/stop-smoking/",
			chapter: "/manga/stop-smoking/chapitre-57/",
			routes: map[string]string{
				"/manga/stop-smoking/":             "hentaiorigines_series.html",
				"/manga/stop-smoking/chapitre-57/": "hentaiorigines_chapter.html",
			},
			title:   "Stop Smoking",
			numbers: []float64{122, 57},
			pages: []string{
				"/wp-content/uploads/WP-manga/data/manga_671c75d1eb7d8/42afda76312feee836d9caf03a457417/000.jpg",
				"/wp-content/uploads/WP-manga/data/manga_671c75d1eb7d8/42afda76312feee836d9caf03a457417/001.jpg",
			},
		},
		{
			name:    "mangaxhentai.com",
			origin:  "https://mangaxhentai.com",
			series:  "/manga/the-intentions-of-the-neighborhood-meeting/",
			chapter: "/manga/the-intentions-of-the-neighborhood-meeting/chapter-12/",
			routes: map[string]string{
				"/manga/the-intentions-of-the-neighborhood-meeting/":            "mangaxhentai_series.html",
				"/manga/the-intentions-of-the-neighborhood-meeting/chapter-12/": "mangaxhentai_chapter.html",
			},
			title:   "السعي وراء جميلات الحي",
			numbers: []float64{24, 12},
			pages: []string{
				"https://cdn.mangaxhentai.com/manga/e82378e4/chapters/9c6093fb/001.webp",
				"https://cdn.mangaxhentai.com/manga/e82378e4/chapters/9c6093fb/002.webp",
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base, _ := newFixtureServer(t, c.origin, c.routes)

			for _, path := range []string{c.series, c.chapter} {
				site, errs := NewSite(base+path, &Settings{})
				m, ok := site.(*PlainHTML)
				if !ok {
					t.Fatalf("NewSite(%s) = %T (%v), want *PlainHTML", path, site, errs)
				}
				if title, err := m.FetchTitle(); err != nil || title != c.title {
					t.Errorf("FetchTitle() = %q, %v; want %q", title, err, c.title)
				}
				chapters, errs := m.FetchChapters()
				if len(errs) > 0 {
					t.Fatal(errs)
				}
				var numbers []float64
				for _, ch := range chapters {
					numbers = append(numbers, ch.GetNumber())
					if ch.GetTitle() != "" {
						t.Errorf("chapter %v title = %q, want none", ch.GetNumber(), ch.GetTitle())
					}
				}
				slices.Sort(numbers)
				want := slices.Sorted(slices.Values(c.numbers))
				if !slices.Equal(numbers, want) {
					t.Fatalf("chapters = %v, want %v", numbers, want)
				}

				i := slices.IndexFunc(chapters, func(f Filterable) bool { return f.GetNumber() == c.numbers[1] })
				chapter, err := m.FetchChapter(chapters[i])
				if err != nil {
					t.Fatal(err)
				}
				var pages []string
				for _, p := range chapter.Pages {
					pages = append(pages, p.URL)
				}
				wantPages := slices.Clone(c.pages)
				for i, p := range wantPages {
					if p[0] == '/' {
						wantPages[i] = base + p
					}
				}
				if !slices.Equal(pages, wantPages) {
					t.Errorf("pages = %q, want %q", pages, wantPages)
				}
			}
		})
	}
}
