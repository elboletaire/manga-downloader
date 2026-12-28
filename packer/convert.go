// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"

	// registers the AVIF decoder with image.Decode (both the "avif" still and
	// "avis" image sequence brands). Its registered decoder returns the first
	// frame only, which is what we want: no e-reader renders animated AVIF at
	// all, so a single frame beats an unreadable page.
	_ "github.com/gen2brain/avif"
	// registers the WebP decoder with image.Decode
	_ "golang.org/x/image/webp"
)

// decodeImage decodes an encoded image, picking the decoder from its magic
// bytes. Every decoder is reached through here, so the AVIF backend can be
// swapped in one place.
func decodeImage(data []byte) (image.Image, error) {
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if format == "webp" {
		return expandWebPRange(img), nil
	}
	return img, nil
}

// lumaToFull and chromaToFull map limited-range values to full range, as
// libwebp's lossy WebP planes are (Y 16-235, chroma 16-240). Rounding each
// plane apart can differ from libwebp by about one level.
var lumaToFull, chromaToFull [256]uint8

func init() {
	for v := range 256 {
		lumaToFull[v] = clampByte(math.Round(float64(v-16) * 255 / 219))
		chromaToFull[v] = clampByte(math.Round(float64(v-128)*255/224 + 128))
	}
}

// clampByte returns v limited to 0-255
func clampByte(v float64) uint8 {
	return uint8(math.Max(0, math.Min(255, v)))
}

// expandWebPRange maps a lossy WebP's planes to the full range Go reads YCbCr
// as, so its white is 255, not 235. The type stays YCbCr for jpeg.Encode's fast
// path; a lossless WebP isn't YCbCr and is returned as it is.
func expandWebPRange(img image.Image) image.Image {
	var ycc *image.YCbCr
	switch m := img.(type) {
	case *image.YCbCr:
		ycc = m
	case *image.NYCbCrA:
		ycc = &m.YCbCr
	default:
		return img
	}
	for i, v := range ycc.Y {
		ycc.Y[i] = lumaToFull[v]
	}
	for i, v := range ycc.Cb {
		ycc.Cb[i] = chromaToFull[v]
	}
	for i, v := range ycc.Cr {
		ycc.Cr[i] = chromaToFull[v]
	}
	return img
}

// convertToJPEG decodes an image and re-encodes it as JPEG at the given
// quality, so pages served in formats dedicated e-readers can't display (AVIF,
// and optionally WebP) end up in an archive they can actually open.
func convertToJPEG(data []byte, quality int) ([]byte, error) {
	img, err := decodeImage(data)
	if err != nil {
		return nil, fmt.Errorf("decoding image: %w", err)
	}

	buf := &bytes.Buffer{}
	if err := jpeg.Encode(buf, flattenAlpha(img), &jpeg.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("encoding jpeg: %w", err)
	}

	return buf.Bytes(), nil
}

// flattenAlpha composites img onto an opaque white background, since JPEG has
// no alpha channel and jpeg.Encode drops it rather than compositing: without
// this, the {0,0,0,0} transparent pixels AVIF/WebP pages use would be encoded
// as solid black. Images that are already opaque are returned untouched, so a
// lossy webp's *image.YCbCr keeps jpeg.Encode's no-conversion fast path
// instead of being round-tripped through RGBA.
func flattenAlpha(img image.Image) image.Image {
	if opaque, ok := img.(interface{ Opaque() bool }); ok && opaque.Opaque() {
		return img
	}

	// the source bounds don't necessarily start at (0,0), so the destination is
	// allocated from its size and drawn from its Min corner
	bounds := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, bounds.Min, draw.Over)

	return dst
}
