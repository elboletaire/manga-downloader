// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestMangittoLinkRoundTrip lands pasted links on the chapter they name through
// the listing, as the CLI and the app do. It must not run in parallel.
func TestMangittoLinkRoundTrip(t *testing.T) {
	fixtures := map[string]string{}
	for _, host := range []string{"https://mangitto.com", "https://mangtto.com"} {
		fixtures[host+"/api/manga/chainsaw-man"] = "mangitto/title.json"
		fixtures[host+"/api/manga/chainsaw-man/chapters?skip=0&take=20"] = "mangitto/chapters.json"
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewMangitto(g) }, fixtures, []linkCase{
		{link: "https://mangitto.com/manga/chainsaw-man/10.5", wantID: "/manga/chainsaw-man/10.5"},
		{link: "https://mangitto.com/manga/chainsaw-man/10.5/", wantID: "/manga/chainsaw-man/10.5"},
		{link: "https://mangtto.com/manga/chainsaw-man/1?x=1#p", wantID: "/manga/chainsaw-man/1"},
		{link: "https://mangitto.com/manga/chainsaw-man", wantID: ""},
		{link: "https://mangitto.com/manga/chainsaw-man/", wantID: ""},
	})
}

// TestMangittoFetchChapterKeepsID checks the chapter FetchChapter returns carries
// the listed ID, so the pasted link still names it once the pages are fetched
func TestMangittoFetchChapterKeepsID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/manga/chainsaw-man/10.5" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `<html><img data-page-number="1" src="https://img.example/1.jpg"></html>`)
	}))
	t.Cleanup(srv.Close)

	m := NewMangitto(&Grabber{URL: srv.URL + "/manga/chainsaw-man", Settings: &Settings{}})
	chapter, err := m.FetchChapter(&MangittoChapter{Chapter{Number: 10.5, ID: "/manga/chainsaw-man/10.5"}})
	if err != nil {
		t.Fatal(err)
	}
	if chapter.ID != "/manga/chainsaw-man/10.5" || len(chapter.Pages) != 1 {
		t.Errorf("FetchChapter() ID %q, %d pages; want /manga/chainsaw-man/10.5, 1 page", chapter.ID, len(chapter.Pages))
	}
}
