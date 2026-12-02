// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import "testing"

func TestMangahereTest(t *testing.T) {
	cases := []struct {
		url     string
		want    bool
		wantURL string
	}{
		// www. is preserved
		{"https://www.mangahere.cc/manga/kengan_omega/", true, "https://www.mangahere.cc/manga/kengan_omega/"},
		// bare host → www.
		{"https://mangahere.cc/manga/kengan_omega/c369/1.html", true, "https://www.mangahere.cc/manga/kengan_omega/c369/1.html"},
		// mobile hosts → www.
		{"https://m.mangahere.cc/manga/a_villainous_baby_killer_whale/c116/", true, "https://www.mangahere.cc/manga/a_villainous_baby_killer_whale/c116/"},
		{"https://newm.mangahere.cc/manga/hinako_note/c034/1.html", true, "https://www.mangahere.cc/manga/hinako_note/c034/1.html"},
		// other domains — declined
		{"https://www.fanfox.net/manga/chainsaw_man/c228/1.html", false, "https://www.fanfox.net/manga/chainsaw_man/c228/1.html"},
		{"https://mangahere.cc.example.org/manga/x/", false, "https://mangahere.cc.example.org/manga/x/"},
	}

	for _, c := range cases {
		m := Mangahere{Grabber: &Grabber{URL: c.url}}
		got, err := m.Test()
		if err != nil {
			t.Errorf("Test(%q) unexpected error: %v", c.url, err)
			continue
		}
		if got != c.want {
			t.Errorf("Test(%q) = %v, want %v", c.url, got, c.want)
		}
		if m.URL != c.wantURL {
			t.Errorf("Test(%q) left URL %q, want %q", c.url, m.URL, c.wantURL)
		}
	}
}

// TestMangahereLinkRoundTrip lands pasted reader links on the chapter they are a
// page of, volume folders included: the listing gives each chapter its 1.html.
func TestMangahereLinkRoundTrip(t *testing.T) {
	const series = "https://www.mangahere.cc/manga/one_piece_1/"
	fixtures := map[string]string{
		series: "mangahere/series.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewMangahere(g) }, fixtures, []linkCase{
		{link: series + "v98/c1195/1.html", wantID: "/manga/one_piece_1/v98/c1195/1.html"},
		{link: series + "v98/c1195/", wantID: "/manga/one_piece_1/v98/c1195/1.html"},
		{link: series + "v98/c1194/2.html", wantID: "/manga/one_piece_1/v98/c1194/1.html"},
		{link: "https://m.mangahere.cc/manga/one_piece_1/v98/c1194/1.html?x=1#p", wantID: "/manga/one_piece_1/v98/c1194/1.html"},
		{link: series, wantID: ""},
	})
}

// TestMangahereLinkRoundTripPlain is TestMangahereLinkRoundTrip for a series whose
// chapters have no volume folder, the form the site lists without one.
func TestMangahereLinkRoundTripPlain(t *testing.T) {
	const series = "https://www.mangahere.cc/manga/apotheosis/"
	fixtures := map[string]string{
		series: "mangahere/series-plain.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewMangahere(g) }, fixtures, []linkCase{
		{link: series + "c998/1.html", wantID: "/manga/apotheosis/c998/1.html"},
		{link: series + "c998/", wantID: "/manga/apotheosis/c998/1.html"},
		{link: series + "c998/2.html", wantID: "/manga/apotheosis/c998/1.html"},
		{link: "https://m.mangahere.cc/manga/apotheosis/c999/1.html?x=1#p", wantID: "/manga/apotheosis/c999/1.html"},
		{link: series, wantID: ""},
	})
}
