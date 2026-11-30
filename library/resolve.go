// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/options"
	"github.com/elboletaire/manga-downloader/ranges"
	"github.com/spf13/pflag"
)

const everyChapter = `a library downloads every chapter; to limit one series, set chapters on it (chapters: "1000-")`

// rejected are refused in every layer: a library run can't use them at all
var rejected = map[string]string{
	"bundle":        "a bundle's file name holds its chapter range, so each new chapter would download the whole series again into a new file",
	"skip-existing": "always on in a library, so false would be silently ignored",
	"range":         everyChapter,
	"ranges":        everyChapter,
}

// defaultsOnly are refused on an entry, as they apply to the whole run: the
// defaults and the command line still set them
var defaultsOnly = map[string]string{
	"browser-visible": "it applies to every series of the run, so set it in defaults or on the command line",
}

// entryOnly are refused in the defaults and on the command line, as they name
// one series: only an entry's own settings hold them
var entryOnly = map[string]string{
	"chapters": "chapter numbers belong to one series, so set it on the series",
}

// Key is a flag setting a file can hold. Name, Type and Usage are its flag's,
// Default is what a series runs with when nothing sets it (see Keys).
// DefaultsOnly is set for a setting an entry can't hold
type Key struct {
	Name, Type, Default, Usage string
	DefaultsOnly               bool
}

// Keys returns every flag setting a file can hold (chapters is no flag), in flag
// name order. Default is what a series runs with when nothing sets it, the
// baseline's value first
func Keys() []Key {
	var keys []Key
	flagSet(&grabber.Settings{}).VisitAll(func(f *pflag.Flag) {
		if _, ok := rejected[f.Name]; ok {
			return
		}
		_, onlyDefaults := defaultsOnly[f.Name]
		keys = append(keys, Key{Name: f.Name, Type: f.Value.Type(), Default: defaultOf(f), Usage: f.Usage, DefaultsOnly: onlyDefaults})
	})

	return keys
}

// defaultOf is the value a series runs with for f when nothing sets it
func defaultOf(f *pflag.Flag) string {
	for _, s := range baseline() {
		if s.Key == f.Name {
			return s.Value
		}
	}

	return f.DefValue
}

// RejectedReason returns why an entry can't set key, and whether it can't
func RejectedReason(key string) (string, bool) { return refused(key, true) }

// FromFlags returns the download flags typed in fs as settings. The command's
// own flags are left out, and so are the flags left alone, which would hide a
// file's default
func FromFlags(fs *pflag.FlagSet) []Setting {
	declared := flagSet(&grabber.Settings{})
	var out []Setting
	fs.Visit(func(f *pflag.Flag) {
		if declared.Lookup(f.Name) != nil {
			out = append(out, Setting{Key: f.Name, Value: f.Value.String()})
		}
	})

	return out
}

// Resolved is an entry with the settings it runs with; Err is set when it's
// skipped. Settings has no Range: Chapters (nil for every chapter) limits the
// listing's chapters
type Resolved struct {
	Entry     Entry
	Settings  grabber.Settings
	SkipPages []ranges.Range
	Chapters  []ranges.Range
	Err       *EntryError
}

// Resolve resolves every entry against the defaults and the typed flags. A
// problem with those is one FileError; a bad entry only fails its own Resolved.
func (f *File) Resolve(typed []Setting) ([]Resolved, error) {
	if _, err := apply(Entry{}, [][]Setting{baseline(), f.Defaults, typed}); err != nil {
		return nil, f.settingError(err)
	}

	out := make([]Resolved, 0, len(f.Series))
	for _, e := range f.Series {
		r := Resolved{Entry: e, Err: e.Err}
		if e.Err == nil {
			a, err := resolveEntry(e, f.Defaults, typed)
			var ee *EntryError
			if errors.As(err, &ee) {
				if ee.File == "" {
					// typed on the command line: name the flag, at the entry's line
					ee.File, ee.Line = f.Path, e.Line
					ee.Err = fmt.Errorf("--%s: %w", ee.Key, ee.Err)
				}
				r.Err = ee
			} else {
				r.Settings, r.SkipPages, r.Chapters = a.settings, a.skip, a.chapters
			}
		}
		out = append(out, r)
	}

	return out, nil
}

// DefaultSettings returns the settings a series with none of its own runs with:
// the baseline, then the file's defaults. A problem with the defaults is the
// FileError Resolve returns.
func (f *File) DefaultSettings() (grabber.Settings, error) {
	a, err := apply(Entry{}, [][]Setting{baseline(), f.Defaults})
	if err != nil {
		return grabber.Settings{}, f.settingError(err)
	}

	return a.settings, nil
}

// CheckSetting returns why key set to value is refused, nil when it's valid. The
// value is judged alone, under the setting that makes core check it (reading-direction
// as an EPUB), not where it's written: browser-visible passes, though an entry refuses it.
func CheckSetting(key, value string) error {
	layers := [][]Setting{baseline()}
	if key == "reading-direction" {
		// core.Validate checks the direction only for EPUB and PDF
		layers = append(layers, []Setting{{Key: "format", Value: "epub"}})
	}
	setting := Setting{Key: key, Value: value}
	var e Entry
	if _, ok := entryOnly[key]; ok {
		// an entry-only key is valid on an entry alone, so it's checked there
		e.Settings = []Setting{setting}
	} else {
		layers = append(layers, []Setting{setting})
	}
	_, err := apply(e, layers)
	if err == nil {
		return nil
	}
	var sf *settingFailure
	if errors.As(err, &sf) {
		return sf.err
	}

	return err
}

// settingError is the FileError of a setting apply refused: at the setting's
// own file and line, or, for one typed on the command line, named by its flag
func (f *File) settingError(err error) error {
	var sf *settingFailure
	errors.As(err, &sf)
	file, cause := f.Path, sf.err
	if sf.setting.Key != "" {
		file = sf.setting.File
		var rf *refusedError
		if file == "" && !errors.As(cause, &rf) {
			// typed on the command line, so name the flag as it was typed
			cause = fmt.Errorf("--%s: %w", sf.setting.Key, cause)
		}
	}

	return &FileError{File: file, Line: sf.setting.Line, Err: cause}
}

// ResolveSkipping resolves e against the baseline and the file's defaults only, leaving
// out each of its own settings that fails, so the rest still apply. It shows an invalid
// entry's other settings, never runs it (no typed flags), and returns the first failure.
func (f *File) ResolveSkipping(e Entry) (grabber.Settings, *EntryError) {
	var first *EntryError
	own := e.Settings
	for range len(own) + 1 {
		trial := e
		trial.Settings = own
		a, err := resolveEntry(trial, f.Defaults)
		if err == nil {
			return a.settings, first
		}
		var ee *EntryError
		if !errors.As(err, &ee) {
			// resolveEntry only fails with an EntryError; anything else ends the search
			break
		}
		if first == nil {
			first = ee
		}
		next := slices.DeleteFunc(slices.Clone(own), func(s Setting) bool { return s.Key == ee.Key })
		if len(next) == len(own) {
			break
		}
		own = next
	}

	return grabber.Settings{}, first
}

// resolveEntry returns the settings e runs with: the baseline (series folders
// on), then each of layers in order, then e's own settings, so later ones win.
// A refused or invalid setting is an *EntryError naming it.
func resolveEntry(e Entry, layers ...[]Setting) (applied, error) {
	a, err := apply(e, append([][]Setting{baseline()}, layers...))
	if err != nil {
		var sf *settingFailure
		errors.As(err, &sf)
		return applied{}, &EntryError{
			File:  sf.setting.File,
			Line:  sf.setting.Line,
			Index: e.Index,
			URL:   e.URL,
			Key:   sf.setting.Key,
			Err:   sf.err,
		}
	}

	return a, nil
}

// applied is the outcome of applying layers: the settings, their --skip-pages
// ranges, the entry's chapters (nil for every chapter), and the flag set they
// were set on
type applied struct {
	settings grabber.Settings
	skip     []ranges.Range
	chapters []ranges.Range
	flags    *pflag.FlagSet
}

// settingFailure is a setting that failed, kept with the cause
type settingFailure struct {
	setting Setting
	err     error
}

func (e *settingFailure) Error() string { return e.err.Error() }

func (e *settingFailure) Unwrap() error { return e.err }

// apply sets the layers in order, then e's own settings, and validates the
// result the way the CLI does, forcing the run's own rules on the way. The
// first setting that fails stops it, so no settings come back half set.
func apply(e Entry, layers [][]Setting) (applied, error) {
	var s grabber.Settings
	fs := flagSet(&s)

	layers = append(layers, e.Settings)
	own := len(layers) - 1
	// the last setting applied for each key is the one that wins
	last := map[string]Setting{}
	var chapters []ranges.Range
	for i, layer := range layers {
		for _, st := range layer {
			if reason, ok := refused(st.Key, i == own); ok {
				return applied{}, &settingFailure{setting: st, err: &refusedError{key: st.Key, typed: st.File == "", entry: i == own, reason: reason}}
			}
			if st.Key == "chapters" {
				// only an entry's own layer gets here, and it isn't a flag
				rngs, err := ranges.Parse(st.Value)
				if err != nil {
					return applied{}, &settingFailure{setting: st, err: &core.SettingError{Setting: st.Key, Value: st.Value, Err: errors.New("write them like 1-10,12 or 1000-")}}
				}
				chapters = rngs
				continue
			}

			value := st.Value
			if st.Key == "output-dir" && st.File != "" {
				dir, err := fileOutputDir(st)
				if err != nil {
					return applied{}, &settingFailure{setting: st, err: err}
				}
				value = dir
			}
			if err := setFlag(fs, st.Key, value); err != nil {
				return applied{}, &settingFailure{setting: st, err: err}
			}
			last[st.Key] = st
		}
	}

	// the flags take any uint8 and the download clamps them later, so a file is
	// held to the ranges the CLI's help and the app's controls give
	for _, c := range []struct {
		key      string
		value    uint8
		min, max uint8
	}{{"concurrency", s.MaxConcurrency.Chapters, 1, 5}, {"concurrency-pages", s.MaxConcurrency.Pages, 1, 10}, {"retry", s.Retry, 0, 3}} {
		if st, set := last[c.key]; set && (c.value < c.min || c.value > c.max) {
			return applied{}, &settingFailure{setting: st, err: fmt.Errorf("must be a whole number from %d to %d", c.min, c.max)}
		}
	}

	s.SkipExisting = true
	skip, err := core.Validate(&s)
	if err != nil {
		var se *core.SettingError
		var st Setting
		if errors.As(err, &se) {
			st = last[se.Setting]
		}
		return applied{}, &settingFailure{setting: st, err: err}
	}

	return applied{settings: s, skip: skip, chapters: chapters, flags: fs}, nil
}

// refusedError is a setting a library can't use; typed names it as a flag
type refusedError struct {
	key    string
	typed  bool
	entry  bool
	reason string
}

func (e *refusedError) Error() string {
	name := strconv.Quote(e.key)
	if e.typed {
		name = "--" + e.key
	}

	return refusalPrefix(name, e.key, e.entry) + ": " + e.reason
}

// refusalPrefix starts the message of a refused key, named as name: an entry-only
// key refused in the defaults, or a defaults-only key refused on an entry, says
// where it can be set; any other refusal says it can't be used at all
func refusalPrefix(name, key string, entry bool) string {
	if _, ok := entryOnly[key]; ok && !entry {
		return name + " can't be set in defaults"
	}
	if _, ok := defaultsOnly[key]; ok && entry {
		return name + " can't be set on a series"
	}

	return name + " can't be used in a library"
}

// baseline is the first layer of every resolve: series folders are on unless
// a file or the command line says otherwise
func baseline() []Setting {
	return []Setting{{Key: "series-folder", Value: "true"}}
}

// setFlag sets the flag key of fs to value. A refused value keeps the parse
// error in its chain, but its message gives the reason only
func setFlag(fs *pflag.FlagSet, key, value string) error {
	f := fs.Lookup(key)
	if f == nil {
		return fmt.Errorf("unknown setting %q", key)
	}
	if err := fs.Set(key, value); err != nil {
		return &core.SettingError{Setting: key, Value: value, Err: &valueError{reason: valueReason(f.Value.Type()), cause: err}}
	}

	return nil
}

// valueError is a refused value: its message is the short reason, and the
// cause stays in the chain for errors.As
type valueError struct {
	reason string
	cause  error
}

func (e *valueError) Error() string { return e.reason }

func (e *valueError) Unwrap() error { return e.cause }

// valueReason says what a flag of type typ takes
func valueReason(typ string) string {
	switch typ {
	case "uint8":
		return "must be a whole number from 0 to 255"
	case "int":
		return "must be a whole number"
	case "bool":
		return "must be true or false"
	}

	return "is not a valid value"
}

// fileOutputDir is the output-dir a file gives: under the home directory for
// "~", or a relative path taken from the file's folder (made absolute first,
// so the working directory doesn't matter). "~user/x" is a relative path.
func fileOutputDir(st Setting) (string, error) {
	v := st.Value
	if rest, ok := homeRest(v, os.PathSeparator); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, rest), nil
	}
	if filepath.IsAbs(v) {
		return v, nil
	}

	dir, err := filepath.Abs(filepath.Dir(st.File))
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, v), nil
}

// homeRest returns what follows the home directory in v, when v is "~", "~/x"
// or, with a backslash sep (Windows), "~\x"
func homeRest(v string, sep rune) (string, bool) {
	if v == "~" {
		return "", true
	}
	if strings.HasPrefix(v, "~/") || (sep == '\\' && strings.HasPrefix(v, `~\`)) {
		return v[2:], true
	}

	return "", false
}

// flagSet declares the download flags and -o/--output-dir, bound to s
func flagSet(s *grabber.Settings) *pflag.FlagSet {
	fs := options.Flags(s)
	options.AddOutputDir(fs, s)

	return fs
}

// knownKey reports whether a file may name the setting, refused or not
func knownKey(name string) bool {
	if flagSet(&grabber.Settings{}).Lookup(name) != nil {
		return true
	}
	_, isRejected := rejected[name]
	_, isDefaultsOnly := defaultsOnly[name]
	_, isEntryOnly := entryOnly[name]

	return isRejected || isDefaultsOnly || isEntryOnly
}

// keyProblem returns why key can't be a setting, or "" when it can. entry is
// true for a key of one series, which refuses more than the defaults do
func keyProblem(key string, entry bool) string {
	if !knownKey(key) {
		return fmt.Sprintf("unknown setting %q; the settings are the command line's long flag names", key)
	}
	if reason, ok := refused(key, entry); ok {
		return fmt.Sprintf("%s: %s", refusalPrefix(fmt.Sprintf("%q", key), key, entry), reason)
	}

	return ""
}

// refused reports whether key is refused, and why: a key refused everywhere,
// one refused on an entry (entry is true there), or one only an entry can hold
func refused(key string, entry bool) (string, bool) {
	if reason, ok := rejected[key]; ok {
		return reason, true
	}
	if reason, ok := defaultsOnly[key]; ok && entry {
		return reason, true
	}
	if reason, ok := entryOnly[key]; ok && !entry {
		return reason, true
	}

	return "", false
}
