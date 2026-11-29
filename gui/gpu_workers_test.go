// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSavedGPUWorkerDefaults(t *testing.T) {
	for _, data := range []string{`{}`, `{"gpuWorkers":0}`, `{"gpuWorkers":-1}`, `{"gpuWorkers":65}`} {
		path := filepath.Join(t.TempDir(), "gui.json")
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		s := defaultSettings()
		if err := loadOptions(path, s); err != nil {
			t.Fatal(err)
		}
		if s.GPUWorkers != 4 {
			t.Errorf("%s loaded as %d", data, s.GPUWorkers)
		}
	}
}
