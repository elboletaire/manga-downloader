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
	"regexp"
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

// ErrNoURL is what an edit returns for a series without a URL
var ErrNoURL = errors.New("a series needs a URL")

// ErrNoEntry is what an edit returns for an index past the series list
var ErrNoEntry = errors.New("no series at that index")

// ErrNotEditable is what an entry that is neither a URL nor a map gets for an
// edit other than a removal or a move
var ErrNotEditable = errors.New("this entry is neither a URL nor a map, so it can only be removed or moved")

// ErrKey is what an edit returns for a key a library can't hold, refused or unknown
var ErrKey = errors.New("a library can't hold that setting")

// ErrNoValue is what a set returns for an empty value of a setting that can't be
// empty; clearing the key removes it
var ErrNoValue = errors.New("a setting needs a value; ClearDefault or ClearEntryOption removes it")

// ErrWouldNotParse is what an edit returns when its result would not parse, so
// the document is left as it was
var ErrWouldNotParse = errors.New("the edit was refused, as the file would not parse")

// Doc is a series.yaml held as its YAML document, so an edit keeps its comments,
// key order and values. Edits stay in memory until Save writes them; a Doc is
// not safe for concurrent use.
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

// Clone returns an independent copy of d, so an edit on the copy, validated and
// then dropped, leaves d as it was
func (d *Doc) Clone() *Doc {
	c := &Doc{path: d.path, raw: bytes.Clone(d.raw), sum: d.sum, exists: d.exists, err: d.err}
	if d.err == nil {
		f, err := Parse(c.raw, d.path)
		if err != nil {
			c.err = err
		}
		c.file = f
	}

	return c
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
	if err := checkSet(key, value, false); err != nil {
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
		return 0, ErrNoURL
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
		return ErrNoURL
	}

	return d.editEntry(i, func(item *yaml.Node) (bool, error) {
		if err := editableEntry(item); err != nil {
			return false, err
		}
		if item.Kind == yaml.ScalarNode {
			setScalar(item, scalar("!!str", url))
			return true, nil
		}
		if j := keyIndex(item, "url"); j >= 0 {
			setScalar(item.Content[j+1], scalar("!!str", url))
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
		keepFoot(seq.Content, i, i+1, 1, seq, false)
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
		keepFoot(seq.Content, from, from+1, 1, seq, true)
		item := seq.Content[from]
		seq.Content = slices.Delete(seq.Content, from, from+1)
		seq.Content = slices.Insert(seq.Content, to, item)
		return true, nil
	})
}

// SetEntryOption sets key to value on the entry at index i. A bare-URL entry
// becomes a map with its URL under "url" first, keeping its comments
func (d *Doc) SetEntryOption(i int, key, value string) error {
	if err := checkSet(key, value, true); err != nil {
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

// ClearEntryOption removes the keys from the entry at index i. Any key goes, so
// a refused or unknown key that an entry error names can be removed; "url" is
// set with SetEntryURL instead
func (d *Doc) ClearEntryOption(i int, keys ...string) error {
	if slices.Contains(keys, "url") {
		return fmt.Errorf("%w: the URL is set with SetEntryURL, not cleared", ErrKey)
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

// Save writes the document when the file still matches the one read, and
// nothing when no edit changed the text. A symlink stays a link (a dangling
// one gets its target created); a new file is 0600, an existing one keeps its mode
func (d *Doc) Save() error {
	if d.err != nil {
		return ErrUnreadable
	}

	path, err := savePath(d.path)
	if err != nil {
		return err
	}

	raw, exists, err := readFile(path)
	if err != nil {
		return err
	}
	if exists != d.exists || sha256.Sum256(raw) != d.sum {
		return ErrChangedOnDisk
	}
	if sha256.Sum256(d.raw) == d.sum {
		return nil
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
		return fmt.Errorf("%w: index %d, the file has %d", ErrNoEntry, i, len(d.file.Series))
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
	// a file with no content, only comments and markers, decodes to nothing that
	// holds them, so its comment lines are kept ahead of the document
	var head []byte
	if len(doc.Content) == 0 || isNull(doc.Content[0]) {
		head = commentLines(d.raw)
		doc.HeadComment, doc.FootComment = "", ""
	}
	top := topMapping(doc)
	changed, err := change(top)
	if err != nil || !changed {
		return err
	}
	settleEmpty(top)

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
		return fmt.Errorf("%w: %w", ErrWouldNotParse, err)
	}
	d.raw, d.file = text, f

	return nil
}

// checkSet refuses a key that can't be a setting, and an empty value unless "" is
// the setting's built-in default (language, scanlator, skip-pages, volumes), which
// an entry needs to override a default; it is written quoted
func checkSet(key, value string, entry bool) error {
	if msg := keyProblem(key, entry); msg != "" {
		return fmt.Errorf("%w: %s", ErrKey, msg)
	}
	if value == "" && !emptyByDefault(key) {
		return fmt.Errorf("%q: %w", key, ErrNoValue)
	}

	return nil
}

// emptyByDefault reports whether "" is the built-in default of the setting key
func emptyByDefault(key string) bool {
	f := flagSet(&grabber.Settings{}).Lookup(key)
	return f != nil && f.Value.Type() == "string" && f.DefValue == ""
}

// editableEntry refuses an entry that is neither a URL nor a map, or is aliased;
// such an entry can only be removed or moved
func editableEntry(item *yaml.Node) error {
	if aliased(item) || (item.Kind != yaml.ScalarNode && item.Kind != yaml.MappingNode) {
		return ErrNotEditable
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
		return nil, fmt.Errorf("%w; set one first", ErrNoURL)
	}

	urlNode := scalar("!!str", url)
	urlNode.LineComment = item.LineComment
	key := keyNode("url")
	// yaml.v3 writes a map's own foot comment out of place; its last key carries it
	key.FootComment = item.FootComment
	*item = yaml.Node{
		Kind:        yaml.MappingNode,
		Tag:         "!!map",
		HeadComment: item.HeadComment,
		Content:     []*yaml.Node{key, urlNode},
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

// maxLinks bounds the symlink chain Save follows, as the OS does
const maxLinks = 40

// savePath is the file Save writes: the one path names once its symbolic links
// are followed, a dangling link's target included
func savePath(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return resolved, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	return linkTarget(path)
}

// linkTarget follows the symlinks at path, a chain that may end at a missing file
func linkTarget(path string) (string, error) {
	for range maxLinks {
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return path, nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return path, nil
		}
		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = target
	}

	return "", fmt.Errorf("%s: too many symbolic links", path)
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

// commentLines returns the comment and blank lines of text, and the comment on
// a marker line ("--- # a", "~ # b"): the only lines a file with no content keeps
func commentLines(text []byte) []byte {
	var out []byte
	for _, line := range bytes.SplitAfter(text, []byte("\n")) {
		t := bytes.TrimSpace(line)
		switch {
		case len(line) == 0:
		case len(t) == 0 || t[0] == '#':
			out = append(out, t...)
			out = append(out, '\n')
		default:
			if i := bytes.IndexAny(t, " \t"); i > 0 {
				word, rest := string(t[:i]), bytes.TrimSpace(t[i:])
				if len(rest) > 0 && rest[0] == '#' && (word == "---" || word == "..." || word == "~" || strings.EqualFold(word, "null")) {
					out = append(out, rest...)
					out = append(out, '\n')
				}
			}
		}
	}

	return out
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
		// its comment lines are already kept ahead of the document
		root.Kind, root.Tag, root.Value, root.Style = yaml.MappingNode, "!!map", "", 0
		root.HeadComment, root.FootComment = "", ""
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
	unflow(v, m.Content[i])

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
func setPair(m *yaml.Node, key, flagType, value string) {
	if i := keyIndex(m, key); i >= 0 {
		setScalar(m.Content[i+1], valueNode(flagType, value))
		return
	}
	k := keyNode(key)
	if len(m.Content) > 0 {
		// trailing commented options stay trailing: the last key's foot moves down
		unflow(m, nil)
		last := tail(m, false)
		k.FootComment, last.FootComment = last.FootComment, ""
	}
	m.Content = append(m.Content, k, valueNode(flagType, value))
}

// removePair removes key and its value from the mapping m, and reports whether
// it was there
func removePair(m *yaml.Node, key string) bool {
	i := keyIndex(m, key)
	if i < 0 {
		return false
	}
	keepFoot(m.Content, i, i+2, 2, m, false)
	m.Content = slices.Delete(m.Content, i, i+2)

	return true
}

// keepFoot hands the feet of content[from:to] (width 1 for items, 2 for pairs) to
// the previous item, else the next, as feet: ahead of an item they'd read as its
// head. A moved map keeps its inner ones; a removal also keeps commented-out heads
func keepFoot(content []*yaml.Node, from, to, width int, owner *yaml.Node, own bool) {
	var lines []string
	for _, n := range content[from:to] {
		if own && n.Kind != yaml.ScalarNode {
			// a map's own foot is set by no parse; what follows it is on its last key
			lines = joinLines(lines, takeOne(n))
			continue
		}
		lines = takeFeet(n, lines, !own)
	}
	if len(lines) == 0 {
		return
	}
	text := strings.Join(lines, "\n")

	switch {
	case from > 0:
		putFoot(content[from-width], text, false)
	case to < len(content):
		putFoot(content[to], text, true)
	default:
		owner.FootComment = joinComments(owner.FootComment, text)
	}
}

// putFoot writes text as the foot of what trails n, opening any flow-style
// collection on the way, as a comment inside braces is written inside them. A
// comment ahead of the existing foot stays ahead of it
func putFoot(n *yaml.Node, text string, first bool) {
	t := tail(n, true)
	if first {
		t.FootComment = joinComments(text, t.FootComment)
	} else {
		t.FootComment = joinComments(t.FootComment, text)
	}
}

// tail is the node that carries the comment trailing n: n itself for a scalar,
// the last key of a map, the tail of a list's last item. opened also switches
// the collections on the way to block style
func tail(n *yaml.Node, opened bool) *yaml.Node {
	if len(n.Content) == 0 {
		return n
	}
	if opened {
		unflow(n, nil)
	}
	switch n.Kind {
	case yaml.MappingNode:
		return n.Content[len(n.Content)-2]
	case yaml.SequenceNode:
		return tail(n.Content[len(n.Content)-1], opened)
	}

	return n
}

// settleEmpty moves a key's line comment onto its value when that is an empty
// collection: it is written "{}" or "[]", which can't follow "key: # c" on its own line
func settleEmpty(n *yaml.Node) {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if (v.Kind == yaml.MappingNode || v.Kind == yaml.SequenceNode) && len(v.Content) == 0 && k.LineComment != "" {
				v.LineComment = strings.TrimSpace(k.LineComment + " " + v.LineComment)
				k.LineComment = ""
			}
		}
	}
	for _, c := range n.Content {
		settleEmpty(c)
	}
}

// unflow switches a collection to block style, the one way to do it: a block
// collection has no place for its own comments, so its foot goes to its tail
// and its line comment ("{url: x} # c") to anchor, else to its first value
func unflow(n, anchor *yaml.Node) {
	if n.Style&yaml.FlowStyle == 0 {
		return
	}
	n.Style &^= yaml.FlowStyle
	if t := tail(n, false); t != n && n.FootComment != "" {
		t.FootComment = joinComments(t.FootComment, n.FootComment)
		n.FootComment = ""
	}
	if n.LineComment == "" || (anchor == nil && len(n.Content) == 0) {
		return
	}
	if anchor == nil {
		anchor = n.Content[0]
		if n.Kind == yaml.MappingNode && len(n.Content) > 1 {
			anchor = n.Content[1]
		}
	}
	anchor.LineComment = strings.TrimSpace(anchor.LineComment + " " + n.LineComment)
	n.LineComment = ""
}

// takeFeet appends the foot comments in n's subtree to lines, and clears them;
// with heads it also takes the commented-out content of head comments
func takeFeet(n *yaml.Node, lines []string, heads bool) []string {
	if heads && n.HeadComment != "" {
		if kept := keptHead(n.HeadComment); kept != "" {
			lines = append(lines, kept)
		}
		n.HeadComment = ""
	}
	for _, c := range n.Content {
		lines = takeFeet(c, lines, heads)
	}

	return joinLines(lines, takeOne(n))
}

// bareURL matches a commented-out series written without its dash, with or
// without a note after the URL
var bareURL = regexp.MustCompile(`^https?://\S+(\s|$)`)

// commentedPair matches "key:" or "key: value", the text of a commented-out pair
var commentedPair = regexp.MustCompile(`^([A-Za-z0-9_-]+):(\s.*)?$`)

// keptHead returns a removed item's head comment without the prose directly above it:
// commented-out content ("- " items, library keys, URLs, lines indented under them)
// and prose further up are kept, as they aren't plainly about the item
func keptHead(head string) string {
	lines := strings.Split(head, "\n")
	content := make([]bool, len(lines))
	prev := false
	for i, l := range lines {
		raw := strings.TrimPrefix(strings.TrimSpace(l), "#")
		t := strings.TrimSpace(raw)
		// more than the conventional single space after the "#", or a tab
		indented := strings.HasPrefix(raw, "  ") || strings.HasPrefix(raw, "\t")
		switch {
		case strings.TrimSpace(l) == "":
			prev = false
		case t == "":
		case t == "-" || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "-\t") || bareURL.MatchString(t) || (indented && prev):
			content[i], prev = true, true
		default:
			m := commentedPair.FindStringSubmatch(t)
			if m != nil && (m[1] == "url" || m[1] == "series" || m[1] == "defaults" || knownKey(m[1])) {
				content[i], prev = true, true
			} else {
				prev = false
			}
		}
	}

	// the block directly above the item: lines after the last blank one, up to the
	// first content line from its end; a trailing blank line leaves nothing to drop
	drop := make([]bool, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		if content[i] || strings.TrimSpace(lines[i]) == "" {
			break
		}
		drop[i] = true
	}
	var kept []string
	for i, l := range lines {
		if !drop[i] {
			kept = append(kept, l)
		}
	}
	// blank edges say nothing once the prose is gone
	return strings.Trim(strings.Join(kept, "\n"), "\n")
}

// takeOne returns and clears n's foot comment
func takeOne(n *yaml.Node) string {
	f := n.FootComment
	n.FootComment = ""

	return f
}

// joinLines appends a comment block to lines when it isn't empty
func joinLines(lines []string, c string) []string {
	if c == "" {
		return lines
	}

	return append(lines, c)
}

// joinComments is a then b, one comment block per line
func joinComments(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}

	return a + "\n" + b
}

// setScalar makes n the scalar v, keeping n's comments
func setScalar(n, v *yaml.Node) {
	v.HeadComment, v.LineComment, v.FootComment = n.HeadComment, n.LineComment, n.FootComment
	*n = *v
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

// wholeNumber matches the whole numbers YAML reads as !!int, which the int
// settings take
var wholeNumber = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)

// valueNode is the scalar a setting's value is written as: a bool or int plain
// when the text reads as one, else text, which the encoder quotes where YAML
// would read it as another type
func valueNode(flagType, value string) *yaml.Node {
	switch {
	case flagType == "bool" && (value == "true" || value == "false"):
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: value}
	case (flagType == "int" || flagType == "uint8") && wholeNumber.MatchString(value):
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: value}
	}

	return scalar("!!str", value)
}

// keyNode is a new mapping key
func keyNode(key string) *yaml.Node { return scalar("!!str", key) }

// settingType is the flag type of key, which decides the type of its value
func settingType(key string) string {
	if f := flagSet(&grabber.Settings{}).Lookup(key); f != nil {
		return f.Value.Type()
	}

	return ""
}
