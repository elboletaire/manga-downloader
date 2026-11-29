// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"fmt"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
	"testing"
)

func TestProgressCountsRealDownloadsAndOutputForAllGroupingModes(t *testing.T) {
	for _, mode := range []string{"chapters", "bundle", "volumes", "parts"} {
		t.Run(mode, func(t *testing.T) {
			chs := chapters(3, 2)
			for i := range chs {
				chs[i].volume = 1
			}
			c, _, _ := newTestController(t, mode == "bundle", nil, chs...)
			if mode == "volumes" || mode == "parts" {
				if err := c.Configure(func(s *grabber.Settings) {
					s.Volumes = "auto"
					if mode == "parts" {
						s.Volumes = core.VolumesParts
					}
				}); err != nil {
					t.Fatal(err)
				}
			}
			if err := c.Load("https://example.com/manga/test"); err != nil {
				t.Fatal(err)
			}
			c.SetAll(true)
			for run := 0; run < 2; run++ {
				if err := c.Start(); err != nil {
					t.Fatal(err)
				}
				s := waitFinished(t, c)
				if s.Err != nil || len(s.Failures) > 0 {
					t.Fatalf("summary: %+v", s)
				}
				p := c.Progress()
				expectedFiles := 3
				if mode == "bundle" || mode == "volumes" {
					expectedFiles = 1
				}
				if p.Downloaded != 3 || p.Chapters != 3 || p.Prepared != 6 || p.Written != 6 || p.Images != 6 || p.Files != expectedFiles || p.FileTotal != expectedFiles {
					t.Fatalf("run %d: %+v", run, p)
				}
			}
		})
	}
}

func TestLiveProgressUpdatesOneTaskWithoutDoubleCounting(t *testing.T) {
	c, _, _ := newTestController(t, false, nil, chapters(2, 2)...)
	c.runinfo = RunInfo{Chapters: 2, Rows: 2}
	e := events{c: c}
	ch := &grabber.Chapter{Number: 1}
	target := core.PackTarget{Chapter: ch}
	e.ChapterDownloaded(ch)
	e.ChapterDownloaded(ch)
	e.PackingProgress(target, packer.Progress{Phase: "preparing", Prepared: 1, Total: 2})
	if p := c.Progress(); p.Downloaded != 1 || p.Prepared != 1 || p.Written != 0 || p.Files != 0 {
		t.Fatal(p)
	}
	e.PackingProgress(target, packer.Progress{Phase: "writing", Prepared: 2, Written: 1, Total: 2})
	if p := c.Progress(); p.Images != 2 || p.Prepared != 2 || p.Written != 1 || p.Files != 0 {
		t.Fatal(p)
	}
	e.PackingProgress(target, packer.Progress{Phase: "finished", Prepared: 2, Written: 2, Total: 2})
	if p := c.Progress(); p.Files != 1 || p.Images != 2 {
		t.Fatal(p)
	}
}

func TestFailedDownloadIsNotCountedAsDownloaded(t *testing.T) {
	c, _, _ := newTestController(t, true, nil, fakeChapter{number: 1, pages: 2}, fakeChapter{number: 2, pages: 2, fail: map[int]bool{0: true}})
	if err := c.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	c.SetAll(true)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	waitFinished(t, c)
	if p := c.Progress(); p.Downloaded != 1 || p.Chapters != 2 {
		t.Fatal(fmt.Sprintf("failed chapter counted: %+v", p))
	}
}
