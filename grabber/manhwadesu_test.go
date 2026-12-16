// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func manhwadesuFixture(t *testing.T, name string) *goquery.Document {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "manhwadesu", name))
	if err != nil {
		t.Fatal(err)
	}
	return docFromHTML(t, string(data))
}

func TestManhwadesuHosts(t *testing.T) {
	for _, host := range []string{"manhwadesu.email", "www.manhwadesu.email", "manhwadesu.wiki"} {
		if _, ok := matchBrowserSelector(host); !ok {
			t.Errorf("no browser entry for %s", host)
		}
	}
}

func TestManhwadesuChapters(t *testing.T) {
	sel, ok := matchBrowserSelector("manhwadesu.email")
	if !ok {
		t.Fatal("no manhwadesu.email entry")
	}
	m := PlainHTML{Grabber: &Grabber{URL: "https://manhwadesu.email/komik/wireless-onahole/"}, site: sel.SiteSelector}
	m.doc = manhwadesuFixture(t, "series.html")
	m.rows = m.doc.Find(m.site.Rows)

	if got := m.doc.Find(m.site.Title).Text(); got != "Wireless Onahole" {
		t.Errorf("title = %q", got)
	}
	chapters, errs := m.FetchChapters()
	if len(errs) != 0 || len(chapters) != 3 {
		t.Fatalf("chapters = %d, errs = %v", len(chapters), errs)
	}
	if chapters[0].GetNumber() != 135 || chapters[2].GetNumber() != 62 {
		t.Errorf("numbers = %v, %v", chapters[0].GetNumber(), chapters[2].GetNumber())
	}
	if got := chapters[2].(*PlainHTMLChapter).URL; got != "https://manhwadesu.email/wireless-onahole-chapter-62/" {
		t.Errorf("url = %q", got)
	}
}

func TestManhwadesuReaderImagesAndSeriesLink(t *testing.T) {
	sel, ok := matchBrowserSelector("manhwadesu.email")
	if !ok {
		t.Fatal("no manhwadesu.email entry")
	}
	doc := manhwadesuFixture(t, "chapter.html")
	m := &PlainHTMLBrowser{
		PlainHTML: &PlainHTML{Grabber: &Grabber{URL: "https://manhwadesu.email/wireless-onahole-chapter-62/"}, site: sel.SiteSelector},
		selector:  sel,
	}
	f := &PlainHTMLChapter{Chapter: Chapter{Title: "Chapter 62", Number: 62}, URL: "https://manhwadesu.email/wireless-onahole-chapter-62/"}
	chapter, err := m.readerChapter(f, doc)
	if err != nil {
		t.Fatalf("readerChapter() error = %v", err)
	}
	want := []string{
		"https://cdn.gilakomik.id/wireless-onahole/chapter-62/image-1.webp",
		"https://cdn.gilakomik.id/wireless-onahole/chapter-62/image-2.webp",
		"https://cdn.gilakomik.id/wireless-onahole/chapter-62/image-3.webp",
	}
	var got []string
	for _, p := range chapter.Pages {
		got = append(got, p.URL)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pages = %v, want %v", got, want)
	}
	if got := doc.Find(sel.SeriesLink).AttrOr("href", ""); got != "https://manhwadesu.email/komik/wireless-onahole/" {
		t.Errorf("SeriesLink href = %q", got)
	}
}
