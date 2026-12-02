// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import "testing"

// listed is a listing of chapters with these IDs
func listed(ids ...string) Filterables {
	var chapters Filterables
	for _, id := range ids {
		chapters = append(chapters, &Chapter{ID: id})
	}
	return chapters
}

// resolvedGrabber is the Grabber of a pasted link once Test or
// resolveSeriesURL moved URL to series
func resolvedGrabber(link, series string) *Grabber {
	return &Grabber{URL: series, Settings: &Settings{}, link: link}
}

// the grabbers whose Chapter.ID is the chapterURLID of their hrefs name the
// release a chapter link points at in the listing's own form, and nothing for
// a series link (#505). The IDs are as `list --json` shows them.
func TestPathLinkIDs(t *testing.T) {
	tcb := func(series string) func(*Grabber) Linker {
		return func(g *Grabber) Linker {
			t := NewTcb(g)
			t.series = series
			return t
		}
	}
	cases := []struct {
		site string
		new  func(*Grabber) Linker
		// links maps a pasted link to the URL it resolved to and the ID it names
		links map[string][2]string
	}{
		{"mangahere", func(g *Grabber) Linker { return NewMangahere(g) }, map[string][2]string{
			"https://www.mangahere.cc/manga/kengan_omega/c378/1.html":  {"", "/manga/kengan_omega/c378/1.html"},
			"https://newm.mangahere.cc/manga/kengan_omega/c378/7.html": {"", "/manga/kengan_omega/c378/1.html"},
			"https://www.mangahere.cc/manga/one_piece/v98/c1195/":      {"", "/manga/one_piece/v98/c1195/1.html"},
			"https://www.mangahere.cc/manga/kengan_omega/":             {"", ""},
		}},
		{"fanfox", func(g *Grabber) Linker { return NewFanfox(g) }, map[string][2]string{
			"https://m.fanfox.net/manga/battle_through_the_heavens/c527/3.html": {"", "/manga/battle_through_the_heavens/c527/1.html"},
			"https://fanfox.net/manga/battle_through_the_heavens/":              {"", ""},
		}},
		{"mangatown", func(g *Grabber) Linker { return NewMangatown(g) }, map[string][2]string{
			"https://www.mangatown.com/manga/koi_wa_amaagari_no_you_ni/c081/2.html": {"", "/manga/koi_wa_amaagari_no_you_ni/c081/"},
			"https://m.mangatown.com/manga/koi_wa_amaagari_no_you_ni/v01/c002/":     {"", "/manga/koi_wa_amaagari_no_you_ni/v01/c002/"},
			"https://www.mangatown.com/manga/koi_wa_amaagari_no_you_ni/":            {"", ""},
		}},
		{"baozimh", func(g *Grabber) Linker { return NewBaozimh(g) }, map[string][2]string{
			// where page_direct redirects to: the same slots
			"https://www.twbzmg.com/comic/chapter/zhihuojintiandelunhuiqishi-leehyunminiankanara/0_114.html": {"",
				"/user/page_direct?chapter_slot=114&comic_id=zhihuojintiandelunhuiqishi-leehyunminiankanara&section_slot=0"},
			"https://www.twmanga.com/comic/chapter/zhihuojintiandelunhuiqishi-leehyunminiankanara/0_114_2.html": {"",
				"/user/page_direct?chapter_slot=114&comic_id=zhihuojintiandelunhuiqishi-leehyunminiankanara&section_slot=0"},
			"https://www.twmanga.com/user/page_direct?comic_id=zhihuojintiandelunhuiqishi-leehyunminiankanara&section_slot=0&chapter_slot=114&utm=x": {"",
				"/user/page_direct?chapter_slot=114&comic_id=zhihuojintiandelunhuiqishi-leehyunminiankanara&section_slot=0"},
			"https://www.twmanga.com/comic/zhihuojintiandelunhuiqishi-leehyunminiankanara": {"", ""},
		}},
		{"chainsawmanonline", func(g *Grabber) Linker {
			c := NewChainsawManOnline(g)
			c.chapters = listed("/manga/chainsaw-man-chapter-199/")
			return c
		}, map[string][2]string{
			// another page of the site isn't a chapter of the listing
			"https://chainsawman-chapter.online/about/":                          {"", ""},
			"https://chainsawman-chapter.online/manga/chainsaw-man-chapter-200/": {"", "/manga/chainsaw-man-chapter-200/"},
			"https://chainsawman-chapter.online/":                                {"", ""},
		}},
		{"heavenlydelusion", func(g *Grabber) Linker {
			h := NewHeavenlyDelusion(g)
			h.chapters = listed("/manga/heavenly-delusion-chapter-87/")
			return h
		}, map[string][2]string{
			"https://heavenly-delusion.com/tag/kiruko/":                         {"", ""},
			"https://heavenly-delusion.com/manga/heavenly-delusion-chapter-86/": {"", "/manga/heavenly-delusion-chapter-86/"},
			"https://heavenly-delusion.com":                                     {"", ""},
		}},
		{"toivolite", func(g *Grabber) Linker {
			t := NewToivoLite(g)
			t.chapters = listed("/manga/some-manga-chapter-2/")
			return t
		}, map[string][2]string{
			"https://example-toivo.com/about/":                      {"", ""},
			"https://example-toivo.com/manga/some-manga-chapter-3/": {"", "/manga/some-manga-chapter-3/"},
			"https://example-toivo.com/":                            {"", ""},
		}},
		{"comix", func(g *Grabber) Linker { return NewComix(g) }, map[string][2]string{
			"https://comix.to/title/e1wlg-the-scandal-maker-has-returned/11852633-chapter-41": {
				"https://comix.to/title/e1wlg-the-scandal-maker-has-returned", "/title/e1wlg-the-scandal-maker-has-returned/11852633-chapter-41"},
			"https://comix.to/title/e1wlg-the-scandal-maker-has-returned": {"", ""},
		}},
		{"leercapitulo", func(g *Grabber) Linker { return NewLeerCapitulo(g) }, map[string][2]string{
			"https://www.leercapitulo.co/leer/0cj9hhn6di/kingdom/895/": {"https://www.leercapitulo.co/manga/0cj9hhn6di/kingdom/", "/leer/0cj9hhn6di/kingdom/895/"},
			"https://www.leercapitulo.co/manga/0cj9hhn6di/kingdom/":    {"", ""},
		}},
		{"genztoon", func(g *Grabber) Linker { return NewGenzToon(g) }, map[string][2]string{
			"https://genztoons.org/chapter/64e6219c89a-65d4180f01a/":                 {"https://genztoons.org/series/the-return-of-the-legendary-genius-ranker/", "/chapter/64e6219c89a-65d4180f01a/"},
			"https://genztoons.org/series/the-return-of-the-legendary-genius-ranker": {"https://genztoons.org/series/the-return-of-the-legendary-genius-ranker/", ""},
		}},
		{"mangak", func(g *Grabber) Linker { return NewMangak(g) }, map[string][2]string{
			"https://mangak.io/nano-machine/chapter-340": {"https://mangak.io/nano-machine", "/nano-machine/chapter-340"},
			"https://mangak.io/nano-machine":             {"", ""},
		}},
		{"lelscans", func(g *Grabber) Linker { return NewLelScans(g) }, map[string][2]string{
			"https://lelscan.net/scan-one-piece/1200": {"https://lelscan.net/lecture-en-ligne-one-piece", "/scan-one-piece/1200"},
			// each page has its own URL, the one a reader copies
			"https://lelscan.net/scan-one-piece/1200/3":      {"https://lelscan.net/lecture-en-ligne-one-piece", "/scan-one-piece/1200"},
			"https://lelscan.net/lecture-en-ligne-one-piece": {"", ""},
		}},
		{"pornhwareader", func(g *Grabber) Linker { return NewPornhwareader(g) }, map[string][2]string{
			"https://pornhwareader.com/series/345/perfect-half/chapter-217": {"https://pornhwareader.com/series/345/perfect-half", "/series/345/perfect-half/chapter-217"},
			// a series link is normalised, not moved
			"https://pornhwareader.com/series/345/perfect-half/": {"https://pornhwareader.com/series/345/perfect-half", ""},
		}},
		{"mgeko", func(g *Grabber) Linker { return NewMgeko(g) }, map[string][2]string{
			"https://www.mgeko.cc/reader/en/solo-leveling-chapter-200-5-eng-li/": {"https://www.mgeko.cc/manga/solo-leveling-mg1/", "/reader/en/solo-leveling-chapter-200-5-eng-li/"},
			"https://www.mgeko.cc/manga/solo-leveling-mg1/":                      {"", ""},
		}},
		{"utoon", func(g *Grabber) Linker { return NewUtoon(g) }, map[string][2]string{
			"https://www.utoon.us/en/gachiakuta/gachiakuta-chapter-171.html": {"https://www.utoon.us/en/manga/gachiakuta.html", "/en/gachiakuta/gachiakuta-chapter-171.html"},
			"https://www.utoon.us/en/manga/gachiakuta.html":                  {"", ""},
		}},
		{"tcb", tcb("https://lhtranslation.net/manga/gaikotsu-kishi-sama-tadaima-isekai-e-o-dekake-chuu/"), map[string][2]string{
			"https://lhtranslation.net/manga/gaikotsu-kishi-sama-tadaima-isekai-e-o-dekake-chuu/chapter-72/": {"", "/manga/gaikotsu-kishi-sama-tadaima-isekai-e-o-dekake-chuu/chapter-72/"},
			// a page of the paged reader (?style=paged)
			"https://lhtranslation.net/manga/gaikotsu-kishi-sama-tadaima-isekai-e-o-dekake-chuu/chapter-72/p/2/": {"", "/manga/gaikotsu-kishi-sama-tadaima-isekai-e-o-dekake-chuu/chapter-72/"},
			"https://lhtranslation.net/manga/gaikotsu-kishi-sama-tadaima-isekai-e-o-dekake-chuu":                 {"", ""},
		}},
		{"mangapark", func(g *Grabber) Linker { return NewMangapark(g) }, map[string][2]string{
			"https://mangapark.cc/read/shonan-junai-gumi/en/chapter-267": {"", "/read/shonan-junai-gumi/en/chapter-267"},
			// a page of the reader names its chapter
			"https://mangapark.cc/read/shonan-junai-gumi/en/chapter-266/3": {"", "/read/shonan-junai-gumi/en/chapter-266"},
			"https://mangapark.cc/manga/shonan-junai-gumi":                 {"", ""},
			// an old host's series link
			"https://mangapark.to/series/shonan-junai-gumi": {"", ""},
		}},
		{"rsccomic", func(g *Grabber) Linker { return NewRSCComic(g) }, map[string][2]string{
			"https://kaynscans.com/series/comic/some-series/chapter/12": {"https://kaynscans.com/series/comic/some-series", "/series/comic/some-series/chapter/12"},
			// a moved site's old path, chapter and series
			"https://kaynscan.org/series/some-series/chapter/12": {"https://kaynscans.com/series/comic/some-series", "/series/comic/some-series/chapter/12"},
			"https://kaynscan.org/series/some-series":            {"https://kaynscans.com/series/comic/some-series", ""},
		}},
	}
	for _, c := range cases {
		t.Run(c.site, func(t *testing.T) {
			for link, w := range c.links {
				series, want := w[0], w[1]
				if series == "" {
					series = link
				}
				if got := c.new(resolvedGrabber(link, series)).LinkedID(); got != want {
					t.Errorf("LinkedID(%s) = %q, want %q", link, got, want)
				}
			}
		})
	}
}

// an ID that is a URL path is matched however the link spells it, as PlainHTML
// matches hrefs (#505)
func TestLinkedIndexPathIDs(t *testing.T) {
	listing := Filterables{
		&Chapter{Number: 1, ID: "/manga/x/chapter-1/"},
		&Chapter{Number: 2, ID: "/read?ch=2"},
		&Chapter{Number: 3, ID: "1003"},
	}
	cases := []struct {
		id        string
		wantIndex int
	}{
		{"/manga/x/chapter-1/", 0},
		{"/manga/x/chapter-1", 0},
		{"/manga/x/chapter-1/?style=list", 0},
		{"/read?ch=2", 1},
		// a query that is the release still has to match
		{"/read?ch=3", -1},
		{"/manga/x/chapter-10/", -1},
		// not a path: exact only
		{"100", -1},
	}
	for _, c := range cases {
		site := chapterLinkSite{id: c.id}
		if index, named := LinkedIndex(site, listing); index != c.wantIndex || !named {
			t.Errorf("LinkedIndex(%q) = %d, %v; want %d, true", c.id, index, named, c.wantIndex)
		}
	}
}

// chapterLinkSite is a Site whose link names the release id
type chapterLinkSite struct {
	Site
	id string
}

func (s chapterLinkSite) LinkedID() string { return s.id }
