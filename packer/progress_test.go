// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"path/filepath"
	"testing"

	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
)

func TestPackingProgressIncludesPreparationAndFinalization(t *testing.T) {
	for _, format := range []string{FormatCBZ, FormatCBR, FormatEPUB, FormatPDF, FormatRaw} {
		t.Run(format, func(t *testing.T) {
			s := &fakeSite{title: "Progress", template: FilenameTemplateDefault, format: format}
			ch := &DownloadedChapter{Chapter: &grabber.Chapter{Number: 1, Title: "Start"}, Files: []*downloader.File{{Data: pngBytes(t, flatImage(8, 12))}, {Data: jpegBytes(t, flatImage(8, 12))}}}
			var snapshots []Progress
			name, err := PackSingle(t.TempDir(), s, ch, func(int, int) {}, func(p Progress) { snapshots = append(snapshots, p) })
			if err != nil {
				t.Fatal(name, err)
			}
			if snapshots[0] != (Progress{Phase: "preparing", Total: 2}) {
				t.Fatalf("initial snapshot: %+v", snapshots[0])
			}
			last := snapshots[len(snapshots)-1]
			if last != (Progress{Phase: "finished", Prepared: 2, Written: 2, Total: 2}) {
				t.Fatalf("final snapshot: %+v", last)
			}
			prepared, written := 0, 0
			for _, p := range snapshots {
				if p.Prepared < prepared || p.Written < written || p.Total != 2 {
					t.Fatalf("counter regressed: %+v", snapshots)
				}
				if p.Phase == "writing" && p.Prepared != 2 {
					t.Fatal("writing reported before preparation completed")
				}
				prepared, written = p.Prepared, p.Written
			}
		})
	}
}

func TestPackingFailureNeverReportsSavedFile(t *testing.T) {
	s := &fakeSite{title: "Progress", template: FilenameTemplateDefault, format: FormatPDF}
	ch := &DownloadedChapter{Chapter: &grabber.Chapter{Number: 1}, Files: []*downloader.File{{Data: pngBytes(t, flatImage(8, 12))}}}
	_, err := PackSingle(filepath.Join(t.TempDir(), "missing"), s, ch, func(int, int) {}, func(p Progress) {
		if p.Phase == "finished" {
			t.Error("failed file reported finished")
		}
	})
	if err == nil {
		t.Fatal("expected output directory error")
	}
}
