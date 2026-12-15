// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// toonkotsuSeriesPath and toonkotsuReaderPath are the Momogusa-san pages the
// tests serve: the series, and the reader of chapter 38's KDT SCANS release
const (
	toonkotsuSeriesPath = "/manga/wzgnh5s5k"
	toonkotsuReaderPath = "/read/wzgnh5s5k~x~usgmbaimj3qf~ch0038"
	toonkotsuTitlePath  = "/title/vuymw7-momogusa-san-ga-monogusa-sugiru"
)

// toonkotsuRoutes serves the series and the reader
func toonkotsuRoutes() map[string]string {
	return map[string]string{
		toonkotsuSeriesPath: "toonkotsu_series.html",
		toonkotsuReaderPath: "toonkotsu_reader.html",
	}
}

// newToonkotsuServer serves routes from the Toonkotsu fixtures, and answers the old
// /title/ links with a 301 to the series, as the site does
func newToonkotsuServer(t *testing.T, routes map[string]string) (string, *requestCounter) {
	t.Helper()

	ident := &identifyServer{origin: "https://toonkotsu.com", routes: routes}
	srv, hits := newCountingServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/title/") {
			http.Redirect(w, r, "http://"+r.Host+toonkotsuSeriesPath, http.StatusMovedPermanently)
			return
		}
		ident.ServeHTTP(w, r)
	})
	ident.base = srv.URL

	return srv.URL, hits
}

func TestToonkotsuTest(t *testing.T) {
	base, _ := newToonkotsuServer(t, map[string]string{
		toonkotsuSeriesPath: "toonkotsu_series.html",
		toonkotsuReaderPath: "toonkotsu_reader.html",
		"/other":            "lunatoons_series.html",
	})
	cases := []struct {
		path string
		want string // the series URL Test moves to, "" when it declines
	}{
		{toonkotsuSeriesPath, base + toonkotsuSeriesPath},
		{toonkotsuTitlePath, base + toonkotsuSeriesPath},
		{toonkotsuReaderPath, base + toonkotsuSeriesPath},
		{"/other", ""},
	}
	for _, c := range cases {
		tk := NewToonkotsu(&Grabber{URL: base + c.path})
		ok, err := tk.Test()
		if err != nil {
			t.Fatalf("Test(%s): %v", c.path, err)
		}
		if got := tk.URL; ok != (c.want != "") || (ok && got != c.want) {
			t.Errorf("Test(%s) = %v with URL %q, want URL %q", c.path, ok, got, c.want)
		}
	}
}

func TestToonkotsuFetchChapters(t *testing.T) {
	base, hits := newToonkotsuServer(t, toonkotsuRoutes())
	tk := NewToonkotsu(&Grabber{URL: base + toonkotsuSeriesPath})

	title, err := tk.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle: %v", err)
	}
	if want := "Lazy Girl Momogusa"; title != want {
		t.Errorf("FetchTitle() = %q, want %q", title, want)
	}

	chapters, errs := tk.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters: %v", errs)
	}
	if n := hits.count(toonkotsuSeriesPath); n != 1 {
		t.Errorf("series fetched %d times, want 1 (cached)", n)
	}
	if len(chapters) != 165 {
		t.Fatalf("got %d releases, want 165", len(chapters))
	}

	cases := []struct {
		id     string
		number float64
		volume int
		groups string
		label  string
		title  string
	}{
		// the visible link of chapter 38 is its KDT SCANS release
		{"wzgnh5s5k~x~usgmbaimj3qf~ch0038", 38, 0, "KDT SCANS", "Chapter 38", ""},
		{"wzgnh5s5k~x~jfkuozzjps7j~ch0038.1", 38.1, 0, "Kero Scans", "Chapter 38.1", ""},
		// chapter 1's releases: "No group" has no group, and its alt is another upload
		{"wzgnh5s5k~x~g6ncgi3vtasc~ch0001", 1, 1, "", "Chapter 1", ""},
		{"wzgnh5s5k~x~zpliwwhwwprb~ch0001", 1, 1, "", "Chapter 1", ""},
		// Kero Scans states no volume, so it takes its number's volume 1 from the others
		{"wzgnh5s5k~x~hywra2uihwk4~ch0001", 1, 1, "Kero Scans", "Chapter 1", ""},
		{"wzgnh5s5k~x~awffmio4ijlq~ch0014.1", 14.1, 1, "Kero Scans", "Chapter 14.1", ""},
		{"wzgnh5s5k~x~5vpdsak7rvhj~ch0014.1", 14.1, 1, "Dhana Land", "Chapter 14.1 - Extra Chapter 1", "Extra Chapter 1"},
		{"wzgnh5s5k~x~qqxgkxt37tkp~ch0014.1", 14.1, 1, "Silent Quill", "Chapter 14.1 - Extra Chapter 1", "Extra Chapter 1"},
		{"wzgnh5s5k~x~wtatwzwhssrc~ch0000", 0, 0, "Kero Scans", "Chapter 0", ""},
	}
	byID := map[string]*ToonkotsuChapter{}
	for _, f := range chapters {
		chap := f.(*ToonkotsuChapter)
		byID[chap.ID] = chap
	}
	for _, c := range cases {
		chap, ok := byID[c.id]
		if !ok {
			t.Errorf("release %s not listed", c.id)
			continue
		}
		if chap.Number != c.number || chap.Volume != c.volume {
			t.Errorf("%s = {Number %v, Volume %d}, want {%v, %d}", c.id, chap.Number, chap.Volume, c.number, c.volume)
		}
		if got := strings.Join(chap.GetGroups(), "|"); got != c.groups {
			t.Errorf("%s groups = %q, want %q", c.id, got, c.groups)
		}
		if label := ChapterLabel(chap); label != c.label {
			t.Errorf("%s label = %q, want %q", c.id, label, c.label)
		}
		if chap.Title != c.title {
			t.Errorf("%s title = %q, want %q", c.id, chap.Title, c.title)
		}
		if chap.GetLanguage() != "en" {
			t.Errorf("%s language = %q, want en", c.id, chap.GetLanguage())
		}
	}
}

func TestToonkotsuFetchChapter(t *testing.T) {
	base, _ := newToonkotsuServer(t, toonkotsuRoutes())
	tk := NewToonkotsu(&Grabber{URL: base + toonkotsuReaderPath})
	if ok, err := tk.Test(); !ok || err != nil {
		t.Fatalf("Test() = %v, %v, want a match", ok, err)
	}
	chapters, errs := tk.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters: %v", errs)
	}

	const id = "wzgnh5s5k~x~usgmbaimj3qf~ch0038"
	var listed Filterable
	for _, f := range chapters {
		if f.(*ToonkotsuChapter).ID == id {
			listed = f
		}
	}
	chap, err := tk.FetchChapter(listed)
	if err != nil {
		t.Fatalf("FetchChapter: %v", err)
	}

	if chap.ID != id || chap.Language != "en" || chap.Group != "KDT SCANS" {
		t.Errorf("chapter = {ID %q, Language %q, Group %q}, want {%s, en, KDT SCANS}", chap.ID, chap.Language, chap.Group, id)
	}
	if chap.PagesCount != 18 || len(chap.Pages) != 18 {
		t.Fatalf("got %d pages (count %d), want 18", len(chap.Pages), chap.PagesCount)
	}
	// each page is fetched by the release's own id, and the reader's honeypot
	// link to another manga is never among them
	for i, p := range chap.Pages {
		want := fmt.Sprintf("%s/api/page/%s/data/%d", toonkotsuImageHost, id, i)
		if p.URL != want {
			t.Errorf("page %d URL = %q, want %q", i+1, p.URL, want)
		}
		if p.Number != int64(i+1) {
			t.Errorf("page %d number = %d, want %d", i+1, p.Number, i+1)
		}
		if strings.Contains(p.URL, "wq0x7z2kd") {
			t.Errorf("page %d is the honeypot: %q", i+1, p.URL)
		}
	}
}

func TestToonkotsuLinkedID(t *testing.T) {
	cases := map[string]string{
		"https://toonkotsu.com/manga/wzgnh5s5k":                                                 "",
		"https://toonkotsu.com/read/wzgnh5s5k~x~usgmbaimj3qf~ch0038":                            "wzgnh5s5k~x~usgmbaimj3qf~ch0038",
		"https://toonkotsu.com/read/wzgnh5s5k~x~usgmbaimj3qf~ch0038/":                           "wzgnh5s5k~x~usgmbaimj3qf~ch0038",
		"https://toonkotsu.com/read/wzgnh5s5k~x~usgmbaimj3qf~ch0038?x=1":                        "wzgnh5s5k~x~usgmbaimj3qf~ch0038",
		"https://toonkotsu.com/read/wzgnh5s5k~x~usgmbaimj3qf~ch0038#top":                        "wzgnh5s5k~x~usgmbaimj3qf~ch0038",
		"https://www.toonkotsu.com/read/wzgnh5s5k~x~usgmbaimj3qf~ch0038":                        "wzgnh5s5k~x~usgmbaimj3qf~ch0038",
		"https://toonkotsu.com/title/vuymw7-momogusa-san-ga-monogusa-sugiru/4972384-chapter-37": "",
	}
	for in, want := range cases {
		tk := NewToonkotsu(&Grabber{URL: in, link: in})
		if got := tk.LinkedID(); got != want {
			t.Errorf("LinkedID(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestToonkotsuLinkRoundTrip lands pasted reader links on their release, and a
// series link on nothing
func TestToonkotsuLinkRoundTrip(t *testing.T) {
	const series = "https://toonkotsu.com/manga/wzgnh5s5k"
	const reader = "https://toonkotsu.com/read/wzgnh5s5k~x~usgmbaimj3qf~ch0038"
	const want = "wzgnh5s5k~x~usgmbaimj3qf~ch0038"
	fixtures := map[string]string{
		series:          "toonkotsu/series.html",
		series + "/":    "toonkotsu/series.html",
		reader:          "toonkotsu/reader.html",
		reader + "/":    "toonkotsu/reader.html",
		reader + "?x=1": "toonkotsu/reader.html",
		"https://www.toonkotsu.com/manga/wzgnh5s5k": "toonkotsu/series.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewToonkotsu(g) }, fixtures, []linkCase{
		{link: series},
		{link: series + "/"},
		{link: "https://www.toonkotsu.com/manga/wzgnh5s5k"},
		{link: reader, wantID: want},
		{link: reader + "/", wantID: want},
		{link: reader + "?x=1", wantID: want},
	})
}
