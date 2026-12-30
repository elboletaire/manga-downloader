// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// TestDandadanMangasTest checks the host decides, with a subdomain and a lookalike.
func TestDandadanMangasTest(t *testing.T) {
	yes := func(url string) {
		t.Helper()
		got, err := NewDandadanMangas(&Grabber{URL: url, Settings: &Settings{}}).Test()
		if err != nil || !got {
			t.Errorf("Test(%q) = %v, %v; want true, nil", url, got, err)
		}
	}
	no := func(url string) {
		t.Helper()
		got, err := NewDandadanMangas(&Grabber{URL: url, Settings: &Settings{}}).Test()
		if err != nil || got {
			t.Errorf("Test(%q) = %v, %v; want false, nil", url, got, err)
		}
	}

	yes("https://dandadanmangas.online/")
	yes("https://dandadanmangas.online/chapter/dandadan-chapter-241")
	yes("https://WWW.DANDADANMANGAS.ONLINE/home")
	no("https://mydandadanmangas.online/")
	no("https://dandadanmangas.online.example.com/")
	no("https://w6.dandadan.net/")
}

// TestDandadanMangasChapters reads the chapter sitemap: the "-read" variants
// count as their number, a fraction is N.D, and only /chapter/ URLs are chapters.
func TestDandadanMangasChapters(t *testing.T) {
	d := NewDandadanMangas(&Grabber{URL: "https://dandadanmangas.online/", Settings: &Settings{}})
	locs := []string{
		"https://dandadanmangas.online/chapter/dandadan-chapter-241",
		"https://dandadanmangas.online/chapter/dandadan-chapter-240-read",
		"https://dandadanmangas.online/chapter/dandadan-chapter-92-5-read",
		"https://dandadanmangas.online/manga/dandadan",
		"https://dandadanmangas.online/about/",
	}

	chapters := d.chaptersFromLocs(locs)
	want := []struct {
		num float64
		id  string
	}{
		{241, "/chapter/dandadan-chapter-241"},
		{240, "/chapter/dandadan-chapter-240-read"},
		{92.5, "/chapter/dandadan-chapter-92-5-read"},
	}
	if len(chapters) != len(want) {
		t.Fatalf("got %d chapters, want %d", len(chapters), len(want))
	}
	for i, w := range want {
		c := chapters[i].(*SitemapChapter)
		if c.GetNumber() != w.num {
			t.Errorf("chapter[%d].number = %v, want %v", i, c.GetNumber(), w.num)
		}
		if c.GetID() != w.id {
			t.Errorf("chapter[%d].ID = %q, want %q", i, c.GetID(), w.id)
		}
	}
}

// dandadanReader is a trimmed reader from the chapter page: the Alpine config
// that carries totalPages and one .reader-page per image.
const dandadanReader = `<div x-data="readerComponent({
        infinite: true,
        totalPages: %d,
        currentNum: 200    })" class="w-full">
    <div class="reader-page relative rounded-xl">
        <img x-ref="pageImg" src="https://dandadanmangas.online/uploads/chapters/dandadan_ch-200_page-001.webp"
            data-src="https://dandadanmangas.online/uploads/chapters/dandadan_ch-200_page-001.webp" alt="Dandadan - Chapter 200 - Page 1">
    </div>
    <div class="reader-page relative rounded-xl">
        <img x-ref="pageImg" src="https://dandadanmangas.online/uploads/chapters/dandadan_ch-200_page-002.webp"
            data-src="https://dandadanmangas.online/uploads/chapters/dandadan_ch-200_page-002.webp" alt="Dandadan - Chapter 200 - Page 2">
    </div>
</div>`

// TestDandadanMangasPages reads the pages of a reader and fails a set that
// doesn't match the reader's totalPages.
func TestDandadanMangasPages(t *testing.T) {
	read := func(total string) ([]Page, error) {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(total))
		if err != nil {
			t.Fatal(err)
		}
		return dandadanMangasPages(doc, "Chapter 200")
	}

	pages, err := read(strings.Replace(dandadanReader, "%d", "2", 1))
	if err != nil {
		t.Fatalf("dandadanMangasPages: %v", err)
	}
	if len(pages) != 2 || pages[1].Number != 2 ||
		pages[1].URL != "https://dandadanmangas.online/uploads/chapters/dandadan_ch-200_page-002.webp" {
		t.Errorf("pages = %+v, want two pages numbered from 1", pages)
	}

	if _, err := read(strings.Replace(dandadanReader, "%d", "3", 1)); err == nil {
		t.Error("a reader with 3 pages read 2: want an error, got none")
	}
}

// TestDandadanMangasLinkRoundTrip lands pasted chapter links on the chapter they
// name, read from the sitemap. The series root and /about/ name nothing.
func TestDandadanMangasLinkRoundTrip(t *testing.T) {
	const root = "https://dandadanmangas.online"
	fixtures := map[string]string{
		root:                          "dandadanmangas/home.html",
		root + "/robots.txt":          "dandadanmangas/robots.txt",
		root + "/sitemap.xml":         "dandadanmangas/sitemap.xml",
		root + "/chapter-sitemap.xml": "dandadanmangas/chapter-sitemap.xml",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewDandadanMangas(g) }, fixtures, []linkCase{
		{link: root + "/chapter/dandadan-chapter-241", wantID: "/chapter/dandadan-chapter-241"},
		{link: root + "/chapter/dandadan-chapter-240-read", wantID: "/chapter/dandadan-chapter-240-read"},
		{link: root + "/chapter/dandadan-chapter-92-5-read/", wantID: "/chapter/dandadan-chapter-92-5-read"},
		{link: root + "/", wantID: ""},
		{link: root + "/about/", wantID: ""},
	})
}
