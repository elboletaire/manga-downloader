// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func testDoujinDesuEncrypt(payload []byte, bucket int64) string {
	encoded := url.PathEscape(string(payload))
	key := doujinDesuKey(bucket)
	klen := len(key)

	out := make([]byte, len(encoded))
	l := 42
	for m := 0; m < len(encoded); m++ {
		v := encoded[m]
		f := int(key[m%klen])
		g := (int(v) ^ f ^ (m * 13) ^ l) & 0xff
		out[m] = byte(g)
		l = (l + int(g)) % 256
	}
	return hex.EncodeToString(out)
}

func testDoujinDesuEnvelope(t *testing.T, payload any, bucket int64) map[string]string {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Error(err)
		return nil
	}
	return map[string]string{
		"_enc_resp_": testDoujinDesuEncrypt(raw, bucket),
	}
}

func TestDoujinDesuTest(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://doujin.desu.xxx/manga/the-wicked-shaman", true},
		{"https://www.doujin.desu.xxx/manga/the-wicked-shaman", true},
		{"https://doujin.desu.xxx/Manga/the-wicked-shaman", true},
		{"https://doujin.desu.xxx/manga/caf%C3%A9", true},
		{"https://doujin.desu.xxx/reader/8303aac8-4394-4783-9a66-0dde2529c0c8", true},
		{"https://DOUJIN.DESU.XXX/reader/abc-123?from=/manga/other", true},
		{"https://doujin.desu.xxx/manga/a/extra", false},
		{"https://doujin.desu.xxx/browse", false},
		{"https://doujin.desu.xxx/", false},
		{"https://sub.doujin.desu.xxx/manga/the-wicked-shaman", false},
		{"https://other.example.com/manga/the-wicked-shaman", false},
	}

	for _, tc := range cases {
		d := NewDoujinDesu(&Grabber{URL: tc.url, Settings: &Settings{}})
		got, err := d.Test()
		if err != nil {
			t.Fatalf("Test(%q) unexpected error: %v", tc.url, err)
		}
		if got != tc.want {
			t.Errorf("Test(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestDoujinDesuDecryptRoundTrip(t *testing.T) {
	fixed := time.UnixMilli(1795957200000) // exact hour boundary
	bucket := fixed.UnixMilli() / doujinDesuBucketMs
	plain := []byte(`{"title":"Halo + Dunia! ♥ 100% OK","slug":"halo-dunia"}`)

	for _, offset := range []int64{0, -1, 1} {
		enc := testDoujinDesuEncrypt(plain, bucket+offset)
		got, err := doujinDesuDecrypt(enc, fixed)
		if err != nil {
			t.Fatalf("offset %d: unexpected error: %v", offset, err)
		}
		if string(got) != string(plain) {
			t.Errorf("offset %d: got %s, want %s", offset, got, plain)
		}
	}

	// Out-of-window bucket (+2h) should fail.
	encOld := testDoujinDesuEncrypt(plain, bucket+2)
	if _, err := doujinDesuDecrypt(encOld, fixed); err == nil {
		t.Errorf("expected out-of-window bucket (+2h) to fail")
	}

	// Invalid hex and empty payload should fail cleanly.
	if _, err := doujinDesuDecrypt("zzzz", fixed); err == nil {
		t.Errorf("expected invalid hex to fail")
	}
	if _, err := doujinDesuDecrypt("", fixed); err == nil {
		t.Errorf("expected empty payload to fail")
	}
}

func TestDoujinDesuResolveSeriesURLAndFetch(t *testing.T) {
	fixed := time.UnixMilli(1795957200000)
	prevNow := doujinDesuNow
	doujinDesuNow = func() time.Time { return fixed }
	t.Cleanup(func() { doujinDesuNow = prevNow })

	bucket := fixed.UnixMilli() / doujinDesuBucketMs

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-App-Secret"); got != doujinDesuAppSecret {
			t.Errorf("X-App-Secret = %q, want %q", got, doujinDesuAppSecret)
		}
		w.Header().Set("Content-Type", "application/json")

		var payload any
		switch r.URL.Path {
		case "/api/chapters/8303aac8-4394-4783-9a66-0dde2529c0c8":
			payload = map[string]any{
				"id":         "8303aac8-4394-4783-9a66-0dde2529c0c8",
				"manga_slug": "the-wicked-shaman",
				"content_urls": []string{
					"https://amz-ch.desu.pics/ch/p1.webp",
					"",
					"  https://amz-ch.desu.pics/ch/p2.webp  ",
				},
			}
		case "/api/manga/the-wicked-shaman":
			payload = map[string]any{
				"id":    "ca059f9d-2fc8-4994-a057-a37ff99b8fde",
				"title": "The Wicked Shaman \n ",
				"slug":  "the-wicked-shaman",
				"chapters": []map[string]any{
					{
						"id":             "trap-1",
						"chapter_number": 99,
						"title":          "Trap",
						"is_honeypot":    true,
					},
					{
						"id":             "chap-oneshot",
						"chapter_number": "Oneshot",
						"title":          "",
					},
					{
						"id":             "chap-null",
						"chapter_number": nil,
						"title":          "Special Episode",
					},
					{
						"id":             "chap-1-5",
						"chapter_number": 1.5,
						"title":          "Extra Story",
					},
					{
						"id":             "8303aac8-4394-4783-9a66-0dde2529c0c8",
						"chapter_number": 1,
						"title":          "The Wicked Shaman Chapter 1",
					},
				},
			}
		default:
			http.NotFound(w, r)
			return
		}

		raw, err := json.Marshal(payload)
		if err != nil {
			t.Error(err)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"_enc_resp_": testDoujinDesuEncrypt(raw, bucket),
		})
	}))
	defer srv.Close()

	d := NewDoujinDesu(&Grabber{
		URL:      srv.URL + "/reader/8303aac8-4394-4783-9a66-0dde2529c0c8?from=/manga/other",
		Settings: &Settings{},
	})

	title, err := d.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error: %v", err)
	}
	if title != "The Wicked Shaman" {
		t.Errorf("FetchTitle() = %q, want %q", title, "The Wicked Shaman")
	}
	wantSeriesURL := srv.URL + "/manga/the-wicked-shaman"
	if d.URL != wantSeriesURL {
		t.Errorf("resolved URL = %q, want %q", d.URL, wantSeriesURL)
	}

	chapters, errs := d.FetchChapters()
	if len(errs) > 0 {
		t.Fatalf("FetchChapters() errors: %v", errs)
	}
	if len(chapters) != 4 {
		t.Fatalf("FetchChapters() returned %d items, want 4 (honeypot filtered)", len(chapters))
	}

	oneshot := chapters[0].(*DoujinDesuChapter)
	if !Unnumbered(oneshot) || oneshot.GetTitle() != "Oneshot" || ChapterLabel(oneshot) != "Oneshot" {
		t.Errorf("oneshot = (unnumbered=%v, title=%q, label=%q)", Unnumbered(oneshot), oneshot.GetTitle(), ChapterLabel(oneshot))
	}

	nullNum := chapters[1].(*DoujinDesuChapter)
	if !Unnumbered(nullNum) || nullNum.GetTitle() != "Special Episode" {
		t.Errorf("null chapter = (unnumbered=%v, title=%q)", Unnumbered(nullNum), nullNum.GetTitle())
	}

	chExtra := chapters[2].(*DoujinDesuChapter)
	if Unnumbered(chExtra) || chExtra.GetNumber() != 1.5 || chExtra.GetTitle() != "Extra Story" {
		t.Errorf("chapter[2] = (unnumbered=%v, num=%v, title=%q)", Unnumbered(chExtra), chExtra.GetNumber(), chExtra.GetTitle())
	}

	ch1 := chapters[3].(*DoujinDesuChapter)
	if ch1.GetNumber() != 1 || ch1.ID != "8303aac8-4394-4783-9a66-0dde2529c0c8" {
		t.Errorf("chapter[3] = (num=%v, ID=%q), want (1, 8303...)", ch1.GetNumber(), ch1.ID)
	}

	fetched, err := d.FetchChapter(ch1)
	if err != nil {
		t.Fatalf("FetchChapter() error: %v", err)
	}
	if fetched.PagesCount != 2 || len(fetched.Pages) != 2 {
		t.Fatalf("fetched PagesCount=%d len=%d, want 2", fetched.PagesCount, len(fetched.Pages))
	}
	if fetched.Pages[0].URL != "https://amz-ch.desu.pics/ch/p1.webp" || fetched.Pages[1].URL != "https://amz-ch.desu.pics/ch/p2.webp" {
		t.Errorf("unexpected page URLs: %+v", fetched.Pages)
	}
	if fetched.Pages[0].Number != 1 || fetched.Pages[1].Number != 2 {
		t.Errorf("unexpected page numbers: %+v", fetched.Pages)
	}
	if ChapterLabel(fetched) != "The Wicked Shaman Chapter 1" {
		t.Errorf("ChapterLabel = %q, want %q", ChapterLabel(fetched), "The Wicked Shaman Chapter 1")
	}
}

func TestDoujinDesuEscapedSlug(t *testing.T) {
	fixed := time.UnixMilli(1795957200000)
	prevNow := doujinDesuNow
	doujinDesuNow = func() time.Time { return fixed }
	t.Cleanup(func() { doujinDesuNow = prevNow })

	bucket := fixed.UnixMilli() / doujinDesuBucketMs
	var gotEscapedPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEscapedPath = r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(testDoujinDesuEnvelope(t, map[string]any{
			"id":       "id-cafe",
			"title":    "Café",
			"slug":     "café",
			"chapters": []any{},
		}, bucket))
	}))
	defer srv.Close()

	d := NewDoujinDesu(&Grabber{
		URL:      srv.URL + "/manga/caf%C3%A9",
		Settings: &Settings{},
	})

	title, err := d.FetchTitle()
	if err != nil {
		t.Fatalf("FetchTitle() error: %v", err)
	}
	if title != "Café" {
		t.Errorf("FetchTitle() = %q, want %q", title, "Café")
	}
	if gotEscapedPath != "/api/manga/caf%C3%A9" {
		t.Errorf("request EscapedPath = %q, want /api/manga/caf%%C3%%A9", gotEscapedPath)
	}
}

func TestDoujinDesuRejectsHoneypotSeries(t *testing.T) {
	fixed := time.UnixMilli(1795957200000)
	prevNow := doujinDesuNow
	doujinDesuNow = func() time.Time { return fixed }
	t.Cleanup(func() { doujinDesuNow = prevNow })

	bucket := fixed.UnixMilli() / doujinDesuBucketMs

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(testDoujinDesuEnvelope(t, map[string]any{
			"id":          "trap-series",
			"title":       "Trap Series",
			"slug":        "trap-series",
			"is_honeypot": true,
			"chapters":    []any{},
		}, bucket))
	}))
	defer srv.Close()

	d := NewDoujinDesu(&Grabber{
		URL:      srv.URL + "/manga/trap-series",
		Settings: &Settings{},
	})

	chapters, errs := d.FetchChapters()
	if len(errs) == 0 {
		t.Fatalf("expected error for honeypot series, got none (chapters=%d)", len(chapters))
	}
	if len(chapters) != 0 {
		t.Errorf("expected 0 chapters for honeypot series, got %d", len(chapters))
	}
}

func TestDoujinDesuRejectsHoneypotChapterDetail(t *testing.T) {
	fixed := time.UnixMilli(1795957200000)
	prevNow := doujinDesuNow
	doujinDesuNow = func() time.Time { return fixed }
	t.Cleanup(func() { doujinDesuNow = prevNow })

	bucket := fixed.UnixMilli() / doujinDesuBucketMs
	mangaRequested := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/manga/") {
			mangaRequested = true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(testDoujinDesuEnvelope(t, map[string]any{
			"id":           "trap-chap",
			"manga_slug":   "some-series",
			"is_honeypot":  true,
			"content_urls": []string{"https://amz-ch.desu.pics/trap.webp"},
		}, bucket))
	}))
	defer srv.Close()

	d := NewDoujinDesu(&Grabber{
		URL:      srv.URL + "/reader/trap-chap",
		Settings: &Settings{},
	})

	chapters, errs := d.FetchChapters()
	if len(errs) == 0 {
		t.Fatalf("expected error for honeypot reader link, got none (chapters=%d)", len(chapters))
	}
	if len(chapters) != 0 {
		t.Errorf("expected 0 chapters for honeypot reader link, got %d", len(chapters))
	}
	if mangaRequested {
		t.Errorf("expected honeypot reader link to be refused before fetching /api/manga/*")
	}
}

func TestDoujinDesuFailClosed(t *testing.T) {
	fixed := time.UnixMilli(1795957200000)
	prevNow := doujinDesuNow
	doujinDesuNow = func() time.Time { return fixed }
	t.Cleanup(func() { doujinDesuNow = prevNow })

	bucket := fixed.UnixMilli() / doujinDesuBucketMs

	t.Run("missing _enc_resp_ with error", func(t *testing.T) {
		var got doujinDesuManga
		err := doujinDesuDecodeBody([]byte(`{"error":"blocked"}`), &got)
		if err == nil || !strings.Contains(err.Error(), "blocked") {
			t.Fatalf("err = %v, want error containing \"blocked\"", err)
		}
	})

	t.Run("missing _enc_resp_ empty object", func(t *testing.T) {
		var got doujinDesuManga
		if err := doujinDesuDecodeBody([]byte(`{}`), &got); err == nil {
			t.Fatalf("expected error for unencrypted empty JSON object")
		}
	})

	t.Run("incomplete encrypted manga not cached", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(testDoujinDesuEnvelope(t, map[string]any{}, bucket))
		}))
		defer srv.Close()

		d := NewDoujinDesu(&Grabber{
			URL:      srv.URL + "/manga/broken",
			Settings: &Settings{},
		})

		if _, err := d.FetchTitle(); err == nil {
			t.Fatalf("FetchTitle() expected error for incomplete payload")
		}
		if _, errs := d.FetchChapters(); len(errs) == 0 {
			t.Fatalf("FetchChapters() expected error on repeated call (must not cache empty series)")
		}
	})
}

func TestDoujinDesuLinkedID(t *testing.T) {
	const id = "0b8c3f1e-2d4a-4e5b-9f6a-7c8d9e0f1a2b"
	cases := map[string]string{
		"https://doujin.desu.xxx/reader/" + id:                id,
		"https://doujin.desu.xxx/reader/" + id + "/":          id,
		"https://www.doujin.desu.xxx/reader/" + id + "?x=1#p": id,
		"https://doujin.desu.xxx/manga/some-slug":             "",
		"https://doujin.desu.xxx/manga/some-slug/":            "",
		"https://doujin.desu.xxx/":                            "",
	}
	for link, want := range cases {
		d := &DoujinDesu{Grabber: &Grabber{URL: link, link: link}}
		if got := d.LinkedID(); got != want {
			t.Errorf("LinkedID(%s) = %q, want %q", link, got, want)
		}
	}
}
