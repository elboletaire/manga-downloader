// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/url"
	"regexp"
	"strings"
)

// Linker is a site whose pasted chapter or volume link names the release the
// user wants, so the front ends can land on it. The match is an exact
// Chapter.ID: a link is never read for a chapter number, since its URL can hold
// other numbers and one number can have several releases.
type Linker interface {
	// LinkedID is the Chapter.ID of the release the URL names, "" when it
	// names none (a series URL). It's read once the chapters are fetched.
	LinkedID() string
}

// LinkedIndex returns the position in chapters of the release site's URL names,
// -1 when none; named tells a release the listing lacks from a series URL
func LinkedIndex(site Site, chapters Filterables) (index int, named bool) {
	l, ok := site.(Linker)
	if !ok {
		return -1, false
	}
	id := l.LinkedID()
	if id == "" {
		return -1, false
	}
	for i, c := range chapters {
		if r, ok := c.(interface{ GetID() string }); ok && r.GetID() == id {
			return i, true
		}
	}
	// an ID that is a chapter URL's path (chapterURLID) is matched as PlainHTML
	// matches hrefs, so the link's trailing slash or added query doesn't matter
	if strings.HasPrefix(id, "/") {
		for i, c := range chapters {
			if r, ok := c.(interface{ GetID() string }); ok && strings.HasPrefix(r.GetID(), "/") && sameRelease(id, r.GetID(), nil) {
				return i, true
			}
		}
	}
	return -1, true
}

// listedID returns the Chapter.ID of the one listed chapter match accepts, ""
// when it accepts none or several, so a link never lands on a guessed release
func listedID(chapters Filterables, match func(Filterable) bool) string {
	var found Filterable
	for _, c := range chapters {
		if !match(c) {
			continue
		}
		if found != nil {
			return ""
		}
		found = c
	}
	r, ok := found.(interface{ GetID() string })
	if !ok {
		return ""
	}
	return r.GetID()
}

// pathLinkedID is LinkedID for a grabber whose Chapter.IDs are the chapterURLID
// of its hrefs: the pasted link's, "" when the link is series, the page the
// listing was read from, so a series link names nothing
func (g *Grabber) pathLinkedID(series string) string {
	return pathLinkedIDOf(g.pasted(), series)
}

// pathLinkedIDOf is pathLinkedID for link, a pasted link a grabber has
// rewritten to the form its listing's hrefs take
func pathLinkedIDOf(link, series string) string {
	if samePath(link, series) {
		return ""
	}
	return chapterURLID(link)
}

// listedPathLinkedID is pathLinkedID for a single-series site, which reaches
// its listing from any page of the host: the link names a chapter only when a
// listed chapter sits in its folder, so an /about/ or /tag/x/ page names nothing
func (g *Grabber) listedPathLinkedID(series string, chapters Filterables) string {
	id := g.pathLinkedID(series)
	if id == "" {
		return ""
	}
	for _, c := range chapters {
		if r, ok := c.(interface{ GetID() string }); ok && sameFolder(id, r.GetID()) {
			return id
		}
	}
	return ""
}

// pasted returns the URL as pasted, before a grabber moved URL to its series;
// URL itself for a Grabber NewSite didn't make, "" without a Grabber
func (g *Grabber) pasted() string {
	if g == nil {
		return ""
	}
	if g.link != "" {
		return g.link
	}
	return g.URL
}

// pastedURL returns the pasted URL parsed, an empty one when it doesn't parse
func (g *Grabber) pastedURL() *url.URL {
	u, err := url.Parse(g.pasted())
	if err != nil {
		return &url.URL{}
	}
	return u
}

// submatch returns capture n of re in s, "" when re doesn't match
func submatch(re *regexp.Regexp, s string, n int) string {
	if m := re.FindStringSubmatch(s); len(m) > n {
		return m[n]
	}
	return ""
}
