// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestBaozimhChapterNumber(t *testing.T) {
	tests := []struct {
		in     string
		want   float64
		wantOK bool
	}{
		// simplified script (mainland-China visitors)
		{"第109话", 109, true},
		// traditional script (everyone else)
		{"第109話", 109, true},
		// decimal and padded numbers
		{"第 1.5 话", 1.5, true},
		// multi-part chapters carry a (k/M) suffix on the reader page title
		{"第100話(1/2)", 100, true},
		// season-finale titles wrap the number in brackets
		{"第112話（第一季 最終話）", 112, true},
		{"第112話（第1季 最終話）", 112, true},
		// a free-badge prefix before the number is fine
		{"【免費】第109話", 109, true},
		// some series append a subtitle after the number ("第N話 標題")
		{"第1話 高武世界，夢中荒原", 1, true},
		{"第332話 抵達", 332, true},
		// other series list a bare number before the title, zero-padded or not
		{"001 傳染", 1, true},
		{"10 要人", 10, true},
		{"064 常總（下）", 64, true},
		{"062 校園（中）", 62, true},
		// the number can even run straight into the title
		{"40支援 （下）", 40, true},
		// entries without a number are skipped
		{"序章", 0, false},
		{"後記", 0, false},
		{"后记", 0, false},
		{"番外", 0, false},
		{"【免費】第一季 後記-3（JongBeom Lee, SOULPUNG）& 第二季預告", 0, false},
		// a digit-led date ("launch announcement") is not a chapter number
		{"7月18號正式上線！", 0, false},
		// update notices and cross-series promos carry no number either
		{"更新調整", 0, false},
		{"五一更新調整", 0, false},
		{"更新通知", 0, false},
		{"故事盡頭的時鐘發條", 0, false},
		{"傳說級新作來襲！", 0, false},
		// an unnumbered part (the site dropped the "36" prefix) is skipped too
		{"懸賞 （下）", 0, false},
		// a season-finale titled with a Chinese numeral can't be ranged
		{"第三季完結篇 破碎的拼圖", 0, false},
		// no chapter number anywhere
		{"", 0, false},
	}
	for _, tt := range tests {
		got, ok := baozimhChapterNumber(tt.in)
		if ok != tt.wantOK || got != tt.want {
			t.Errorf("baozimhChapterNumber(%q) = (%v, %v), want (%v, %v)", tt.in, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestBaozimhSeriesURL(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			"reader URL maps to its series",
			"https://www.twmanga.com/comic/chapter/shishangzuiqiangzhuixu-yuewenmanhua/0_8.html",
			"https://www.twmanga.com/comic/shishangzuiqiangzhuixu-yuewenmanhua",
		},
		{
			"reader URL without the file name still maps",
			"https://www.twmanga.com/comic/chapter/shishangzuiqiangzhuixu-yuewenmanhua",
			"https://www.twmanga.com/comic/shishangzuiqiangzhuixu-yuewenmanhua",
		},
		{
			"series URL is left alone",
			"https://www.twmanga.com/comic/shishangzuiqiangzhuixu-yuewenmanhua",
			"https://www.twmanga.com/comic/shishangzuiqiangzhuixu-yuewenmanhua",
		},
		{
			"query and fragment are dropped",
			"https://www.baozimh.com/comic/chapter/some-slug/0_8.html?x=1#top",
			"https://www.baozimh.com/comic/some-slug",
		},
		{
			"page_direct with comic_id resolves to series",
			"https://www.twmanga.com/user/page_direct?comic_id=zhihuojintiandelunhuiqishi-leehyunminiankanara&section_slot=0&chapter_slot=108",
			"https://www.twmanga.com/comic/zhihuojintiandelunhuiqishi-leehyunminiankanara",
		},
		{
			"unrelated path unchanged",
			"https://www.twmanga.com/",
			"https://www.twmanga.com/",
		},
		{
			// where twmanga's page_direct links redirect to
			"twbzmg reader URL maps to its series on the same host",
			"https://www.twbzmg.com/comic/chapter/zhihuojintiandelunhuiqishi-leehyunminiankanara/0_110.html",
			"https://www.twbzmg.com/comic/zhihuojintiandelunhuiqishi-leehyunminiankanara",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := baozimhSeriesURL(tt.in); got != tt.want {
				t.Errorf("baozimhSeriesURL(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// the site's domains match with any subdomain, a lookalike doesn't
func TestBaozimhTest(t *testing.T) {
	cases := map[string]bool{
		"https://www.baozimh.com/comic/x": true,
		"https://cn.bzmgcn.com/comic/x":   true,
		"https://www.twmanga.com/comic/x": true,
		// page_direct on twmanga redirects to the reader here
		"https://www.twbzmg.com/comic/chapter/x/0_110.html": true,
		"https://TWBZMG.com/comic/x":                        true,
		"https://www.cnbzmg.com/comic/x":                    true,
		"https://baozimh.com.evil.io/comic/x":               false,
		"https://nottwbzmg.com/comic/x":                     false,
		"https://example.com/twbzmg.com/comic/x":            false,
	}
	for u, want := range cases {
		if got, err := NewBaozimh(&Grabber{URL: u}).Test(); got != want || err != nil {
			t.Errorf("Test(%s) = %v, %v; want %v", u, got, err, want)
		}
	}
}

func TestBaozimhNextPartURL(t *testing.T) {
	tests := []struct {
		name string
		html string
		want string
	}{
		{
			// the part links found on real reader pages wrap their text in a
			// <span> and carry an absolute href
			name: "part page links the next part (traditional 下一頁)",
			html: `<html><body>
				<a href="https://www.twmanga.com/comic/foo/0_99_2.html"><span>下一頁</span></a>
			</body></html>`,
			want: "https://www.twmanga.com/comic/foo/0_99_2.html",
		},
		{
			name: "simplified 下一页 with a root-relative href",
			html: `<html><body>
				<a href="/user/page_direct/0_99_2.html">下一页</a>
			</body></html>`,
			want: "/user/page_direct/0_99_2.html",
		},
		{
			// the last part links 上一頁 (prev page) and 下一話 (next *chapter*),
			// neither of which is a next-page link
			name: "last part has no next-page link",
			html: `<html><body>
				<a href="prev.html"><span>上一頁</span></a>
				<a href="next-chapter.html"><span>下一話</span></a>
			</body></html>`,
			want: "",
		},
		{
			name: "single-part chapter has no navigation",
			html: `<html><body>
				<p>no nav</p>
			</body></html>`,
			want: "",
		},
		{
			// 上一頁 also contains the 頁 character but must not match, and the
			// first 下一頁 anchor in the document wins
			name: "prev and next nav both present",
			html: `<html><body>
				<a href="part-1.html">上一頁</a>
				<a href="part-3.html">下一頁</a>
			</body></html>`,
			want: "part-3.html",
		},
	}
	for _, tt := range tests {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(tt.html))
		if err != nil {
			t.Fatalf("%s: parse: %v", tt.name, err)
		}
		if got := baozimhNextPartURL(doc); got != tt.want {
			t.Errorf("%s: baozimhNextPartURL() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestBaozimhLinkRoundTrip lands pasted reader and page_direct links on their chapter,
// read from twmanga's mirror: baozimh.com answered 403 when the fixture was recorded.
func TestBaozimhLinkRoundTrip(t *testing.T) {
	const series = "https://www.twmanga.com/comic/19tian-oldxian"
	fixtures := map[string]string{
		series: "baozimh/series.html",
	}
	const id = "/user/page_direct?chapter_slot=282&comic_id=19tian-oldxian&section_slot=0"
	linkRoundTrip(t, func(g *Grabber) Site { return NewBaozimh(g) }, fixtures, []linkCase{
		{link: "https://www.twmanga.com/comic/chapter/19tian-oldxian/0_282.html", wantID: id},
		{link: "https://www.twmanga.com/comic/chapter/19tian-oldxian/0_282_2.html", wantID: id},
		{link: "https://www.twmanga.com/user/page_direct?comic_id=19tian-oldxian&section_slot=0&chapter_slot=282", wantID: id},
		{link: "https://www.twmanga.com/comic/chapter/19tian-oldxian/0_170.html", wantID: "/user/page_direct?chapter_slot=170&comic_id=19tian-oldxian&section_slot=0"},
		{link: series, wantID: ""},
	})
}
