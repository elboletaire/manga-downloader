// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import "testing"

// linkedGrabber is the Grabber NewSite makes for a pasted URL
func linkedGrabber(u string) *Grabber {
	return &Grabber{URL: u, Settings: &Settings{}, link: u}
}

// each API grabber names the release a chapter link points at by the exact
// Chapter.ID its listing gives it, and nothing for a series link (#505)
func TestChapterLinkIDs(t *testing.T) {
	cases := []struct {
		site string
		new  func(*Grabber) Linker
		// links maps a pasted URL to the ID it names, "" for none
		links map[string]string
	}{
		{"mangadex", func(g *Grabber) Linker { return NewMangadex(g) }, map[string]string{
			"https://mangadex.org/chapter/c780a907-8cf7-4d64-97fd-750519f8ff79":         "c780a907-8cf7-4d64-97fd-750519f8ff79",
			"https://www.mangadex.org/chapter/C780A907-8CF7-4D64-97FD-750519F8FF79/2":   "c780a907-8cf7-4d64-97fd-750519f8ff79",
			"https://mangadex.org/title/e7eabe96-aa17-476f-b431-2497d5e9d060/black-clo": "",
		}},
		{"mangaball", func(g *Grabber) Linker { return NewMangaball(g) }, map[string]string{
			"https://mangaball.com/chapter-detail/6a6711d656b91853f2dc9927":     "6a6711d656b91853f2dc9927",
			"https://www.mangaball.net/chapter-detail/6A6711D656B91853F2DC9927": "6a6711d656b91853f2dc9927",
			"https://mangaball.com/title-detail/6a6711d656b91853f2dc0000":       "",
		}},
		{"atsumaru", func(g *Grabber) Linker { return NewAtsumaru(g) }, map[string]string{
			"https://atsu.moe/read/2VgNt/vJly4Skj":         "vJly4Skj",
			"https://www.atsu.moe/read/2VgNt/vJly4Skj?p=3": "vJly4Skj",
			"https://atsu.moe/manga/2VgNt":                 "",
		}},
		{"sacachispa", func(g *Grabber) Linker { return NewSacachispa(g) }, map[string]string{
			"https://sacachispa.site/read/0E1F2A3B-4C5D-6E7F-8091-A2B3C4D5E6F7":       "0e1f2a3b-4c5d-6e7f-8091-a2b3c4d5e6f7",
			"https://sacachispa.site/manga/0e1f2a3b-4c5d-6e7f-8091-a2b3c4d5e6f7/slug": "",
		}},
		{"comici", func(g *Grabber) Linker { return NewComici(g) }, map[string]string{
			"https://comic-growl.com/episodes/80b2ab5c2a2b5":           "80b2ab5c2a2b5",
			"https://bigcomics.jp/comicbro/episodes/80b2ab5c2a2b5?x=1": "80b2ab5c2a2b5",
			"https://comic-growl.com/series/1a2b3c4d5e6f7":             "",
		}},
		{"gigaviewer", func(g *Grabber) Linker { return NewGigaviewer(g) }, map[string]string{
			"https://shonenjumpplus.com/episode/3269754496306260262":    "3269754496306260262",
			"https://shonenjumpplus.com/rss/series/3269754496306260262": "",
		}},
		{"flamecomics", func(g *Grabber) Linker { return NewFlamecomics(g) }, map[string]string{
			"https://flamecomics.xyz/series/2/9a8b7c6d5e4f3a2b":        "9a8b7c6d5e4f3a2b",
			"https://www.flamecomics.xyz/series/2/9a8b7c6d5e4f3a2b/#p": "9a8b7c6d5e4f3a2b",
			"https://flamecomics.xyz/series/154/6kU9AWmb5KYHXLnN":      "6kU9AWmb5KYHXLnN",
			"https://flamecomics.xyz/series/2":                         "",
		}},
		{"fmteam", func(g *Grabber) Linker { return NewFmteam(g) }, map[string]string{
			"https://fmteam.fr/read/batuque/fr/ch/157":           "/read/batuque/fr/ch/157",
			"https://fmteam.fr/read/Batuque/FR/ch/157":           "/read/batuque/fr/ch/157",
			"https://www.fmteam.fr/read/batuque/fr/ch/12.5/?x=1": "/read/batuque/fr/ch/12.5",
			"https://fmteam.fr/comics/batuque":                   "",
		}},
		{"globalcomix", func(g *Grabber) Linker { return NewGlobalcomix(g) }, map[string]string{
			"https://globalcomix.com/read/1F0E3A6C-2B4D-4E8F-9A0B-1C2D3E4F5A6B": "1f0e3a6c-2b4d-4e8f-9a0b-1c2d3e4f5a6b",
			"https://globalcomix.com/c/some-comic":                              "",
		}},
		{"heavenmanga", func(g *Grabber) Linker { return NewHeavenManga(g) }, map[string]string{
			"https://heavenmanga.com/manga/ver/123456":  "123456",
			"https://heavenmanga.com/manga/ver/123456/": "123456",
			"https://heavenmanga.com/manga/one-piece":   "",
		}},
		{"inmanga", func(g *Grabber) Linker { return NewInmanga(g) }, map[string]string{
			"https://inmanga.com/ver/manga/One-Piece/1100/0A1B2C3D-4E5F-6071-8293-A4B5C6D7E8F9": "0A1B2C3D-4E5F-6071-8293-A4B5C6D7E8F9",
			"https://inmanga.com/ver/manga/One-Piece/1100/0a1b2c3d-4e5f-6071-8293-a4b5c6d7e8f9": "0A1B2C3D-4E5F-6071-8293-A4B5C6D7E8F9",
			"https://inmanga.com/ver/manga/One-Piece/dfc7ecb5-e9b3-4aa5-a61b-a498993cd935":      "",
		}},
		{"japscan", func(g *Grabber) Linker { return NewJapscan(g) }, map[string]string{
			"https://www.japscan.foo/manga/one-piece/1100/": "/manga/one-piece/1100/",
			"https://japscan.foo/manga/one-piece/1100.5":    "/manga/one-piece/1100.5/",
			"https://www.japscan.foo/manga/one-piece/":      "",
		}},
		{"komikmanga", func(g *Grabber) Linker { return NewKomikmanga(g) }, map[string]string{
			"https://komikmanga.com/chapter/28347":               "28347",
			"https://komikmanga.com/manga/Unrivaled-Spear-Demon": "",
		}},
		{"luascans", func(g *Grabber) Linker { return NewLuascans(g) }, map[string]string{
			"https://luacomic.org/series/even-today-the-ranker-dreams-of-retirement/chapter-56/": "chapter-56",
			"https://luacomic.org/series/even-today-the-ranker-dreams-of-retirement":             "",
		}},
		{"mangadenizi", func(g *Grabber) Linker { return NewMangadenizi(g) }, map[string]string{
			"https://www.mangadenizi.net/read/one-piece/1193?foo=1": "1193",
			"https://mangadenizi.net/manga/one-piece":               "",
		}},
		{"mangadot", func(g *Grabber) Linker { return NewMangadot(g) }, map[string]string{
			"https://mangadot.net/chapter/39688?source=user": "user:39688",
			"https://mangadot.net/chapter/39688":             "scraper:39688",
			// a whole volume isn't matched to a listed release yet
			"https://mangadot.net/volume/1807006": "",
			"https://mangadot.net/manga/229":      "",
		}},
		{"mangamoins", func(g *Grabber) Linker { return NewMangamoins(g) }, map[string]string{
			"https://mangamoins.com/scan/OP1100": "OP1100",
			"https://mangamoins.com/scan/op1100": "OP1100",
			"https://mangamoins.com/manga/one":   "",
		}},
		{"manganelo", func(g *Grabber) Linker { return NewManganelo(g) }, map[string]string{
			"https://www.mangabats.com/manga/apotheosis/chapter-1297": "chapter-1297",
			"https://www.mangabats.com/manga/apotheosis":              "",
		}},
		{"mangaplus", func(g *Grabber) Linker { return NewMangaplus(g) }, map[string]string{
			"https://mangaplus.shueisha.co.jp/viewer/1000486": "1000486",
			"https://mangaplus.shueisha.co.jp/titles/100020":  "",
		}},
		{"mangataro", func(g *Grabber) Linker { return NewMangataro(g) }, map[string]string{
			// checked against the listing: chapter 1 of One Piece is id 50
			"https://mangataro.org/read/one-piece/ch001-50":     "50",
			"https://mangataro.org/read/some-manga/ch10.5-999/": "999",
			"https://mangataro.org/manga/one-piece":             "",
		}},
		{"roliascan", func(g *Grabber) Linker { return NewRoliascan(g) }, map[string]string{
			"https://roliascan.com/read/no-marriage/ch1-276741/": "276741",
			"https://roliascan.com/manga/no-marriage/":           "",
		}},
		{"manhwa18", func(g *Grabber) Linker { return NewManhwa18(g) }, map[string]string{
			"https://manhwa18.net/manga/some-series/chapter-5": "chapter-5",
			"https://manhwa18.net/manga/some-series":           "",
		}},
		{"naver", func(g *Grabber) Linker { return NewNaver(g) }, map[string]string{
			"https://comic.naver.com/webtoon/detail?titleId=747269&no=12": "12",
			"https://m.comic.naver.com/webtoon/detail?no=012&titleId=1":   "12",
			"https://comic.naver.com/webtoon/list?titleId=747269":         "",
		}},
		{"pizzareader", func(g *Grabber) Linker { return NewPizzaReaderByMarkup(g) }, map[string]string{
			// the API's url, as lupiteam lists it
			"https://lupiteam.net/read/one-piece/it/vol/117/ch/1199/":        "/read/one-piece/it/vol/117/ch/1199",
			"https://lupiteam.net/read/One-Piece/IT/vol/117/ch/1199":         "/read/one-piece/it/vol/117/ch/1199",
			"https://lupiteam.net/read/area-no-kishi/it/vol/30/ch/257/sub/5": "/read/area-no-kishi/it/vol/30/ch/257/sub/5",
			"https://lupiteam.net/comics/one-piece":                          "",
		}},
		{"projectsuki", func(g *Grabber) Linker { return NewProjectsuki(g) }, map[string]string{
			"https://projectsuki.com/read/159270/12910/1": "12910",
			"https://projectsuki.com/read/159270/12910":   "12910",
			"https://projectsuki.com/book/159270":         "",
		}},
		{"qimanga", func(g *Grabber) Linker { return NewQimanga(g) }, map[string]string{
			"https://qimanga.com/series/1234-some-manga/chapter-5": "chapter-5",
			"https://qimanga.com/series/1234-some-manga":           "",
		}},
		{"taiyo", func(g *Grabber) Linker { return NewTaiyo(g) }, map[string]string{
			"https://taiyo.moe/chapter/0A1B2C3D-4E5F-6071-8293-A4B5C6D7E8F9/3": "0a1b2c3d-4e5f-6071-8293-a4b5c6d7e8f9",
			"https://taiyo.moe/chapter/0a1b2c3d-4e5f-6071-8293-a4b5c6d7e8f9":   "0a1b2c3d-4e5f-6071-8293-a4b5c6d7e8f9",
			"https://taiyo.moe/media/0a1b2c3d-4e5f-6071-8293-a4b5c6d7e8f9":     "",
		}},
		{"tanstackcomic", func(g *Grabber) Linker { return NewTanstackComic(g) }, map[string]string{
			"https://vortexscans.org/series/some-manga/chapter-12/": "chapter-12",
			"https://vortexscans.org/series/some-manga":             "",
		}},
		{"toonkotsu", func(g *Grabber) Linker { return NewToonkotsu(g) }, map[string]string{
			// the series page links chapter 37 to 4972384, one of its three
			// listed releases (4972384, 4972755, 5278993)
			"https://toonkotsu.com/title/vuymw7-momogusa-san-ga-monogusa-sugiru/4972384-chapter-37":   "4972384",
			"https://toonkotsu.com/title/vuymw7-momogusa-san-ga-monogusa-sugiru/5278993-chapter-37/1": "5278993",
			// a release without a number is its label's slug after the id
			"https://toonkotsu.com/title/hhimlm-solo-leveling/4575274-side-story-15-the-hours-between": "4575274",
			"https://toonkotsu.com/title/hhimlm-solo-leveling/4575274":                                 "4575274",
			"https://toonkotsu.com/title/vuymw7-momogusa-san-ga-monogusa-sugiru":                       "",
		}},
		{"webtoons", func(g *Grabber) Linker { return NewWebtoons(g) }, map[string]string{
			"https://www.webtoons.com/en/fantasy/tower-of-god/season-1-ep-1/viewer?title_no=95&episode_no=1": "1",
			"https://m.webtoons.com/en/fantasy/tower-of-god/list?title_no=95":                                "",
		}},
		{"weebcentral", func(g *Grabber) Linker { return NewWeebCentral(g) }, map[string]string{
			"https://weebcentral.com/chapters/01M20S9HSSGNNMVT849MH5V86R": "01M20S9HSSGNNMVT849MH5V86R",
			// the listing writes ULIDs upper-case
			"https://weebcentral.com/chapters/01m20s9hssgnnmvt849mh5v86r":          "01M20S9HSSGNNMVT849MH5V86R",
			"https://weebcentral.com/series/01J76XYDXH7KT6AABVG3JAT3ZP/Some-Manga": "",
		}},
		{"fansubscat", func(g *Grabber) Linker { return NewFansubsCat(g) }, map[string]string{
			"https://manga.fansubs.cat/jojo-s-bizarre-adventure-part-1-phantom-blood/jojo-s-en-catala?f=21670": "21670",
			"https://manga.fansubs.cat/jojo-s-bizarre-adventure-part-1-phantom-blood/jojo-s-en-catala":         "",
		}},
	}
	for _, c := range cases {
		t.Run(c.site, func(t *testing.T) {
			for link, want := range c.links {
				if got := c.new(linkedGrabber(link)).LinkedID(); got != want {
					t.Errorf("LinkedID(%s) = %q, want %q", link, got, want)
				}
			}
		})
	}
}

// the link is kept when Test or resolveSeriesURL moves URL to the series, so
// LinkedID reads it once the chapters are fetched
func TestChapterLinkIDAfterResolve(t *testing.T) {
	const reader = "https://atsu.moe/read/2VgNt/vJly4Skj"
	a := NewAtsumaru(linkedGrabber(reader))
	a.resolveSeriesURL()
	if a.URL != "https://atsu.moe/manga/2VgNt" || a.LinkedID() != "vJly4Skj" {
		t.Errorf("after resolveSeriesURL: URL %q, LinkedID %q", a.URL, a.LinkedID())
	}

	// naver rewrites any URL to the series list in Test
	n := NewNaver(linkedGrabber("https://comic.naver.com/webtoon/detail?titleId=747269&no=12"))
	if ok, err := n.Test(); !ok || err != nil {
		t.Fatalf("Test() = %v, %v", ok, err)
	}
	if n.LinkedID() != "12" {
		t.Errorf("after Test: URL %q, LinkedID %q", n.URL, n.LinkedID())
	}
}
