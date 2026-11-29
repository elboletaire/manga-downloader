// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

// a pasted link names a listed release however its URL is spelt, and never by
// the numbers it holds (#505)
func TestSameRelease(t *testing.T) {
	const listed = "https://example.com/manga/one/chapter-5/"
	zonatmo := regexp.MustCompile(`/view_uploads/(\d+)`)
	cases := []struct {
		name string
		link string
		u    string
		idRe *regexp.Regexp
		want bool
	}{
		{"the same URL", listed, listed, nil, true},
		{"www.", "https://www.example.com/manga/one/chapter-5/", listed, nil, true},
		{"no trailing slash", "https://example.com/manga/one/chapter-5", listed, nil, true},
		{"a query of its own", "https://example.com/manga/one/chapter-5/?style=list&utm_source=x", listed, nil, true},
		{"a fragment", "https://example.com/manga/one/chapter-5/#page-3", listed, nil, true},
		{"another chapter", "https://example.com/manga/one/chapter-50/", listed, nil, false},
		{"the series", "https://example.com/manga/one/", listed, nil, false},
		{"a query that is the release", "https://example.com/read?ch=6", "https://example.com/read?ch=5", nil, false},
		{"the same query, reordered", "https://example.com/read?s=1&ch=5", "https://example.com/read?ch=5&s=1", nil, true},
		{"IDRe", "https://zonatmo.org/view_uploads/123", "https://zonatmo.org/view_uploads/123", zonatmo, true},
		{"IDRe, another upload", "https://zonatmo.org/view_uploads/124", "https://zonatmo.org/view_uploads/123", zonatmo, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := sameRelease(c.link, c.u, c.idRe); got != c.want {
				t.Errorf("sameRelease(%q, %q) = %v, want %v", c.link, c.u, got, c.want)
			}
		})
	}
}

// LinkedID names the listed release a chapter link resolved to its series is,
// and nothing for a series link (#505)
func TestPlainHTMLLinkedID(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	rows := `<div id="chapters">` +
		`<a href="/chapter/bbb/" class="group"><span class="text-sm truncate">Chapter 5</span></a>` +
		`<a href="/chapter/aaa/" class="group"><span class="text-sm truncate">Chapter 4</span></a>` +
		`</div>`
	reader := `<html><body>` +
		`<h1><span><a href="/series/my-manga/">My Series</a> - Chapter 4</span></h1>` + rows +
		`<div id="pages"><img src="/placeholder.svg" uid="img1" class="lazy"/></div>` +
		`<script>let realUrl = ` + "`https://cdn.example.org/uploads/${uid}`" + `;</script>` +
		`</body></html>`
	mux.HandleFunc("/series/my-manga/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><h1>My Series</h1>`+rows+`</body></html>`)
	})
	mux.HandleFunc("/chapter/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, reader)
	})

	cases := []struct {
		name      string
		link      string
		want      string
		wantIndex int
	}{
		{"a listed chapter", srv.URL + "/chapter/aaa", "/chapter/aaa/", 1},
		{"with a query and fragment", srv.URL + "/chapter/bbb/?style=list#p2", "/chapter/bbb/", 0},
		// named, so the front ends warn instead of landing on another chapter
		{"a chapter the listing lacks", srv.URL + "/chapter/zzz/", "/chapter/zzz/", -1},
		// a page of a listed chapter's reader isn't a release of the listing,
		// so it names nothing rather than warning (#529)
		{"a reader page of a chapter", srv.URL + "/chapter/aaa/3/", "", -1},
		{"the series", srv.URL + "/series/my-manga", "", -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := NewPlainHTML(&Grabber{URL: c.link, Settings: &Settings{}})
			if ok, err := m.Test(); err != nil || !ok {
				t.Fatalf("Test() = %v, %v", ok, err)
			}
			chapters, errs := m.FetchChapters()
			if len(errs) > 0 {
				t.Fatal(errs)
			}
			if got := m.LinkedID(); got != c.want {
				t.Errorf("LinkedID() = %q, want %q", got, c.want)
			}
			index, named := LinkedIndex(m, chapters)
			if index != c.wantIndex || named != (c.want != "") {
				t.Errorf("LinkedIndex = %d, %v; want %d, %v", index, named, c.wantIndex, c.want != "")
			}
		})
	}
}

// a reader page that lists the chapters itself is the listing, so the link names
// the chapter only when it's listed there
func TestPlainHTMLLinkedIDReaderListing(t *testing.T) {
	html := `<ul id="chapterlist">
		<li><a href="https://example.com/manga/one/chapter-2/">Chapter 2</a></li>
		<li><a href="https://example.com/manga/one/chapter-1/">Chapter 1</a></li>
	</ul>`
	for link, want := range map[string]string{
		"https://example.com/manga/one/chapter-1/": "/manga/one/chapter-1/",
		"https://example.com/manga/one/chapter-9/": "",
	} {
		m := &PlainHTML{
			Grabber: &Grabber{URL: link},
			link:    link,
			doc:     docFromHTML(t, html),
			site:    SiteSelector{Rows: "#chapterlist li", Chapter: "a", ChapterTitle: "a", Link: "a"},
		}
		m.rows = m.doc.Find(m.site.Rows)
		if _, errs := m.FetchChapters(); len(errs) > 0 {
			t.Fatal(errs)
		}
		if got := m.LinkedID(); got != want {
			t.Errorf("LinkedID(%s) = %q, want %q", link, got, want)
		}
	}
}

// a link names nothing it isn't a release of (#529): the series page a "#" row
// links, a differently spelt path, a page under a chapter. Only a link in the
// releases' folder that the listing lacks warns.
func TestPlainHTMLLinkedIDShapes(t *testing.T) {
	const series = "https://example.com/manga/one/"
	html := `<ul id="chapterlist">
		<li><a href="#">Chapter 24</a></li>
		<li><a href="https://example.com/manga/one/chapter-2/">Chapter 2</a></li>
		<li><a href="https://example.com/manga/one/chapter-1/">Chapter 1</a></li>
	</ul>`
	cases := []struct {
		link, want string
	}{
		// the "#" row resolves to the series page, which it isn't a release of
		{series, ""},
		{"https://example.com/manga/one", ""},
		{"https://example.com/manga/one/chapter-1", "/manga/one/chapter-1/"},
		{"https://example.com/manga/one/chapter-1/2/", ""},
		{"https://example.com/Manga/One/chapter-1/", ""},
		{"https://example.com/manga/one/chapter-9/", "/manga/one/chapter-9/"},
	}
	for _, c := range cases {
		m := &PlainHTML{
			Grabber: &Grabber{URL: series},
			link:    c.link,
			doc:     docFromHTML(t, html),
			site:    SiteSelector{Rows: "#chapterlist li", Chapter: "a", ChapterTitle: "a", Link: "a"},
		}
		m.rows = m.doc.Find(m.site.Rows)
		chapters, errs := m.FetchChapters()
		if len(errs) > 0 || len(chapters) != 3 {
			t.Fatalf("chapters %d, errs %v", len(chapters), errs)
		}
		if got := m.LinkedID(); got != c.want {
			t.Errorf("LinkedID(%s) = %q, want %q", c.link, got, c.want)
		}
		if _, named := LinkedIndex(m, chapters); named != (c.want != "") {
			t.Errorf("LinkedIndex(%s) named = %v, want %v", c.link, named, c.want != "")
		}
	}
}
