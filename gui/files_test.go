// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
)

func TestIOSFilesURL(t *testing.T) {
	for dir, want := range map[string]string{
		"/var/mobile/Containers/Data/Application/ABC/Documents":                   "shareddocuments:///var/mobile/Containers/Data/Application/ABC/Documents",
		"/var/mobile/Containers/Data/Application/ABC/Documents/One Piece":         "shareddocuments:///var/mobile/Containers/Data/Application/ABC/Documents/One%20Piece",
		"/var/mobile/Documents/Café #1?":                                          "shareddocuments:///var/mobile/Documents/Caf%C3%A9%20%231%3F",
		"/private/var/mobile/Containers/Data/Application/ABC/Documents/One Piece": "shareddocuments:///var/mobile/Containers/Data/Application/ABC/Documents/One%20Piece",
	} {
		if got := iosFilesURL(dir); got != want {
			t.Errorf("iosFilesURL(%q) = %q, want %q", dir, got, want)
		}
	}
}

func TestAndroidFilesURI(t *testing.T) {
	roots := []string{"/storage/emulated/0", "/sdcard"}
	const prefix = "content://com.android.externalstorage.documents/document/"
	for dir, want := range map[string]string{
		"/storage/emulated/0/Download/Manga Downloader":           prefix + "primary%3ADownload%2FManga%20Downloader",
		"/storage/emulated/0/Download/Manga Downloader/One Piece": prefix + "primary%3ADownload%2FManga%20Downloader%2FOne%20Piece",
		"/storage/emulated/0/Download/日本":                         prefix + "primary%3ADownload%2F%E6%97%A5%E6%9C%AC",
		"/storage/emulated/0/a#b?c":                               prefix + "primary%3Aa%23b%3Fc",
		"/storage/emulated/0":                                     prefix + "primary%3A",
		"/sdcard/Download/Manga Downloader":                       prefix + "primary%3ADownload%2FManga%20Downloader",
	} {
		got, ok := androidFilesURI(roots, dir)
		if !ok || got != want {
			t.Errorf("androidFilesURI(%q) = %q, %v, want %q", dir, got, ok, want)
		}
	}
	for _, dir := range []string{"/data/local/tmp", "/storage/emulated/0-other/x", "relative/dir"} {
		if got, ok := androidFilesURI(roots, dir); ok {
			t.Errorf("androidFilesURI(%q) = %q, want no URI outside the roots", dir, got)
		}
	}
}

func TestAndroidURIEncodeMatchesUriEncode(t *testing.T) {
	for in, want := range map[string]string{
		"AZaz09_-!.~'()*": "AZaz09_-!.~'()*",
		"a b:c/d":         "a%20b%3Ac%2Fd",
		"日":               "%E6%97%A5",
	} {
		if got := androidURIEncode(in); got != want {
			t.Errorf("androidURIEncode(%q) = %q, want %q", in, got, want)
		}
	}
}

// androidStorage points the shared storage at a temp folder and returns the
// output folder under it, which is where a phone's downloads go
func androidStorage(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("EXTERNAL_STORAGE", root)
	out := filepath.Join(root, "Download", "Manga Downloader")
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}

	return out
}

// runTo starts a run into the output folder with configure applied, and waits for it to end
func runTo(t *testing.T, a *App, sink *fakeSink, out string, configure func(*grabber.Settings)) {
	t.Helper()
	if err := a.ctrl.Configure(func(s *grabber.Settings) {
		s.OutputDir = out
		if configure != nil {
			configure(s)
		}
	}); err != nil {
		t.Fatal(err)
	}
	a.ctrl.SetAll(true)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the run to end", func() bool { return a.ctrl.Summary() != nil && !a.ctrl.Running() })
	waitKeepAliveOff(t, sink)
}

func TestOpenInFilesIsRefusedOnDesktop(t *testing.T) {
	forceHost(t, "linux")
	a, sink := loadedApp(t, 1)
	if err := a.OpenInFiles(); messageKey(err) != "errors.filesDesktop" {
		t.Errorf("OpenInFiles() = %v, want the desktop refusal", err)
	}
	if len(sink.filesOpened) != 0 {
		t.Errorf("opened %v on desktop, want nothing", sink.filesOpened)
	}
	if st := a.State(); st.CanOpenFiles {
		t.Errorf("CanOpenFiles on desktop = true, want false")
	}
}

func TestOpenInFilesBeforeARunOpensTheOutputFolder(t *testing.T) {
	forceHost(t, "android")
	out := androidStorage(t)
	a, sink := loadedApp(t, 1)
	if err := a.ctrl.Configure(func(s *grabber.Settings) { s.OutputDir = out }); err != nil {
		t.Fatal(err)
	}
	if st := a.State(); st.CanOpenFiles {
		t.Errorf("CanOpenFiles before a run = true, want false")
	}

	if err := a.OpenInFiles(); err != nil {
		t.Fatal(err)
	}
	want := androidDocumentsPrefix + "primary%3ADownload%2FManga%20Downloader"
	if len(sink.filesOpened) != 1 || sink.filesOpened[0].folderURL != want || len(sink.filesOpened[0].fallback) != 0 {
		t.Errorf("OpenFiles calls = %+v, want the output folder %s", sink.filesOpened, want)
	}
}

func TestOpenInFilesAfterARunRecordsTheSavedFiles(t *testing.T) {
	forceHost(t, "android")
	out := androidStorage(t)
	a, sink := loadedApp(t, 2)
	runTo(t, a, sink, out, nil)
	if st := a.State(); !st.CanOpenFiles || !st.CanShare {
		t.Fatalf("CanOpenFiles, CanShare = %v, %v after a run, want both true", st.CanOpenFiles, st.CanShare)
	}

	if err := a.OpenInFiles(); err != nil {
		t.Fatal(err)
	}
	want := androidDocumentsPrefix + "primary%3ADownload%2FManga%20Downloader"
	if len(sink.filesOpened) != 1 || sink.filesOpened[0].folderURL != want {
		t.Fatalf("OpenFiles calls = %+v, want the output folder %s", sink.filesOpened, want)
	}
	if got := sink.filesOpened[0].fallback; len(got) != 2 {
		t.Errorf("fallback = %v, want the 2 saved files", got)
	}
}

func TestOpenInFilesOpensTheSeriesFolder(t *testing.T) {
	forceHost(t, "android")
	out := androidStorage(t)
	a, sink := loadedApp(t, 2)
	runTo(t, a, sink, out, func(s *grabber.Settings) { s.SeriesFolder = true })

	dir := a.ctrl.Summary().Dir
	if err := a.OpenInFiles(); err != nil {
		t.Fatal(err)
	}
	want := androidDocumentsPrefix + androidURIEncode("primary:Download/Manga Downloader/"+filepath.Base(dir))
	if len(sink.filesOpened) != 1 || sink.filesOpened[0].folderURL != want {
		t.Errorf("OpenFiles calls = %+v, want the series folder %s", sink.filesOpened, want)
	}
}

func TestOpenInFilesFallsBackToTheOutputFolderWhenTheSeriesFolderIsGone(t *testing.T) {
	forceHost(t, "android")
	out := androidStorage(t)
	a, sink := loadedApp(t, 2)
	runTo(t, a, sink, out, func(s *grabber.Settings) { s.SeriesFolder = true })

	if err := os.RemoveAll(a.ctrl.Summary().Dir); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenInFiles(); err != nil {
		t.Fatal(err)
	}
	want := androidDocumentsPrefix + "primary%3ADownload%2FManga%20Downloader"
	if len(sink.filesOpened) != 1 || sink.filesOpened[0].folderURL != want {
		t.Errorf("OpenFiles calls = %+v, want the output folder %s", sink.filesOpened, want)
	}
}

func TestOpenInFilesAfterARawRunOpensTheFolder(t *testing.T) {
	forceHost(t, "android")
	out := androidStorage(t)
	a, sink := loadedApp(t, 2)
	runTo(t, a, sink, out, func(s *grabber.Settings) { s.Format = packer.FormatRaw })

	if st := a.State(); !st.CanOpenFiles || st.CanShare {
		t.Fatalf("CanOpenFiles, CanShare = %v, %v after a raw run, want true, false", st.CanOpenFiles, st.CanShare)
	}
	if err := a.OpenInFiles(); err != nil {
		t.Fatal(err)
	}
	if len(sink.filesOpened) != 1 || sink.filesOpened[0].folderURL == "" || len(sink.filesOpened[0].fallback) != 0 {
		t.Errorf("OpenFiles calls = %+v, want the folder and no fallback", sink.filesOpened)
	}
}

func TestOpenInFilesOutsideTheStorageWithNothingSaved(t *testing.T) {
	forceHost(t, "android")
	t.Setenv("EXTERNAL_STORAGE", t.TempDir())
	a, sink := loadedApp(t, 2)
	runTo(t, a, sink, t.TempDir(), func(s *grabber.Settings) { s.Format = packer.FormatRaw })

	if err := a.OpenInFiles(); messageKey(err) != "errors.nothingToShare" {
		t.Errorf("OpenInFiles() = %v, want nothingToShare", err)
	}
	if len(sink.filesOpened) != 0 {
		t.Errorf("OpenFiles calls = %+v, want none", sink.filesOpened)
	}
}

func TestOpenInFilesOnIOSFallsBackToTheFolder(t *testing.T) {
	forceHost(t, "ios")
	a, sink := loadedApp(t, 1)
	dir := a.ctrl.Settings().OutputDir
	if err := a.OpenInFiles(); err != nil {
		t.Fatal(err)
	}
	if len(sink.filesOpened) != 1 {
		t.Fatalf("OpenFiles calls = %+v, want one", sink.filesOpened)
	}
	got := sink.filesOpened[0]
	if got.folderURL != iosFilesURL(dir) {
		t.Errorf("folderURL = %q, want %q", got.folderURL, iosFilesURL(dir))
	}
	if len(got.fallback) != 1 || got.fallback[0] != dir {
		t.Errorf("fallback = %v, want the folder itself", got.fallback)
	}
}
