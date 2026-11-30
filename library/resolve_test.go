// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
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

// typed returns the download flags args type on the command line
func typed(t *testing.T, args ...string) []Setting {
	t.Helper()
	var s grabber.Settings
	fs := flagSet(&s)
	if err := fs.Parse(args); err != nil {
		t.Fatal(err)
	}

	return FromFlags(fs)
}

// resolveOne resolves a file with a single entry and returns its outcome
func resolveOne(t *testing.T, f *File, typed []Setting) Resolved {
	t.Helper()
	rs, err := f.Resolve(typed)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 1 {
		t.Fatalf("resolved %d entries, want 1", len(rs))
	}

	return rs[0]
}

func TestResolvePrecedence(t *testing.T) {
	f := mustParse(t, "defaults:\n  format: epub\n  language: es\n  jpeg-quality: 80\nseries:\n  - url: https://a.example\n    jpeg-quality: 60\n")
	r := resolveOne(t, f, typed(t, "--language", "en", "--jpeg-quality", "70", "--retry", "2"))
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	s := r.Settings
	if s.Format != "epub" || s.Language != "en" || s.JPEGQuality != 60 || s.Retry != 2 {
		t.Errorf("format %q, language %q, quality %d, retry %d; want epub, en, 60, 2", s.Format, s.Language, s.JPEGQuality, s.Retry)
	}
	if !s.SeriesFolder || !s.SkipExisting {
		t.Errorf("series folder %t, skip existing %t; want both on", s.SeriesFolder, s.SkipExisting)
	}
}

func TestResolveUntypedFlagsKeepFileDefaults(t *testing.T) {
	cli := typed(t)
	if len(cli) != 0 {
		t.Fatalf("FromFlags with nothing typed = %+v, want none", cli)
	}
	f := mustParse(t, "defaults:\n  format: epub\nseries:\n  - https://a.example\n")
	if r := resolveOne(t, f, cli); r.Err != nil || r.Settings.Format != "epub" {
		t.Errorf("entry = %+v, want format epub from the file", r)
	}
}

func TestResolveSeriesFolderOnByDefault(t *testing.T) {
	r := resolveOne(t, mustParse(t, "series:\n  - https://a.example\n"), nil)
	if r.Err != nil || !r.Settings.SeriesFolder {
		t.Errorf("entry = %+v, want series folder on", r)
	}
}

func TestResolveSeriesFolderOff(t *testing.T) {
	r := resolveOne(t, mustParse(t, "defaults:\n  series-folder: false\nseries:\n  - https://a.example\n"), nil)
	if r.Err != nil || r.Settings.SeriesFolder {
		t.Errorf("entry = %+v, want series folder off from the file", r)
	}
}

func TestResolveForcesSkipExisting(t *testing.T) {
	r := resolveOne(t, mustParse(t, "series:\n  - https://a.example\n"), nil)
	if r.Err != nil || !r.Settings.SkipExisting || r.Settings.Range != "" {
		t.Errorf("skip existing %t, range %q; want true and no range", r.Settings.SkipExisting, r.Settings.Range)
	}
}

func TestResolveRejectsBundle(t *testing.T) {
	f := mustParse(t, "series:\n  - url: https://a.example\n    bundle: true\n")
	r := resolveOne(t, f, nil)
	want := `series.yaml:3: series 1 (https://a.example): "bundle" can't be used in a library: a bundle's file name holds its chapter range, so each new chapter would download the whole series again into a new file`
	if r.Err == nil || r.Err.Error() != want {
		t.Fatalf("error = %v, want %q", r.Err, want)
	}
}

func TestResolveRejectsSkipExistingInDefaults(t *testing.T) {
	_, err := Parse([]byte("defaults:\n  skip-existing: false\n"), "series.yaml")
	fileError(t, err, `series.yaml:2: "skip-existing" can't be used in a library: always on in a library, so false would be silently ignored`)
}

func TestResolveRejectsRangeKey(t *testing.T) {
	for _, key := range []string{"range", "ranges"} {
		f := mustParse(t, "series:\n  - url: https://a.example\n    "+key+": 1-10\n")
		r := resolveOne(t, f, nil)
		if r.Err == nil || r.Err.Key != key || r.Err.Reason() != fmt.Sprintf("%q can't be used in a library: %s", key, everyChapter) {
			t.Errorf("%s: error = %+v, want a rejection", key, r.Err)
		}
	}
	want := `"range" can't be used in a library: a library downloads every chapter; to limit one series, set chapters on it (chapters: "1000-")`
	f := mustParse(t, "series:\n  - url: https://a.example\n    range: 1-10\n")
	if r := resolveOne(t, f, nil); r.Err == nil || r.Err.Reason() != want {
		t.Errorf("range: error = %v, want %q", r.Err, want)
	}
}

func TestResolveChaptersOnAnEntry(t *testing.T) {
	for _, c := range []struct {
		value, want string
	}{
		{`"1000-"`, "[1000-]"},
		{"1000", "[1000]"},
		{"1-10,12", "[1-10 12]"},
	} {
		f := mustParse(t, "series:\n  - url: https://a.example\n    chapters: "+c.value+"\n")
		r := resolveOne(t, f, nil)
		if r.Err != nil {
			t.Fatalf("chapters %s: %v", c.value, r.Err)
		}
		if got := fmt.Sprint(r.Chapters); got != c.want {
			t.Errorf("chapters %s = %s, want %s", c.value, got, c.want)
		}
	}

	r := resolveOne(t, mustParse(t, "series:\n  - https://a.example\n"), nil)
	if r.Err != nil || r.Chapters != nil {
		t.Errorf("no chapters key: %v, %v; want every chapter (nil)", r.Chapters, r.Err)
	}
}

func TestResolveChaptersRefusedOutsideAnEntry(t *testing.T) {
	const reason = `"chapters" can't be used in a library: chapter numbers belong to one series, so set it on the series`
	_, err := Parse([]byte("defaults:\n  chapters: 1-10\n"), "series.yaml")
	fileError(t, err, `series.yaml:2: `+reason)

	f := mustParse(t, "series:\n  - https://a.example\n")
	_, err = f.Resolve([]Setting{{Key: "chapters", Value: "1-10"}})
	if err == nil || err.Error() != "--chapters can't be used in a library: chapter numbers belong to one series, so set it on the series" {
		t.Errorf("typed chapters: error = %v", err)
	}
}

func TestResolveChaptersInvalid(t *testing.T) {
	for _, value := range []string{`"abc"`, `""`} {
		f := mustParse(t, "series:\n  - url: https://a.example\n    chapters: "+value+"\n")
		r := resolveOne(t, f, nil)
		want := `invalid chapters "` + strings.Trim(value, `"`) + `": write them like 1-10,12 or 1000-`
		if r.Err == nil || r.Err.Key != "chapters" || r.Err.Reason() != want {
			t.Errorf("chapters %s: error = %+v, want %q", value, r.Err, want)
		}
	}
}

func TestResolveSkippingDropsABadChaptersEntry(t *testing.T) {
	f := mustParse(t, "series:\n  - url: https://a.example\n    chapters: abc\n    language: en\n")
	s, first := f.ResolveSkipping(f.Series[0])
	if first == nil || first.Key != "chapters" {
		t.Fatalf("first failure %v, want the chapters key", first)
	}
	if s.Language != "en" {
		t.Errorf("language %q, want en", s.Language)
	}
}

func TestCheckSettingChapters(t *testing.T) {
	if err := CheckSetting("chapters", "1000-"); err != nil {
		t.Errorf("chapters 1000-: %v", err)
	}
	if err := CheckSetting("chapters", "abc"); err == nil || err.Error() != `invalid chapters "abc": write them like 1-10,12 or 1000-` {
		t.Errorf("chapters abc: %v", err)
	}
}

func TestResolveRejectsBrowserVisiblePerEntry(t *testing.T) {
	r := resolveOne(t, mustParse(t, "series:\n  - url: https://a.example\n    browser-visible: true\n"), nil)
	if r.Err == nil || !strings.Contains(r.Err.Reason(), `"browser-visible" can't be used in a library`) {
		t.Fatalf("entry error = %v, want a rejection", r.Err)
	}

	r = resolveOne(t, mustParse(t, "defaults:\n  browser-visible: true\nseries:\n  - https://a.example\n"), nil)
	if r.Err != nil || !r.Settings.BrowserVisible {
		t.Errorf("defaults: entry = %+v, want browser-visible applied", r)
	}
}

func TestResolveInvalidValueIsEntryError(t *testing.T) {
	r := resolveOne(t, mustParse(t, "series:\n  - url: https://a.example\n    format: zip\n"), nil)
	var se *core.SettingError
	if r.Err == nil || !errors.As(r.Err, &se) || se.Setting != "format" {
		t.Fatalf("error = %v, want an EntryError wrapping a format SettingError", r.Err)
	}
	if want := `series.yaml:3: series 1 (https://a.example): invalid format "zip": must be "cbz", "cbr", "raw", "epub" or "pdf"`; r.Err.Error() != want {
		t.Errorf("error = %q, want %q", r.Err.Error(), want)
	}
}

func TestResolveStopsAtTheFirstBadValue(t *testing.T) {
	r := resolveOne(t, mustParse(t, "series:\n  - url: https://a.example\n    retry: 300\n    language: en\n"), nil)
	if r.Err == nil {
		t.Fatal("retry 300 resolved, want an error")
	}
	var se *core.SettingError
	if !errors.As(r.Err, &se) || se.Setting != "retry" {
		t.Errorf("error = %v, want a retry SettingError", r.Err)
	}
	if want := `series.yaml:3: series 1 (https://a.example): invalid retry "300": must be a whole number from 0 to 255`; r.Err.Error() != want {
		t.Errorf("error = %q, want %q", r.Err.Error(), want)
	}
	if r.Settings != (grabber.Settings{}) {
		t.Errorf("settings returned with the error: %+v", r.Settings)
	}
}

func TestResolveBadDefaultIsOneFileError(t *testing.T) {
	f := mustParse(t, "defaults:\n  format: zip\nseries:\n  - https://a.example\n  - https://b.example\n  - https://c.example\n")
	rs, err := f.Resolve(nil)
	if rs != nil {
		t.Errorf("resolved %d entries, want none", len(rs))
	}
	fileError(t, err, `series.yaml:2: invalid format "zip": must be "cbz", "cbr", "raw", "epub" or "pdf"`)
}

func TestResolveTypedBundleIsOneFileError(t *testing.T) {
	f := mustParse(t, "series:\n  - https://a.example\n  - https://b.example\n")
	rs, err := f.Resolve(typed(t, "--bundle"))
	if rs != nil {
		t.Errorf("resolved %d entries, want none", len(rs))
	}
	fileError(t, err, `--bundle can't be used in a library: a bundle's file name holds its chapter range, so each new chapter would download the whole series again into a new file`)
}

// TestResolveComboErrorIsEntryError shows a combination that's only invalid
// with an entry's own value fails that entry alone, at the setting that's
// invalid
func TestResolveComboErrorIsEntryError(t *testing.T) {
	f := mustParse(t, "defaults:\n  reading-direction: up\nseries:\n  - url: https://a.example\n    format: epub\n  - https://b.example\n")
	rs, err := f.Resolve(nil)
	if err != nil {
		t.Fatalf("file error: %v", err)
	}
	if rs[0].Err == nil || rs[0].Err.Key != "reading-direction" || rs[0].Err.Line != 2 {
		t.Errorf("first entry error = %+v, want reading-direction at line 2", rs[0].Err)
	}
	if rs[1].Err != nil {
		t.Errorf("second entry error = %v, want it to resolve", rs[1].Err)
	}
}

func TestResolveBadEntryDoesNotStopTheOthers(t *testing.T) {
	f := mustParse(t, "series:\n  - url: https://a.example\n    formt: epub\n  - https://b.example\n  - url: https://c.example\n    language: en\n")
	rs, err := f.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 3 || rs[0].Err == nil || rs[1].Err != nil || rs[2].Err != nil {
		t.Fatalf("resolved = %+v, want only the first skipped", rs)
	}
	if rs[2].Settings.Language != "en" || rs[1].Settings.Format != "cbz" {
		t.Errorf("good entries = %+v", rs)
	}
}

func TestResolveOutputDirRelativeToFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	data := "defaults:\n  output-dir: out\nseries:\n" +
		"  - url: https://a.example\n    output-dir: ~/comics\n" +
		"  - url: https://b.example\n    output-dir: '~'\n" +
		"  - url: https://c.example\n    output-dir: '~user/x'\n" +
		"  - url: https://d.example\n"
	f, err := Parse([]byte(data), filepath.Join(dir, "series.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	rs, err := f.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(home, "comics"), home, filepath.Join(dir, "~user", "x"), filepath.Join(dir, "out")}
	for i, w := range want {
		if rs[i].Err != nil || rs[i].Settings.OutputDir != w {
			t.Errorf("entry %d output-dir = %q (%v), want %q", i+1, rs[i].Settings.OutputDir, rs[i].Err, w)
		}
	}

	// the entries' own output-dir wins over the typed flag, so the typed one
	// shows on the entry without its own
	rs, err = f.Resolve(typed(t, "-o", "out"))
	if err != nil {
		t.Fatal(err)
	}
	if rs[3].Settings.OutputDir != "out" {
		t.Errorf("typed output-dir = %q, want it as typed", rs[3].Settings.OutputDir)
	}
}

func TestResolveOutputDirOfRelativeFileIsAbsolute(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse([]byte("defaults:\n  output-dir: out\nseries:\n  - https://a.example\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	rs, err := f.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(wd, "out"); rs[0].Settings.OutputDir != want {
		t.Errorf("output-dir = %q, want %q", rs[0].Settings.OutputDir, want)
	}
}

func TestResolveEmptyOutputDirIsEntryError(t *testing.T) {
	f := mustParse(t, "series:\n  - url: https://a.example\n    output-dir: \"\"\n")
	r := resolveOne(t, f, nil)
	if r.Err == nil || r.Err.Reason() != `setting "output-dir" has no value` {
		t.Errorf("entry error = %+v", r.Err)
	}
}

func TestFromFlagsOnlyDownloadFlags(t *testing.T) {
	var s grabber.Settings
	fs := flagSet(&s)
	fs.Bool("json", false, "the command's own flag")
	if err := fs.Parse([]string{"--json", "--language", "en"}); err != nil {
		t.Fatal(err)
	}

	got := FromFlags(fs)
	if len(got) != 1 || got[0] != (Setting{Key: "language", Value: "en"}) {
		t.Errorf("FromFlags = %+v, want only language", got)
	}
}

func TestKeys(t *testing.T) {
	byName := map[string]Key{}
	for _, k := range Keys() {
		byName[k.Name] = k
	}
	for _, name := range []string{"format", "series-folder", "output-dir", "browser-visible"} {
		if _, ok := byName[name]; !ok {
			t.Errorf("Keys() lacks %q", name)
		}
	}
	if !byName["browser-visible"].DefaultsOnly || byName["format"].DefaultsOnly {
		t.Errorf("DefaultsOnly: browser-visible %t, format %t", byName["browser-visible"].DefaultsOnly, byName["format"].DefaultsOnly)
	}
	for name := range rejected {
		if _, ok := byName[name]; ok {
			t.Errorf("Keys() holds the rejected %q", name)
		}
	}
	if _, ok := byName["chapters"]; ok {
		t.Error("Keys() holds chapters, which is an entry's own setting and no flag")
	}
}

func TestRejectedReason(t *testing.T) {
	if reason, ok := RejectedReason("bundle"); !ok || reason == "" {
		t.Errorf("bundle: %q, %t", reason, ok)
	}
	if _, ok := RejectedReason("browser-visible"); !ok {
		t.Error("browser-visible is allowed on an entry, want it refused there")
	}
	if _, ok := RejectedReason("format"); ok {
		t.Error("format is refused, want it allowed")
	}
}

// TestEveryOptionIsALibraryKey checks each flag's default survives the file:
// written as YAML, parsed, resolved and read back. A new run-wide flag to
// refuse on an entry still needs its own case in refused().
func TestEveryOptionIsALibraryKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "series.yaml")
	flagSet(&grabber.Settings{}).VisitAll(func(fl *pflag.Flag) {
		if _, ok := rejected[fl.Name]; ok {
			return
		}
		data := fmt.Sprintf("defaults:\n  %s: %s\nseries:\n  - url: https://a.example\n", fl.Name, strconv.Quote(fl.DefValue))
		f, err := Parse([]byte(data), path)
		if err != nil {
			t.Errorf("--%s: %v", fl.Name, err)
			return
		}
		rs, err := f.Resolve(nil)
		if err != nil {
			t.Errorf("--%s default %q: %v", fl.Name, fl.DefValue, err)
			return
		}
		if rs[0].Err != nil {
			t.Errorf("--%s default %q: %v", fl.Name, fl.DefValue, rs[0].Err)
			return
		}

		a, err := apply(Entry{}, [][]Setting{baseline(), f.Defaults})
		if err != nil {
			t.Errorf("--%s: %v", fl.Name, err)
			return
		}
		want := fl.DefValue
		if fl.Name == "output-dir" {
			// a relative output-dir from a file is taken from the file's folder
			want = filepath.Join(dir, fl.DefValue)
		}
		if got := a.flags.Lookup(fl.Name).Value.String(); got != want {
			t.Errorf("--%s read back %q, want %q", fl.Name, got, want)
		}
	})
}

func TestResolveTypedFlagErrorsNameTheFlag(t *testing.T) {
	f := mustParse(t, "series:\n  - https://a.example\n")
	_, err := f.Resolve(typed(t, "--format", "zip"))
	fileError(t, err, `--format: invalid format "zip": must be "cbz", "cbr", "raw", "epub" or "pdf"`)
}

func TestResolveTypedFlagFailingAnEntryIsLocatedAtTheEntry(t *testing.T) {
	f := mustParse(t, "series:\n  - https://a.example\n  - url: https://b.example\n    format: epub\n")
	r, err := f.Resolve(typed(t, "--reading-direction", "up"))
	if err != nil {
		t.Fatal(err)
	}
	if r[0].Err != nil {
		t.Errorf("first entry error = %v, want it to resolve", r[0].Err)
	}
	if e := r[1].Err; e == nil || e.File != "series.yaml" || e.Line != 3 || e.Key != "reading-direction" {
		t.Errorf("second entry error = %+v, want series.yaml:3 at reading-direction", e)
	}
}

func TestResolveBadEntryNeverResolvesWithDefaults(t *testing.T) {
	f := mustParse(t, "series:\n  - url: https://a.example\n    formt: x\n")
	r := resolveOne(t, f, nil)
	if r.Err == nil || r.Settings.Format != "" {
		t.Errorf("resolved = %+v, want the entry's error and no settings", r)
	}
}

func TestHomeRest(t *testing.T) {
	for _, c := range []struct {
		v    string
		sep  rune
		rest string
		ok   bool
	}{
		{"~", '/', "", true},
		{"~/x/y", '/', "x/y", true},
		{`~\x`, '\\', "x", true},
		{`~\x`, '/', "", false},
		{"~user/x", '/', "", false},
		{"x/~", '/', "", false},
	} {
		if rest, ok := homeRest(c.v, c.sep); rest != c.rest || ok != c.ok {
			t.Errorf("homeRest(%q, %q) = %q, %v; want %q, %v", c.v, c.sep, rest, ok, c.rest, c.ok)
		}
	}
}

func TestResolveOutputDirBackslashHomeOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("~\\x is a home path on Windows only")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	f := mustParse(t, "series:\n  - url: https://a.example\n    output-dir: '~\\comics'\n")
	if r := resolveOne(t, f, nil); r.Err != nil || r.Settings.OutputDir != filepath.Join(home, "comics") {
		t.Errorf("output-dir = %q (%v), want %q", r.Settings.OutputDir, r.Err, filepath.Join(home, "comics"))
	}
}

// volumes no is one file per chapter: an entry's own value wins over the
// file's auto, and a typed one wins over the file's defaults
func TestResolveVolumesNo(t *testing.T) {
	f := mustParse(t, "defaults:\n  volumes: auto\nseries:\n  - url: https://a.example\n    volumes: \"no\"\n  - https://b.example\n")
	rs, err := f.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 || rs[0].Err != nil || rs[1].Err != nil {
		t.Fatalf("resolved %+v, want two entries", rs)
	}
	if got := rs[0].Settings.Volumes; got != "" {
		t.Errorf("entry with volumes no: Volumes = %q, want the empty value", got)
	}
	if got := rs[1].Settings.Volumes; got != core.VolumesAuto {
		t.Errorf("entry without it: Volumes = %q, want auto from the file", got)
	}

	// unquoted, as a real file writes it: the word reaches the flag as typed
	for _, word := range []string{"no", "off", "false", "NO"} {
		u := mustParse(t, "defaults:\n  volumes: auto\nseries:\n  - url: https://a.example\n    volumes: "+word+"\n")
		urs, err := u.Resolve(nil)
		if err != nil || len(urs) != 1 || urs[0].Err != nil || urs[0].Settings.Volumes != "" {
			t.Errorf("unquoted volumes: %s: %+v (%v), want the empty value", word, urs, err)
		}
	}

	rs, err = f.Resolve(typed(t, "--volumes", "None"))
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range rs {
		if r.Err != nil || r.Settings.Volumes != "" {
			t.Errorf("entry %d with a typed --volumes None: %+v, want the empty value", i, r)
		}
	}
}

func TestDefaultSettingsAreTheDefaultsOnTheBaseline(t *testing.T) {
	f := mustParse(t, "defaults:\n  format: epub\nseries:\n  - https://a.example\n")
	s, err := f.DefaultSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.Format != "epub" || !s.SeriesFolder {
		t.Errorf("format %q, series folder %t; want epub and series folder on", s.Format, s.SeriesFolder)
	}
}

func TestDefaultSettingsBadDefaultIsAFileError(t *testing.T) {
	f := mustParse(t, "defaults:\n  format: zip\nseries: []\n")
	_, err := f.DefaultSettings()
	var fe *FileError
	if !errors.As(err, &fe) || fe.Line == 0 {
		t.Fatalf("err = %v, want a FileError with a line", err)
	}
}

func TestKeysDefaultIsTheBaseline(t *testing.T) {
	for _, k := range Keys() {
		if k.Name == "series-folder" && k.Default != "true" {
			t.Errorf("series-folder default %q, want the baseline true", k.Default)
		}
	}
}

func TestResolveSkippingKeepsTheRestOfAnEntry(t *testing.T) {
	f := mustParse(t, "series:\n  - url: https://a.example\n    format: zip\n    language: en\n")
	s, first := f.ResolveSkipping(f.Series[0])
	if first == nil || first.Key != "format" {
		t.Fatalf("first failure %v, want the format key", first)
	}
	if s.Language != "en" || s.Format != "cbz" {
		t.Errorf("language %q, format %q; want en and the default cbz", s.Language, s.Format)
	}
}

func TestResolveSkippingWithNoFailureHasNoError(t *testing.T) {
	f := mustParse(t, "series:\n  - url: https://a.example\n    language: en\n")
	if s, first := f.ResolveSkipping(f.Series[0]); first != nil || s.Language != "en" {
		t.Errorf("language %q, failure %v; want en and none", s.Language, first)
	}
}

func TestCountSettingsHoldToTheirRanges(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		ok         bool
	}{
		{"concurrency", "1", true}, {"concurrency", "5", true}, {"concurrency", "6", false}, {"concurrency", "0", false},
		{"concurrency-pages", "10", true}, {"concurrency-pages", "11", false},
		{"retry", "0", true}, {"retry", "3", true}, {"retry", "4", false},
	} {
		if err := CheckSetting(tc.key, tc.value); (err == nil) != tc.ok {
			t.Errorf("%s %s: err %v, want accepted %v", tc.key, tc.value, err, tc.ok)
		}
	}

	// a hand-edited file is held to the same ranges
	f, err := Parse([]byte("series:\n  - url: https://a.example/1\n    concurrency: 9\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	rs, err := f.Resolve(nil)
	if err != nil || len(rs) != 1 || rs[0].Err == nil {
		t.Errorf("concurrency 9 in a file: resolved %+v, %v; want the entry refused", rs, err)
	}
}

func TestCheckSettingJudgesTheValueAlone(t *testing.T) {
	if err := CheckSetting("format", "pdf"); err != nil {
		t.Errorf("format pdf refused: %v", err)
	}
	if err := CheckSetting("format", "zip"); err == nil {
		t.Error("format zip accepted")
	}
	if err := CheckSetting("jpeg-quality", "900"); err == nil {
		t.Error("jpeg-quality 900 accepted")
	}
	if err := CheckSetting("output-dir", "/tmp"); err != nil {
		t.Errorf("output-dir refused: %v", err)
	}
	// core checks the direction only under epub and pdf, so it's judged under epub
	if err := CheckSetting("reading-direction", "up"); err == nil {
		t.Error("reading-direction up accepted")
	}
	for _, v := range []string{"rtl", "ltr"} {
		if err := CheckSetting("reading-direction", v); err != nil {
			t.Errorf("reading-direction %s refused: %v", v, err)
		}
	}
	// the value is judged, not where it's written
	if err := CheckSetting("browser-visible", "true"); err != nil {
		t.Errorf("browser-visible refused: %v", err)
	}
}
