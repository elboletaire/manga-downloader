package grabber

import "testing"

func TestZaimanhuaURL(t *testing.T) {
	for _, tc := range []struct {
		url, id string
		match   bool
	}{
		{"https://manhua.zaimanhua.com/details/42", "", true},
		{"https://www.zaimanhua.com/view/example/42/145/?from=example", "145", true},
		{"https://notzaimanhua.com/details/42", "", false},
		{"https://manhua.zaimanhua.com/search", "", false},
	} {
		site := NewZaimanhua(&Grabber{URL: tc.url})
		ok, err := site.Test()
		if ok != tc.match || err != nil || site.LinkedID() != tc.id {
			t.Errorf("%s: match=%v, id=%q, err=%v", tc.url, ok, site.LinkedID(), err)
		}
	}
}
