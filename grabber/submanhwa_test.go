// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import "testing"

func TestSubmanhwaConfig(t *testing.T) {
	page := `<script>var C = {"url":"https://submanhwa.com/lista-capitulos/serie/13616","manga":13616,"offset":30,"total":49,"order":"desc"};</script>`
	if !submanhwaConfigRe.MatchString(page) {
		t.Fatal("submanhwaConfigRe did not match the series page's config")
	}
	if submanhwaConfigRe.MatchString(`<html><body>search</body></html>`) {
		t.Fatal("submanhwaConfigRe matched a page without the config")
	}
}

func TestSubmanhwaSeriesURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://submanhwa.com/serie/el-mesias/1", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias/12.5", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias/12/", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias/12?page=1", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias/12#page", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias", "https://submanhwa.com/serie/el-mesias"},
		{"https://submanhwa.com/serie/el-mesias/", "https://submanhwa.com/serie/el-mesias/"},
		{"https://mirror.example/serie/el-mesias/1", "https://mirror.example/serie/el-mesias"},
		{"https://mirror.example/search", ""},
	}

	for _, tc := range cases {
		if got := submanhwaSeriesURL(tc.in); got != tc.want {
			t.Errorf("submanhwaSeriesURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

const submanhwaFixturePath = "/serie/el-mesias-y-sus-seguidoras-sin-censura"

func submanhwaLinkCases() []linkCase {
	series := "https://submanhwa.com" + submanhwaFixturePath
	reader := series + "/1"
	want := submanhwaFixturePath + "/1"
	return []linkCase{
		{link: series},
		{link: series + "/"},
		{link: series + "?x=1"},
		{link: series + "#frag"},
		{link: "https://www.submanhwa.com" + submanhwaFixturePath},
		{link: reader, wantID: want},
		{link: reader + "/", wantID: want},
		{link: reader + "?x=1", wantID: want},
		{link: reader + "#frag", wantID: want},
		{link: "https://www.submanhwa.com" + want, wantID: want},
	}
}

func TestSubmanhwaLinkedID(t *testing.T) {
	for _, tc := range submanhwaLinkCases() {
		t.Run(tc.link, func(t *testing.T) {
			m := NewSubmanhwa(&Grabber{URL: tc.link, link: tc.link})
			m.resolveSeriesURL()
			if got := m.LinkedID(); got != tc.wantID {
				t.Fatalf("LinkedID() = %q, want %q", got, tc.wantID)
			}
		})
	}
}

func TestSubmanhwaLinkRoundTrip(t *testing.T) {
	const series = "https://submanhwa.com" + submanhwaFixturePath
	// The recorded listing is trimmed to chapters 49 and 1, with total set to 2.
	linkRoundTrip(t, func(g *Grabber) Site { return NewSubmanhwa(g) }, map[string]string{
		series:       "submanhwa/series.html",
		series + "/": "submanhwa/series.html",
		"https://www.submanhwa.com" + submanhwaFixturePath:                                               "submanhwa/series.html",
		"https://submanhwa.com/lista-capitulos/serie/13616?dl=0&limit=50&offset=0&orden=desc&up=0&vol=0": "submanhwa/chapters.json",
	}, submanhwaLinkCases())
}
