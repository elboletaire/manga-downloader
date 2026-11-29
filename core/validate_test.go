// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"errors"
	"strconv"
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
)

func TestValidateConversionConcurrency(t *testing.T) {
	for _, workers := range []int{-1, 0, 1, 4, 24, 64} {
		t.Run(strconv.Itoa(workers), func(t *testing.T) {
			s := &grabber.Settings{Format: packer.FormatCBZ, ConvertImages: grabber.ConvertImagesDefault, JPEGQuality: grabber.JPEGQualityDefault, ConcurrencyConvert: workers}
			_, err := Validate(s)
			if workers >= 0 {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				var se *SettingError
				if !errors.As(err, &se) || se.Setting != "concurrency-convert" {
					t.Fatalf("error: %v", err)
				}
			}
		})
	}
}

func TestValidateFormatAndReadingDirection(t *testing.T) {
	tests := []struct {
		name      string
		format    string
		direction string
		setting   string // the SettingError it should fail with; "" when it passes
	}{
		{"cbz", packer.FormatCBZ, packer.ReadingDirectionRTL, ""},
		{"cbr", packer.FormatCBR, packer.ReadingDirectionRTL, ""},
		{"raw", packer.FormatRaw, packer.ReadingDirectionLTR, ""},
		{"epub rtl", packer.FormatEPUB, packer.ReadingDirectionRTL, ""},
		{"epub ltr", packer.FormatEPUB, packer.ReadingDirectionLTR, ""},
		{"epub without a direction", packer.FormatEPUB, "", ""},
		{"pdf rtl", packer.FormatPDF, packer.ReadingDirectionRTL, ""},
		{"pdf ltr", packer.FormatPDF, packer.ReadingDirectionLTR, ""},
		{"pdf without a direction", packer.FormatPDF, "", ""},
		{"unknown format", "mobi", packer.ReadingDirectionRTL, "format"},
		{"unknown direction", packer.FormatEPUB, "ttb", "reading-direction"},
		{"pdf unknown direction", packer.FormatPDF, "ttb", "reading-direction"},
		{"direction case is ignored", packer.FormatEPUB, "RTL", ""},
		{"direction spaces are ignored", packer.FormatEPUB, " ltr ", ""},
		{"direction is only read by epub", packer.FormatCBZ, "ttb", ""},
		{"format case is ignored", "EPUB", packer.ReadingDirectionRTL, ""},
		{"pdf format case is ignored", "PDF", packer.ReadingDirectionRTL, ""},
		{"format spaces are ignored", " cbz ", packer.ReadingDirectionRTL, ""},
		{"an uppercase epub still checks the direction", "EPUB", "ttb", "reading-direction"},
		{"an uppercase pdf still checks the direction", "PDF", "ttb", "reading-direction"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &grabber.Settings{Format: tt.format, ReadingDirection: tt.direction, ConvertImages: grabber.ConvertImagesDefault, JPEGQuality: grabber.JPEGQualityDefault}
			_, err := Validate(s)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want ok", err)
				}
				return
			}
			var se *SettingError
			if !errors.As(err, &se) || se.Setting != tt.setting {
				t.Fatalf("Validate() = %v, want a %s SettingError", err, tt.setting)
			}
		})
	}
}

func TestValidateNormalizesReadingDirection(t *testing.T) {
	s := &grabber.Settings{Format: packer.FormatEPUB, ReadingDirection: " LTR ", ConvertImages: grabber.ConvertImagesDefault, JPEGQuality: grabber.JPEGQualityDefault}
	if _, err := Validate(s); err != nil {
		t.Fatalf("Validate() = %v, want ok", err)
	}
	if s.ReadingDirection != packer.ReadingDirectionLTR {
		t.Errorf("reading direction %q, want the normalised %q the packer reads", s.ReadingDirection, packer.ReadingDirectionLTR)
	}
}

func TestValidateNormalizesFormat(t *testing.T) {
	s := &grabber.Settings{Format: " EPUB ", ConvertImages: grabber.ConvertImagesDefault, JPEGQuality: grabber.JPEGQualityDefault}
	if _, err := Validate(s); err != nil {
		t.Fatalf("Validate() = %v, want ok", err)
	}
	if s.Format != packer.FormatEPUB {
		t.Errorf("format %q, want the normalised %q the packer reads", s.Format, packer.FormatEPUB)
	}
}

func TestValidateJPEGQuality(t *testing.T) {
	for _, tt := range []struct {
		quality int
		ok      bool
	}{
		{1, true},
		{grabber.JPEGQualityDefault, true},
		{100, true},
		{0, false},
		{-5, false},
		{101, false},
	} {
		s := &grabber.Settings{Format: packer.FormatCBZ, ConvertImages: grabber.ConvertImagesDefault, JPEGQuality: tt.quality}
		_, err := Validate(s)
		if (err == nil) != tt.ok {
			t.Errorf("Validate(jpeg quality %d) = %v, want ok %v", tt.quality, err, tt.ok)
		}
		var se *SettingError
		if err != nil && (!errors.As(err, &se) || se.Setting != "jpeg-quality") {
			t.Errorf("Validate(jpeg quality %d): %v is not a jpeg-quality SettingError", tt.quality, err)
		}
	}
}
