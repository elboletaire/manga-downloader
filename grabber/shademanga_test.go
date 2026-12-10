// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// shademangaServer serves the trimmed API responses in testdata/shademanga
func shademangaServer(t *testing.T) *httptest.Server {
	t.Helper()

	files := map[string]string{
		"/api/series-locales/96Gx3F":                          "testdata/shademanga/serie.json",
		"/api/series-locales/96Gx3F/capitulos":                "testdata/shademanga/capitulos.json",
		"/api/series-locales/capitulo/GHLqGy/paginas":         "testdata/shademanga/reader.json",
		"/api/series-locales/96Gx3F/capitulos/tBw4UJ/paginas": "testdata/shademanga/pages.json",
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))
	t.Cleanup(server.Close)

	old := shademangaAPI
	shademangaAPI = server.URL + "/api"
	t.Cleanup(func() { shademangaAPI = old })

	return server
}

func TestShademangaTest(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://www.shademanga.com/serie/96Gx3F", true},
		{"https://shademanga.com/serie/96Gx3F/", true},
		{"https://www.shademanga.com/reader/GHLqGy", true},
		{"https://www.shademanga.com/", false},
		{"https://www.shademanga.com/generos", false},
		{"https://example.com/serie/96Gx3F", false},
	}
	for _, c := range cases {
		s := NewShademanga(&Grabber{URL: c.url})
		if got, _ := s.Test(); got != c.want {
			t.Errorf("Test(%q) = %v, want %v", c.url, got, c.want)
		}
	}
}

func TestShademangaLinkedID(t *testing.T) {
	cases := []struct {
		url  string
		want string
	}{
		{"https://www.shademanga.com/serie/96Gx3F", ""},
		{"https://www.shademanga.com/reader/GHLqGy", "GHLqGy"},
		{"https://www.shademanga.com/reader/GHLqGy/", "GHLqGy"},
		{"https://www.shademanga.com/reader/GHLqGy?x=1", "GHLqGy"},
		{"https://www.shademanga.com/reader/GHLqGy#frag", "GHLqGy"},
		{"https://shademanga.com/reader/GHLqGy", "GHLqGy"},
	}
	for _, c := range cases {
		s := NewShademanga(&Grabber{URL: c.url})
		if got := s.LinkedID(); got != c.want {
			t.Errorf("LinkedID(%q) = %q, want %q", c.url, got, c.want)
		}
	}
}

func TestShademangaGroupName(t *testing.T) {
	cases := map[string]string{
		`{"id":2302,"nombre":"traducciones asi nomas"}`: "traducciones asi nomas",
		`null`:                     "",
		`"traducciones asi nomas"`: "",
		`{"id":1}`:                 "",
		`[]`:                       "",
	}
	for raw, want := range cases {
		if got := shademangaGroupName(json.RawMessage(raw)); got != want {
			t.Errorf("shademangaGroupName(%s) = %q, want %q", raw, got, want)
		}
	}
}

func TestShademangaChapters(t *testing.T) {
	shademangaServer(t)

	s := NewShademanga(&Grabber{URL: "https://www.shademanga.com/serie/96Gx3F", Settings: &Settings{}})
	title, err := s.FetchTitle()
	if err != nil {
		t.Fatal(err)
	}
	if title != "Kyouryu Chan To Kaseki Kun" {
		t.Errorf("FetchTitle() = %q", title)
	}

	chapters, errs := s.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	// the row hid001 is synthetic (not in the live listing): it checks that hidden rows are left out
	if len(chapters) != 3 {
		t.Fatalf("got %d chapters, want 3", len(chapters))
	}
	want := []struct {
		id     string
		number float64
		title  string
		group  string
	}{
		{"tBw4UJ", 1, "", ""},
		{"pPXqt7", 35, "", "traducciones asi nomas"},
		{"GHLqGy", 39, "", "traducciones asi nomas"},
	}
	for i, w := range want {
		c := chapters[i].(*ShademangaChapter)
		if c.ID != w.id || c.Number != w.number || c.Title != w.title || c.Group != w.group {
			t.Errorf("chapter %d = {%s %v %q %q}, want {%s %v %q %q}", i, c.ID, c.Number, c.Title, c.Group, w.id, w.number, w.title, w.group)
		}
	}
}

func TestShademangaReaderLink(t *testing.T) {
	shademangaServer(t)

	// the link is what NewSite keeps once resolveSeriesURL moves URL to the series
	s := NewShademanga(&Grabber{URL: "https://www.shademanga.com/reader/GHLqGy", link: "https://www.shademanga.com/reader/GHLqGy", Settings: &Settings{}})
	chapters, errs := s.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if len(chapters) != 3 {
		t.Fatalf("a reader link loads %d chapters, want the whole series of 3", len(chapters))
	}
	if !strings.HasSuffix(s.URL, "/serie/96Gx3F") {
		t.Errorf("URL = %q, want the series", s.URL)
	}
	if index, named := LinkedIndex(s, chapters); index != 2 || !named {
		t.Errorf("LinkedIndex() = %d, %v, want 2, true", index, named)
	}
}

func TestShademangaFetchChapter(t *testing.T) {
	shademangaServer(t)

	s := NewShademanga(&Grabber{URL: "https://www.shademanga.com/serie/96Gx3F", Settings: &Settings{}})
	// the listed chapter carries the group, which the fetched one must keep
	listed := &ShademangaChapter{Chapter{ID: "tBw4UJ", Number: 1, Language: "es"}}
	listed.SetGroups("traducciones asi nomas")
	chapter, err := s.FetchChapter(listed)
	if err != nil {
		t.Fatal(err)
	}
	if chapter.PagesCount != 3 || len(chapter.Pages) != 3 {
		t.Fatalf("got %d pages, want 3", len(chapter.Pages))
	}
	if !strings.HasSuffix(chapter.Pages[0].URL, "/001/001.webp?v=639086931675900000") {
		t.Errorf("first page = %q", chapter.Pages[0].URL)
	}
	if chapter.Pages[2].Number != 3 {
		t.Errorf("last page number = %d, want 3", chapter.Pages[2].Number)
	}
	if chapter.Group != "traducciones asi nomas" {
		t.Errorf("Group = %q", chapter.Group)
	}
}
