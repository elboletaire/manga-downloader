// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
)

// Some groups upload each page cut in two, a tall top half and a short bottom
// one. A chapter is joined only when such pairs repeat through it, so a stray
// pair of pages or a webtoon strip is never touched.
const (
	// splitMinPairs is the fewest pairs a chapter may have to be joined
	splitMinPairs = 3
	// splitTopMin is the top half's height over the width, in percent, under
	// which a pair needs nothing more
	splitTopMin = 135
	// splitSliverMax is the bottom half's height over the width, in percent, a
	// taller top may pair with: a sliver, never a whole page
	splitSliverMax = 20
	// splitTotalMax is the two halves' height over the width, in percent
	splitTotalMax = 155
	// splitStripMax is the tallest page, over its width, a joined chapter may
	// have: a taller one is a webtoon strip, not a page
	splitStripMax = 2
)

// splitPairs returns the index of each pair's first page, scanning left to right
// with no page in two pairs, or nil when the chapter isn't cut. A page with a
// zero size can't pair.
func splitPairs(sizes []image.Point) []int {
	var firsts []int
	for i := 0; i+1 < len(sizes); {
		if isSplitPair(sizes[i], sizes[i+1]) {
			firsts = append(firsts, i)
			i += 2
			continue
		}
		i++
	}
	if len(firsts) < splitMinPairs || 3*len(firsts) < len(sizes) {
		return nil
	}
	for _, s := range sizes {
		if s.Y > splitStripMax*s.X {
			return nil
		}
	}
	return firsts
}

// isSplitPair reports whether top and bottom are the two halves of one page: the
// same width, the bottom shorter than the top, and the two together a page's
// proportions. A taller top needs a sliver bottom, and the bounds are exact.
func isSplitPair(top, bottom image.Point) bool {
	if top.X <= 0 || top.X != bottom.X {
		return false
	}
	total := top.Y + bottom.Y
	return bottom.Y < top.Y &&
		(100*top.Y < splitTopMin*top.X || 100*bottom.Y <= splitSliverMax*top.X) &&
		splitTopMin*top.X <= 100*total &&
		100*total <= splitTotalMax*top.X
}

// pageSize returns the width and height of an encoded page, read from its header
// without decoding it, or the zero size when it can't be read or is a GIF (a
// GIF's first frame is not the page).
func pageSize(data []byte) image.Point {
	switch extFromContent(data) {
	case "gif":
		return image.Point{}
	case grabber.ConvertSVG:
		root, err := parseSVG(data)
		if err != nil {
			return image.Point{}
		}
		view, err := newSVGView(root)
		if err != nil {
			return image.Point{}
		}
		return view.canvas.Size()
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return image.Point{}
	}
	return image.Pt(cfg.Width, cfg.Height)
}

// joinPair draws the top half over the bottom one onto a white page and encodes
// it once as JPEG at the given quality. Both halves must be as wide as each
// other and as tall as their headers say.
func joinPair(top, bottom []byte, quality int) ([]byte, error) {
	a, err := decodeHalf(top)
	if err != nil {
		return nil, err
	}
	b, err := decodeHalf(bottom)
	if err != nil {
		return nil, err
	}
	if a.Bounds().Dx() != b.Bounds().Dx() {
		return nil, fmt.Errorf("halves are %d and %d px wide", a.Bounds().Dx(), b.Bounds().Dx())
	}
	for _, half := range []struct {
		data []byte
		img  image.Image
	}{{top, a}, {bottom, b}} {
		if got, want := half.img.Bounds().Size(), pageSize(half.data); got != want {
			return nil, fmt.Errorf("decoded a %v half, its header says %v", got, want)
		}
	}

	w, h := a.Bounds().Dx(), a.Bounds().Dy()+b.Bounds().Dy()
	if w > svgMaxSide || h > svgMaxSide || w > svgMaxPixels/h {
		return nil, fmt.Errorf("joined canvas of %dx%d px is over the limits", w, h)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(0, 0, w, a.Bounds().Dy()), a, a.Bounds().Min, draw.Over)
	draw.Draw(canvas, image.Rect(0, a.Bounds().Dy(), w, h), b, b.Bounds().Min, draw.Over)

	buf := &bytes.Buffer{}
	if err := jpeg.Encode(buf, canvas, &jpeg.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("encoding jpeg: %w", err)
	}
	return buf.Bytes(), nil
}

// decodeHalf decodes one half of a page, rendering an SVG straight to pixels
// rather than through a JPEG
func decodeHalf(data []byte) (image.Image, error) {
	if extFromContent(data) == grabber.ConvertSVG {
		raster, err := renderSVG(data)
		if err != nil {
			return nil, err
		}
		return raster, nil
	}
	return decodeImage(data)
}

// joinStarts returns the index of each pair of pages a chapter joins, or nil.
// Nothing joins when always is empty (--convert-images none keeps the pages as
// served), or when the chapter has an SVG page that always leaves as it is.
func joinStarts(pages []*downloader.File, always grabber.ConvertFormats) []int {
	if len(always) == 0 {
		return nil
	}
	sizes := make([]image.Point, len(pages))
	for i, page := range pages {
		if extFromContent(page.Data) == grabber.ConvertSVG && !always.Has(grabber.ConvertSVG) {
			return nil
		}
		sizes[i] = pageSize(page.Data)
	}
	return splitPairs(sizes)
}

// reportJoined reports the progress steps the joined pairs take away from the
// archive, one each, so the progress still reaches the pages downloaded
func reportJoined(progress func(page, progress int), joined int) {
	if progress == nil {
		return
	}
	for range joined {
		progress(1, 0)
	}
}

// downloadedPages counts the pages of chapters as they were downloaded, before
// any are joined
func downloadedPages(chapters []*DownloadedChapter) int {
	n := 0
	for _, c := range chapters {
		n += len(c.Files)
	}
	return n
}
