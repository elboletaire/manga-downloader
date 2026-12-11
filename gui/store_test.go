// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/notice"
	"github.com/elboletaire/manga-downloader/packer"
)

func TestOptionsSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	want := OptionsDTO{
		OutputDir:        "/books",
		Format:           "epub",
		ReadingDirection: "ltr",
		PackAs:           PackBundle,
		Language:         "es",
		Scanlator:        "group",
		ConvertImages:    "avif,webp",
		JPEGQuality:      85,
		Concurrency:      3,
		ConcurrencyPages: 6,
		Retry:            0,
		Compress:         true,
		SkipPages:        "2,-1",
		SkipExisting:     true,
		SeriesFolder:     true,
		FilenameTemplate: "{{.Series}} {{.Number}}",
		BrowserVisible:   true,
	}
	if err := saveOptions(path, want, defaultPrefs()); err != nil {
		t.Fatal(err)
	}

	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if got := optionsOf(*s); got != want {
		t.Errorf("loaded %+v, want %+v", got, want)
	}
}

func TestPrefsSaveAndLoadRoundTrip(t *testing.T) {
	for _, want := range []PrefsDTO{
		{UILanguage: "ca", CheckUpdates: false, SimpleStart: false},
		{CheckUpdates: true, StartOnLibrary: true},
	} {
		path := filepath.Join(t.TempDir(), "gui.json")
		if err := saveOptions(path, OptionsDTO{Format: "raw"}, want); err != nil {
			t.Fatal(err)
		}
		if got := loadPrefs(path); got != want {
			t.Errorf("loaded prefs %+v, want %+v", got, want)
		}
	}
}

// the simple view hides the Library switch, so a hand-edited file with both on
// opens on the Library and loads simple view off
func TestLoadPrefsStartOnLibraryWinsOverSimpleStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"simpleStart":true,"startOnLibrary":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	got := loadPrefs(path)
	if got.SimpleStart || !got.StartOnLibrary {
		t.Errorf("loaded prefs %+v, want simple view off and the Library on", got)
	}
}

func TestValidUILanguage(t *testing.T) {
	cases := map[string]bool{"": true, "en": true, "es": true, "ca": true, "ja": true, "fr": false, "JA": false}
	for lang, want := range cases {
		if got := validUILanguage(lang); got != want {
			t.Errorf("validUILanguage(%q) = %v, want %v", lang, got, want)
		}
	}
}

func TestLoadPrefsUnknownUILanguageFollowsTheSystem(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"uiLanguage":"fr"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); got.UILanguage != "" {
		t.Errorf("uiLanguage = %q, want the system's", got.UILanguage)
	}
}

// a gui.json from before the preferences existed loads both halves
func TestOldGUIFileLoadsWithDefaultPrefs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"outputDir":"/books","format":"raw","language":"es","bundle":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if s.OutputDir != "/books" || s.Format != "raw" || s.Language != "es" || !s.Bundle {
		t.Errorf("old options not loaded: %+v", optionsOf(*s))
	}
	if got := loadPrefs(path); got != (PrefsDTO{CheckUpdates: true, SimpleStart: true}) {
		t.Errorf("prefs = %+v, want the defaults", got)
	}
}

func TestSaveOptionsIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "gui.json")
	if err := saveOptions(path, OptionsDTO{}, defaultPrefs()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Errorf("gui.json mode %o, want 0600", perm)
	}
}

func TestLoadOptionsMissingFileKeepsDefaults(t *testing.T) {
	s := defaultSettings()
	before := optionsOf(*s)
	if err := loadOptions(filepath.Join(t.TempDir(), "absent.json"), s); err != nil {
		t.Fatalf("missing file is not an error: %v", err)
	}
	if optionsOf(*s) != before {
		t.Error("a missing file changed the settings")
	}
}

func TestLoadOptionsPartialFileKeepsOtherKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":"raw","bundle":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	s.OutputDir = "/keep"
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if s.Format != "raw" || !s.Bundle {
		t.Errorf("present keys not loaded: format %q bundle %v", s.Format, s.Bundle)
	}
	if s.OutputDir != "/keep" || s.ConvertImages != grabber.ConvertImagesDefault {
		t.Errorf("missing keys changed: output %q convert %q", s.OutputDir, s.ConvertImages)
	}
}

func TestLoadOptionsCorruptFileLeavesSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":`), 0600); err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	before := optionsOf(*s)
	if err := loadOptions(path, s); err == nil {
		t.Fatal("a corrupt file was accepted")
	}
	if optionsOf(*s) != before {
		t.Error("a corrupt file changed the settings")
	}
}

// a file from before svg was a convert-images format gains svg once on load,
// keeping what it converted, and a file that has the version is taken as it is
func TestConvertImagesSVGMigration(t *testing.T) {
	tests := []struct {
		name string
		file string
		want string
	}{
		{"avif gains svg", `{"convertImages":"avif"}`, "avif,svg"},
		{"avif,webp gains svg", `{"convertImages":"avif,webp"}`, "avif,webp,svg"},
		{"webp gains svg", `{"convertImages":"webp"}`, "webp,svg"},
		{"none stays", `{"convertImages":"none"}`, "none"},
		{"current version keeps avif", `{"optionsVersion":1,"convertImages":"avif"}`, "avif"},
		{"current version keeps avif,webp", `{"optionsVersion":1,"convertImages":"avif,webp"}`, "avif,webp"},
		{"padded avif is trimmed before adding svg", `{"convertImages":" avif "}`, "avif,svg"},
		// the fallback already holds svg, so it's not added twice
		{"invalid value falls back to the default", `{"convertImages":"png"}`, "avif,svg"},
		{"no convert-images key keeps the default", `{"format":"cbz"}`, "avif,svg"},
		{"current version keeps none", `{"optionsVersion":1,"convertImages":"none"}`, "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "gui.json")
			if err := os.WriteFile(path, []byte(tt.file), 0600); err != nil {
				t.Fatal(err)
			}
			s := defaultSettings()
			if err := loadOptions(path, s); err != nil {
				t.Fatal(err)
			}
			if s.ConvertImages != tt.want {
				t.Errorf("convert-images %q, want %q", s.ConvertImages, tt.want)
			}
		})
	}
}

// the saved file records the options version, so the migration runs once
func TestSaveOptionsWritesVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := saveOptions(path, OptionsDTO{ConvertImages: "avif"}, defaultPrefs()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		OptionsVersion int `json:"optionsVersion"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.OptionsVersion != optionsVersion {
		t.Errorf("saved optionsVersion %d, want %d in %s", saved.OptionsVersion, optionsVersion, data)
	}
	if !strings.Contains(string(data), `"optionsVersion": 1`) {
		t.Errorf("the file doesn't hold \"optionsVersion\": 1: %s", data)
	}
	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if s.ConvertImages != "avif" {
		t.Errorf("a saved avif loaded as %q, want avif", s.ConvertImages)
	}
}

// every convert-images value the window can save must come back unchanged,
// so a preference written by one run loads in the next
func TestConvertImagesValuesSurviveSaving(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	for _, value := range []string{"avif", "avif,svg", "avif,webp,svg", "avif,webp", "webp", "svg", "none"} {
		if err := saveOptions(path, OptionsDTO{ConvertImages: value}, defaultPrefs()); err != nil {
			t.Fatal(err)
		}
		s := defaultSettings()
		if err := loadOptions(path, s); err != nil {
			t.Fatal(err)
		}
		if s.ConvertImages != value {
			t.Errorf("saved %q, loaded %q", value, s.ConvertImages)
		}
		if _, err := grabber.ParseConvertFormats(s.ConvertImages); err != nil {
			t.Errorf("%q is not accepted by the CLI's parser: %v", value, err)
		}
	}
}

func TestLoadOptionsConcurrencyAndRetry(t *testing.T) {
	tests := []struct {
		name                   string
		file                   string
		chapters, pages, retry uint8
		warnings               int
	}{
		{"missing keys keep the CLI's defaults", `{"format":"raw"}`, 5, 10, 3, 0},
		{"in range", `{"concurrency":2,"concurrencyPages":4,"retry":2}`, 2, 4, 2, 0},
		{"retry 0 disables retrying", `{"retry":0}`, 5, 10, 0, 0},
		{"at the limits", `{"concurrency":1,"concurrencyPages":1}`, 1, 1, 3, 0},
		{"out of range falls back", `{"concurrency":0,"concurrencyPages":11,"retry":4}`, 5, 10, 3, 3},
		{"negative falls back", `{"concurrency":-1,"concurrencyPages":-1,"retry":-1}`, 5, 10, 3, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "gui.json")
			if err := os.WriteFile(path, []byte(tt.file), 0600); err != nil {
				t.Fatal(err)
			}
			warnings := captureWarnings(t)

			s := defaultSettings()
			if err := loadOptions(path, s); err != nil {
				t.Fatal(err)
			}
			if s.MaxConcurrency.Chapters != tt.chapters || s.MaxConcurrency.Pages != tt.pages || s.Retry != tt.retry {
				t.Errorf("got concurrency %d, pages %d, retry %d; want %d, %d, %d",
					s.MaxConcurrency.Chapters, s.MaxConcurrency.Pages, s.Retry, tt.chapters, tt.pages, tt.retry)
			}
			if len(*warnings) != tt.warnings {
				t.Errorf("got %d warnings, want %d: %q", len(*warnings), tt.warnings, *warnings)
			}
		})
	}
}

// captureWarnings collects the warnings loadOptions reports for the rest of t
func captureWarnings(t *testing.T) *[]string {
	t.Helper()
	var warnings []string
	notice.SetHandler(func(level notice.Level, msg string) {
		if level == notice.LevelWarn {
			warnings = append(warnings, msg)
		}
	})
	t.Cleanup(func() { notice.SetHandler(nil) })
	return &warnings
}

func TestLoadOptionsNormalisesOrFallsBack(t *testing.T) {
	tests := []struct {
		name     string
		file     string
		check    func(t *testing.T, s *grabber.Settings)
		warnings int
	}{
		{"convert-images rejected", `{"convertImages":"jpeg","format":"raw"}`, func(t *testing.T, s *grabber.Settings) {
			if s.ConvertImages != grabber.ConvertImagesDefault || s.Format != "raw" {
				t.Errorf("convert-images %q, format %q; want the default and raw", s.ConvertImages, s.Format)
			}
			if _, err := grabber.ParseConvertFormats(s.ConvertImages); err != nil {
				t.Errorf("the fallback is rejected by the parser: %v", err)
			}
		}, 1},
		{"jpeg-quality rejected", `{"jpegQuality":0,"format":"raw"}`, func(t *testing.T, s *grabber.Settings) {
			if s.JPEGQuality != grabber.JPEGQualityDefault {
				t.Errorf("jpeg-quality %d, want the default %d", s.JPEGQuality, grabber.JPEGQualityDefault)
			}
		}, 1},
		{"reading-direction rejected", `{"readingDirection":"ttb","format":"epub"}`, func(t *testing.T, s *grabber.Settings) {
			if s.ReadingDirection != "rtl" || s.Format != "epub" {
				t.Errorf("reading-direction %q, format %q; want the default rtl and epub", s.ReadingDirection, s.Format)
			}
		}, 1},
		{"unknown format", `{"format":"mobi","readingDirection":"ltr"}`, func(t *testing.T, s *grabber.Settings) {
			if s.Format != "cbz" || s.ReadingDirection != "ltr" {
				t.Errorf("format %q, reading-direction %q; want cbz and ltr", s.Format, s.ReadingDirection)
			}
		}, 1},
		{"pdf accepted", `{"format":" PDF ","readingDirection":"ltr"}`, func(t *testing.T, s *grabber.Settings) {
			if s.Format != "pdf" {
				t.Errorf("format %q, want pdf", s.Format)
			}
		}, 0},
		{"cbr normalised", `{"format":" CBR "}`, func(t *testing.T, s *grabber.Settings) {
			if s.Format != "cbr" {
				t.Errorf("format %q, want cbr", s.Format)
			}
		}, 0},
		{"reading-direction case", `{"readingDirection":" LTR ","format":"epub"}`, func(t *testing.T, s *grabber.Settings) {
			if s.ReadingDirection != "ltr" {
				t.Errorf("reading-direction %q, want ltr", s.ReadingDirection)
			}
		}, 0},
		{"old file keeps defaults", `{"format":"raw"}`, func(t *testing.T, s *grabber.Settings) {
			if s.JPEGQuality != 90 || s.Compress || s.SkipExisting {
				t.Errorf("jpeg-quality %d, compress %v, skip-existing %v; want 90, off, off", s.JPEGQuality, s.Compress, s.SkipExisting)
			}
		}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "gui.json")
			if err := os.WriteFile(path, []byte(tt.file), 0600); err != nil {
				t.Fatal(err)
			}
			warnings := captureWarnings(t)

			s := defaultSettings()
			if err := loadOptions(path, s); err != nil {
				t.Fatalf("loadOptions: %v", err)
			}
			tt.check(t, s)
			if len(*warnings) != tt.warnings {
				t.Errorf("got %d warnings, want %d: %q", len(*warnings), tt.warnings, *warnings)
			}
		})
	}
}

func TestApplyOptionsKeepsCountsOutsideTheLimits(t *testing.T) {
	s := defaultSettings()
	o := optionsOf(*s)
	o.Concurrency, o.ConcurrencyPages, o.Retry = 2, 3, 0
	applyOptions(s, o)
	if s.MaxConcurrency.Chapters != 2 || s.MaxConcurrency.Pages != 3 || s.Retry != 0 {
		t.Fatalf("in-range counts not applied: %+v, retry %d", s.MaxConcurrency, s.Retry)
	}
	o.Concurrency, o.ConcurrencyPages, o.Retry = 0, 11, 4
	applyOptions(s, o)
	if s.MaxConcurrency.Chapters != 2 || s.MaxConcurrency.Pages != 3 || s.Retry != 0 {
		t.Errorf("out-of-range counts changed the settings: %+v, retry %d", s.MaxConcurrency, s.Retry)
	}
}

// files saved before "Pack as" only had the bundle switch
func TestLoadOptionsMigratesBundle(t *testing.T) {
	tests := []struct {
		file string
		want string
	}{
		{`{"bundle":true}`, PackBundle},
		{`{"bundle":false}`, PackChapters},
		{`{"packAs":"volumes"}`, PackVolumes},
		{`{"packAs":"volumes","bundle":true}`, PackVolumes},
		{`{"packAs":"parts"}`, PackParts},
		{`{"packAs":"nonsense"}`, PackChapters},
		{`{}`, PackChapters},
	}
	notice.SetHandler(func(notice.Level, string) {})
	t.Cleanup(func() { notice.SetHandler(nil) })
	for _, tt := range tests {
		path := filepath.Join(t.TempDir(), "gui.json")
		if err := os.WriteFile(path, []byte(tt.file), 0600); err != nil {
			t.Fatal(err)
		}
		s := defaultSettings()
		if err := loadOptions(path, s); err != nil {
			t.Fatal(err)
		}
		if got := optionsOf(*s).PackAs; got != tt.want {
			t.Errorf("%s: pack-as %q, want %q", tt.file, got, tt.want)
		}
		if s.Bundle != (tt.want == PackBundle) || (s.Volumes != "") != (tt.want == PackVolumes || tt.want == PackParts) {
			t.Errorf("%s: settings bundle %v volumes %q", tt.file, s.Bundle, s.Volumes)
		}
	}
}

// a saved filename template is migrated when it's the default from before
// {{.Group}}, and kept otherwise
func TestLoadOptionsMigratesFilenameTemplate(t *testing.T) {
	legacy := `{{.Series}} {{.Number}} - {{.Title}}{{if gt .Version 1}} v{{.Version}}{{end}}`
	tests := []struct {
		templ string
		want  string
	}{
		{legacy, packer.FilenameTemplateDefault},
		{"{{.Series}} {{.Number}}", "{{.Series}} {{.Number}}"},
	}
	for _, tt := range tests {
		path := filepath.Join(t.TempDir(), "gui.json")
		data, err := json.Marshal(map[string]string{"filenameTemplate": tt.templ})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		s := defaultSettings()
		if err := loadOptions(path, s); err != nil {
			t.Fatal(err)
		}
		if s.FilenameTemplate != tt.want {
			t.Errorf("%q: got %q, want %q", tt.templ, s.FilenameTemplate, tt.want)
		}
	}
}

func TestApplyPackAsKeepsVolumes(t *testing.T) {
	s := defaultSettings()
	applyPackAs(s, PackVolumes)
	if s.Volumes != "auto" || s.Bundle {
		t.Fatalf("volumes: %q bundle %v", s.Volumes, s.Bundle)
	}
	s.Volumes = "1-7/8-16"
	applyPackAs(s, PackVolumes)
	if s.Volumes != "1-7/8-16" {
		t.Errorf("re-applying volumes replaced them with %q", s.Volumes)
	}
	applyPackAs(s, PackBundle)
	if s.Volumes != "" || !s.Bundle {
		t.Errorf("bundle: %q bundle %v", s.Volumes, s.Bundle)
	}
	applyPackAs(s, PackChapters)
	if s.Volumes != "" || s.Bundle {
		t.Errorf("chapters: %q bundle %v", s.Volumes, s.Bundle)
	}
}

func TestApplyPackAsParts(t *testing.T) {
	s := defaultSettings()
	applyPackAs(s, PackParts)
	if s.Volumes != core.VolumesParts || s.Bundle || packAsOf(*s) != PackParts {
		t.Fatalf("parts: %q bundle %v", s.Volumes, s.Bundle)
	}
	// volumes after parts starts from the site's volumes, not "parts"
	applyPackAs(s, PackVolumes)
	if s.Volumes != "auto" {
		t.Errorf("volumes after parts: %q", s.Volumes)
	}
	applyPackAs(s, PackParts)
	applyPackAs(s, PackChapters)
	if s.Volumes != "" || s.Bundle {
		t.Errorf("chapters after parts: %q bundle %v", s.Volumes, s.Bundle)
	}
}

// an iPhone or iPad starts with EPUB, which Apple Books reads; the other platforms keep CBZ
func TestDefaultFormatFollowsThePlatform(t *testing.T) {
	cases := map[string]string{"ios": packer.FormatEPUB, "android": packer.FormatCBZ, "linux": packer.FormatCBZ}
	for goos, want := range cases {
		forceHost(t, goos)
		if got := defaultSettings().Format; got != want {
			t.Errorf("%s: default format = %q, want %q", goos, got, want)
		}
	}
}

// a format the user saved wins over the platform's default
func TestLoadOptionsSavedFormatWinsOnIOS(t *testing.T) {
	forceHost(t, "ios")
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":"cbz"}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if s.Format != packer.FormatCBZ {
		t.Errorf("format = %q, want the saved cbz", s.Format)
	}
}

// an unknown saved format falls back to the platform's default
func TestLoadOptionsUnknownFormatFallsBackToThePlatformDefault(t *testing.T) {
	forceHost(t, "ios")
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":"mobi"}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if s.Format != packer.FormatEPUB {
		t.Errorf("format = %q, want epub", s.Format)
	}
}

func TestRemovedBooksSettingIsDroppedOnTheNextSave(t *testing.T) {
	a, _, prefs := newTestApp(t, 1)
	if err := os.WriteFile(prefs, []byte(`{"removeAfterBooks": false, "uiLanguage": "ca"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(prefs); got.UILanguage != "ca" {
		t.Errorf("prefs %+v, want uiLanguage ca", got)
	}
	a.save()
	data, err := os.ReadFile(prefs)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "removeAfterBooks") {
		t.Errorf("gui.json still holds the removed key: %s", data)
	}
}

func TestDisableUpdateCheckWithoutAFileWritesTheDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "gui.json")
	if err := disableUpdateCheck(path); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); got != (PrefsDTO{CheckUpdates: false, SimpleStart: true}) {
		t.Errorf("prefs = %+v, want the defaults with the check off", got)
	}
	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if got := optionsOf(*s); got != optionsOf(*defaultSettings()) {
		t.Errorf("options = %+v, want the defaults", got)
	}
}

func TestDisableUpdateCheckKeepsTheOtherOptionsAndPrefs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	want := optionsOf(*defaultSettings())
	want.OutputDir, want.Format, want.Language, want.PackAs = "/books", "epub", "es", PackVolumes
	if err := saveOptions(path, want, PrefsDTO{UILanguage: "ca", CheckUpdates: true, StartOnLibrary: true}); err != nil {
		t.Fatal(err)
	}

	if err := disableUpdateCheck(path); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); got != (PrefsDTO{UILanguage: "ca", CheckUpdates: false, StartOnLibrary: true}) {
		t.Errorf("prefs = %+v, want the saved ones with the check off", got)
	}
	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if got := optionsOf(*s); got != want {
		t.Errorf("options = %+v, want %+v", got, want)
	}
}

func TestDisableUpdateCheckLeavesAFileThatDoesNotParse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	broken := []byte(`{"format":`)
	if err := os.WriteFile(path, broken, 0600); err != nil {
		t.Fatal(err)
	}
	if err := disableUpdateCheck(path); err == nil {
		t.Fatal("a corrupt file was accepted")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(broken) {
		t.Errorf("corrupt file was rewritten as %q", got)
	}
}
