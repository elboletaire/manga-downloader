// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer/imgfmt"
)

// svgPageOf wraps body in an svg root of the given size, so a test states
// only the elements it cares about.
func svgPageOf(width, height int, body string) []byte {
	return []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">%s</svg>`, width, height, width, height, body))
}

// solidImage returns a w x h image filled with c
func solidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:i+4], []byte{c.R, c.G, c.B, c.A})
	}
	return img
}

// dataHref returns the href of a PNG data URI holding data
func dataHref(data []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

// decodeSVGResult decodes the JPEG rasterizeSVG returned and checks its format
func decodeSVGResult(t *testing.T, data []byte) image.Image {
	t.Helper()

	if got := imgfmt.Sniff(data); got != "jpg" {
		t.Fatalf("result sniffs as %q, want jpg", got)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the result doesn't decode as jpeg: %s", err)
	}
	return img
}

// assertPixel checks the pixel at (x, y) is close to want, JPEG and AVIF
// losses allowed for
func assertPixel(t *testing.T, img image.Image, x, y int, want color.NRGBA) {
	t.Helper()

	r, g, b, _ := img.At(x, y).RGBA()
	got := color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
	const tolerance = 8
	near := func(a, b uint8) bool {
		return int(a)-int(b) <= tolerance && int(b)-int(a) <= tolerance
	}
	if !near(got.R, want.R) || !near(got.G, want.G) || !near(got.B, want.B) {
		t.Errorf("pixel (%d,%d) = %v, want about %v", x, y, got, want)
	}
}

var (
	red   = color.NRGBA{200, 30, 30, 255}
	blue  = color.NRGBA{30, 40, 200, 255}
	white = color.NRGBA{255, 255, 255, 255}
	green = color.NRGBA{30, 180, 60, 255}
)

func TestRasterizeStackedTiles(t *testing.T) {
	page := svgPageOf(8, 8, fmt.Sprintf(
		`<image x="0" y="0" width="8" height="4" href="%s"/><image x="0" y="4" width="8" height="4" href="%s"/>`,
		dataHref(pngBytes(t, solidImage(8, 4, red))), dataHref(pngBytes(t, solidImage(8, 4, blue)))))

	data, err := rasterizeSVG(page, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("rasterizeSVG: %s", err)
	}
	img := decodeSVGResult(t, data)

	if got := img.Bounds(); got.Dx() != 8 || got.Dy() != 8 {
		t.Fatalf("canvas is %dx%d, want 8x8", got.Dx(), got.Dy())
	}
	assertPixel(t, img, 0, 0, red)
	assertPixel(t, img, 7, 7, blue)
}

// TestRasterizeToonkotsuShape mirrors the real pages: a forward <use>, a box one
// pixel taller than its tile, and a next tile overlapping that row. The seam
// must be the later tile's colour.
func TestRasterizeToonkotsuShape(t *testing.T) {
	top := avifBytes(t, solidImage(8, 4, red))
	bottom := avifBytes(t, solidImage(8, 4, blue))
	page := svgPageOf(8, 8, fmt.Sprintf(
		`<use href="#s0" y="3"/>`+
			`<image id="s0" x="0" y="0" width="8" height="5" preserveAspectRatio="none" href="data:image/avif;base64,%s"/>`+
			`<image id="s1" x="0" y="4" width="8" height="4" preserveAspectRatio="none" href="data:image/avif;base64,%s"/>`,
		base64.StdEncoding.EncodeToString(top), base64.StdEncoding.EncodeToString(bottom)))

	data, err := rasterizeSVG(page, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("rasterizeSVG: %s", err)
	}
	img := decodeSVGResult(t, data)

	for y := range 4 {
		assertPixel(t, img, 3, y, red)
	}
	for y := 4; y < 8; y++ {
		assertPixel(t, img, 3, y, blue)
	}
}

func TestRasterizeVisibleUse(t *testing.T) {
	page := svgPageOf(4, 2, fmt.Sprintf(
		`<defs><image id="t" x="0" y="0" width="2" height="2" href="%s"/></defs><use href="#t" x="2"/>`,
		dataHref(pngBytes(t, solidImage(2, 2, blue)))))

	data, err := rasterizeSVG(page, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("rasterizeSVG: %s", err)
	}
	img := decodeSVGResult(t, data)

	// the defs image is drawn only where the use places it
	assertPixel(t, img, 0, 0, white)
	assertPixel(t, img, 3, 1, blue)
}

func TestRasterizeViewBoxOffsetAndScale(t *testing.T) {
	page := []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="4" height="4" viewBox="10 20 2 2">`+
		`<image x="10" y="20" width="1" height="2" href="%s"/>`+
		`<image x="11" y="20" width="1" height="2" href="%s"/></svg>`,
		dataHref(pngBytes(t, solidImage(1, 2, red))), dataHref(pngBytes(t, solidImage(1, 2, blue)))))

	data, err := rasterizeSVG(page, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("rasterizeSVG: %s", err)
	}
	img := decodeSVGResult(t, data)

	assertPixel(t, img, 0, 0, red)
	assertPixel(t, img, 1, 3, red)
	assertPixel(t, img, 2, 0, blue)
	assertPixel(t, img, 3, 3, blue)
}

func TestRasterizeUncoveredCanvasAndTransparentTile(t *testing.T) {
	transparent := solidImage(2, 2, color.NRGBA{})
	page := svgPageOf(4, 2, fmt.Sprintf(`<image x="0" y="0" width="2" height="2" href="%s"/>`,
		dataHref(pngBytes(t, transparent))))

	data, err := rasterizeSVG(page, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("rasterizeSVG: %s", err)
	}
	img := decodeSVGResult(t, data)

	// neither the transparent tile nor the uncovered half may come out black
	assertPixel(t, img, 0, 0, white)
	assertPixel(t, img, 3, 1, white)
}

func TestRasterizeHrefForms(t *testing.T) {
	tile := pngBytes(t, solidImage(2, 2, green))
	encoded := base64.StdEncoding.EncodeToString(tile)
	wrapped := encoded[:len(encoded)/2] + "\n  " + encoded[len(encoded)/2:]
	forms := map[string]string{
		"xlink:href": fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="2" height="2"><image width="2" height="2" xlink:href="data:image/png;base64,%s"/></svg>`, encoded),
		"newlines":   fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="2" height="2"><image width="2" height="2" href="data:image/png;base64,%s"/></svg>`, wrapped),
		"unpadded":   fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="2" height="2"><image width="2" height="2" href="data:image/png;base64,%s"/></svg>`, strings.TrimRight(encoded, "=")),
	}
	for name, page := range forms {
		t.Run(name, func(t *testing.T) {
			data, err := rasterizeSVG([]byte(page), grabber.JPEGQualityDefault)
			if err != nil {
				t.Fatalf("rasterizeSVG: %s", err)
			}
			assertPixel(t, decodeSVGResult(t, data), 1, 1, green)
		})
	}
}

func TestRasterizeMeetCentresTile(t *testing.T) {
	// a 1x1 tile in an 8x4 box fits at 4x4, centred, without preserveAspectRatio.
	// The checked pixels sit inside JPEG's 2x2 chroma blocks, away from the edges.
	page := svgPageOf(8, 4, fmt.Sprintf(`<image width="8" height="4" href="%s"/>`,
		dataHref(pngBytes(t, solidImage(1, 1, red)))))

	data, err := rasterizeSVG(page, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("rasterizeSVG: %s", err)
	}
	img := decodeSVGResult(t, data)

	assertPixel(t, img, 1, 1, white)
	assertPixel(t, img, 2, 2, red)
	assertPixel(t, img, 5, 0, red)
	assertPixel(t, img, 6, 3, white)
}

func TestRasterizeWidthPercentUsesViewBox(t *testing.T) {
	page := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="100%%" height="100%%" viewBox="0 0 4 2"><image width="4" height="2" href="%s"/></svg>`,
		dataHref(pngBytes(t, solidImage(4, 2, red))))

	data, err := rasterizeSVG([]byte(page), grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("rasterizeSVG: %s", err)
	}
	if got := decodeSVGResult(t, data).Bounds(); got.Dx() != 4 || got.Dy() != 2 {
		t.Errorf("canvas is %dx%d, want 4x2 from the viewBox", got.Dx(), got.Dy())
	}
}

func TestRasterizeRejects(t *testing.T) {
	tile := dataHref(pngBytes(t, solidImage(1, 1, red)))
	svgTile := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))

	// a PNG whose header claims 65535 x 65535 pixels, with its CRC fixed up so
	// the header reaches the size check rather than the checksum
	huge := pngBytes(t, solidImage(1, 1, red))
	binary.BigEndian.PutUint32(huge[16:20], 65535)
	binary.BigEndian.PutUint32(huge[20:24], 65535)
	binary.BigEndian.PutUint32(huge[29:33], crc32.ChecksumIEEE(huge[12:29]))

	var manyImages strings.Builder
	for range svgMaxElements + 1 {
		manyImages.WriteString(`<image width="1" height="1"/>`)
	}

	tests := []struct {
		name    string
		page    []byte
		wantErr string
	}{
		{"rect element", svgPageOf(4, 4, `<rect width="4" height="4"/>`), "unsupported element <rect>"},
		{"transform attribute", svgPageOf(4, 4, fmt.Sprintf(`<image width="4" height="4" transform="scale(2)" href="%s"/>`, tile)), `"transform"`},
		{"text in the subset", svgPageOf(4, 4, `<text>hi</text>`), "unsupported element <text>"},
		{"nested svg tile", svgPageOf(4, 4, fmt.Sprintf(`<image width="4" height="4" href="%s"/>`, svgTile)), "not a raster image"},
		{"non-base64 data URI", svgPageOf(4, 4, `<image width="4" height="4" href="data:image/png,raw"/>`), "is not base64"},
		{"use of a missing id", svgPageOf(4, 4, `<use href="#nothing"/>`), "does not name an image"},
		{"canvas wider than a JPEG", svgPageOf(70000, 1, fmt.Sprintf(`<image width="1" height="1" href="%s"/>`, tile)), "each side must be"},
		{"canvas area over the cap", svgPageOf(10000, 5000, fmt.Sprintf(`<image width="1" height="1" href="%s"/>`, tile)), "is over"},
		{"tile header over the cap", svgPageOf(4, 4, fmt.Sprintf(`<image width="4" height="4" href="%s"/>`, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(huge))), "over the limits"},
		{"too many elements", svgPageOf(4, 4, manyImages.String()), "image and use elements"},
		{"too many nodes", svgPageOf(4, 4, strings.Repeat("<g/>", svgMaxNodes)), "more than 10000 elements"},
		// 1.5M levels prove a clean refusal rather than a stack overflow
		{"nesting past the limit", svgPageOf(4, 4, strings.Repeat("<g>", 1_500_000)+strings.Repeat("</g>", 1_500_000)), "nested deeper than 32"},
		{"no raster images", svgPageOf(4, 4, `<g id="empty"/>`), "no raster images"},
		{"malformed xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><image></svg>`), "reading the svg"},
		{"custom entity", []byte(`<!DOCTYPE svg [<!ENTITY e "x">]><svg xmlns="http://www.w3.org/2000/svg" width="4" height="4"><image width="4" height="4" id="&e;"/></svg>`), "reading the svg"},
		{"letterboxed viewBox", []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="4" height="8" viewBox="0 0 4 2"><image width="4" height="2" href="%s"/></svg>`, tile)), "letterboxing"},
		{"http href", svgPageOf(4, 4, `<image width="4" height="4" href="http://127.0.0.1:1/tile.png"/>`), "is not a data URI"},
		{"unknown preserveAspectRatio", svgPageOf(4, 4, fmt.Sprintf(`<image width="4" height="4" preserveAspectRatio="xMinYMin slice" href="%s"/>`, tile)), "preserveAspectRatio"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := rasterizeSVG(tt.page, grabber.JPEGQualityDefault)
			if err == nil {
				t.Fatal("rasterizeSVG succeeded, want an error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

// TestRasterizeLargeScaledTile scales tiles whose box times side is over the
// CatmullRom cap: they render, and a huge off-canvas box allocates almost nothing.
func TestRasterizeLargeScaledTile(t *testing.T) {
	t.Run("a box far off the canvas", func(t *testing.T) {
		page := svgPageOf(1, 1, fmt.Sprintf(`<image x="-250000" width="500000" height="1" preserveAspectRatio="none" href="%s"/>`,
			dataHref(pngBytes(t, solidImage(1, 100, red)))))

		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		out, err := rasterizeSVG(page, grabber.JPEGQualityDefault)
		runtime.ReadMemStats(&after)
		if err != nil {
			t.Fatal(err)
		}
		assertPixel(t, decodeSVGResult(t, out), 0, 0, red)
		if grown := after.TotalAlloc - before.TotalAlloc; grown > 8<<20 {
			t.Errorf("rendering allocated %d bytes, want a few MB at most", grown)
		}
	})

	t.Run("a tall tile in a box one pixel taller", func(t *testing.T) {
		page := svgPageOf(800, 10001, fmt.Sprintf(`<image width="800" height="10001" preserveAspectRatio="none" href="%s"/>`,
			dataHref(pngBytes(t, solidImage(800, 10000, blue)))))

		out, err := rasterizeSVG(page, grabber.JPEGQualityDefault)
		if err != nil {
			t.Fatal(err)
		}
		img := decodeSVGResult(t, out)
		if b := img.Bounds(); b.Dx() != 800 || b.Dy() != 10001 {
			t.Fatalf("result is %v, want 800x10001", b)
		}
		assertPixel(t, img, 400, 5000, blue)
		assertPixel(t, img, 0, 10000, blue)
	})
}

// TestRasterizePaintedCap draws one tile over itself until the painted total
// is refused. Each draw is in bounds and needs no scaling, so only the cap stops it.
func TestRasterizePaintedCap(t *testing.T) {
	tile := pngBytes(t, solidImage(2000, 2000, red))
	body := fmt.Sprintf(`<defs><image id="t" width="2000" height="2000" href="%s"/></defs>`, dataHref(tile)) +
		strings.Repeat(`<use href="#t"/>`, svgMaxElements-1)

	_, err := rasterizeSVG(svgPageOf(2000, 2000, body), grabber.JPEGQualityDefault)
	if err == nil || !strings.Contains(err.Error(), "painted over") {
		t.Errorf("rasterizeSVG error %v, want the painted total refused", err)
	}
}

// TestRasterizeFetchesNothing serves a remote tile and checks it's never asked for
func TestRasterizeFetchesNothing(t *testing.T) {
	var hits atomic.Int32
	tile := pngBytes(t, solidImage(2, 2, red))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write(tile)
	}))
	defer server.Close()

	page := svgPageOf(2, 2, fmt.Sprintf(`<image width="2" height="2" href="%s/tile.png"/>`, server.URL))
	if _, err := rasterizeSVG(page, grabber.JPEGQualityDefault); err == nil {
		t.Fatal("rasterizeSVG succeeded on a remote href, want an error")
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the remote tile was requested %d times, want 0", n)
	}
}

func TestNamePagesFlattensSVG(t *testing.T) {
	page := svgPageOf(4, 2, fmt.Sprintf(`<image width="4" height="2" href="%s"/>`,
		dataHref(pngBytes(t, solidImage(4, 2, red)))))

	for _, format := range []string{FormatCBZ, FormatCBR, FormatEPUB, FormatPDF, FormatRaw} {
		t.Run(format, func(t *testing.T) {
			named := namePages([]*downloader.File{{Data: page}}, grabber.ConvertFormats{grabber.ConvertSVG: true}, nil, grabber.JPEGQualityDefault, format)

			if named[0].Name != "000.jpg" {
				t.Errorf("page named %q, want %q", named[0].Name, "000.jpg")
			}
			decodeSVGResult(t, named[0].Data)
		})
	}
}

func TestNamePagesEncodesSVGOnce(t *testing.T) {
	page := svgPageOf(4, 2, fmt.Sprintf(`<image width="4" height="2" href="%s"/>`,
		dataHref(pngBytes(t, noisyImage(4, 2)))))

	// --compress would re-encode the JPEG a second time, so the bytes must be
	// exactly the ones rasterizeSVG gives
	want, err := rasterizeSVG(page, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("rasterizeSVG: %s", err)
	}
	named := namePages([]*downloader.File{{Data: page}}, grabber.ConvertFormats{grabber.ConvertSVG: true}, grabber.ConvertFormats{"jpg": true}, grabber.JPEGQualityDefault, FormatCBZ)

	if !bytes.Equal(named[0].Data, want) {
		t.Error("the page was re-encoded, want the rasterised JPEG as it is")
	}
}

func TestNamePagesKeepsUnflattenableSVG(t *testing.T) {
	warnings := captureWarnings(t)
	page := svgPageOf(4, 4, `<rect width="4" height="4"/>`)

	named := namePages([]*downloader.File{{Data: page}}, grabber.ConvertFormats{grabber.ConvertSVG: true}, nil, grabber.JPEGQualityDefault, FormatCBZ)

	if named[0].Name != "000.svg" {
		t.Errorf("page named %q, want %q", named[0].Name, "000.svg")
	}
	if !bytes.Equal(named[0].Data, page) {
		t.Error("page bytes were modified, want the original kept as-is")
	}
	if len(*warnings) != 1 || !strings.Contains((*warnings)[0], "unsupported element <rect>") {
		t.Errorf("warnings are %q, want one naming the element", *warnings)
	}
}

// TestSVGKeptUnlessConverted pins the default: an SVG page is left as it came
// for the formats that don't need it, with no warning, and EPUB and PDF
// flatten it, as they can't show it.
func TestSVGKeptUnlessConverted(t *testing.T) {
	warnings := captureWarnings(t)
	page := svgPageOf(4, 2, fmt.Sprintf(`<image width="4" height="2" href="%s"/>`,
		dataHref(pngBytes(t, solidImage(4, 2, red)))))

	for _, format := range []string{FormatCBZ, FormatCBR, FormatRaw} {
		t.Run(format, func(t *testing.T) {
			always, whenSmaller := pageFormats(format, grabber.ConvertFormats{}, false)
			named := namePages([]*downloader.File{{Data: page}}, always, whenSmaller, grabber.JPEGQualityDefault, format)

			if named[0].Name != "000.svg" {
				t.Errorf("page named %q, want %q", named[0].Name, "000.svg")
			}
			if !bytes.Equal(named[0].Data, page) {
				t.Error("page bytes were modified, want the original kept as-is")
			}
		})
	}
	if len(*warnings) != 0 {
		t.Errorf("warnings are %q, want none", *warnings)
	}

	for _, format := range []string{FormatEPUB, FormatPDF} {
		t.Run(format, func(t *testing.T) {
			always, whenSmaller := pageFormats(format, grabber.ConvertFormats{}, false)
			named := namePages([]*downloader.File{{Data: page}}, always, whenSmaller, grabber.JPEGQualityDefault, format)

			if named[0].Name != "000.jpg" {
				t.Errorf("page named %q, want %q", named[0].Name, "000.jpg")
			}
			decodeSVGResult(t, named[0].Data)
		})
	}
}

// TestSVGKeptWithCompress pins that --compress leaves an SVG alone: it's never
// in the whenSmaller set, so the page keeps its bytes and extension.
func TestSVGKeptWithCompress(t *testing.T) {
	page := svgPageOf(4, 2, fmt.Sprintf(`<image width="4" height="2" href="%s"/>`,
		dataHref(pngBytes(t, solidImage(4, 2, red)))))

	always, whenSmaller := pageFormats(FormatCBZ, grabber.ConvertFormats{}, true)
	named := namePages([]*downloader.File{{Data: page}}, always, whenSmaller, grabber.JPEGQualityDefault, FormatCBZ)

	if named[0].Name != "000.svg" {
		t.Errorf("page named %q, want %q", named[0].Name, "000.svg")
	}
	if !bytes.Equal(named[0].Data, page) {
		t.Error("page bytes were modified, want the original kept as-is")
	}
}

func TestArchivesTakeFlattenedSVG(t *testing.T) {
	page := svgPageOf(4, 2, fmt.Sprintf(`<image width="4" height="2" href="%s"/>`,
		dataHref(pngBytes(t, solidImage(4, 2, red)))))
	always, whenSmaller := pageFormats(FormatEPUB, grabber.ConvertFormats{}, false)
	files := namePages([]*downloader.File{{Data: page}, {Data: page}}, always, whenSmaller, grabber.JPEGQualityDefault, FormatEPUB)

	pages := 0
	progress := func(page, _ int) { pages += page }
	epub := filepath.Join(t.TempDir(), "book.epub")
	if err := ArchiveEPUB(epub, BookInfo{Title: "Series"}, files, progress); err != nil {
		t.Fatalf("ArchiveEPUB: %v", err)
	}
	if pages != len(files) {
		t.Errorf("EPUB reported %d pages, want %d", pages, len(files))
	}
	_, contents := readEPUB(t, epub)
	for _, name := range []string{"OEBPS/images/0001.jpg", "OEBPS/images/0002.jpg"} {
		if data, ok := contents[name]; !ok {
			t.Errorf("EPUB has no %s", name)
		} else if got := imgfmt.Sniff(data); got != "jpg" {
			t.Errorf("EPUB %s sniffs as %q, want jpg", name, got)
		}
	}

	pages = 0
	pdf := filepath.Join(t.TempDir(), "book.pdf")
	if err := ArchivePDF(pdf, BookInfo{Title: "Series"}, files, progress); err != nil {
		t.Fatalf("ArchivePDF: %v", err)
	}
	if pages != len(files) {
		t.Errorf("PDF reported %d pages, want %d", pages, len(files))
	}
	data, err := os.ReadFile(pdf)
	if err != nil {
		t.Fatalf("reading the pdf: %v", err)
	}
	if got := strings.Count(string(data), "/Type /Page /Parent"); got != len(files) {
		t.Errorf("PDF has %d pages, want %d", got, len(files))
	}
}

// TestRasterizeSVGLossyWebPFullRange pins that a lossy WebP tile is flattened
// with its white at 255, not at the limited range's 235.
func TestRasterizeSVGLossyWebPFullRange(t *testing.T) {
	page := svgPageOf(16, 16, `<image width="16" height="16" href="`+dataHref(lossyWebP)+`"/>`)
	data, err := rasterizeSVG(page, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("rasterizeSVG: %s", err)
	}
	if got := grayAt(decodeSVGResult(t, data), 2, 2); got < 250 {
		t.Errorf("white is %d in the page, want about 255", got)
	}
}
