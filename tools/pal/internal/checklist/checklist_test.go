package checklist

import "testing"

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v30.1.0", "v30.0.9", true},
		{"v30.0.9", "v30.1.0", false},
		{"v31.0.0", "v30.9.9", true},
		{"v30.0.1", "v30.0.1", false},
	}
	for _, c := range cases {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%s, %s) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
