// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/rand"
	"testing"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/gen2brain/avif"
)

// gradientImage builds an opaque test image, synthesized rather than loaded
// from a fixture file (the repo has no testdata convention)
func gradientImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 16), G: uint8(y * 16), B: 128, A: 255})
		}
	}
	return img
}

// avifBytes encodes img as AVIF, so tests get a real AVIF fixture without a
// testdata file. Keep the images tiny: the encoder runs under wazero, so a
// large one makes the test suite crawl.
func avifBytes(t *testing.T, img image.Image) []byte {
	t.Helper()

	buf := &bytes.Buffer{}
	if err := avif.Encode(buf, img, avif.Options{Quality: 60, Speed: 10}); err != nil {
		t.Fatalf("encoding the avif fixture: %s", err)
	}

	return buf.Bytes()
}

// pngBytes encodes img as PNG, for the cases that need a losslessly encoded
// fixture (transparency assertions can't survive a lossy encoder)
func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()

	buf := &bytes.Buffer{}
	if err := png.Encode(buf, img); err != nil {
		t.Fatalf("encoding the png fixture: %s", err)
	}

	return buf.Bytes()
}

// gifBytes encodes img as GIF, for the cases that check --compress leaves one alone
func gifBytes(t *testing.T, img image.Image) []byte {
	t.Helper()

	buf := &bytes.Buffer{}
	if err := gif.Encode(buf, img, nil); err != nil {
		t.Fatalf("encoding the gif fixture: %s", err)
	}

	return buf.Bytes()
}

// flatImage is one colour, which PNG packs to a few bytes: its JPEG, with
// headers and tables, comes out bigger
func flatImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 200, B: 200, A: 255})
		}
	}
	return img
}

// noisyImage is pseudo-random pixels, which PNG can't compress at all, so its
// JPEG comes out smaller. Seeded, so the fixture is the same on every run.
func noisyImage(w, h int) *image.NRGBA {
	rnd := rand.New(rand.NewSource(1))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(rnd.Intn(256)), G: uint8(rnd.Intn(256)), B: uint8(rnd.Intn(256)), A: 255})
		}
	}
	return img
}

func jpegBytes(t *testing.T, img image.Image) []byte {
	t.Helper()

	buf := &bytes.Buffer{}
	if err := jpeg.Encode(buf, img, nil); err != nil {
		t.Fatalf("encoding the jpeg fixture: %s", err)
	}

	return buf.Bytes()
}

func TestConvertToJPEG(t *testing.T) {
	data, err := convertToJPEG(avifBytes(t, gradientImage(16, 16)), grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("convertToJPEG returned an unexpected error: %s", err)
	}

	if got := extFromContent(data); got != "jpg" {
		t.Errorf("converted image is %q, want %q", got, "jpg")
	}

	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the converted image doesn't decode as jpeg: %s", err)
	}
	if got := img.Bounds().Size(); got.X != 16 || got.Y != 16 {
		t.Errorf("converted image is %v, want 16x16", got)
	}
}

// TestConvertToJPEGFlattensTransparencyOntoWhite covers the trap that makes
// this conversion look fine in an extension check and awful on screen: JPEG
// has no alpha channel and jpeg.Encode doesn't composite, it just drops it.
// Transparent pixels are almost always stored as {0,0,0,0}, so without
// flattening they'd come out solid black - a page with transparent margins
// would end up with black bars.
func TestConvertToJPEGFlattensTransparencyOntoWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			if x < 2 {
				img.SetNRGBA(x, y, color.NRGBA{}) // fully transparent
			} else {
				img.SetNRGBA(x, y, color.NRGBA{A: 255}) // opaque black
			}
		}
	}

	// encoded as png rather than avif: the lossy avif encoder doesn't preserve
	// the sharp transparent/opaque split faithfully enough to assert on
	data, err := convertToJPEG(pngBytes(t, img), grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("convertToJPEG returned an unexpected error: %s", err)
	}

	decoded, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the converted image doesn't decode as jpeg: %s", err)
	}

	transparent, _, _, _ := decoded.At(0, 0).RGBA()
	if transparent>>8 < 200 {
		t.Errorf("transparent pixel converted to %d, want it flattened onto white (>200)", transparent>>8)
	}

	opaque, _, _, _ := decoded.At(3, 0).RGBA()
	if opaque>>8 > 60 {
		t.Errorf("opaque black pixel converted to %d, want it left black (<60)", opaque>>8)
	}
}

// TestFlattenAlphaPreservesOpaqueImage pins that an already-opaque image is
// returned untouched, so a lossy webp's *image.YCbCr keeps jpeg.Encode's
// no-conversion fast path instead of being round-tripped through RGBA
func TestFlattenAlphaPreservesOpaqueImage(t *testing.T) {
	img := gradientImage(4, 4)
	if got := flattenAlpha(img); got != image.Image(img) {
		t.Error("flattenAlpha copied an already-opaque image, want it returned as-is")
	}
}

// TestConvertToJPEGQuality pins that the quality is what the encoder gets:
// a lower one gives a smaller file, so a --jpeg-quality change is visible
func TestConvertToJPEGQuality(t *testing.T) {
	page := pngBytes(t, noisyImage(64, 64))

	low, err := convertToJPEG(page, 10)
	if err != nil {
		t.Fatalf("convertToJPEG at quality 10 returned an unexpected error: %s", err)
	}
	high, err := convertToJPEG(page, 95)
	if err != nil {
		t.Fatalf("convertToJPEG at quality 95 returned an unexpected error: %s", err)
	}

	if len(low) >= len(high) {
		t.Errorf("quality 10 gave %d bytes, quality 95 gave %d, want the lower quality smaller", len(low), len(high))
	}
}

func TestNamePagesConvertsListedFormats(t *testing.T) {
	realAvif := avifBytes(t, gradientImage(16, 16))
	flatPng := pngBytes(t, flatImage(64, 64))
	noisyPng := pngBytes(t, noisyImage(64, 64))
	realJpeg := jpegBytes(t, gradientImage(4, 4))
	// enough of a header for the sniffing to report "webp"; it's never decoded
	// in the cases below, which is exactly what's being asserted
	webpHeader := []byte("RIFF\x00\x00\x00\x00WEBPVP8 stub")

	cases := []struct {
		name        string
		page        []byte
		always      grabber.ConvertFormats
		whenSmaller grabber.ConvertFormats
		wantName    string
		// wantUntouched asserts the page bytes went in and came out identical,
		// which an extension-only assertion can't catch
		wantUntouched bool
	}{
		{"avif is converted when listed", realAvif, grabber.ConvertFormats{grabber.ConvertAVIF: true}, nil, "000.jpg", false},
		{"avif is kept when not listed", realAvif, grabber.ConvertFormats{}, nil, "000.avif", true},
		{"webp is kept when not listed", webpHeader, grabber.ConvertFormats{grabber.ConvertAVIF: true}, nil, "000.webp", true},
		// without --compress a jpeg page is never re-encoded, that's generation loss for nothing
		{"jpeg is never re-encoded when not compressing", realJpeg, grabber.ConvertFormats{grabber.ConvertAVIF: true, grabber.ConvertWebP: true}, nil, "000.jpg", true},
		{"png is never converted when not listed", flatPng, grabber.ConvertFormats{grabber.ConvertAVIF: true, grabber.ConvertWebP: true}, nil, "000.png", true},
		{"png is kept when its jpeg is bigger", flatPng, nil, grabber.ConvertFormats{"png": true}, "000.png", true},
		{"png is converted when its jpeg is smaller", noisyPng, nil, grabber.ConvertFormats{"png": true}, "000.jpg", false},
	}

	for _, c := range cases {
		named := namePages([]*downloader.File{{Data: c.page}}, c.always, c.whenSmaller, grabber.JPEGQualityDefault, FormatCBZ)

		if len(named) != 1 {
			t.Fatalf("%s: namePages returned %d files, want 1", c.name, len(named))
		}
		if named[0].Name != c.wantName {
			t.Errorf("%s: page named %q, want %q", c.name, named[0].Name, c.wantName)
		}
		if untouched := bytes.Equal(named[0].Data, c.page); untouched != c.wantUntouched {
			t.Errorf("%s: page bytes untouched = %v, want %v", c.name, untouched, c.wantUntouched)
		}
	}
}

// TestNamePagesCompressJPEG pins that --compress re-encodes JPEG pages at the
// quality given, keeping the original when the re-encode isn't smaller
func TestNamePagesCompressJPEG(t *testing.T) {
	_, whenSmaller := pageFormats(FormatCBZ, grabber.ConvertFormats{}, true)

	noisy := jpegBytes(t, noisyImage(64, 64))
	named := namePages([]*downloader.File{{Data: noisy}}, nil, whenSmaller, 40, FormatCBZ)
	if named[0].Name != "000.jpg" || bytes.Equal(named[0].Data, noisy) {
		t.Errorf("a jpeg at quality 40 was named %q (untouched %v), want it re-encoded to 000.jpg",
			named[0].Name, bytes.Equal(named[0].Data, noisy))
	}
	if len(named[0].Data) >= len(noisy) {
		t.Errorf("re-encoded jpeg is %d bytes, want it smaller than the %d-byte original", len(named[0].Data), len(noisy))
	}

	smooth := jpegBytes(t, gradientImage(64, 64))
	named = namePages([]*downloader.File{{Data: smooth}}, nil, whenSmaller, 95, FormatCBZ)
	if named[0].Name != "000.jpg" || !bytes.Equal(named[0].Data, smooth) {
		t.Errorf("a jpeg whose re-encode at quality 95 is bigger was named %q (untouched %v), want the original kept",
			named[0].Name, bytes.Equal(named[0].Data, smooth))
	}
}

// TestNamePagesCompressFormats pins which formats --compress re-encodes: every
// one but GIF, and each only when its JPEG isn't bigger
func TestNamePagesCompressFormats(t *testing.T) {
	_, whenSmaller := pageFormats(FormatCBZ, grabber.ConvertFormats{}, true)

	// flat art is much smaller as AVIF or PNG than as JPEG, so these are kept
	flatAvif := avifBytes(t, flatImage(64, 64))
	flatPng := pngBytes(t, flatImage(64, 64))
	if got := extFromContent(flatAvif); got != "avif" {
		t.Fatalf("avif fixture sniffs as %q, want avif", got)
	}

	named := namePages([]*downloader.File{{Data: flatAvif}}, nil, whenSmaller, grabber.JPEGQualityDefault, FormatCBZ)
	if named[0].Name != "000.avif" || !bytes.Equal(named[0].Data, flatAvif) {
		t.Errorf("a flat avif under --compress was named %q, want the original 000.avif kept", named[0].Name)
	}

	named = namePages([]*downloader.File{{Data: flatPng}}, nil, whenSmaller, grabber.JPEGQualityDefault, FormatCBZ)
	if named[0].Name != "000.png" || !bytes.Equal(named[0].Data, flatPng) {
		t.Errorf("a flat png under --compress was named %q, want the original 000.png kept", named[0].Name)
	}

	// tinyWebP is lossless and tiny, so its JPEG comes out bigger
	named = namePages([]*downloader.File{{Data: tinyWebP}}, nil, whenSmaller, grabber.JPEGQualityDefault, FormatCBZ)
	if named[0].Name != "000.webp" || !bytes.Equal(named[0].Data, tinyWebP) {
		t.Errorf("a tiny webp under --compress was named %q, want the original 000.webp kept", named[0].Name)
	}

	gif := gifBytes(t, flatImage(64, 64))
	named = namePages([]*downloader.File{{Data: gif}}, nil, whenSmaller, grabber.JPEGQualityDefault, FormatCBZ)
	if named[0].Name != "000.gif" || !bytes.Equal(named[0].Data, gif) {
		t.Errorf("a gif under --compress was named %q, want it left alone as 000.gif", named[0].Name)
	}
}

// TestNamePagesConvertImagesWinsOverCompress pins the precedence: a format
// --convert-images (or EPUB's AVIF) asks for is always converted, even when
// the JPEG is bigger, and only the formats --compress alone adds keep their
// original when it is
func TestNamePagesConvertImagesWinsOverCompress(t *testing.T) {
	flatAvif := avifBytes(t, flatImage(64, 64))

	always, whenSmaller := pageFormats(FormatCBZ, grabber.ConvertFormats{grabber.ConvertAVIF: true}, true)
	if !always.Has(grabber.ConvertAVIF) || whenSmaller.Has(grabber.ConvertAVIF) {
		t.Fatalf("avif with convert-images and compress: always %v, whenSmaller %v, want avif only in always", always, whenSmaller)
	}

	named := namePages([]*downloader.File{{Data: flatAvif}}, always, whenSmaller, grabber.JPEGQualityDefault, FormatCBZ)
	if named[0].Name != "000.jpg" {
		t.Errorf("avif with convert-images and compress named %q, want it converted to 000.jpg", named[0].Name)
	}

	// EPUB converts AVIF whatever --convert-images says, so --compress doesn't keep it either
	always, whenSmaller = pageFormats(FormatEPUB, grabber.ConvertFormats{}, true)
	named = namePages([]*downloader.File{{Data: flatAvif}}, always, whenSmaller, grabber.JPEGQualityDefault, FormatEPUB)
	if named[0].Name != "000.jpg" {
		t.Errorf("avif for EPUB with compress named %q, want it converted to 000.jpg", named[0].Name)
	}
}

// TestNamePagesCompressWithoutConvertImages pins that --convert-images none
// still lets --compress shrink pages
func TestNamePagesCompressWithoutConvertImages(t *testing.T) {
	noisyPng := pngBytes(t, noisyImage(64, 64))

	formats, err := grabber.ParseConvertFormats("none")
	if err != nil {
		t.Fatalf("parsing none: %s", err)
	}
	always, whenSmaller := pageFormats(FormatCBZ, formats, true)
	if len(always) != 0 {
		t.Errorf("none converts %v, want nothing always converted", always)
	}

	named := namePages([]*downloader.File{{Data: noisyPng}}, always, whenSmaller, grabber.JPEGQualityDefault, FormatCBZ)
	if named[0].Name != "000.jpg" {
		t.Errorf("a noisy png under none + compress named %q, want 000.jpg", named[0].Name)
	}
}

// tinyWebP is a real WebP file inlined as bytes: x/image/webp is decode-only,
// so a fixture can't be generated at runtime like the avif one. Lifted from
// golang.org/x/image@v0.44.0/webp's own testdata (gopher-doc.1bpp.lossless.webp,
// the smallest file there).
var tinyWebP = []byte{
	0x52, 0x49, 0x46, 0x46, 0xb2, 0x01, 0x00, 0x00, 0x57, 0x45, 0x42, 0x50, 0x56, 0x50, 0x38, 0x4c,
	0xa5, 0x01, 0x00, 0x00, 0x2f, 0x4a, 0xc0, 0x18, 0x00, 0x0f, 0x30, 0xff, 0xf3, 0x3f, 0xff, 0xf3,
	0x1f, 0x78, 0x90, 0x24, 0x6d, 0x7b, 0xda, 0x48, 0x6e, 0xe6, 0xf1, 0x0d, 0xc6, 0x7d, 0x84, 0x81,
	0x25, 0xe9, 0x30, 0x43, 0x3b, 0x66, 0xfc, 0x87, 0x19, 0x96, 0x0c, 0x27, 0x99, 0x62, 0x26, 0x9f,
	0x60, 0x4a, 0xed, 0xa1, 0x66, 0x06, 0xd9, 0xd5, 0x8a, 0xbe, 0xaa, 0xff, 0xff, 0x15, 0x3a, 0x41,
	0x44, 0xff, 0x19, 0xb8, 0x6d, 0xa4, 0xc8, 0xbb, 0xc7, 0x38, 0xf0, 0x0a, 0xc4, 0xa3, 0xaf, 0x81,
	0xdf, 0x31, 0x4a, 0x62, 0x59, 0xf7, 0xa6, 0xa0, 0xa5, 0x48, 0x22, 0x97, 0xd1, 0xb7, 0xa0, 0x15,
	0x30, 0x17, 0x14, 0xe2, 0xd7, 0x1d, 0x2c, 0x85, 0xf1, 0xc0, 0x8d, 0x71, 0x91, 0x06, 0xe0, 0xec,
	0xb0, 0xb8, 0x0e, 0x0a, 0x55, 0x57, 0xc9, 0x0a, 0x20, 0x2b, 0x53, 0xb1, 0x80, 0x80, 0x92, 0x3c,
	0xfa, 0x52, 0x4f, 0xfc, 0xe2, 0x8c, 0x4f, 0xf7, 0xc1, 0x02, 0x37, 0xaf, 0x83, 0x57, 0x18, 0x07,
	0xb6, 0x15, 0x90, 0x5b, 0x96, 0x81, 0xad, 0xa5, 0xc8, 0xf8, 0xb9, 0x23, 0x41, 0xc5, 0xcb, 0x96,
	0x13, 0xa5, 0x62, 0x07, 0x83, 0x44, 0x59, 0xa6, 0x49, 0xe2, 0x45, 0x55, 0xbd, 0xa1, 0xd1, 0xc0,
	0x28, 0xec, 0x28, 0xb1, 0x6b, 0x8e, 0x19, 0xdc, 0x48, 0xca, 0x7d, 0x8e, 0xbd, 0xa0, 0x83, 0xbe,
	0x18, 0x3f, 0xc1, 0xee, 0x93, 0xc1, 0xa7, 0x4f, 0x04, 0xf6, 0xea, 0x05, 0x5e, 0x7c, 0x32, 0xc2,
	0xe6, 0x30, 0x9f, 0x32, 0x66, 0x73, 0x96, 0x93, 0xc4, 0x91, 0xcf, 0x83, 0x7e, 0x42, 0x8c, 0x8f,
	0x2f, 0xe3, 0x27, 0x6a, 0x6c, 0xcc, 0xbd, 0xc1, 0x35, 0xac, 0x73, 0x44, 0xaf, 0xdd, 0x45, 0xf4,
	0x62, 0x99, 0x3d, 0x55, 0x1c, 0x4b, 0xdc, 0x3b, 0x3e, 0x18, 0x47, 0xdf, 0xab, 0x2e, 0x07, 0xda,
	0x8f, 0x79, 0x86, 0xff, 0xa0, 0xb9, 0x3a, 0x72, 0xe4, 0xe2, 0x27, 0x4c, 0x0e, 0x2b, 0x79, 0xb9,
	0x87, 0x57, 0x0a, 0x8d, 0x6e, 0x84, 0x55, 0x90, 0x98, 0x30, 0xae, 0xdd, 0xc5, 0xc2, 0x82, 0x05,
	0xd8, 0x0f, 0xf4, 0x79, 0x0a, 0xaf, 0xd8, 0x24, 0x00, 0xed, 0x8f, 0xf0, 0x62, 0x99, 0x19, 0x65,
	0x5d, 0x20, 0x06, 0xad, 0x41, 0xaf, 0xb5, 0x20, 0x3a, 0x6d, 0xea, 0xac, 0xa8, 0xad, 0x5c, 0x1d,
	0xcb, 0x4d, 0x71, 0x75, 0x6f, 0x09, 0x91, 0xf9, 0x3a, 0xc6, 0x31, 0x17, 0x99, 0x54, 0x10, 0xf8,
	0x74, 0x1d, 0x16, 0xbe, 0x8e, 0x2a, 0x12, 0x0d, 0xdf, 0x87, 0x57, 0x5a, 0xad, 0x3e, 0xd2, 0xaa,
	0xfa, 0x10, 0x94, 0x82, 0x79, 0xe5, 0x4b, 0x1f, 0xdf, 0xa0, 0xbc, 0x64, 0xcb, 0xca, 0xa3, 0x3a,
	0xe4, 0xf4, 0x38, 0xe2, 0x28, 0x73, 0x95, 0x35, 0xf1, 0x40, 0xa8, 0xca, 0x6c, 0x0b, 0xec, 0x85,
	0x78, 0x22, 0xaf, 0xb2, 0xe2, 0x97, 0xdc, 0x38, 0x2f, 0x66, 0xef, 0x33, 0x27, 0x26, 0x8d, 0x07,
	0x2a, 0x5d, 0xa3, 0x02, 0x3b, 0xa0, 0x65, 0x63, 0x6f, 0x22, 0xf8, 0x53, 0x8b, 0xcd, 0xb7, 0xc8,
	0xd6, 0xf1, 0x2a, 0xc4, 0x08, 0x68, 0xb6, 0x87, 0x00, 0x00,
}

// TestNamePagesConvertsWebP runs a real WebP page through the unstubbed
// pipeline. Besides the routing, this is what pins the load-bearing blank
// import of x/image/webp in convert.go: with the decoder stubbed, removing
// that import would fail no test while silently downgrading webp conversion
// to "kept original + warning" at runtime.
func TestNamePagesConvertsWebP(t *testing.T) {
	if got := extFromContent(tinyWebP); got != "webp" {
		t.Fatalf("fixture sniffs as %q, want %q", got, "webp")
	}

	named := namePages([]*downloader.File{{Data: tinyWebP}}, grabber.ConvertFormats{grabber.ConvertWebP: true}, nil, grabber.JPEGQualityDefault, FormatCBZ)

	if named[0].Name != "000.jpg" {
		t.Errorf("page named %q, want %q", named[0].Name, "000.jpg")
	}
	if got := extFromContent(named[0].Data); got != "jpg" {
		t.Errorf("converted page is %q, want %q", got, "jpg")
	}
}

// TestNamePagesKeepsOriginalOnConversionFailure pins the failure contract: a
// page that can't be converted keeps its original bytes *and* its original
// extension. Aborting instead would lose the whole chapter (the whole bundle,
// in bundle mode) over one bad page, and naming undecodable bytes .jpg would
// just move the failure somewhere more confusing.
func TestNamePagesKeepsOriginalOnConversionFailure(t *testing.T) {
	// sniffs as avif, but there's nothing decodable behind the header
	page := append([]byte{0x00, 0x00, 0x00, 0x1c, 'f', 't', 'y', 'p', 'a', 'v', 'i', 'f'}, []byte("truncated")...)

	named := namePages([]*downloader.File{{Data: page}}, grabber.ConvertFormats{grabber.ConvertAVIF: true}, nil, grabber.JPEGQualityDefault, FormatCBZ)

	if named[0].Name != "000.avif" {
		t.Errorf("page named %q, want %q", named[0].Name, "000.avif")
	}
	if !bytes.Equal(named[0].Data, page) {
		t.Error("page bytes were modified, want the original kept as-is")
	}
}

// lossyWebP is a 16x16 lossy WebP, white on the left half and black on the
// right, encoded by Pillow's libwebp: libwebp decodes its white as 255 and its
// black as 0. x/image/webp reads the same planes with libwebp's limited range.
var lossyWebP = []byte{
	0x52, 0x49, 0x46, 0x46, 0x28, 0x00, 0x00, 0x00, 0x57, 0x45, 0x42, 0x50,
	0x56, 0x50, 0x38, 0x20, 0x1c, 0x00, 0x00, 0x00, 0x50, 0x01, 0x00, 0x9d,
	0x01, 0x2a, 0x10, 0x00, 0x10, 0x00, 0x01, 0x40, 0x26, 0x25, 0xa4, 0x00,
	0x04, 0x74, 0x00, 0x00, 0xfd, 0xb3, 0xff, 0xfd, 0x8c, 0xa0, 0x00, 0x00,
}

// lossyAlphaWebP is a 16x16 lossy WebP with alpha: opaque black on the left
// half and fully transparent on the right, which flatten onto white.
var lossyAlphaWebP = []byte{
	0x52, 0x49, 0x46, 0x46, 0x50, 0x00, 0x00, 0x00, 0x57, 0x45, 0x42, 0x50,
	0x56, 0x50, 0x38, 0x58, 0x0a, 0x00, 0x00, 0x00, 0x10, 0x00, 0x00, 0x00,
	0x0f, 0x00, 0x00, 0x0f, 0x00, 0x00, 0x41, 0x4c, 0x50, 0x48, 0x12, 0x00,
	0x00, 0x00, 0x01, 0x0f, 0x30, 0xff, 0x11, 0x11, 0x42, 0x2c, 0x98, 0xcc,
	0x5f, 0xba, 0x3b, 0x83, 0x88, 0xfe, 0x47, 0x2e, 0x56, 0x50, 0x38, 0x20,
	0x18, 0x00, 0x00, 0x00, 0x30, 0x01, 0x00, 0x9d, 0x01, 0x2a, 0x10, 0x00,
	0x10, 0x00, 0x01, 0x40, 0x26, 0x25, 0xa4, 0x00, 0x03, 0x70, 0x00, 0xfe,
	0xfd, 0x36, 0x68, 0x00,
}

// grayAt returns the red channel of the pixel at (x, y), for checks on the
// greyscale fixtures above, where red equals green and blue
func grayAt(img image.Image, x, y int) int {
	r, _, _, _ := img.At(x, y).RGBA()
	return int(r >> 8)
}

// TestDecodeLossyWebPFullRange pins that a lossy WebP's planes are read as full
// range, as libwebp reads them: white is 255 and black is 0, not 235 and 16.
// The decode stays YCbCr, so jpeg.Encode keeps its fast path.
func TestDecodeLossyWebPFullRange(t *testing.T) {
	img, err := decodeImage(lossyWebP)
	if err != nil {
		t.Fatalf("decodeImage: %s", err)
	}
	if _, ok := img.(*image.YCbCr); !ok {
		t.Fatalf("decoded to %T, want *image.YCbCr", img)
	}
	if got := grayAt(img, 2, 2); got < 253 {
		t.Errorf("white is %d, want 255 (+-2)", got)
	}
	if got := grayAt(img, 13, 13); got > 2 {
		t.Errorf("black is %d, want 0 (+-2)", got)
	}
}

// TestLossyWebPConvertsFullRange covers the --convert-images webp path, which
// writes the decoded page as JPEG: its white must come out white too.
func TestLossyWebPConvertsFullRange(t *testing.T) {
	data, err := convertToJPEG(lossyWebP, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("convertToJPEG: %s", err)
	}
	img := decodeSVGResult(t, data)
	if got := grayAt(img, 2, 2); got < 250 {
		t.Errorf("white is %d in the jpeg, want about 255", got)
	}
	if got := grayAt(img, 13, 13); got > 5 {
		t.Errorf("black is %d in the jpeg, want about 0", got)
	}
}

// TestLossyAlphaWebPFullRange pins the NYCbCrA case: the planes are expanded
// too, and flattening onto white leaves the transparent half white.
func TestLossyAlphaWebPFullRange(t *testing.T) {
	img, err := decodeImage(lossyAlphaWebP)
	if err != nil {
		t.Fatalf("decodeImage: %s", err)
	}
	flat := flattenAlpha(img)
	if got := grayAt(flat, 2, 2); got > 2 {
		t.Errorf("opaque black is %d, want 0", got)
	}
	if got := grayAt(flat, 13, 13); got < 253 {
		t.Errorf("transparent area is %d after flattening, want 255", got)
	}
}

// TestLosslessWebPUnchanged pins that only lossy WebP is expanded: a lossless
// one decodes as it did, and a JPEG keeps its planes.
func TestLosslessWebPUnchanged(t *testing.T) {
	got, err := decodeImage(tinyWebP)
	if err != nil {
		t.Fatalf("decodeImage: %s", err)
	}
	want, _, err := image.Decode(bytes.NewReader(tinyWebP))
	if err != nil {
		t.Fatalf("image.Decode: %s", err)
	}
	if fmt.Sprintf("%T", got) != fmt.Sprintf("%T", want) {
		t.Fatalf("lossless decodes to %T, want %T", got, want)
	}
	b := want.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if got.At(x, y) != want.At(x, y) {
				t.Fatalf("pixel (%d,%d) changed: %v, want %v", x, y, got.At(x, y), want.At(x, y))
			}
		}
	}

	jpg := jpegBytes(t, gradientImage(16, 16))
	plain, _, err := image.Decode(bytes.NewReader(jpg))
	if err != nil {
		t.Fatalf("image.Decode jpeg: %s", err)
	}
	decoded, err := decodeImage(jpg)
	if err != nil {
		t.Fatalf("decodeImage jpeg: %s", err)
	}
	if decoded.At(5, 5) != plain.At(5, 5) {
		t.Errorf("jpeg pixel changed: %v, want %v", decoded.At(5, 5), plain.At(5, 5))
	}
}
