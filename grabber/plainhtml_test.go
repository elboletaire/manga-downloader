// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestParseChapterNumber(t *testing.T) {
	cases := []struct {
		in     string
		want   float64
		wantOk bool
	}{
		{"Chapter 10", 10, true},
		{"chapter 290", 290, true}, // lowercase (dragontea)
		{"Chapter 10.5", 10.5, true},
		{"Ch. 5", 5, true},
		{"C. 12", 12, true},
		{"Capítulo 1188", 1188, true}, // spanish, accented (zonatmo)
		{"Capitulo 7", 7, true},       // spanish, no accent
		{"Chapitre 42", 42, true},     // french (sushiscan)
		{"  Chapter   3  ", 3, true},  // surrounding/inner whitespace
		{"Volume 18", 18, true},       // volume fallback (sushiscan)
		{"Vol. 2", 2, true},
		{"Vol.2 Chapter 15", 15, true}, // chapter preferred over volume
		{"Bölüm 12", 12, true},         // turkish (eldermanga)
		{"Bolum 3", 3, true},           // turkish, no diacritics
		{"507. Bölüm Manga Oku", 507, true},
		{"375.1. Bölüm", 375.1, true}, // turkish decimal
		{"#124 .Bölüm", 124, true},    // turkish, number first (trmanga)
		{"İlk Bölüm", 0, false},       // turkish, no number
		{"ตอนที่ 362", 362, true},     // thai (oremanga)
		{"ตอน 12.5", 12.5, true},
		{"Глава 15", 15, true},       // russian (yagami)
		{"Том 2 Глава 15", 15, true}, // russian, volume before chapter
		{"Глава 15.5", 15.5, true},   // russian decimal
		{"ГЛАВА 15", 15, true},       // russian, uppercase
		{"Том 2", 2, true},           // russian volume fallback
		{"Розділ 7", 7, true},        // ukrainian
		{"Rozdział 12", 12, true},    // polish
		{"Chương 12", 12, true},      // vietnamese
		{"Notice", 0, false},         // announcements have no number
		{"", 0, false},
	}

	for _, c := range cases {
		got, ok := parseChapterNumber(c.in)
		if ok != c.wantOk || (ok && got != c.want) {
			t.Errorf("parseChapterNumber(%q) = (%v, %v), want (%v, %v)", c.in, got, ok, c.want, c.wantOk)
		}
	}
}

// TestFetchChaptersURLFallback covers mangahub.io-style rows where the
// visible text has no "Chapter"/"Volume" keyword (just the manga name and
// number, e.g. "One Piece 1187") but the reader link still contains
// "chapter-<number>", which FetchChapters should parse as a fallback. It also
// covers the <small> "2 weeks ago" relative-date noise mangahub nests inside
// every chapter row, which must not leak into the parsed chapter title.
func TestFetchChaptersURLFallback(t *testing.T) {
	html := `<html><body><ul>
		<li class="list-group-item"><a href="https://mangahub.io/chapter/one-piece_142/chapter-1188">#1188 - Chapter 1188: Wailing Void<small>2 weeks ago</small></a></li>
		<li class="list-group-item"><a href="https://mangahub.io/chapter/one-piece_142/chapter-1187">#1187 - One Piece 1187<small>3 weeks ago</small></a></li>
		<li class="list-group-item"><a href="https://mangahub.io/chapter/one-piece_142/chapter-1181">#1181 - Ch. 1181<small>04-23-2026</small></a></li>
		<li class="list-group-item"><a href="https://mangahub.io/announcement">Site news</a></li>
	</ul></body></html>`

	doc := docFromHTML(t, html)
	m := PlainHTML{
		Grabber: &Grabber{URL: "https://mangahub.io/manga/one-piece_142"},
		doc:     doc,
		rows:    doc.Find("li.list-group-item"),
		site: SiteSelector{
			Link: "a",
		},
	}

	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(chapters) != 3 {
		t.Fatalf("got %d chapters, want 3 (announcement row should be skipped)", len(chapters))
	}
	want := []float64{1188, 1187, 1181}
	for i, c := range chapters {
		if got := c.GetNumber(); got != want[i] {
			t.Errorf("chapter %d: got number %v, want %v", i, got, want[i])
		}
	}
	if got := chapters[0].GetTitle(); strings.Contains(got, "ago") {
		t.Errorf("chapter title %q leaked the <small> relative-date noise", got)
	}
}

func TestRowVolume(t *testing.T) {
	cases := []struct {
		in     string
		number float64
		want   int
	}{
		{"Vol.2 Chapter 15", 15, 2},
		{"Vol. 1 · Ch. 1", 1, 1},
		{"Vol. 01 – Pról.", 1, 1},               // prologue numbered 1, volume 1
		{"Том 2 Глава 15", 15, 2},               // russian, volume before chapter
		{"Volume 18", 18, 18},                   // volume-only row is its own volume
		{"Том 2", 2, 2},                         // russian volume-only row
		{"Vol. 2 Chapter 15.5", 15.5, 2},        // decimal chapter keeps the whole volume
		{"Vol. 2.5 Chapter 15", 15, 0},          // decimal volume is unsure
		{"Vol. 2 Chapter 15 extra 3", 15, 2},    // chapter wins over the volume
		{"Vol. 3", 15, 0},                       // volume disagrees with the number
		{"Chapter 15", 15, 0},                   // no volume
		{"Vol. 2. Chapter 15", 15, 2},           // the dot ends the volume, not a decimal
		{"Vol.2.Ch.15", 15, 2},                  // dot before the chapter
		{"Volume 2.", 2, 2},                     // volume-only row with a trailing dot
		{"Chapter 120 - Vol. 13 Cover", 120, 0}, // a volume after the chapter is title text
		{"Ch. 50: Volume 5 Bonus", 50, 0},
		{"Chapter 10 vol 2024", 10, 0},
		{"Notice", 0, 0},
	}
	for _, c := range cases {
		if got := rowVolume(c.in, c.number); got != c.want {
			t.Errorf("rowVolume(%q, %v) = %d, want %d", c.in, c.number, got, c.want)
		}
	}
}

// a row that names only its volume releases the whole volume (#529)
func TestVolumeOnlyRow(t *testing.T) {
	cases := map[string]bool{
		"Volume 18":            true,
		"Volume 2.":            true,
		"Том 2":                true,
		"  Vol. 3  ":           true,
		"Vol. 01 – Pról.":      false, // a prologue of volume 1
		"Vol. 2 Chapter 2":     false, // a chapter numbered as its volume
		"Chapter 15":           false,
		"Volume 18 - The Gate": false, // a title beside the volume
		"Notice":               false,
	}
	for text, want := range cases {
		if got := volumeOnlyRow(text); got != want {
			t.Errorf("volumeOnlyRow(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestFetchChaptersReadsVolumes(t *testing.T) {
	html := `<html><body><ul>
		<li class="chapter"><a href="https://example.com/read/a-15">Vol.2 Chapter 15</a></li>
		<li class="chapter"><a href="https://example.com/read/a-1">Vol. 01 – Pról.</a></li>
		<li class="chapter"><a href="https://example.com/read/a-3">Volume 3</a></li>
		<li class="chapter"><a href="https://example.com/read/a-4">Chapter 4</a></li>
		<li class="chapter"><a href="https://example.com/read/a-5">Vol. 5 Chapter 5</a></li>
	</ul></body></html>`

	doc := docFromHTML(t, html)
	m := PlainHTML{
		Grabber: &Grabber{URL: "https://example.com/series/a"},
		doc:     doc,
		rows:    doc.Find("li.chapter"),
		site: SiteSelector{
			Link: "a",
		},
	}

	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	// only the "Volume 3" row holds a whole volume
	want := []struct {
		number float64
		volume int
		whole  bool
	}{{15, 2, false}, {1, 1, false}, {3, 3, true}, {4, 0, false}, {5, 5, false}}
	if len(chapters) != len(want) {
		t.Fatalf("got %d chapters, want %d", len(chapters), len(want))
	}
	for i, c := range chapters {
		if c.GetNumber() != want[i].number || VolumeOf(c) != want[i].volume || WholeVolume(c) != want[i].whole {
			t.Errorf("chapter %d: number %v volume %d whole %v, want %v, %d, %v", i, c.GetNumber(), VolumeOf(c), WholeVolume(c), want[i].number, want[i].volume, want[i].whole)
		}
	}
}

func docFromHTML(t *testing.T, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("could not parse html: %v", err)
	}
	return doc
}

func TestGetPlainHTMLImageURL(t *testing.T) {
	cases := []struct {
		name     string
		selector string
		html     string
		want     []string
	}{
		{
			name:     "chapImages javascript variable",
			selector: "img",
			html:     `<html><body><script>var chapImages = 'https://a.co/1.jpg,https://a.co/2.jpg'</script></body></html>`,
			want:     []string{"https://a.co/1.jpg", "https://a.co/2.jpg"},
		},
		{
			name:     "arraydata hidden layer",
			selector: "img",
			html:     `<html><body><div id="arraydata">https://a.co/1.jpg,https://a.co/2.jpg</div></body></html>`,
			want:     []string{"https://a.co/1.jpg", "https://a.co/2.jpg"},
		},
		{
			name:     "ts_reader javascript call (sushiscan)",
			selector: "#readerarea img",
			html:     `<html><body><script>ts_reader.run({"post_id":1,"sources":[{"source":"Server 1","images":["https:\/\/a.co\/1.jpg","https:\/\/a.co\/2.jpg"]}]});</script></body></html>`,
			want:     []string{"https://a.co/1.jpg", "https://a.co/2.jpg"},
		},
		{
			name:     "ts_reader file names holding brackets",
			selector: "#readerarea img",
			html:     `<html><body><script>ts_reader.run({"sources":[{"source":"Server 1","images":["https:\/\/a.co\/[Team]01.webp","https:\/\/a.co\/02].webp"]}]});</script></body></html>`,
			want:     []string{"https://a.co/[Team]01.webp", "https://a.co/02].webp"},
		},
		{
			name:     "templetoons.com double-escaped RSC pages array",
			selector: "img",
			html:     `<html><body><script>self.__next_f.push([1,"...{\"pages\":[\"https://media.templetoons.com/1.jpg\",\"https://media.templetoons.com/2.jpg\"]}..."])</script></body></html>`,
			want:     []string{"https://media.templetoons.com/1.jpg", "https://media.templetoons.com/2.jpg"},
		},
		{
			name:     "silentquill.net double-escaped RSC pages objects (relative urls)",
			selector: "img",
			html:     `<html><body><script>self.__next_f.push([1,"...{\"pages\":[{\"url\":\"/img/p/1-a\",\"width\":null,\"height\":null},{\"url\":\"/img/p/2-b\",\"width\":null,\"height\":null}],\"x\":1}..."])</script></body></html>`,
			want:     []string{"/img/p/1-a", "/img/p/2-b"},
		},
		{
			name:     "revivalscans.com double-escaped RSC pages objects with an id before the url",
			selector: "img",
			html:     `<html><body><script>self.__next_f.push([1,"...{\"pages\":[{\"id\":\"a1\",\"url\":\"/api/images/chapters/x/29/1.jpg\",\"pageNumber\":1},{\"id\":\"a2\",\"url\":\"/api/images/chapters/x/29/2.jpg\",\"pageNumber\":2}],\"x\":1}..."])</script></body></html>`,
			want:     []string{"/api/images/chapters/x/29/1.jpg", "/api/images/chapters/x/29/2.jpg"},
		},
		{
			name:     "arbitrary-key URL array on another Next.js site is not a page list",
			selector: "img",
			html:     `<html><head><link rel="canonical" href="https://a.co/comic/x/chapter-1"></head><body><script>self.__next_f.push([1,"...{\"gzap5a2\":[\"https://media.a.co/1.jpg\",\"https://media.a.co/2.jpg\"]}..."])</script><img src="https://a.co/fallback.jpg"/></body></html>`,
			want:     []string{"https://a.co/fallback.jpg"},
		},
		{
			name:     "RSC pages objects without a url fall through to the <img> tags",
			selector: "img.page",
			html:     `<html><body><script>self.__next_f.push([1,"...{\\"pages\\":[{\\"id\\":\\"a1\\",\\"pageNumber\\":1}],\\"x\\":1}..."])</script><img class="page" src="https://a.co/1.jpg"/></body></html>`,
			want:     []string{"https://a.co/1.jpg"},
		},
		{
			name:     "FoOlSlide var pages JSON array (deathtollscans)",
			selector: "img.open",
			html:     `<html><body><script>var pages = [{"id":1,"url":"https:\/\/a.co\/1.png","thumb_url":"https:\/\/a.co\/t1.png"},{"id":2,"url":"https:\/\/a.co\/2.png","thumb_url":"https:\/\/a.co\/t2.png"}]; var next_chapter = "https://a.co/next/";</script></body></html>`,
			want:     []string{"https://a.co/1.png", "https://a.co/2.png"},
		},
		{
			// read.yagami.me: the reader's own image markup, next to its icon imgs
			name:     "yagami reader web_img pages (FoOlSlide entry)",
			selector: `img.open, img[class^="page-"], .web_pictures img.web_img`,
			html: `<html><body><img class="icon off" src="https://a.co/glyphish/off/181.png" />` +
				`<div class="web_pictures"><img class="web_img" src="https://a.co/c/235/p01.png" oncontextmenu="return false"/>` +
				`<img class="web_img" src="https://a.co/c/235/p02.png" oncontextmenu="return false"/></div></body></html>`,
			want: []string{"https://a.co/c/235/p01.png", "https://a.co/c/235/p02.png"},
		},
		{
			name:     "ritharscans.com Alpine.js x-data immersiveReader blob",
			selector: "img",
			html:     `<html><body><div x-data="immersiveReader({ pages: [{&quot;path&quot;:&quot;series\/webtoon\/abc\/chapters\/def\/001.jpg&quot;,&quot;width&quot;:1080}], baseLink: 'https://a.co/storage/' })"></div></body></html>`,
			want:     []string{"https://a.co/storage/series/webtoon/abc/chapters/def/001.jpg"},
		},
		{
			name:     "ritharscans.com Alpine.js JSON.parse blob with absolute paths",
			selector: "img",
			html:     `<html><body><div x-data="immersiveReader({ canRead: true, pages: JSON.parse('[{\u0022path\u0022:\u0022https:\\\/\\\/cdn.a.co\\\/x\\\/001.jpg\u0022,\u0022width\u0022:500},{\u0022path\u0022:\u0022https:\\\/\\\/cdn.a.co\\\/x\\\/002.jpg\u0022,\u0022width\u0022:500}]'), baseLink: 'https:\/\/cdn.a.co\/' })"></div></body></html>`,
			want:     []string{"https://cdn.a.co/x/001.jpg", "https://cdn.a.co/x/002.jpg"},
		},
		{
			name:     "plain img src",
			selector: "div.reading-content img",
			html:     `<html><body><div class="reading-content"><img src="https://a.co/1.jpg"/><img src="https://a.co/2.jpg"/></div></body></html>`,
			want:     []string{"https://a.co/1.jpg", "https://a.co/2.jpg"},
		},
		{
			name:     "data-src fallback when src is a data uri",
			selector: "div.reading-content img",
			html:     `<html><body><div class="reading-content"><img src="data:image/gif;base64,abc" data-src="https://a.co/1.jpg"/></div></body></html>`,
			want:     []string{"https://a.co/1.jpg"},
		},
		{
			name:     "ts_reader inside a base64 data: script (themesia)",
			selector: "div.reading-content img",
			html: `<html><body><script defer src="data:text/javascript;base64,` +
				`dHNfcmVhZGVyLnJ1bih7InBvc3RfaWQiOjEsInNvdXJjZXMiOlt7InNvdXJjZSI6IlNlcnZlciAxIiwiaW1hZ2VzIjpbImh0dHBzOlwvXC9hLmNvXC8xLmpwZyIsImh0dHBzOlwvXC9hLmNvXC8yLmpwZyJdfV19KTs=` +
				`"></script></body></html>`,
			want: []string{"https://a.co/1.jpg", "https://a.co/2.jpg"},
		},
		{
			name:     "ts_reader inside a LiteSpeed-deferred base64 script (komikzona)",
			selector: "div.reading-content img",
			html: `<html><body><script type="litespeed/javascript" data-src="data:text/javascript;base64,` +
				`dHNfcmVhZGVyLnJ1bih7InNvdXJjZXMiOlt7InNvdXJjZSI6IlNlcnZlciAxIiwiaW1hZ2VzIjpbImh0dHBzOlwvXC9hLmNvXC8xLmpwZyIsImh0dHBzOlwvXC9hLmNvXC8yLmpwZyJdfV19KTs=` +
				`"></script></body></html>`,
			want: []string{"https://a.co/1.jpg", "https://a.co/2.jpg"},
		},
		{
			name:     "lazy-load attribute when src is a gif placeholder",
			selector: "div.reading-content img",
			html:     `<html><body><div class="reading-content"><img src="https://a.co/img/placeholder.gif" data-original="https://a.co/1.jpg"/><img src="data:image/gif;base64,abc" data-lazy-src="https://a.co/2.jpg"/></div></body></html>`,
			want:     []string{"https://a.co/1.jpg", "https://a.co/2.jpg"},
		},
		{
			name:     "RSC page objects are not a URL array (visorotaku)",
			selector: `img[alt*=" pág. "]`,
			html: `<html><body><script>self.__next_f.push([1,"...{\"pages\":[{\"id\":\"a\",\"width\":720,\"image_url\":\"https://cdn.example/1.webp\"}]}..."])</script>` +
				`<img src="https://cdn.example/1.webp" alt="Chapter cap. 1 pág. 1"></body></html>`,
			want: []string{"https://cdn.example/1.webp"},
		},
		{
			name:     "obfuscated data-src array assignment (mangakatana)",
			selector: "#imgs img",
			html: `<html><body><div id="imgs"><img data-src="#"/><img data-src="#"/></div>` +
				`<script>var ytaw=['https://a.co/1.jpg',];var thzq=['https://a.co/1.jpg','https://a.co/2.jpg',];` +
				`function kxatz(){for(i=thzq.length-1;i>=0;i--){var obj=$('#imgs img:eq('+i+')');obj.attr('data-src', thzq[i]);}}</script>` +
				`</body></html>`,
			want: []string{"https://a.co/1.jpg", "https://a.co/2.jpg"},
		},
		{
			name:     "var pages JSON blob (dynasty-scans)",
			selector: "#reader img",
			html:     `<html><body><div id="reader"><img src="/system/releases/000/1/00.webp"/></div><script>var pages = [{"image":"/system/releases/000/1/00.webp","name":"00","width":1,"height":1},{"image":"/system/releases/000/1/01.webp","name":"01","width":1,"height":1}];</script></body></html>`,
			want:     []string{"/system/releases/000/1/00.webp", "/system/releases/000/1/01.webp"},
		},
		{
			name:     "uid attribute takes priority over an unswapped lazy-load placeholder (asmotoon)",
			selector: "img.myImage",
			html:     `<html><body><img src="/assets/images/placeholder.svg" uid="abc123" class="myImage"/></body></html>`,
			want:     []string{"https://cdn.meowing.org/uploads/abc123"},
		},
		{
			name:     "uid attribute built from a template-literal script (writerscans)",
			selector: "img.myImage",
			html: `<html><body><div id="pages">` +
				`<img src="/placeholder.svg" uid="abc123" class="myImage"/>` +
				`<img src="/placeholder.svg" uid="def456" class="myImage"/>` +
				`</div><script>let realUrl = ` + "`https://cdn.example.com/uploads/${uid}`" + `;</script></body></html>`,
			want: []string{"https://cdn.example.com/uploads/abc123", "https://cdn.example.com/uploads/def456"},
		},
		{
			name:     "uid attribute built from a JS template literal (mistscans)",
			selector: "#pages img",
			html: `<html><body><div id="pages">` +
				`<img src="/placeholder.svg" uid="1.avif" class="lazy"/>` +
				`<img src="/placeholder.svg" uid="2.avif" class="lazy"/>` +
				`</div><script>let realUrl = ` + "`https://cdn.example.org/uploads/${uid}`" + `;</script></body></html>`,
			want: []string{"https://cdn.example.org/uploads/1.avif", "https://cdn.example.org/uploads/2.avif"},
		},
		{
			name:     "only the uploaded pages, not the reader's icon and ads (templetoons.com)",
			selector: `img[src*="/uploads/"]`,
			html: `<html><body><img src="/icon.webp"/><div data-index="0"><img src="https://media.templetoons.com/file/t/uploads/series/s/1/01.jpg"/></div>` +
				`<img src="https://templetoons.com/promo/reader-ad-pc.webp"/></body></html>`,
			want: []string{"https://media.templetoons.com/file/t/uploads/series/s/1/01.jpg"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := getPlainHTMLImageURL(c.selector, docFromHTML(t, c.html))
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("getPlainHTMLImageURL() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestResolveURL(t *testing.T) {
	cases := []struct {
		name string
		mURL string
		href string
		want string
	}{
		{
			name: "already absolute",
			mURL: "https://tcbonepiecechapters.com/mangas/5/one-piece",
			href: "https://tcbonepiecechapters.com/chapters/1100",
			want: "https://tcbonepiecechapters.com/chapters/1100",
		},
		{
			name: "root-relative (leading slash), matches old BaseUrl()-prefixing behaviour",
			mURL: "https://asurascans.com/comics/foo",
			href: "/comics/foo/chapter/1",
			want: "https://asurascans.com/comics/foo/chapter/1",
		},
		{
			name: "directory-relative, no leading slash (templetoons.com)",
			mURL: "https://templetoons.com/comic/bl-antidote",
			href: "bl-antidote/chapter-88",
			want: "https://templetoons.com/comic/bl-antidote/chapter-88",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := PlainHTML{Grabber: &Grabber{URL: c.mURL}}
			if got := m.resolveURL(c.href); got != c.want {
				t.Errorf("resolveURL(%q) with mURL=%q = %q, want %q", c.href, c.mURL, got, c.want)
			}
		})
	}
}

// TestNyraxFlagsPlusRowsLocked checks that only nyraxmanga.com's PLUS rows are
// flagged, and that the same markup on another host isn't claimed by the entry.
func TestNyraxFlagsPlusRowsLocked(t *testing.T) {
	var entry SiteSelector
	for _, sel := range plainHTMLSelectors {
		if strings.Contains(sel.Rows, "nyraxmanga.com") {
			entry = sel
		}
	}
	if entry.Rows == "" {
		t.Fatal("no nyraxmanga.com entry")
	}

	row := func(host, class, num, badge string) string {
		return `<li class="` + class + `" data-num="` + num + `"><div class="chbox"><div class="eph-num">` +
			`<a href="https://` + host + `/series-chapter-` + num + `/"><span class="chapternum">Chapter ` + num + `</span>` +
			`<span class="` + badge + `-badge">X</span></a></div></div></li>`
	}
	page := func(host string) string {
		return `<html><body><div id="chapterlist"><ul>` +
			row(host, "chapter-is-locked", "2", "plus") + row(host, "", "1", "free") +
			`</ul></div></body></html>`
	}

	m := PlainHTML{Grabber: &Grabber{URL: "https://nyraxmanga.com/manga/series/"}, doc: docFromHTML(t, page("nyraxmanga.com")), site: entry}
	m.rows = m.doc.Find(m.site.Rows)
	chapters, errs := m.FetchChapters()
	if len(errs) != 0 || len(chapters) != 2 {
		t.Fatalf("chapters = %d, errs = %v", len(chapters), errs)
	}
	if !LockedOf(chapters[0]) || LockedOf(chapters[1]) {
		t.Errorf("locked = [%v %v], want [true false]", LockedOf(chapters[0]), LockedOf(chapters[1]))
	}

	if n := docFromHTML(t, page("example.com")).Find(entry.Rows).Length(); n != 0 {
		t.Errorf("entry matches %d rows of another host", n)
	}
}

// TestFetchTitleStripsNoise covers mangahub.io-style h1 headings that nest a
// "Hot" badge and a huge <small> block of alternate-script/language titles,
// which must not end up in the fetched title (it would blow past filesystem
// filename length limits).
func TestFetchTitleStripsNoise(t *testing.T) {
	html := `<html><body><h1 class="_3xnDj">One Piece<a href="/popular" class="label label-hot manga-label">Hot</a><small>ワンピース; Ван Піс</small></h1></body></html>`
	m := PlainHTML{
		doc:  docFromHTML(t, html),
		site: SiteSelector{Title: "h1"},
	}

	got, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "One Piece" {
		t.Errorf("FetchTitle() = %q, want %q", got, "One Piece")
	}
}

func TestSanitizeTitle(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"  One   Piece  ", "One Piece"},
		{"One\n\tPiece", "One Piece"},
		{"One Piece", "One Piece"},
	}
	for _, c := range cases {
		if got := sanitizeTitle(c.in); got != c.want {
			t.Errorf("sanitizeTitle(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// PlainHTML.Test must only claim a site whose rows it can number: an entry
// matching rows with no readable chapter number would list nothing, and that
// shadows the later grabbers (tcb) that can. The entry used here is the
// li.wp-manga-chapter one, with Chapter/Link selectors on the <a>.
func TestPlainHTMLTestNeedsReadableNumbers(t *testing.T) {
	cases := []struct {
		name string
		html string
		want bool
	}{
		{
			name: "rows without a readable number are declined",
			html: `<ul><li class="wp-manga-chapter"><a href="https://example.com/manga/berserk/berserk-326/">Berserk 326</a></li></ul>`,
			want: false,
		},
		{
			name: "rows with a number in the text are claimed",
			html: `<ul><li class="wp-manga-chapter"><a href="https://example.com/manga/berserk/berserk-326/">Chapter 326</a></li></ul>`,
			want: true,
		},
		{
			name: "rows numbered from the reader url are claimed",
			html: `<ul><li class="wp-manga-chapter"><a href="https://example.com/manga/berserk/chapter-326/">Berserk</a></li></ul>`,
			want: true,
		},
		{
			name: "a page with no matching rows is declined as before",
			html: `<ul><li>nothing here</li></ul>`,
			want: false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, "<html><body>"+c.html+"</body></html>")
			}))
			defer srv.Close()

			m := NewPlainHTML(&Grabber{URL: srv.URL + "/manga/berserk/"})
			got, err := m.Test()
			if err != nil {
				t.Fatalf("Test() error = %v", err)
			}
			if got != c.want {
				t.Errorf("Test() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestStripSeriesTitle(t *testing.T) {
	cases := []struct {
		title, series, want string
	}{
		{"One Piece Chapter 5", "One Piece", "Chapter 5"},
		{"one piece - Chapter 5", "One Piece", "Chapter 5"},
		{"One Piece, Chapter 5", "One Piece", "Chapter 5"},
		{"One Piece", "One Piece", ""},
		{"Dan Chapter 1", "Dan", "Chapter 1"},           // whole word only
		{"Danger Chapter 1", "Dan", "Danger Chapter 1"}, // not a prefix of a word
		{"Chapter 5", "One Piece", "Chapter 5"},         // no series prefix
		{"Chapter 5", "", "Chapter 5"},                  // unknown series title
	}
	for _, c := range cases {
		if got := stripSeriesTitle(c.title, c.series); got != c.want {
			t.Errorf("stripSeriesTitle(%q, %q) = %q, want %q", c.title, c.series, got, c.want)
		}
	}
}

// TestFetchChaptersTitles covers the title clean-up in FetchChapters: the
// series title is dropped from the chapter title, ChapterTitleStrip removes the
// site's own noise, and a title left with just the number is labelled "Chapter N".
func TestFetchChaptersTitles(t *testing.T) {
	html := `<html><head></head><body>
		<h1 class="title">One Piece</h1>
		<ul id="chapterlist">
			<li><a href="https://example.com/c/1"><span class="n">Chapter 1</span><span class="t">One Piece Chapter 1</span></a></li>
			<li><a href="https://example.com/c/2"><span class="n">Chapter 2.5</span><span class="t">Chapter 2.5</span></a></li>
			<li><a href="https://example.com/c/3"><span class="n">Chapter 3</span><span class="t">#3 Bölüm</span></a></li>
			<li><a href="https://example.com/c/4"><span class="n">Chapter 4</span><span class="t">4</span></a></li>
			<li><a href="https://example.com/c/5"><span class="n">Chapter 5</span><span class="t">  </span></a></li>
			<li><a href="https://example.com/c/6"><span class="n">Announcement</span><span class="t">One Piece</span></a></li>
		</ul></body></html>`
	m := PlainHTML{
		doc: docFromHTML(t, html),
		site: SiteSelector{
			Title:             "h1.title",
			Rows:              "#chapterlist li a",
			Chapter:           "span.n",
			ChapterTitle:      "span.t",
			ChapterTitleStrip: `^#?\d+\s*Bölüm$`,
		},
	}
	m.rows = m.doc.Find(m.site.Rows)

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	// the announcement row has no chapter number, so it is dropped
	want := []string{"Chapter 1", "Chapter 2.5", "Chapter 3", "Chapter 4", "Chapter 5"}
	if len(chapters) != len(want) {
		t.Fatalf("expected %d chapters, got %d", len(want), len(chapters))
	}
	for i, c := range chapters {
		if got := ChapterLabel(c); got != want[i] {
			t.Errorf("chapter %d title = %q, want %q", i, got, want[i])
		}
	}
}

// TestFetchChaptersStripsReleaseDate covers the demonicscans entry,
// whose chapter rows end in the release date.
func TestFetchChaptersStripsReleaseDate(t *testing.T) {
	html := `<html><body><h1>Series</h1><div id="chapters-list">
		<li><a href="https://example.com/chapter/1">Chapter 52.1 <span>2026-06-02</span></a></li>
		</div></body></html>`
	var site SiteSelector
	for _, s := range plainHTMLSelectors {
		if s.Rows == "#chapters-list li" {
			site = s
		}
	}
	m := PlainHTML{doc: docFromHTML(t, html), site: site}
	m.rows = m.doc.Find(site.Rows)

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 || len(chapters) != 1 {
		t.Fatalf("got %d chapters, errors %v", len(chapters), errs)
	}
	if got := chapters[0].GetTitle(); got != "Chapter 52.1" {
		t.Errorf("title = %q, want %q", got, "Chapter 52.1")
	}
}

// TestFetchChaptersDandadanCards covers the card entry shared by dandadanmanga,
// gutsberserk and sxfmanga: the full list is in the chapter cards, and the
// Madara widget lists only the latest. A titled card's label is its subtitle;
// an untitled one is numbered, as the card's empty subtitle div is skipped.
func TestFetchChaptersDandadanCards(t *testing.T) {
	html := `<html><body>
		<h1>Dandadan Manga</h1>
		<ul class="listing-chapters_wrap">
			<li class="col-xl-3 mb-1 col-lg-4 col-12 col-md-6 col-sm-6 h-auto m-chapter m-p"><div class="h-full main-chapter"><div class="d-flex justify-content-between align-items-start main-chapter-1">
				<a href="https://ww5.dandadanmanga.net/manga/dandadan-chapter-254/"><div class="p-3 chapter-content d-flex justify-content-between flex-column"><div class="font50">Dandadan, Chapter 254</div> <div>Chapter 254: Tell Me Everything, Turbo Granny</div></div></a>
				<a class="button-rs" href="https://ww5.dandadanmanga.net/manga/dandadan-chapter-254/">Read</a>
			</div></div></li>
			<li class="col-xl-3 mb-1 col-lg-4 col-12 col-md-6 col-sm-6 h-auto m-chapter m-p"><div class="h-full main-chapter"><div class="d-flex justify-content-between align-items-start main-chapter-1">
				<a href="https://ww5.dandadanmanga.net/manga/dandadan-chapter-246/"><div class="p-3 chapter-content d-flex justify-content-between flex-column"><div class="font50">Dandadan, Chapter 246</div> <div></div></div></a>
				<a class="button-rs" href="https://ww5.dandadanmanga.net/manga/dandadan-chapter-246/">Read</a>
			</div></div></li>
			<li class="col-xl-3 mb-1 col-lg-4 col-12 col-md-6 col-sm-6 h-auto m-chapter m-p"><div class="h-full main-chapter"><div class="d-flex justify-content-between align-items-start main-chapter-1">
				<a href="https://ww5.dandadanmanga.net/manga/dandadan-chapter-10-5/"><div class="p-3 chapter-content d-flex justify-content-between flex-column"><div class="font50">Dandadan, Chapter 10.5</div> <div></div></div></a>
				<a class="button-rs" href="https://ww5.dandadanmanga.net/manga/dandadan-chapter-10-5/">Read</a>
			</div></div></li>
		</ul>
		<ul class="row"><li class="wp-manga-chapter"><a href="https://ww5.dandadanmanga.net/manga/dandadan-chapter-254/">Chapter 254</a></li></ul>
		</body></html>`

	var site SiteSelector
	for _, s := range plainHTMLSelectors {
		if s.Rows == ".m-chapter .main-chapter-1 > a:not(.button-rs)" {
			site = s
		}
	}
	m := PlainHTML{doc: docFromHTML(t, html), site: site}
	m.rows = m.doc.Find(site.Rows)

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	want := []string{"Chapter 254: Tell Me Everything, Turbo Granny", "Chapter 246", "Chapter 10.5"}
	if len(chapters) != len(want) {
		t.Fatalf("expected %d chapters, got %d", len(want), len(chapters))
	}
	for i, c := range chapters {
		if got := ChapterLabel(c); got != want[i] {
			t.Errorf("chapter %d label = %q, want %q", i, got, want[i])
		}
	}
}

// TestSeriesURLCandidates tests the SeriesLink selector precedence and generic
// candidate extraction (breadcrumbs, back-links, parent paths).
func TestSeriesURLCandidates(t *testing.T) {
	tests := []struct {
		name      string
		pageURL   string
		html      string
		selectors []SiteSelector
		check     func(candidates []string) bool
	}{
		{
			name:    "SeriesLink selector comes first",
			pageURL: "https://example.com/chapter-5/",
			html:    `<html><body><a class="back-link" href="/series/slug/">Back</a><a href="/other/">Other</a></body></html>`,
			selectors: []SiteSelector{
				{SeriesLink: ".back-link"},
			},
			check: func(candidates []string) bool {
				return len(candidates) > 0 && strings.Contains(candidates[0], "/series/slug/")
			},
		},
		{
			name:    "FoOlSlide reader with placeholder pages finds its series",
			pageURL: "https://example.com/lector/read/slug/es/1/3/",
			html: `<html><body><h1 class="tbtitle"><a href="https://example.com/lector/series/slug/">Slug</a></h1>` +
				`<a href="https://example.com/lector/">Home</a><img class="page-0" src=""></body></html>`,
			selectors: plainHTMLSelectors,
			check: func(candidates []string) bool {
				return len(candidates) > 0 && candidates[0] == "https://example.com/lector/series/slug/"
			},
		},
		{
			name:      "reject listing paths like /manga/",
			pageURL:   "https://example.com/series/slug/chapter-1/",
			html:      `<html><body><a href="/manga/">List</a></body></html>`,
			selectors: []SiteSelector{},
			check: func(candidates []string) bool {
				for _, c := range candidates {
					if strings.Contains(c, "/manga/") && !strings.Contains(c, "/series/") {
						return false
					}
				}
				return true
			},
		},
		{
			name:      "root-relative parent path is a candidate",
			pageURL:   "https://example.com/comics/my-series/chapter/5",
			html:      `<html><body><a href="/comics/my-series">Series</a></body></html>`,
			selectors: []SiteSelector{},
			check: func(candidates []string) bool {
				for _, c := range candidates {
					if strings.Contains(c, "/comics/my-series") {
						return true
					}
				}
				return false
			},
		},
		{
			name:    "SeriesLink from matching Image selector beats parent path ordering",
			pageURL: "https://example.com/chapter-5/",
			html: `<html><body>` +
				`<img class="reader-img" src="page1.jpg"/>` +
				`<a class="back" href="/series/the-slug/">Back</a>` +
				`<a href="/chapter-4/">Prev</a>` +
				`</body></html>`,
			selectors: []SiteSelector{
				{Image: "img.reader-img", SeriesLink: "a.back"},
			},
			check: func(candidates []string) bool {
				return len(candidates) > 0 && strings.Contains(candidates[0], "/series/the-slug/")
			},
		},
		{
			name:    "SeriesLink skipped when Image selector does not match",
			pageURL: "https://example.com/chapter-5/",
			html: `<html><body>` +
				`<a class="back" href="/series/other-series/">Back</a>` +
				`</body></html>`,
			selectors: []SiteSelector{
				// Image selector won't match (no picture elements on the page)
				{Image: "picture img", SeriesLink: "a.back"},
			},
			check: func(candidates []string) bool {
				for _, c := range candidates {
					if strings.Contains(c, "/series/other-series/") {
						return false // SeriesLink should have been skipped
					}
				}
				return true
			},
		},
		{
			name:    "chapter path rewritten to the series with no link on the page (revivalscans free chapter)",
			pageURL: "https://www.revivalscans.com/read/beautiful-days/31",
			html:    `<html><body><img class="logo-image" alt="RevivalScans" src="/logo.png"/><img src="/api/images/x.jpg"/></body></html>`,
			selectors: []SiteSelector{
				{ChapterPath: `^/read/([^/]+)/[^/]+/?$`, SeriesPath: "/series/$1", RewriteGuard: `img.logo-image[alt="RevivalScans"]`},
			},
			check: func(candidates []string) bool {
				return len(candidates) > 0 && candidates[0] == "https://www.revivalscans.com/series/beautiful-days"
			},
		},
		{
			name:    "chapter path rewrite deduplicates with the back link (revivalscans paid chapter)",
			pageURL: "https://www.revivalscans.com/read/beautiful-days/92",
			html:    `<html><body><img class="logo-image" alt="RevivalScans" src="/logo.png"/><a class="reader-back" href="/series/beautiful-days">Back</a></body></html>`,
			selectors: []SiteSelector{
				{ChapterPath: `^/read/([^/]+)/[^/]+/?$`, SeriesPath: "/series/$1", RewriteGuard: `img.logo-image[alt="RevivalScans"]`, SeriesLink: `a.reader-back`},
			},
			check: func(candidates []string) bool {
				return len(candidates) == 1 && candidates[0] == "https://www.revivalscans.com/series/beautiful-days"
			},
		},
		{
			name:    "chapter path rewrite ignores other paths",
			pageURL: "https://www.revivalscans.com/series/beautiful-days",
			html:    `<html><body><img class="logo-image" alt="RevivalScans" src="/logo.png"/></body></html>`,
			selectors: []SiteSelector{
				{ChapterPath: `^/read/([^/]+)/[^/]+/?$`, SeriesPath: "/series/$1", RewriteGuard: `img.logo-image[alt="RevivalScans"]`},
			},
			check: func(candidates []string) bool {
				return len(candidates) == 0
			},
		},
		{
			name:    "chapter path rewrite is not applied to another host's /read/ page without the guard",
			pageURL: "https://other.example/read/a/b",
			html:    `<html><body><img class="logo-image" alt="Other" src="/logo.png"/></body></html>`,
			selectors: []SiteSelector{
				{ChapterPath: `^/read/([^/]+)/[^/]+/?$`, SeriesPath: "/series/$1", RewriteGuard: `img.logo-image[alt="RevivalScans"]`},
			},
			check: func(candidates []string) bool {
				return len(candidates) == 0
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := docFromHTML(t, tt.html)
			candidates := seriesURLCandidates(doc, tt.pageURL, "", tt.selectors)
			if !tt.check(candidates) {
				t.Errorf("seriesURLCandidates check failed. Got: %v", candidates)
			}
		})
	}
}

// TestSeriesURLCandidatesMovedHost pastes a chapter on a domain that redirects
// to the new one: the back link on the host it was served from is the series,
// and an unrelated host's back link still gets nothing.
func TestSeriesURLCandidatesMovedHost(t *testing.T) {
	tests := []struct {
		name     string
		backLink string
		want     []string
	}{
		{
			name:     "back link on the redirected host is accepted",
			backLink: "{new}/absolute-sword-sense/",
			want:     []string{"{new}/absolute-sword-sense/"},
		},
		{
			name:     "back link on an unrelated host is rejected",
			backLink: "https://elsewhere.example/absolute-sword-sense/",
			want:     nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// the new domain serves the chapter page, linking back to its series
			var newSite *httptest.Server
			newSite = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `<html><body><div class="allc">Manga <a href="%s">Series</a></div></body></html>`,
					strings.ReplaceAll(tt.backLink, "{new}", newSite.URL))
			}))
			defer newSite.Close()
			// the old domain redirects every page to the new one
			oldSite := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, newSite.URL+r.URL.Path, http.StatusMovedPermanently)
			}))
			defer oldSite.Close()

			pasted := oldSite.URL + "/absolute-sword-sense-205/"
			body, served, err := fetchPageFinal(pasted)
			if err != nil {
				t.Fatal(err)
			}
			if served != newSite.URL+"/absolute-sword-sense-205/" {
				t.Fatalf("served from %q, want the redirected URL", served)
			}

			doc := docFromHTML(t, body)
			got := seriesURLCandidates(doc, pasted, served, plainHTMLSelectors)
			var want []string
			for _, w := range tt.want {
				want = append(want, strings.ReplaceAll(w, "{new}", newSite.URL))
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("seriesURLCandidates() = %v, want %v", got, want)
			}
		})
	}
}

// TestSeriesURLCandidatesMovedPath resolves a relative back link against the
// URL the page was served from, as a browser does, when the move changed the path
// too, and leaves out a link to the served page itself
func TestSeriesURLCandidatesMovedPath(t *testing.T) {
	doc := docFromHTML(t, `<html><body><div class="allc">Manga <a href="./">Series</a>
		<a href="https://new.example/series/comic/slug/chapter-5">This chapter</a></div></body></html>`)
	got := seriesURLCandidates(doc, "https://old.example/series/slug/chapter-5",
		"https://new.example/series/comic/slug/chapter-5", plainHTMLSelectors)
	if want := []string{"https://new.example/series/comic/slug/"}; !reflect.DeepEqual(got, want) {
		t.Errorf("seriesURLCandidates() = %v, want %v", got, want)
	}
}

// TestIsListingPath verifies that paths like /manga/, /series/, /comics/ are
// rejected as listing pages rather than series pages.
func TestIsListingPath(t *testing.T) {
	tests := []struct {
		url      string
		wantTrue bool
	}{
		{"https://example.com/manga/", true},
		{"https://example.com/series/", true},
		{"https://example.com/comics/", true},
		{"https://example.com/manga/slug/", false},
		{"https://example.com/series/slug/", false},
		{"https://example.com/", false},
	}

	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			if isListingPath(tt.url) != tt.wantTrue {
				t.Errorf("isListingPath got %v, want %v", !tt.wantTrue, tt.wantTrue)
			}
		})
	}
}

// TestResolveSeriesURLFetchCap verifies that resolveSeriesURL fetches at most
// 3 candidates even when more are available, and returns the first that works.
func TestResolveSeriesURLFetchCap(t *testing.T) {
	// Series page uses the mangapill-style selector so testCandidateSeriesURL
	// can recognise it. The path /manga/the-series/ has two segments, so
	// isListingPath won't filter it out.
	const seriesHTML = `<html><body>
<h1>My Series</h1>
<div id="chapters"><ul data-filter-list="">
  <a href="/chapters/1">Chapter 1</a>
  <a href="/chapters/2">Chapter 2</a>
</ul></div>
</body></html>`

	fetches := 0
	mux := http.NewServeMux()
	// Candidates 1 and 2 return no rows; candidate 3 is the real series page.
	// Candidate 4 must never be fetched.
	for _, path := range []string{"/miss1/", "/miss2/"} {
		p := path
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			fetches++
			_, _ = w.Write([]byte(`<html><body><p>nothing</p></body></html>`))
		})
	}
	mux.HandleFunc("/manga/the-series/", func(w http.ResponseWriter, r *http.Request) {
		fetches++
		_, _ = w.Write([]byte(seriesHTML))
	})
	mux.HandleFunc("/miss4/", func(w http.ResponseWriter, r *http.Request) {
		fetches++
		t.Error("4th candidate fetched; cap should have stopped at 3")
		_, _ = w.Write([]byte(`<html><body></body></html>`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	// Reader HTML whose breadcrumbs produce four candidates in order.
	// All URLs are absolute so they won't be filtered by isListingPath
	// (single-segment paths like /manga/ would be).
	readerHTML := `<html><body>` +
		`<nav aria-label="Breadcrumb">` +
		`<a href="` + srv.URL + `/miss1/">A</a>` +
		`<a href="` + srv.URL + `/miss2/">B</a>` +
		`<a href="` + srv.URL + `/manga/the-series/">C</a>` +
		`<a href="` + srv.URL + `/miss4/">D</a>` +
		`</nav>` +
		`</body></html>`
	mux.HandleFunc("/chapter-5/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(readerHTML))
	})

	m := NewPlainHTML(&Grabber{URL: srv.URL + "/chapter-5/", Settings: &Settings{}})
	ok, err := m.Test()
	if err != nil || ok {
		t.Fatalf("Test() = %v, %v; expected false (resolution deferred to resolveSeriesURL)", ok, err)
	}
	if !m.resolveSeriesURL() {
		t.Fatal("resolveSeriesURL() = false; expected series to be resolved")
	}
	if fetches != 3 {
		t.Errorf("fetched %d candidates, want 3 (cap at 3)", fetches)
	}
}

// TestFollowSeriesLinkMistscans verifies that a chapter page for the
// mistscans/writerscans platform (h1 contains a /series/ link, #chapters has
// direct-child <a> rows) is resolved to the series page: Test() follows the
// SeriesLink, updates m.URL, and FetchTitle returns the series title.
func TestFollowSeriesLinkMistscans(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()

	chapterHTML := `<html><body>` +
		`<h1><span><a href="/series/my-manga/">My Series</a> - Chapter 5</span></h1>` +
		`<div id="chapters">` +
		`<a href="/chapter/aaa/" class="group"><span class="text-sm truncate">Chapter 5</span></a>` +
		`<a href="/chapter/bbb/" class="group"><span class="text-sm truncate">Chapter 4</span></a>` +
		`</div>` +
		`<div id="pages"><img src="/placeholder.svg" uid="img1" class="lazy"/></div>` +
		`<script>let realUrl = ` + "`https://cdn.example.org/uploads/${uid}`" + `;</script>` +
		`</body></html>`

	seriesHTML := `<html><body>` +
		`<h1>My Series</h1>` +
		`<div id="chapters">` +
		`<a href="/chapter/aaa/" class="group"><span class="text-sm truncate">Chapter 5</span></a>` +
		`<a href="/chapter/bbb/" class="group"><span class="text-sm truncate">Chapter 4</span></a>` +
		`</div>` +
		`</body></html>`

	mux.HandleFunc("/chapter/abc/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, chapterHTML)
	})
	mux.HandleFunc("/series/my-manga/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, seriesHTML)
	})
	// testCandidateSeriesURL may also try /chapter/ as a candidate
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><p>not found</p></body></html>`)
	})

	m := NewPlainHTML(&Grabber{URL: srv.URL + "/chapter/abc/", Settings: &Settings{}})
	ok, err := m.Test()
	if err != nil {
		t.Fatalf("Test() error = %v", err)
	}
	if !ok {
		t.Fatal("Test() = false, want true")
	}

	wantURL := srv.URL + "/series/my-manga/"
	if m.URL != wantURL {
		t.Errorf("m.URL = %q, want %q", m.URL, wantURL)
	}

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error = %v", err)
	}
	if title != "My Series" {
		t.Errorf("FetchTitle() = %q, want %q", title, "My Series")
	}
}

// TestFollowSeriesLinkRitharscans verifies that a chapter page for the
// ritharscans platform (div.chapter-card wrapper, a.group series link) is
// resolved to the series page by Test() following the SeriesLink.
func TestFollowSeriesLinkRitharscans(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()

	chapterHTML := `<html><body>` +
		`<h1>` +
		`<span class="block truncate text-sm font-bold text-white">My Series</span>` +
		`<span class="block text-xs font-normal text-white/60">Chapter 5</span>` +
		`</h1>` +
		`<a class="group flex min-w-0 items-center" href="/series/uuid-series/">My Series</a>` +
		`<div id="chapters">` +
		`<div class="chapter-card group"><a href="/read/uuid-ch5/"><div><span class="text-sm truncate">Chapter 5</span></div></a></div>` +
		`<div class="chapter-card group"><a href="/read/uuid-ch4/"><div><span class="text-sm truncate">Chapter 4</span></div></a></div>` +
		`</div>` +
		`<div x-data="immersiveReader({ pages: [], baseLink: 'https://cdn.example.com/' })"></div>` +
		`</body></html>`

	seriesHTML := `<html><body>` +
		`<h1>My Series</h1>` +
		`<div id="chapters">` +
		`<div class="chapter-card group"><a href="/read/uuid-ch5/"><div><span class="text-sm truncate">Chapter 5</span></div></a></div>` +
		`<div class="chapter-card group"><a href="/read/uuid-ch4/"><div><span class="text-sm truncate">Chapter 4</span></div></a></div>` +
		`</div>` +
		`</body></html>`

	mux.HandleFunc("/read/uuid-ch5/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, chapterHTML)
	})
	mux.HandleFunc("/series/uuid-series/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, seriesHTML)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><p>not found</p></body></html>`)
	})

	m := NewPlainHTML(&Grabber{URL: srv.URL + "/read/uuid-ch5/", Settings: &Settings{}})
	ok, err := m.Test()
	if err != nil {
		t.Fatalf("Test() error = %v", err)
	}
	if !ok {
		t.Fatal("Test() = false, want true")
	}

	wantURL := srv.URL + "/series/uuid-series/"
	if m.URL != wantURL {
		t.Errorf("m.URL = %q, want %q", m.URL, wantURL)
	}

	title, err := m.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error = %v", err)
	}
	if title != "My Series" {
		t.Errorf("FetchTitle() = %q, want %q", title, "My Series")
	}
}

// TestCandidateFetch503NotRetried verifies that testCandidateSeriesURL
// (used by both resolveSeriesURL and the FollowSeriesLink path in Test)
// hits a 503-returning server only once. Without DisableRetry: true the
// retry loop would issue up to 4 requests before giving up, and identifying
// an unknown site would burn seconds per candidate.
func TestCandidateFetch503NotRetried(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	m := NewPlainHTML(&Grabber{URL: srv.URL + "/chapter-1/", Settings: &Settings{}})
	m.testCandidateSeriesURL(srv.URL + "/series/test/")

	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Errorf("server saw %d requests, want 1 (DisableRetry must be set on identification probes)", n)
	}
}

// zonatmoSelector returns zonatmo.org's entry from plainHTMLSelectors, so the
// test reads the shipped selectors rather than a copy of them
func zonatmoSelector(t *testing.T) SiteSelector {
	t.Helper()
	for _, s := range plainHTMLSelectors {
		if s.Rows == "li.upload-link" {
			return s
		}
	}
	t.Fatal("no zonatmo.org selector in plainHTMLSelectors")
	return SiteSelector{}
}

// TestFetchChaptersZonatmoUploads covers a row listing several uploads: each is its
// own release, with its sub-row's group (never a sibling's) and ID.
func TestFetchChaptersZonatmoUploads(t *testing.T) {
	html := `<html><body>
		<h1 class="element-title">Gachiakuta</h1>
		<ul>
			<li class="list-group-item upload-link" data-chapter-number="149">
				<h4><a class="btn chapter-link"><span class="chapter-number">Capítulo 149</span></a></h4>
				<div class="chapter-detail"><div class="d-flex flex-column">
					<div class="d-flex align-items-center flex-wrap">
						<a href="https://zonatmo.org/view_uploads/732990" class="btn btn-sm btn-primary">Leer online</a>
						<div class="badge"><span class="subido-por-label">Subido por:</span><a href="https://zonatmo.org/groups/7/equipo-uno" class="text-dark">Equipo Uno</a></div>
					</div>
				</div></div>
			</li>
			<li class="list-group-item upload-link" data-chapter-number="148">
				<h4><a class="btn chapter-link"><span class="chapter-number">Capítulo 148</span></a></h4>
				<div class="chapter-detail"><div class="d-flex flex-column">
					<div class="d-flex align-items-center flex-wrap">
						<a href="https://zonatmo.org/view_uploads/732986" class="btn btn-sm btn-primary">Leer online</a>
					</div>
					<div class="d-flex align-items-center flex-wrap">
						<a href="https://zonatmo.org/view_uploads/953633" class="btn btn-sm btn-primary">Leer online</a>
						<div class="badge"><span class="subido-por-label">Subido por:</span><a href="https://zonatmo.org/groups/12/tmo-bot" class="text-dark">TMO Bot</a></div>
					</div>
				</div></div>
			</li>
			<li class="list-group-item upload-link" data-chapter-number="147">
				<h4><a class="btn chapter-link"><span class="chapter-number">Capítulo 147</span></a></h4>
				<div class="chapter-detail"><div class="d-flex flex-column">
					<div class="d-flex align-items-center flex-wrap">
						<a href="https://zonatmo.org/view_uploads/732970" class="btn btn-sm btn-primary">Leer online</a>
					</div>
				</div></div>
			</li>
		</ul></body></html>`

	m := PlainHTML{doc: docFromHTML(t, html), site: zonatmoSelector(t)}
	m.rows = m.doc.Find(m.site.Rows)

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}

	want := []struct {
		number float64
		url    string
		id     string
		group  string
	}{
		{149, "https://zonatmo.org/view_uploads/732990", "732990", "Equipo Uno"},
		{148, "https://zonatmo.org/view_uploads/732986", "732986", ""},
		{148, "https://zonatmo.org/view_uploads/953633", "953633", "TMO Bot"},
		{147, "https://zonatmo.org/view_uploads/732970", "732970", ""},
	}
	if len(chapters) != len(want) {
		t.Fatalf("expected %d chapters (one per upload), got %d", len(want), len(chapters))
	}
	var groups []string
	for i, c := range chapters {
		chap := c.(*PlainHTMLChapter)
		if chap.GetNumber() != want[i].number || chap.URL != want[i].url {
			t.Errorf("chapter %d = %v %q, want %v %q", i, chap.GetNumber(), chap.URL, want[i].number, want[i].url)
		}
		if chap.ID != want[i].id {
			t.Errorf("chapter %d ID = %q, want %q", i, chap.ID, want[i].id)
		}
		if chap.Group != want[i].group {
			t.Errorf("chapter %d group = %q, want %q", i, chap.Group, want[i].group)
		}
		groups = append(groups, chap.Group)
	}
	if wantGroups := []string{"Equipo Uno", "", "TMO Bot", ""}; !reflect.DeepEqual(groups, wantGroups) {
		t.Errorf("groups = %q, want %q", groups, wantGroups)
	}
}

// TestChapterFromDocKeepsListedRelease checks that the chapter a reader page
// builds carries the group and ID its listing row gave it.
func TestChapterFromDocKeepsListedRelease(t *testing.T) {
	listed := &PlainHTMLChapter{
		Chapter: Chapter{Number: 148, Title: "Capítulo 148", Group: "TMO Bot", ID: "953633"},
		URL:     "https://zonatmo.org/view_uploads/953633",
	}
	reader := `<html><body><img class="reader-image" src="https://img.example.com/1.jpg"></body></html>`
	m := PlainHTML{site: SiteSelector{Image: "img.reader-image"}}

	chapter := m.chapterFromDoc(listed, docFromHTML(t, reader))
	if chapter.Group != "TMO Bot" || chapter.ID != "953633" {
		t.Errorf("chapter group %q ID %q, want %q and %q", chapter.Group, chapter.ID, "TMO Bot", "953633")
	}
}

// TestReleaseIDDefaultsToURLPath covers the ID of a release whose site has no
// IDRe: its URL's path, with the host, query and fragment left out.
func TestReleaseIDDefaultsToURLPath(t *testing.T) {
	idRe := regexp.MustCompile(`/view_uploads/(\d+)`)
	cases := []struct {
		name string
		url  string
		re   *regexp.Regexp
		want string
	}{
		{"path with query", "https://example.com/manga/one/chapter-1/?lang=es", nil, "/manga/one/chapter-1/?lang=es"},
		{"other host", "https://mirror.example.net/manga/one/chapter-1/", nil, "/manga/one/chapter-1/"},
		{"query chapter parameter", "https://example.com/reader?chapter=1", nil, "/reader?chapter=1"},
		{"fragment dropped", "https://example.com/reader?chapter=1#top", nil, "/reader?chapter=1"},
		{"IDRe capture", "https://zonatmo.org/view_uploads/732986", idRe, "732986"},
		{"IDRe miss falls back to path", "https://zonatmo.org/other/1", idRe, "/other/1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := releaseID(c.url, c.re); got != c.want {
				t.Errorf("releaseID(%q) = %q, want %q", c.url, got, c.want)
			}
		})
	}
}

// TestFetchChaptersDefaultsIDToPath checks, through FetchChapters, that a
// chapter's ID is its URL's path even when ChapterQuery appends a query to the
// URL it fetches.
func TestFetchChaptersDefaultsIDToPath(t *testing.T) {
	html := `<ul id="chapterlist">
		<li><a href="https://example.com/manga/one/chapter-1/">Chapter 1</a></li>
	</ul>`
	m := PlainHTML{
		doc: docFromHTML(t, html),
		site: SiteSelector{
			Rows:         "#chapterlist li",
			Chapter:      "a",
			ChapterTitle: "a",
			Link:         "a",
			ChapterQuery: "style=list",
		},
	}
	m.rows = m.doc.Find(m.site.Rows)

	chapters, _ := m.FetchChapters()
	if len(chapters) != 1 {
		t.Fatalf("expected 1 chapter, got %d", len(chapters))
	}
	chap := chapters[0].(*PlainHTMLChapter)
	if chap.URL != "https://example.com/manga/one/chapter-1/?style=list" {
		t.Errorf("chapter URL = %q", chap.URL)
	}
	if chap.ID != "/manga/one/chapter-1/" {
		t.Errorf("chapter ID = %q, want the URL path", chap.ID)
	}
}

// TestRowUploadsFallsBackToRowLink checks that a row whose upload sub-rows carry
// no link still yields its own link, as a row with no sub-rows does.
func TestRowUploadsFallsBackToRowLink(t *testing.T) {
	html := `<ul id="chapterlist">
		<li class="upload-link"><a href="https://example.com/read/7">Chapter 7</a>
			<div class="uploads"><div class="upload"><span>no link here</span></div></div>
		</li>
	</ul>`
	m := PlainHTML{
		doc: docFromHTML(t, html),
		site: SiteSelector{
			Rows:        "#chapterlist li.upload-link",
			Chapter:     "a",
			Link:        "a",
			Uploads:     ".uploads > div.upload",
			UploadLink:  "a",
			UploadGroup: `a[href*="/groups/"]`,
		},
	}
	m.rows = m.doc.Find(m.site.Rows)

	chapters, _ := m.FetchChapters()
	if len(chapters) != 1 {
		t.Fatalf("expected the row's own link to give 1 chapter, got %d", len(chapters))
	}
	chap := chapters[0].(*PlainHTMLChapter)
	if chap.URL != "https://example.com/read/7" || chap.Number != 7 {
		t.Errorf("chapter = %v %q, want 7 %q", chap.Number, chap.URL, "https://example.com/read/7")
	}
}

// fetchLockedFlags lists the HTML's chapters with the shipped entry whose
// Rows selector is given, returning each chapter's Locked by number
func fetchLockedFlags(t *testing.T, html, rows string) map[float64]bool {
	t.Helper()
	var site *SiteSelector
	for i := range plainHTMLSelectors {
		if plainHTMLSelectors[i].Rows == rows {
			site = &plainHTMLSelectors[i]
		}
	}
	if site == nil {
		t.Fatalf("no entry with Rows %q", rows)
	}
	m := PlainHTML{Grabber: &Grabber{URL: "https://example.com/series/s"}, doc: docFromHTML(t, html), site: *site}
	m.rows = m.doc.Find(m.site.Rows)
	chapters, _ := m.FetchChapters()
	flags := map[float64]bool{}
	for _, c := range chapters {
		flags[c.GetNumber()] = LockedOf(c)
	}
	return flags
}

func TestPlainHTMLLockedRows(t *testing.T) {
	cases := []struct {
		name, rows, html string
	}{
		{"ritharscans", "#chapters div.chapter-card a", `<h1>S</h1><div id="chapters">
			<div class="chapter-card"><a href="/read/a"><span class="text-sm truncate">Chapter 24</span>
			<div class="chapter-lock-badge"><img alt="Coin"></div></a></div>
			<div class="chapter-card"><a href="/read/b"><span class="text-sm truncate">Chapter 23</span></a></div></div>`},
		{"meowing.org platform", "#chapters a", `<h1>S</h1><div id="chapters">
			<a href="/chapter/a/"><img src="https://api.iconify.design/material-symbols:lock.svg?color=white"><span class="text-sm truncate">Chapter 24</span></a>
			<a href="/chapter/b/"><img src="https://api.iconify.design/material-symbols:lock-open-right.svg"><span class="text-sm truncate">Chapter 23</span></a></div>`},
		{"themesia coin", "#chapterlist li:has(.chapternum):has(a[href])", `<h1 itemprop="name">S</h1><ul id="chapterlist">
			<li data-num="24"><div class="chbox"><a href="https://example.com/s-chapter-24/"><span class="chapternum">Chapter 24</span></a>
			<span class="d-flex text-gold"><svg viewBox="0 0 512 512"></svg>50</span></div></li>
			<li data-num="23"><div class="chbox"><a href="https://example.com/s-chapter-23/"><span class="chapternum">Chapter 23</span></a></div></li></ul>`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			flags := fetchLockedFlags(t, c.html, c.rows)
			if len(flags) != 2 || !flags[24] || flags[23] {
				t.Errorf("locked = %v, want 24 only", flags)
			}
		})
	}
}

// the island props are trimmed copies of the live series pages
func TestPlainHTMLLockedIsland(t *testing.T) {
	asura := `<h1>S</h1><astro-island props="{&quot;chapters&quot;:[1,[[0,{&quot;number&quot;:[0,31],&quot;slug&quot;:[0,&quot;chapter-31&quot;],&quot;is_premium&quot;:[0,true],&quot;early_access_until&quot;:[0,&quot;2026-10-16T01:43:36Z&quot;]}],[0,{&quot;number&quot;:[0,30],&quot;slug&quot;:[0,&quot;chapter-30&quot;],&quot;is_premium&quot;:[0,false],&quot;early_access_until&quot;:[0,&quot;2026-10-11T02:51:19Z&quot;]}]]]}"></astro-island>
		<a data-astro-prefetch href="/comics/s/chapter/31"><span class="font-medium">Chapter 31</span></a>
		<a data-astro-prefetch href="/comics/s/chapter/30"><span class="font-medium">Chapter 30</span></a>`
	sana := `<h1 itemprop="name">S</h1><astro-island props="{&quot;initialChap&quot;:[1,[[0,{&quot;number&quot;:[0,11],&quot;slug&quot;:[0,&quot;chapter-11&quot;],&quot;isLocked&quot;:[0,true],&quot;isShortLinkLocked&quot;:[0,false]}],[0,{&quot;number&quot;:[0,7],&quot;slug&quot;:[0,&quot;chapter-7&quot;],&quot;isLocked&quot;:[0,false],&quot;isShortLinkLocked&quot;:[0,false]}],[0,{&quot;number&quot;:[0,6],&quot;slug&quot;:[0,&quot;chapter-6&quot;],&quot;isLocked&quot;:[0,true],&quot;isShortLinkLocked&quot;:[0,true]}]]]}"></astro-island>
		<a data-astro-prefetch href="/series/s/chapter-11"><span class="font-medium">Chapter 11</span></a>
		<a data-astro-prefetch href="/series/s/chapter-7"><span class="font-medium">Chapter 7</span></a>
		<a data-astro-prefetch href="/series/s/chapter-6"><span class="font-medium">Chapter 6</span></a>`

	flags := fetchLockedFlags(t, asura, `a[data-astro-prefetch][href*="/chapter/"]`)
	if len(flags) != 2 || !flags[31] || flags[30] {
		t.Errorf("asura locked = %v, want 31 only", flags)
	}
	flags = fetchLockedFlags(t, sana, `a[data-astro-prefetch][href*="/chapter-"]`)
	if len(flags) != 3 || !flags[11] || flags[7] || flags[6] {
		t.Errorf("sana locked = %v, want 11 only", flags)
	}
}

func TestPlainHTMLLockedRe(t *testing.T) {
	const rows = `<h1>T</h1><article class="sr-only"><nav><ul>
		<li><a href="/manga/t/chapter-68">Till I send you to hell Chapter 68</a></li>
		<li><a href="/manga/t/chapter-67">Till I send you to hell Chapter 67</a></li>
	</ul></nav></article>`
	cases := []struct {
		name, html string
		locked     map[float64]bool
	}{
		{"payload", rows + `<script>self.__next_f.push([1,"{\"chapters\":[{\"chapter_number\":68,\"is_locked\":true},{\"chapter_number\":67,\"is_locked\":false}]}"])</script>`, map[float64]bool{68: true}},
		{"no payload", rows, map[float64]bool{}},
	}
	browser, ok := matchBrowserSelector("kencomics.com")
	if !ok {
		t.Fatal("kencomics.com has no browser selector")
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := PlainHTML{Grabber: &Grabber{URL: "https://kencomics.com/manga/t"}, doc: docFromHTML(t, tc.html), site: browser.SiteSelector}
			m.rows = m.doc.Find(m.site.Rows)
			chapters, _ := m.FetchChapters()
			if len(chapters) != 2 {
				t.Fatalf("got %d chapters, want 2", len(chapters))
			}
			for _, c := range chapters {
				if got := LockedOf(c); got != tc.locked[c.GetNumber()] {
					t.Errorf("chapter %v locked = %v, want %v", c.GetNumber(), got, tc.locked[c.GetNumber()])
				}
			}
		})
	}
}

// the selectors' regexps compile with MustCompile at run time, so a typo
// would panic on the first site that reaches it
func TestPlainHTMLSelectorRegexps(t *testing.T) {
	for _, s := range plainHTMLSelectors {
		for _, pattern := range []string{s.NumberRe, s.IDRe, s.ChapterTitleStrip, s.PageListIDRe} {
			if pattern == "" {
				continue
			}
			if _, err := regexp.Compile(pattern); err != nil {
				t.Errorf("selector %q: %v", s.Rows, err)
			}
		}
		checkLockedRe(t, s.Rows, s.LockedRe)
	}
	for _, s := range browserSelectors {
		checkLockedRe(t, s.Rows, s.LockedRe)
	}
}

// checkLockedRe fails when a LockedRe doesn't compile or has no capture group
// for the locked chapter's number, which FetchChapters reads as match[1]
func checkLockedRe(t *testing.T, rows, pattern string) {
	t.Helper()
	if pattern == "" {
		return
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		t.Errorf("selector %q LockedRe: %v", rows, err)
	} else if re.NumSubexp() < 1 {
		t.Errorf("selector %q LockedRe has no capture group", rows)
	}
}

func TestPlainHTMLLazySVGAndThemeImages(t *testing.T) {
	doc := docFromHTML(t, `<div class="reading-content">
<img src="/wp-content/themes/x/loading.svg" data-src="https://cdn.example/a.jpg">
<img src="/wp-content/themes/x/loading.svg" data-src="https://cdn.example/wp-content/themes/m/promo.webp">
<img src="https://cdn.example/b.jpg" data-src="https://cdn.example/other.jpg"></div>`)
	m := PlainHTML{site: SiteSelector{Image: ".reading-content img"}}
	ch := m.chapterFromDoc(&PlainHTMLChapter{}, doc)
	var got []string
	for _, p := range ch.Pages {
		got = append(got, p.URL)
	}
	want := []string{"https://cdn.example/a.jpg", "https://cdn.example/b.jpg"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pages = %v, want %v", got, want)
	}
}

// an SVG page with no data-* alternative is still a page (SVG pages are accepted)
func TestPlainHTMLSVGPageWithoutLazyAttr(t *testing.T) {
	doc := docFromHTML(t, `<div class="reading-content"><img src="/x.svg" alt="p1"></div>`)
	m := PlainHTML{Grabber: &Grabber{URL: "https://site.example/manga/x/1/"}, site: SiteSelector{Image: ".reading-content img"}}
	ch := m.chapterFromDoc(&PlainHTMLChapter{}, doc)
	if len(ch.Pages) != 1 || ch.Pages[0].URL != "https://site.example/x.svg" {
		t.Errorf("pages = %+v, want one page at https://site.example/x.svg", ch.Pages)
	}
}

// a placeholder with no real URL anywhere must not become a page, and a
// scheme-relative URL takes the page's scheme
func TestPlainHTMLPlaceholderAndSchemeRelative(t *testing.T) {
	doc := docFromHTML(t, `<div class="reading-content">
<img src="data:image/gif;base64,R0lGOD" alt="p1">
<img src="//cdn.example/a.jpg" alt="p2">
<img src="data:image/svg+xml;base64,PHN2Zy" data-src="data:image/gif;base64,R0lGOD" alt="p3"></div>`)
	m := PlainHTML{Grabber: &Grabber{URL: "https://site.example/manga/x/1/"}, site: SiteSelector{Image: ".reading-content img"}}
	ch := m.chapterFromDoc(&PlainHTMLChapter{}, doc)
	var got []string
	for _, p := range ch.Pages {
		got = append(got, p.URL)
	}
	want := []string{"https://cdn.example/a.jpg"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pages = %v, want %v", got, want)
	}
}

// the Next.js single-series template (csmmangafree and kin) renders its reader
// pages as plain <img>s whose alt names the page, next to the site's own logo
func TestPlainHTMLNextTemplateReader(t *testing.T) {
	var entry SiteSelector
	for _, s := range plainHTMLSelectors {
		if s.Rows == "#chapters a" {
			entry = s
			break
		}
	}
	if entry.Image == "" {
		t.Fatal("no #chapters a entry")
	}
	doc := docFromHTML(t, `<header><img src="https://site.example/logo.png" alt="Site"></header>
<img src="https://img.qubn.us/uploads/chainsaw-man/127/chainsaw-man-ch127-001.webp" alt="Chainsaw Man Chapter 127 - Page 1" loading="eager">
<img src="data:image/gif;base64,R0lGOD" alt="Chainsaw Man Chapter 127 - Page 2" loading="lazy">
<img src="https://img.qubn.us/uploads/chainsaw-man/127/chainsaw-man-ch127-002.webp" alt="Chainsaw Man Chapter 127 - Page 2" loading="lazy">`)
	m := PlainHTML{Grabber: &Grabber{URL: "https://site.example/en/chainsaw-man-en-chapter-127"}, site: entry}
	ch := m.chapterFromDoc(&PlainHTMLChapter{}, doc)
	var got []string
	for _, p := range ch.Pages {
		got = append(got, p.URL)
	}
	want := []string{
		"https://img.qubn.us/uploads/chainsaw-man/127/chainsaw-man-ch127-001.webp",
		"https://img.qubn.us/uploads/chainsaw-man/127/chainsaw-man-ch127-002.webp",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pages = %v, want %v", got, want)
	}
}

// TestFetchTitleFallback covers series pages whose Title selector finds
// nothing: the title then comes from og:title or <title>, minus the site's
// own name, else from the series URL. The HTML is trimmed from the real pages.
func TestFetchTitleFallback(t *testing.T) {
	cases := []struct {
		name  string
		url   string
		html  string
		title string
		want  string
	}{
		{
			// bloomscans: the madarascans entry's h1.entry-title isn't on the page
			name: "og:title with site suffix",
			html: `<html><head>
				<title>Matrimonio por venganza - BloomScans</title>
				<meta property="og:title" content="Matrimonio por venganza - BloomScans" />
				<meta property="og:site_name" content="BloomScans" />
				</head><body><h1 class="lrs-title" itemprop="name">Matrimonio por venganza</h1></body></html>`,
			title: "h1.entry-title",
			want:  "Matrimonio por venganza",
		},
		{
			// sxfmanga and gutsberserk: the h1 has no .post-title wrapper, and
			// the site name is the series title itself
			name: "og:title equal to site name",
			html: `<html><head>
				<title>Spy x Family Manga</title>
				<meta property="og:title" content="Spy x Family Manga" />
				<meta property="og:site_name" content="Spy x Family Manga" />
				</head><body><h1>
					Spy x Family Manga
				</h1></body></html>`,
			title: ".post-title h1",
			want:  "Spy x Family Manga",
		},
		{
			name: "<title> without og:title",
			html: `<html><head><title>Some Series – Example Site</title>
				<meta property="og:site_name" content="Example Site" /></head><body></body></html>`,
			title: "h1",
			want:  "Some Series",
		},
		{
			// only the site's own name is a suffix; a dash in a title is not
			name: "dash inside the title is kept",
			html: `<html><head>
				<meta property="og:title" content="Re:Zero - Starting Life" />
				<meta property="og:site_name" content="Example Site" /></head><body></body></html>`,
			title: "h1",
			want:  "Re:Zero - Starting Life",
		},
		{
			name: "Title selector wins over og:title",
			html: `<html><head><meta property="og:title" content="Other - Site" />
				<meta property="og:site_name" content="Site" /></head>
				<body><h1 class="entry-title">Real Title</h1></body></html>`,
			title: "h1.entry-title",
			want:  "Real Title",
		},
		{
			// a reader-less page with no title at all: the URL names the series
			name:  "nothing on the page: last URL segment",
			url:   "https://example.test/manga/regression-del-tanque/",
			html:  `<html><body><p>no title here</p></body></html>`,
			title: "h1",
			want:  "Regression Del Tanque",
		},
		{
			name:  "percent-encoded and underscored slug",
			url:   "https://example.test/manga/one%20piece_extra/",
			html:  `<html><body></body></html>`,
			title: "h1",
			want:  "One Piece Extra",
		},
		{
			// a bare home page has no path segment: the host's second-level label
			name:  "bare home page: host label",
			url:   "https://www.sxfmanga.net/",
			html:  `<html><body></body></html>`,
			title: "h1",
			want:  "sxfmanga",
		},
		{
			name:  "subdomain host label",
			url:   "https://w2.dandadanmanga.net/",
			html:  `<html><body></body></html>`,
			title: "h1",
			want:  "dandadanmanga",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := PlainHTML{
				doc:  docFromHTML(t, c.html),
				site: SiteSelector{Title: c.title},
			}
			if c.url != "" {
				m.Grabber = &Grabber{URL: c.url}
			}

			got, err := m.FetchTitle()
			if err != nil {
				t.Fatalf("FetchTitle() error = %v", err)
			}
			if got != c.want {
				t.Errorf("FetchTitle() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestFetchTitleNoURLIsAnError(t *testing.T) {
	// without a URL there is nothing to name the series from
	m := PlainHTML{doc: docFromHTML(t, `<html><body></body></html>`), site: SiteSelector{Title: "h1"}}
	if got, err := m.FetchTitle(); err == nil {
		t.Errorf("FetchTitle() = %q, nil; want an error", got)
	}
}

// TestFetchTitleSiteNameAndSlugs covers the separators around a site's name,
// slugs that end in a page extension, and slugs that are only a number.
func TestFetchTitleSiteNameAndSlugs(t *testing.T) {
	cases := []struct {
		name     string
		url      string
		ogTitle  string
		siteName string
		want     string
	}{
		{name: "suffix with dash", ogTitle: "Some Series - Example Site", siteName: "Example Site", want: "Some Series"},
		{name: "suffix with slash", ogTitle: "Some Series / Example Site", siteName: "Example Site", want: "Some Series"},
		{name: "suffix with colon", ogTitle: "Some Series : Example Site", siteName: "Example Site", want: "Some Series"},
		{name: "prefix form", ogTitle: "Example Site | Some Series", siteName: "Example Site", want: "Some Series"},
		{name: "hyphenated site name", ogTitle: "Some Series - Manga-Site", siteName: "Manga-Site", want: "Some Series"},
		// no whitespace before the dash: a word joined by a dash, not a suffix
		{name: "dash without spaces is kept", ogTitle: "Spy-Family", siteName: "Family", want: "Spy-Family"},
		{
			name: "slug with .html", url: "https://example.test/manga/regression-del-tanque.html",
			want: "Regression Del Tanque",
		},
		{
			name: "slug with .php", url: "https://example.test/series.php/one-piece.php",
			want: "One Piece",
		},
		{
			// a numeric slug names no series: the host does
			name: "all-digits slug falls back to the host", url: "https://www.sxfmanga.net/12345/",
			want: "sxfmanga",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			html := `<html><head><meta property="og:title" content="` + c.ogTitle + `" />` +
				`<meta property="og:site_name" content="` + c.siteName + `" /></head><body></body></html>`
			m := PlainHTML{doc: docFromHTML(t, html), site: SiteSelector{Title: "h1"}}
			if c.url != "" {
				m.Grabber = &Grabber{URL: c.url}
			}

			got, err := m.FetchTitle()
			if err != nil {
				t.Fatalf("FetchTitle() error = %v", err)
			}
			if got != c.want {
				t.Errorf("FetchTitle() = %q, want %q", got, c.want)
			}
		})
	}
}

// TestPageTitleIgnoresURL keeps the URL's name out of pageTitle, which
// FetchChapters strips chapter titles with: a slug or host label would cut
// words that belong to a chapter's own title.
func TestPageTitleIgnoresURL(t *testing.T) {
	m := PlainHTML{
		doc:     docFromHTML(t, `<html><body><p>no title</p></body></html>`),
		site:    SiteSelector{Title: "h1"},
		Grabber: &Grabber{URL: "https://www.sxfmanga.net/manga/regression-del-tanque/"},
	}
	if got := m.pageTitle(); got != "" {
		t.Errorf("pageTitle() = %q, want \"\"", got)
	}
	if got, _ := m.FetchTitle(); got != "Regression Del Tanque" {
		t.Errorf("FetchTitle() = %q, want %q", got, "Regression Del Tanque")
	}
}

func TestAdultGateAction(t *testing.T) {
	base := "https://lector.lolivault.net/series/a_mi_joven_esposa_y_yo/"
	gate := `<form action="/series/a_mi_joven_esposa_y_yo/" method="post"><div style="display:none">
<input type="hidden" name="adult" value="true" /></div><input type="submit" value="Continue" /></form>`
	cases := []struct {
		name   string
		html   string
		want   string
		wantOK bool
	}{
		{"gate form posts to its action", gate, base, true},
		{"no form, no gate", `<div class="list"><a href="/x">x</a></div>`, "", false},
		{"form without the adult field", `<form action="/search/"><input name="search"></form>`, "", false},
		{"gate posting to another host", `<form action="https://elsewhere.example/series/a_mi_joven_esposa_y_yo/" method="post"><input type="hidden" name="adult" value="true" /></form>`, "", false},
		{"adult field that isn't hidden", `<form action="/series/a_mi_joven_esposa_y_yo/"><input type="text" name="adult" value="true" /></form>`, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(c.html))
			if err != nil {
				t.Fatal(err)
			}
			got, ok := adultGateAction(doc, base)
			if ok != c.wantOK || got != c.want {
				t.Errorf("adultGateAction() = %q, %v; want %q, %v", got, ok, c.want, c.wantOK)
			}
		})
	}
}

// TestPlainHTMLAdultGate checks that Test() confirms a mature-content gate with
// a POST, and only when the gate's action stays on the page's host.
func TestPlainHTMLAdultGate(t *testing.T) {
	const series = `<div class="list"><div class="element"><div class="title"><a href="/read/a_mi/es/0/9/">Capítulo 9</a></div></div></div>`
	cases := []struct {
		name      string
		action    string
		wantPosts int32
		wantMatch bool
	}{
		{"confirmed on the same host", "/series/a_mi/", 1, true},
		{"not confirmed on another host", "https://elsewhere.example/series/a_mi/", 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var posts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost && r.PostFormValue("adult") == "true" {
					posts.Add(1)
					fmt.Fprintf(w, "<html><body>%s</body></html>", series)
					return
				}
				fmt.Fprintf(w, `<html><body><form action=%q method="post"><input type="hidden" name="adult" value="true" /></form></body></html>`, c.action)
			}))
			defer srv.Close()

			m := NewPlainHTML(&Grabber{URL: srv.URL + "/series/a_mi/"})
			ok, err := m.Test()
			if err != nil {
				t.Fatalf("Test() error = %v", err)
			}
			if ok != c.wantMatch {
				t.Errorf("Test() = %v, want %v", ok, c.wantMatch)
			}
			if got := posts.Load(); got != c.wantPosts {
				t.Errorf("POSTs = %d, want %d", got, c.wantPosts)
			}
		})
	}
}

// hentaimanga.me's reader: the pages are plain <img>s with relative src in
// .reader-pages, after a logo outside it.
func TestPlainHTMLHentaimangaReader(t *testing.T) {
	var entry SiteSelector
	for _, s := range plainHTMLSelectors {
		if s.Rows == "li[data-chapter-item]" {
			entry = s
			break
		}
	}
	if entry.Image == "" {
		t.Fatal("no li[data-chapter-item] entry")
	}
	doc := docFromHTML(t, `<a href="/"><img src="/assets/images/logo.png" alt="Site"></a>
<div class="reader-pages"><img src="/assets/images/chapters/x/chapter-1/0001.jpg" alt="x page 1"><img src="/assets/images/chapters/x/chapter-1/0002.jpg" alt="x page 2"></div>`)
	m := PlainHTML{Grabber: &Grabber{URL: "https://hentaimanga.me/manga/x/chapter-1/"}, site: entry}
	ch := m.chapterFromDoc(&PlainHTMLChapter{}, doc)
	var got []string
	for _, p := range ch.Pages {
		got = append(got, p.URL)
	}
	want := []string{
		"https://hentaimanga.me/assets/images/chapters/x/chapter-1/0001.jpg",
		"https://hentaimanga.me/assets/images/chapters/x/chapter-1/0002.jpg",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pages = %v, want %v", got, want)
	}
}

// hentaimanga.me's entry must win over the rawkuma one on a page whose rows
// match both, since its Image is the only one that finds these pages.
func TestPlainHTMLHentaimangaWinsSharedRows(t *testing.T) {
	const seriesPath = "/manga/x/"
	mux := http.NewServeMux()
	mux.HandleFunc(seriesPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><body><h1>X</h1><div id="chapter-list">
<li data-chapter-item data-chapter-number="2"><a href="/manga/x/chapter-2/"><span>Chapter 2</span></a></li>
<li data-chapter-item data-chapter-number="1"><a href="/manga/x/chapter-1/"><span>Chapter 1</span></a></li>
</div></body></html>`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	m := NewPlainHTML(&Grabber{URL: srv.URL + seriesPath, Settings: &Settings{}})
	if ok, err := m.Test(); err != nil || !ok {
		t.Fatalf("Test() = %v, %v; want the series to match", ok, err)
	}
	if m.site.Rows != "li[data-chapter-item]" {
		t.Errorf("Test() matched with selector %q, want li[data-chapter-item]", m.site.Rows)
	}
}

// volumesFixture returns a PlainHTML over testdata/volumes/name, with the
// selector whose Rows is rows
func volumesFixture(t *testing.T, name, rows string) PlainHTML {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "volumes", name))
	if err != nil {
		t.Fatal(err)
	}
	doc := docFromHTML(t, string(data))
	for _, site := range plainHTMLSelectors {
		if site.Rows == rows {
			return PlainHTML{
				Grabber: &Grabber{URL: "https://example.test/manga/x"},
				doc:     doc,
				rows:    doc.Find(rows),
				site:    site,
			}
		}
	}
	t.Fatalf("no PlainHTML selector with rows %q", rows)
	return PlainHTML{}
}

// TestFetchChaptersVolumesFromHeaders reads the volume each row sits under
// from the headers of the live sites (trimmed copies in testdata/volumes):
// utsukushii-bg's "Том 33" <li>, mangaworld.me's volume-row, dynasty-scans' <dt>,
// read-nifteam's button, noranofansub's "Volúmen 01" and silentquill's section.
func TestFetchChaptersVolumesFromHeaders(t *testing.T) {
	cases := []struct {
		file, rows string
		want       map[float64]int
	}{
		{"utsukushii_series.html", "h5.chapter-title-rtl", map[float64]int{275: 33, 274: 32, 273: 32}},
		{"mangaworld_series.html", "li.ch-row a.ch", map[float64]int{836: 77, 835: 77, 834: 76, 824: 76}},
		{"dynasty_series.html", "dl.chapter-list dd a.name", map[float64]int{1: 1, 24: 1, 25: 2}},
		{"nifteam_series.html", ".list .element", map[float64]int{1198: 118, 1197: 118, 1196: 117}},
		{"noranofansub_series.html", ".list .element", map[float64]int{41: 1, 40: 1}},
		{"silentquill_series.html", `a.grid[href*="-chapter-"]:not([href^="/series/"])`, map[float64]int{59: 13, 55: 13, 54: 12, 50: 12}},
	}
	for _, c := range cases {
		m := volumesFixture(t, c.file, c.rows)
		chapters, errs := m.FetchChapters()
		if len(errs) > 0 {
			t.Fatalf("%s: unexpected errors: %v", c.file, errs)
		}
		got := map[float64]int{}
		for _, ch := range chapters {
			got[ch.GetNumber()] = VolumeOf(ch)
		}
		for number, volume := range c.want {
			if got[number] != volume {
				t.Errorf("%s: chapter %v volume = %d, want %d", c.file, number, got[number], volume)
			}
		}
	}
}

// TestRowVolumeNeedsWholeVolumeAndHeader checks the nearest header before a row
// counts, whether it sits beside the row or beside an ancestor of it, and that
// rows under no header, or under a fractional one, keep volume 0
func TestRowVolumeNeedsWholeVolumeAndHeader(t *testing.T) {
	before := docFromHTML(t, `<dl>
		<dd><a class="name">Chapter 0</a></dd>
		<dt>Volume 1</dt>
		<dd><a class="name">Chapter 1</a></dd>
		<dt>Volume 2.5</dt>
		<dd><a class="name">Chapter 2</a></dd>
	</dl>`)
	ancestor := docFromHTML(t, `<div class="vn">Volume 3</div>
		<div class="vol"><div class="c"><a class="chap">Chapter 7</a></div></div>
		<div class="c"><a class="chap">Chapter 8</a></div>`)
	cases := []struct {
		doc  *goquery.Document
		rows string
		site SiteSelector
		want map[float64]int
	}{
		{before, "dd a.name", SiteSelector{VolumeHeader: "dt", VolumeScope: "dd"},
			map[float64]int{0: 0, 1: 1, 2: 0}},
		{ancestor, "a.chap", SiteSelector{VolumeHeader: ".vn", VolumeScope: ".vol"},
			map[float64]int{7: 3, 8: 0}},
	}
	for _, c := range cases {
		m := PlainHTML{Grabber: &Grabber{URL: "https://example.test/x"}, doc: c.doc, site: c.site}
		c.doc.Find(c.rows).Each(func(_ int, s *goquery.Selection) {
			number, ok := parseChapterNumber(s.Text())
			if !ok {
				return
			}
			if got, want := m.headerRowVolume(s), c.want[number]; got != want {
				t.Errorf("chapter %v volume = %d, want %d", number, got, want)
			}
		})
	}
}

// TestChapterFromDocKeepsListedVolume checks a fetched chapter carries the
// volume, title and label its listed row gave it (see AGENTS.md, name drift)
func TestChapterFromDocKeepsListedVolume(t *testing.T) {
	m := volumesFixture(t, "utsukushii_series.html", "h5.chapter-title-rtl")
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	listed := chapters[0]
	fetched := m.chapterFromDoc(listed, docFromHTML(t, "<html></html>"))
	if fetched.Volume != VolumeOf(listed) || fetched.Volume != 33 {
		t.Errorf("fetched volume = %d, listed %d, want 33", fetched.Volume, VolumeOf(listed))
	}
	if fetched.Title != listed.GetTitle() || fetched.Label != labelOf(listed) {
		t.Errorf("fetched title/label = %q/%v, listed %q/%v", fetched.Title, fetched.Label, listed.GetTitle(), labelOf(listed))
	}
}

func TestPlainHTMLKeepUnnumbered(t *testing.T) {
	doc := docFromHTML(t, `<h1>S</h1><ul>
		<li><a href="https://example.com/comic/s/2">Chapter 2</a></li>
		<li><a href="https://example.com/comic/s/Special">Special</a></li></ul>`)
	site := SiteSelector{Title: "h1", Rows: "li", Chapter: "a", ChapterTitle: "a"}
	newPlainHTML := func(site SiteSelector) PlainHTML {
		return PlainHTML{Grabber: &Grabber{URL: "https://example.com/comic/s"}, doc: doc, rows: doc.Find("li"), site: site}
	}

	m := newPlainHTML(site)
	chapters, errs := m.FetchChapters()
	if len(errs) != 0 || len(chapters) != 1 {
		t.Fatalf("without the flag: chapters = %d, errs = %v", len(chapters), errs)
	}

	site.KeepUnnumbered = true
	m = newPlainHTML(site)
	chapters, errs = m.FetchChapters()
	if len(errs) != 0 || len(chapters) != 2 {
		t.Fatalf("with the flag: chapters = %d, errs = %v", len(chapters), errs)
	}
	special := chapters[1]
	if special.GetNumber() != 0 || !Unnumbered(special) || special.GetTitle() != "Special" || VolumeOf(special) != 0 {
		t.Errorf("special = number %v, unnumbered %v, title %q, volume %d", special.GetNumber(), Unnumbered(special), special.GetTitle(), VolumeOf(special))
	}
}

func TestChapterFromImagesNoReferer(t *testing.T) {
	listed := &PlainHTMLChapter{Chapter: Chapter{Number: 1, Label: Label{Style: LabelNumbered}}, URL: "https://example.com/comic/s/1"}
	images := []string{"https://cdn.example.com/1/01.jpg", "https://cdn.example.com/1/02.jpg"}

	for _, noReferer := range []bool{true, false} {
		m := PlainHTML{Grabber: &Grabber{URL: "https://example.com/comic/s"}, site: SiteSelector{NoReferer: noReferer}}
		chapter := m.chapterFromImages(listed, images)
		if len(chapter.Pages) != len(images) {
			t.Fatalf("NoReferer %v: pages = %d, want %d", noReferer, len(chapter.Pages), len(images))
		}
		for i, p := range chapter.Pages {
			if p.NoReferer != noReferer {
				t.Errorf("NoReferer %v: page %d NoReferer = %v", noReferer, i, p.NoReferer)
			}
		}
	}
}

// TestPageTitleZonatmo reads the series title from both zonatmo.org markups: the
// older h1.element-title and the redesign's h1.zt-hd__title, never the <title> fallback.
func TestPageTitleZonatmo(t *testing.T) {
	for name, h1 := range map[string]string{
		"element-title": `<h1 class="element-title">One Piece</h1>`,
		"zt-hd__title":  `<h1 class="zt-hd__title">One Piece</h1>`,
	} {
		html := `<html><head><title>Ver One Piece Online Gratis | ZonaTMO</title></head><body>` + h1 + `</body></html>`
		m := PlainHTML{doc: docFromHTML(t, html), site: zonatmoSelector(t)}
		if got := m.pageTitle(); got != "One Piece" {
			t.Errorf("%s: pageTitle() = %q, want %q", name, got, "One Piece")
		}
	}
}

func TestCanonicalOrigin(t *testing.T) {
	const listed = "https://sushiscan.net/berserk-chapitre-383/"
	cases := []struct{ page, row, want string }{
		{"http://www.sushiscan.net/catalogue/x/", listed, "https://sushiscan.net/catalogue/x/"},
		{"https://www.sushiscan.net/catalogue/x/", listed, "https://sushiscan.net/catalogue/x/"},
		{"http://sushiscan.net/catalogue/x/?a=1", listed, "https://sushiscan.net/catalogue/x/?a=1"},
		{"https://example.com/catalogue/x/", listed, "https://example.com/catalogue/x/"},
		{"https://sushiscan.net/catalogue/x/", "http://www.sushiscan.net/a/", "https://sushiscan.net/catalogue/x/"},
		{"https://sushiscan.net/catalogue/x/", "/berserk-chapitre-383/", "https://sushiscan.net/catalogue/x/"},
		{"https://sushiscan.net/catalogue/x/", "", "https://sushiscan.net/catalogue/x/"},
		{"0", "https:", "0"},
	}
	for _, c := range cases {
		if got := canonicalOrigin(c.page, c.row); got != c.want {
			t.Errorf("canonicalOrigin(%q, %q) = %q, want %q", c.page, c.row, got, c.want)
		}
	}
}

// TestFetchChaptersLeerNumbers covers leer.lectovela.com, whose rows name the
// number in their subtitle, not their title: an extra with no number stays unnumbered.
func TestFetchChaptersLeerNumbers(t *testing.T) {
	var site SiteSelector
	for _, s := range plainHTMLSelectors {
		if strings.Contains(s.Rows, "lm4-chapter-link") {
			site = s
			break
		}
	}
	if site.Rows == "" {
		t.Fatal("no leer.lectovela.com selector in plainHTMLSelectors")
	}
	html := `<html><body><h1 class="entry-title">Condicion Matrimonial</h1><div class="eplister"><ul>
		<li><a href="https://leer.lectovela.com/condicion-matrimoni4l-capitulo-95/" class="lm4-chapter-link">
			<div class="lm4-chapter-name">Fin de la historia principal</div><div class="lm4-chapter-subtitle">Capítulo 95</div></a></li>
		<li><a href="https://leer.lectovela.com/condicion-matrimoni4l-extra/" class="lm4-chapter-link">
			<div class="lm4-chapter-name">Extra</div></a></li>
	</ul></div></body></html>`

	m := PlainHTML{doc: docFromHTML(t, html), site: site}
	m.rows = m.doc.Find(m.site.Rows)
	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(chapters) != 2 {
		t.Fatalf("got %d chapters, want 2", len(chapters))
	}
	if n := chapters[0].GetNumber(); n != 95 {
		t.Errorf("numbered chapter = %v, want 95", n)
	}
	if got := chapters[0].GetTitle(); got != "Fin de la historia principal" {
		t.Errorf("numbered chapter title = %q", got)
	}
	if got := chapters[1].(*PlainHTMLChapter).Label.Style; got != LabelUnnumbered {
		t.Errorf("extra label style = %v, want LabelUnnumbered", got)
	}
}
