// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/options"
	"github.com/spf13/pflag"
)

// allChapters is the range the CLI takes as "all" in its ranges argument. A
// library run has no listing to name it from yet, so it carries the word and
// the run turns it into every listed chapter, as the CLI does
const allChapters = "all"

const everyChapter = "a library run always downloads every chapter"

// Rejected are the keys a library run refuses, with the reason shown to the user
var Rejected = map[string]string{
	"bundle":        "a bundle's file name holds its chapter range, so each new chapter would download the whole series again into a new file",
	"skip-existing": "always on in a library, so false would be silently ignored",
	"range":         everyChapter,
	"ranges":        everyChapter,
	"chapters":      everyChapter,
}

// entryRejected are refused inside an entry only, because the setting applies
// to the whole run (the browser window is process-wide)
var entryRejected = map[string]string{
	"browser-visible": "it applies to every series of the run, so set it in defaults or on the command line",
}

// Key is a setting a series.yaml can hold, with what the flag declares
type Key struct {
	Name, Type, Default, Usage string
}

// Keys returns every setting a file can hold, in flag name order
func Keys() []Key {
	var keys []Key
	flagSet(&grabber.Settings{}).VisitAll(func(f *pflag.Flag) {
		if _, ok := Rejected[f.Name]; ok {
			return
		}
		keys = append(keys, Key{Name: f.Name, Type: f.Value.Type(), Default: f.DefValue, Usage: f.Usage})
	})

	return keys
}

// FromFlags returns the flags the user typed in fs as settings, with their
// values. A flag left alone isn't among them, so it never hides a file default
func FromFlags(fs *pflag.FlagSet) []Setting {
	var out []Setting
	fs.Visit(func(f *pflag.Flag) {
		out = append(out, Setting{Key: f.Name, Value: f.Value.String()})
	})

	return out
}

// EntryError reports a problem with a series.yaml setting, or with the entry
// it's in. File and Line locate the setting (empty for a command line
// setting), Index and URL the entry. msg is the whole message after the
// location, when there is one; otherwise Err says what's wrong
type EntryError struct {
	File  string
	Line  int
	Index int
	URL   string
	Key   string
	Err   error

	msg string
}

func (e *EntryError) Error() string {
	prefix := ""
	if e.File != "" {
		prefix = e.File
		if e.Line > 0 {
			prefix += fmt.Sprintf(":%d", e.Line)
		}
		prefix += ": "
	}

	switch {
	case e.msg != "":
		return prefix + e.msg
	case e.Index > 0:
		return fmt.Sprintf("%sseries %d (%s): %s", prefix, e.Index, e.URL, e.Err)
	default:
		return prefix + e.Err.Error()
	}
}

func (e *EntryError) Unwrap() error { return e.Err }

// Resolve returns the settings e downloads with. It applies, in order, a
// baseline (series folders on), each of layers (the file's defaults, then the
// flags typed on the command line), and e's own settings, so later layers win.
// Then it forces the run's own rules: every chapter, and skip-existing. A
// relative output-dir from the file is taken from the file's folder, and a
// leading "~/" from the home directory; a typed one is left as typed.
// The first setting that fails stops the resolve, so no settings come back
// half set.
func Resolve(e Entry, layers ...[]Setting) (grabber.Settings, error) {
	var s grabber.Settings
	fs := flagSet(&s)

	layers = append([][]Setting{{{Key: "series-folder", Value: "true"}}}, layers...)
	layers = append(layers, e.Settings)
	own := len(layers) - 1

	// the last setting applied for each key, which is the one that wins
	last := map[string]Setting{}
	for i, layer := range layers {
		for _, st := range layer {
			if reason, ok := Rejected[st.Key]; ok {
				return grabber.Settings{}, rejected(e, st, reason)
			}
			if reason, ok := entryRejected[st.Key]; ok && i == own {
				return grabber.Settings{}, rejected(e, st, reason)
			}

			value := st.Value
			if st.Key == "output-dir" && st.File != "" {
				dir, err := fileOutputDir(st)
				if err != nil {
					return grabber.Settings{}, entryFailure(e, st, err)
				}
				value = dir
			}
			if err := fs.Set(st.Key, value); err != nil {
				return grabber.Settings{}, entryFailure(e, st, &core.SettingError{Setting: st.Key, Value: st.Value, Err: err})
			}
			last[st.Key] = st
		}
	}

	s.SkipExisting = true
	s.Range = allChapters

	if _, err := core.Validate(&s); err != nil {
		var se *core.SettingError
		if errors.As(err, &se) {
			return grabber.Settings{}, entryFailure(e, last[se.Setting], err)
		}
		return grabber.Settings{}, entryFailure(e, Setting{}, err)
	}

	return s, nil
}

// fileOutputDir is the output-dir a file gives: a leading "~/" is the home
// directory, and a relative path is relative to the file's folder
func fileOutputDir(st Setting) (string, error) {
	if rest, ok := strings.CutPrefix(st.Value, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, rest), nil
	}
	if filepath.IsAbs(st.Value) {
		return st.Value, nil
	}

	return filepath.Join(filepath.Dir(st.File), st.Value), nil
}

// entryFailure locates err at the setting st, in entry e
func entryFailure(e Entry, st Setting, err error) *EntryError {
	return &EntryError{File: st.File, Line: st.Line, Index: e.Index, URL: e.URL, Key: st.Key, Err: err}
}

// rejected is the error for a key a library run refuses
func rejected(e Entry, st Setting, reason string) *EntryError {
	return &EntryError{
		File:  st.File,
		Line:  st.Line,
		Index: e.Index,
		URL:   e.URL,
		Key:   st.Key,
		msg:   fmt.Sprintf("%q can't be used in a library: %s", st.Key, reason),
	}
}

// flagSet declares the download flags and -o/--output-dir, bound to s
func flagSet(s *grabber.Settings) *pflag.FlagSet {
	fs := options.Flags(s)
	options.AddOutputDir(fs, s)

	return fs
}

// knownKey reports whether a file may hold the setting, rejected or not
func knownKey(name string) bool {
	if flagSet(&grabber.Settings{}).Lookup(name) != nil {
		return true
	}
	_, rej := Rejected[name]
	_, entryRej := entryRejected[name]

	return rej || entryRej
}
