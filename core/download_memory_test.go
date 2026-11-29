// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
)

func TestDownloadReclaimsHeapBeforeReturning(t *testing.T) {
	// Disable allocation-triggered collection so a collection here must come
	// from the completed run, even if the desktop app never allocates again.
	previous := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(previous)
	for _, mode := range []string{"success", "cancelled", "output-error"} {
		t.Run(mode, func(t *testing.T) {
			site := newFakeSite(t, fakeChapter{number: 1, pages: 2})
			series, dir := newSeries(t, site, true)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "cancelled" {
				cancel()
			}
			if mode == "output-error" {
				path := filepath.Join(dir, "file")
				if err := os.WriteFile(path, []byte("occupied"), 0600); err != nil {
					t.Fatal(err)
				}
				series.settings.OutputDir = path
			}
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := series.Download(ctx, listed(site), nil, "1", nil)
			runtime.ReadMemStats(&after)
			if (err == nil) != (mode == "success") {
				t.Fatalf("unexpected result for %s: %v", mode, err)
			}
			if after.NumGC <= before.NumGC {
				t.Fatal("run returned without collecting unused image buffers")
			}
		})
	}
}
