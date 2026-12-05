// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import "testing"

func TestSubmanhwaTest(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://submanhwa.com/serie/el-mesias/1", true},
		{"https://www.submanhwa.com/serie/el-mesias", true},
		{"https://submanhwa.com/serie/el-mesias/12?page=1", true},
		{"https://example.com/serie/el-mesias/1", false},
		{"https://evil-submanhwa.com/serie/el-mesias", false},
	}

	for _, c := range cases {
		got, err := NewSubmanhwa(&Grabber{URL: c.url}).Test()
		if err != nil {
			t.Fatalf("Test(%q) error: %v", c.url, err)
		}
		if got != c.want {
			t.Errorf("Test(%q) = %v, want %v", c.url, got, c.want)
		}
	}
}

func TestSubmanhwaSeriesURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"https://submanhwa.com/serie/el-mesias/1", "https://submanhwa.com/serie/el-mesias", true},
		{"https://submanhwa.com/serie/el-mesias/12.5", "https://submanhwa.com/serie/el-mesias", true},
		{"https://submanhwa.com/serie/el-mesias/12/", "https://submanhwa.com/serie/el-mesias", true},
		{"https://submanhwa.com/serie/el-mesias/12?page=1", "https://submanhwa.com/serie/el-mesias", true},
		{"https://submanhwa.com/serie/el-mesias/12#page", "https://submanhwa.com/serie/el-mesias", true},
		{"https://submanhwa.com/serie/el-mesias", "https://submanhwa.com/serie/el-mesias", true},
		{"https://submanhwa.com/serie/el-mesias/", "https://submanhwa.com/serie/el-mesias", true},
		{"https://example.com/serie/el-mesias/1", "", false},
	}

	for _, c := range cases {
		matches := submanhwaSeriesRe.FindStringSubmatch(c.in)
		if c.ok {
			if len(matches) < 2 {
				t.Errorf("submanhwaSeriesRe(%q) no match, want %q", c.in, c.want)
				continue
			}
			if matches[1] != c.want {
				t.Errorf("submanhwaSeriesRe(%q) = %q, want %q", c.in, matches[1], c.want)
			}
			continue
		}
		if len(matches) >= 2 {
			t.Errorf("submanhwaSeriesRe(%q) = %q, want no match", c.in, matches[1])
		}
	}
}
