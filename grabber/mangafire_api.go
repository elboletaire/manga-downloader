// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/http"
)

// mangafireHookJS runs before the page's scripts and records the HMAC and AES
// keys the page imports, plus the vrf of its first API call, on <html>.
const mangafireHookJS = `(function(){
  if (!window.crypto || !crypto.subtle) return;
  var root = function(){ return document.documentElement; };
  var hex = function(b){ var u = b instanceof ArrayBuffer ? new Uint8Array(b) : new Uint8Array(b.buffer, b.byteOffset, b.byteLength); var s=''; for (var i=0;i<u.length;i++) s += ('0'+u[i].toString(16)).slice(-2); return s; };
  var imp = crypto.subtle.importKey.bind(crypto.subtle);
  crypto.subtle.importKey = function(fmt, data, alg){
    try { if (fmt === 'raw' && alg) { var n = (alg.name||alg).toString(); if (n === 'HMAC') root().dataset.mfHmac = hex(data); if (n === 'AES-GCM') root().dataset.mfAes = hex(data); } } catch(e) {}
    return imp.apply(null, arguments);
  };
  var open = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function(m, u){
    try { var v = new URL(u, location.href).searchParams.get('vrf'); if (v && !root().dataset.mfVrf) root().dataset.mfVrf = v; } catch(e) {}
    return open.apply(this, arguments);
  };
})();
`

// mangafireKeysDone is true once the hook has recorded all three values.
const mangafireKeysDone = "!!(document.documentElement.dataset.mfHmac && document.documentElement.dataset.mfAes && document.documentElement.dataset.mfVrf)"

var errMangafireKeys = errors.New("mangafire: could not read the API keys from the page (the site may have changed how it signs calls)")

// mangafireKeys are the values the site's own script signs and decrypts with.
type mangafireKeys struct {
	hmac, aes []byte
	prefix    string
}

// parseMangafireKeys reads the keys the hook left on the page's <html> element.
func parseMangafireKeys(html string) (mangafireKeys, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return mangafireKeys{}, errMangafireKeys
	}
	root := doc.Find("html")
	hmacKey, errHMAC := hex.DecodeString(root.AttrOr("data-mf-hmac", ""))
	aesKey, errAES := hex.DecodeString(root.AttrOr("data-mf-aes", ""))
	prefix, _, found := strings.Cut(root.AttrOr("data-mf-vrf", ""), ".")
	if errHMAC != nil || errAES != nil || len(hmacKey) != 32 || len(aesKey) != 32 || !found || prefix == "" {
		return mangafireKeys{}, errMangafireKeys
	}
	return mangafireKeys{hmac: hmacKey, aes: aesKey, prefix: prefix}, nil
}

// mangafireVRF signs a call: the HMAC covers the 10-minute step and the
// path with its query, so a signature is only good for that step.
func mangafireVRF(hmacKey []byte, prefix, pathQuery string, now time.Time) string {
	step := strconv.FormatInt(now.Unix()/600, 36)
	m := hmac.New(sha256.New, hmacKey)
	m.Write([]byte(step + "\n" + pathQuery))
	mac := m.Sum(nil)[:12]
	return prefix + "." + step + "." + base64.RawURLEncoding.EncodeToString(mac)
}

// mangafireSigned appends the vrf to a path and query. It isn't escaped,
// as the site's own script doesn't escape it either.
func mangafireSigned(pathQuery, vrf string) string {
	if strings.Contains(pathQuery, "?") {
		return pathQuery + "&vrf=" + vrf
	}
	return pathQuery + "?vrf=" + vrf
}

// mangafireDecrypt opens an X-Enc body: a 12-byte nonce then AES-GCM. The
// plaintext is JSON, or a deflate stream of it when it isn't valid JSON.
func mangafireDecrypt(aesKey, body []byte) ([]byte, error) {
	if len(body) < 12+16 {
		return nil, errors.New("mangafire: encrypted body is too short")
	}
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	pt, err := gcm.Open(nil, body[:12], body[12:], nil)
	if err != nil {
		return nil, err
	}
	if json.Valid(pt) {
		return pt, nil
	}
	return io.ReadAll(flate.NewReader(bytes.NewReader(pt)))
}

// mangafireHarvest loads the series page in a browser and returns its HTML
// once the hook has recorded the keys.
func mangafireHarvest(pageURL string) (string, error) {
	return browser.GetHTMLWithScroll(pageURL, "a.chapter__num", browser.Scroll{Init: mangafireHookJS, Done: mangafireKeysDone, Pause: 200 * time.Millisecond}, 0)
}

// mangafireAPI calls the site's /api/v2 with keys harvested from a series page.
type mangafireAPI struct {
	base    string
	page    string
	harvest func(pageURL string) (string, error)
	now     func() time.Time

	// mu is held across a harvest so concurrent callers make a single one
	mu   sync.Mutex
	keys *mangafireKeys
	gen  int
}

// currentKeys returns the cached keys, harvesting again when they are still
// the generation stale names (a 403 means they went out of date).
func (a *mangafireAPI) currentKeys(stale int) (mangafireKeys, int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.keys != nil && a.gen != stale {
		return *a.keys, a.gen, nil
	}
	harvest := a.harvest
	if harvest == nil {
		harvest = mangafireHarvest
	}
	html, err := harvest(a.page)
	if err != nil {
		return mangafireKeys{}, a.gen, err
	}
	keys, err := parseMangafireKeys(html)
	if err != nil {
		return mangafireKeys{}, a.gen, err
	}
	a.keys = &keys
	a.gen++
	return keys, a.gen, nil
}

// fetch makes one signed GET for pathQuery, returning its body and whether
// that body is encrypted (X-Enc).
func (a *mangafireAPI) fetch(pathQuery string, k mangafireKeys) ([]byte, bool, error) {
	now := time.Now
	if a.now != nil {
		now = a.now
	}
	vrf := mangafireVRF(k.hmac, k.prefix, pathQuery, now())
	body, header, err := http.GetWithHeader(http.RequestParams{
		URL:     a.base + mangafireSigned(pathQuery, vrf),
		Referer: mangafireBase + "/",
		Accept:  "application/json",
	})
	if err != nil {
		return nil, false, mangafireCallError(pathQuery, err)
	}
	defer body.Close()
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, false, fmt.Errorf("mangafire: %s: %w", pathQuery, err)
	}
	return raw, header.Get("X-Enc") == "1", nil
}

// mangafireCallError names the call without its signed URL: a transport
// error's url.Error carries the URL with its vrf, so only its inner error is kept.
func mangafireCallError(pathQuery string, err error) error {
	var statusErr *http.StatusError
	if errors.As(err, &statusErr) {
		return fmt.Errorf("mangafire: %s: %w", pathQuery, err)
	}
	var uerr *url.Error
	if errors.As(err, &uerr) {
		return fmt.Errorf("mangafire: %s: %w", pathQuery, uerr.Err)
	}
	return fmt.Errorf("mangafire: %s: request failed", pathQuery)
}

// get calls pathQuery and decodes its JSON into out. A 403 means the keys
// rotated, so it harvests them again and retries once.
func (a *mangafireAPI) get(pathQuery string, out any) error {
	k, gen, err := a.currentKeys(-1)
	if err != nil {
		return err
	}
	raw, encrypted, err := a.fetch(pathQuery, k)
	var statusErr *http.StatusError
	if errors.As(err, &statusErr) && statusErr.Code == 403 {
		if k, _, err = a.currentKeys(gen); err != nil {
			return err
		}
		raw, encrypted, err = a.fetch(pathQuery, k)
		if errors.As(err, &statusErr) && statusErr.Code == 403 {
			return fmt.Errorf("mangafire refused the signed call to %s (%w): its keys or signing may have changed", pathQuery, statusErr)
		}
	}
	if err != nil {
		return err
	}
	if encrypted {
		if raw, err = mangafireDecrypt(k.aes, raw); err != nil {
			return fmt.Errorf("mangafire: decrypting %s: %w", pathQuery, err)
		}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("mangafire: %s: %w", pathQuery, err)
	}
	return nil
}
