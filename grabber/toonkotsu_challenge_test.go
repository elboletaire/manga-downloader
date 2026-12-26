// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/browser"
	mhttp "github.com/elboletaire/manga-downloader/http"
)

// toonkotsuZone answers like the challenged zone: 403 with cf-mitigated until the
// clearance cookie holds required. An empty required drops the check.
type toonkotsuZone struct {
	required string
	ident    *identifyServer
}

func (z *toonkotsuZone) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Host != "toonkotsu.com" && r.Host != "img.toonkotsu.com" {
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if z.required != "" {
		if c, err := r.Cookie(toonkotsuClearance); err != nil || c.Value != z.required {
			w.Header().Set("Cf-Mitigated", "challenge")
			w.WriteHeader(http.StatusForbidden)
			return
		}
	}
	if strings.HasPrefix(r.URL.Path, "/api/page/") {
		_, _ = w.Write([]byte("<svg></svg>"))
		return
	}
	z.ident.ServeHTTP(w, r)
}

// toonkotsuClearance is the cookie the fake challenge checks
const toonkotsuClearance = "cf_clearance"

// toonkotsuTransport answers every request with the zone, without the network
type toonkotsuTransport struct{ h http.Handler }

func (tr toonkotsuTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	tr.h.ServeHTTP(rec, req)
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// toonkotsuFake counts the browser calls of one test
type toonkotsuFake struct {
	zone         *toonkotsuZone
	browserCalls int
	visibleCalls int
}

// installToonkotsu puts the zone behind toonkotsu.com and replaces the browser:
// a clearance harvests harvest (the zone's current required when empty), or fails
// with err. Each test uses its own required value, so no cookie leaks between them.
func installToonkotsu(t *testing.T, required, harvest string, err error) *toonkotsuFake {
	t.Helper()

	fake := &toonkotsuFake{zone: &toonkotsuZone{
		required: required,
		ident: &identifyServer{
			origin: "https://toonkotsu.com",
			base:   "https://toonkotsu.com",
			routes: toonkotsuRoutes(),
		},
	}}
	mhttp.SetRoundTripper(toonkotsuTransport{fake.zone})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	getHTML, requireVisible := browserGetHTML, browserRequireVisible
	t.Cleanup(func() { browserGetHTML, browserRequireVisible = getHTML, requireVisible })
	browserRequireVisible = func(string) { fake.visibleCalls++ }
	browserGetHTML = func(string, string, time.Duration) (string, error) {
		fake.browserCalls++
		if err != nil {
			return "", err
		}
		value := harvest
		if value == "" {
			value = fake.zone.required
		}
		mhttp.SetCookie("toonkotsu.com", toonkotsuClearance, value)
		return "", nil
	}

	toonkotsuCleared.Store(false)
	t.Cleanup(func() { toonkotsuCleared.Store(false) })

	return fake
}

// TestToonkotsuChallengeTest recognises a challenged toonkotsu.com link without a
// browser: a reader moves to its series, the other links stay as pasted
func TestToonkotsuChallengeTest(t *testing.T) {
	fake := installToonkotsu(t, "clear-test", "", nil)
	cases := []struct {
		url  string
		want string
	}{
		{"https://toonkotsu.com" + toonkotsuSeriesPath, "https://toonkotsu.com" + toonkotsuSeriesPath},
		{"https://www.toonkotsu.com" + toonkotsuSeriesPath, "https://www.toonkotsu.com" + toonkotsuSeriesPath},
		{"https://toonkotsu.com" + toonkotsuReaderPath, "https://toonkotsu.com" + toonkotsuSeriesPath},
		{"https://toonkotsu.com" + toonkotsuTitlePath, "https://toonkotsu.com" + toonkotsuTitlePath},
	}
	for _, c := range cases {
		tk := NewToonkotsu(&Grabber{URL: c.url})
		ok, err := tk.Test()
		if err != nil || !ok {
			t.Fatalf("Test(%s) = %v, %v, want a match", c.url, ok, err)
		}
		if tk.URL != c.want {
			t.Errorf("Test(%s) moved to %q, want %q", c.url, tk.URL, c.want)
		}
	}
	if fake.browserCalls != 0 || fake.visibleCalls != 0 {
		t.Errorf("Test opened a browser: %d clearances, %d visible declarations", fake.browserCalls, fake.visibleCalls)
	}
}

// TestToonkotsuChallengeSession clears the challenge once with a visible window,
// then reads the series, its chapters and a page over plain HTTP
func TestToonkotsuChallengeSession(t *testing.T) {
	fake := installToonkotsu(t, "clear-session", "", nil)
	tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})

	title, err := tk.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle: %v", err)
	}
	if want := "Lazy Girl Momogusa"; title != want {
		t.Errorf("FetchTitle() = %q, want %q", title, want)
	}
	chapters, errs := tk.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters: %v", errs)
	}
	if len(chapters) != 165 {
		t.Errorf("got %d releases, want 165", len(chapters))
	}

	const id = "wzgnh5s5k~x~usgmbaimj3qf~ch0038"
	chap, err := tk.FetchChapter(&ToonkotsuChapter{Chapter{ID: id, PagesCount: 2}})
	if err != nil {
		t.Fatalf("FetchChapter: %v", err)
	}
	if len(chap.Pages) != 2 {
		t.Errorf("got %d pages, want 2", len(chap.Pages))
	}
	if fake.browserCalls != 1 || fake.visibleCalls != 1 {
		t.Errorf("%d clearances and %d visible declarations, want 1 each", fake.browserCalls, fake.visibleCalls)
	}
}

// TestToonkotsuChallengeExpiry clears again when the clearance lapses between
// chapters, instead of failing the chapter
func TestToonkotsuChallengeExpiry(t *testing.T) {
	fake := installToonkotsu(t, "clear-old", "", nil)
	tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})
	if _, err := tk.FetchTitle(); err != nil {
		t.Fatalf("FetchTitle: %v", err)
	}

	// the zone moves on: the harvested cookie is stale now
	fake.zone.required = "clear-new"
	const id = "wzgnh5s5k~x~usgmbaimj3qf~ch0038"
	chap, err := tk.FetchChapter(&ToonkotsuChapter{Chapter{ID: id, PagesCount: 2}})
	if err != nil {
		t.Fatalf("FetchChapter after expiry: %v", err)
	}
	if len(chap.Pages) != 2 {
		t.Errorf("got %d pages, want 2", len(chap.Pages))
	}
	if fake.browserCalls != 2 {
		t.Errorf("%d clearances, want 2 (one renewal)", fake.browserCalls)
	}
}

// TestToonkotsuChallengePersists gives up after one clearance when the zone still
// challenges, instead of opening windows again
func TestToonkotsuChallengePersists(t *testing.T) {
	fake := installToonkotsu(t, "clear-persist", "never", nil)
	tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})

	if _, err := tk.FetchTitle(); err == nil {
		t.Fatal("FetchTitle succeeded against a zone that keeps challenging")
	}
	if fake.browserCalls != 1 {
		t.Errorf("%d clearances, want 1", fake.browserCalls)
	}
}

// TestToonkotsuChallengeNoBrowser reports the browser's own error, so a phone or a
// computer without one gets the message other browser sites give
func TestToonkotsuChallengeNoBrowser(t *testing.T) {
	for _, berr := range []error{browser.ErrNoBrowser, browser.ErrMobileNoBrowser} {
		t.Run(berr.Error(), func(t *testing.T) {
			installToonkotsu(t, "clear-nobrowser-"+fmt.Sprint(len(berr.Error())), "", berr)
			tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})

			if _, err := tk.FetchTitle(); !errors.Is(err, berr) {
				t.Errorf("FetchTitle() = %v, want %v", err, berr)
			}
		})
	}
}

// TestToonkotsuForeignChallenge never opens a browser for another site's challenge
func TestToonkotsuForeignChallenge(t *testing.T) {
	fake := installToonkotsu(t, "clear-foreign", "", nil)
	tk := NewToonkotsu(&Grabber{URL: "https://other.example" + toonkotsuSeriesPath})

	ok, err := tk.Test()
	if err != nil || ok {
		t.Errorf("Test() = %v, %v, want no match", ok, err)
	}
	if fake.browserCalls != 0 || fake.visibleCalls != 0 {
		t.Errorf("a foreign 403 opened a browser: %d clearances, %d visible declarations", fake.browserCalls, fake.visibleCalls)
	}
}

// TestToonkotsuPlainNoBrowser never starts a browser while plain HTTP answers
func TestToonkotsuPlainNoBrowser(t *testing.T) {
	fake := installToonkotsu(t, "", "", nil)
	tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})

	if ok, err := tk.Test(); err != nil || !ok {
		t.Fatalf("Test() = %v, %v, want a match", ok, err)
	}
	if _, errs := tk.FetchChapters(); len(errs) > 0 {
		t.Fatalf("FetchChapters: %v", errs)
	}
	if _, err := tk.FetchChapter(&ToonkotsuChapter{Chapter{ID: "wzgnh5s5k~x~usgmbaimj3qf~ch0038", PagesCount: 2}}); err != nil {
		t.Fatalf("FetchChapter: %v", err)
	}
	if fake.browserCalls != 0 || fake.visibleCalls != 0 {
		t.Errorf("plain HTTP opened a browser: %d clearances, %d visible declarations", fake.browserCalls, fake.visibleCalls)
	}
}
