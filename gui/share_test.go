// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
)

func TestShareLastIsRefusedOnDesktop(t *testing.T) {
	forceHost(t, "linux")
	a, sink := loadedApp(t, 1)
	if err := a.ShareLast(); messageKey(err) != "errors.shareDesktop" {
		t.Errorf("ShareLast() = %v, want the desktop refusal", err)
	}
	if len(sink.shared) != 0 {
		t.Errorf("shared %v on desktop, want nothing", sink.shared)
	}
}

func TestShareLastWithoutSavedFiles(t *testing.T) {
	forceHost(t, "android")
	a, sink := loadedApp(t, 1)
	if err := a.ShareLast(); messageKey(err) != "errors.nothingToShare" {
		t.Errorf("ShareLast() before a run = %v, want nothingToShare", err)
	}
	if st := a.State(); st.CanShare {
		t.Errorf("CanShare before a run = true, want false")
	}
	if len(sink.shared) != 0 {
		t.Errorf("shared %v with nothing saved, want nothing", sink.shared)
	}
}

func TestShareLastSharesTheSavedFiles(t *testing.T) {
	forceHost(t, "android")
	a, sink := loadedApp(t, 2)
	dir := a.ctrl.Settings().OutputDir
	a.ctrl.SetAll(true)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the run to end", func() bool { return a.ctrl.Summary() != nil && !a.ctrl.Running() })
	waitKeepAliveOff(t, sink)
	if st := a.State(); !st.CanShare {
		t.Fatal("CanShare after a run that saved files = false, want true")
	}

	if err := a.ShareLast(); err != nil {
		t.Fatal(err)
	}
	if len(sink.shared) != 1 || len(sink.shared[0]) != 2 {
		t.Fatalf("shared %v, want one share of 2 files", sink.shared)
	}
	for _, p := range sink.shared[0] {
		if filepath.Dir(p) != dir {
			t.Errorf("shared %q, want a file in %s", p, dir)
		}
		if _, err := os.Stat(p); err != nil {
			t.Errorf("shared %q, which isn't on disk: %v", p, err)
		}
	}
}

func TestShareLastSkipsFilesGone(t *testing.T) {
	forceHost(t, "android")
	a, sink := loadedApp(t, 2)
	a.ctrl.SetAll(true)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the run to end", func() bool { return a.ctrl.Summary() != nil && !a.ctrl.Running() })
	waitKeepAliveOff(t, sink)

	files := a.ctrl.Summary().Files
	if len(files) != 2 {
		t.Fatalf("Files = %v, want 2", files)
	}
	dir := a.ctrl.Summary().Dir
	if err := os.Remove(filepath.Join(dir, files[0])); err != nil {
		t.Fatal(err)
	}
	if err := a.ShareLast(); err != nil {
		t.Fatal(err)
	}
	if len(sink.shared) != 1 || len(sink.shared[0]) != 1 {
		t.Fatalf("shared %v, want the one file left", sink.shared)
	}

	if err := os.Remove(filepath.Join(dir, files[1])); err != nil {
		t.Fatal(err)
	}
	if err := a.ShareLast(); messageKey(err) != "errors.nothingToShare" {
		t.Errorf("ShareLast() with no file left = %v, want nothingToShare", err)
	}
}

// TestShareLastIsRefusedForRawOutput checks a raw run, whose files are folders,
// offers no share: the button stays hidden and ShareLast refuses
func TestShareLastIsRefusedForRawOutput(t *testing.T) {
	forceHost(t, "android")
	a, sink := loadedApp(t, 2)
	if err := a.ctrl.Configure(func(s *grabber.Settings) { s.Format = packer.FormatRaw }); err != nil {
		t.Fatal(err)
	}
	a.ctrl.SetAll(true)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the run to end", func() bool { return a.ctrl.Summary() != nil && !a.ctrl.Running() })
	waitKeepAliveOff(t, sink)

	if st := a.State(); st.CanShare {
		t.Errorf("CanShare after a raw run = true, want false")
	}
	if err := a.ShareLast(); messageKey(err) != "errors.nothingToShare" {
		t.Errorf("ShareLast() after a raw run = %v, want nothingToShare", err)
	}
	if len(sink.shared) != 0 {
		t.Errorf("shared %v after a raw run, want nothing", sink.shared)
	}
}
