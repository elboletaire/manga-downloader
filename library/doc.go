// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elboletaire/manga-downloader/grabber"
	"go.yaml.in/yaml/v3"
)

// ErrChangedOnDisk is what Save returns when series.yaml changed since it was
// read, so nothing is written over the other change
var ErrChangedOnDisk = errors.New("series.yaml changed on disk since it was read")

// ErrUnreadable is what an edit or Save returns on a file that doesn't parse,
// so a file a person is fixing by hand is never rewritten
var ErrUnreadable = errors.New("series.yaml can't be parsed, so it can't be changed")

// Doc is a series.yaml held as its YAML document, so an edit keeps the file's
// comments, key order and values. Edits change the text in memory; Save writes
// it only when the file on disk is still the one read. A Doc is not safe for
// concurrent use.
type Doc struct {
	path   string
	raw    []byte // the text as it stands, edits included
	sum    [sha256.Size]byte
	exists bool
	file   *File // the parse of raw; nil when the file is unreadable
	err    error // why the file is unreadable, nil otherwise
}

// LoadDoc reads the series.yaml at path. A missing file is an empty Doc that
// Save creates. An unparsable one comes back with its *FileError and keeps its
// text, but every edit on it returns ErrUnreadable
func LoadDoc(path string) (*Doc, error) {
	raw, exists, err := readFile(path)
	if err != nil {
		return nil, err
	}

	d := &Doc{path: path, raw: raw, sum: sha256.Sum256(raw), exists: exists}
	f, err := Parse(raw, path)
	if err != nil {
		d.err = err
		return d, err
	}
	d.file = f

	return d, nil
}

// Path is the file's path, as it was given to LoadDoc
func (d *Doc) Path() string { return d.path }

// Exists reports whether the file existed when it was read or last saved
func (d *Doc) Exists() bool { return d.exists }

// File is the parse of the document as it stands, edits included; nil when the
// file is unreadable
func (d *Doc) File() *File { return d.file }

// Text is the document as it stands, edits included
func (d *Doc) Text() string { return string(d.raw) }

// Sum is the sha256 (hex) of the file as it was read or last saved
func (d *Doc) Sum() string { return hex.EncodeToString(d.sum[:]) }

// Changed reports whether the file on disk differs from the one read or last
// saved, by its existence or its contents
func (d *Doc) Changed() (bool, error) {
	raw, exists, err := readFile(d.path)
	if err != nil {
		return false, err
	}

	return exists != d.exists || sha256.Sum256(raw) != d.sum, nil
}

// SetDefault sets the default key to value, adding the defaults block when the
// file has none. The value is written as the key's type, and quoted when YAML
// would read it as another type
func (d *Doc) SetDefault(key, value string) error {
	if err := checkKey(key, false); err != nil {
		return err
	}

	return d.edit(func(top *yaml.Node) (bool, error) {
		setPair(block(top, "defaults", yaml.MappingNode, "!!map"), key, settingType(key), value)
		return true, nil
	})
}

// ClearDefault removes key from the defaults; a key that isn't there is no change
func (d *Doc) ClearDefault(key string) error {
	return d.edit(func(top *yaml.Node) (bool, error) {
		i := keyIndex(top, "defaults")
		if i < 0 || top.Content[i+1].Kind != yaml.MappingNode {
			return false, nil
		}

		return removePair(top.Content[i+1], key), nil
	})
}

// AddEntry appends url to the series list and returns its 0-based index
func (d *Doc) AddEntry(url string) (int, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return 0, errors.New("a series needs a URL")
	}

	err := d.edit(func(top *yaml.Node) (bool, error) {
		seq := block(top, "series", yaml.SequenceNode, "!!seq")
		seq.Content = append(seq.Content, scalar("!!str", url))
		return true, nil
	})
	if err != nil {
		return 0, err
	}

	return len(d.file.Series) - 1, nil
}

// SetEntryURL sets the URL of the entry at index i. A bare-URL entry stays
// bare, and a map keeps its settings
func (d *Doc) SetEntryURL(i int, url string) error {
	url = strings.TrimSpace(url)
	if url == "" {
		return errors.New("a series needs a URL")
	}

	return d.editEntry(i, func(item *yaml.Node) (bool, error) {
		if err := editableEntry(item); err != nil {
			return false, err
		}
		if item.Kind == yaml.ScalarNode {
			setScalar(item, "!!str", url)
			return true, nil
		}
		if j := keyIndex(item, "url"); j >= 0 {
			setScalar(item.Content[j+1], "!!str", url)
		} else {
			item.Content = append([]*yaml.Node{keyNode("url"), scalar("!!str", url)}, item.Content...)
		}

		return true, nil
	})
}

// RemoveEntry removes the entry at index i. Any entry can be removed, even one
// that is neither a URL nor a map
func (d *Doc) RemoveEntry(i int) error {
	if err := d.index(i); err != nil {
		return err
	}

	return d.edit(func(top *yaml.Node) (bool, error) {
		seq := block(top, "series", yaml.SequenceNode, "!!seq")
		seq.Content = slices.Delete(seq.Content, i, i+1)
		return true, nil
	})
}

// MoveEntry moves the entry at index from so that it ends at index to
func (d *Doc) MoveEntry(from, to int) error {
	if err := d.index(from); err != nil {
		return err
	}
	if err := d.index(to); err != nil {
		return err
	}

	return d.edit(func(top *yaml.Node) (bool, error) {
		if from == to {
			return false, nil
		}
		seq := block(top, "series", yaml.SequenceNode, "!!seq")
		item := seq.Content[from]
		seq.Content = slices.Delete(seq.Content, from, from+1)
		seq.Content = slices.Insert(seq.Content, to, item)
		return true, nil
	})
}

// SetEntryOption sets key to value on the entry at index i. A bare-URL entry
// becomes a map with its URL under "url" first, keeping its comments
func (d *Doc) SetEntryOption(i int, key, value string) error {
	if err := checkKey(key, true); err != nil {
		return err
	}

	return d.editEntry(i, func(item *yaml.Node) (bool, error) {
		if err := editableEntry(item); err != nil {
			return false, err
		}
		m, err := asMap(item)
		if err != nil {
			return false, err
		}
		setPair(m, key, settingType(key), value)

		return true, nil
	})
}

// ClearEntryOption removes the keys from the entry at index i. It removes any
// key the entry has, so one a refused or unknown key an entry error names can
// be removed too; "url" is set with SetEntryURL instead
func (d *Doc) ClearEntryOption(i int, keys ...string) error {
	if slices.Contains(keys, "url") {
		return errors.New("the URL is set with SetEntryURL, not cleared")
	}

	return d.editEntry(i, func(item *yaml.Node) (bool, error) {
		if err := editableEntry(item); err != nil {
			return false, err
		}
		if item.Kind != yaml.MappingNode {
			return false, nil
		}
		changed := false
		for _, key := range keys {
			changed = removePair(item, key) || changed
		}

		return changed, nil
	})
}

// Save writes the document over the file, when the file still matches the one
// read. A symlinked file is written through, so it stays a symlink; a new file
// gets mode 0600 and an existing one keeps its mode
func (d *Doc) Save() error {
	if d.err != nil {
		return ErrUnreadable
	}

	path := d.path
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	raw, exists, err := readFile(path)
	if err != nil {
		return err
	}
	if exists != d.exists || sha256.Sum256(raw) != d.sum {
		return ErrChangedOnDisk
	}

	mode := os.FileMode(0o600)
	if exists {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := writeFileAtomic(path, d.raw, mode); err != nil {
		return err
	}

	d.exists, d.sum = true, sha256.Sum256(d.raw)

	return nil
}

// index checks that i is a position in the series list of the file as it stands
func (d *Doc) index(i int) error {
	if d.err != nil {
		return ErrUnreadable
	}
	if i < 0 || i >= len(d.file.Series) {
		return fmt.Errorf("no series at index %d, the file has %d", i, len(d.file.Series))
	}

	return nil
}

// editEntry runs change on the entry at index i, as edit does for the document
func (d *Doc) editEntry(i int, change func(item *yaml.Node) (bool, error)) error {
	if err := d.index(i); err != nil {
		return err
	}

	return d.edit(func(top *yaml.Node) (bool, error) {
		return change(block(top, "series", yaml.SequenceNode, "!!seq").Content[i])
	})
}

// edit runs change on a fresh copy of the document and keeps the result only
// when it still parses as a file, so a refused edit leaves the document as it
// was. change reports whether it changed anything; when it didn't, nothing is kept
func (d *Doc) edit(change func(top *yaml.Node) (bool, error)) error {
	if d.err != nil {
		return ErrUnreadable
	}
	doc, err := decode(d.raw)
	if err != nil {
		return err
	}
	// a file of comments alone decodes to nothing, so its text is kept ahead
	// of the document, or its comments would be lost
	var head []byte
	if doc.Kind == 0 && len(d.raw) > 0 {
		head = bytes.Clone(d.raw)
		if !bytes.HasSuffix(head, []byte("\n")) {
			head = append(head, '\n')
		}
	}
	changed, err := change(topMapping(doc))
	if err != nil || !changed {
		return err
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	text := append(head, buf.Bytes()...)
	f, err := Parse(text, d.path)
	if err != nil {
		return fmt.Errorf("the edit refused, as the file would not parse: %w", err)
	}
	d.raw, d.file = text, f

	return nil
}

// checkKey refuses a key that can't be a setting, with the reason Parse gives
func checkKey(key string, entry bool) error {
	if msg := keyProblem(key, entry); msg != "" {
		return errors.New(msg)
	}

	return nil
}

// editableEntry refuses an entry that is neither a URL nor a map, or is aliased;
// such an entry can only be removed or moved
func editableEntry(item *yaml.Node) error {
	if aliased(item) || (item.Kind != yaml.ScalarNode && item.Kind != yaml.MappingNode) {
		return errors.New("this entry is neither a URL nor a map, so it can only be removed or moved")
	}

	return nil
}

// asMap returns the entry as a map. A bare URL becomes one, with the URL under
// "url" and the item's comments kept where they were
func asMap(item *yaml.Node) (*yaml.Node, error) {
	if item.Kind == yaml.MappingNode {
		return item, nil
	}
	url := strings.TrimSpace(item.Value)
	if isNull(item) || url == "" {
		return nil, errors.New("this entry has no URL, so set one first")
	}

	urlNode := scalar("!!str", url)
	urlNode.LineComment = item.LineComment
	*item = yaml.Node{
		Kind:        yaml.MappingNode,
		Tag:         "!!map",
		HeadComment: item.HeadComment,
		FootComment: item.FootComment,
		Content:     []*yaml.Node{keyNode("url"), urlNode},
	}

	return item, nil
}

// readFile returns the file's contents and whether it exists; a missing file
// is no error
func readFile(path string) ([]byte, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}

	return data, true, nil
}

// decode returns the document node of raw, which is empty for an empty file
func decode(raw []byte) (*yaml.Node, error) {
	var doc yaml.Node
	err := yaml.NewDecoder(bytes.NewReader(raw)).Decode(&doc)
	if errors.Is(err, io.EOF) {
		err = nil
	}

	return &doc, err
}

// topMapping returns the mapping a document holds, making one when the file is
// empty, null or only comments
func topMapping(doc *yaml.Node) *yaml.Node {
	if doc.Kind == 0 {
		doc.Kind = yaml.DocumentNode
	}
	if len(doc.Content) == 0 {
		doc.Content = []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}
	}
	root := doc.Content[0]
	if isNull(root) {
		root.Kind, root.Tag, root.Value, root.Style = yaml.MappingNode, "!!map", "", 0
	}

	return root
}

// block returns the value of key in the mapping m in block style, creating it
// when the key is missing or empty
func block(m *yaml.Node, key string, kind yaml.Kind, tag string) *yaml.Node {
	i := keyIndex(m, key)
	if i < 0 {
		v := &yaml.Node{Kind: kind, Tag: tag}
		m.Content = append(m.Content, keyNode(key), v)
		return v
	}

	v := m.Content[i+1]
	if isNull(v) {
		v.Kind, v.Tag, v.Value = kind, tag, ""
	}
	v.Style = 0

	return v
}

// keyIndex returns the position of key in the mapping m's content, or -1
func keyIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}

	return -1
}

// setPair sets key to value in the mapping m, adding the key when it's missing
func setPair(m *yaml.Node, key, typ, value string) {
	if i := keyIndex(m, key); i >= 0 {
		setScalar(m.Content[i+1], tagOf(typ), value)
		return
	}
	m.Content = append(m.Content, keyNode(key), scalar(tagOf(typ), value))
}

// removePair removes key and its value from the mapping m, and reports whether
// it was there
func removePair(m *yaml.Node, key string) bool {
	i := keyIndex(m, key)
	if i < 0 {
		return false
	}
	m.Content = slices.Delete(m.Content, i, i+2)

	return true
}

// setScalar makes n a scalar holding value, keeping its comments
func setScalar(n *yaml.Node, tag, value string) {
	s := scalar(tag, value)
	s.HeadComment, s.LineComment, s.FootComment = n.HeadComment, n.LineComment, n.FootComment
	*n = *s
}

// scalar is a new scalar node. Its tag is what the value should read as, so
// the encoder quotes a value that would read as another type
func scalar(tag, value string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value}
	// YAML 1.1 readers take these words as booleans, yaml.v3 as text, so the
	// text is quoted for both
	if tag == "!!str" && slices.Contains(yaml11Bools, value) {
		n.Style = yaml.DoubleQuotedStyle
	}

	return n
}

// yaml11Bools are the words YAML 1.1 reads as booleans, such as a language
// code "no"
var yaml11Bools = []string{"y", "Y", "yes", "Yes", "YES", "on", "On", "ON", "n", "N", "no", "No", "NO", "off", "Off", "OFF"}

// keyNode is a new mapping key
func keyNode(key string) *yaml.Node { return scalar("!!str", key) }

// tagOf is the YAML tag of a setting's value, from the setting's flag type
func tagOf(flagType string) string {
	switch flagType {
	case "bool":
		return "!!bool"
	case "int", "uint8":
		return "!!int"
	}

	return "!!str"
}

// settingType is the flag type of key, which decides the tag of its value
func settingType(key string) string {
	if f := flagSet(&grabber.Settings{}).Lookup(key); f != nil {
		return f.Value.Type()
	}

	return ""
}
