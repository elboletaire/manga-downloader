// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// templecomicTokenRe matches the token the reader's flight stream carries for its chapter
var templecomicTokenRe = regexp.MustCompile(`\{"token":"([A-Za-z0-9_=-]+)","chapterName"`)

// templecomicPages returns the page URLs of a reader from its HTML. The reader
// asks its API for them with the chapter's token; get fetches that, resolved
// against the reader's URL.
func templecomicPages(html string, get func(ref string) (string, error)) ([]string, error) {
	stream, err := nextFlightStream(html)
	if err != nil {
		return nil, err
	}
	m := templecomicTokenRe.FindStringSubmatch(stream)
	if m == nil {
		// an early-access reader carries its unlock time instead of a token
		if strings.Contains(stream, `"unlockAt"`) {
			return nil, errEarlyAccess
		}
		return nil, errors.New("no chapter token in the reader's data")
	}
	body, err := get("/api/chapter-images?t=" + m[1])
	if err != nil {
		return nil, err
	}
	var reply struct {
		Images []string `json:"images"`
	}
	if err := json.Unmarshal([]byte(body), &reply); err != nil {
		return nil, err
	}
	if len(reply.Images) == 0 {
		return nil, errors.New("no pages in the reader")
	}
	return reply.Images, nil
}
