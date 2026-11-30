// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/spf13/pflag"
)

// mustParse parses data as a series.yaml named series.yaml
func mustParse(t *testing.T, data string) *File {
	t.Helper()
	f, err := Parse([]byte(data), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}

	return f
}

// typed returns the settings of the flags args type on the command line
func typed(t *testing.T, args ...string) []Setting {
	t.Helper()
	var s grabber.Settings
	fs := flagSet(&s)
	if err := fs.Parse(args); err != nil {
		t.Fatal(err)
	}

	return FromFlags(fs)
}

func TestResolvePrecedence(t *testing.T) {
	f := mustParse(t, "defaults:\n  format: epub\n  language: es\n  jpeg-quality: 80\n")
	cli := typed(t, "--language", "en", "--jpeg-quality", "70", "--retry", "2")
	entry := mustParse(t, "series:\n  - url: https://a.example\n    jpeg-quality: 60\n").Series[0]

	s, err := Resolve(entry, f.Defaults, cli)
	if err != nil {
		t.Fatal(err)
	}
	if s.Format != "epub" || s.Language != "en" || s.JPEGQuality != 60 || s.Retry != 2 {
		t.Errorf("format %q, language %q, quality %d, retry %d; want epub, en, 60, 2", s.Format, s.Language, s.JPEGQuality, s.Retry)
	}
	if !s.SeriesFolder || !s.SkipExisting {
		t.Errorf("series folder %t, skip existing %t; want both on", s.SeriesFolder, s.SkipExisting)
	}
}

func TestResolveUntypedFlagsKeepFileDefaults(t *testing.T) {
	f := mustParse(t, "defaults:\n  format: epub\n")
	cli := typed(t)
	if len(cli) != 0 {
		t.Fatalf("FromFlags with nothing typed = %+v, want none", cli)
	}
	entry := Entry{URL: "https://a.example", Index: 1}

	s, err := Resolve(entry, f.Defaults, cli)
	if err != nil {
		t.Fatal(err)
	}
	if s.Format != "epub" {
		t.Errorf("format = %q, want epub from the file", s.Format)
	}
}

func TestResolveSeriesFolderOnByDefault(t *testing.T) {
	s, err := Resolve(Entry{URL: "https://a.example", Index: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !s.SeriesFolder {
		t.Error("series folder off, want on by default")
	}
}

func TestResolveSeriesFolderOff(t *testing.T) {
	f := mustParse(t, "defaults:\n  series-folder: false\n")
	s, err := Resolve(Entry{URL: "https://a.example", Index: 1}, f.Defaults)
	if err != nil {
		t.Fatal(err)
	}
	if s.SeriesFolder {
		t.Error("series folder on, want off from the file")
	}
}

func TestResolveForcesSkipExistingAndAll(t *testing.T) {
	s, err := Resolve(Entry{URL: "https://a.example", Index: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !s.SkipExisting || s.Range != allChapters {
		t.Errorf("skip existing %t, range %q; want true and %q", s.SkipExisting, s.Range, allChapters)
	}
}

func TestResolveRejectsBundle(t *testing.T) {
	f := mustParse(t, "series:\n  - url: https://a.example\n    bundle: true\n")
	_, err := Resolve(f.Series[0], nil)
	want := `series.yaml:3: "bundle" can't be used in a library: a bundle's file name holds its chapter range, so each new chapter would download the whole series again into a new file`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestResolveRejectsSkipExisting(t *testing.T) {
	f := mustParse(t, "defaults:\n  skip-existing: false\n")
	_, err := Resolve(Entry{URL: "https://a.example", Index: 1}, f.Defaults)
	if err == nil || !strings.Contains(err.Error(), `"skip-existing" can't be used in a library`) {
		t.Fatalf("error = %v, want a rejection", err)
	}
}

func TestResolveRejectsRangeKey(t *testing.T) {
	for _, key := range []string{"range", "ranges", "chapters"} {
		f := mustParse(t, "series:\n  - url: https://a.example\n    "+key+": 1-10\n")
		_, err := Resolve(f.Series[0])
		if err == nil || !strings.Contains(err.Error(), `"`+key+`" can't be used in a library: a library run always downloads every chapter`) {
			t.Errorf("%s: error = %v, want a rejection", key, err)
		}
	}
}

func TestResolveRejectsBrowserVisiblePerEntry(t *testing.T) {
	f := mustParse(t, "series:\n  - url: https://a.example\n    browser-visible: true\n")
	_, err := Resolve(f.Series[0])
	if err == nil || !strings.Contains(err.Error(), `"browser-visible" can't be used in a library`) {
		t.Fatalf("entry error = %v, want a rejection", err)
	}

	d := mustParse(t, "defaults:\n  browser-visible: true\n")
	s, err := Resolve(Entry{URL: "https://a.example", Index: 1}, d.Defaults)
	if err != nil {
		t.Fatalf("defaults: %v", err)
	}
	if !s.BrowserVisible {
		t.Error("browser-visible from defaults not applied")
	}
}

func TestResolveInvalidValueIsSettingError(t *testing.T) {
	f := mustParse(t, "series:\n  - url: https://a.example\n    format: zip\n")
	_, err := Resolve(f.Series[0])
	var ee *EntryError
	var se *core.SettingError
	if !errors.As(err, &ee) || !errors.As(err, &se) {
		t.Fatalf("error = %v, want an EntryError wrapping a SettingError", err)
	}
	if se.Setting != "format" {
		t.Errorf("setting = %q, want format", se.Setting)
	}
	if !strings.HasPrefix(err.Error(), `series.yaml:3: series 1 (https://a.example): invalid format "zip": must be `) {
		t.Errorf("error = %q", err)
	}
}

func TestResolveStopsAtTheFirstBadValue(t *testing.T) {
	f := mustParse(t, "series:\n  - url: https://a.example\n    retry: 999\n    language: en\n")
	s, err := Resolve(f.Series[0])
	if err == nil {
		t.Fatal("retry 999 resolved, want an error")
	}
	var se *core.SettingError
	if !errors.As(err, &se) || se.Setting != "retry" {
		t.Errorf("error = %v, want a retry SettingError", err)
	}
	if s != (grabber.Settings{}) {
		t.Errorf("settings returned with the error: %+v", s)
	}
}

func TestResolveOutputDirRelativeToFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	f, err := Parse([]byte("defaults:\n  output-dir: out\nseries:\n  - url: https://a.example\n    output-dir: ~/comics\n"), filepath.Join(dir, "series.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	s, err := Resolve(Entry{URL: "https://a.example", Index: 1, Settings: f.Series[0].Settings}, f.Defaults)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "comics"); s.OutputDir != want {
		t.Errorf("entry output-dir = %q, want %q", s.OutputDir, want)
	}

	s, err = Resolve(Entry{URL: "https://a.example", Index: 1}, f.Defaults)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "out"); s.OutputDir != want {
		t.Errorf("default output-dir = %q, want %q", s.OutputDir, want)
	}

	s, err = Resolve(Entry{URL: "https://a.example", Index: 1}, f.Defaults, typed(t, "-o", "out"))
	if err != nil {
		t.Fatal(err)
	}
	if s.OutputDir != "out" {
		t.Errorf("typed output-dir = %q, want it as typed", s.OutputDir)
	}
}

func TestKeys(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range Keys() {
		seen[k.Name] = true
	}
	for _, name := range []string{"format", "series-folder", "output-dir", "browser-visible"} {
		if !seen[name] {
			t.Errorf("Keys() lacks %q", name)
		}
	}
	for name := range Rejected {
		if seen[name] {
			t.Errorf("Keys() holds the rejected %q", name)
		}
	}
}

// TestEveryOptionIsALibraryKey proves a flag added to options works in a
// series.yaml with no extra code: its own default resolves, unless it's rejected
func TestEveryOptionIsALibraryKey(t *testing.T) {
	var s grabber.Settings
	flagSet(&s).VisitAll(func(f *pflag.Flag) {
		if _, ok := Rejected[f.Name]; ok {
			return
		}
		_, err := Resolve(Entry{URL: "https://a.example", Index: 1}, []Setting{{Key: f.Name, Value: f.DefValue, File: "series.yaml"}})
		if err != nil {
			t.Errorf("--%s default %q: %v", f.Name, f.DefValue, err)
		}
	})
}
