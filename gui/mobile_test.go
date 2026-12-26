// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
)

// forceHost makes the app believe it runs on goos until the test ends
func forceHost(t *testing.T, goos string) {
	t.Helper()
	saved := hostOS
	hostOS = goos
	t.Cleanup(func() { hostOS = saved })
}

// messageKey is the key of the message error err, "" when it isn't one
func messageKey(err error) string {
	var ue *uiError
	if errors.As(err, &ue) {
		return ue.Key
	}

	return ""
}

func TestPlatformNameFollowsTheHost(t *testing.T) {
	for goos, want := range map[string]string{"linux": "desktop", "windows": "desktop", "darwin": "desktop", "android": "android", "ios": "ios"} {
		forceHost(t, goos)
		if got := platformName(); got != want {
			t.Errorf("%s: platformName() = %q, want %q", goos, got, want)
		}
		if got := isMobile(); got != (want != "desktop") {
			t.Errorf("%s: isMobile() = %v", goos, got)
		}
	}
}

func TestStateNamesThePlatform(t *testing.T) {
	forceHost(t, "android")
	a, _, _ := newTestApp(t, 1)
	if got := a.State().Platform; got != "android" {
		t.Errorf("State().Platform = %q, want android", got)
	}
}

func TestMobileFolderActionsAreRefused(t *testing.T) {
	forceHost(t, "android")
	a, sink, _ := newTestApp(t, 1)

	if _, err := a.ChooseFolder("Pick"); messageKey(err) != "errors.mobileFolder" {
		t.Errorf("ChooseFolder error = %v, want errors.mobileFolder", err)
	}
	if len(sink.picked) != 0 {
		t.Errorf("the folder picker opened on mobile: %v", sink.picked)
	}
	if err := a.OpenFolder(); messageKey(err) != "errors.mobileFolder" {
		t.Errorf("OpenFolder error = %v, want errors.mobileFolder", err)
	}
}

func TestMobileLibraryMethodsAreRefused(t *testing.T) {
	forceHost(t, "ios")
	a, _, _ := newTestApp(t, 1)

	if _, err := a.ReloadLibrary(); messageKey(err) != "errors.mobileLibrary" {
		t.Errorf("ReloadLibrary error = %v", err)
	}
	if _, err := a.AddLibraryEntry("https://example.com/series"); messageKey(err) != "errors.mobileLibrary" {
		t.Errorf("AddLibraryEntry error = %v", err)
	}
	if _, err := a.AddLoadedToLibrary(); messageKey(err) != "errors.mobileLibrary" {
		t.Errorf("AddLoadedToLibrary error = %v", err)
	}
	if _, err := a.LibraryFiles(1); messageKey(err) != "errors.mobileLibrary" {
		t.Errorf("LibraryFiles error = %v", err)
	}
	if err := a.OpenLibraryFile(); messageKey(err) != "errors.mobileLibrary" {
		t.Errorf("OpenLibraryFile error = %v", err)
	}
	if err := a.UpdateLibrary([]int{1}, true); messageKey(err) != "errors.mobileLibrary" {
		t.Errorf("UpdateLibrary error = %v", err)
	}
	if a.ctrl.lib.updating() {
		t.Error("a library update started on mobile")
	}
	if dto := a.Library(); dto.Exists || len(dto.Entries) != 0 {
		t.Errorf("Library() = %+v on mobile, want an empty library", dto)
	}
	if keys := a.LibraryKeys(); keys == nil || len(keys) != 0 {
		t.Errorf("LibraryKeys() = %v on mobile, want none", keys)
	}
}

func TestMobileProbeNeverStarts(t *testing.T) {
	forceHost(t, "android")
	a, _, _ := newTestApp(t, 1)
	c := a.ctrl

	c.lib.mu.Lock()
	c.lib.probes.enqueue(&probeJob{id: 1, url: "https://example.com/series", lang: "en"})
	c.startProbesLocked()
	c.lib.mu.Unlock()

	if c.lib.probes.worker {
		t.Error("the probe loop started on mobile")
	}
}

func TestMobileUpdateCheckRunsWhenOn(t *testing.T) {
	for _, goos := range []string{"android", "ios"} {
		forceHost(t, goos)
		if !shouldCheckUpdates("v1.2.3", PrefsDTO{CheckUpdates: true}) {
			t.Errorf("the update check doesn't run on %s", goos)
		}
		if shouldCheckUpdates("v1.2.3", PrefsDTO{}) {
			t.Errorf("the update check runs on %s with the pref off", goos)
		}
	}
}

func TestMobileNeverHasAOneClickInstall(t *testing.T) {
	forceHost(t, "android")
	a, _, _ := newTestApp(t, 1)
	if a.installed {
		t.Error("an Android build is an installed copy")
	}
	if err := a.Update(); messageKey(err) != "errors.updateUnavailable" {
		t.Errorf("Update error = %v, want errors.updateUnavailable", err)
	}
}

func TestMobileDefaultsStartSmall(t *testing.T) {
	forceHost(t, "android")
	t.Setenv("EXTERNAL_STORAGE", t.TempDir())
	s := defaultSettings()
	if s.MaxConcurrency.Chapters != 2 || s.MaxConcurrency.Pages != 4 {
		t.Errorf("concurrency = %d/%d, want 2/4", s.MaxConcurrency.Chapters, s.MaxConcurrency.Pages)
	}
	if s.ConvertImages != "none" {
		t.Errorf("ConvertImages = %q, want none", s.ConvertImages)
	}
}

func TestMobileOutputDirAndroid(t *testing.T) {
	forceHost(t, "android")
	storage := t.TempDir()
	t.Setenv("EXTERNAL_STORAGE", storage)
	want := filepath.Join(storage, "Download", "Manga Downloader")
	if got := defaultOutputDir(); got != want {
		t.Errorf("defaultOutputDir() = %q, want %q", got, want)
	}

	t.Setenv("EXTERNAL_STORAGE", "")
	if got := defaultOutputDir(); got != filepath.Join("/storage/emulated/0", "Download", "Manga Downloader") {
		t.Errorf("without EXTERNAL_STORAGE: %q", got)
	}
}

func TestAndroidStorageRootsAreDeduped(t *testing.T) {
	t.Setenv("EXTERNAL_STORAGE", "")
	if got, want := androidStorageRoots(), []string{"/storage/emulated/0", "/sdcard"}; !slices.Equal(got, want) {
		t.Errorf("without EXTERNAL_STORAGE: %q, want %q", got, want)
	}

	t.Setenv("EXTERNAL_STORAGE", "/storage/emulated/0")
	if got, want := androidStorageRoots(), []string{"/storage/emulated/0", "/sdcard"}; !slices.Equal(got, want) {
		t.Errorf("EXTERNAL_STORAGE equal to the default: %q, want %q", got, want)
	}
}

func TestMobileOutputDirIOS(t *testing.T) {
	forceHost(t, "ios")
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got, want := defaultOutputDir(), filepath.Join(home, "Documents"); got != want {
		t.Errorf("defaultOutputDir() = %q, want %q", got, want)
	}
}

func TestMobileOutputDirIsPinned(t *testing.T) {
	forceHost(t, "android")
	t.Setenv("EXTERNAL_STORAGE", t.TempDir())
	want := defaultOutputDir()

	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"outputDir":"/books"}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if s.OutputDir != want {
		t.Errorf("a saved output folder was loaded: %q, want %q", s.OutputDir, want)
	}

	a, _, _ := newTestApp(t, 1)
	o := a.Options()
	o.OutputDir = "/elsewhere"
	if err := a.SetOptions(o); err != nil {
		t.Fatal(err)
	}
	if got := a.Options().OutputDir; got == "/elsewhere" {
		t.Errorf("SetOptions changed the output folder on mobile to %q", got)
	}
}

func TestMobileSavedBundleMapsToChapters(t *testing.T) {
	forceHost(t, "android")
	t.Setenv("EXTERNAL_STORAGE", t.TempDir())
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"packAs":"bundle","concurrency":4,"concurrencyPages":8}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if s.Bundle || s.Volumes != "" {
		t.Errorf("a saved one file kept its bundle: bundle=%v volumes=%q", s.Bundle, s.Volumes)
	}
	if got := optionsOf(*s).PackAs; got != PackChapters {
		t.Errorf("PackAs = %q, want %q", got, PackChapters)
	}
	if s.MaxConcurrency.Chapters != 4 || s.MaxConcurrency.Pages != 8 {
		t.Errorf("saved concurrency not kept: %d/%d", s.MaxConcurrency.Chapters, s.MaxConcurrency.Pages)
	}
}

func TestMobileIgnoresStartOnLibrary(t *testing.T) {
	forceHost(t, "android")
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"startOnLibrary":true,"simpleStart":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); got.StartOnLibrary {
		t.Errorf("startOnLibrary kept on mobile: %+v", got)
	}
}

func TestMobileBrowserErrorIsTranslated(t *testing.T) {
	// a browser-only site fails inside the title or the chapters fetch, so the wrapped forms must translate too
	for _, err := range []error{
		browser.ErrMobileNoBrowser,
		&core.TitleError{Err: fmt.Errorf("x: %w", browser.ErrMobileNoBrowser)},
		&core.ChaptersError{Errs: []error{fmt.Errorf("x: %w", browser.ErrMobileNoBrowser)}},
	} {
		_, m := loadMessage(err)
		if m == nil || m.Key != "errors.mobileBrowser" {
			t.Errorf("loadMessage(%T) message = %+v, want errors.mobileBrowser", err, m)
		}
	}
}

// a chapter that needs the browser is a row's reason and a failure's, translated like the listing's
func TestMobileBrowserChapterErrorIsTranslated(t *testing.T) {
	err := fmt.Errorf("fetching pages: %w", browser.ErrMobileNoBrowser)
	if m := messageOf(err); m == nil || m.Key != "errors.mobileBrowser" {
		t.Errorf("messageOf(%v) = %+v, want errors.mobileBrowser", err, m)
	}
}

func TestDesktopOptionsStillUseTheCLIDefaults(t *testing.T) {
	forceHost(t, "linux")
	s := defaultSettings()
	if int(s.MaxConcurrency.Chapters) != DefaultChapterConcurrency || int(s.MaxConcurrency.Pages) != DefaultPageConcurrency {
		t.Errorf("desktop concurrency = %d/%d", s.MaxConcurrency.Chapters, s.MaxConcurrency.Pages)
	}
	if s.ConvertImages != grabber.ConvertImagesDefault {
		t.Errorf("desktop ConvertImages = %q", s.ConvertImages)
	}
}

func TestMobileSetStartOnLibraryIsNoOp(t *testing.T) {
	forceHost(t, "android")
	a, _, _ := newTestApp(t, 1)
	before := a.State().Prefs

	if err := a.SetStartOnLibrary(true); err != nil {
		t.Fatalf("SetStartOnLibrary on mobile = %v, want nil", err)
	}
	if got := a.State().Prefs; got != before || got.StartOnLibrary {
		t.Errorf("prefs changed on mobile: %+v, was %+v", got, before)
	}
}

func TestMobileDoesNotReadTheLibrary(t *testing.T) {
	for _, tc := range []struct {
		goos string
		read bool
	}{{"android", false}, {"linux", true}} {
		t.Run(tc.goos, func(t *testing.T) {
			forceHost(t, tc.goos)
			c, _, _ := newTestController(t, false, nil, chapters(1, 2)...)
			path := filepath.Join(t.TempDir(), "series.yaml")
			if err := os.WriteFile(path, []byte("series: []\n"), 0600); err != nil {
				t.Fatal(err)
			}
			c.lib.path = path
			a := newApp(c, &fakeSink{}, "", "", "v1.2.3")

			if got := c.lib.snapshot().Exists; got != tc.read {
				t.Errorf("library read at startup = %v, want %v", got, tc.read)
			}
			if tc.goos == "android" {
				if st := a.State(); st.Library != (LibraryStateDTO{}) {
					t.Errorf("State.Library on mobile = %+v, want empty", st.Library)
				}
			}
		})
	}
}

func TestMobileEnvPlanFillsOnlyUnusableVariables(t *testing.T) {
	const base = "/data/user/0/app/files"
	usable := map[string]bool{"/usable": true}
	check := func(dir string) bool { return usable[dir] }

	for _, tc := range []struct {
		name string
		env  map[string]string
		want map[string]string
	}{
		{
			name: "nothing set",
			env:  map[string]string{},
			want: map[string]string{"HOME": base, "XDG_CONFIG_HOME": base + "/config", "TMPDIR": base + "/tmp"},
		},
		{
			name: "usable values are kept",
			env:  map[string]string{"HOME": "/usable", "XDG_CONFIG_HOME": "/usable", "TMPDIR": "/usable"},
			want: map[string]string{},
		},
		{
			name: "only the unusable one is replaced",
			env:  map[string]string{"HOME": "/usable", "TMPDIR": "/nope"},
			want: map[string]string{"XDG_CONFIG_HOME": base + "/config", "TMPDIR": base + "/tmp"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			getenv := func(name string) string { return tc.env[name] }
			got := mobileEnvPlan(base, getenv, check)
			if len(got) != len(tc.want) {
				t.Fatalf("plan = %v, want %v", got, tc.want)
			}
			for name, dir := range tc.want {
				if got[name] != dir {
					t.Errorf("%s = %q, want %q", name, got[name], dir)
				}
			}
		})
	}
}
