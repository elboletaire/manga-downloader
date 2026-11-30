// Copyright (C) 2023-2026 Òscar Casajuana Alonso

// Package library reads series.yaml, the list of series a library run keeps
// up to date, and turns each entry into the settings its download runs with
package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// File is a parsed series.yaml
type File struct {
	// Path is the file's path, as it was given to Load or Parse
	Path string
	// Defaults are the settings every series takes, before its own
	Defaults []Setting
	// Series are the entries, in file order
	Series []Entry

	// doc is the parsed document, kept so a later write can keep its comments
	doc *yaml.Node
}

// Entry is one series of the file
type Entry struct {
	// URL is the series' URL
	URL string
	// Settings are the entry's own settings, which win over the defaults
	Settings []Setting
	// Line is the line the entry starts at
	Line int
	// Index is the entry's 1-based position in the series list
	Index int
}

// Setting is one flag and its raw value, as written in the file or typed on
// the command line. File and Line locate it in the file; File is empty for a
// setting typed on the command line (see FromFlags)
type Setting struct {
	Key, Value string
	Line       int
	File       string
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

// Parse parses the contents of a series.yaml, name being the file's path, used
// in the error messages. It checks the shape and the keys; the values are only
// checked when an entry is resolved (see Resolve)
func Parse(data []byte, name string) (*File, error) {
	f := &File{Path: name}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %s", name, strings.TrimPrefix(err.Error(), "yaml: "))
	}
	f.doc = &doc
	// an empty file has no document, and so no series
	if len(doc.Content) == 0 || isNull(doc.Content[0]) {
		return f, nil
	}

	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, f.entryErr(root.Line, "the file must have the keys \"defaults\" and \"series\"", nil)
	}

	pairs, err := f.pairs(root, "")
	if err != nil {
		return nil, err
	}
	for _, p := range pairs {
		switch p.key.Value {
		case "defaults":
			if isNull(p.value) {
				continue
			}
			if p.value.Kind != yaml.MappingNode {
				return nil, f.entryErr(p.value.Line, `"defaults" must be a mapping of settings`, nil)
			}
			kv, err := f.pairs(p.value, "defaults")
			if err != nil {
				return nil, err
			}
			if f.Defaults, err = f.settingsOf(kv, "defaults"); err != nil {
				return nil, err
			}
		case "series":
			if isNull(p.value) {
				continue
			}
			if p.value.Kind != yaml.SequenceNode {
				return nil, f.entryErr(p.value.Line, `"series" must be a list`, nil)
			}
			for i, item := range p.value.Content {
				e, err := f.entry(item, i+1)
				if err != nil {
					return nil, err
				}
				f.Series = append(f.Series, e)
			}
		default:
			return nil, f.entryErr(p.key.Line, fmt.Sprintf(`unknown key %q (the file takes "defaults" and "series")`, p.key.Value), nil)
		}
	}

	return f, nil
}

// entry parses the index-th item of the series list, a URL or a map of a url
// and settings
func (f *File) entry(n *yaml.Node, index int) (Entry, error) {
	e := Entry{Line: n.Line, Index: index}

	switch n.Kind {
	case yaml.ScalarNode:
		e.URL = n.Value
	case yaml.MappingNode:
		pairs, err := f.pairs(n, fmt.Sprintf("series %d", index))
		if err != nil {
			return e, err
		}
		var rest []pair
		for _, p := range pairs {
			if p.key.Value != "url" {
				rest = append(rest, p)
				continue
			}
			if p.value.Kind != yaml.ScalarNode {
				return e, f.entryErr(p.value.Line, fmt.Sprintf("series %d: url must be a single value", index), nil)
			}
			e.URL = p.value.Value
		}
		if strings.TrimSpace(e.URL) == "" {
			return e, f.entryErr(n.Line, fmt.Sprintf("series %d has no url", index), nil)
		}
		if e.Settings, err = f.settingsOf(rest, fmt.Sprintf("series %d (%s)", index, e.URL)); err != nil {
			return e, err
		}
		return e, nil
	default:
		return e, f.entryErr(n.Line, fmt.Sprintf("series %d must be a URL or a map with a url", index), nil)
	}

	if strings.TrimSpace(e.URL) == "" {
		return e, f.entryErr(n.Line, fmt.Sprintf("series %d has no url", index), nil)
	}

	return e, nil
}

// pair is a key and its value in a mapping
type pair struct{ key, value *yaml.Node }

// pairs returns the pairs of a mapping, refusing a key given twice. where names
// the mapping in the message ("defaults", "series 3"), or is empty at the top
func (f *File) pairs(m *yaml.Node, where string) ([]pair, error) {
	var out []pair
	seen := map[string]bool{}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if k.Kind != yaml.ScalarNode {
			return nil, f.entryErr(k.Line, "keys must be names", nil)
		}
		if seen[k.Value] {
			msg := fmt.Sprintf("duplicate key %q", k.Value)
			if where != "" {
				msg += " in " + where
			}
			return nil, f.entryErr(k.Line, msg, nil)
		}
		seen[k.Value] = true
		out = append(out, pair{key: k, value: v})
	}

	return out, nil
}

// settingsOf turns the pairs of a mapping into settings. where names the
// mapping in the unknown-setting message, which tells the user the keys are
// the long flag names
func (f *File) settingsOf(pairs []pair, where string) ([]Setting, error) {
	var out []Setting
	for _, p := range pairs {
		k := p.key.Value
		if p.value.Kind != yaml.ScalarNode {
			return nil, f.entryErr(p.key.Line, fmt.Sprintf("setting %q must be a single value, not a list or a map", k), nil)
		}
		if !knownKey(k) {
			return nil, f.entryErr(p.key.Line, fmt.Sprintf("unknown setting %q in %s; the keys are the long flag names, see manga-downloader library --help", k, where), nil)
		}
		out = append(out, Setting{Key: k, Value: p.value.Value, Line: p.key.Line, File: f.Path})
	}

	return out, nil
}

// entryErr locates a problem in the file at line. msg is the whole message
// after the location, or empty when err says it
func (f *File) entryErr(line int, msg string, err error) *EntryError {
	return &EntryError{File: f.Path, Line: line, msg: msg, Err: err}
}

// isNull reports whether a node is an empty value, as in "defaults:" alone
func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}
