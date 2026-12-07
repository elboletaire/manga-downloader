// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"io"

	"github.com/elboletaire/manga-downloader/http"
)

// pageCache holds the pages one IdentifySite call has fetched, keyed by the URL
// as requested, so the grabbers that identify a page by its markup share one GET
type pageCache struct {
	entries map[string]cachedPage
}

// cachedPage is a fetched page, the URL it came from after redirects, or the
// error its fetch failed with
type cachedPage struct {
	body     string
	finalURL string
	err      error
}

// newPageCache returns an empty cache for one IdentifySite call
func newPageCache() *pageCache {
	return &pageCache{entries: map[string]cachedPage{}}
}

// identifyPage returns the body of rawURL, fetched without retries since a
// failure means "not this site". Within IdentifySite each URL is fetched once,
// its error included; outside it, every call fetches.
func (g *Grabber) identifyPage(rawURL string) (string, error) {
	body, _, err := g.identifyPageFinal(rawURL)
	return body, err
}

// identifyPageFinal is identifyPage that also returns the URL the page was
// served from after redirects, so a moved domain's links can be told apart
func (g *Grabber) identifyPageFinal(rawURL string) (string, string, error) {
	if g.identifyPages == nil {
		return fetchPageFinal(rawURL)
	}
	if page, ok := g.identifyPages.entries[rawURL]; ok {
		return page.body, page.finalURL, page.err
	}
	body, finalURL, err := fetchPageFinal(rawURL)
	g.identifyPages.entries[rawURL] = cachedPage{body: body, finalURL: finalURL, err: err}
	return body, finalURL, err
}

// fetchPage reads the whole of rawURL. A body cut short by the connection is
// an error, not a page, so it can't be identified or cached as one.
func fetchPage(rawURL string) (string, error) {
	body, _, err := fetchPageFinal(rawURL)
	return body, err
}

// fetchPageFinal is fetchPage that also returns the URL the body came from
func fetchPageFinal(rawURL string) (string, string, error) {
	body, finalURL, err := http.GetFinal(http.RequestParams{URL: rawURL, DisableRetry: true})
	if err != nil {
		return "", "", err
	}
	defer body.Close()

	data, err := io.ReadAll(body)
	if err != nil {
		return "", "", err
	}
	return string(data), finalURL, nil
}
