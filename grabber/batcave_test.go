// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"math/rand"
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

// batcaveFake emulates the site behind its guard, which /_v and the trust cookie
// satisfy. The reader issues a single-use rk, and the chapter API answers the real
// pages to a valid proof and the decoys to anything else.
type batcaveFake struct {
	posts     int
	turnstile bool
	series    []byte
	reader    []byte
	rv        int
	// issued holds the rv of each rk the reader handed out and the API hasn't spent
	issued map[string]int
	// pages and decoys are the lists the API answers with
	pages  []string
	decoys []string
	// apiAnswer, when set, is the API's answer to every call
	apiAnswer []byte
	// apiRejects is how many of the first calls the API turns away with a 404
	apiRejects int
	// apiCalls are the chapter API's requests, in order
	apiCalls []batcaveAPICall
	readers  int
}

// batcaveAPICall is one request to the chapter API
type batcaveAPICall struct {
	Body        string
	Referer     string
	Origin      string
	ContentType string
	Rk          string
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
		f.readers++
		rk := fmt.Sprintf("rk-%d", f.readers)
		f.issued[rk] = f.rv
		page := bytes.Replace(f.reader, []byte(`"rk":"fake-rk"`), []byte(`"rk":"`+rk+`"`), 1)
		w.Write(bytes.Replace(page, []byte(`"rv":8`), []byte(fmt.Sprintf(`"rv":%d`, f.rv)), 1))
	case r.Method == "POST" && r.URL.Path == "/engine/ajax/controller.php":
		f.chapterData(w, r)
	default:
		w.WriteHeader(nethttp.StatusNotFound)
	}
}

// chapterData answers the chapter API. The proof must match a reader-issued rk
// that's unspent; anything else gets the decoys with success, as the site does.
func (f *batcaveFake) chapterData(w nethttp.ResponseWriter, r *nethttp.Request) {
	raw, _ := io.ReadAll(r.Body)
	var req struct {
		Rk string `json:"rk"`
		Rn string `json:"rn"`
		Rs string `json:"rs"`
		Rp string `json:"rp"`
	}
	json.Unmarshal(raw, &req)
	f.apiCalls = append(f.apiCalls, batcaveAPICall{
		Body:        string(raw),
		Referer:     r.Header.Get("Referer"),
		Origin:      r.Header.Get("Origin"),
		ContentType: r.Header.Get("Content-Type"),
		Rk:          req.Rk,
	})
	if f.apiRejects > 0 {
		f.apiRejects--
		w.WriteHeader(nethttp.StatusNotFound)
		return
	}

	rv, issued := f.issued[req.Rk]
	delete(f.issued, req.Rk)
	sum := sha256.Sum256([]byte(req.Rk + "|" + req.Rn + "|" + req.Rp + "|" + req.Rs))
	proofOK := issued && binary.BigEndian.Uint32(sum[:4])>>(32-rv) == 0

	if f.apiAnswer != nil {
		w.Write(f.apiAnswer)
		return
	}
	pages := f.pages
	if !proofOK {
		pages = f.decoys
	}
	answer, _ := json.Marshal(map[string]any{
		"success": true,
		"data":    map[string]any{"images": pages, "pages": len(pages)},
	})
	w.Write(answer)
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
		rv:     8,
		issued: map[string]int{},
		pages: []string{
			"https://img.batcave.biz/img/34/33758/242956/1-7a9874fd918790f4b1f6711410ba9caf.jpg?s=kb7D-ube8ThMp5R0aNoROA",
			"https://img.batcave.biz/img/34/33758/242956/2-68c47637fb7a6be86cc7094977edcaec.jpg?s=ElN53vt2XiCLI3SAhXQsdA",
			"https://img.batcave.biz/img/34/33758/242956/3-8c53bff0abffd4ad8dbdfeb68c1076b3.jpg?s=dPzCfbvOXJAUqkfIK1vmhw",
		},
		decoys: []string{"https://img.batcave.biz/decoy/1.webp", "https://img.batcave.biz/decoy/2.webp"},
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

// the pages come from the chapter API and not from the reader's own list, which
// is decoys: the API's list is cut to its page count and sent with the proof
func TestBatcaveFetchChapter(t *testing.T) {
	fake := batcaveSession(t)

	b := NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
	chapters, errs := b.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	reader := "https://batcave.test/reader/33758/242956"
	chapter, err := NewBatcave(&Grabber{URL: reader, Settings: &Settings{}}).FetchChapter(chapters[len(chapters)-1])
	if err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}

	if chapter.ID != "242956" || chapter.Title != "" || ChapterLabel(chapter) != "Chapter 1" || chapter.GetNumber() != 1 || chapter.Language != "en" {
		t.Errorf("chapter = (%s, %q, %q, %v, %s)", chapter.ID, chapter.Title, ChapterLabel(chapter), chapter.GetNumber(), chapter.Language)
	}
	if len(chapter.Pages) != 3 || chapter.PagesCount != 3 {
		t.Fatalf("got %d pages (count %d), want 3", len(chapter.Pages), chapter.PagesCount)
	}
	for i, want := range fake.pages {
		if chapter.Pages[i].URL != want || chapter.Pages[i].Number != int64(i+1) || chapter.Pages[i].Transform == nil || chapter.Pages[i].Headers["Referer"] != reader {
			t.Errorf("page %d = (%q, %d, transform %v), want %q", i, chapter.Pages[i].URL, chapter.Pages[i].Number, chapter.Pages[i].Transform != nil, want)
		}
	}

	if len(fake.apiCalls) != 1 {
		t.Fatalf("chapter API calls = %d, want 1", len(fake.apiCalls))
	}
	call := fake.apiCalls[0]
	if call.Referer != reader || call.Origin != "https://batcave.test" || call.ContentType != "application/json" {
		t.Errorf("API headers = (referer %q, origin %q, content-type %q)", call.Referer, call.Origin, call.ContentType)
	}
	var body struct {
		NewsID    int    `json:"news_id"`
		ChapterID int    `json:"chapter_id"`
		Rk        string `json:"rk"`
		Rn        string `json:"rn"`
		Rs        string `json:"rs"`
		Rp        string `json:"rp"`
		Hydrate   int    `json:"hydrate"`
	}
	if err := json.Unmarshal([]byte(call.Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.NewsID != 33758 || body.ChapterID != 242956 || body.Rk != "rk-1" || body.Rp != "fake-rp" || body.Hydrate != 1 {
		t.Errorf("API body = %s", call.Body)
	}
	if len(body.Rn) != 16 {
		t.Errorf("rn = %q, want 16 hex characters", body.Rn)
	}
	if _, err := hex.DecodeString(body.Rn); err != nil {
		t.Errorf("rn = %q is not hex: %v", body.Rn, err)
	}
	if !strings.Contains(call.Body, `"rs":"`) {
		t.Errorf("rs is not sent as a string: %s", call.Body)
	}
}

// fixed vectors: the first n from 0 whose sha256 starts with rv zero bits
func TestBatcaveSolve(t *testing.T) {
	tests := []struct {
		rk, rn, rp string
		rv         int
		want       string
	}{
		{"rk-fixed", "0123456789abcdef", "rp-fixed", 8, "94"},
		{"rk-fixed", "0123456789abcdef", "rp-fixed", 12, "978"},
		{"rk-fixed", "0123456789abcdef", "rp-fixed", 0, "0"},
	}
	for _, tt := range tests {
		if got := batcaveSolve(tt.rk, tt.rn, tt.rp, tt.rv); got != tt.want {
			t.Errorf("batcaveSolve(%q, %q, %q, %d) = %s, want %s", tt.rk, tt.rn, tt.rp, tt.rv, got, tt.want)
		}
	}
}

func TestBatcaveReaderProofRange(t *testing.T) {
	for _, rv := range []int{-1, batcaveMaxBits + 1} {
		if _, _, err := batcaveReaderProof("rk", "rp", rv); err == nil {
			t.Errorf("batcaveReaderProof with rv %d: no error", rv)
		}
	}
}

// each chapter gets its own rk from the reader, so two fetches send two different
// ones, and both are answered with the real pages
func TestBatcaveFetchChapterSingleUseRK(t *testing.T) {
	fake := batcaveSession(t)

	b := NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
	chapters, errs := b.FetchChapters()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for i := 0; i < 2; i++ {
		chapter, err := NewBatcave(&Grabber{URL: "https://batcave.test/reader/33758/242956", Settings: &Settings{}}).FetchChapter(chapters[len(chapters)-1])
		if err != nil {
			t.Fatalf("FetchChapter() %d error = %v", i, err)
		}
		if chapter.Pages[0].URL != fake.pages[0] {
			t.Errorf("FetchChapter() %d first page = %q", i, chapter.Pages[0].URL)
		}
	}
	if len(fake.apiCalls) != 2 || fake.apiCalls[0].Rk == fake.apiCalls[1].Rk {
		t.Errorf("API calls = %+v, want two different rk", fake.apiCalls)
	}
}

// the reader's own list is never packed: a chapter the API refuses or leaves
// empty fails, rather than falling back to the decoys
func TestBatcaveFetchChapterAPIFailures(t *testing.T) {
	tests := []struct {
		name   string
		answer string
	}{
		{"refused", `{"success":false,"data":{"images":[],"pages":0}}`},
		{"empty", `{"success":true,"data":{"images":[],"pages":0}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := batcaveSession(t)
			fake.apiAnswer = []byte(tt.answer)

			b := NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
			chapters, _ := b.FetchChapters()
			chapter, err := NewBatcave(&Grabber{URL: "https://batcave.test/reader/33758/242956", Settings: &Settings{}}).FetchChapter(chapters[len(chapters)-1])
			if err == nil || chapter != nil {
				t.Errorf("FetchChapter() = (%v, %v), want an error", chapter, err)
			}
		})
	}
}

// the reader's rv outside 0 to 24 fails the chapter before the API is called
func TestBatcaveFetchChapterRVRange(t *testing.T) {
	fake := batcaveSession(t)
	fake.rv = 25

	b := NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
	chapters, _ := b.FetchChapters()
	if _, err := NewBatcave(&Grabber{URL: "https://batcave.test/reader/33758/242956", Settings: &Settings{}}).FetchChapter(chapters[len(chapters)-1]); err == nil {
		t.Fatal("FetchChapter() with rv 25: no error")
	}
	if len(fake.apiCalls) != 0 {
		t.Errorf("API calls = %d, want none", len(fake.apiCalls))
	}
}

// batcaveStripesPNG encodes a greyscale page of thin flat stripes, one to three
// rows each, at varied levels with some dark ones: the decoys' look, at the given size
func batcaveStripesPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	rng := rand.New(rand.NewSource(1))
	img := image.NewGray(image.Rect(0, 0, width, height))
	for y := 0; y < height; {
		level := 40 + rng.Intn(180)
		if rng.Intn(4) == 0 {
			level = 20 + rng.Intn(40)
		}
		for band := 1 + rng.Intn(3); band > 0 && y < height; band-- {
			for x := 0; x < width; x++ {
				img.SetGray(x, y, color.Gray{Y: uint8(level + rng.Intn(5))})
			}
			y++
		}
	}
	return batcaveEncodePNG(t, img)
}

// batcaveGrayPNG encodes a 1000x1500 greyscale page whose rows are at(y)
func batcaveGrayPNG(t *testing.T, at func(y int) uint8) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, batcaveDecoyWidth, batcaveDecoyHeight))
	for y := 0; y < batcaveDecoyHeight; y++ {
		for x := 0; x < batcaveDecoyWidth; x++ {
			img.SetGray(x, y, color.Gray{Y: at(y)})
		}
	}
	return batcaveEncodePNG(t, img)
}

// batcaveBlankPNG encodes a 1000x1500 white page
func batcaveBlankPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, batcaveDecoyWidth, batcaveDecoyHeight))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	return batcaveEncodePNG(t, img)
}

// batcavePanelsPNG encodes a 1000x1500 page of panels and text-like lines, in
// colour or in greyscale
func batcavePanelsPNG(t *testing.T, colour bool) []byte {
	t.Helper()
	rng := rand.New(rand.NewSource(2))
	img := image.NewRGBA(image.Rect(0, 0, batcaveDecoyWidth, batcaveDecoyHeight))
	for y := 0; y < batcaveDecoyHeight; y++ {
		for x := 0; x < batcaveDecoyWidth; x++ {
			img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	for panel := 0; panel < 6; panel++ {
		x0, y0 := rng.Intn(600), panel*250+rng.Intn(40)
		c := color.RGBA{uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), 255}
		if !colour {
			v := uint8(rng.Intn(256))
			c = color.RGBA{v, v, v, 255}
		}
		for y := y0; y < y0+200; y++ {
			for x := x0; x < x0+350; x++ {
				img.SetRGBA(x, y, c)
			}
		}
	}
	for line := 0; line < 60; line++ {
		y := 20 + line*24
		for x := 80; x < 80+rng.Intn(800); x++ {
			img.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
		}
	}
	return batcaveEncodePNG(t, img)
}

func batcaveEncodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// a decoy is refused and a page of the comic is passed on, whatever its size or
// colour, and bytes that aren't an image are left for the pipeline
func TestBatcaveTransform(t *testing.T) {
	tests := []struct {
		name    string
		data    []byte
		wantErr bool
	}{
		{"striped decoy", batcaveStripesPNG(t, batcaveDecoyWidth, batcaveDecoyHeight), true},
		{"blank page", batcaveBlankPNG(t), false},
		{"banded title page", batcaveGrayPNG(t, func(y int) uint8 {
			switch {
			case y < 300:
				return 20
			case y > 1300:
				return 90
			}
			return 240
		}), false},
		{"vertical fade", batcaveGrayPNG(t, func(y int) uint8 { return uint8(255 - y*255/batcaveDecoyHeight) }), false},
		{"half black, half white", batcaveGrayPNG(t, func(y int) uint8 {
			if y < batcaveDecoyHeight/2 {
				return 0
			}
			return 255
		}), false},
		{"coloured page", batcavePanelsPNG(t, true), false},
		{"greyscale page", batcavePanelsPNG(t, false), false},
		{"decoy-looking page of another size", batcaveStripesPNG(t, 999, batcaveDecoyHeight), false},
		{"not an image", []byte("<html>blocked</html>"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := batcaveTransform(tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("batcaveTransform() error = %v, want error %v", err, tt.wantErr)
			}
			if err == nil && !bytes.Equal(out, tt.data) {
				t.Errorf("batcaveTransform() changed the page")
			}
		})
	}
}

// a reader page without its proof data fails before the chapter API is called
func TestBatcaveFetchChapterNoProofData(t *testing.T) {
	fake := batcaveSession(t)
	fake.reader = bytes.Replace(fake.reader, []byte(`"rk":"fake-rk"`), []byte(`"rk":""`), 1)

	b := NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
	chapters, _ := b.FetchChapters()
	_, err := NewBatcave(&Grabber{URL: "https://batcave.test/reader/33758/242956", Settings: &Settings{}}).FetchChapter(chapters[len(chapters)-1])
	if err == nil || !strings.Contains(err.Error(), "no proof data") {
		t.Fatalf("FetchChapter() error = %v, want a no proof data error", err)
	}
	if len(fake.apiCalls) != 0 {
		t.Errorf("API calls = %d, want none", len(fake.apiCalls))
	}
}

// a 404 from the chapter API runs the handshake again and asks once more with a
// fresh rk; a second 404 fails the chapter
func TestBatcaveFetchChapterGuardRetry(t *testing.T) {
	fake := batcaveSession(t)
	fake.apiRejects = 1

	b := NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
	chapters, _ := b.FetchChapters()
	chapter, err := NewBatcave(&Grabber{URL: "https://batcave.test/reader/33758/242956", Settings: &Settings{}}).FetchChapter(chapters[len(chapters)-1])
	if err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}
	if len(chapter.Pages) != len(fake.pages) || chapter.Pages[0].URL != fake.pages[0] {
		t.Errorf("pages = %d, first %q", len(chapter.Pages), chapter.Pages[0].URL)
	}
	if len(fake.apiCalls) != 2 || fake.apiCalls[0].Rk == fake.apiCalls[1].Rk {
		t.Fatalf("API calls = %+v, want two calls with different rk", fake.apiCalls)
	}

	fake = batcaveSession(t)
	fake.apiRejects = 2
	b = NewBatcave(&Grabber{URL: "https://batcave.test/33758-batman-2025.html", Settings: &Settings{}})
	chapters, _ = b.FetchChapters()
	if _, err := NewBatcave(&Grabber{URL: "https://batcave.test/reader/33758/242956", Settings: &Settings{}}).FetchChapter(chapters[len(chapters)-1]); err == nil {
		t.Fatal("FetchChapter() with two 404s: no error")
	}
	if len(fake.apiCalls) != 2 {
		t.Errorf("API calls = %d, want exactly 2", len(fake.apiCalls))
	}
}

func TestBatcaveLinkedID(t *testing.T) {
	cases := map[string]string{
		"https://batcave.biz/reader/33758/242956":          "242956",
		"https://www.batcave.biz/reader/33758/242956/?x=1": "242956",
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
