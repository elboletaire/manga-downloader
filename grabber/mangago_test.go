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
	mangagoChapterURL = "https://www.mangago.me/read-manga/desire_me_if_you_can/uu/br_chapter-464171/pg-1/"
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

func TestMangagoTest(t *testing.T) {
	cases := map[string]bool{
		mangagoSeriesURL:                    true,
		mangagoChapterURL:                   true,
		"https://mangago.me/read-manga/x/":  true,
		"https://example.com/read-manga/x/": false,
	}
	for u, want := range cases {
		m := &Mangago{Grabber: &Grabber{URL: u}}
		if got, _ := m.Test(); got != want {
			t.Errorf("Test(%q) = %v, want %v", u, got, want)
		}
	}
}

func TestMangagoFetchTitleAndChapters(t *testing.T) {
	mhttp.SetRoundTripper(&countingRoundTripper{body: mangagoFixture(t, "series.html")})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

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
	if len(chapters) != 3 {
		t.Fatalf("got %d chapters, want 3", len(chapters))
	}

	first := chapters[0].(*MangagoChapter)
	if first.Number != 36 || first.Title != "Season 1 Finale" || first.Label.Style != LabelNumbered {
		t.Errorf("first chapter = %+v", first.Chapter)
	}
	if first.ID != "/read-manga/desire_me_if_you_can/uu/br_chapter-467050/pg-1/" {
		t.Errorf("first chapter ID = %q", first.ID)
	}

	oneshot := chapters[2].(*MangagoChapter)
	if oneshot.Label.Style != LabelUnnumbered || oneshot.Title != "" {
		t.Errorf("one-shot = %+v", oneshot.Chapter)
	}
}

func TestMangagoFetchChapter(t *testing.T) {
	mhttp.SetRoundTripper(&countingRoundTripper{body: mangagoFixture(t, "chapter.html")})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	m := NewMangago(&Grabber{URL: mangagoChapterURL, link: mangagoChapterURL, Settings: &Settings{}})
	chapter := &MangagoChapter{Chapter: Chapter{Number: 29, Title: "Official"}, URL: mangagoChapterURL}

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
}

func TestMangagoPages(t *testing.T) {
	// a list built here, so the test doesn't depend on a real chapter
	plain := "https://a.example/1.jpg,https://a.example/2.jpg,1,2"
	block, err := aes.NewCipher(mangagoKey)
	if err != nil {
		t.Fatal(err)
	}
	padded := plain + strings.Repeat("\x00", aes.BlockSize-len(plain)%aes.BlockSize)
	enc := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, mangagoIV).CryptBlocks(enc, []byte(padded))
	page := "var imgsrcs = '" + base64.StdEncoding.EncodeToString(enc) + "';"

	urls, err := mangagoPages([]byte(page))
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

func TestMangagoLinkedID(t *testing.T) {
	fixtures := map[string]string{
		mangagoSeriesURL: "mangago/series.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewMangago(g) }, fixtures, []linkCase{
		{link: mangagoSeriesURL, wantID: ""},
		{link: mangagoChapterURL, wantID: "/read-manga/desire_me_if_you_can/uu/br_chapter-464171/pg-1/"},
		{link: mangagoChapterURL + "?x=1", wantID: "/read-manga/desire_me_if_you_can/uu/br_chapter-464171/pg-1/"},
		{link: mangagoChapterURL + "#p", wantID: "/read-manga/desire_me_if_you_can/uu/br_chapter-464171/pg-1/"},
	})
}
