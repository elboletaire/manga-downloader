// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	mhttp "github.com/elboletaire/manga-downloader/http"
)

func TestBatcaveTest(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://batcave.biz/33758-batman-2025.html", true},
		{"https://www.batcave.biz/reader/33758/242956", true},
		{"http://batcave.biz", true},
		{"batcave.biz/33758-batman-2025.html", true},
		{"https://batcave.biz.example.com/33758-batman-2025.html", false},
		{"https://notbatcave.biz/33758-batman-2025.html", false},
		{"https://example.com/batcave.biz/33758-batman-2025.html", false},
	}
	for _, tt := range tests {
		got, err := NewBatcave(&Grabber{URL: tt.url, Settings: &Settings{}}).Test()
		if err != nil || got != tt.want {
			t.Errorf("Test(%q) = %v, %v; want %v", tt.url, got, err, tt.want)
		}
	}
}

// a reader link resolves to its series page; series links are left alone
func TestBatcaveResolveSeriesURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"https://batcave.biz/33758-batman-2025.html", "https://batcave.biz/33758-batman-2025.html"},
		{"https://batcave.biz/reader/33758/242956", "https://batcave.biz/33758-series.html"},
		{"https://www.batcave.biz/reader/33758/242956?page=2#top", "https://batcave.biz/33758-series.html"},
		{"http://batcave.biz/33758-batman-2025.html", "https://batcave.biz/33758-batman-2025.html"},
		{"https://www.batcave.biz/33758-batman-2025.html?x=1", "https://batcave.biz/33758-batman-2025.html"},
		{"http://www.batcave.biz/reader/33758/242956", "https://batcave.biz/33758-series.html"},
		{"batcave.biz/33758-batman-2025.html", "https://batcave.biz/33758-batman-2025.html"},
	}
	for _, tt := range tests {
		b := NewBatcave(&Grabber{URL: tt.in, Settings: &Settings{}})
		b.resolveSeriesURL()
		if b.URL != tt.want {
			t.Errorf("resolveSeriesURL(%q) = %q, want %q", tt.in, b.URL, tt.want)
		}
	}
}

func TestBatcavePoW(t *testing.T) {
	nonce, hash := batcavePoW("some-token")
	if nonce < batcaveMinNonce {
		t.Errorf("nonce = %d, want at least %d", nonce, batcaveMinNonce)
	}
	if !strings.HasPrefix(hash, "00") {
		t.Errorf("hash %s doesn't start with 00", hash)
	}
	sum := sha256.Sum256([]byte("some-token:" + strconv.Itoa(nonce)))
	if got := hex.EncodeToString(sum[:]); got != hash {
		t.Errorf("hash = %s, want sha256 of token:nonce %s", hash, got)
	}
	// the first valid nonce from the floor on, so none before it is valid
	for n := batcaveMinNonce; n < nonce; n++ {
		sum := sha256.Sum256([]byte("some-token:" + strconv.Itoa(n)))
		if strings.HasPrefix(hex.EncodeToString(sum[:]), "00") {
			t.Fatalf("nonce %d is valid, but %d was returned", n, nonce)
		}
	}
	if n2, h2 := batcavePoW("some-token"); n2 != nonce || h2 != hash {
		t.Errorf("batcavePoW is not deterministic: (%d, %s) then (%d, %s)", nonce, hash, n2, h2)
	}
}

// batcaveFake emulates the site behind its guard: pages answer only with the
// trust cookie the handshake sets, and /_v refuses a proof with fewer than 40
// iterations, as the real guard does. turnstile makes it ask for a Turnstile check
type batcaveFake struct {
	posts     int
	turnstile bool
	series    []byte
	reader    []byte
}

const batcaveFakeToken = "fake-guard-token"

func (f *batcaveFake) ServeHTTP(w nethttp.ResponseWriter, r *nethttp.Request) {
	trusted := false
	if c, err := r.Cookie("__guard_trust"); err == nil && c.Value != "" {
		trusted = true
	}

	switch {
	case r.Method == "POST" && r.URL.Path == "/_v":
		f.posts++
		r.ParseForm()
		nonce, err := strconv.Atoi(r.PostForm.Get("pow_nonce"))
		sum := sha256.Sum256([]byte(batcaveFakeToken + ":" + r.PostForm.Get("pow_nonce")))
		if err != nil || nonce+1 < 40 || r.PostForm.Get("token") != batcaveFakeToken ||
			r.PostForm.Get("pow_hash") != hex.EncodeToString(sum[:]) || r.PostForm.Get("iterations") != strconv.Itoa(nonce+1) {
			w.WriteHeader(nethttp.StatusNotFound)
			return
		}
		if f.turnstile {
			w.Write([]byte("TS 0x4AAAAAAAExample"))
			return
		}
		nethttp.SetCookie(w, &nethttp.Cookie{Name: "__guard_trust", Value: "1", Path: "/"})
		w.Write([]byte("OK 1"))
	case r.URL.Path == "/_c":
		w.WriteHeader(nethttp.StatusNotFound)
	case !trusted:
		nethttp.SetCookie(w, &nethttp.Cookie{Name: "g3d8a14111bda", Value: batcaveFakeToken, Path: "/"})
		nethttp.Redirect(w, r, "/_c?t="+url.QueryEscape(batcaveFakeToken)+"&u="+url.QueryEscape(r.URL.String()), nethttp.StatusFound)
	case r.URL.Path == "/":
	case r.URL.Path == "/33758-batman-2025.html":
		w.Write(f.series)
	case r.URL.Path == "/reader/33758/242956":
		w.Write(f.reader)
	default:
		w.WriteHeader(nethttp.StatusNotFound)
	}
}

// batcaveFixture reads a trimmed page from testdata/batcave
func batcaveFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/batcave/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

type batcaveRoundTripper struct{ h nethttp.Handler }

func (rt batcaveRoundTripper) RoundTrip(req *nethttp.Request) (*nethttp.Response, error) {
	rec := httptest.NewRecorder()
	rt.h.ServeHTTP(rec, req)
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// batcaveSession points the HTTP session at a fresh fake site, with no trust
func batcaveSession(t *testing.T) *batcaveFake {
	t.Helper()
	fake := &batcaveFake{
		series: batcaveFixture(t, "series.html"),
		reader: batcaveFixture(t, "reader.html"),
	}
	mhttp.SetRoundTripper(batcaveRoundTripper{fake})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	origin := batcaveOrigin
	batcaveOrigin = "https://batcave.test"
	t.Cleanup(func() { batcaveOrigin = origin })

	batcaveMu.Lock()
	delete(batcaveDone, "https://batcave.test")
	batcaveMu.Unlock()
	mhttp.SetCookie("batcave.test", "__guard_trust", "")

	return fake
}

func TestBatcaveHandshake(t *testing.T) {
	fake := batcaveSession(t)

	// a guard that asks for a Turnstile check is reported, not taken as trusted
	fake.turnstile = true
	b0 := NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
	if _, err := b0.FetchTitle(); err == nil || !strings.Contains(err.Error(), "Turnstile") {
		t.Fatalf("FetchTitle() under a Turnstile guard: err = %v, want a Turnstile error", err)
	}
	fake.turnstile = false
	fake.posts = 0

	b := NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
	title, err := b.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error = %v", err)
	}
	if title != "Batman (2025-)" {
		t.Errorf("FetchTitle() = %q", title)
	}
	if fake.posts != 1 {
		t.Fatalf("handshake posts = %d, want 1", fake.posts)
	}

	// the trust lasts for the TTL, so the listing and the reader reuse it
	chapters, errs := b.FetchChapters()
	if len(errs) > 0 || len(chapters) != 5 {
		t.Fatalf("FetchChapters() = %d chapters, errs %v", len(chapters), errs)
	}
	if _, err := NewBatcave(&Grabber{URL: "https://batcave.test/reader/33758/242956", Settings: &Settings{}}).FetchChapter(chapters[len(chapters)-1]); err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}
	if fake.posts != 1 {
		t.Errorf("handshake posts = %d after a trusted session, want 1", fake.posts)
	}

	// a guard that stops trusting the session is answered with a new handshake
	mhttp.SetCookie("batcave.test", "__guard_trust", "")
	b = NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
	if _, errs := b.FetchChapters(); len(errs) > 0 {
		t.Fatalf("FetchChapters() after the trust lapsed: errs %v", errs)
	}
	if fake.posts != 2 {
		t.Errorf("handshake posts = %d after the trust lapsed, want 2", fake.posts)
	}
}

func TestBatcaveSeriesChapters(t *testing.T) {
	batcaveSession(t)

	b := NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
	chapters, errs := b.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}

	// the broken chapter is skipped; numbers come from the title or the position
	// when the title has none; title_en is never used
	want := []struct {
		id     string
		number float64
		title  string
		label  string
		style  LabelStyle
	}{
		{"278304", 15.01, "#Annual 2026", "#Annual 2026", LabelUnnumbered},
		{"277946", 15, "", "Chapter 15", LabelNumbered},
		{"260001", 1.02, "Annual 4", "Annual 4", LabelUnnumbered},
		{"250002", 1.01, "#27 Special Edition", "#27 Special Edition", LabelUnnumbered},
		{"242956", 1, "", "Chapter 1", LabelNumbered},
	}
	if len(chapters) != len(want) {
		t.Fatalf("got %d chapters, want %d", len(chapters), len(want))
	}
	for i, w := range want {
		c := chapters[i].(*BatcaveChapter)
		if c.ID != w.id || !sameNumber(c.GetNumber(), w.number) || c.GetTitle() != w.title || c.GetLanguage() != "en" || c.Label.Style != w.style {
			t.Errorf("chapter %d = (%s, %v, %q, %s, %v), want (%s, %v, %q, en, %v)", i, c.ID, c.GetNumber(), c.GetTitle(), c.GetLanguage(), c.Label.Style, w.id, w.number, w.title, w.style)
		}
		if c.NewsID != 33758 {
			t.Errorf("chapter %s NewsID = %d, want 33758", c.ID, c.NewsID)
		}
		if label := ChapterLabel(c); label != w.label {
			t.Errorf("chapter %s label = %q, want %q", c.ID, label, w.label)
		}
	}
}

func TestBatcaveIssue(t *testing.T) {
	tests := []struct {
		title string
		want  float64
		ok    bool
	}{
		{"Batman (2025-) #15", 15, true},
		{"Batman (2025-) #27.5", 27.5, true},
		{"Some Series Issue 9", 9, true},
		{"Batman (2025-) #27 Special Edition", 0, false},
		{"Batman (2025-) #Annual 2026", 0, false},
		{"Batman (2025-) _TPB 10", 0, false},
		{"Batman (2025-) Annual 4", 0, false},
		{"Batman (2025-) #15 (Part 1)", 0, false},
	}
	for _, tt := range tests {
		got, ok := batcaveIssue(tt.title)
		if got != tt.want || ok != tt.ok {
			t.Errorf("batcaveIssue(%q) = %v, %v; want %v, %v", tt.title, got, ok, tt.want, tt.ok)
		}
	}
}

// unnumbered chapters follow the last issue before them, a hundredth per step, and
// broken ones take no part; the numbers stay unique
func TestBatcaveNumbers(t *testing.T) {
	chapters := []batcaveSeriesChapter{
		{ID: 6, Posi: 6, Title: "Batman (2025-) #Annual 2026"},
		{ID: 5, Posi: 5, Title: "Batman (2025-) #15"},
		{ID: 4, Posi: 4, Title: "Batman (2025-) Annual 4"},
		{ID: 3, Posi: 3, Title: "Batman (2025-) #27 Special Edition"},
		{ID: 2, Posi: 2, Title: "Batman (2025-) #2", Broken: true},
		{ID: 1, Posi: 1, Title: "Batman (2025-) #1"},
		{ID: 0, Posi: 0, Title: "Batman (2025-) _TPB 1"},
	}
	want := map[int]float64{6: 15.01, 5: 15, 4: 1.02, 3: 1.01, 1: 1, 0: 0.01}
	got := batcaveNumbers(chapters)
	if len(got) != len(want) {
		t.Fatalf("batcaveNumbers() = %v, want %v", got, want)
	}
	for id, n := range want {
		if !sameNumber(got[id], n) {
			t.Errorf("chapter %d = %v, want %v", id, got[id], n)
		}
	}
}

// the series name and the site's "_" sorting prefix are dropped; a title that is
// only its issue number becomes empty (its label names the chapter), and a title
// left empty otherwise is kept whole
func TestBatcaveTrimTitle(t *testing.T) {
	tests := []struct{ title, series, want string }{
		{"Batman (2025-) #1", "Batman (2025-)", ""},
		{"Batman (2025-) Issue 9", "Batman (2025-)", ""},
		{"The Amazing Spider-Man (1963) #2", "The Amazing Spider-Man (1963-2018)", ""},
		{"Batman Beyond #3", "Batman Beyond", ""},
		{"Batman (2025-) _TPB 1", "Batman (2025-)", "TPB 1"},
		{"Batman (2025-) _Annual 1", "Batman (2025-)", "Annual 1"},
		{"Batman (2025-) #Annual 2026", "Batman (2025-)", "#Annual 2026"},
		{"Batman (2025-) #27 Special Edition", "Batman (2025-)", "#27 Special Edition"},
		{"Batman (2011-2016) _The Court of Owls Saga (Part 1)", "Batman (2011-2016)", "The Court of Owls Saga (Part 1)"},
		{"Batman (2025-)", "Batman (2025-)", "Batman (2025-)"},
		{"Standalone (1999) Special", "Other", "Special"},
		{"Plain title", "Other", "Plain title"},
	}
	for _, tt := range tests {
		if got := batcaveTrimTitle(tt.title, tt.series); got != tt.want {
			t.Errorf("batcaveTrimTitle(%q, %q) = %q, want %q", tt.title, tt.series, got, tt.want)
		}
	}
}

func sameNumber(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

// a reader's images are cut to its page count, and their escaped slashes are read
func TestBatcaveFetchChapter(t *testing.T) {
	batcaveSession(t)

	b := NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
	chapters, errs := b.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	chapter, err := b.FetchChapter(chapters[len(chapters)-1])
	if err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}

	if chapter.ID != "242956" || chapter.Title != "" || ChapterLabel(chapter) != "Chapter 1" || chapter.GetNumber() != 1 || chapter.Language != "en" {
		t.Errorf("chapter = (%s, %q, %q, %v, %s)", chapter.ID, chapter.Title, ChapterLabel(chapter), chapter.GetNumber(), chapter.Language)
	}
	if len(chapter.Pages) != 3 || chapter.PagesCount != 3 {
		t.Fatalf("got %d pages (count %d), want 3", len(chapter.Pages), chapter.PagesCount)
	}
	want := "https://img.batcave.biz/img/34/33758/242956/1-7a9874fd918790f4b1f6711410ba9caf.jpg?s=kb7D-ube8ThMp5R0aNoROA"
	if chapter.Pages[0].URL != want || chapter.Pages[2].Number != 3 {
		t.Errorf("first page = %q, last number = %d", chapter.Pages[0].URL, chapter.Pages[2].Number)
	}
	if strings.Contains(chapter.Pages[0].URL, `\/`) {
		t.Errorf("page URL keeps escaped slashes: %s", chapter.Pages[0].URL)
	}
}

func TestBatcaveLinkedID(t *testing.T) {
	cases := map[string]string{
		"https://batcave.biz/reader/33758/242956":          "242956",
		"https://www.batcave.biz/reader/33758/242956/?x=1": "242956",
		"batcave.biz/reader/33758/242956":                  "242956",
		"http://batcave.biz/reader/33758/242956#top":       "242956",
		"https://batcave.biz/reader/33758/":                "",
		"https://batcave.biz/33758-batman-2025.html":       "",
		"https://batcave.biz/reader/33758/242956x":         "",
	}
	for link, want := range cases {
		b := NewBatcave(&Grabber{URL: link, link: link, Settings: &Settings{}})
		if got := b.LinkedID(); got != want {
			t.Errorf("LinkedID(%s) = %q, want %q", link, got, want)
		}
	}
}
