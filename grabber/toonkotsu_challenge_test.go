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
// clearance cookie holds required. An empty required drops the check. titleTo, when
// set, is where the /title/ links redirect, as the site's old links do.
type toonkotsuZone struct {
	required string
	titleTo  string
	ident    *identifyServer
	hits     map[string]int
}

func (z *toonkotsuZone) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	z.hits[r.URL.Path]++
	// the host of the URL, which a redirected request carries; Host is left empty
	if r.URL.Host != "toonkotsu.com" && r.URL.Host != "img.toonkotsu.com" {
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
	if z.titleTo != "" && strings.HasPrefix(r.URL.Path, "/title/") {
		http.Redirect(w, r, z.titleTo, http.StatusMovedPermanently)
		return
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

// toonkotsuFake counts the browser calls of one test, and holds the zone and the clock
type toonkotsuFake struct {
	zone         *toonkotsuZone
	clock        time.Time
	browserCalls int
	browserURLs  []string
	visibleCalls int
}

// installToonkotsu puts the zone behind toonkotsu.com and replaces the browser: a clearance
// harvests harvest (required when empty) or fails with err, and an image never loads, as it
// has no main. Each test uses its own required value, so no cookie leaks between them.
func installToonkotsu(t *testing.T, required, harvest string, err error) *toonkotsuFake {
	t.Helper()

	fake := &toonkotsuFake{
		clock: time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC),
		zone: &toonkotsuZone{
			required: required,
			hits:     map[string]int{},
			ident: &identifyServer{
				origin: "https://toonkotsu.com",
				base:   "https://toonkotsu.com",
				routes: toonkotsuRoutes(),
			},
		},
	}
	mhttp.SetRoundTripper(toonkotsuTransport{fake.zone})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	getHTML, requireVisible, now := browserGetHTML, browserRequireVisible, toonkotsuNow
	t.Cleanup(func() { browserGetHTML, browserRequireVisible, toonkotsuNow = getHTML, requireVisible, now })
	toonkotsuNow = func() time.Time { return fake.clock }
	browserRequireVisible = func(string) { fake.visibleCalls++ }
	browserGetHTML = func(rawURL, wait string, _ time.Duration) (string, error) {
		fake.browserCalls++
		fake.browserURLs = append(fake.browserURLs, rawURL)
		if err != nil {
			return "", err
		}
		if strings.HasPrefix(rawURL, toonkotsuImageHost) {
			return "", fmt.Errorf("timed out waiting for %q at %s", wait, rawURL)
		}
		value := harvest
		if value == "" {
			value = fake.zone.required
		}
		mhttp.SetCookie("toonkotsu.com", toonkotsuClearance, value)
		return "", nil
	}

	resetToonkotsuSession()
	t.Cleanup(resetToonkotsuSession)

	return fake
}

// resetToonkotsuSession forgets what the process knows of the clearance
func resetToonkotsuSession() {
	toonkotsuSession.mu.Lock()
	defer toonkotsuSession.mu.Unlock()
	toonkotsuSession.cleared = false
	toonkotsuSession.blocked = false
	toonkotsuSession.checked = time.Time{}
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
// then reads the series and its chapters over plain HTTP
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
	if fake.browserCalls != 1 || fake.visibleCalls != 1 {
		t.Errorf("%d clearances and %d visible declarations, want 1 each", fake.browserCalls, fake.visibleCalls)
	}
}

// TestToonkotsuChapterMakesNoRequest starts chapters on a valid clearance without
// a request: the pages are downloaded later, and a request here would add to them
func TestToonkotsuChapterMakesNoRequest(t *testing.T) {
	fake := installToonkotsu(t, "clear-chapter", "", nil)
	tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})
	if _, err := tk.FetchTitle(); err != nil {
		t.Fatalf("FetchTitle: %v", err)
	}

	zone := fake.zone
	zone.hits = map[string]int{}
	for _, id := range []string{"wzgnh5s5k~x~usgmbaimj3qf~ch0038", "wzgnh5s5k~x~jfkuozzjps7j~ch0038.1"} {
		if _, err := tk.FetchChapter(&ToonkotsuChapter{Chapter{ID: id, PagesCount: 2}}); err != nil {
			t.Fatalf("FetchChapter(%s): %v", id, err)
		}
	}
	if len(zone.hits) != 0 {
		t.Errorf("FetchChapter made requests: %v", zone.hits)
	}
}

// TestToonkotsuRenewsByAge checks the clearance on a chapter's start once it's older
// than toonkotsuRenewAfter, through the series page, and clears again only when challenged
func TestToonkotsuRenewsByAge(t *testing.T) {
	fake := installToonkotsu(t, "clear-old", "", nil)
	tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})
	if _, err := tk.FetchTitle(); err != nil {
		t.Fatalf("FetchTitle: %v", err)
	}
	chap := &ToonkotsuChapter{Chapter{ID: "wzgnh5s5k~x~usgmbaimj3qf~ch0038", PagesCount: 2}}

	// young: no request
	fake.zone.hits = map[string]int{}
	if _, err := tk.FetchChapter(chap); err != nil {
		t.Fatalf("FetchChapter: %v", err)
	}
	if n := fake.zone.hits[toonkotsuSeriesPath]; n != 0 {
		t.Errorf("a young clearance was checked %d times", n)
	}

	// old and still valid: every chapter checks, as a passing check doesn't extend the clearance
	fake.clock = fake.clock.Add(toonkotsuRenewAfter + time.Minute)
	if _, err := tk.FetchChapter(chap); err != nil {
		t.Fatalf("FetchChapter after 21 minutes: %v", err)
	}
	if n := fake.zone.hits[toonkotsuSeriesPath]; n != 1 {
		t.Errorf("an old clearance was checked %d times, want 1", n)
	}
	if fake.browserCalls != 1 {
		t.Errorf("%d clearances while the first one held, want 1", fake.browserCalls)
	}

	// it expires minutes after a check that passed: the next chapter clears it through the series page
	fake.zone.required = "clear-new"
	fake.clock = fake.clock.Add(10 * time.Minute)
	if _, err := tk.FetchChapter(chap); err != nil {
		t.Fatalf("FetchChapter after expiry: %v", err)
	}
	if fake.browserCalls != 2 {
		t.Fatalf("%d clearances, want 2 (one renewal)", fake.browserCalls)
	}
	if got := fake.browserURLs[1]; got != "https://toonkotsu.com"+toonkotsuSeriesPath {
		t.Errorf("renewed through %q, want the series page", got)
	}
}

// TestToonkotsuChallengeStartsAfterTheLoad clears a site that began to challenge
// after a series was loaded without one, as the app keeps a listing for hours
func TestToonkotsuChallengeStartsAfterTheLoad(t *testing.T) {
	fake := installToonkotsu(t, "", "clear-late", nil)
	tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})
	if _, err := tk.FetchTitle(); err != nil {
		t.Fatalf("FetchTitle: %v", err)
	}
	if fake.browserCalls != 0 {
		t.Fatalf("the load opened %d windows, want none", fake.browserCalls)
	}

	fake.zone.required = "clear-late"
	fake.clock = fake.clock.Add(toonkotsuRenewAfter + time.Minute)
	if _, err := tk.FetchChapter(&ToonkotsuChapter{Chapter{ID: "wzgnh5s5k~x~usgmbaimj3qf~ch0038", PagesCount: 2}}); err != nil {
		t.Fatalf("FetchChapter: %v", err)
	}
	if fake.browserCalls != 1 {
		t.Errorf("%d clearances, want 1", fake.browserCalls)
	}
}

// TestToonkotsuRenewalIgnoresOtherErrors leaves a failed check to the downloader:
// only a challenge starts a window
func TestToonkotsuRenewalIgnoresOtherErrors(t *testing.T) {
	fake := installToonkotsu(t, "clear-ignore", "", nil)
	tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})
	if _, err := tk.FetchTitle(); err != nil {
		t.Fatalf("FetchTitle: %v", err)
	}

	// the series page answers 404 now: not a challenge
	delete(fake.zone.ident.routes, toonkotsuSeriesPath)
	fake.clock = fake.clock.Add(toonkotsuRenewAfter + time.Minute)
	chap := &ToonkotsuChapter{Chapter{ID: "wzgnh5s5k~x~usgmbaimj3qf~ch0038", PagesCount: 2}}
	if _, err := tk.FetchChapter(chap); err != nil {
		t.Errorf("FetchChapter failed on a non-challenge check error: %v", err)
	}
	if fake.browserCalls != 1 {
		t.Errorf("%d clearances, want 1", fake.browserCalls)
	}
}

// TestToonkotsuTitleRedirect reads a challenged /title/ link that redirects to a
// reader: the series behind the reader is the one read, as an unchallenged link does
func TestToonkotsuTitleRedirect(t *testing.T) {
	fake := installToonkotsu(t, "clear-title", "", nil)
	fake.zone.titleTo = toonkotsuReaderPath
	tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuTitlePath})

	if ok, err := tk.Test(); err != nil || !ok {
		t.Fatalf("Test() = %v, %v, want a match", ok, err)
	}
	title, err := tk.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle: %v", err)
	}
	if want := "Lazy Girl Momogusa"; title != want {
		t.Errorf("FetchTitle() = %q, want %q", title, want)
	}
	if want := "https://toonkotsu.com" + toonkotsuSeriesPath; tk.URL != want {
		t.Errorf("series URL = %q, want %q", tk.URL, want)
	}
	if _, errs := tk.FetchChapters(); len(errs) > 0 {
		t.Fatalf("FetchChapters: %v", errs)
	}
	if fake.browserCalls != 1 {
		t.Errorf("%d clearances, want 1", fake.browserCalls)
	}
}

// TestToonkotsuChallengePersists gives up after one clearance when the zone still
// challenges, and fails the chapters after it at once
func TestToonkotsuChallengePersists(t *testing.T) {
	fake := installToonkotsu(t, "clear-persist", "never", nil)
	tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})

	if _, err := tk.FetchTitle(); err == nil {
		t.Fatal("FetchTitle succeeded against a zone that keeps challenging")
	}
	if fake.browserCalls != 1 {
		t.Errorf("%d clearances, want 1", fake.browserCalls)
	}

	chap := &ToonkotsuChapter{Chapter{ID: "wzgnh5s5k~x~usgmbaimj3qf~ch0038", PagesCount: 2}}
	if _, err := tk.FetchChapter(chap); !errors.Is(err, errToonkotsuBlocked) {
		t.Errorf("FetchChapter() = %v, want %v", err, errToonkotsuBlocked)
	}
	if fake.browserCalls != 1 {
		t.Errorf("a chapter after a failed clearance loaded the browser (%d clearances)", fake.browserCalls)
	}

	// a fresh load of the series tries once more
	tk2 := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})
	if _, err := tk2.FetchTitle(); err == nil {
		t.Fatal("FetchTitle succeeded against a zone that keeps challenging")
	}
	if fake.browserCalls != 2 {
		t.Errorf("%d clearances after a fresh load, want 2", fake.browserCalls)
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

// TestToonkotsuNoWindowNeedsPerson fails a challenge in a run that may not open a
// window, before a browser starts
func TestToonkotsuNoWindowNeedsPerson(t *testing.T) {
	fake := installToonkotsu(t, "clear-nowindow", "", nil)
	browser.SetNoWindow(true)
	t.Cleanup(func() { browser.SetNoWindow(false) })
	tk := NewToonkotsu(&Grabber{URL: "https://toonkotsu.com" + toonkotsuSeriesPath})

	if _, err := tk.FetchTitle(); !errors.Is(err, browser.ErrNeedsPerson) {
		t.Errorf("FetchTitle() = %v, want %v", err, browser.ErrNeedsPerson)
	}
	if fake.browserCalls != 0 {
		t.Errorf("%d browser calls with no window allowed, want 0", fake.browserCalls)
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
