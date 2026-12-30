// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// manhuatopPageCountRe matches the page count of the reader's chapter in its flight payload
var manhuatopPageCountRe = regexp.MustCompile(`"pageCount":(\d+)`)

// manhuatopPages returns the page URLs of a reader from its server-rendered figures.
// A set shorter than the payload's pageCount fails, so a short chapter is never packed.
func manhuatopPages(html string, _ func(ref string) (string, error)) ([]string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}
	var urls []string
	doc.Find("figure.reader-image img[src]").Each(func(_ int, img *goquery.Selection) {
		urls = append(urls, img.AttrOr("src", ""))
	})
	if len(urls) == 0 {
		return nil, errors.New("no pages in the reader")
	}

	// the count is optional: without the payload the pages are taken as they are
	if stream, err := nextFlightStream(html); err == nil {
		if m := manhuatopPageCountRe.FindStringSubmatch(stream); m != nil && m[1] != strconv.Itoa(len(urls)) {
			return nil, fmt.Errorf("only %d of %s pages in the reader", len(urls), m[1])
		}
	}
	return urls, nil
}
