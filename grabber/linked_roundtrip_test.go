// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"testing"

	mhttp "github.com/elboletaire/manga-downloader/http"
)

// linkCase is a pasted link and the listed Chapter.ID it must land on
type linkCase struct {
	link   string // URL as pasted
	wantID string // listed Chapter.ID it must land on; "" = names nothing
}

// linkRoundTripper answers requests from fixtures keyed by URL, query included
type linkRoundTripper struct {
	t      *testing.T
	bodies map[string][]byte
}

// RoundTrip looks a request up by its exact URL, then without its query; the
// method and fragment are ignored
func (rt linkRoundTripper) RoundTrip(req *nethttp.Request) (*nethttp.Response, error) {
	u := *req.URL
	u.Fragment = ""
	u.RawFragment = ""
	body, ok := rt.bodies[u.String()]
	if !ok {
		u.RawQuery = ""
		body, ok = rt.bodies[u.String()]
	}

	rec := httptest.NewRecorder()
	if ok {
		rec.Write(body)
	} else {
		rt.t.Errorf("unexpected request %s", req.URL)
		rec.WriteHeader(nethttp.StatusNotFound)
	}
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// linkRoundTrip runs each case's pasted link through the site's Test, FetchTitle
// and FetchChapters, then checks LinkedIndex names the wantID listed. fixtures
// maps a URL to a file under testdata/linked/, read up front. It installs a
// global round tripper, so the callers must not use t.Parallel.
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
	mhttp.SetRoundTripper(linkRoundTripper{t: t, bodies: bodies})
	t.Cleanup(func() { mhttp.SetRoundTripper(nil) })

	for _, c := range cases {
		t.Run(c.link, func(t *testing.T) {
			g := &Grabber{URL: c.link, Settings: &Settings{}, link: c.link}
			site := newSite(g)

			if ok, err := site.Test(); !ok || err != nil {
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
