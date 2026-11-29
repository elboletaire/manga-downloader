// Copyright (C) 2023-2026 Òscar Casajuana Alonso

// Package pagecheck spots a chapter whose pages are one repeated image, which
// is what a CDN serves in place of a missing page (a "not available" picture
// for every URL). The downloader and tools/verify-cbz share this rule.
package pagecheck

import (
	"crypto/sha256"
	"errors"
	"fmt"
)

// Digest is the sha256 of a page's whole content.
type Digest = [sha256.Size]byte

// ErrPlaceholder matches every *Error with errors.Is.
var ErrPlaceholder = errors.New("probably the host's placeholder")

// Error reports a chapter where Same of its Pages are the same image.
type Error struct {
	Same, Pages int
}

func (e *Error) Error() string {
	if e.Same == e.Pages {
		return fmt.Sprintf("all %d pages are the same image, probably the host's placeholder", e.Pages)
	}
	return fmt.Sprintf("%d of %d pages are the same image, probably the host's placeholder", e.Same, e.Pages)
}

// Is makes errors.Is(err, ErrPlaceholder) true for an *Error.
func (e *Error) Is(target error) bool {
	return target == ErrPlaceholder
}

// Counter counts the pages of one chapter by their digests. The zero value is
// ready to use.
type Counter struct {
	pages  int
	counts map[Digest]int
}

// Add counts one page by its digest.
func (c *Counter) Add(sum Digest) {
	if c.counts == nil {
		c.counts = map[Digest]int{}
	}
	c.pages++
	c.counts[sum]++
}

// AddData counts one page by its content.
func (c *Counter) AddData(data []byte) {
	c.Add(sha256.Sum256(data))
}

// Err fails a chapter whose pages are one repeated image: all of them when
// there are two or more, or more than half of them when there are four or
// more. Fewer repeats are credits or blank pages, which chapters have.
func (c *Counter) Err() error {
	most := 0
	for _, n := range c.counts {
		most = max(most, n)
	}

	switch {
	case c.pages >= 2 && most == c.pages:
		return &Error{Same: most, Pages: c.pages}
	case c.pages >= 4 && most*2 > c.pages:
		return &Error{Same: most, Pages: c.pages}
	}

	return nil
}

// Check runs the rule over the pages' contents.
func Check(pages [][]byte) error {
	var c Counter
	for _, p := range pages {
		c.AddData(p)
	}
	return c.Err()
}
