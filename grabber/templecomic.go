// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

// templecomicPagesRe matches the reader's page list in the flight stream. The
// key that names the list changes per build, so it is matched by its shape.
var templecomicPagesRe = regexp.MustCompile(`\{"\w{7}":\[((?:"[A-Za-z0-9_-]{40,}",?)+)\],"layoutHints"`)

// templecomicItemRe matches one encoded page in the list
var templecomicItemRe = regexp.MustCompile(`"([^"]+)"`)

// templecomicChunkRe matches the reader's script, whose name carries a hash per build
var templecomicChunkRe = regexp.MustCompile(`<script[^>]+src="([^"]+(?:%5B|\[)ch_slug(?:%5D|\])/page-[^"/]+\.js)"`)

// templecomicKeyRe matches the key the reader's script seeds its decoder with
var templecomicKeyRe = regexp.MustCompile(`"([0-9a-z]{16,})";new TextEncoder`)

// templecomicAlphabet is the base64url alphabet the page list is encoded in
const templecomicAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

// templecomicKeys caches each reader script's key by its src, which changes with the build
var templecomicKeys sync.Map

// templecomicPages returns the page URLs of a reader from its HTML. get fetches
// the reader's script, resolved against the reader's URL.
func templecomicPages(html string, get func(ref string) (string, error)) ([]string, error) {
	stream, err := nextFlightStream(html)
	if err != nil {
		return nil, err
	}
	m := templecomicPagesRe.FindStringSubmatch(stream)
	if m == nil {
		return nil, errors.New("no page list in the reader's data")
	}

	src := templecomicChunkRe.FindStringSubmatch(html)
	if src == nil {
		return nil, errors.New("no reader script in the page")
	}
	key, ok := templecomicKeys.Load(src[1])
	if !ok {
		script, err := get(src[1])
		if err != nil {
			return nil, err
		}
		k := templecomicKeyRe.FindStringSubmatch(script)
		if k == nil {
			return nil, errors.New("no key in the reader script")
		}
		key = k[1]
		templecomicKeys.Store(src[1], key)
	}

	var pages []string
	for i, item := range templecomicItemRe.FindAllStringSubmatch(m[1], -1) {
		page, err := templecomicDecode(item[1], i, key.(string))
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	return pages, nil
}

// templecomicDecode decodes the page at index: the item is base64url, XORed with
// an xorshift32 stream seeded from the index and the reader's key
func templecomicDecode(encoded string, index int, key string) (string, error) {
	t := uint32(index+1)*795580989 ^ uint32(len(key))
	for i := 0; i < len(key); i++ {
		t = (t ^ uint32(key[i])) * 2048675417
		t ^= t >> 15
	}
	r := t
	if r == 0 {
		r = 1
	}
	var acc uint32
	bits := 0
	out := make([]byte, 0, len(encoded)*3/4)
	for i := 0; i < len(encoded); i++ {
		v := strings.IndexByte(templecomicAlphabet, encoded[i])
		if v < 0 {
			continue
		}
		acc = acc<<6 | uint32(v)
		bits += 6
		if bits >= 8 {
			bits -= 8
			r ^= r << 13
			r ^= r >> 17
			r ^= r << 5
			out = append(out, byte(acc>>bits)^byte(r))
		}
	}
	u := string(out)
	if !utf8.ValidString(u) || !strings.HasPrefix(u, "http") {
		return "", fmt.Errorf("page %d didn't decode to a URL", index+1)
	}
	return u, nil
}
