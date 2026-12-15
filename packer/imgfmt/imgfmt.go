// Copyright (C) 2023-2026 Òscar Casajuana Alonso

// Package imgfmt identifies an image's format from its leading bytes,
// returning the canonical short name shared by packer's page naming
// (packer.extFromContent) and the verify-cbz archive checker. Keeping the
// sniff in one place guarantees the two agree on what a page's bytes mean,
// instead of two copies that can drift apart unnoticed (a drift here is
// exactly what would let a half-broken conversion slip past verify-cbz).
//
// Recognised formats and their names: avif, gif, jpg, png, svg, webp. Anything
// else returns "", so each caller applies its own policy for the unknown
// case (packer falls back to "jpg"; verify-cbz treats it as "not an image").
package imgfmt

import "bytes"

// HeadSize is the most of a file's leading bytes Sniff reads: an SVG's prolog
// can run on past the 12 bytes the other formats need.
const HeadSize = 1024

// Sniff reports the image format of data from its leading bytes, or "" when
// the bytes aren't a recognised image.
//
// net/http.DetectContentType doesn't recognise AVIF (as of Go 1.19), so the
// ISOBMFF "ftyp" box is matched explicitly; the remaining formats are read
// straight off their magic bytes (which DetectContentType would also catch,
// but spelling them out keeps the whole sniff dependency-free and lets
// verify-cbz work from just the leading bytes).
func Sniff(data []byte) string {
	switch {
	case isAvif(data):
		return "avif"
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		return "jpg"
	case bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return "png"
	case bytes.HasPrefix(data, []byte("GIF8")):
		return "gif"
	case len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "webp"
	case isSVG(data):
		return "svg"
	}
	return ""
}

// isAvif reports whether data looks like an ISOBMFF file with an "avif" or
// "avis" (image sequence) brand: bytes 4-7 are "ftyp" and bytes 8-11 are the
// brand.
func isAvif(data []byte) bool {
	if len(data) < 12 || !bytes.Equal(data[4:8], []byte("ftyp")) {
		return false
	}
	brand := data[8:12]
	return bytes.Equal(brand, []byte("avif")) || bytes.Equal(brand, []byte("avis"))
}

// isSVG reports whether data opens with an SVG document, after a BOM, whitespace,
// processing instructions and comments. Only the first HeadSize bytes are read.
func isSVG(data []byte) bool {
	if len(data) > HeadSize {
		data = data[:HeadSize]
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	for {
		data = bytes.TrimLeft(data, " \t\r\n")
		switch {
		case bytes.HasPrefix(data, []byte("<?")):
			end := bytes.Index(data, []byte("?>"))
			if end < 0 {
				return false
			}
			data = data[end+len("?>"):]
		case bytes.HasPrefix(data, []byte("<!--")):
			end := bytes.Index(data, []byte("-->"))
			if end < 0 {
				return false
			}
			data = data[end+len("-->"):]
		default:
			return isSVGOpener(data)
		}
	}
}

// isSVGOpener reports whether data starts with an <svg> tag or a <!DOCTYPE svg>
// declaration, the two ways an SVG document can open.
func isSVGOpener(data []byte) bool {
	if n := len("<!DOCTYPE svg"); len(data) > n && bytes.EqualFold(data[:n], []byte("<!DOCTYPE svg")) {
		return isTagEnd(data[n])
	}
	if n := len("<svg"); len(data) > n && bytes.HasPrefix(data, []byte("<svg")) {
		return isTagEnd(data[n])
	}
	return false
}

// isTagEnd reports whether c can follow an element name: whitespace, '>' or '/'.
func isTagEnd(c byte) bool {
	switch c {
	case ' ', '\t', '\r', '\n', '>', '/':
		return true
	}
	return false
}
