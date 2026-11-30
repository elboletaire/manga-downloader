// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDefaultsAndSeries(t *testing.T) {
	data := []byte(`defaults:
  format: epub
  language: es
series:
  - url: https://mangadex.org/title/1/one-piece
    language: en
`)
	f, err := Parse(data, "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Defaults) != 2 || f.Defaults[0] != (Setting{Key: "format", Value: "epub", Line: 2, File: "series.yaml"}) {
		t.Fatalf("defaults = %+v", f.Defaults)
	}
	if len(f.Series) != 1 {
		t.Fatalf("series = %+v", f.Series)
	}
	e := f.Series[0]
	if e.Err != nil || e.URL != "https://mangadex.org/title/1/one-piece" || e.Line != 5 || e.Index != 1 {
		t.Errorf("entry = %+v", e)
	}
	if len(e.Settings) != 1 || e.Settings[0].Key != "language" || e.Settings[0].Value != "en" || e.Settings[0].Line != 6 {
		t.Errorf("entry settings = %+v", e.Settings)
	}
}

func TestParseBareURLEntry(t *testing.T) {
	data := []byte(`series:
  - https://mangadex.org/title/2/horimiya
  - url: https://mangadex.org/title/1/one-piece
`)
	f, err := Parse(data, "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Series) != 2 {
		t.Fatalf("series = %+v", f.Series)
	}
	if e := f.Series[0]; e.URL != "https://mangadex.org/title/2/horimiya" || e.Line != 2 || len(e.Settings) != 0 || e.Err != nil {
		t.Errorf("bare entry = %+v", e)
	}
	if f.Series[1].Index != 2 {
		t.Errorf("second entry index = %d, want 2", f.Series[1].Index)
	}
}

func TestParseEmptyFileHasNoSeries(t *testing.T) {
	for _, data := range []string{"", "# nothing yet\n", "series:\n", "~\n"} {
		f, err := Parse([]byte(data), "series.yaml")
		if err != nil {
			t.Fatalf("Parse(%q): %v", data, err)
		}
		if len(f.Series) != 0 {
			t.Errorf("Parse(%q) series = %+v", data, f.Series)
		}
	}
}

func TestParseKeepsRawValues(t *testing.T) {
	data := []byte(`defaults:
  jpeg-quality: 80
  compress: true
  skip-pages: -1
series:
  - url: https://example.com/a
`)
	f, err := Parse(data, "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"jpeg-quality": "80", "compress": "true", "skip-pages": "-1"}
	for _, s := range f.Defaults {
		if want[s.Key] != s.Value {
			t.Errorf("%s = %q, want %q", s.Key, s.Value, want[s.Key])
		}
	}
}

// fileError asserts err is a FileError with the message want
func fileError(t *testing.T, err error, want string) {
	t.Helper()
	var fe *FileError
	if !errors.As(err, &fe) {
		t.Fatalf("error = %v (%T), want a FileError", err, err)
	}
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

func TestParseUnknownTopLevelKey(t *testing.T) {
	data := []byte("defaults:\n  format: cbz\nserie:\n  - https://example.com/a\n")
	_, err := Parse(data, "series.yaml")
	fileError(t, err, `series.yaml:3: unknown key "serie" (the file takes "defaults" and "series")`)
}

func TestParseUnknownSettingNamesLine(t *testing.T) {
	f, err := Parse([]byte("series:\n  - url: https://a.example\n    formt: epub\n"), "series.yaml")
	if err != nil {
		t.Fatalf("a bad entry failed the file: %v", err)
	}
	e := f.Series[0].Err
	if e == nil {
		t.Fatal("entry has no error")
	}
	if want := `series.yaml:3: series 1 (https://a.example): unknown setting "formt"; the settings are the command line's long flag names`; e.Error() != want {
		t.Errorf("Error() = %q, want %q", e.Error(), want)
	}
	if e.Key != "formt" || e.Line != 3 || e.URL != "https://a.example" || e.Index != 1 {
		t.Errorf("entry error = %+v", e)
	}
	if want := `unknown setting "formt"; the settings are the command line's long flag names`; e.Reason() != want {
		t.Errorf("Reason() = %q, want %q", e.Reason(), want)
	}
}

func TestParseRejectsShorthandKey(t *testing.T) {
	_, err := Parse([]byte("defaults:\n  f: epub\n"), "series.yaml")
	fileError(t, err, `series.yaml:2: unknown setting "f"; the settings are the command line's long flag names`)

	f, err := Parse([]byte("series:\n  - url: https://a.example\n    l: en\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if f.Series[0].Err == nil || f.Series[0].Err.Key != "l" {
		t.Errorf("entry = %+v, want an unknown setting l", f.Series[0].Err)
	}
}

func TestParseRejectsListValue(t *testing.T) {
	_, err := Parse([]byte("defaults:\n  volumes: [1, 2]\n"), "series.yaml")
	fileError(t, err, `series.yaml:2: setting "volumes" must be a single value, not a list or a map`)

	f, err := Parse([]byte("series:\n  - url: https://a.example\n    skip-pages:\n      a: 1\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if e := f.Series[0].Err; e == nil || e.Key != "skip-pages" || !strings.Contains(e.Reason(), "must be a single value") {
		t.Errorf("entry error = %+v", e)
	}
}

func TestParseFilenameTemplateFlowMapHint(t *testing.T) {
	f, err := Parse([]byte("series:\n  - url: https://a.example\n    filename-template: {{.Series}}\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if e := f.Series[0].Err; e == nil || !strings.Contains(e.Reason(), "quote the template") {
		t.Errorf("entry error = %+v, want the quoting hint", e)
	}
}

func TestParseAliasInEntry(t *testing.T) {
	data := "defaults:\n  language: en\nseries:\n  - url: https://a.example\n    format: &f epub\n    jpeg-quality: *f\n"
	f, err := Parse([]byte(data), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if e := f.Series[0].Err; e == nil || e.Key != "format" || !strings.Contains(e.Reason(), "aliases and anchors aren't supported") {
		t.Errorf("entry error = %+v", e)
	}

	f, err = Parse([]byte("series:\n  - url: https://b.example\n    <<: {format: cbz}\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if e := f.Series[0].Err; e == nil || e.Reason() != "merge keys aren't supported" {
		t.Errorf("merge entry error = %+v", e)
	}
}

func TestParseEntryWithoutURL(t *testing.T) {
	f, err := Parse([]byte("series:\n  - language: en\n  - url: ~\n  - ~\n  - url: '   '\n"), "series.yaml")
	if err != nil {
		t.Fatalf("a URL-less entry failed the file: %v", err)
	}
	if len(f.Series) != 4 {
		t.Fatalf("series = %d, want all 4 kept", len(f.Series))
	}
	for i, e := range f.Series {
		if e.Err == nil || e.Err.Reason() != "has no url" {
			t.Errorf("entry %d error = %+v, want has no url", i+1, e.Err)
		}
	}
	if want := "series.yaml:2: series 1: has no url"; f.Series[0].Err.Error() != want {
		t.Errorf("Error() = %q, want %q", f.Series[0].Err.Error(), want)
	}
}

func TestParseTrimsURL(t *testing.T) {
	f, err := Parse([]byte("series:\n  - ' https://a.example '\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if f.Series[0].URL != "https://a.example" {
		t.Errorf("URL = %q, want it trimmed", f.Series[0].URL)
	}
}

func TestParseNullValues(t *testing.T) {
	_, err := Parse([]byte("defaults:\n  language:\n"), "series.yaml")
	fileError(t, err, `series.yaml:2: setting "language" has no value`)

	f, err := Parse([]byte("series:\n  - url: https://a.example\n    format: ~\n    output-dir: \"\"\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if e := f.Series[0].Err; e == nil || e.Key != "format" || e.Reason() != `setting "format" has no value` {
		t.Errorf("entry error = %+v", e)
	}

	f, err = Parse([]byte("series:\n  - url: https://a.example\n    output-dir: \"\"\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if e := f.Series[0].Err; e == nil || e.Reason() != `setting "output-dir" has no value` {
		t.Errorf("empty output-dir error = %+v", e)
	}
}

func TestParseDuplicateKey(t *testing.T) {
	f, err := Parse([]byte("series:\n  - url: https://a.example\n    language: en\n    language: es\n"), "series.yaml")
	if err != nil {
		t.Fatalf("a duplicate in an entry failed the file: %v", err)
	}
	if e := f.Series[0].Err; e == nil || e.Line != 4 || e.Key != "language" || e.Reason() != `duplicate key "language"` {
		t.Errorf("entry error = %+v", e)
	}

	_, err = Parse([]byte("defaults:\n  format: cbz\n  format: epub\n"), "series.yaml")
	fileError(t, err, `series.yaml:3: duplicate key "format"`)

	_, err = Parse([]byte("series: []\nseries: []\n"), "series.yaml")
	fileError(t, err, `series.yaml:2: duplicate key "series"`)
}

func TestParseOneBadEntryAmongGood(t *testing.T) {
	data := "series:\n  - url: https://a.example\n    formt: epub\n  - https://b.example\n"
	f, err := Parse([]byte(data), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Series) != 2 {
		t.Fatalf("series = %d, want 2", len(f.Series))
	}
	if f.Series[1].Err != nil || f.Series[1].URL != "https://b.example" {
		t.Errorf("good entry = %+v", f.Series[1])
	}
	bad := f.Series[0].Err
	if bad == nil || bad.Index != 1 || bad.Line != 3 || bad.URL != "https://a.example" || bad.Key != "formt" {
		t.Errorf("bad entry error = %+v", bad)
	}
}

func TestParseSecondDocument(t *testing.T) {
	_, err := Parse([]byte("series: []\n---\nseries: []\n"), "series.yaml")
	// the line is the separator's: the second document starts there
	fileError(t, err, "series.yaml:2: the file holds one YAML document, this is a second")
}

func TestParseMalformedYAML(t *testing.T) {
	_, err := Parse([]byte("series:\n  - url: [unclosed\n"), "series.yaml")
	var fe *FileError
	if !errors.As(err, &fe) || fe.Line == 0 || !strings.HasPrefix(err.Error(), "series.yaml:") {
		t.Fatalf("error = %v, want a \"series.yaml:N: ...\" file error", err)
	}
}

func TestParseNotAMap(t *testing.T) {
	_, err := Parse([]byte("- https://a.example\n"), "series.yaml")
	fileError(t, err, `series.yaml:1: the file must be a map with the keys "defaults" and "series"`)
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "series.yaml"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("error = %v, want fs.ErrNotExist", err)
	}
}

func TestParseTrailingDocumentSeparator(t *testing.T) {
	for _, data := range []string{"series: [a]\n---\n", "series: [a]\n---\n# end\n", "series: [a]\n...\n---\n"} {
		f, err := Parse([]byte(data), "series.yaml")
		if err != nil || len(f.Series) != 1 {
			t.Errorf("Parse(%q) = %+v, %v; want one entry", data, f, err)
		}
	}
}

func TestParseNullBareItemHasNoURL(t *testing.T) {
	f, err := Parse([]byte("series:\n  - ~\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if e := f.Series[0].Err; e == nil || e.Error() != "series.yaml:2: series 1: has no url" {
		t.Errorf("entry error = %v", e)
	}
}

func TestParseAliasesAndAnchorsAreRefusedEverywhere(t *testing.T) {
	const reason = "aliases and anchors aren't supported"
	for name, data := range map[string]string{
		"alias item":      "series:\n  - &e https://a.example\n  - *e\n",
		"anchored item":   "series:\n  - &e https://a.example\n",
		"anchored map":    "series:\n  - &e {url: https://a.example}\n",
		"alias url":       "series:\n  - url: &u https://a.example\n    format: cbz\n  - url: *u\n",
		"anchored url":    "series:\n  - url: &u https://a.example\n",
		"anchored key":    "series:\n  - url: https://a.example\n    &k format: cbz\n",
		"anchored format": "series:\n  - url: https://a.example\n    format: &f cbz\n",
	} {
		f, err := Parse([]byte(data), "series.yaml")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		bad := 0
		for _, e := range f.Series {
			if e.Err != nil {
				bad++
				if e.Err.Reason() != reason {
					t.Errorf("%s: reason = %q", name, e.Err.Reason())
				}
			}
		}
		if bad == 0 {
			t.Errorf("%s: no entry refused", name)
		}
	}

	_, err := Parse([]byte("defaults: &d\n  format: cbz\n"), "series.yaml")
	fileError(t, err, "series.yaml:1: "+reason)
}

// an unnamed buffer still reads as a file, so its settings aren't taken as typed
func TestParseUnnamedBufferIsAFile(t *testing.T) {
	f, err := Parse([]byte("defaults:\n  format: zip\nseries:\n  - https://a.example\n"), "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Resolve(nil)
	var fe *FileError
	if !errors.As(err, &fe) || fe.Line != 2 || strings.HasPrefix(fe.Err.Error(), "--") {
		t.Errorf("got %v, want a file error at line 2 that names no flag", err)
	}
}

func TestParseChaptersIntegerReadsAsString(t *testing.T) {
	f, err := Parse([]byte("series:\n  - url: https://a.example\n    chapters: 1000\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if s := f.Series[0].Settings; len(s) != 1 || s[0].Key != "chapters" || s[0].Value != "1000" {
		t.Errorf("settings = %+v, want chapters 1000 as a string", s)
	}
}
