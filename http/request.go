// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package http

import (
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Params is an interface for request parameters
type Params interface {
	GetURL() string
	GetReferer() string
}

// RequestParams is a struct for base request parameters
type RequestParams struct {
	URL     string
	Referer string
	Origin  string
	// Headers are extra headers sent with the request (e.g. a CSRF token
	// read off a previously fetched page)
	Headers map[string]string
	// Form, if set, is sent as an application/x-www-form-urlencoded POST
	// body instead of an empty one
	Form url.Values
	// Body is an optional url-encoded form body; when set, it's sent as
	// application/x-www-form-urlencoded (used by wp-admin/admin-ajax.php
	// style endpoints, i.e. utoon.us)
	Body string
	// DisableRetry disables the HTTP-level exponential-backoff retry for
	// this request. Set it when the caller (e.g. downloader.FetchFile) has
	// its own retry loop so the two mechanisms don't multiply into absurd
	// wait times for page downloads.
	DisableRetry bool
	// Accept overrides the default Accept header. Page images set ImageAccept:
	// some image hosts answer a document-first Accept with an HTML page
	Accept string
}

// GetURL returns the request URL
func (r RequestParams) GetURL() string {
	return r.URL
}

// GetReferer returns the request referer
func (r RequestParams) GetReferer() string {
	return r.Referer
}

// UserAgent is sent with every request: some sites block Go's default
// "Go-http-client" user agent with a 403/500. Chrome sends its version as
// four parts (major.0.0.0); zonatmo.org's Cloudflare 403s a two-part "Chrome/126.0".
const UserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"

// defaultAccept is sent unless RequestParams.Accept overrides it
const defaultAccept = "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8"

// ImageAccept is the Accept header Chrome sends for an <img> request
const ImageAccept = "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8"

// StatusError is returned for a response whose status isn't 200
type StatusError struct {
	Code int
	// RetryAfter is the capped Retry-After delay, zero when the server sent none
	// (retry loops that can wait it out, like downloader.FetchFile, honour it)
	RetryAfter time.Duration
	// Challenge is set when the answer is Cloudflare's challenge (cf-mitigated: challenge)
	Challenge bool
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("received %d response code", e.Code)
}

// Retry policy for transient upstream failures. Some sites sit on flaky
// origins that intermittently return Cloudflare 52x errors or 429s on
// otherwise valid requests. Without retries a single such blip fails a whole
// chapter or chapter list fetch.
//
// These are vars rather than consts so tests can shrink the delays.
var (
	maxAttempts    = 4
	retryBaseDelay = 500 * time.Millisecond
	retryMaxDelay  = 8 * time.Second
	// MaxRetryAfter caps the honoured Retry-After delay, so a misbehaving
	// server can't park a download for hours (Cloudflare's 1015 asks for 60s).
	MaxRetryAfter = 60 * time.Second
)

// isRetryableStatus reports whether a response code is worth another try.
// 5xx covers both genuine origin errors and Cloudflare's 52x family (522
// connection timed out, 523 origin unreachable, 524 timeout). 429 is included
// because backing off is exactly the right response to a rate-limit. Every
// 4xx other than 429 is excluded: a 404 for a chapter that doesn't exist must
// fail immediately rather than costing four requests and several seconds.
func isRetryableStatus(code int) bool {
	return code == http.StatusTooManyRequests || (code >= 500 && code <= 599)
}

// retryDelay returns the backoff before the given attempt number (1-based),
// growing exponentially from retryBaseDelay up to retryMaxDelay, with up to
// 50% jitter so concurrent page downloads that fail together don't all come
// back at the same instant.
func retryDelay(attempt int) time.Duration {
	d := retryBaseDelay << (attempt - 1)
	if d > retryMaxDelay || d <= 0 {
		d = retryMaxDelay
	}
	return d + time.Duration(rand.Int63n(int64(d/2)+1))
}

// ParseRetryAfter parses a Retry-After header value (seconds integer or HTTP
// date) and returns the indicated delay, capped at MaxRetryAfter. Returns 0
// if the header is absent or unparseable.
func ParseRetryAfter(header string) time.Duration {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0
	}
	var d time.Duration
	if secs, err := strconv.ParseFloat(header, 64); err == nil {
		// compared as seconds first: a huge value would overflow Duration
		if math.IsNaN(secs) {
			return 0
		}
		if secs > MaxRetryAfter.Seconds() {
			return MaxRetryAfter
		}
		d = time.Duration(secs * float64(time.Second))
	} else if t, err := http.ParseTime(header); err == nil {
		d = time.Until(t)
	}
	if d <= 0 {
		return 0
	}
	return min(d, MaxRetryAfter)
}

// Timeouts that bound a dead server. None of them covers the body: a large
// page on a slow CDN must still finish streaming.
const (
	dialTimeout           = 15 * time.Second
	tlsHandshakeTimeout   = 15 * time.Second
	responseHeaderTimeout = 30 * time.Second
)

// transport is shared by every request, so connections are pooled across them
var transport = newTransport()

// http1Transport serves the hosts in http1Hosts, which cut HTTP/2 downloads short
var (
	http1Transport = newHTTP1Transport()
	http1Hosts     sync.Map
)

// UseHTTP1 sends the host's next requests over HTTP/1.1, until the program ends
func UseHTTP1(rawURL string) {
	if u, err := url.Parse(rawURL); err == nil {
		http1Hosts.Store(u.Host, true)
	}
}

func newHTTP1Transport() *http.Transport {
	t := newTransport()
	t.ForceAttemptHTTP2 = false
	t.HTTP2 = nil
	t.Protocols = new(http.Protocols)
	t.Protocols.SetHTTP1(true)
	return t
}

// newTransport returns the transport requests go through, with the timeouts
// above. ForceAttemptHTTP2 keeps HTTP/2, which a custom dialer would disable.
// The pool limits match the largest --concurrency-pages; the pings evict an
// HTTP/2 connection that died while idle, rather than failing every retry on it.
func newTransport() *http.Transport {
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DisableCompression:    true,
		ForceAttemptHTTP2:     true,
		DialContext:           (&net.Dialer{Timeout: dialTimeout}).DialContext,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ResponseHeaderTimeout: responseHeaderTimeout,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   10,
		HTTP2: &http.HTTP2Config{
			SendPingTimeout: 15 * time.Second,
			PingTimeout:     15 * time.Second,
		},
	}
}

// roundTripper, when set by SetRoundTripper, answers every request instead of
// the network. The demo build uses it to serve the fake pages (see demo/).
var roundTripper http.RoundTripper

// SetRoundTripper routes every request through rt instead of the network
func SetRoundTripper(rt http.RoundTripper) {
	roundTripper = rt
}

// request sends a request to the given URL, retrying transient failures with
// exponential backoff. Both GET and POST are retried safely: POST bodies are
// rebuilt from params on each attempt so the body reader is never exhausted.
// Retrying is skipped when RequestParams.DisableRetry is true.
func request(t string, params Params) (io.ReadCloser, http.Header, string, error) {
	rp, _ := params.(RequestParams)
	attempts := maxAttempts
	if rp.DisableRetry {
		attempts = 1
	}

	var lastErr error
	var nextDelay time.Duration // overrides exponential backoff when set

	for attempt := 1; attempt <= attempts; attempt++ {
		if attempt > 1 {
			if nextDelay > 0 {
				time.Sleep(nextDelay)
				nextDelay = 0
			} else {
				time.Sleep(retryDelay(attempt - 1))
			}
		}

		body, header, finalURL, retryAfterDelay, retryable, err := doRequest(t, params)
		if err == nil {
			return body, header, finalURL, nil
		}
		lastErr = err
		if !retryable {
			return nil, nil, "", err
		}
		// honour a Retry-After delay if the server sent one; it replaces
		// the exponential delay for the next attempt. This loop can't be
		// cancelled, so it stays within retryMaxDelay (see StatusError.RetryAfter)
		if retryAfterDelay > 0 {
			nextDelay = min(retryAfterDelay, retryMaxDelay)
		}
	}

	// with a single attempt nothing was retried, so don't claim otherwise
	if attempts == 1 {
		return nil, nil, "", lastErr
	}
	return nil, nil, "", fmt.Errorf("giving up after %d attempts: %w", attempts, lastErr)
}

// maxRedirects is the limit http.Client applies by default
const maxRedirects = 10

// redirectPolicy follows redirects like http.Client does, also keeping the
// cookies each hop sets (a 307 can set a clearance cookie the next hop needs).
// The caller's Cookie is resent on the origin's site, winning by name.
func redirectPolicy(explicit, origHost string) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("stopped after %d redirects", maxRedirects)
		}
		collectCookies(req.Response, via[len(via)-1].URL.Hostname())
		host := req.URL.Hostname()
		cookies := sessionCookies(host)
		if explicit != "" && inDomain(host, origHost) {
			cookies = mergeCookies(explicit, cookies)
		}
		if cookies != "" {
			req.Header.Set("Cookie", cookies)
		}
		return nil
	}
}

// explicitCookie returns the Cookie header the caller set in headers, whatever
// the case of its name, or "" when it set none
func explicitCookie(headers map[string]string) string {
	for k, v := range headers {
		if strings.EqualFold(k, "Cookie") {
			return v
		}
	}
	return ""
}

// mergeCookies joins a "name=value; ..." header with the session's cookies,
// keeping the explicit cookie where both name the same one
func mergeCookies(explicit, session string) string {
	pairs := cookiePairs(explicit)
	names := map[string]bool{}
	for _, p := range pairs {
		names[cookieName(p)] = true
	}
	for _, p := range cookiePairs(session) {
		if !names[cookieName(p)] {
			pairs = append(pairs, p)
		}
	}
	return strings.Join(pairs, "; ")
}

// cookiePairs splits a "name=value; ..." header into its non-empty pairs
func cookiePairs(header string) []string {
	var pairs []string
	for _, p := range strings.Split(header, ";") {
		if p = strings.TrimSpace(p); p != "" {
			pairs = append(pairs, p)
		}
	}
	return pairs
}

func cookieName(pair string) string {
	name, _, _ := strings.Cut(pair, "=")
	return name
}

// inDomain reports whether host is domain or one of its subdomains
func inDomain(host, domain string) bool {
	return host == domain || strings.HasSuffix(host, "."+domain)
}

// collectCookies stores the cookies a response sets. A Domain is kept only
// when it covers host and has a dot, so a response can't plant cookies for
// another site or a public suffix like "com"; otherwise it belongs to host
func collectCookies(resp *http.Response, host string) {
	for _, c := range resp.Cookies() {
		domain := strings.TrimPrefix(c.Domain, ".")
		if domain == "" || !strings.Contains(domain, ".") || !inDomain(host, domain) {
			domain = host
		}
		SetCookie(domain, c.Name, c.Value)
	}
}

// doRequest performs a single attempt and reports whether to retry, plus any
// server-requested delay (Retry-After). The request is built fresh on every
// call so the body reader is never exhausted across retries.
func doRequest(t string, params Params) (body io.ReadCloser, header http.Header, finalURL string, retryAfter time.Duration, retryable bool, err error) {
	rp, _ := params.(RequestParams)

	var reqBody io.Reader
	if rp.Form != nil {
		reqBody = strings.NewReader(rp.Form.Encode())
	} else if rp.Body != "" {
		reqBody = strings.NewReader(rp.Body)
	}

	req, err := http.NewRequest(t, params.GetURL(), reqBody)
	if err != nil {
		// malformed URL: never going to succeed
		return nil, nil, "", 0, false, err
	}
	tr := roundTripper
	if tr == nil {
		tr = transport
		if _, ok := http1Hosts.Load(req.URL.Host); ok {
			tr = http1Transport
		}
	}
	req.Header.Set("User-Agent", sessionUserAgent(UserAgent))
	if cookies := sessionCookies(req.URL.Hostname()); cookies != "" {
		req.Header.Set("Cookie", cookies)
	}
	// some WAFs (e.g. ddos-guard) reject requests missing these browser headers
	accept := rp.Accept
	if accept == "" {
		accept = defaultAccept
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if ref := params.GetReferer(); ref != "" {
		// browsers always send at least the root path in the referer; some
		// image cdns reject referers without it
		if u, parseErr := url.Parse(ref); parseErr == nil && u.Path == "" {
			ref += "/"
		}
		req.Header.Add("Referer", ref)
	}
	if rp.Origin != "" {
		req.Header.Set("Origin", rp.Origin)
	}
	if rp.Form != nil || rp.Body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range rp.Headers {
		req.Header.Set(k, v)
	}

	client := &http.Client{Transport: tr, CheckRedirect: redirectPolicy(explicitCookie(rp.Headers), req.URL.Hostname())}
	resp, err := client.Do(req)
	if err != nil {
		// transport-level failures (connection reset, timeout, DNS hiccup)
		// are transient enough to be worth another attempt
		var uerr *url.Error
		if errors.As(err, &uerr) && uerr.Timeout() {
			// url.Error names the URL, so this only adds that it timed out
			err = fmt.Errorf("timed out: %w", uerr)
		}
		return nil, nil, "", 0, true, err
	}

	// harvest any session cookies the server sets (e.g. a PHPSESSID tied to
	// a CSRF token read off the page), so subsequent requests to the same
	// site stay authenticated without a manual cookie jar. After a redirect
	// the response is the last hop's, so its cookies belong to that host
	collectCookies(resp, resp.Request.URL.Hostname())

	if resp.StatusCode != 200 {
		// drain a bounded amount before closing so the connection can go
		// back to the pool instead of being torn down on every failure
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		resp.Body.Close()

		ra := ParseRetryAfter(resp.Header.Get("Retry-After"))
		return nil, nil, "", ra, isRetryableStatus(resp.StatusCode), &StatusError{Code: resp.StatusCode, RetryAfter: ra, Challenge: resp.Header.Get("Cf-Mitigated") == "challenge"}
	}

	return resp.Body, resp.Header, resp.Request.URL.String(), 0, false, nil
}
