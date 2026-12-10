// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync/atomic"
	"testing"

	mhttp "github.com/elboletaire/manga-downloader/http"
)

// linkCase is a pasted link and the listed Chapter.ID it must land on
type linkCase struct {
	link     string    // URL as pasted
	wantID   string    // listed Chapter.ID it must land on; "" = names nothing
	settings *Settings // nil = &Settings{}
}

// linkRun is the subtest the round tripper reports on
type linkRun struct {
	t    *testing.T
	link string // URL as pasted
	base string // the pasted link without its query
}

// linkRoundTripper answers requests from fixtures keyed by URL, query included
type linkRoundTripper struct {
	bodies map[string][]byte
	run    atomic.Pointer[linkRun]
}

// RoundTrip looks a request up by its exact URL, query included. Only the pasted
// link may also match a fixture keyed without its query. The method and fragment
// are ignored.
func (rt *linkRoundTripper) RoundTrip(req *nethttp.Request) (*nethttp.Response, error) {
	run := rt.run.Load()
	u := *req.URL
	u.Fragment = ""
	u.RawFragment = ""
	key := u.String()
	body, ok := rt.bodies[key]
	if !ok && withoutQuery(key) == run.base {
		body, ok = rt.bodies[withoutQuery(key)]
	}

	rec := httptest.NewRecorder()
	if ok {
		rec.Write(body)
	} else {
		run.t.Errorf("unexpected request %s for the link %s", req.URL, run.link)
		rec.WriteHeader(nethttp.StatusNotFound)
	}
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// withoutQuery returns raw with its query and fragment dropped
func withoutQuery(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""
	return u.String()
}

// linkRoundTrip runs each case's pasted link through Test, FetchTitle and FetchChapters,
// then checks LinkedIndex names its chapter. Test is called directly, so IdentifySite's
// order isn't exercised, but a PlainHTML that declines falls back to resolveSeriesURL as
// IdentifySite does. Each URL serves one answer whatever the method or body; no t.Parallel.
func linkRoundTrip(t *testing.T, newSite func(*Grabber) Site, fixtures map[string]string, cases []linkCase) {
	t.Helper()

	bodies := make(map[string][]byte, len(fixtures))
	for u, name := range fixtures {
		body, err := os.ReadFile("testdata/linked/" + name)
		if err != nil {
			t.Fatal(err)
		}
		bodies[u] = body
	}
	rt := &linkRoundTripper{bodies: bodies}
	mhttp.SetRoundTripper(rt)
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	for _, c := range cases {
		t.Run(c.link, func(t *testing.T) {
			rt.run.Store(&linkRun{t: t, link: c.link, base: withoutQuery(c.link)})
			settings := c.settings
			if settings == nil {
				settings = &Settings{}
			}
			g := &Grabber{URL: c.link, Settings: settings, link: c.link}
			site := newSite(g)

			ok, err := site.Test()
			if !ok && err == nil {
				// IdentifySite's last resort for PlainHTML: a reader page resolves to its series
				if p, isPlain := site.(*PlainHTML); isPlain && p.doc != nil {
					ok = p.resolveSeriesURL()
				}
			}
			if !ok || err != nil {
				t.Fatalf("Test() = %v, %v, want a match", ok, err)
			}
			if _, err := site.FetchTitle(); err != nil {
				t.Fatalf("FetchTitle() error: %v", err)
			}
			chapters, errs := site.FetchChapters()
			if len(errs) > 0 {
				t.Fatalf("FetchChapters() errors: %v", errs)
			}
			if len(chapters) == 0 {
				t.Fatal("FetchChapters() listed no chapters")
			}

			idx, named := LinkedIndex(site, chapters)
			if c.wantID == "" {
				if named || idx >= 0 {
					t.Errorf("LinkedIndex() = %d, %v, want the link to name nothing", idx, named)
				}
				return
			}
			if !named || idx < 0 {
				t.Fatalf("LinkedIndex() = %d, %v: the link names a chapter but none is listed for it, want %s", idx, named, c.wantID)
			}
			r, ok := chapters[idx].(interface{ GetID() string })
			if !ok {
				t.Fatalf("listed chapter %d has no GetID()", idx)
			}
			if got := r.GetID(); got != c.wantID {
				t.Errorf("LinkedIndex() chose %s, want %s", got, c.wantID)
			}
		})
	}
}
