// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"os"
	"strings"
	"testing"

	mhttp "github.com/elboletaire/manga-downloader/http"
)

const (
	mangagoSeriesURL  = "https://www.mangago.me/read-manga/desire_me_if_you_can/"
	mangagoChapterURL = "https://www.mangago.me/read-manga/desire_me_if_you_can/uu/br_chapter-472620/pg-1/"
)

// mangagoFixture returns the trimmed page at testdata/linked/mangago
func mangagoFixture(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile("testdata/linked/mangago/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// mangagoStub answers every request with body, as the page on the other side
func mangagoStub(t *testing.T, body string) {
	t.Helper()
	mhttp.SetRoundTripper(&countingRoundTripper{body: body})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })
}

func TestMangagoTest(t *testing.T) {
	cases := map[string]bool{
		mangagoSeriesURL:                          true,
		mangagoChapterURL:                         true,
		"https://mangago.me/read-manga/x/":        true,
		"https://example.com/read-manga/x/":       false,
		"https://mangago.media.com/read-manga/x/": false,
	}
	for u, want := range cases {
		m := &Mangago{Grabber: &Grabber{URL: u}}
		if got, _ := m.Test(); got != want {
			t.Errorf("Test(%q) = %v, want %v", u, got, want)
		}
	}
}

func TestMangagoTestByMarkup(t *testing.T) {
	const other = "https://example.org/read-manga/desire_me_if_you_can/"

	mangagoStub(t, mangagoFixture(t, "series.html"))
	m := NewMangagoByMarkup(&Grabber{URL: other, link: other, Settings: &Settings{}, identifyPages: newPageCache()})
	if ok, _ := m.Test(); !ok {
		t.Error("a page with the site's chapter table should match")
	}

	mangagoStub(t, "<html></html>")
	m = NewMangagoByMarkup(&Grabber{URL: other, link: other, Settings: &Settings{}, identifyPages: newPageCache()})
	if ok, _ := m.Test(); ok {
		t.Error("a page without the site's markup should not match")
	}

	// the domain-only instance never reads another host's page
	mangagoStub(t, mangagoFixture(t, "series.html"))
	m = NewMangago(&Grabber{URL: other, link: other, Settings: &Settings{}})
	if ok, _ := m.Test(); ok {
		t.Error("the domain instance should not match another host")
	}
}

func TestMangagoFetchTitleAndChapters(t *testing.T) {
	mangagoStub(t, mangagoFixture(t, "series.html"))

	m := NewMangago(&Grabber{URL: mangagoChapterURL, link: mangagoChapterURL, Settings: &Settings{}})

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatal(err)
	}
	if title != "Desire Me if You Can (Yaoi)" {
		t.Errorf("FetchTitle() = %q", title)
	}

	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	// the "Latest" link above the table is another listing and is left out
	if len(chapters) != 4 {
		t.Fatalf("got %d chapters, want 4", len(chapters))
	}

	first := chapters[0].(*MangagoChapter)
	if first.Number != 36 || first.Title != "Season 1 Finale" || first.Label.Style != LabelNumbered {
		t.Errorf("first chapter = %+v", first.Chapter)
	}
	if first.ID != "/read-manga/desire_me_if_you_can/uu/br_chapter-467050/pg-1/" {
		t.Errorf("first chapter ID = %q", first.ID)
	}
	if first.Group != "Dindin_" || len(first.Groups) != 1 || first.Groups[0] != "Dindin_" {
		t.Errorf("first chapter groups = %q %q", first.Group, first.Groups)
	}

	// two releases of Ch.29 stay apart by their uploader and ID
	official, reupload := chapters[2].(*MangagoChapter), chapters[3].(*MangagoChapter)
	if official.Number != 29 || official.Group != "Jujucat" || official.Title != "Official" {
		t.Errorf("official Ch.29 = %+v", official.Chapter)
	}
	if reupload.Number != 29 || reupload.Group != "Dindin_" || reupload.ID == official.ID {
		t.Errorf("second Ch.29 = %+v", reupload.Chapter)
	}
}

func TestMangagoOneshot(t *testing.T) {
	mangagoStub(t, mangagoFixture(t, "look_back.html"))

	look := "https://www.mangago.me/read-manga/look_back/"
	m := NewMangago(&Grabber{URL: look, link: look, Settings: &Settings{}})
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 || len(chapters) != 1 {
		t.Fatalf("got %d chapters, errors %v", len(chapters), errs)
	}

	oneshot := chapters[0].(*MangagoChapter)
	if oneshot.Label.Style != LabelUnnumbered || oneshot.Title != "Oneshot" {
		t.Errorf("one-shot = %+v", oneshot.Chapter)
	}
	if oneshot.Group != "" {
		t.Errorf("one-shot without an uploader got group %q", oneshot.Group)
	}
}

func TestMangagoSeriesNotFound(t *testing.T) {
	rt := &countingRoundTripper{body: mangagoFixture(t, "series.html")}
	mhttp.SetRoundTripper(rt)
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	home := "https://www.mangago.me/home/"
	m := NewMangago(&Grabber{URL: home, link: home, Settings: &Settings{}})
	if _, err := m.FetchTitle(); err == nil {
		t.Fatal("a URL outside /read-manga/{slug}/ should fail")
	}
	if rt.hits.Load() != 0 {
		t.Errorf("fetched %d times for a URL with no series", rt.hits.Load())
	}
}

func TestMangagoFetchChapter(t *testing.T) {
	mangagoStub(t, mangagoFixture(t, "chapter.html"))

	m := NewMangago(&Grabber{URL: mangagoChapterURL, link: mangagoChapterURL, Settings: &Settings{}})
	chapter := &MangagoChapter{
		Chapter: Chapter{Number: 29, Title: "Official", Group: "desirescans", Groups: []string{"desirescans"}},
		URL:     mangagoChapterURL,
	}

	got, err := m.FetchChapter(chapter)
	if err != nil {
		t.Fatal(err)
	}
	// total_pages of Ch.29 on the site
	if len(got.Pages) != 66 || got.PagesCount != 66 {
		t.Fatalf("got %d pages (count %d), want 66", len(got.Pages), got.PagesCount)
	}
	if got.Pages[0].Number != 1 || got.Pages[0].URL != "https://iweb_12.mangapicgallery.com/r/newpiclink/desire_me_if_you_can/472620/472620_61715650.jpg" {
		t.Errorf("first page = %+v", got.Pages[0])
	}
	if got.Group != "desirescans" || len(got.Groups) != 1 {
		t.Errorf("chapter lost its group: %q %q", got.Group, got.Groups)
	}
}

// mangagoEncrypt builds a reader page carrying plain as its page list
func mangagoEncrypt(t *testing.T, plain string) []byte {
	t.Helper()
	block, err := aes.NewCipher(mangagoKey)
	if err != nil {
		t.Fatal(err)
	}
	padded := plain + strings.Repeat("\x00", aes.BlockSize-len(plain)%aes.BlockSize)
	enc := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, mangagoIV).CryptBlocks(enc, []byte(padded))
	return []byte("var imgsrcs = '" + base64.StdEncoding.EncodeToString(enc) + "';")
}

func TestMangagoPages(t *testing.T) {
	page := mangagoEncrypt(t, "https://a.example/1.jpg,https://a.example/2.jpg,1,2")

	urls, err := mangagoPages(page)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(urls, " ") != "https://a.example/1.jpg https://a.example/2.jpg" {
		t.Errorf("mangagoPages() = %q", urls)
	}

	if _, err := mangagoPages([]byte("<html></html>")); err == nil {
		t.Error("a page without a page list should fail")
	}
}

func TestMangagoPagesBadPayload(t *testing.T) {
	cases := map[string]string{
		"not base64":        "var imgsrcs = '!!!';",
		"empty payload":     "var imgsrcs = '';",
		"15 bytes":          "var imgsrcs = '" + base64.StdEncoding.EncodeToString(make([]byte, 15)) + "';",
		"no URLs decrypted": string(mangagoEncrypt(t, "1,2,3")),
	}
	for name, page := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := mangagoPages([]byte(page)); err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestMangagoLinkRoundTrip(t *testing.T) {
	fixtures := map[string]string{
		mangagoSeriesURL: "mangago/series.html",
	}
	listed := "/read-manga/desire_me_if_you_can/uu/br_chapter-464171/pg-1/"
	linkRoundTrip(t, func(g *Grabber) Site { return NewMangago(g) }, fixtures, []linkCase{
		{link: mangagoSeriesURL, wantID: ""},
		{link: "https://mangago.me/read-manga/desire_me_if_you_can/", wantID: ""},
		{link: "https://www.mangago.me/read-manga/desire_me_if_you_can/uu/br_chapter-464171/pg-1/", wantID: listed},
		{link: "https://mangago.me/read-manga/desire_me_if_you_can/uu/br_chapter-464171/pg-1/", wantID: listed},
		{link: "https://www.mangago.me/read-manga/desire_me_if_you_can/uu/br_chapter-464171/pg-1", wantID: listed},
		{link: "https://www.mangago.me/read-manga/desire_me_if_you_can/uu/br_chapter-464171/pg-7/", wantID: listed},
		{link: "https://www.mangago.me/read-manga/desire_me_if_you_can/uu/br_chapter-464171/pg-1/?x=1", wantID: listed},
		{link: "https://www.mangago.me/read-manga/desire_me_if_you_can/uu/br_chapter-464171/pg-1/#p", wantID: listed},
		{link: "https://www.mangago.me/read-manga/desire_me_if_you_can/uu/br_chapter-472620/pg-1/", wantID: "/read-manga/desire_me_if_you_can/uu/br_chapter-472620/pg-1/"},
	})
}
