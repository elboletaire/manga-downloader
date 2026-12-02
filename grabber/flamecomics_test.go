// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import "testing"

func TestFlamecomicsResolveSeriesURL(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"https://flamecomics.xyz/series/154/dac3a44c48a764ca", "https://flamecomics.xyz/series/154"},
		{"https://flamecomics.xyz/series/154/dac3a44c48a764ca/", "https://flamecomics.xyz/series/154"},
		{"https://flamecomics.xyz/series/154/dac3a44c48a764ca?foo=1", "https://flamecomics.xyz/series/154"},
		{"https://flamecomics.xyz/series/154/6kU9AWmb5KYHXLnN", "https://flamecomics.xyz/series/154"},
		{"https://flamecomics.xyz/series/154", "https://flamecomics.xyz/series/154"},
		{"https://flamecomics.xyz/series/154/", "https://flamecomics.xyz/series/154/"},
		{"https://flamecomics.xyz/browse", "https://flamecomics.xyz/browse"},
	}

	for _, c := range cases {
		f := &Flamecomics{Grabber: &Grabber{URL: c.input}}
		f.resolveSeriesURL()
		if f.URL != c.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", c.input, f.URL, c.want)
		}
	}
}

// TestFlamecomicsLinkRoundTrip lands pasted links on the chapter they name
// through the series listing, as the CLI and the app do. Tokens are mixed case
// (48 of 123 on series 154), so the link must keep its case to match.
func TestFlamecomicsLinkRoundTrip(t *testing.T) {
	const series = "https://flamecomics.xyz/series/154"
	fixtures := map[string]string{
		series: "flamecomics/series.html",
	}
	linkRoundTrip(t, func(g *Grabber) Site { return NewFlamecomics(g) }, fixtures, []linkCase{
		{link: series + "/6kU9AWmb5KYHXLnN", wantID: "6kU9AWmb5KYHXLnN"},
		{link: series + "/6kU9AWmb5KYHXLnN/", wantID: "6kU9AWmb5KYHXLnN"},
		{link: series + "/6kU9AWmb5KYHXLnN?x=1#p", wantID: "6kU9AWmb5KYHXLnN"},
		{link: series + "/59db3e9d851a0eac", wantID: "59db3e9d851a0eac"},
		{link: series, wantID: ""},
	})
}
