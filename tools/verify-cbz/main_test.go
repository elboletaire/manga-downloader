// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/packer"
)

// jpeg returns bytes that sniff as a JPEG, with a tag so entries differ.
func jpeg(tag string) []byte {
	return append([]byte{0xff, 0xd8, 0xff, 0xe0}, tag...)
}

// writeCBR archives files with packer.ArchiveCBR and returns its path.
func writeCBR(t *testing.T, files []packer.File) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chapter.cbr")
	if err := packer.ArchiveCBR(path, files, func(page, progress int) {}); err != nil {
		t.Fatalf("ArchiveCBR: %v", err)
	}
	return path
}

func TestVerifyArchive(t *testing.T) {
	good := []packer.File{
		{Name: "000.jpg", Data: jpeg("a")},
		{Name: "001.jpg", Data: jpeg("b")},
		{Name: "002.jpg", Data: jpeg("c")},
	}
	html := []byte("<html><body>Cloudflare</body></html>")
	avif := []byte("\x00\x00\x00\x1cftypavif\x00\x00\x00\x00avif")
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)

	tests := []struct {
		name      string
		files     []packer.File
		allowAvif bool
		allowSvg  bool
		wantErr   string // a substring of the error; empty means it must pass
	}{
		{name: "valid", files: good},
		{name: "html named as jpg", files: append(good[:2:2], packer.File{Name: "002.jpg", Data: html}), wantErr: "is not a recognised image"},
		{name: "avif rejected", files: append(good[:2:2], packer.File{Name: "002.avif", Data: avif}), wantErr: "is AVIF"},
		{name: "avif allowed", files: append(good[:2:2], packer.File{Name: "002.avif", Data: avif}), allowAvif: true},
		{name: "svg rejected", files: append(good[:2:2], packer.File{Name: "002.svg", Data: svg}), wantErr: "is SVG"},
		{name: "svg named jpg rejected", files: append(good[:2:2], packer.File{Name: "002.jpg", Data: svg}), wantErr: "is SVG"},
		{name: "svg allowed", files: append(good[:2:2], packer.File{Name: "002.svg", Data: svg}), allowSvg: true},
		{name: "svg named jpg with allow-svg", files: append(good[:2:2], packer.File{Name: "002.jpg", Data: svg}), allowSvg: true, wantErr: "is named"},
		{name: "too few pages", files: good[:2], wantErr: "only 2 image entries"},
	}

	writers := map[string]func(*testing.T, []packer.File) string{
		"cbz": writeCBZ,
		"cbr": writeCBR,
	}
	for format, write := range writers {
		for _, tt := range tests {
			t.Run(format+" "+tt.name, func(t *testing.T) {
				*allowAvif = tt.allowAvif
				*allowSvg = tt.allowSvg
				defer func() { *allowAvif, *allowSvg = false, false }()

				err := verify(write(t, tt.files))
				switch {
				case tt.wantErr == "" && err != nil:
					t.Fatalf("verify() = %v, want nil", err)
				case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
					t.Fatalf("verify() = %v, want an error containing %q", err, tt.wantErr)
				}
			})
		}
	}
}

// writeCBZ zips files and returns the path.
func writeCBZ(t *testing.T, files []packer.File) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(f.Data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "chapter.cbz")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// pngImage returns a tiny PNG whose top-left pixel is shade, so two calls with
// different shades give files that differ by one pixel.
func pngImage(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{R: shade, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pages names one PNG per shade inside folder, so equal shades are identical
// pages; an empty folder puts them at the archive's top level.
func pages(t *testing.T, folder string, shades ...uint8) []packer.File {
	t.Helper()
	files := make([]packer.File, 0, len(shades))
	for i, shade := range shades {
		name := filepath.ToSlash(filepath.Join(folder, fmt.Sprintf("%03d.png", i)))
		files = append(files, packer.File{Name: name, Data: pngImage(t, shade)})
	}
	return files
}

func TestVerifyPlaceholder(t *testing.T) {
	tests := []struct {
		name    string
		files   []packer.File
		wantErr string // a substring of the error; empty means it must pass
	}{
		{
			name:    "all pages identical",
			files:   pages(t, "", 7, 7, 7, 7, 7),
			wantErr: "all 5 pages are the same image",
		},
		{
			name: "single-page chapter passes",
			files: append(
				pages(t, "Chapter 1", 1, 2, 3),
				pages(t, "Chapter 2", 1)...,
			),
		},
		{
			name: "same image in two chapters passes",
			files: append(
				pages(t, "Chapter 1", 1, 2, 3),
				pages(t, "Chapter 2", 1, 4, 5)...,
			),
		},
		{
			name: "placeholder chapter in a volume fails",
			files: append(
				pages(t, "Chapter 1", 1, 2, 3, 4),
				pages(t, "Chapter 2", 9, 9, 9)...,
			),
			wantErr: "Chapter 2: all 3 pages are the same image",
		},
	}

	writers := map[string]func(*testing.T, []packer.File) string{
		"cbz": writeCBZ,
		"cbr": writeCBR,
	}
	for format, write := range writers {
		for _, tt := range tests {
			t.Run(format+" "+tt.name, func(t *testing.T) {
				err := verify(write(t, tt.files))
				switch {
				case tt.wantErr == "" && err != nil:
					t.Fatalf("verify() = %v, want nil", err)
				case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
					t.Fatalf("verify() = %v, want an error containing %q", err, tt.wantErr)
				}
			})
		}
	}
}
