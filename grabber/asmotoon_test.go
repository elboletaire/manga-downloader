// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"errors"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	mhttp "github.com/elboletaire/manga-downloader/http"
)

const asmotoonSeries = "/tadaima-taikichuu-nitsuki"

// asmotoonRoutes serves the Meowing pages of asmotoon: a series with paid
// chapters, a free reader, a locked reader, the chapter list fragment (answered
// on "/") and a novel
func asmotoonRoutes() map[string]string {
	return map[string]string{
		asmotoonSeries:                 "asmotoon_series.html",
		asmotoonSeries + "-chapter-1":  "asmotoon_reader.html",
		asmotoonSeries + "-chapter-23": "asmotoon_locked.html",
		"/":                            "asmotoon_chapters.json",
		"/novel-when-i-realized-i-became-the-protagonist-of-a-game-i-decided-to-dump-everything-on-the-villainous-son": "asmotoon_novel.html",
	}
}

// TestAsmotoonChapters lists the rows with their paid ones locked, and a
// pasted chapter link finds its series
func TestAsmotoonChapters(t *testing.T) {
	base, _ := newFixtureServer(t, "https://asmotoon.com", asmotoonRoutes())
	m := NewMeowing(&Grabber{URL: base + asmotoonSeries})

	if title, err := m.FetchTitle(); err != nil || title != "Currently on standby" {
		t.Fatalf("FetchTitle() = %q, %v, want %q", title, err, "Currently on standby")
	}
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters: %v", errs)
	}
	if len(chapters) != 3 {
		t.Fatalf("FetchChapters() = %d chapters, want 3", len(chapters))
	}
	for i, want := range []struct {
		number float64
		locked bool
	}{{23, true}, {21, true}, {1, false}} {
		c := chapters[i].(*MeowingChapter)
		if c.Number != want.number || c.Locked != want.locked {
			t.Errorf("chapter %d = number %v locked %v, want %v, %v", i, c.Number, c.Locked, want.number, want.locked)
		}
	}

	pasted := NewMeowingByMarkup(&Grabber{URL: base + asmotoonSeries + "-chapter-1"})
	if ok, err := pasted.Test(); !ok || err != nil {
		t.Fatalf("Test() on a chapter link = %v, %v, want a match", ok, err)
	}
	if err := pasted.resolveSeriesURL(); err != nil {
		t.Fatalf("resolveSeriesURL(): %v", err)
	}
	if want := base + asmotoonSeries; pasted.URL != want {
		t.Errorf("resolveSeriesURL() = %q, want %q", pasted.URL, want)
	}
}

// TestAsmotoonFetchChapter reads a free reader's pages and refuses a paid one, which has none
func TestAsmotoonFetchChapter(t *testing.T) {
	base, _ := newFixtureServer(t, "https://asmotoon.com", asmotoonRoutes())
	m := NewMeowing(&Grabber{URL: base + asmotoonSeries})
	chapters, _ := m.FetchChapters()

	free, err := m.FetchChapter(chapters[2])
	if err != nil {
		t.Fatalf("FetchChapter(free): %v", err)
	}
	if len(free.Pages) != 2 || !strings.HasPrefix(free.Pages[0].URL, "https://cdn.meowing.org/uploads/") {
		t.Errorf("FetchChapter(free) = %d pages, first %q, want 2 from the CDN", len(free.Pages), free.Pages[0].URL)
	}

	if _, err := m.FetchChapter(chapters[0]); err == nil {
		t.Error("FetchChapter(locked) succeeded, want an error")
	}
}

// TestAsmotoonNovel refuses a novel, which has text chapters, with a clear error
func TestAsmotoonNovel(t *testing.T) {
	base, _ := newFixtureServer(t, "https://asmotoon.com", asmotoonRoutes())
	m := NewMeowing(&Grabber{URL: base + "/novel-when-i-realized-i-became-the-protagonist-of-a-game-i-decided-to-dump-everything-on-the-villainous-son"})
	if _, err := m.FetchTitle(); !errors.Is(err, errNovel) {
		t.Errorf("FetchTitle() on a novel = %v, want errNovel", err)
	}
}

// asmotoonGate serves the asmotoon fixtures by path, and answers the series with
// a challenge's 403 until the browser has cleared it
type asmotoonGate struct {
	cleared *bool
	// plain leaves out the challenge's header, as a geo-block or a ban does
	plain bool
}

func (g asmotoonGate) RoundTrip(req *nethttp.Request) (*nethttp.Response, error) {
	rec := httptest.NewRecorder()
	name, ok := asmotoonRoutes()[req.URL.Path]
	switch {
	case req.URL.Path == asmotoonSeries && !*g.cleared:
		if !g.plain {
			rec.Header().Set("Cf-Mitigated", "challenge")
		}
		rec.WriteHeader(nethttp.StatusForbidden)
	case !ok:
		rec.WriteHeader(nethttp.StatusNotFound)
	default:
		body, err := os.ReadFile("testdata/identify/" + name)
		if err != nil {
			return nil, err
		}
		rec.Write(body)
	}
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// TestAsmotoonChallengeOpensVisibleBrowser reads plain HTTP first, and only a
// challenge declares the host visible and clears it in the browser, then plain HTTP again
func TestAsmotoonChallengeOpensVisibleBrowser(t *testing.T) {
	cleared := false
	var visible []string
	var rendered []string
	origHTML, origVisible := browserGetHTML, browserRequireVisible
	t.Cleanup(func() { browserGetHTML, browserRequireVisible = origHTML, origVisible })
	browserRequireVisible = func(host string) { visible = append(visible, host) }
	browserGetHTML = func(rawURL, _ string, _ time.Duration) (string, error) {
		rendered = append(rendered, rawURL)
		cleared = true
		return "", nil
	}
	mhttp.SetRoundTripper(asmotoonGate{cleared: &cleared})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	m := NewMeowing(&Grabber{URL: "https://asmotoon.com" + asmotoonSeries})
	if title, err := m.FetchTitle(); err != nil || title != "Currently on standby" {
		t.Fatalf("FetchTitle() = %q, %v, want the title after the challenge", title, err)
	}
	if strings.Join(visible, "|") != "asmotoon.com" || len(rendered) != 1 {
		t.Errorf("visible = %v, rendered = %v, want asmotoon.com cleared once", visible, rendered)
	}
}

// TestAsmotoonPlainForbidden returns a 403 that is no challenge as it is, with
// no browser opened and the host not declared visible
func TestAsmotoonPlainForbidden(t *testing.T) {
	origHTML, origVisible := browserGetHTML, browserRequireVisible
	t.Cleanup(func() { browserGetHTML, browserRequireVisible = origHTML, origVisible })
	browserRequireVisible = func(host string) { t.Errorf("%s declared visible", host) }
	browserGetHTML = func(rawURL, _ string, _ time.Duration) (string, error) {
		t.Errorf("browser opened %s", rawURL)
		return "", errors.New("no browser")
	}
	cleared := false
	mhttp.SetRoundTripper(asmotoonGate{cleared: &cleared, plain: true})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	_, err := NewMeowing(&Grabber{URL: "https://asmotoon.com" + asmotoonSeries}).FetchTitle()
	var se *mhttp.StatusError
	if !errors.As(err, &se) || se.Code != 403 {
		t.Errorf("FetchTitle() error = %v, want the 403", err)
	}
}
