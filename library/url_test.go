// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import "testing"

func TestURLProblem(t *testing.T) {
	cases := []struct {
		url string
		ok  bool
	}{
		{"https://example.com/series/a", true},
		{"http://example.com/series/a", true},
		{"HTTPS://example.com/series/a", true},
		{"notaurl", false},
		{"example.com/series/a", false},
		{"ftp://example.com/series/a", false},
		{"", false},
		{"https://", false},
		{"https://exa mple.com/a", false},
		{" https://example.com/a", false},
	}
	for _, c := range cases {
		err := URLProblem(c.url)
		if (err == nil) != c.ok {
			t.Errorf("URLProblem(%q) = %v, want ok %v", c.url, err, c.ok)
		}
	}
}
