// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/base64"
	"testing"
)

func TestMangaOniTest(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://manga-oni.com/manga/tokyo-ghoul/", true},
		{"https://www.manga-oni.com/lector/tokyo-ghoul/261/", true},
		{"https://manga-oni.com/lector/tokyo-ghoul/261/cascada/", true},
		{"https://example.com/manga/tokyo-ghoul/", false},
		{"https://evil-manga-oni.com/manga/tokyo-ghoul/", false},
	}

	for _, c := range cases {
		got, err := NewMangaOni(&Grabber{URL: c.url}).Test()
		if err != nil {
			t.Fatalf("Test(%q) error: %v", c.url, err)
		}
		if got != c.want {
			t.Errorf("Test(%q) = %v, want %v", c.url, got, c.want)
		}
	}
}

func TestMangaOniChapterURL(t *testing.T) {
	cases := []struct {
		in      string
		slug    string
		id      string
		series  string
		matches bool
	}{
		{
			"https://manga-oni.com/lector/tokyo-ghoul/261/",
			"tokyo-ghoul", "261",
			"https://manga-oni.com/manga/tokyo-ghoul/",
			true,
		},
		{
			"https://manga-oni.com/lector/tokyo-ghoul/261/cascada/",
			"tokyo-ghoul", "261",
			"https://manga-oni.com/manga/tokyo-ghoul/",
			true,
		},
		{
			"https://www.manga-oni.com/lector/tokyo-ghoul/261/?page=2",
			"tokyo-ghoul", "261",
			"https://www.manga-oni.com/manga/tokyo-ghoul/",
			true,
		},
		{
			"https://manga-oni.com/manga/tokyo-ghoul/",
			"", "", "", false,
		},
	}

	for _, c := range cases {
		matches := mangaOniChapterRe.FindStringSubmatch(c.in)
		if !c.matches {
			if len(matches) > 0 {
				t.Errorf("mangaOniChapterRe(%q) matched, want no match", c.in)
			}
			continue
		}
		if len(matches) < 4 {
			t.Errorf("mangaOniChapterRe(%q) no match", c.in)
			continue
		}
		if matches[2] != c.slug || matches[3] != c.id {
			t.Errorf("mangaOniChapterRe(%q) = slug %q id %q, want %q %q", c.in, matches[2], matches[3], c.slug, c.id)
		}
		gotSeries := matches[1] + "/manga/" + matches[2] + "/"
		if gotSeries != c.series {
			t.Errorf("series URL for %q = %q, want %q", c.in, gotSeries, c.series)
		}
	}
}

func TestMangaOniPageURLs(t *testing.T) {
	payload := "https://oni.example/public/manga/tokyo-ghoul/261/||[\"001.jpg\",\"002.jpg?up=1\"]||266"
	raw := base64.StdEncoding.EncodeToString([]byte(payload))

	got, err := mangaOniPageURLs(raw)
	if err != nil {
		t.Fatalf("mangaOniPageURLs() error: %v", err)
	}
	want := []string{
		"https://oni.example/public/manga/tokyo-ghoul/261/001.jpg",
		"https://oni.example/public/manga/tokyo-ghoul/261/002.jpg?up=1",
	}
	if len(got) != len(want) {
		t.Fatalf("mangaOniPageURLs() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("page %d = %q, want %q", i, got[i], want[i])
		}
	}

	if _, err := mangaOniPageURLs(base64.StdEncoding.EncodeToString([]byte("dir||[]||1"))); err == nil {
		t.Error("mangaOniPageURLs(empty) error = nil, want error")
	}
}
