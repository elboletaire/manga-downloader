// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/notice"
	"github.com/elboletaire/manga-downloader/packer/imgfmt"
)

// sized returns a page of width w and height h, for splitPairs
func sized(w, h int) []image.Point {
	return []image.Point{image.Pt(w, h)}
}

// cut returns n pages of width w, each served as a top half of height top and
// a bottom half of height bottom
func cut(n, w, top, bottom int) []image.Point {
	return slices.Repeat([]image.Point{image.Pt(w, top), image.Pt(w, bottom)}, n)
}

// pairStarts returns the first index of n pairs, the first at first and each
// one two pages after the last
func pairStarts(first, n int) []int {
	starts := make([]int, n)
	for i := range starts {
		starts[i] = first + 2*i
	}
	return starts
}

// The chapters are the sizes the plan records from the sample downloads; a
// chapter it doesn't list page by page is filled in with sizes the rule accepts.
func TestSplitPairs(t *testing.T) {
	tests := []struct {
		name  string
		sizes []image.Point
		want  []int
	}{
		{
			name: "momogusa chapter 1",
			sizes: slices.Concat(
				cut(1, 1200, 1200, 480),
				cut(16, 1200, 1200, 506),
				sized(1200, 898),
				cut(1, 1200, 1250, 404),
			),
			want: slices.Concat([]int{0}, pairStarts(2, 16), []int{35}),
		},
		{
			name: "momogusa chapter 2",
			sizes: slices.Concat(
				cut(1, 1200, 1420, 297),
				cut(1, 1200, 1413, 301),
				cut(1, 1200, 1411, 295),
				cut(1, 1200, 1250, 404),
			),
			want: pairStarts(0, 4),
		},
		{
			name: "momogusa chapter 3",
			sizes: slices.Concat(
				cut(1, 1192, 1500, 203),
				cut(1, 1195, 1500, 202),
				cut(1, 1200, 1499, 191),
				cut(1, 1200, 1500, 200),
			),
			want: pairStarts(0, 4),
		},
		{
			name: "momogusa chapter 6",
			sizes: slices.Concat(
				sized(1200, 900),
				cut(3, 1200, 1333, 373),
				sized(900, 1280),
				cut(6, 1200, 1333, 373),
				sized(1200, 778),
			),
			want: slices.Concat(pairStarts(1, 3), pairStarts(8, 6)),
		},
		{
			name: "momogusa chapter 8",
			sizes: slices.Concat(
				sized(1200, 900),
				cut(12, 1200, 1333, 373),
				sized(1200, 778),
			),
			want: pairStarts(1, 12),
		},
		{
			// the first two pages add up to more than 1.55 times the width, so
			// neither joins, and the pairs after them still do
			name: "fuguu chapter 10",
			sizes: slices.Concat(
				pairOf(1125, 1500, 730),
				cut(19, 1125, 1500, 100),
			),
			want: pairStarts(2, 19),
		},
		{
			name:  "three pairs is the least",
			sizes: cut(3, 1200, 1200, 506),
			want:  pairStarts(0, 3),
		},
		{
			name:  "single tall pages",
			sizes: slices.Concat(sized(1200, 800), sized(1200, 2083), slices.Repeat(sized(1200, 1706), 3), sized(1200, 800)),
		},
		{
			name:  "pairs whose halves don't add up to a page",
			sizes: cut(4, 1200, 1000, 300),
		},
		{
			name:  "a top half over 1.35 times the width",
			sizes: cut(4, 1200, 2000, 500),
		},
		{
			name:  "only one pair",
			sizes: cut(1, 1200, 1200, 506),
		},
		{
			name:  "a short chapter with two pairs",
			sizes: slices.Concat(sized(1200, 900), cut(2, 1200, 1333, 373), sized(1200, 778)),
			want:  pairStarts(1, 2),
		},
		{
			name:  "pairs under a third of the pages",
			sizes: slices.Concat(cut(3, 1200, 1200, 506), slices.Repeat(sized(1200, 800), 10)),
		},
		{
			name:  "halves of different widths",
			sizes: slices.Repeat([]image.Point{image.Pt(1200, 1200), image.Pt(1190, 506)}, 4),
		},
		{
			name:  "short half first",
			sizes: slices.Repeat([]image.Point{image.Pt(1200, 600), image.Pt(1200, 1000)}, 4),
		},
		{
			name:  "a page over twice its width",
			sizes: slices.Concat(cut(4, 1200, 1200, 506), sized(1200, 2500)),
		},
		{
			name:  "webtoon strips",
			sizes: slices.Repeat(sized(800, 15000), 6),
		},
		{
			name:  "webtoon strips with a short tail",
			sizes: slices.Concat(slices.Repeat(sized(700, 1280), 6), sized(720, 3000)),
		},
		{
			name:  "strips next to pairs",
			sizes: slices.Concat(cut(4, 1200, 1200, 506), sized(720, 3000)),
		},
		{
			// the top half is 1.39 times the width, so only a short bottom keeps
			// the total within 1.55
			name:  "mangakakalove chapter 3",
			sizes: slices.Concat(cut(27, 1080, 1500, 36), cut(1, 1400, 1500, 478)),
			want:  pairStarts(0, 28),
		},
		{
			name:  "whole pages and a last one that would total over 1.55",
			sizes: slices.Concat(slices.Repeat(sized(1000, 1420), 3), sized(1000, 300)),
		},
		{
			name:  "a double page and its sliver in a cut chapter",
			sizes: slices.Concat(cut(2, 1114, 1500, 100), cut(1, 1200, 806, 54), cut(2, 1114, 1500, 100)),
			want:  pairStarts(0, 5),
		},
		{
			name:  "slivers alone don't make a chapter cut",
			sizes: slices.Concat(cut(2, 1114, 1500, 100), cut(4, 1200, 806, 54)),
		},
		{
			name:  "two slivers in a row join only one",
			sizes: slices.Concat(cut(3, 1114, 1500, 100), sized(1114, 100)),
			want:  pairStarts(0, 3),
		},
		{
			name:  "a short page over the sliver limit stays apart",
			sizes: slices.Concat(cut(3, 1000, 1000, 400), sized(1000, 700), sized(1000, 201)),
			want:  pairStarts(0, 3),
		},
		{
			name:  "unreadable pages never pair",
			sizes: slices.Repeat([]image.Point{{}, {}}, 4),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := splitPairs(tt.sizes)
			if !slices.Equal(got, tt.want) {
				t.Errorf("splitPairs() = %v, want %v", got, tt.want)
			}
		})
	}
}

// pairOf returns the two halves of one page, both w wide
func pairOf(w, top, bottom int) []image.Point {
	return []image.Point{image.Pt(w, top), image.Pt(w, bottom)}
}

func TestPageSize(t *testing.T) {
	gif := gifBytes(t, solidImage(120, 142, red))
	tests := []struct {
		name string
		data []byte
		want image.Point
	}{
		{"png", pngBytes(t, solidImage(120, 142, red)), image.Pt(120, 142)},
		{"svg", svgPageOf(4, 2, `<image width="4" height="2" href="`+dataHref(pngBytes(t, solidImage(4, 2, red)))+`"/>`), image.Pt(4, 2)},
		{"svg without raster images", svgPageOf(4, 2, `<rect width="4" height="2"/>`), image.Point{}},
		{"gif never pairs", gif, image.Point{}},
		{"not an image", []byte("not really an image"), image.Point{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pageSize(tt.data); got != tt.want {
				t.Errorf("pageSize() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestJoinPair(t *testing.T) {
	top := pngBytes(t, solidImage(120, 142, red))
	bottom := pngBytes(t, solidImage(120, 30, blue))
	data, err := joinPair(top, bottom, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("joinPair: %s", err)
	}
	img := decodeSVGResult(t, data)
	if got := img.Bounds().Size(); got != image.Pt(120, 172) {
		t.Fatalf("joined page is %v, want 120x172", got)
	}
	assertPixel(t, img, 60, 10, red)
	assertPixel(t, img, 60, 160, blue)
}

func TestJoinPairRejects(t *testing.T) {
	top := pngBytes(t, solidImage(120, 142, red))

	t.Run("widths differ", func(t *testing.T) {
		if _, err := joinPair(top, pngBytes(t, solidImage(118, 30, blue)), grabber.JPEGQualityDefault); err == nil {
			t.Error("joinPair() succeeded, want an error for halves of different widths")
		}
	})
	t.Run("half doesn't decode", func(t *testing.T) {
		// the header still gives the size, the pixels are cut short
		truncated := pngBytes(t, solidImage(120, 30, blue))
		truncated = truncated[:len(truncated)/2]
		if _, err := joinPair(top, truncated, grabber.JPEGQualityDefault); err == nil {
			t.Error("joinPair() succeeded, want an error for a half that doesn't decode")
		}
	})
	t.Run("canvas over the side limit", func(t *testing.T) {
		tall := func(h int) []byte {
			return svgPageOf(1, h, `<image width="1" height="`+strconv.Itoa(h)+`" href="`+dataHref(pngBytes(t, solidImage(1, h, red)))+`"/>`)
		}
		// 1x40000 and 1x30000 are each within the limits, 1x70000 is not
		if _, err := joinPair(tall(40000), tall(30000), grabber.JPEGQualityDefault); err == nil || !strings.Contains(err.Error(), "canvas") {
			t.Errorf("joinPair() error = %v, want one naming the canvas", err)
		}
	})
}

// cutPages returns n pages each cut in two: a top half of 120x142 and a bottom
// one of 120x30, the shape the cut pairs have
func cutPages(t *testing.T, n int) []*downloader.File {
	t.Helper()
	files := make([]*downloader.File, 0, 2*n)
	for range n {
		files = append(files,
			&downloader.File{Data: pngBytes(t, solidImage(120, 142, red))},
			&downloader.File{Data: pngBytes(t, solidImage(120, 30, blue))},
		)
	}
	return files
}

// joinNotices captures the notices of the test, to check the join's one
// message per chapter
func joinNotices(t *testing.T) *[]string {
	t.Helper()
	var infos []string
	notice.SetHandler(func(level notice.Level, msg string) {
		if level == notice.LevelInfo {
			infos = append(infos, msg)
		}
	})
	t.Cleanup(func() { notice.SetHandler(nil) })
	return &infos
}

func TestNamePagesJoinsCutPages(t *testing.T) {
	infos := joinNotices(t)
	named := namePages(cutPages(t, 4), grabber.ConvertFormats{grabber.ConvertAVIF: true}, nil, grabber.JPEGQualityDefault, FormatCBZ)

	if len(named) != 4 {
		t.Fatalf("got %d pages, want 4", len(named))
	}
	for i, f := range named {
		if want := []string{"000.jpg", "001.jpg", "002.jpg", "003.jpg"}[i]; f.Name != want {
			t.Errorf("page %d named %q, want %q", i, f.Name, want)
		}
		img := decodeSVGResult(t, f.Data)
		if got := img.Bounds().Size(); got != image.Pt(120, 172) {
			t.Errorf("page %d is %v, want 120x172", i, got)
		}
		assertPixel(t, img, 60, 10, red)
		assertPixel(t, img, 60, 160, blue)
	}
	if want := []string{"- joined 4 pages that came cut in two"}; !slices.Equal(*infos, want) {
		t.Errorf("notices are %q, want %q", *infos, want)
	}
}

func TestNamePagesKeepsLonePages(t *testing.T) {
	lone := pngBytes(t, solidImage(120, 100, green))
	pages := append(cutPages(t, 4), &downloader.File{Data: lone})

	named := namePages(pages, grabber.ConvertFormats{grabber.ConvertAVIF: true}, nil, grabber.JPEGQualityDefault, FormatCBZ)

	if len(named) != 5 {
		t.Fatalf("got %d pages, want 5", len(named))
	}
	if named[4].Name != "004.png" {
		t.Errorf("lone page named %q, want %q", named[4].Name, "004.png")
	}
	if !bytes.Equal(named[4].Data, lone) {
		t.Error("lone page bytes were modified, want the original kept as-is")
	}
}

func TestNamePagesNoJoinWithoutConvert(t *testing.T) {
	pages := cutPages(t, 4)

	named := namePages(pages, nil, nil, grabber.JPEGQualityDefault, FormatCBZ)

	if len(named) != 8 {
		t.Fatalf("got %d pages, want the 8 served", len(named))
	}
	for i, f := range named {
		if !bytes.Equal(f.Data, pages[i].Data) {
			t.Errorf("page %d bytes were modified, want the server's kept", i)
		}
	}
}

func TestNamePagesJoinsSVGTop(t *testing.T) {
	top := svgPageOf(120, 142, `<image width="120" height="142" href="`+dataHref(pngBytes(t, solidImage(120, 142, red)))+`"/>`)
	var pages []*downloader.File
	for range 3 {
		pages = append(pages,
			&downloader.File{Data: top},
			&downloader.File{Data: pngBytes(t, solidImage(120, 30, blue))},
		)
	}

	named := namePages(pages, grabber.ConvertFormats{grabber.ConvertSVG: true}, nil, grabber.JPEGQualityDefault, FormatCBZ)

	if len(named) != 3 {
		t.Fatalf("got %d pages, want 3", len(named))
	}
	for i, f := range named {
		img := decodeSVGResult(t, f.Data)
		if got := img.Bounds().Size(); got != image.Pt(120, 172) {
			t.Errorf("page %d is %v, want 120x172", i, got)
		}
	}
}

// TestNamePagesSVGKeptWithoutSVGConvert pins that a chapter with an SVG page
// joins nothing when always lacks svg: the SVG stays as served, and so do the
// pairs around it.
func TestNamePagesSVGKeptWithoutSVGConvert(t *testing.T) {
	top := svgPageOf(120, 142, `<image width="120" height="142" href="`+dataHref(pngBytes(t, solidImage(120, 142, red)))+`"/>`)
	pages := append([]*downloader.File{{Data: top}}, cutPages(t, 4)[1:]...)

	named := namePages(pages, grabber.ConvertFormats{grabber.ConvertAVIF: true}, nil, grabber.JPEGQualityDefault, FormatCBZ)

	if len(named) != len(pages) {
		t.Fatalf("got %d pages, want the %d served", len(named), len(pages))
	}
	if named[0].Name != "000.svg" || !bytes.Equal(named[0].Data, top) {
		t.Errorf("SVG page is %q, want the original %q", named[0].Name, "000.svg")
	}
}

func TestNamePagesJoinEncodedOnce(t *testing.T) {
	pages := cutPages(t, 4)
	always := grabber.ConvertFormats{grabber.ConvertAVIF: true}

	plain := namePages(pages, always, nil, grabber.JPEGQualityDefault, FormatCBZ)
	compressed := namePages(pages, always, grabber.ConvertFormats{"jpg": true, "png": true}, grabber.JPEGQualityDefault, FormatCBZ)

	for i := range plain {
		if !bytes.Equal(plain[i].Data, compressed[i].Data) {
			t.Errorf("page %d was re-encoded by --compress, want the joined JPEG as it is", i)
		}
	}
}

func TestNamePagesJoinUsesQuality(t *testing.T) {
	pages := cutPages(t, 4)
	always := grabber.ConvertFormats{grabber.ConvertAVIF: true}

	high := namePages(pages, always, nil, 90, FormatCBZ)
	low := namePages(pages, always, nil, 50, FormatCBZ)

	if bytes.Equal(high[0].Data, low[0].Data) {
		t.Error("joined pages are the same at quality 90 and 50")
	}
}

// TestNamePagesFailedJoinKeepsBoth pins that a pair that can't be joined keeps
// both its pages as served, with a warning, and the other pairs still join.
func TestNamePagesFailedJoinKeepsBoth(t *testing.T) {
	warnings := captureWarnings(t)
	pages := cutPages(t, 4)
	truncated := pngBytes(t, solidImage(120, 142, red))
	pages[0] = &downloader.File{Data: truncated[:len(truncated)/2]}

	named := namePages(pages, grabber.ConvertFormats{grabber.ConvertAVIF: true}, nil, grabber.JPEGQualityDefault, FormatCBZ)

	if len(named) != 5 {
		t.Fatalf("got %d pages, want 5: the failed pair's two and three joined", len(named))
	}
	if named[0].Name != "000.png" || !bytes.Equal(named[0].Data, pages[0].Data) {
		t.Errorf("first half is %q, want the original kept as 000.png", named[0].Name)
	}
	if named[1].Name != "001.png" {
		t.Errorf("second half is %q, want 001.png", named[1].Name)
	}
	if len(*warnings) != 1 || !strings.Contains((*warnings)[0], "joining it with the next one") {
		t.Errorf("warnings are %q, want one about joining", *warnings)
	}
}

func TestPackSingleJoinsAndReportsProgress(t *testing.T) {
	site := &fakeSite{title: "Test Series", template: FilenameTemplateDefault, convert: grabber.ConvertFormats{grabber.ConvertAVIF: true}}
	chapter := &DownloadedChapter{Chapter: &grabber.Chapter{Number: 1}, Files: cutPages(t, 4)}

	pages := 0
	dir := t.TempDir()
	filename, err := PackSingle(dir, titleOf(site), site, chapter, func(page, _ int) { pages += page })
	if err != nil {
		t.Fatalf("PackSingle: %v", err)
	}

	if names := entryNames(t, filepath.Join(dir, filename)); len(names) != 4 {
		t.Errorf("archive has %d pages, want 4", len(names))
	}
	if pages != len(chapter.Files) {
		t.Errorf("progress reached %d, want %d downloaded pages", pages, len(chapter.Files))
	}
}

// TestPackVolumeNeverJoinsAcrossChapters gives each chapter an odd page at the
// seam, a top half at the end of the first and a bottom half at the start of the
// second, which would pair across chapters if they were joined together.
func TestPackVolumeNeverJoinsAcrossChapters(t *testing.T) {
	site := &fakeSite{title: "Test Series", template: FilenameTemplateDefault, convert: grabber.ConvertFormats{grabber.ConvertAVIF: true}}
	first := cutPages(t, 3)
	first = append(first, &downloader.File{Data: pngBytes(t, solidImage(120, 142, red))})
	second := cutPages(t, 3)
	second = append([]*downloader.File{{Data: pngBytes(t, solidImage(120, 30, blue))}}, second...)
	chapters := []*DownloadedChapter{
		{Chapter: &grabber.Chapter{Number: 1}, Files: first},
		{Chapter: &grabber.Chapter{Number: 2}, Files: second},
	}

	pages := 0
	dir := t.TempDir()
	filename, err := PackVolume(dir, titleOf(site), site, 1, "1-2", chapters, func(page, _ int) { pages += page })
	if err != nil {
		t.Fatalf("PackVolume: %v", err)
	}

	names := entryNames(t, filepath.Join(dir, filename))
	for _, want := range []string{"001 Chapter 0001/003.png", "002 Chapter 0002/000.png"} {
		if !slices.Contains(names, want) {
			t.Errorf("archive has no %s, got %v", want, names)
		}
	}
	if len(names) != 8 {
		t.Errorf("archive has %d pages, want 8: each chapter joins its three pairs", len(names))
	}
	if want := len(first) + len(second); pages != want {
		t.Errorf("progress reached %d, want %d downloaded pages", pages, want)
	}
}

func TestPackEPUBAndPDFJoinWithoutConvert(t *testing.T) {
	for _, format := range []string{FormatEPUB, FormatPDF} {
		t.Run(format, func(t *testing.T) {
			site := &fakeSite{title: "Test Series", template: FilenameTemplateDefault, format: format}
			chapter := &DownloadedChapter{Chapter: &grabber.Chapter{Number: 1}, Files: cutPages(t, 4)}

			dir := t.TempDir()
			filename, err := PackSingle(dir, titleOf(site), site, chapter, func(page, _ int) {})
			if err != nil {
				t.Fatalf("PackSingle: %v", err)
			}

			path := filepath.Join(dir, filename)
			var joined int
			if format == FormatEPUB {
				_, contents := readEPUB(t, path)
				for name := range contents {
					if strings.HasPrefix(name, "OEBPS/images/") {
						joined++
						if got := imgfmt.Sniff(contents[name]); got != "jpg" {
							t.Errorf("EPUB %s sniffs as %q, want jpg", name, got)
						}
					}
				}
			} else {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("reading the pdf: %v", err)
				}
				joined = strings.Count(string(data), "/Type /Page /Parent")
			}
			if joined != 4 {
				t.Errorf("%s has %d pages, want the 4 joined", format, joined)
			}
		})
	}
}

// TestSplitPairRuleEdges pins each bound of the rule at its exact value.
func TestSplitPairRuleEdges(t *testing.T) {
	tests := []struct {
		name  string
		sizes []image.Point
		want  []int
	}{
		{
			// the top alone is already at the lower bound, and the total is at
			// the upper one
			name:  "top at 1.35 and bottom at 0.20",
			sizes: cut(3, 1000, 1350, 200),
			want:  pairStarts(0, 3),
		},
		{
			name:  "total exactly 1.35 times the width",
			sizes: cut(3, 1000, 1000, 350),
			want:  pairStarts(0, 3),
		},
		{
			name:  "total exactly 1.55 times the width",
			sizes: cut(3, 1000, 1200, 350),
			want:  pairStarts(0, 3),
		},
		{
			name:  "total just over 1.55 times the width",
			sizes: cut(3, 1000, 1200, 351),
		},
		{
			name:  "total just under 1.35 times the width",
			sizes: cut(3, 1000, 1000, 349),
		},
		{
			name:  "top over 1.35 with a total over 1.55",
			sizes: cut(3, 1000, 1360, 201),
		},
		{
			// 3*pairs == n is the least a chapter may be made of pairs
			name:  "three pairs and three whole pages",
			sizes: slices.Concat(cut(3, 1000, 1000, 350), slices.Repeat(sized(1000, 800), 3)),
			want:  pairStarts(0, 3),
		},
		{
			name:  "a page exactly twice its width",
			sizes: slices.Concat(cut(4, 1000, 1000, 350), sized(1000, 2000)),
			want:  pairStarts(0, 4),
		},
		{
			name:  "a page just over twice its width",
			sizes: slices.Concat(cut(4, 1000, 1000, 350), sized(1000, 2001)),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := splitPairs(tt.sizes)
			if !slices.Equal(got, tt.want) {
				t.Errorf("splitPairs() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestJoinPairSeamPixels pins the rows right above and below the seam: the top
// half's last row and the bottom half's first are the two source colours.
func TestJoinPairSeamPixels(t *testing.T) {
	top := pngBytes(t, solidImage(120, 142, red))
	bottom := pngBytes(t, solidImage(120, 30, blue))
	data, err := joinPair(top, bottom, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("joinPair: %s", err)
	}
	img := decodeSVGResult(t, data)
	assertPixel(t, img, 60, 141, red)
	assertPixel(t, img, 60, 142, blue)
}

// TestJoinPairFlattensAlpha pins that a half with alpha is flattened onto white,
// as conversion does, rather than joined with its transparent pixels black.
func TestJoinPairFlattensAlpha(t *testing.T) {
	clear := solidImage(120, 142, color.NRGBA{0, 0, 0, 0})
	top := pngBytes(t, clear)
	bottom := pngBytes(t, solidImage(120, 30, blue))
	data, err := joinPair(top, bottom, grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("joinPair: %s", err)
	}
	img := decodeSVGResult(t, data)
	assertPixel(t, img, 60, 10, white)
	assertPixel(t, img, 60, 160, blue)
}

// TestJoinPairLossyWebPFullRange pins that a lossy WebP half joins with its
// white at 255, not at the limited range's 235.
func TestJoinPairLossyWebPFullRange(t *testing.T) {
	data, err := joinPair(lossyWebP, pngBytes(t, solidImage(16, 8, blue)), grabber.JPEGQualityDefault)
	if err != nil {
		t.Fatalf("joinPair: %s", err)
	}
	if got := grayAt(decodeSVGResult(t, data), 2, 2); got < 250 {
		t.Errorf("white is %d in the joined page, want about 255", got)
	}
}

// TestPackBundleAndPartsReportJoins pins that the bundle and the parts report
// one progress step per joined pair, so the progress reaches the downloads.
func TestPackBundleAndPartsReportJoins(t *testing.T) {
	site := &fakeSite{title: "Test Series", template: FilenameTemplateDefault, convert: grabber.ConvertFormats{grabber.ConvertAVIF: true}}
	chapters := []*DownloadedChapter{
		{Chapter: &grabber.Chapter{Number: 1}, Files: cutPages(t, 3)},
		{Chapter: &grabber.Chapter{Number: 2}, Files: cutPages(t, 3)},
	}
	want := downloadedPages(chapters)

	pages := 0
	if _, err := PackBundle(t.TempDir(), titleOf(site), site, chapters, "1-2", func(page, _ int) { pages += page }); err != nil {
		t.Fatalf("PackBundle: %v", err)
	}
	if pages != want {
		t.Errorf("bundle progress reached %d, want %d downloaded pages", pages, want)
	}

	pages = 0
	parts := []*DownloadedChapter{
		{Chapter: &grabber.Chapter{Number: 1, Title: "Part 1"}, Files: cutPages(t, 3)},
		{Chapter: &grabber.Chapter{Number: 1, Title: "Part 2"}, Files: cutPages(t, 3)},
	}
	want = downloadedPages(parts)
	if _, err := PackParts(t.TempDir(), titleOf(site), site, parts, func(page, _ int) { pages += page }); err != nil {
		t.Fatalf("PackParts: %v", err)
	}
	if pages != want {
		t.Errorf("parts progress reached %d, want %d downloaded pages", pages, want)
	}
}
