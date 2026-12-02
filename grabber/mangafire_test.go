// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMangafireHid(t *testing.T) {
	cases := []struct {
		url     string
		want    string
		wantErr bool
	}{
		{"https://mangafire.to/title/dkw-one-piece", "dkw", false},
		{"https://mangafire.to/title/dkw-one-piece/chapter/9054304", "dkw", false},
		{"https://mangafire.to/title/l33-narutoo/volume/4wygq", "l33", false},
		{"https://mangafire.to/manga/one-piecee.dkw", "dkw", false}, // legacy format
		{"https://mangafire.to/title/", "", true},
		{"https://mangafire.to/", "", true},
	}

	for _, c := range cases {
		m := Mangafire{Grabber: &Grabber{URL: c.url}}
		got, err := m.hid()
		if (err != nil) != c.wantErr {
			t.Errorf("hid(%q) error = %v, wantErr %v", c.url, err, c.wantErr)
			continue
		}
		if got != c.want {
			t.Errorf("hid(%q) = %q, want %q", c.url, got, c.want)
		}
	}
}

func TestMangafireGroup(t *testing.T) {
	cases := map[string]string{
		"official":   "Official",
		"unofficial": "Unofficial",
		"":           "",
	}
	for in, want := range cases {
		if got := mangafireGroup(in); got != want {
			t.Errorf("mangafireGroup(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMangafireLanguage(t *testing.T) {
	cases := map[string]string{
		"":      "", // no flag: site default untouched
		" ALL ": "all",
		"br":    "pt-br",
		"MX":    "es-la",
		"es":    "es",
		"ca":    "ca", // no fixed list: the title's own check refuses it
		"PT-BR": "pt-br",
		"jp":    "ja",
		" en ":  "en",
		"es_la": "es-la",
	}
	for in, want := range cases {
		if got := mangafireLanguage(in); got != want {
			t.Errorf("mangafireLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMangafireResolveSeriesURL(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		wanted string
		// reader and id are what the link named, "" for a series URL
		reader string
		id     string
		// linked is the Chapter.ID of the release the link names, "" for none
		linked string
	}{
		{
			name:   "chapter URL resolves to series URL",
			input:  "https://mangafire.to/title/dkw-one-piece/chapter/72rrz1",
			wanted: "https://mangafire.to/title/dkw-one-piece",
			reader: "chapter",
			id:     "72rrz1",
			linked: "72rrz1",
		},
		{
			name:   "volume URL resolves to series URL and names its release",
			input:  "https://mangafire.to/title/l33-narutoo/volume/4wygq",
			wanted: "https://mangafire.to/title/l33-narutoo",
			reader: "volume",
			id:     "4wygq",
			linked: "volume-4wygq",
		},
		{
			// nothing says which volume, so it lists the chapters
			name:   "volume URL without an id",
			input:  "https://mangafire.to/title/l33-narutoo/volume/",
			wanted: "https://mangafire.to/title/l33-narutoo",
			reader: "volume",
		},
		{
			name:   "www. prefix preserved",
			input:  "https://www.mangafire.to/title/dkw-one-piece/chapter/72rrz1",
			wanted: "https://www.mangafire.to/title/dkw-one-piece",
			reader: "chapter",
			id:     "72rrz1",
			linked: "72rrz1",
		},
		{
			name:   "www, case, reader and id case, query and fragment",
			input:  "https://WWW.MangaFire.to/title/l33-narutoo/Chapter/72RRZ1?page=2#top",
			wanted: "https://WWW.MangaFire.to/title/l33-narutoo",
			reader: "chapter",
			id:     "72rrz1",
			linked: "72rrz1",
		},
		{
			name:   "legacy /manga/ format",
			input:  "https://mangafire.to/manga/one-piecee.dkw/chapter/72rrz1",
			wanted: "https://mangafire.to/manga/one-piecee.dkw",
			reader: "chapter",
			id:     "72rrz1",
			linked: "72rrz1",
		},
		{
			name:   "series URL unchanged",
			input:  "https://mangafire.to/title/dkw-one-piece",
			wanted: "https://mangafire.to/title/dkw-one-piece",
		},
		{
			name:   "series URL with query unchanged",
			input:  "https://mangafire.to/title/dkw-one-piece?lang=en",
			wanted: "https://mangafire.to/title/dkw-one-piece?lang=en",
		},
		{
			name:   "unrelated path unchanged",
			input:  "https://mangafire.to/",
			wanted: "https://mangafire.to/",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := &Mangafire{Grabber: &Grabber{URL: c.input, link: c.input}}
			m.resolveSeriesURL()
			if m.URL != c.wanted {
				t.Errorf("URL = %q, want %q", m.URL, c.wanted)
			}
			if m.linkReader != c.reader || m.linkID != c.id {
				t.Errorf("link = %q %q, want %q %q", m.linkReader, m.linkID, c.reader, c.id)
			}
			if got := m.LinkedID(); got != c.linked {
				t.Errorf("LinkedID() = %q, want %q", got, c.linked)
			}
			// a second resolve, as load makes after LinkedID, keeps what the
			// link named although the URL is the series' now
			m.resolveSeriesURL()
			if m.URL != c.wanted || m.linkReader != c.reader || m.linkID != c.id {
				t.Errorf("second resolve gave %q %q %q, want %q %q %q", m.URL, m.linkReader, m.linkID, c.wanted, c.reader, c.id)
			}
			// what load asks the title's API with
			if c.input != "https://mangafire.to/" {
				if hid, err := m.hid(); err != nil || hid == "" {
					t.Errorf("hid() = %q, %v after resolving", hid, err)
				}
			}
		})
	}
}

// LinkedID can be read before the title and chapters are fetched, from the link
// as pasted
func TestMangafireLinkedIDBeforeLoad(t *testing.T) {
	cases := map[string]string{
		"https://mangafire.to/title/l33-narutoo/volume/4wygq":     "volume-4wygq",
		"https://mangafire.to/title/dkw-one-piece/chapter/72rrz1": "72rrz1",
		"https://mangafire.to/title/dkw-one-piece":                "",
	}
	for url, want := range cases {
		m := &Mangafire{Grabber: &Grabber{URL: url, link: url}}
		if got := m.LinkedID(); got != want {
			t.Errorf("LinkedID(%s) = %q, want %q", url, got, want)
		}
	}
}

func TestMangafirePagesPath(t *testing.T) {
	cases := []struct {
		chapter MangafireChapter
		want    string
	}{
		{MangafireChapter{Id: "72rrz1"}, "/api/v2/chapters/72rrz1"},
		{MangafireChapter{Id: "72rrz1", reader: mangafireChapter}, "/api/v2/chapters/72rrz1"},
		{MangafireChapter{Id: "4wygq", reader: mangafireVolume}, "/api/v2/volumes/4wygq"},
	}
	for _, c := range cases {
		if got := c.chapter.pagesPath(); got != c.want {
			t.Errorf("pagesPath() = %q, want %q", got, c.want)
		}
	}
}

func TestMangafireVolumeNumber(t *testing.T) {
	cases := map[float64]int{1: 1, 72: 72, 0: 0, -1: 0, 10.5: 0}
	for in, want := range cases {
		if got := mangafireVolumeNumber(in); got != want {
			t.Errorf("mangafireVolumeNumber(%v) = %d, want %d", in, got, want)
		}
	}
}

// mangafireFlowNow is the instant the flow site checks every vrf at
var mangafireFlowNow = time.Unix(1795997774, 0)

// mangafireFlowSite serves the fixtures through the API's signing: it checks
// each call's vrf the way the site does, seals every body as X-Enc, and records
// the path and query of each call with the vrf left out
type mangafireFlowSite struct {
	srv   *httptest.Server
	mu    sync.Mutex
	calls []string
}

func newMangafireFlowSite(t *testing.T) *mangafireFlowSite {
	t.Helper()
	hmacKey := mangafireTestBytes(t, mangafireTestHMAC)
	aesKey := mangafireTestBytes(t, mangafireTestAES)
	f := &mangafireFlowSite{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/json" {
			http.Error(w, "not json", http.StatusNotAcceptable)
			return
		}
		var vrf string
		var kept []string
		for _, p := range strings.Split(r.URL.RawQuery, "&") {
			if v, ok := strings.CutPrefix(p, "vrf="); ok {
				vrf = v
			} else if p != "" {
				kept = append(kept, p)
			}
		}
		pathQuery := r.URL.Path
		if len(kept) > 0 {
			pathQuery += "?" + strings.Join(kept, "&")
		}
		f.mu.Lock()
		f.calls = append(f.calls, pathQuery)
		f.mu.Unlock()
		if vrf != mangafireVRF(hmacKey, "lj9", pathQuery, mangafireFlowNow) {
			http.Error(w, "bad vrf", http.StatusForbidden)
			return
		}
		body, ok := mangafireFlowRoute(t, r.URL.Path, r.URL.Query())
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Enc", "1")
		w.Write(mangafireSeal(t, aesKey, []byte(body), false))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// queries returns the calls the site has served so far
func (f *mangafireFlowSite) queries() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// mangafireFlowRoute is the body the site answers a path and query with, false
// for a call the fixtures don't cover
func mangafireFlowRoute(t *testing.T, path string, q url.Values) (string, bool) {
	t.Helper()
	fixture := func(name string) string {
		b, err := os.ReadFile("testdata/mangafire/" + name)
		if err != nil {
			t.Errorf("reading fixture: %v", err)
		}
		return string(b)
	}

	switch path {
	case "/api/v2/titles/dkw":
		return fixture("title-dkw.json"), true
	case "/api/v2/titles/dkw/chapters":
		switch q.Get("language") {
		case "es":
			return fixture("chapters-dkw-es.json"), true
		case "", "en", "all":
			if q.Get("page") == "2" {
				return fixture("chapters-dkw-en-p2.json"), true
			}
			return fixture("chapters-dkw-en-p1.json"), true
		}
	case "/api/v2/titles/l33":
		return `{"data":{"id":"l33","title":"Naruto","languages":["en","es","es-la","fr","ja","pt-br"]}}`, true
	case "/api/v2/titles/l33/volumes":
		if lang := q.Get("language"); lang == "" || lang == "en" {
			return fixture("volumes-l33-en.json"), true
		}
	case "/api/v2/volumes/4wygq":
		return fixture("volume-4wygq.json"), true
	case "/api/v2/chapters/72rrz1":
		return fixture("chapter-72rrz1.json"), true
	case "/api/v2/chapters/9drzqmp":
		return `{"data":{"id":"9drzqmp","language":"es","pages":{"items":[]}}}`, true
	}
	return "", false
}

// mangafireFlowGrabber is a Mangafire for rawURL and language whose calls go to
// the flow site, with its keys harvested by a fake page
func mangafireFlowGrabber(t *testing.T, f *mangafireFlowSite, rawURL, language string) *Mangafire {
	t.Helper()
	hmacKey := mangafireTestBytes(t, mangafireTestHMAC)
	aesKey := mangafireTestBytes(t, mangafireTestAES)
	m := NewMangafire(&Grabber{URL: rawURL, Settings: &Settings{Language: language}, link: rawURL})
	m.api = &mangafireAPI{
		base:    f.srv.URL,
		page:    mangafireBase + "/title/dkw-one-piece",
		harvest: func(string) (string, error) { return mangafireTestPage(hmacKey, aesKey), nil },
		now:     func() time.Time { return mangafireFlowNow },
	}
	return m
}

// mangafireCalled reports whether a call with the language code was made
func mangafireCalled(calls []string, code string) bool {
	return slices.ContainsFunc(calls, func(c string) bool {
		return strings.Contains(c, "&language="+code)
	})
}

// mangafireAnyLanguage reports whether any call carried a language parameter
func mangafireAnyLanguage(calls []string) bool {
	return slices.ContainsFunc(calls, func(c string) bool {
		return strings.Contains(c, "language=")
	})
}

func TestMangafireFlowSeriesLink(t *testing.T) {
	site := newMangafireFlowSite(t)
	m := mangafireFlowGrabber(t, site, "https://mangafire.to/title/dkw-one-piece", "")

	title, err := m.FetchTitle()
	if err != nil || title != "One Piece" {
		t.Fatalf("FetchTitle() = %q, %v; want One Piece", title, err)
	}
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors = %v", errs)
	}

	want := []struct {
		number float64
		id     string
		group  string
	}{
		{1200, "y4y65z1", "Official"},
		{1200, "2x0yqpn", "Unofficial"},
		{1199, "1k0zver", "Official"},
		{1199, "3w0z0nz", "Unofficial"},
		{1198, "50v37xo", "Official"},
	}
	if len(chapters) != len(want) {
		t.Fatalf("got %d chapters, want %d", len(chapters), len(want))
	}
	for i, w := range want {
		c := chapters[i].(*MangafireChapter)
		if c.Number != w.number || c.ID != w.id || c.Group != w.group || c.Volume != 117 {
			t.Errorf("chapter %d = number %v id %q group %q volume %d; want %v %q %q 117",
				i, c.Number, c.ID, c.Group, c.Volume, w.number, w.id, w.group)
		}
	}

	opts := m.LanguageOptions()
	if want := []string{"en", "es", "es-la", "fr", "ja", "pt-br"}; !reflect.DeepEqual(opts.Values, want) || !opts.All || opts.Current != "en" {
		t.Errorf("LanguageOptions() = %+v, want %v, All, Current en", opts, want)
	}

	calls := site.queries()
	if mangafireAnyLanguage(calls) {
		t.Errorf("a call carried a language parameter: %v", calls)
	}
	pages := 0
	for _, c := range calls {
		if strings.Contains(c, "/api/v2/titles/dkw/chapters") && strings.Contains(c, "page=2") {
			pages++
		}
	}
	if pages != 1 {
		t.Errorf("chapter list page 2 fetched %d times, want 1 (calls %v)", pages, calls)
	}
}

func TestMangafireFlowLanguage(t *testing.T) {
	t.Run("es sends language=es", func(t *testing.T) {
		site := newMangafireFlowSite(t)
		m := mangafireFlowGrabber(t, site, "https://mangafire.to/title/dkw-one-piece", "es")
		chapters, errs := m.FetchChapters()
		if len(errs) > 0 || len(chapters) != 3 {
			t.Fatalf("FetchChapters() = %d chapters, errors %v; want 3", len(chapters), errs)
		}
		if !mangafireCalled(site.queries(), "es") {
			t.Errorf("no call with language=es: %v", site.queries())
		}
	})

	t.Run("ca is an unavailable language", func(t *testing.T) {
		site := newMangafireFlowSite(t)
		m := mangafireFlowGrabber(t, site, "https://mangafire.to/title/dkw-one-piece", "ca")
		_, err := m.FetchTitle()
		var unavailable *UnavailableFilterError
		if !errors.As(err, &unavailable) || unavailable.Value != "ca" {
			t.Fatalf("FetchTitle() error = %v, want an UnavailableFilterError for ca", err)
		}
		if _, errs := m.FetchChapters(); len(errs) != 1 || !errors.As(errs[0], &unavailable) {
			t.Errorf("FetchChapters() errors = %v, want the same error", errs)
		}
	})

	t.Run("all sends language=all", func(t *testing.T) {
		site := newMangafireFlowSite(t)
		m := mangafireFlowGrabber(t, site, "https://mangafire.to/title/dkw-one-piece", "all")
		chapters, errs := m.FetchChapters()
		if len(errs) > 0 || len(chapters) != 5 {
			t.Fatalf("FetchChapters() = %d chapters, errors %v; want 5", len(chapters), errs)
		}
		if !mangafireCalled(site.queries(), "all") {
			t.Errorf("no call with language=all: %v", site.queries())
		}
	})
}

func TestMangafireFlowChapterLink(t *testing.T) {
	t.Run("the link's language is the listing's default", func(t *testing.T) {
		site := newMangafireFlowSite(t)
		m := mangafireFlowGrabber(t, site, "https://mangafire.to/title/dkw-one-piece/chapter/9drzqmp", "")
		chapters, errs := m.FetchChapters()
		if len(errs) > 0 || len(chapters) != 3 {
			t.Fatalf("FetchChapters() = %d chapters, errors %v; want 3", len(chapters), errs)
		}
		if !mangafireCalled(site.queries(), "es") {
			t.Errorf("no call with language=es: %v", site.queries())
		}
		if got := m.LanguageOptions().Current; got != "es" {
			t.Errorf("Current = %q, want es", got)
		}
		if index, named := LinkedIndex(m, chapters); index != 0 || !named {
			t.Errorf("LinkedIndex() = %d, %v; want 0, true", index, named)
		}
	})

	t.Run("an unknown id keeps the default listing", func(t *testing.T) {
		site := newMangafireFlowSite(t)
		m := mangafireFlowGrabber(t, site, "https://mangafire.to/title/dkw-one-piece/chapter/123", "")
		chapters, errs := m.FetchChapters()
		if len(errs) > 0 || len(chapters) != 5 {
			t.Fatalf("FetchChapters() = %d chapters, errors %v; want 5", len(chapters), errs)
		}
		if mangafireAnyLanguage(site.queries()) {
			t.Errorf("a call carried a language parameter: %v", site.queries())
		}
		if got := m.LanguageOptions().Current; got != "en" {
			t.Errorf("Current = %q, want en", got)
		}
		if index, named := LinkedIndex(m, chapters); index != -1 || !named {
			t.Errorf("LinkedIndex() = %d, %v; want -1, true", index, named)
		}
	})
}

func TestMangafireFlowVolumeLink(t *testing.T) {
	site := newMangafireFlowSite(t)
	m := mangafireFlowGrabber(t, site, "https://mangafire.to/title/l33-narutoo/volume/4wygq", "")

	chapters, errs := m.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors = %v", errs)
	}
	if len(chapters) != 3 {
		t.Fatalf("got %d volumes, want 3", len(chapters))
	}
	if !mangafireCalled(site.queries(), "en") {
		t.Errorf("no call with language=en: %v", site.queries())
	}
	for _, c := range chapters {
		if style := c.(*MangafireChapter).Label.Style; style != LabelVolume {
			t.Errorf("volume %q has label style %v, want LabelVolume", c.GetTitle(), style)
		}
	}

	index, named := LinkedIndex(m, chapters)
	if index != 0 || !named {
		t.Fatalf("LinkedIndex() = %d, %v; want 0, true", index, named)
	}
	if id := chapters[index].(*MangafireChapter).ID; id != "volume-4wygq" {
		t.Errorf("linked release ID = %q, want volume-4wygq", id)
	}

	chapter, err := m.FetchChapter(chapters[index])
	if err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}
	if len(chapter.Pages) != 3 {
		t.Errorf("volume has %d pages, want 3", len(chapter.Pages))
	}
}

func TestMangafireFlowFetchChapter(t *testing.T) {
	site := newMangafireFlowSite(t)
	m := mangafireFlowGrabber(t, site, "https://mangafire.to/title/dkw-one-piece", "")

	listed := &MangafireChapter{
		Chapter: Chapter{Number: 1050, Title: "Honor", Language: "en", ID: "72rrz1", Volume: 104, Label: Label{Style: LabelNumbered}},
		Id:      "72rrz1",
	}
	listed.SetGroups(mangafireGroup("unofficial"))

	chapter, err := m.FetchChapter(listed)
	if err != nil {
		t.Fatalf("FetchChapter() error = %v", err)
	}
	if len(chapter.Pages) != 15 {
		t.Errorf("got %d pages, want 15", len(chapter.Pages))
	}
	if chapter.ID != "72rrz1" || chapter.Group != "Unofficial" || chapter.Volume != 104 {
		t.Errorf("chapter ID %q group %q volume %d, want 72rrz1 Unofficial 104", chapter.ID, chapter.Group, chapter.Volume)
	}
}
