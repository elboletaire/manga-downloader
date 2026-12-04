package grabber

import "testing"

func TestJjmhwURL(t *testing.T) {
	for _, tc := range []struct {
		url, id string
		match   bool
	}{
		{"https://jjmhw.cc/book/42", "", true},
		{"https://www.jjmhw.cc/chapter/145/?from=example", "/chapter/145", true},
		{"https://jjmhw.cc.example.org/book/42", "", false},
		{"https://jjmhw.cc/search", "", false},
	} {
		site := NewJjmhw(&Grabber{URL: tc.url})
		ok, err := site.Test()
		if ok != tc.match || err != nil || site.LinkedID() != tc.id {
			t.Errorf("%s: match=%v, id=%q, err=%v", tc.url, ok, site.LinkedID(), err)
		}
	}
}
