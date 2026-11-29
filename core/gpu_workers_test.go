// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"github.com/elboletaire/manga-downloader/grabber"
	"testing"
)

func TestGPUWorkerSettings(t *testing.T) {
	for _, n := range []int{0, 1, 4, 7, 8, 12, 16, 64, -1, 65} {
		s := &grabber.Settings{Format: "pdf", ConvertImages: "none", JPEGQuality: 90, GPUWorkers: n}
		_, err := Validate(s)
		valid := n >= 0 && n <= 64
		if (err == nil) != valid {
			t.Errorf("workers %d: %v", n, err)
		}
		if n == 0 && s.GPUWorkers != 4 {
			t.Error("legacy settings must default to four")
		}
	}
}
