// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// magustoonAppShell is a server-rendered page of the app: the root component and
// the state script that names the API
const magustoonAppShell = `<html><body><app-root ng-version="21.2.4" ngh="16" ng-server-context="ssr"></app-root>` +
	`<script id="ng-state" type="application/json">{"b":{"slug":"x"},"u":"https://api.magustoon.org/api/v1/series/x"}</script></body></html>`

// magustoonTestServer answers each route with its body, by the request URI (path
// and query), and 404 for any other
func magustoonTestServer(t *testing.T, routes map[string]string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.RequestURI()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	previous := magustoonApi
	magustoonApi = srv.URL
	t.Cleanup(func() { magustoonApi = previous })

	return srv
}

func TestMagustoonTest(t *testing.T) {
	srv := magustoonTestServer(t, map[string]string{
		"/series/x":  magustoonAppShell,
		"/other":     `<html><body><app-root ng-version="21.2.4"></app-root><script id="other">api.magustoon.org</script></body></html>`,
		"/no-markup": `<html><body><app-root ng-version="21.2.4"></app-root></body></html>`,
	})

	cases := map[string]bool{
		srv.URL + "/series/x":  true,
		srv.URL + "/other":     false,
		srv.URL + "/no-markup": false,
		srv.URL + "/missing":   false,
	}
	for link, want := range cases {
		got, err := NewMagustoon(&Grabber{URL: link}).Test()
		if err != nil {
			t.Fatalf("Test(%q) error = %v", link, err)
		}
		if got != want {
			t.Errorf("Test(%q) = %v, want %v", link, got, want)
		}
	}
}

func TestMagustoonFetchChaptersRefusesARepeatedCursor(t *testing.T) {
	const first = "/api/v2/series/x/chapters"
	for name, pages := range map[string]map[string]string{
		"repeated": {
			first:                `{"data":[{"slug":"chapter-2","number":2}],"nextCursor":"c1","hasMore":true}`,
			first + "?cursor=c1": `{"data":[{"slug":"chapter-1","number":1}],"nextCursor":"c1","hasMore":true}`,
		},
		"missing": {first: `{"data":[{"slug":"chapter-2","number":2}],"nextCursor":null,"hasMore":true}`},
	} {
		srv := magustoonTestServer(t, pages)
		chapters, errs := NewMagustoon(&Grabber{URL: srv.URL + "/series/x"}).FetchChapters()
		if len(errs) == 0 || len(chapters) != 0 {
			t.Errorf("%s cursor: %d chapters, errors %v, want only an error", name, len(chapters), errs)
		}
	}
}

func TestMagustoonFetchChaptersLockedAndTitle(t *testing.T) {
	srv := magustoonTestServer(t, map[string]string{
		"/api/v1/series/x":          `{"title":"Some &amp; Series"}`,
		"/api/v2/series/x/chapters": `{"data":[{"slug":"chapter-3","number":3,"title":null,"requiresPurchase":true},{"slug":"chapter-2","number":2,"title":"Two","requiresPurchase":false}],"nextCursor":null,"hasMore":false}`,
	})
	m := NewMagustoon(&Grabber{URL: srv.URL + "/series/x"})

	if title, err := m.FetchTitle(); err != nil || title != "Some &amp; Series" {
		t.Errorf("FetchTitle() = %q, %v", title, err)
	}
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 || len(chapters) != 2 {
		t.Fatalf("FetchChapters() = %d chapters, errors %v", len(chapters), errs)
	}
	if c := chapters[0].(*MagustoonChapter); !c.Locked || c.ID != "chapter-3" || c.GetNumber() != 3 {
		t.Errorf("chapter 3 = %+v, want locked with ID chapter-3", c)
	}
	if c := chapters[1].(*MagustoonChapter); c.Locked || c.Title != "Two" {
		t.Errorf("chapter 2 = %+v, want unlocked and titled", c)
	}
}

func TestMagustoonFetchChapterOrdersPages(t *testing.T) {
	srv := magustoonTestServer(t, map[string]string{
		"/api/v1/series/x/chapters/chapter-64": `{"images":[` +
			`{"url":"https://media.example/c/003.jpg","order":2},` +
			`{"url":"https://media.example/c/001.jpg","order":0},` +
			`{"url":"https://media.example/c/002.jpg","order":1}]}`,
		"/api/v1/series/x/chapters/chapter-65": `{"images":[]}`,
	})
	m := NewMagustoon(&Grabber{URL: srv.URL + "/series/x"})

	chapter, err := m.FetchChapter(&MagustoonChapter{Chapter{ID: "chapter-64", Number: 64}})
	if err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}
	want := []string{"https://media.example/c/001.jpg", "https://media.example/c/002.jpg", "https://media.example/c/003.jpg"}
	if len(chapter.Pages) != len(want) {
		t.Fatalf("FetchChapter() pages = %d, want %d", len(chapter.Pages), len(want))
	}
	for i, page := range chapter.Pages {
		if page.URL != want[i] || page.Number != int64(i+1) {
			t.Errorf("page %d = {%d %q}, want {%d %q}", i, page.Number, page.URL, i+1, want[i])
		}
	}

	if _, err := m.FetchChapter(&MagustoonChapter{Chapter{ID: "chapter-65", Number: 65}}); err == nil {
		t.Error("FetchChapter() with no images: error = nil, want an error")
	}
}

func TestMagustoonLinkedID(t *testing.T) {
	cases := map[string]string{
		"https://magustoon.org/series/x/chapter-64":            "chapter-64",
		"https://www.magustoon.org/series/x/chapter-64/?a=1#p": "chapter-64",
		"https://magustoon.org/series/x/chapter-65":            "",
		"https://magustoon.org/series/x/":                      "",
		"https://magustoon.org/series/x":                       "",
	}
	for link, want := range cases {
		m := NewMagustoon(&Grabber{URL: link})
		m.listed = map[string]bool{"chapter-64": true}
		if got := m.LinkedID(); got != want {
			t.Errorf("LinkedID(%q) = %q, want %q", link, got, want)
		}
	}
}

// TestMagustoonLinkRoundTrip lands pasted chapter links on the chapter they name,
// across the whole cursor walk of the recorded chapter list
func TestMagustoonLinkRoundTrip(t *testing.T) {
	const (
		api    = "https://api.magustoon.org"
		series = "https://magustoon.org/series/bitten-by-the-dog-i-abandoned"
	)
	shell := "magustoon/series.html"
	fixtures := map[string]string{
		series:                  shell,
		series + "/chapter-128": shell,
		series + "/chapter-127": shell,
		series + "/chapter-7":   shell,
		"https://www.magustoon.org/series/bitten-by-the-dog-i-abandoned/chapter-127/":                    shell,
		api + "/api/v1/series/bitten-by-the-dog-i-abandoned":                                             "magustoon/series.json",
		api + "/api/v2/series/bitten-by-the-dog-i-abandoned/chapters":                                    "magustoon/chapters-1.json",
		api + "/api/v2/series/bitten-by-the-dog-i-abandoned/chapters?cursor=eyJuIjoxMDksInMiOiJkZXNjIn0": "magustoon/chapters-2.json",
		api + "/api/v2/series/bitten-by-the-dog-i-abandoned/chapters?cursor=eyJuIjo4OSwicyI6ImRlc2MifQ":  "magustoon/chapters-3.json",
		api + "/api/v2/series/bitten-by-the-dog-i-abandoned/chapters?cursor=eyJuIjo2OSwicyI6ImRlc2MifQ":  "magustoon/chapters-4.json",
		api + "/api/v2/series/bitten-by-the-dog-i-abandoned/chapters?cursor=eyJuIjo0OSwicyI6ImRlc2MifQ":  "magustoon/chapters-5.json",
		api + "/api/v2/series/bitten-by-the-dog-i-abandoned/chapters?cursor=eyJuIjoyOSwicyI6ImRlc2MifQ":  "magustoon/chapters-6.json",
		api + "/api/v2/series/bitten-by-the-dog-i-abandoned/chapters?cursor=eyJuIjo5LCJzIjoiZGVzYyJ9":    "magustoon/chapters-7.json",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewMagustoon(g) }, fixtures, []linkCase{
		{link: series + "/chapter-128", wantID: "chapter-128"},
		{link: series + "/chapter-127", wantID: "chapter-127"},
		{link: "https://www.magustoon.org/series/bitten-by-the-dog-i-abandoned/chapter-127/?x=1#p", wantID: "chapter-127"},
		// the last page of the walk
		{link: series + "/chapter-7", wantID: "chapter-7"},
		{link: series, wantID: ""},
	})
}
