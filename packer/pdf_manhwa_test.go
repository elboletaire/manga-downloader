// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
)

func TestManhwaPDFKeepsChaptersUncut(t *testing.T) {
	files := []File{
		{Name: "Chapter 1/000.png", Data: pngBytes(t, flatImage(360, 1000))},
		{Name: "Chapter 1/001.png", Data: pngBytes(t, flatImage(720, 1000))},
		{Name: "Chapter 2/000.jpg", Data: jpegBytes(t, flatImage(360, 720))},
	}
	p := filepath.Join(t.TempDir(), "manhwa.pdf")
	progress := 0
	if err := ArchivePDF(p, BookInfo{Manhwa: true}, files, func(n, _ int) { progress += n }); err != nil {
		t.Fatal(err)
	}
	data := verifyPDF(t, p)
	for _, want := range []string{"/Count 2", "/PageLayout /OneColumn", "/OpenAction [", "/FitH null", "/Direction /L2R", "/Type /Outlines", "/MediaBox [0 0 720 3000]"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("missing %s", want)
		}
	}
	if got := bytes.Count(data, []byte("/MediaBox [0 0 720 1440]")); got != 1 {
		t.Errorf("chapter 2 pages = %d, want 1", got)
	}
	if bytes.Contains(data, []byte("re W n")) {
		t.Error("continuous chapters must not clip panels into page slices")
	}
	if got := bytes.Count(data, []byte("/Subtype /Image")); got != 3 {
		t.Errorf("embedded images = %d, want 3 (no duplicated image data)", got)
	}
	if progress != 3 {
		t.Errorf("progress = %d, want source image count 3", progress)
	}
}

func TestManhwaSettingReachesEveryPackPath(t *testing.T) {
	s := &fakeSite{title: "Manhwa", template: FilenameTemplateDefault, format: FormatPDF, manhwa: true}
	ch := &DownloadedChapter{Chapter: &grabber.Chapter{Number: 1}, Files: []*downloader.File{{Data: pngBytes(t, flatImage(80, 400))}}}
	for name, pack := range map[string]func(string) (string, error){
		"single": func(dir string) (string, error) { return PackSingle(dir, s, ch, func(int, int) {}) },
		"bundle": func(dir string) (string, error) {
			return PackBundle(dir, s, []*DownloadedChapter{ch}, "1", func(int, int) {})
		},
		"volume": func(dir string) (string, error) {
			return PackVolume(dir, s, 1, "1", []*DownloadedChapter{ch}, func(int, int) {})
		},
		"parts": func(dir string) (string, error) {
			return PackParts(dir, s, []*DownloadedChapter{ch}, func(int, int) {})
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			p, err := pack(dir)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(verifyPDF(t, filepath.Join(dir, p))), "/PageLayout /OneColumn") {
				t.Fatal("Manhwa layout missing")
			}
		})
	}
}

func TestManhwaTallChapterStaysOnePage(t *testing.T) {
	p := filepath.Join(t.TempDir(), "tall.pdf")
	files := []File{{Name: "000.png", Data: pngBytes(t, flatImage(20, 1000))}}
	if err := ArchivePDF(p, BookInfo{Manhwa: true}, files, func(int, int) {}); err != nil {
		t.Fatal(err)
	}
	data := verifyPDF(t, p)
	for _, want := range []string{"/Count 1", "/MediaBox [0 0 288 14400]", "/Width 20 /Height 1000", "0.4 0 0 0.4"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("missing %s", want)
		}
	}
}

// Optional visual fixture: colour bands cross two source seams on one long
// PDF page. The renderer check compares every output row.
func TestManhwaRenderFixture(t *testing.T) {
	dir := os.Getenv("MANHWA_FIXTURE_DIR")
	if dir == "" {
		t.Skip("visual fixture is opt-in")
	}
	var files []File
	offset := 0
	for i, h := range []int{1000, 700, 1600} {
		img := image.NewRGBA(image.Rect(0, 0, 360, h))
		for y := 0; y < h; y++ {
			for x := 0; x < 360; x++ {
				band := (offset + y) / 100
				img.Set(x, y, color.RGBA{uint8(band * 41), uint8(band * 67), uint8(band * 97), 255})
			}
		}
		files = append(files, File{Name: fmtName(i), Data: pngBytes(t, img)})
		offset += h
	}
	for _, mode := range []bool{false, true} {
		name := "original.pdf"
		if mode {
			name = "manhwa.pdf"
		}
		if err := ArchivePDF(filepath.Join(dir, name), BookInfo{Title: "Vertical layout verification", Manhwa: mode}, files, func(int, int) {}); err != nil {
			t.Fatal(err)
		}
	}
}

func fmtName(i int) string { return string(rune('0'+i)) + ".png" }
