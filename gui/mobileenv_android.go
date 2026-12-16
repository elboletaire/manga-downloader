// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build android

package main

import (
	"os"

	"github.com/elboletaire/manga-downloader/notice"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// mobileEnv gives the process the folders an Android app lacks: no HOME, and a
// TMPDIR that isn't writable. main calls it first, before newSession reads them.
func mobileEnv() {
	base := application.Mobile.StoragePath()
	if base == "" {
		return
	}
	for name, dir := range mobileEnvPlan(base, os.Getenv, writableDir) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			notice.Warn("%s: %v", name, err)
			continue
		}
		if err := os.Setenv(name, dir); err != nil {
			notice.Warn("%s: %v", name, err)
		}
	}
}

// writableDir is whether dir is an existing folder this process can write to
func writableDir(dir string) bool {
	if dir == "" {
		return false
	}
	f, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())

	return true
}
