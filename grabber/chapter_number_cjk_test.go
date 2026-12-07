package grabber

import "testing"

func TestParseChapterNumberCJK(t *testing.T) {
	tests := map[string]float64{
		"第1話":     1,
		"第12话 标题": 12,
		"第 3.5 話": 3.5,
		"第100回":   100,
		"第12話-后篇": 12,
	}
	for title, want := range tests {
		got, ok := parseChapterNumber(title)
		if !ok || got != want {
			t.Errorf("parseChapterNumber(%q) = %v, %v; want %v, true", title, got, ok, want)
		}
	}
}
