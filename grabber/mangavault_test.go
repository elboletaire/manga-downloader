// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// mangavaultServer serves the saved pages and the APIs behind a shield. A
// solved shield sets a cookie the APIs check; revoke makes the next one 403.
type mangavaultServer struct {
	mu    sync.Mutex
	valid string
	posts int
}

func (s *mangavaultServer) revoke() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.valid = ""
}

func (s *mangavaultServer) authorized(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := r.Cookie("__mv_sh")
	return err == nil && s.valid != "" && c.Value == s.valid
}

func mangavaultFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/mangavault/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// newMangavaultTestServer serves the fixtures at base; the shield asks for two zeros
func newMangavaultTestServer(t *testing.T) (*httptest.Server, *mangavaultServer) {
	t.Helper()
	mangavaultMu.Lock()
	mangavaultShieldAt = time.Time{}
	mangavaultMu.Unlock()
	t.Cleanup(func() {
		mangavaultMu.Lock()
		mangavaultShieldAt = time.Time{}
		mangavaultMu.Unlock()
	})

	state := &mangavaultServer{}
	mux := http.NewServeMux()
	series := func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(mangavaultFixture(t, "series.html")))
	}
	mux.HandleFunc("/manga/control-mental-f7d784", series)
	mux.HandleFunc("/manga/control-mental-f7d784/", series)
	mux.HandleFunc("/manga/control-mental-f7d784/20", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(mangavaultFixture(t, "reader.html")))
	})
	mux.HandleFunc("/api/v1/shield", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		defer state.mu.Unlock()
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"nonce":"n0nce","ts":1797359920,"difficulty":2,"sig":"sig"}`))
			return
		}
		// the answer must be the first sol for this nonce, which the solver finds
		var answer struct {
			Nonce string `json:"nonce"`
			Sol   string `json:"sol"`
		}
		sol, err := mangavaultSolve("n0nce", 2)
		if json.NewDecoder(r.Body).Decode(&answer) != nil || err != nil || answer.Nonce != "n0nce" || answer.Sol != strconv.Itoa(sol) {
			http.Error(w, "wrong answer", http.StatusBadRequest)
			return
		}
		state.posts++
		state.valid = "ok" + strconv.Itoa(state.posts)
		http.SetCookie(w, &http.Cookie{Name: "__mv_sh", Value: state.valid, Path: "/"})
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/api/v1/series-chapters", func(w http.ResponseWriter, r *http.Request) {
		if !state.authorized(r) {
			http.Error(w, `{"error":"Forbidden"}`, http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(mangavaultFixture(t, "series-chapters.json")))
	})
	mux.HandleFunc("/api/v1/reader-pages", func(w http.ResponseWriter, r *http.Request) {
		if !state.authorized(r) {
			http.Error(w, `{"error":"Forbidden"}`, http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(mangavaultFixture(t, "reader-pages.json")))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, state
}

func TestMangavaultSolve(t *testing.T) {
	sol, err := mangavaultSolve("n0nce", 2)
	if err != nil {
		t.Fatal(err)
	}
	// the first sol with two leading zeros: every smaller one must miss
	check := func(s int) bool {
		sum := sha256.Sum256([]byte("n0nce:" + strconv.Itoa(s)))
		return strings.HasPrefix(hex.EncodeToString(sum[:]), "00")
	}
	if !check(sol) {
		t.Fatalf("sol %d does not satisfy the shield", sol)
	}
	for s := range sol {
		if check(s) {
			t.Fatalf("sol %d is not the first, %d satisfies it", sol, s)
		}
	}
	if _, err := mangavaultSolve("n0nce", 64); err == nil {
		t.Error("a 64-digit difficulty should fail past the cap")
	}
}

func TestMangavaultTest(t *testing.T) {
	srv, _ := newMangavaultTestServer(t)
	cases := map[string]bool{
		srv.URL + "/manga/control-mental-f7d784":    true,
		srv.URL + "/manga/control-mental-f7d784/20": true,
		srv.URL + "/manga/other-series":             false,
		srv.URL + "/about/":                         false,
	}
	for u, want := range cases {
		m := NewMangavault(&Grabber{URL: u, Settings: &Settings{}})
		ok, err := m.Test()
		if err != nil || ok != want {
			t.Errorf("Test(%s) = %v, %v; want %v", u, ok, err, want)
		}
	}
}

func TestMangavaultChapters(t *testing.T) {
	srv, _ := newMangavaultTestServer(t)
	m := NewMangavault(&Grabber{URL: srv.URL + "/manga/control-mental-f7d784/20", Settings: &Settings{}})

	title, err := m.FetchTitle()
	if err != nil || title != "Control Mental" {
		t.Fatalf("FetchTitle() = %q, %v; want %q", title, err, "Control Mental")
	}
	if m.URL != srv.URL+"/manga/control-mental-f7d784/" {
		t.Errorf("a chapter URL resolves to %q, want the series", m.URL)
	}

	chapters, errs := m.FetchChapters()
	if len(errs) != 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	if len(chapters) != 5 {
		t.Fatalf("FetchChapters() returned %d chapters, want 5", len(chapters))
	}
	wantIDs := []string{
		"/manga/control-mental-f7d784/58",
		"/manga/control-mental-f7d784/57",
		"/manga/control-mental-f7d784/56",
		"/manga/control-mental-f7d784/2",
		"/manga/control-mental-f7d784/1",
	}
	for i, want := range wantIDs {
		c := chapters[i].(*Chapter)
		if c.ID != want {
			t.Errorf("chapter %d ID = %q, want %q", i, c.ID, want)
		}
	}
	if got := chapters[3].GetNumber(); got != 2 {
		t.Errorf("chapter 2 number = %v", got)
	}
}

func TestMangavaultFetchChapter(t *testing.T) {
	srv, _ := newMangavaultTestServer(t)
	m := NewMangavault(&Grabber{URL: srv.URL + "/manga/control-mental-f7d784/", Settings: &Settings{}})
	chapter, err := m.FetchChapter(&Chapter{ID: "/manga/control-mental-f7d784/20"})
	if err != nil {
		t.Fatalf("FetchChapter() error: %v", err)
	}
	if len(chapter.Pages) != 3 {
		t.Fatalf("FetchChapter() returned %d pages, want the 3 in the fixture", len(chapter.Pages))
	}
	if !strings.HasSuffix(chapter.Pages[0].URL, "/ch-20/0000-7dcb2b7f.jpg") {
		t.Errorf("first page URL = %q", chapter.Pages[0].URL)
	}
}

func TestMangavaultShieldAgainAfter403(t *testing.T) {
	srv, state := newMangavaultTestServer(t)
	m := NewMangavault(&Grabber{URL: srv.URL + "/manga/control-mental-f7d784/", Settings: &Settings{}})
	if _, errs := m.FetchChapters(); len(errs) != 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	state.revoke()
	chapter, err := m.FetchChapter(&Chapter{ID: "/manga/control-mental-f7d784/20"})
	if err != nil {
		t.Fatalf("FetchChapter() after the shield lapsed: %v", err)
	}
	if len(chapter.Pages) != 3 {
		t.Errorf("FetchChapter() returned %d pages, want 3", len(chapter.Pages))
	}
	if state.posts != 2 {
		t.Errorf("the shield was solved %d times, want 2 (once, then again after the 403)", state.posts)
	}
}

func TestMangavaultLinkedID(t *testing.T) {
	cases := map[string]string{
		"https://mangavault.lat/manga/control-mental-f7d784":             "",
		"https://mangavault.lat/manga/control-mental-f7d784/":            "",
		"https://mangavault.lat/manga/control-mental-f7d784/20":          "/manga/control-mental-f7d784/20",
		"https://mangavault.lat/manga/control-mental-f7d784/20/":         "/manga/control-mental-f7d784/20",
		"https://www.mangavault.lat/manga/control-mental-f7d784/20?x=1":  "/manga/control-mental-f7d784/20",
		"https://mangavault.lat/manga/control-mental-f7d784/20#comments": "/manga/control-mental-f7d784/20",
	}
	for u, want := range cases {
		m := NewMangavault(&Grabber{URL: u, Settings: &Settings{}})
		if got := m.LinkedID(); got != want {
			t.Errorf("LinkedID(%s) = %q, want %q", u, got, want)
		}
	}
}

func TestMangavaultLinkedIndex(t *testing.T) {
	srv, _ := newMangavaultTestServer(t)
	m := NewMangavault(&Grabber{URL: srv.URL + "/manga/control-mental-f7d784/", Settings: &Settings{}})
	chapters, _ := m.FetchChapters()

	m.link = "https://mangavault.lat/manga/control-mental-f7d784/58/"
	if i, named := LinkedIndex(m, chapters); i != 0 || !named {
		t.Errorf("a link to chapter 58 = %d, %v; want the first chapter, named", i, named)
	}
	m.link = "https://mangavault.lat/manga/control-mental-f7d784/20"
	if i, named := LinkedIndex(m, chapters); i != -1 || !named {
		t.Errorf("a link to unlisted chapter 20 = %d, %v; want nothing, LinkMissing", i, named)
	}
}
