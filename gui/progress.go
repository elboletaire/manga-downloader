// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
)

// ProgressDTO contains absolute counts, separate from the weighted 80/20 bar.
// Packing totals include output jobs discovered so far, and are exact once
// the download phase ends. Failed/skipped chapters never count as downloaded.
type ProgressDTO struct {
	Downloaded int `json:"downloaded"`
	Chapters   int `json:"chapters"`
	Prepared   int `json:"prepared"`
	Written    int `json:"written"`
	Images     int `json:"images"`
	Files      int `json:"files"`
	FileTotal  int `json:"fileTotal"`
}

type progressState struct {
	downloaded map[*grabber.Chapter]bool
	packing    map[core.PackTarget]packer.Progress
}

func (c *Controller) Progress() ProgressDTO {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := ProgressDTO{Downloaded: len(c.detail.downloaded), Chapters: c.runinfo.Chapters, FileTotal: c.runinfo.Rows}
	for _, task := range c.detail.packing {
		p.Prepared += task.Prepared
		p.Written += task.Written
		p.Images += task.Total
		if task.Phase == "finished" {
			p.Files++
		}
	}
	return p
}

func (e events) ChapterDownloaded(ch *grabber.Chapter) {
	c := e.c
	c.mu.Lock()
	if c.detail.downloaded == nil {
		c.detail.downloaded = map[*grabber.Chapter]bool{}
	}
	c.detail.downloaded[ch] = true
	c.mu.Unlock()
	c.emit()
}

func (e events) PackingProgress(target core.PackTarget, p packer.Progress) {
	c := e.c
	c.mu.Lock()
	if c.detail.packing == nil {
		c.detail.packing = map[core.PackTarget]packer.Progress{}
	}
	c.detail.packing[target] = p
	c.mu.Unlock()
	c.emit()
}
