// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
)

const sample = `# my series
defaults:
  output-dir: J:\Manga
  format: cbz
  language: en

series:
  # the big one
  - url: https://mangadex.org/title/one-piece
    language: ca   # Catalan release
  - url: https://zenko.online/titles/1225
    format: epub

  # a series with no options
  - url: https://example.com/manga/plain
`

func TestParse(t *testing.T) {
	f, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Defaults["output-dir"].Text; got != `J:\Manga` {
		t.Errorf("defaults output-dir = %q", got)
	}
	if len(f.Series) != 3 {
		t.Fatalf("%d entries, want 3", len(f.Series))
	}
	op := f.Series[0]
	if op.URL != "https://mangadex.org/title/one-piece" || op.Line != 9 || op.Options["language"].Text != "ca" {
		t.Errorf("first entry = %+v", op)
	}
	if _, ok := op.Options["url"]; ok {
		t.Error("the url is kept among the options")
	}
	if got := f.Series[1].Options["format"].Text; got != "epub" {
		t.Errorf("second entry's format = %q, want epub", got)
	}
	if len(f.Series[2].Options) != 0 {
		t.Errorf("third entry = %+v, want no options", f.Series[2])
	}

	for _, empty := range []string{"", "# nothing yet\n", "defaults:\nseries:\n"} {
		f, err := Parse([]byte(empty))
		if err != nil || len(f.Series) != 0 {
			t.Errorf("Parse(%q) = %+v, %v; want an empty library", empty, f, err)
		}
	}
}

// a file that doesn't parse, or isn't a defaults block and a series list,
// fails with its line
func TestParseErrors(t *testing.T) {
	tests := []struct {
		name, file, want string
	}{
		{"broken yaml", "series:\n  - url: a\n    format: [cbz\n", "line"},
		{"unknown top key", "defaults: {}\nsereis: []\n", `line 2: unknown key "sereis"`},
		{"series not a list", "series:\n  url: a\n", "series must be a list"},
		{"not a mapping", "- url: a\n", "the file must hold a defaults block and a series list"},
		{"a second document", "series:\n  - url: a\n---\nseries:\n  - url: b\n", "line 3: the file holds one document"},
		{"a backslash in double quotes", "defaults:\n  output-dir: \"J:\\Manga\"\n", "in double quotes a backslash starts an escape"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.file))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Parse = %v, want an error with %q", err, tt.want)
			}
		})
	}
}

// a problem of one entry (an unknown key, a value of the wrong kind) fails
// that entry only: the file reads, and the other entries work
func TestParseEntryErrors(t *testing.T) {
	tests := []struct {
		name, entry, want string
	}{
		{"unknown option", "  - url: a\n    fromat: cbz\n", `line 3: unknown key "fromat"`},
		{"no url", "  - format: cbz\n", "line 2: an entry has no url"},
		{"empty url", "  - url: \"\"\n", "an entry has no url"},
		{"a list value", "  - url: a\n    language: [en, es]\n", "line 3: language must be a single value"},
		{"not a bool", "  - url: a\n    bundle: maybe\n", "line 3: bundle: must be true or false"},
		{"entry not a mapping", "  - https://a\n", "each entry of series must be a url"},
		{"twice", "  - url: a\n    format: cbz\n    format: pdf\n", "line 4: format is given twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := Parse([]byte("series:\n" + tt.entry + "  - url: https://good\n    format: pdf\n"))
			if err != nil {
				t.Fatalf("Parse = %v, want the file to read", err)
			}
			if len(f.Series) != 2 {
				t.Fatalf("%d entries, want 2", len(f.Series))
			}
			bad, good := f.Series[0], f.Series[1]
			if bad.Err == nil || !strings.Contains(bad.Err.Error(), tt.want) {
				t.Errorf("bad entry's Err = %v, want %q", bad.Err, tt.want)
			}
			if _, err := f.Settings(grabber.Settings{}, nil, bad); err == nil {
				t.Error("the bad entry's settings worked")
			}
			s, err := f.Settings(grabber.Settings{}, nil, good)
			if good.Err != nil || err != nil || s.Format != "pdf" {
				t.Errorf("good entry = %+v, %v; settings %+v", good, err, s)
			}
		})
	}
}

// a bad defaults block fails every entry, and the entries still read
func TestParseDefaultsError(t *testing.T) {
	f, err := Parse([]byte("defaults:\n  output: x\n  format: pdf\nseries:\n  - url: a\n"))
	if err != nil || f.DefaultsErr == nil || !strings.Contains(f.DefaultsErr.Error(), `line 2: unknown key "output"`) || len(f.Series) != 1 {
		t.Fatalf("Parse = %+v, %v", f, err)
	}
	if _, err := f.Settings(grabber.Settings{}, nil, f.Series[0]); err == nil || !strings.Contains(err.Error(), "defaults: line 2") {
		t.Errorf("settings = %v, want the defaults' error", err)
	}
	if f.Defaults["format"].Text != "pdf" {
		t.Errorf("the good default was dropped: %+v", f.Defaults)
	}
}

// one url can be listed once per language; the same url and language twice
// is the same series, and the second entry is refused
func TestParseSameSeriesTwice(t *testing.T) {
	f, err := Parse([]byte("series:\n  - url: a\n    language: en\n  - url: a\n    language: es\n  - url: a\n    language: en\n"))
	if err != nil || len(f.Series) != 3 {
		t.Fatalf("Parse = %+v, %v", f, err)
	}
	if f.Series[0].Err != nil || f.Series[1].Err != nil {
		t.Errorf("one url in two languages: %v, %v", f.Series[0].Err, f.Series[1].Err)
	}
	if err := f.Series[2].Err; err == nil || !strings.Contains(err.Error(), "the same series as line 2") {
		t.Errorf("the same url and language again: %v", err)
	}
	if f.Series[0].Key() == f.Series[1].Key() {
		t.Error("two languages of one url share a key")
	}
}

// Read names the file in its errors
func TestReadNamesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte("series:\n  - url: a\n    format: [cbz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "line") {
		t.Errorf("Read = %v, want the path and the line", err)
	}
	if _, err := Read(filepath.Join(t.TempDir(), "missing.yaml")); !os.IsNotExist(err) {
		t.Errorf("Read of a missing file = %v, want not-exist", err)
	}
}

// an entry's keys win over the command line, which wins over the defaults;
// a library run saves into series folders and skips existing files unless
// a layer says otherwise
func TestSettingsPrecedence(t *testing.T) {
	f, err := Parse([]byte(`defaults:
  output-dir: /lib
  format: pdf
  language: en
  jpeg-quality: 70
series:
  - url: https://a
    language: ca
  - url: https://b
    series-folder: false
    skip-existing: false
`))
	if err != nil {
		t.Fatal(err)
	}
	base := grabber.Settings{OutputDir: "./", Format: "cbz", JPEGQuality: 90}
	cli := func(s *grabber.Settings) { s.Format = "epub" }

	a, err := f.Settings(base, cli, f.Series[0])
	if err != nil {
		t.Fatal(err)
	}
	if a.OutputDir != "/lib" || a.Format != "epub" || a.Language != "ca" || a.JPEGQuality != 70 || !a.SeriesFolder || !a.SkipExisting {
		t.Errorf("first entry's settings = %+v", a)
	}

	b, err := f.Settings(base, cli, f.Series[1])
	if err != nil {
		t.Fatal(err)
	}
	if b.Language != "en" || b.SeriesFolder || b.SkipExisting {
		t.Errorf("second entry's settings = %+v, want the default language and both switches off", b)
	}
	if base.SeriesFolder || base.Format != "cbz" {
		t.Errorf("base changed: %+v", base)
	}

	// with no output-dir in defaults the base's, the command line's -o, is used
	plain, _ := Parse([]byte("series:\n  - url: https://a\n"))
	s, err := plain.Settings(base, nil, plain.Series[0])
	if err != nil || s.OutputDir != "./" {
		t.Errorf("settings without defaults = %+v, %v; want the base output dir", s, err)
	}
}

// every key sets its own setting
func TestEveryKeySetsItsSetting(t *testing.T) {
	values := map[string]string{
		"bundle": "true", "compress": "true", "skip-existing": "true", "series-folder": "true", "browser-visible": "true",
		"jpeg-quality": "42", "retry": "2", "concurrency": "3", "concurrency-pages": "4",
	}
	for _, k := range Keys() {
		v, ok := values[k]
		if !ok {
			v = "value-of-" + k
		}
		s := grabber.Settings{}
		if err := (Options{k: {Text: v, Line: 1}}).Apply(&s); err != nil {
			t.Errorf("%s: %v", k, err)
			continue
		}
		if s == (grabber.Settings{}) {
			t.Errorf("%s: %q set nothing", k, v)
		}
	}
}
