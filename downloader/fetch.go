// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package downloader

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	stdhttp "net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/http"
)

// pageHeaders returns the headers a page is fetched with: the Sec-Fetch-Dest a
// browser sends on every image request (some image hosts 403 without it), unless
// the page sets one itself
func pageHeaders(headers map[string]string) map[string]string {
	out := map[string]string{}
	maps.Copy(out, headers)
	for k := range out {
		if strings.EqualFold(k, "Sec-Fetch-Dest") {
			return out
		}
	}
	out["Sec-Fetch-Dest"] = "image"
	return out
}

// retryDelay is the delay between retry attempts. rateLimitDelay is the wait
// after a 429 whose response didn't say how long to back off: a rate limit
// needs longer than a blip. Package-level vars so tests can shrink them.
var (
	retryDelay     = time.Second
	rateLimitDelay = 10 * time.Second
)

// File represents a downloaded file
type File struct {
	Data []byte
	Page uint
}

// ProgressCallback is a function type for progress updates with optional error
type ProgressCallback func(page, progress int, err error)

// FetchChapter downloads all the pages of a chapter, stopping at the first page
// that fails for good, and returns once every launched page has finished.
// Cancelling ctx cuts retry waits short.
func FetchChapter(ctx context.Context, site grabber.Site, chapter *grabber.Chapter, onprogress ProgressCallback) ([]*File, error) {
	var pace func()
	if p, ok := site.(grabber.PagePacer); ok {
		pace = p.WaitPage
	}

	// The first page error cancels stop: no page launches after it and the
	// retry waits end, so a dead chapter isn't retried page by page. A cancelled
	// ctx only cuts the waits short.
	stop, cancelStop := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelStop()
	wait, cancelWait := context.WithCancel(ctx)
	defer cancelWait()
	context.AfterFunc(stop, cancelWait)

	wg := sync.WaitGroup{}
	guard := make(chan struct{}, site.GetMaxConcurrency().Pages)
	errChan := make(chan error, 1)
	done := make(chan bool)
	// A local, not the named return, so the error path's `return nil, err` can't
	// nil the slice under a page goroutine. It's returned only on success.
	res := make([]*File, len(chapter.Pages)) // Pre-allocate slice with correct size

	for i, page := range chapter.Pages {
		select {
		case guard <- struct{}{}:
		case <-stop.Done():
		}
		if stop.Err() != nil {
			break
		}
		wg.Add(1)
		go func(page grabber.Page, idx int) {
			defer wg.Done()

			referer := site.BaseUrl()
			if page.NoReferer {
				referer = ""
			}
			file, err := fetchFile(stop, wait, http.RequestParams{
				URL:     page.URL,
				Referer: referer,
				Headers: pageHeaders(page.Headers),
				Accept:  http.ImageAccept,
			}, uint(page.Number), site.GetRetries(), page.Transform, pace)

			if err != nil {
				select {
				case errChan <- fmt.Errorf("page %d: %w", page.Number, err):
					onprogress(idx, idx, err)
				default:
				}
				cancelStop()
				<-guard
				return
			}

			res[idx] = file         // Store file directly in pre-allocated slice
			onprogress(1, idx, nil) // Progress by 1 page at a time
			<-guard
		}(page, i)
	}

	go func() {
		wg.Wait()
		close(done)
	}()

	var err error
	select {
	case err = <-errChan:
	case <-done:
		// An error sent just before done closed may still be in errChan; select would pick at random.
		select {
		case err = <-errChan:
		default:
		}
	}
	close(guard)
	if err != nil {
		// Wait for the launched pages: they still write to res and call onprogress,
		// which the caller must not see after it has the error.
		cancelStop()
		<-done
		return nil, err
	}

	// sort files by page number
	sort.SliceStable(res, func(i, j int) bool {
		return res[i].Page < res[j].Page
	})

	return res, nil
}

// FetchFile gets an online file, retrying a failure up to retries more times
// (see fetchFile); transform, if non-nil, post-processes the bytes, and
// cancelling ctx abandons a retry's wait.
func FetchFile(ctx context.Context, params http.RequestParams, page uint, retries uint8, transform func([]byte) ([]byte, error)) (*File, error) {
	return fetchFile(context.WithoutCancel(ctx), ctx, params, page, retries, transform, nil)
}

// fetchFile is FetchFile with an optional pace, called before every attempt.
// stop refuses attempts once cancelled; wait ends the retry waits.
func fetchFile(stop, wait context.Context, params http.RequestParams, page uint, retries uint8, transform func([]byte) ([]byte, error), pace func()) (file *File, err error) {
	orig := params.URL
	for attempt := uint8(0); ; attempt++ {
		if stop.Err() != nil {
			return nil, cancelled(stop, err)
		}
		if pace != nil {
			pace()
			if stop.Err() != nil {
				return nil, cancelled(stop, err)
			}
		}
		var data []byte
		data, err = fetchFileOnce(params)
		if err == nil {
			err = checkPage(data)
		}
		if err == nil && transform != nil {
			data, err = transform(data)
		}
		if err == nil {
			err = checkPage(data)
		}
		if err == nil {
			file = &File{
				Data: data,
				Page: page,
			}
			return
		}
		if errors.Is(err, errChallengePage) || attempt >= retries {
			return nil, err
		}
		// A URL with a query may be signed, and an extra parameter would break it.
		if !strings.Contains(orig, "?") {
			params.URL = bustCache(orig)
		}

		t := time.NewTimer(retryWait(err))
		select {
		case <-wait.Done():
			t.Stop()
			return nil, cancelled(wait, err)
		case <-t.C:
		}
	}
}

// cancelled is the error of an attempt that ctx stopped, with the failure it
// was about to retry when there is one.
func cancelled(ctx context.Context, last error) error {
	if last == nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w (while waiting to retry after: %w)", ctx.Err(), last)
}

// bustCache appends a unique retry= query to a URL, so a CDN's cached 404
// is skipped. It's only called on URLs without a query.
func bustCache(rawURL string) string {
	return rawURL + "?retry=" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

// retryWait is the delay before retrying after err. A 429 waits out its
// Retry-After (or rateLimitDelay): a retry sooner would hit the rate limit again.
func retryWait(err error) time.Duration {
	var se *http.StatusError
	if errors.As(err, &se) && se.Code == stdhttp.StatusTooManyRequests {
		if se.RetryAfter > 0 {
			return se.RetryAfter
		}
		return rateLimitDelay
	}
	return retryDelay
}

// fetchFileOnce performs a single GET + body read attempt. DisableRetry is
// set so the HTTP package's own retry loop doesn't fire — FetchFile has its
// own retry loop and the two would otherwise multiply for every 5xx page.
func fetchFileOnce(params http.RequestParams) (data []byte, err error) {
	params.DisableRetry = true
	body, err := http.Get(params)
	if err != nil {
		return
	}
	defer body.Close()

	data, err = io.ReadAll(body)
	if err != nil {
		// some servers cut Go's HTTP/2 downloads short, but not HTTP/1.1 ones
		http.UseHTTP1(params.URL)
	}
	return
}

// errHTMLPage is what a page answered with an HTML document (usually with a
// 200) gets.
var errHTMLPage = errors.New("not an image (got an HTML page)")

// errChallengePage is an HTML page from a bot check (Cloudflare, DDoS-Guard).
// Refetching it gives the same page, so it isn't retried.
var errChallengePage = fmt.Errorf("%w: a challenge page", errHTMLPage)

// checkPage returns errHTMLPage when data is an HTML document, or
// errChallengePage when that document is a bot check. Any other bytes pass,
// including formats imgfmt doesn't know, and SVG (XML).
func checkPage(data []byte) error {
	if !isHTMLPage(data) {
		return nil
	}
	if isChallengePage(data) {
		return errChallengePage
	}
	return errHTMLPage
}

// isChallengePage matches the markers of the bot checks seen in the wild.
func isChallengePage(data []byte) bool {
	lower := bytes.ToLower(data)
	for _, marker := range []string{
		"<title>just a moment",
		"/cdn-cgi/challenge-platform/",
		"cf_chl_",
		"attention required! | cloudflare",
		`id="challenge-form"`,
		"<title>ddos-guard",
		"/.well-known/ddos-guard/js-challenge",
	} {
		if bytes.Contains(lower, []byte(marker)) {
			return true
		}
	}
	return false
}

// isHTMLPage matches only HTML openers. http.DetectContentType isn't used:
// it calls an SVG that starts with a comment text/html.
func isHTMLPage(data []byte) bool {
	head := bytes.TrimLeft(data, "\t\r\n \ufeff")
	head = head[:min(len(head), 16)]
	lower := bytes.ToLower(head)
	for _, opener := range []string{"<!doctype html", "<html", "<head", "<body"} {
		if bytes.HasPrefix(lower, []byte(opener)) {
			return true
		}
	}
	return false
}
