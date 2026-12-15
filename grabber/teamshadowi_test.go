// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"os"
	"strings"
	"testing"
)

func TestTeamshadowiTestRewritesOldHost(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"https://team-shadowi.com/read/the-regressed-mercenary-has-a-plan/109", "https://www.teamshadowi.org/read/the-regressed-mercenary-has-a-plan/109"},
		{"https://www.team-shadowi.com/series/the-regressed-mercenary-has-a-plan?x=1#p", "https://www.teamshadowi.org/series/the-regressed-mercenary-has-a-plan"},
		{"https://www.teamshadowi.org/series/the-regressed-mercenary-has-a-plan", "https://www.teamshadowi.org/series/the-regressed-mercenary-has-a-plan"},
	}

	for _, c := range cases {
		ts := &Teamshadowi{Grabber: &Grabber{URL: c.input}}
		ok, err := ts.Test()
		if err != nil || !ok {
			t.Errorf("Test(%q) = %v, %v; want true, nil", c.input, ok, err)
		}
		if ts.URL != c.want {
			t.Errorf("Test(%q) rewrote URL to %q, want %q", c.input, ts.URL, c.want)
		}
	}
}

func TestTeamshadowiTestRejectsOtherHosts(t *testing.T) {
	for _, input := range []string{
		"https://other.site/?ref=teamshadowi.org",
		"https://teamshadowi.org.evil.example/series/the-regressed-mercenary-has-a-plan",
		"https://team-shadowi.com.evil.example/read/the-regressed-mercenary-has-a-plan/109",
	} {
		ts := &Teamshadowi{Grabber: &Grabber{URL: input}}
		ok, err := ts.Test()
		if err != nil || ok {
			t.Errorf("Test(%q) = %v, %v; want false, nil", input, ok, err)
		}
	}
}

func TestTeamshadowiResolveSeriesURL(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"https://team-shadowi.com/read/the-regressed-mercenary-has-a-plan/109", "https://team-shadowi.com/series/the-regressed-mercenary-has-a-plan"},
		{"https://www.team-shadowi.com/read/the-regressed-mercenary-has-a-plan/109", "https://www.team-shadowi.com/series/the-regressed-mercenary-has-a-plan"},
		{"https://team-shadowi.com/read/the-regressed-mercenary-has-a-plan/109?foo=1", "https://team-shadowi.com/series/the-regressed-mercenary-has-a-plan"},
		{"https://TEAM-SHADOWI.COM/read/the-regressed-mercenary-has-a-plan/109", "https://TEAM-SHADOWI.COM/series/the-regressed-mercenary-has-a-plan"},
		// decimal chapter
		{"https://team-shadowi.com/read/some-manga/10.5/", "https://team-shadowi.com/series/some-manga"},
		// series URLs unchanged
		{"https://team-shadowi.com/series/the-regressed-mercenary-has-a-plan", "https://team-shadowi.com/series/the-regressed-mercenary-has-a-plan"},
		// unrelated paths unchanged
		{"https://team-shadowi.com/browse", "https://team-shadowi.com/browse"},
		{"https://www.teamshadowi.org/read/the-regressed-mercenary-has-a-plan/109", "https://www.teamshadowi.org/series/the-regressed-mercenary-has-a-plan"},
		{"https://teamshadowi.org/read/the-regressed-mercenary-has-a-plan/109?foo=1", "https://teamshadowi.org/series/the-regressed-mercenary-has-a-plan"},
		{"https://www.teamshadowi.org/series/the-regressed-mercenary-has-a-plan", "https://www.teamshadowi.org/series/the-regressed-mercenary-has-a-plan"},
	}

	for _, c := range cases {
		ts := &Teamshadowi{Grabber: &Grabber{URL: c.input}}
		ts.resolveSeriesURL()
		if ts.URL != c.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", c.input, ts.URL, c.want)
		}
	}
}

// TestTeamshadowiParseSeries parses a trimmed copy of a series page as the
// site's current markup renders it (the RSC stream reduced to three chapters)
func TestTeamshadowiParseSeries(t *testing.T) {
	b, err := os.ReadFile("testdata/teamshadowi/series.html")
	if err != nil {
		t.Fatal(err)
	}

	data, err := parseTeamshadowiPublicData(string(b))
	if err != nil {
		t.Fatal(err)
	}
	if want := "The Regressed Mercenary Has a Plan"; data.Series.Title != want {
		t.Errorf("title = %q, want %q", data.Series.Title, want)
	}

	ts := &Teamshadowi{Grabber: &Grabber{URL: "https://www.team-shadowi.com/series/the-regressed-mercenary-has-a-plan"}, data: data}
	chapters, errs := ts.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters errors: %v", errs)
	}

	want := []struct {
		number float64
		pages  int
	}{{1, 24}, {2, 22}, {110, 12}}
	if len(chapters) != len(want) {
		t.Fatalf("got %d chapters, want %d", len(chapters), len(want))
	}
	for i, w := range want {
		c := chapters[i].(*TeamshadowiChapter)
		if c.Number != w.number || len(c.Pages) != w.pages {
			t.Errorf("chapter %d: number %v with %d pages, want %v with %d", i, c.Number, len(c.Pages), w.number, w.pages)
		}
	}
	if got := chapters[0].(*TeamshadowiChapter).Pages[0].URL; !strings.HasSuffix(got, "/Series/The%20Regressed%20Mercenary%20Has%20a%20Plan/1/page_001.webp") {
		t.Errorf("first page URL = %q", got)
	}
}

// TestTeamshadowiLinkedID lands reader links on the chapter their path names,
// from the series page's data. It runs on the parsed fixture, no browser.
func TestTeamshadowiLinkedID(t *testing.T) {
	b, err := os.ReadFile("testdata/teamshadowi/series.html")
	if err != nil {
		t.Fatal(err)
	}
	data, err := parseTeamshadowiPublicData(string(b))
	if err != nil {
		t.Fatal(err)
	}
	const series = "/read/the-regressed-mercenary-has-a-plan/"
	cases := map[string]string{
		"https://team-shadowi.com" + series + "110":                             series + "110",
		"https://team-shadowi.com" + series + "110/":                            series + "110",
		"https://www.team-shadowi.com" + series + "2?x=1#p":                     series + "2",
		"https://team-shadowi.com/series/the-regressed-mercenary-has-a-plan":    "",
		"https://www.teamshadowi.org" + series + "110":                          series + "110",
		"https://teamshadowi.org" + series + "2/?x=1":                           series + "2",
		"https://www.teamshadowi.org/series/the-regressed-mercenary-has-a-plan": "",
	}
	for link, want := range cases {
		ts := &Teamshadowi{Grabber: &Grabber{URL: link, link: link, Settings: &Settings{}}, data: data}
		chapters, errs := ts.FetchChapters()
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		if got := listedAt(ts, chapters); got != want {
			t.Errorf("LinkedIndex(%s) names %q, want %q", link, got, want)
		}
	}

	ts := &Teamshadowi{Grabber: &Grabber{URL: "https://team-shadowi.com" + series, Settings: &Settings{}}, data: data}
	chapters, errs := ts.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	chapter, err := ts.FetchChapter(chapters[0])
	if err != nil || chapter.ID != chapters[0].(*TeamshadowiChapter).ID || chapter.ID == "" {
		t.Errorf("FetchChapter() ID %q, %v; want the listed ID", chapter.ID, err)
	}
}
