// Copyright (C) 2023-2026 Òscar Casajuana Alonso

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

	"go.yaml.in/yaml/v3"
)

// File is a parsed series.yaml
type File struct {
	// Path is the file's path, as it was given to Load or Parse
	Path string
	// Defaults are the settings every series takes, before its own
	Defaults []Setting
	// Series are the entries in file order, the unusable ones included
	Series []Entry
}

// Entry is one series of the file. Err is set when the entry is unusable, and
// the run skips it
type Entry struct {
	URL      string
	Settings []Setting
	Line     int
	// Index is the entry's 1-based position in the series list
	Index int
	Err   *EntryError
}

// Setting is one flag and its raw value, as written in the file or typed on
// the command line. File and Line locate it in the file; File is empty for a
// setting typed on the command line (see FromFlags)
type Setting struct {
	Key, Value string
	Line       int
	File       string
}

// FileError is a problem with the file as a whole, or with its defaults, which
// every series takes. Line is 0 when the problem has no line
type FileError struct {
	File string
	Line int
	Err  error
}

func (e *FileError) Error() string { return location(e.File, e.Line) + e.Err.Error() }

func (e *FileError) Unwrap() error { return e.Err }

// EntryError is a problem with one series: Err says what, and File, Line and
// Key where. Index and URL name the series
type EntryError struct {
	File  string
	Line  int
	Index int
	URL   string
	Key   string
	Err   error
}

func (e *EntryError) Error() string {
	who := fmt.Sprintf("series %d", e.Index)
	if e.URL != "" {
		who += fmt.Sprintf(" (%s)", e.URL)
	}

	return location(e.File, e.Line) + who + ": " + e.Reason()
}

// Reason is what is wrong, without the file, the line or the series
func (e *EntryError) Reason() string { return e.Err.Error() }

func (e *EntryError) Unwrap() error { return e.Err }

// location is the "file:line: " prefix of a message, empty without a file
func location(file string, line int) string {
	if file == "" {
		return ""
	}
	if line > 0 {
		return fmt.Sprintf("%s:%d: ", file, line)
	}

	return file + ": "
}

// DefaultPath is the series.yaml of the user's config folder
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("could not find a user config dir, which is where series.yaml is read from: %w", err)
	}

	return filepath.Join(dir, "manga-downloader", "series.yaml"), nil
}

// Load reads and parses the file at path. A missing file's error matches
// fs.ErrNotExist, so a caller can say its own thing about it
func Load(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return Parse(data, path)
}

// Parse parses a series.yaml's contents; name is its path, for the messages.
// A problem with the file or its defaults is the error; one inside an entry
// sets that entry's Err and the others still parse
func Parse(data []byte, name string) (*File, error) {
	if name == "" {
		// a setting with no file reads as typed on the command line
		name = "series.yaml"
	}
	f := &File{Path: name}

	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return f, nil
		}
		return nil, malformed(name, err)
	}
	// a trailing "---" decodes as an empty document, which is harmless
	for {
		var extra yaml.Node
		err := dec.Decode(&extra)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, malformed(name, err)
		}
		if len(extra.Content) > 0 && !isNull(extra.Content[0]) {
			return nil, &FileError{File: name, Line: extra.Line, Err: errors.New("the file holds one YAML document, this is a second")}
		}
	}

	if len(doc.Content) == 0 || isNull(doc.Content[0]) {
		return f, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, f.fileErr(root.Line, `the file must be a map with the keys "defaults" and "series"`)
	}

	seen := map[string]bool{}
	for _, p := range keyPairs(root) {
		if err := f.top(p, seen); err != nil {
			return nil, err
		}
	}

	return f, nil
}

// top parses one top-level key of the file
func (f *File) top(p pair, seen map[string]bool) error {
	k := p.key
	if aliased(k) || aliased(p.value) {
		return f.fileErr(k.Line, errAliases)
	}
	if k.Kind != yaml.ScalarNode {
		return f.fileErr(k.Line, "keys must be names")
	}
	if seen[k.Value] {
		return f.fileErr(k.Line, fmt.Sprintf("duplicate key %q", k.Value))
	}
	seen[k.Value] = true

	switch k.Value {
	case "defaults":
		return f.defaults(p.value)
	case "series":
		return f.series(p.value)
	}

	return f.fileErr(k.Line, fmt.Sprintf(`unknown key %q (the file takes "defaults" and "series")`, k.Value))
}

// defaults parses the defaults map, where a problem fails the whole file
func (f *File) defaults(v *yaml.Node) error {
	if isNull(v) {
		return nil
	}
	if v.Kind != yaml.MappingNode {
		return f.fileErr(v.Line, `"defaults" must be a map of settings`)
	}

	seen := map[string]bool{}
	for _, p := range keyPairs(v) {
		if reason := problem(p, seen, false); reason != "" {
			return f.fileErr(p.key.Line, reason)
		}
		f.Defaults = append(f.Defaults, setting(p, f.Path))
	}

	return nil
}

// series parses the list of entries
func (f *File) series(v *yaml.Node) error {
	if isNull(v) {
		return nil
	}
	if v.Kind != yaml.SequenceNode {
		return f.fileErr(v.Line, `"series" must be a list of entries`)
	}

	for i, item := range v.Content {
		f.Series = append(f.Series, f.entry(item, i+1))
	}

	return nil
}

// entry parses the index-th item of the series list, a URL or a map of a url
// and settings. Whatever is wrong with it is set on the entry
func (f *File) entry(n *yaml.Node, index int) Entry {
	e := Entry{Line: n.Line, Index: index}
	fail := func(line int, key, reason string) Entry {
		e.Err = &EntryError{File: f.Path, Line: line, Index: index, URL: e.URL, Key: key, Err: errors.New(reason)}
		return e
	}

	if aliased(n) {
		return fail(n.Line, "", errAliases)
	}
	switch n.Kind {
	case yaml.ScalarNode:
		if !isNull(n) {
			e.URL = strings.TrimSpace(n.Value)
		}
		if e.URL == "" {
			return fail(n.Line, "url", "has no url")
		}
		return e
	case yaml.MappingNode:
	default:
		return fail(n.Line, "", "must be a URL or a map with a url")
	}

	for _, p := range keyPairs(n) {
		if p.key.Kind != yaml.ScalarNode || p.key.Value != "url" {
			continue
		}
		if aliased(p.key) || aliased(p.value) {
			return fail(p.key.Line, "url", errAliases)
		}
		if isNull(p.value) {
			continue
		}
		if p.value.Kind != yaml.ScalarNode {
			return fail(p.key.Line, "url", "url must be a single value")
		}
		e.URL = strings.TrimSpace(p.value.Value)
	}
	if e.URL == "" {
		return fail(n.Line, "url", "has no url")
	}

	seen := map[string]bool{}
	var settings []Setting
	for _, p := range keyPairs(n) {
		if p.key.Kind == yaml.ScalarNode && p.key.Value == "url" {
			if seen["url"] {
				return fail(p.key.Line, "url", `duplicate key "url"`)
			}
			seen["url"] = true
			continue
		}
		if reason := problem(p, seen, true); reason != "" {
			return fail(p.key.Line, p.key.Value, reason)
		}
		settings = append(settings, setting(p, f.Path))
	}
	e.Settings = settings

	return e
}

// fileErr is a FileError for this file at line
func (f *File) fileErr(line int, msg string) error {
	return &FileError{File: f.Path, Line: line, Err: errors.New(msg)}
}

// pair is a key and its value in a mapping
type pair struct{ key, value *yaml.Node }

// keyPairs returns the key and value nodes of a mapping, in file order
func keyPairs(m *yaml.Node) []pair {
	var out []pair
	for i := 0; i+1 < len(m.Content); i += 2 {
		out = append(out, pair{key: m.Content[i], value: m.Content[i+1]})
	}

	return out
}

// problem returns why a key and its value aren't a setting, or "" when they
// are. seen holds the keys before it, so a key given twice is refused. The
// checks run in the order a reader meets them
func problem(p pair, seen map[string]bool, entry bool) string {
	k, v := p.key, p.value
	if k.Kind == yaml.AliasNode {
		return errAliases
	}
	if k.Kind != yaml.ScalarNode {
		return "keys must be names"
	}
	if seen[k.Value] {
		return fmt.Sprintf("duplicate key %q", k.Value)
	}
	seen[k.Value] = true

	if k.Value == "<<" {
		return "merge keys aren't supported"
	}
	if aliased(k) || aliased(v) {
		return errAliases
	}
	if !knownKey(k.Value) {
		return fmt.Sprintf("unknown setting %q; the settings are the command line's long flag names", k.Value)
	}
	if reason, ok := refused(k.Value, entry); ok {
		return fmt.Sprintf("%q can't be used in a library: %s", k.Value, reason)
	}
	if v.Kind != yaml.ScalarNode {
		if k.Value == "filename-template" {
			return `setting "filename-template" must be a single value, not a list or a map; quote the template, as an unquoted {{.Series}} is a YAML flow map`
		}
		return fmt.Sprintf("setting %q must be a single value, not a list or a map", k.Value)
	}
	if isNull(v) || (k.Value == "output-dir" && v.Value == "") {
		return fmt.Sprintf("setting %q has no value", k.Value)
	}

	return ""
}

// setting is the setting a valid key and value make, located in file
func setting(p pair, file string) Setting {
	return Setting{Key: p.key.Value, Value: p.value.Value, Line: p.key.Line, File: file}
}

// errAliases is the reason for any alias or anchor: an anchor is refused too,
// so a value never means something other than what is written where it stands
const errAliases = "aliases and anchors aren't supported"

// aliased reports whether a node is an alias or defines an anchor
func aliased(n *yaml.Node) bool { return n.Kind == yaml.AliasNode || n.Anchor != "" }

// isNull reports whether a node is an empty value, as in "defaults:" alone
func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

// yamlLine finds the line a YAML syntax error names
var yamlLine = regexp.MustCompile(`(?s)line (\d+): (.*)`)

// malformed is the FileError for a YAML syntax error, with its line when the
// error names one
func malformed(name string, err error) error {
	msg := strings.TrimPrefix(err.Error(), "yaml: ")
	if m := yamlLine.FindStringSubmatch(msg); m != nil {
		line, _ := strconv.Atoi(m[1])
		return &FileError{File: name, Line: line, Err: errors.New(strings.TrimSpace(m[2]))}
	}

	return &FileError{File: name, Err: errors.New(msg)}
}
