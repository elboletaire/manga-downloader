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
	path := filepath.Join(t.TempDir(), "gui.json")
	want := PrefsDTO{UILanguage: "ca", CheckUpdates: false, SimpleStart: false}
	if err := saveOptions(path, OptionsDTO{Format: "raw"}, want); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); got != want {
		t.Errorf("loaded prefs %+v, want %+v", got, want)
	}
}

func TestLoadPrefsCheckUpdatesDefaultsToTrue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":"cbz"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); !got.CheckUpdates {
		t.Error("a missing checkUpdates loaded as off")
	}
	if err := os.WriteFile(path, []byte(`{"checkUpdates":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); got.CheckUpdates {
		t.Error("an explicit false checkUpdates loaded as on")
	}
}

// a gui.json from before the simple view opens on it; an explicit false stays off
func TestLoadPrefsSimpleStartDefaultsToTrue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":"cbz","checkUpdates":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); !got.SimpleStart {
		t.Error("a missing simpleStart loaded as off")
	}
	if err := os.WriteFile(path, []byte(`{"simpleStart":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); got.SimpleStart {
		t.Error("an explicit false simpleStart loaded as on")
	}
}

// a gui.json from before the Library start view opens on Series; a missing key is off
func TestLoadPrefsStartOnLibraryDefaultsToOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":"cbz"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); got.StartOnLibrary {
		t.Error("a missing startOnLibrary loaded as on")
	}
}

func TestPrefsStartOnLibraryRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	want := PrefsDTO{CheckUpdates: true, StartOnLibrary: true}
	if err := saveOptions(path, OptionsDTO{Format: "raw"}, want); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(path); got != want {
		t.Errorf("loaded prefs %+v, want %+v", got, want)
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
	if got := loadPrefs(path); got != defaultPrefs() {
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

// every convert-images value the window can save must come back unchanged,
// so a preference written by one run loads in the next
func TestConvertImagesValuesSurviveSaving(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	for _, value := range []string{"avif", "avif,webp", "webp", "none"} {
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

// a convert-images value the parser rejects must not reach the settings: it
// falls back to the default with a warning, instead of failing at Start
func TestLoadOptionsRejectsConvertImagesFallsBackToDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"convertImages":"jpeg","format":"raw"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	notice.SetHandler(func(level notice.Level, msg string) {
		if level == notice.LevelWarn {
			warnings = append(warnings, msg)
		}
	})
	defer notice.SetHandler(nil)

	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatalf("an invalid convert-images is not a load error: %v", err)
	}
	if s.ConvertImages != grabber.ConvertImagesDefault {
		t.Errorf("convert-images %q, want the default %q", s.ConvertImages, grabber.ConvertImagesDefault)
	}
	if s.Format != "raw" {
		t.Errorf("the other keys were not loaded: format %q", s.Format)
	}
	if len(warnings) != 1 {
		t.Errorf("got %d warnings, want 1: %q", len(warnings), warnings)
	}
	if _, err := grabber.ParseConvertFormats(s.ConvertImages); err != nil {
		t.Errorf("the fallback is rejected by the parser: %v", err)
	}
}

// a jpeg-quality outside 1-100 (a saved 0, say) falls back to the default
// with a warning, instead of failing at Start
func TestLoadOptionsRejectsJPEGQualityFallsBackToDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"jpegQuality":0,"format":"raw"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	notice.SetHandler(func(level notice.Level, msg string) {
		if level == notice.LevelWarn {
			warnings = append(warnings, msg)
		}
	})
	defer notice.SetHandler(nil)

	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatalf("an invalid jpeg-quality is not a load error: %v", err)
	}
	if s.JPEGQuality != grabber.JPEGQualityDefault {
		t.Errorf("jpeg-quality %d, want the default %d", s.JPEGQuality, grabber.JPEGQualityDefault)
	}
	if len(warnings) != 1 {
		t.Errorf("got %d warnings, want 1: %q", len(warnings), warnings)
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
			var warnings []string
			notice.SetHandler(func(level notice.Level, msg string) {
				if level == notice.LevelWarn {
					warnings = append(warnings, msg)
				}
			})
			defer notice.SetHandler(nil)

			s := defaultSettings()
			if err := loadOptions(path, s); err != nil {
				t.Fatal(err)
			}
			if s.MaxConcurrency.Chapters != tt.chapters || s.MaxConcurrency.Pages != tt.pages || s.Retry != tt.retry {
				t.Errorf("got concurrency %d, pages %d, retry %d; want %d, %d, %d",
					s.MaxConcurrency.Chapters, s.MaxConcurrency.Pages, s.Retry, tt.chapters, tt.pages, tt.retry)
			}
			if len(warnings) != tt.warnings {
				t.Errorf("got %d warnings, want %d: %q", len(warnings), tt.warnings, warnings)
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

func TestLoadOptionsOldFileKeepsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":"raw"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	notice.SetHandler(func(level notice.Level, msg string) {
		if level == notice.LevelWarn {
			warnings = append(warnings, msg)
		}
	})
	defer notice.SetHandler(nil)

	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if s.JPEGQuality != 90 {
		t.Errorf("jpeg-quality %d, want the default 90", s.JPEGQuality)
	}
	if s.Compress {
		t.Error("a missing compress loaded as on, want off")
	}
	if len(warnings) != 0 {
		t.Errorf("got warnings %q, want none", warnings)
	}
}

func TestLoadOptionsMissingSkipExistingIsOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":"cbz"}`), 0600); err != nil {
		t.Fatal(err)
	}

	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if s.SkipExisting {
		t.Error("a missing skipExisting loaded as on, want off")
	}
}

func TestLoadOptionsRejectsReadingDirectionFallsBackToDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"readingDirection":"ttb","format":"epub"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	notice.SetHandler(func(level notice.Level, msg string) {
		if level == notice.LevelWarn {
			warnings = append(warnings, msg)
		}
	})
	defer notice.SetHandler(nil)

	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatalf("an invalid reading-direction is not a load error: %v", err)
	}
	if s.ReadingDirection != "rtl" {
		t.Errorf("reading-direction %q, want the default rtl", s.ReadingDirection)
	}
	if s.Format != "epub" {
		t.Errorf("the other keys were not loaded: format %q", s.Format)
	}
	if len(warnings) != 1 {
		t.Errorf("got %d warnings, want 1: %q", len(warnings), warnings)
	}
}

func TestLoadOptionsRejectsUnknownFormatFallsBackToCBZ(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":"mobi","readingDirection":"ltr"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	notice.SetHandler(func(level notice.Level, msg string) {
		if level == notice.LevelWarn {
			warnings = append(warnings, msg)
		}
	})
	defer notice.SetHandler(nil)

	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatalf("an unknown format is not a load error: %v", err)
	}
	if s.Format != "cbz" {
		t.Errorf("format %q, want the default cbz", s.Format)
	}
	if s.ReadingDirection != "ltr" {
		t.Errorf("the other keys were not loaded: reading-direction %q", s.ReadingDirection)
	}
	if len(warnings) != 1 {
		t.Errorf("got %d warnings, want 1: %q", len(warnings), warnings)
	}
}

func TestLoadOptionsAcceptsPDFFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":" PDF ","readingDirection":"ltr"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	notice.SetHandler(func(level notice.Level, msg string) {
		if level == notice.LevelWarn {
			warnings = append(warnings, msg)
		}
	})
	defer notice.SetHandler(nil)

	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatalf("loadOptions(pdf): %v", err)
	}
	if s.Format != "pdf" {
		t.Errorf("format %q, want pdf", s.Format)
	}
	if len(warnings) != 0 {
		t.Errorf("got %d warnings, want 0: %q", len(warnings), warnings)
	}
}

func TestLoadOptionsKeepsCBR(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"format":" CBR "}`), 0600); err != nil {
		t.Fatal(err)
	}

	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatal(err)
	}
	if s.Format != "cbr" {
		t.Errorf("format %q, want the normalised cbr", s.Format)
	}
}

func TestLoadOptionsReadingDirectionIgnoresCase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gui.json")
	if err := os.WriteFile(path, []byte(`{"readingDirection":" LTR ","format":"epub"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	notice.SetHandler(func(level notice.Level, msg string) {
		if level == notice.LevelWarn {
			warnings = append(warnings, msg)
		}
	})
	defer notice.SetHandler(nil)

	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		t.Fatalf("loadOptions: %v", err)
	}
	if s.ReadingDirection != "ltr" {
		t.Errorf("reading-direction %q, want the normalised ltr", s.ReadingDirection)
	}
	if len(warnings) != 0 {
		t.Errorf("got %d warnings, want none: %q", len(warnings), warnings)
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
