// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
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

func TestDoujinDesuTest(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://doujin.desu.xxx/manga/the-wicked-shaman", true},
		{"https://www.doujin.desu.xxx/manga/the-wicked-shaman", true},
		{"https://doujin.desu.xxx/reader/8303aac8-4394-4783-9a66-0dde2529c0c8", true},
		{"https://DOUJIN.DESU.XXX/reader/abc-123?page=2", true},
		{"https://doujin.desu.xxx/browse", false},
		{"https://doujin.desu.xxx/", false},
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

	// Invalid hex should fail cleanly.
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
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"_enc_resp_": testDoujinDesuEncrypt(raw, bucket),
		})
	}))
	defer srv.Close()

	d := NewDoujinDesu(&Grabber{
		URL:      srv.URL + "/reader/8303aac8-4394-4783-9a66-0dde2529c0c8",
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
	if len(chapters) != 2 {
		t.Fatalf("FetchChapters() returned %d items, want 2 (honeypot filtered)", len(chapters))
	}

	chExtra := chapters[0].(*DoujinDesuChapter)
	if chExtra.GetNumber() != 1.5 || chExtra.GetTitle() != "Extra Story" {
		t.Errorf("chapter[0] = (num=%v, title=%q), want (1.5, %q)", chExtra.GetNumber(), chExtra.GetTitle(), "Extra Story")
	}

	ch1 := chapters[1].(*DoujinDesuChapter)
	if ch1.GetNumber() != 1 || ch1.ID != "8303aac8-4394-4783-9a66-0dde2529c0c8" {
		t.Errorf("chapter[1] = (num=%v, ID=%q), want (1, 8303...)", ch1.GetNumber(), ch1.ID)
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

func TestDoujinDesuRejectsHoneypotSeries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":          "trap-series",
			"title":       "Trap Series",
			"slug":        "trap-series",
			"is_honeypot": true,
			"chapters":    []any{},
		})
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

func TestDoujinDesuPlainJSONFallback(t *testing.T) {
	raw := []byte(`{"id":"1","title":"Plain Title","slug":"plain-title","chapters":[]}`)
	var got doujinDesuManga
	if err := doujinDesuDecodeBody(raw, &got); err != nil {
		t.Fatalf("doujinDesuDecodeBody() error: %v", err)
	}
	if got.Title != "Plain Title" || got.Slug != "plain-title" {
		t.Errorf("got = %+v, want Plain Title / plain-title", got)
	}
}
