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
	if e.URL != "https://mangadex.org/title/1/one-piece" || e.Line != 5 || e.Index != 1 {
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
	if e := f.Series[0]; e.URL != "https://mangadex.org/title/2/horimiya" || e.Line != 2 || len(e.Settings) != 0 {
		t.Errorf("bare entry = %+v", e)
	}
	if f.Series[1].Index != 2 {
		t.Errorf("second entry index = %d, want 2", f.Series[1].Index)
	}
}

func TestParseEmptyFileHasNoSeries(t *testing.T) {
	for _, data := range []string{"", "# nothing yet\n", "series:\n"} {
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

func TestParseUnknownTopLevelKey(t *testing.T) {
	data := []byte("defaults:\n  format: cbz\nserie:\n  - https://example.com/a\n")
	_, err := Parse(data, "series.yaml")
	want := `series.yaml:3: unknown key "serie" (the file takes "defaults" and "series")`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestParseUnknownSettingNamesLine(t *testing.T) {
	data := []byte("series:\n  - url: https://a.example\n    formt: epub\n")
	_, err := Parse(data, "series.yaml")
	want := `series.yaml:3: unknown setting "formt" in series 1 (https://a.example); the keys are the long flag names, see manga-downloader library --help`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestParseRejectsShorthandKey(t *testing.T) {
	for _, data := range []string{
		"defaults:\n  f: epub\n",
		"series:\n  - url: https://a.example\n    l: en\n",
	} {
		_, err := Parse([]byte(data), "series.yaml")
		if err == nil || !strings.Contains(err.Error(), "unknown setting") {
			t.Errorf("Parse(%q) error = %v, want an unknown setting", data, err)
		}
	}
}

func TestParseRejectsListValue(t *testing.T) {
	for _, data := range []string{
		"defaults:\n  volumes: [1, 2]\n",
		"series:\n  - url: https://a.example\n    skip-pages:\n      a: 1\n",
	} {
		_, err := Parse([]byte(data), "series.yaml")
		if err == nil || !strings.Contains(err.Error(), "must be a single value") {
			t.Errorf("Parse(%q) error = %v, want a single value error", data, err)
		}
	}
}

func TestParseEntryWithoutURL(t *testing.T) {
	data := []byte("series:\n  - language: en\n")
	_, err := Parse(data, "series.yaml")
	want := "series.yaml:2: series 1 has no url"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestParseDuplicateKey(t *testing.T) {
	data := []byte("series:\n  - url: https://a.example\n    language: en\n    language: es\n")
	_, err := Parse(data, "series.yaml")
	want := `series.yaml:4: duplicate key "language" in series 1`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestParseMalformedYAML(t *testing.T) {
	_, err := Parse([]byte("series:\n  - url: [unclosed\n"), "series.yaml")
	if err == nil || !strings.HasPrefix(err.Error(), "series.yaml: line ") {
		t.Fatalf("error = %v, want a \"series.yaml: line N: ...\" error", err)
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "series.yaml"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("error = %v, want fs.ErrNotExist", err)
	}
}
