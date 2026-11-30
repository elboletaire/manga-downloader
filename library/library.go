// Copyright (C) 2023-2026 Òscar Casajuana Alonso

// Package library reads series.yaml, the list of series the library command
// and the app's Library tab keep up to date (issue #502): a defaults block
// and a series list, each entry a url plus overrides named after the
// command line's long flags. The library command only reads it.
package library

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/pflag"
	"go.yaml.in/yaml/v3"

	"github.com/elboletaire/manga-downloader/downloadflags"
	"github.com/elboletaire/manga-downloader/grabber"
)

// FileName is the library's file, next to gui.json
const FileName = "series.yaml"

// DefaultPath is the series.yaml of this user: next to the app's gui.json,
// in the user's config folder (%AppData%\manga-downloader on Windows,
// ~/.config/manga-downloader on Linux)
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("could not find a user config dir for %s: %w", FileName, err)
	}

	return filepath.Join(dir, "manga-downloader", FileName), nil
}

// Value is one key's value as the file writes it, with the line it's on
type Value struct {
	Text string
	Line int
}

// Options are the keys of a defaults block or an entry, by key, in no order
type Options map[string]Value

// Entry is one series of the list
type Entry struct {
	URL string
	// Line is the line of the entry's url, for messages (of the entry's
	// start when it has no url)
	Line int
	// Options are the entry's own keys, url left out; the ones that read
	// when the entry has a problem
	Options Options
	// Bad are the keys written with a problem (an unknown key, a value its
	// key refuses), as written, for a front end to show and take out
	Bad Options
	// Err is why the entry can't be used (an unknown key, a value of the
	// wrong kind, no url, the same series as an earlier entry), nil when it
	// can; only this entry fails then, the others are used
	Err error
}

// Key tells the entry apart from the others of the file: its url and its own
// language, as one series can be listed once per language. Two entries with
// the same key are the same series; the second one is refused (Err).
func (e Entry) Key() string {
	return EntryKey(e.URL, e.Options["language"].Text)
}

// EntryKey is the Key of an entry with url and language (its own language
// key as written, "" when it has none)
func EntryKey(url, language string) string {
	return strings.TrimSpace(url) + "\x00" + strings.TrimSpace(language)
}

// File is a read series.yaml
type File struct {
	Path     string
	Defaults Options
	// DefaultsErr is why the defaults block can't be used; every entry fails
	// with it then, and the file's entries are still listed
	DefaultsErr error
	Series      []Entry
}

// Read reads the library at path. A file that doesn't parse as YAML, or isn't
// a defaults block and a series list, is an error naming the line. A
// problem of one entry (an unknown key, so a typo never passes silently, or
// a value of the wrong kind) is kept in that entry's Err, so only that
// entry fails.
func Read(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	f.Path = path

	return f, nil
}

// Parse reads a library from data (see Read)
func Parse(data []byte) (*File, error) {
	var doc yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, yamlErr(err)
	}
	var next yaml.Node
	if err := dec.Decode(&next); err == nil {
		return nil, problem(&next, "secondDoc", "", "", 0, "the file holds one document; a second one starts here (after a \"---\" line), so take it out or join it to the first")
	} else if !errors.Is(err, io.EOF) {
		return nil, yamlErr(err)
	}
	f := &File{Defaults: Options{}}
	if len(doc.Content) == 0 {
		// an empty file is an empty library
		return f, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, problem(root, "notMapping", "", "", 0, "the file must hold a defaults block and a series list")
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, val := root.Content[i], root.Content[i+1]
		if seen[key.Value] {
			return nil, problem(key, "twice", key.Value, "", 0, "%s is given twice", key.Value)
		}
		seen[key.Value] = true
		switch key.Value {
		case "defaults":
			f.Defaults, _, f.DefaultsErr = options(val, false)
		case "series":
			if isNull(val) {
				continue
			}
			if val.Kind != yaml.SequenceNode {
				return nil, problem(val, "notList", "", "", 0, "series must be a list of entries, each starting with \"- url:\"")
			}
			keys := map[string]int{}
			for _, item := range val.Content {
				e := entry(item)
				if e.URL != "" {
					if line, dup := keys[e.Key()]; dup && e.Err == nil {
						e.Err = problem(item, "sameSeries", "", "", line, "the same series as line %d (the same url and language); give it another language or take one out", line)
					} else if !dup {
						keys[e.Key()] = e.Line
					}
				}
				f.Series = append(f.Series, e)
			}
		default:
			return nil, problem(key, "unknownTop", key.Value, "", 0, "unknown key %q: the file holds defaults and series", key.Value)
		}
	}

	return f, nil
}

// yamlLine finds the line in a YAML reader's error
var yamlLine = regexp.MustCompile(`line (\d+)`)

// yamlErr is err from the YAML reader, with a hint for the mistake Windows
// paths make: a backslash in double quotes starts an escape
func yamlErr(err error) error {
	if strings.Contains(err.Error(), "unknown escape character") {
		line := 0
		if m := yamlLine.FindStringSubmatch(err.Error()); m != nil {
			line, _ = strconv.Atoi(m[1])
		}
		return &Problem{Code: "escape", Line: line, text: fmt.Sprintf("%v (in double quotes a backslash starts an escape: write a Windows path as it is, J:\\Manga, in single quotes, 'J:\\Manga', or with each backslash doubled, \"J:\\\\Manga\")", err)}
	}

	return err
}

// entry reads one item of the series list; a problem is kept in its Err
func entry(n *yaml.Node) Entry {
	if n.Kind != yaml.MappingNode {
		e := Entry{Line: n.Line, Options: Options{}, Err: problem(n, "notEntry", "", "", 0, "each entry of series must be a url with its options (\"- url: …\")")}
		if n.Kind == yaml.ScalarNode {
			e.URL = strings.TrimSpace(n.Value)
		}
		return e
	}
	opts, bad, err := options(n, true)
	url := opts["url"]
	delete(opts, "url")
	e := Entry{URL: strings.TrimSpace(url.Text), Line: url.Line, Options: opts, Bad: bad, Err: err}
	if e.URL == "" {
		e.Line = n.Line
		if e.Err == nil {
			e.Err = problem(n, "noURL", "", "", 0, "an entry has no url")
		}
	}

	return e
}

// options reads a mapping of keys to single values; url is a key only in an
// entry. The keys that read are returned with the first problem, and bad
// holds the single-valued keys that didn't, an unknown key or a value its
// key refuses, as written.
func options(n *yaml.Node, inEntry bool) (opts, bad Options, first error) {
	opts, bad = Options{}, Options{}
	if isNull(n) {
		return opts, bad, nil
	}
	if n.Kind != yaml.MappingNode {
		return opts, bad, problem(n, "expectedKeys", "", "", 0, "expected keys and values (\"format: cbz\")")
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, val := n.Content[i], n.Content[i+1]
		name := key.Value
		err := func() error {
			if _, dup := opts[name]; dup {
				return problem(key, "twice", name, "", 0, "%s is given twice", name)
			}
			if !(inEntry && name == "url") {
				if !isKey(name) {
					return problem(key, "unknownKey", name, "", 0, "unknown key %q (keys are the long options, such as format or output-dir)", name)
				}
			}
			if val.Kind != yaml.ScalarNode {
				return problem(val, "notSingle", name, "", 0, "%s must be a single value", name)
			}
			if !(inEntry && name == "url") {
				if err := set(&grabber.Settings{}, name, val.Value); err != nil {
					return problem(val, valueCode(err), name, val.Value, 0, "%s: %v", name, err)
				}
			}
			return nil
		}()
		if err != nil {
			if first == nil {
				first = err
			}
			if _, dup := opts[name]; !dup && val.Kind == yaml.ScalarNode {
				bad[name] = Value{Text: val.Value, Line: key.Line}
			}
			continue
		}
		opts[name] = Value{Text: val.Value, Line: key.Line}
	}

	return opts, bad, first
}

func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

// Problem is a mistake in the file, at its line: Code says which, for a front
// end to word it in its own language, with Key, Value and Other (another
// line) when the code has them. Its Error is the English message.
type Problem struct {
	Line  int
	Code  string
	Key   string
	Value string
	Other int
	text  string
}

func (p *Problem) Error() string { return p.text }

// problem is a Problem at n's line, worded by format
func problem(n *yaml.Node, code, key, value string, other int, format string, a ...any) error {
	return &Problem{Line: n.Line, Code: code, Key: key, Value: value, Other: other, text: fmt.Sprintf("line %d: %s", n.Line, fmt.Sprintf(format, a...))}
}

// valueCode is the Problem code of a value its key refuses
func valueCode(err error) string {
	switch {
	case errors.Is(err, errBool):
		return "notBool"
	case errors.Is(err, errWhole):
		return "notNumber"
	case errors.Is(err, errSmall):
		return "notSmall"
	}
	return "badValue"
}

var (
	errBool  = errors.New("must be true or false")
	errWhole = errors.New("must be a whole number")
	errSmall = errors.New("must be a whole number from 0 to 255")
)

// flagSet is the download command's flags (see downloadflags), bound to
// s's fields; registering them sets those fields to the flags' defaults
func flagSet(s *grabber.Settings) *pflag.FlagSet {
	fs := pflag.NewFlagSet(FileName, pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	downloadflags.Add(fs, s)
	downloadflags.AddOutputDir(fs, s)

	return fs
}

// keySet is the flags the file's keys are, for their names and kinds
var keySet = flagSet(&grabber.Settings{})

// isKey tells whether name is a key the file takes besides an entry's url
func isKey(name string) bool {
	return keySet.Lookup(name) != nil
}

// Keys lists the keys the file takes besides an entry's url: the download
// command's long flags, so a key means what its flag means, and is read by
// the flag's own parser
func Keys() []string {
	var out []string
	keySet.VisitAll(func(f *pflag.Flag) { out = append(out, f.Name) })

	return out
}

// set writes key name's value v into s, read by its flag's parser (a value
// that isn't text has its spaces trimmed first); the other fields of s are
// left as they are
func set(s *grabber.Settings, name, v string) error {
	tmp := *s
	fs := flagSet(&tmp)
	// registering reset tmp's fields to the defaults; the flags point into
	// tmp, so this gives them s's values back
	tmp = *s
	f := fs.Lookup(name)
	if f == nil {
		return fmt.Errorf("unknown key %q", name)
	}
	kind := f.Value.Type()
	if kind != "string" {
		v = strings.TrimSpace(v)
	}
	if err := fs.Set(name, v); err != nil {
		switch kind {
		case "bool":
			return errBool
		case "int":
			return errWhole
		case "uint8":
			return errSmall
		}
		return err
	}
	*s = tmp

	return nil
}

// Apply writes opts into s
func (opts Options) Apply(s *grabber.Settings) error {
	for name, v := range opts {
		if !isKey(name) {
			return fmt.Errorf("line %d: unknown key %q", v.Line, name)
		}
		if err := set(s, name, v.Text); err != nil {
			return fmt.Errorf("line %d: %s: %w", v.Line, name, err)
		}
	}

	return nil
}

// Settings are the settings an entry downloads with: base (the program's
// own defaults), then the file's defaults, then over (the command line's
// flags, or the app's), then the entry's own keys, each over the one before.
// A library run saves into series folders and skips the files already
// there, so base gets SeriesFolder and SkipExisting on first; any of the
// layers can turn them off.
func (f *File) Settings(base grabber.Settings, over func(*grabber.Settings), e Entry) (grabber.Settings, error) {
	s := base
	if f.DefaultsErr != nil {
		return s, fmt.Errorf("defaults: %w", f.DefaultsErr)
	}
	if e.Err != nil {
		return s, e.Err
	}
	s.SeriesFolder, s.SkipExisting = true, true
	if err := f.Defaults.Apply(&s); err != nil {
		return s, fmt.Errorf("defaults: %w", err)
	}
	if over != nil {
		over(&s)
	}
	if err := e.Options.Apply(&s); err != nil {
		return s, err
	}

	return s, nil
}
