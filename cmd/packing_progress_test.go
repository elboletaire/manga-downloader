// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
)

func TestPackingCountersReplaceSnapshotsWithoutDoubleCounting(t *testing.T) {
	m := newProgressModel("Series", "", false, false, false, true)
	m.width, m.detailTotal = 200, 24
	chapter := &grabber.Chapter{Number: 1}
	target := core.PackTarget{Chapter: chapter}
	for range 2 {
		next, _ := m.Update(detailedDownloadedMsg{chapter: chapter})
		m = next.(progressModel)
	}
	for _, p := range []packer.Progress{
		{Phase: "preparing", Prepared: 1, Total: 3},
		{Phase: "writing", Prepared: 3, Written: 2, Total: 3},
		{Phase: "finished", Prepared: 3, Written: 3, Total: 3},
	} {
		next, _ := m.Update(detailedPackingMsg{target: target, progress: p})
		m = next.(progressModel)
	}
	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"Downloaded chapters: 1/24", "Prepared: 3/3", "Output: 3/3", "Saved files: 1"} {
		if !strings.Contains(view, want) {
			t.Errorf("view %q missing %q", view, want)
		}
	}
	if strings.Count(view, "Downloaded chapters:") != 1 || strings.Contains(view, "Prepared: 1/3") {
		t.Fatalf("old counter snapshots retained in view: %q", view)
	}
}
