// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	mhttp "github.com/elboletaire/manga-downloader/http"
)

// the keys the live site used for chapter 72rrz1's recorded responses
const (
	mangafireTestHMAC = "19e58b3c97a8a439003059fac3d8add7669f28ef2b2626857139dce71c9016b5"
	mangafireTestAES  = "1e098f54cdb59bbe1a2f9e9d83c65ad717d6ac68cbd2c5047b0681c928590e9d"
)

func mangafireTestBytes(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("bad hex %q: %v", s, err)
	}
	return b
}

// mangafireSeal encrypts plain the way an X-Enc body is sent: a fixed nonce,
// then AES-GCM, optionally over a deflate stream.
func mangafireSeal(t *testing.T, key, plain []byte, deflate bool) []byte {
	t.Helper()
	if deflate {
		var buf bytes.Buffer
		w, err := flate.NewWriter(&buf, flate.DefaultCompression)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(plain); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		plain = buf.Bytes()
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := []byte("mangafire-iv")
	return append(nonce, gcm.Seal(nil, nonce, plain, nil)...)
}

func TestMangafireVRF(t *testing.T) {
	real := mangafireTestBytes(t, mangafireTestHMAC)
	synthetic := make([]byte, 32)
	for i := range synthetic {
		synthetic[i] = byte(i)
	}

	cases := []struct {
		name      string
		key       []byte
		prefix    string
		pathQuery string
		unix      int64
		want      string
	}{
		{"real titles", real, "lj9", "/api/v2/titles/dkw", 1795997774, "lj9.1s5o1.eJaaChl4ZgbHiuft"},
		{"real me", real, "lj9", "/api/v2/me", 1795997774, "lj9.1s5o1.m1nzRGFz5w9Jc7LI"},
		{"synthetic chapters", synthetic, "mfv2", "/api/v2/titles/dkw/chapters?order=desc&page=1&limit=200&with_total=1&language=es", 1796169600, "mfv2.1s5w0.PKbZ28qhJa-JIShj"},
		{"synthetic chapter", synthetic, "mfv2", "/api/v2/chapters/72rrz1", 1796169600, "mfv2.1s5w0.Q_RSc-8Usnr3yJuG"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := mangafireVRF(c.key, c.prefix, c.pathQuery, time.Unix(c.unix, 0))
			if got != c.want {
				t.Errorf("mangafireVRF() = %q, want %q", got, c.want)
			}
		})
	}

	// the step is 10 minutes wide, so these fall either side of a boundary
	steps := []struct {
		unix int64
		want string
	}{
		{1795997400, "1s5o1"},
		{1795997999, "1s5o1"},
		{1795998000, "1s5o2"},
	}
	for _, s := range steps {
		vrf := mangafireVRF(real, "lj9", "/api/v2/me", time.Unix(s.unix, 0))
		if got := strings.Split(vrf, ".")[1]; got != s.want {
			t.Errorf("step at %d = %q, want %q", s.unix, got, s.want)
		}
	}
}

func TestMangafireSigned(t *testing.T) {
	if got, want := mangafireSigned("/api/v2/me", "abc"), "/api/v2/me?vrf=abc"; got != want {
		t.Errorf("without query: got %q, want %q", got, want)
	}
	if got, want := mangafireSigned("/api/v2/x?page=2", "abc"), "/api/v2/x?page=2&vrf=abc"; got != want {
		t.Errorf("with query: got %q, want %q", got, want)
	}
}

func TestMangafireDecrypt(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(0x20 + i)
	}
	const want = `{"data":{"id":"72rrz1"}}`

	stored := mangafireTestBytes(t, "000102030405060708090a0b277039c63e54c9d6c7dba0a204497c0b21029b1e5b33db6c788c3ee7052e3e22d74000e7a7bcdf51")
	deflated := mangafireTestBytes(t, "000102030405060708090a0bf70417ee667cbf5e16af038a77c10c0e245ac3ce58450cbc210df601443460b56e3425018177c2115ecb")
	for name, body := range map[string][]byte{"stored": stored, "deflated": deflated} {
		got, err := mangafireDecrypt(key, body)
		if err != nil {
			t.Errorf("%s: unexpected error: %v", name, err)
			continue
		}
		if string(got) != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}

	tampered := append([]byte(nil), stored...)
	tampered[len(tampered)-1] ^= 0x01
	if _, err := mangafireDecrypt(key, tampered); err == nil {
		t.Error("a tampered body decrypted without error")
	}
	if _, err := mangafireDecrypt(key, stored[:11]); err == nil {
		t.Error("an 11-byte body decrypted without error")
	}

	raw, err := os.ReadFile("testdata/mangafire/chapter-72rrz1.raw")
	if err != nil {
		t.Fatal(err)
	}
	pt, err := mangafireDecrypt(mangafireTestBytes(t, mangafireTestAES), raw)
	if err != nil {
		t.Fatalf("real vector: %v", err)
	}
	var chapter struct {
		Data struct {
			ID    string `json:"id"`
			Pages struct {
				Items []json.RawMessage `json:"items"`
			} `json:"pages"`
		} `json:"data"`
	}
	if err := json.Unmarshal(pt, &chapter); err != nil {
		t.Fatalf("real vector is not JSON: %v", err)
	}
	jsonFile, err := os.ReadFile("testdata/mangafire/chapter-72rrz1.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pt, jsonFile) {
		t.Errorf("decrypted chapter differs from chapter-72rrz1.json (%d bytes, want %d)", len(pt), len(jsonFile))
	}
	if chapter.Data.ID != "72rrz1" {
		t.Errorf("data.id = %q, want 72rrz1", chapter.Data.ID)
	}
	if n := len(chapter.Data.Pages.Items); n != 15 {
		t.Errorf("data.pages.items has %d entries, want 15", n)
	}
}

func TestParseMangafireKeys(t *testing.T) {
	const page = `<html lang="en" data-mf-hmac="` + mangafireTestHMAC + `" data-mf-aes="` + mangafireTestAES + `" data-mf-vrf="lj9.1s5o2.JBW5c04hmUaKg5n7"><head></head><body></body></html>`
	keys, err := parseMangafireKeys(page)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(keys.hmac) != 32 || len(keys.aes) != 32 {
		t.Errorf("key lengths = %d, %d, want 32, 32", len(keys.hmac), len(keys.aes))
	}
	if keys.prefix != "lj9" {
		t.Errorf("prefix = %q, want lj9", keys.prefix)
	}

	bad := map[string]string{
		"missing attribute": strings.Replace(page, ` data-mf-aes="`+mangafireTestAES+`"`, "", 1),
		"odd hex":           strings.Replace(page, mangafireTestHMAC, mangafireTestHMAC[1:], 1),
		"16-byte key":       strings.Replace(page, mangafireTestAES, mangafireTestAES[:32], 1),
		"vrf without dot":   strings.Replace(page, "lj9.1s5o2.JBW5c04hmUaKg5n7", "lj91s5o2JBW5c04hmUaKg5n7", 1),
	}
	for name, html := range bad {
		if _, err := parseMangafireKeys(html); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// mangafireTestPage is the series page the fake harvest hands out, showing hmacKey.
func mangafireTestPage(hmacKey, aesKey []byte) string {
	return fmt.Sprintf(`<html data-mf-hmac="%x" data-mf-aes="%x" data-mf-vrf="lj9.1s5o1.x"><head></head><body></body></html>`, hmacKey, aesKey)
}

// mangafireTestServer answers signed calls the way the site does: it checks the
// vrf against serverKey at the fixed now, and seals the body when encrypted.
func mangafireTestServer(t *testing.T, serverKey, aesKey []byte, now time.Time, encrypted bool) *httptest.Server {
	t.Helper()
	const body = `{"data":{"id":"72rrz1"}}`
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/json" {
			http.Error(w, "not json", http.StatusNotAcceptable)
			return
		}
		// rebuild the signed string from the request, without the vrf parameter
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
		if vrf != mangafireVRF(serverKey, "lj9", pathQuery, now) {
			http.Error(w, "bad vrf", http.StatusForbidden)
			return
		}
		if encrypted {
			w.Header().Set("X-Enc", "1")
			w.Write(mangafireSeal(t, aesKey, []byte(body), false))
			return
		}
		w.Write([]byte(body))
	}))
}

func TestMangafireAPIGet(t *testing.T) {
	realHMAC := mangafireTestBytes(t, mangafireTestHMAC)
	aesKey := mangafireTestBytes(t, mangafireTestAES)
	otherHMAC := make([]byte, 32)
	for i := range otherHMAC {
		otherHMAC[i] = byte(0xa0 + i)
	}
	now := time.Unix(1795997774, 0)
	const path = "/api/v2/chapters/72rrz1"
	const queryPath = "/api/v2/titles/dkw/chapters?order=desc&page=1&limit=200&with_total=1&language=es"

	cases := []struct {
		name      string
		encrypted bool
		// server is the HMAC the fake server signs with, harvest the one
		// the page shows on the nth harvest
		server   []byte
		harvest  func(n int) []byte
		wantErr  string
		harvests int
	}{
		{
			// the first harvest is stale: the site has rotated to otherHMAC,
			// so the first call is refused and the second harvest works
			name:      "rotated",
			encrypted: true,
			server:    otherHMAC,
			harvest: func(n int) []byte {
				if n == 1 {
					return realHMAC
				}
				return otherHMAC
			},
			harvests: 2,
		},
		{
			name:      "always 403",
			encrypted: true,
			server:    otherHMAC,
			harvest:   func(int) []byte { return realHMAC },
			wantErr:   "refused",
			harvests:  2,
		},
		{
			name:      "plain JSON without X-Enc",
			encrypted: false,
			server:    realHMAC,
			harvest:   func(int) []byte { return realHMAC },
			harvests:  1,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := mangafireTestServer(t, c.server, aesKey, now, c.encrypted)
			defer srv.Close()

			harvests := 0
			api := &mangafireAPI{
				base: srv.URL,
				page: mangafireBase + "/series/one-piece.dkw",
				harvest: func(string) (string, error) {
					harvests++
					return mangafireTestPage(c.harvest(harvests), aesKey), nil
				},
				now: func() time.Time { return now },
			}

			var got struct {
				Data struct {
					ID string `json:"id"`
				} `json:"data"`
			}
			err := api.get(path, &got)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("get() error = %v, want one containing %q", err, c.wantErr)
				}
			} else {
				if err != nil {
					t.Fatalf("get() error = %v", err)
				}
				if got.Data.ID != "72rrz1" {
					t.Errorf("data.id = %q, want 72rrz1", got.Data.ID)
				}
				// a path with a query takes the &vrf= branch
				if err := api.get(queryPath, &got); err != nil {
					t.Errorf("get(%q) error = %v", queryPath, err)
				}
			}
			if harvests != c.harvests {
				t.Errorf("harvests = %d, want %d", harvests, c.harvests)
			}
		})
	}
}

func TestMangafireAPIGetConcurrent(t *testing.T) {
	realHMAC := mangafireTestBytes(t, mangafireTestHMAC)
	aesKey := mangafireTestBytes(t, mangafireTestAES)
	otherHMAC := make([]byte, 32)
	for i := range otherHMAC {
		otherHMAC[i] = byte(0xa0 + i)
	}
	now := time.Unix(1795997774, 0)
	srv := mangafireTestServer(t, otherHMAC, aesKey, now, true)
	defer srv.Close()

	// the site rotated after the first harvest, so one harvest is stale and
	// the concurrent callers must share a single refresh
	var harvests int
	api := &mangafireAPI{
		base: srv.URL,
		page: mangafireBase + "/series/one-piece.dkw",
		harvest: func(string) (string, error) {
			harvests++
			if harvests == 1 {
				return mangafireTestPage(realHMAC, aesKey), nil
			}
			return mangafireTestPage(otherHMAC, aesKey), nil
		},
		now: func() time.Time { return now },
	}

	const callers = 8
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var got struct {
				Data struct {
					ID string `json:"id"`
				} `json:"data"`
			}
			if err := api.get("/api/v2/chapters/72rrz1", &got); err != nil {
				errs <- err
				return
			}
			if got.Data.ID != "72rrz1" {
				errs <- fmt.Errorf("data.id = %q, want 72rrz1", got.Data.ID)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if harvests != 2 {
		t.Errorf("harvests = %d, want 2", harvests)
	}
}

func TestMangafireCallError(t *testing.T) {
	const path = "/api/v2/x"
	transport := &url.Error{Op: "Get", URL: "https://mangafire.to/api/v2/x?vrf=lj9.a.b", Err: errors.New("connection refused")}

	cases := []struct {
		name string
		err  error
		// status is the wanted *http.StatusError match, text the wanted text
		status bool
		text   string
	}{
		{name: "retries given up", err: fmt.Errorf("giving up after 3 attempts: %w", transport), text: "connection refused"},
		{name: "timed out", err: fmt.Errorf("timed out: %w", transport), text: "connection refused"},
		{name: "status kept", err: &mhttp.StatusError{Code: 403}, status: true, text: "403"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := mangafireCallError(path, c.err)
			if got := errors.As(err, new(*mhttp.StatusError)); got != c.status {
				t.Errorf("errors.As(*StatusError) = %v, want %v (%v)", got, c.status, err)
			}
			if !strings.Contains(err.Error(), path) {
				t.Errorf("error does not name the call: %v", err)
			}
			if strings.Contains(err.Error(), "vrf=") || strings.Contains(err.Error(), "mangafire.to") {
				t.Errorf("error leaks the signed URL: %v", err)
			}
			if !strings.Contains(err.Error(), c.text) {
				t.Errorf("error = %v, want it to contain %q", err, c.text)
			}
		})
	}
}
