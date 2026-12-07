// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// lectorxdFixtureSeries parses the recorded series page of Oda de los valientes
// (testdata/lectorxd/series.html): 25 releases, chapter 18 in two, chapter 0 in two
func lectorxdFixtureSeries(t *testing.T) *lectorxdSeries {
	t.Helper()

	page, err := os.ReadFile("testdata/lectorxd/series.html")
	if err != nil {
		t.Fatal(err)
	}
	series, err := parseLectorXDSeries(string(page))
	if err != nil {
		t.Fatal(err)
	}

	return series
}

// lectorxdFixtureLinked returns a grabber on the Oda series page with its releases listed, pasted as link
func lectorxdFixtureLinked(t *testing.T, link string) *LectorXD {
	t.Helper()

	l := &LectorXD{
		Grabber: &Grabber{URL: "https://lectorxd.com/manhwa/oda-de-los-valientes", link: link},
		series:  lectorxdFixtureSeries(t),
	}
	if _, errs := l.FetchChapters(); len(errs) > 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}

	return l
}

func TestLectorXDResolveSeriesURL(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"https://lectorxd.com/manhwa/x/leer/18?g=112", "https://lectorxd.com/manhwa/x"},
		{"https://lectorxd.com/manhwa/x/", "https://lectorxd.com/manhwa/x"},
		{"https://lectorxd.com/manga/x#frag", "https://lectorxd.com/manga/x"},
		{"https://www.lectorxd.com/manhwa/x/leer/18", "https://www.lectorxd.com/manhwa/x"},
		{"https://lectorxd.com/one_shot/encuentra-a-kim-dae-ri/leer/1.1", "https://lectorxd.com/one_shot/encuentra-a-kim-dae-ri"},
		{"https://lectorxd.com/doujinshi/onani-master-kurosawa/leer/31.1", "https://lectorxd.com/doujinshi/onani-master-kurosawa"},
		{"https://lectorxd.com/manga/junket-bank/leer/51", "https://lectorxd.com/manga/junket-bank"},
		{"https://lectorxd.com/manhua/la-leyenda-de-la-estrella-general/leer/402", "https://lectorxd.com/manhua/la-leyenda-de-la-estrella-general"},
	}

	for _, c := range cases {
		l := &LectorXD{Grabber: &Grabber{URL: c.input}}
		l.resolveSeriesURL()
		if l.URL != c.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", c.input, l.URL, c.want)
		}
	}
}

func TestLectorXDTest(t *testing.T) {
	cases := []struct {
		input   string
		want    bool
		wantErr error
	}{
		{"https://lectorxd.com/manga/junket-bank", true, nil},
		{"https://lectorxd.com/manhua/la-leyenda-de-la-estrella-general", true, nil},
		{"https://lectorxd.com/one_shot/gokurakugai-sanbandoori-no-ken", true, nil},
		{"https://lectorxd.com/doujinshi/nobara-mala", true, nil},
		{"https://lectorxd.com/manhwa/overgeared", true, nil},
		{"https://www.lectorxd.com/manhwa/overgeared", true, nil},
		{"https://lectorxd.com/novela/favorecido-por-el-dios-exterior", false, errNovel},
		{"https://lectorxd.com/novela/favorecido-por-el-dios-exterior/leer/7?g=135", false, errNovel},
		{"https://lectorxd.com/grupos/lyvt", false, nil},
		{"https://lectorxd.com/catalogo", false, nil},
		{"https://lectorxd.com/", false, nil},
		{"https://example.com/manga/x", false, nil},
	}

	for _, c := range cases {
		l := &LectorXD{Grabber: &Grabber{URL: c.input}}
		got, err := l.Test()
		if got != c.want || err != c.wantErr {
			t.Errorf("Test(%q) = %v, %v; want %v, %v", c.input, got, err, c.want, c.wantErr)
		}
	}
}

func TestLectorXDParseSeries(t *testing.T) {
	series := lectorxdFixtureSeries(t)
	if series.title != "Oda de los valientes" {
		t.Errorf("title = %q", series.title)
	}
	if len(series.chapters) != 25 {
		t.Fatalf("got %d releases, want 25 (one per listed object)", len(series.chapters))
	}

	l := &LectorXD{Grabber: &Grabber{URL: "https://lectorxd.com/manhwa/oda-de-los-valientes"}, series: series}
	chapters, errs := l.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if len(chapters) != 25 {
		t.Fatalf("got %d chapters, want 25", len(chapters))
	}

	var eighteen, zero []*LectorXDChapter
	for _, c := range chapters {
		ch := c.(*LectorXDChapter)
		switch ch.Number {
		case 18:
			eighteen = append(eighteen, ch)
		case 0:
			zero = append(zero, ch)
		}
		if ch.Label.Style != LabelNumbered {
			t.Errorf("chapter %s: label %v", ch.ID, ch.Label.Style)
		}
	}

	if len(eighteen) != 2 {
		t.Fatalf("got %d releases of chapter 18, want 2", len(eighteen))
	}
	if eighteen[0].ID != "632174" || eighteen[0].URL != "https://lectorxd.com/manhwa/oda-de-los-valientes/leer/18" || eighteen[0].Group != "" {
		t.Errorf("site upload: ID %q URL %q group %q", eighteen[0].ID, eighteen[0].URL, eighteen[0].Group)
	}
	if eighteen[1].ID != "632141" || eighteen[1].URL != "https://lectorxd.com/manhwa/oda-de-los-valientes/leer/18?g=112" || eighteen[1].Group != "Subeloquetegutaaa" {
		t.Errorf("group release: ID %q URL %q group %q", eighteen[1].ID, eighteen[1].URL, eighteen[1].Group)
	}

	if len(zero) != 2 {
		t.Fatalf("got %d releases of chapter 0, want 2", len(zero))
	}
	if zero[1].ID != "470269" || zero[1].Title != "El comiezo" || zero[1].Group != "Lyvt" {
		t.Errorf("group 46's chapter 0: ID %q title %q group %q", zero[1].ID, zero[1].Title, zero[1].Group)
	}

	// the site's "Capítulo N" titles carry no title of their own
	if zero[0].Title != "" {
		t.Errorf("site upload's title = %q, want empty", zero[0].Title)
	}

	for _, want := range []float64{0.1, 0.5, 1.1, 1.2} {
		if !slices.ContainsFunc(chapters, func(c Filterable) bool { return c.GetNumber() == want }) {
			t.Errorf("chapter %v not listed", want)
		}
	}
}

func TestLectorXDParseSeriesFixtures(t *testing.T) {
	empty, err := os.ReadFile("testdata/lectorxd/empty-series.html")
	if err != nil {
		t.Fatal(err)
	}
	series, err := parseLectorXDSeries(string(empty))
	if err != nil {
		t.Fatal(err)
	}
	l := &LectorXD{Grabber: &Grabber{URL: "https://lectorxd.com/doujinshi/x"}, series: series}
	if _, errs := l.FetchChapters(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "no chapters") {
		t.Errorf("empty list: got %v, want the no-chapters error", errs)
	}

	novela, err := os.ReadFile("testdata/lectorxd/novela-series.html")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseLectorXDSeries(string(novela)); err != errNovel {
		t.Errorf("novela: got %v, want errNovel", err)
	}

	if _, err := parseLectorXDSeries("<html><body><h1>x</h1></body></html>"); err == nil || !strings.Contains(err.Error(), "could not find the chapter list") {
		t.Errorf("no island: got %v", err)
	}
}

func TestLectorXDLinkedID(t *testing.T) {
	cases := map[string]string{
		"https://lectorxd.com/manhwa/oda-de-los-valientes/leer/18?g=112":               "632141",
		"https://www.lectorxd.com/manhwa/oda-de-los-valientes/leer/18/?g=112&x=1#frag": "632141",
		"https://lectorxd.com/manhwa/oda-de-los-valientes/leer/18":                     "632174",
		"https://lectorxd.com/manhwa/oda-de-los-valientes/leer/18#top":                 "632174",
		"https://lectorxd.com/manhwa/oda-de-los-valientes/leer/18?x=1":                 "632174",
		"https://lectorxd.com/manhwa/oda-de-los-valientes/leer/17":                     "610310",
		"https://lectorxd.com/manhwa/oda-de-los-valientes/leer/0?g=46":                 "470269",
		"https://lectorxd.com/manhwa/oda-de-los-valientes/leer/0":                      "470347",
		"https://lectorxd.com/manhwa/oda-de-los-valientes/leer/18?g=999":               "",
		"https://lectorxd.com/manhwa/oda-de-los-valientes/leer/999":                    "",
		"https://lectorxd.com/manhwa/oda-de-los-valientes":                             "",
		"https://lectorxd.com/manhwa/oda-de-los-valientes/":                            "",
	}
	for link, want := range cases {
		l := lectorxdFixtureLinked(t, link)
		if got := l.LinkedID(); got != want {
			t.Errorf("LinkedID(%s) = %q, want %q", link, got, want)
		}
	}
}

func TestLectorXDPages(t *testing.T) {
	page, err := os.ReadFile("testdata/lectorxd/reader.html")
	if err != nil {
		t.Fatal(err)
	}

	got, err := lectorxdPages(string(page))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"https://s2.cdnlxd.xyz/mangas/oda-de-los-valientes/chapters/18_632141/001.webp",
		"https://s2.cdnlxd.xyz/mangas/oda-de-los-valientes/chapters/18_632141/002.webp",
		"https://s2.cdnlxd.xyz/mangas/oda-de-los-valientes/chapters/18_632141/003.webp",
		"https://s2.cdnlxd.xyz/mangas/oda-de-los-valientes/chapters/18_632141/004.webp",
	}
	if !slices.Equal(got, want) {
		t.Errorf("lectorxdPages() = %v, want %v", got, want)
	}
}

func TestLectorXDCheckRelease(t *testing.T) {
	page, err := os.ReadFile("testdata/lectorxd/reader.html")
	if err != nil {
		t.Fatal(err)
	}

	if err := lectorxdCheckRelease(string(page), "632141"); err != nil {
		t.Errorf("matching release: %v", err)
	}
	if err := lectorxdCheckRelease(string(page), "632174"); err == nil {
		t.Error("another release shown: want an error")
	}
	if err := lectorxdCheckRelease("<html><body></body></html>", "632174"); err != nil {
		t.Errorf("no island: %v", err)
	}
}
