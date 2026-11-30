// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// docFixture is a series.yaml as a person writes it: comments, keys out of
// alphabetical order, a bare URL and a map entry
const docFixture = `# manga-downloader library: every series here is updated by ` + "`manga-downloader library`" + `.
# Edit by hand, or let the app do it.

# Settings every series takes
defaults:
  format: epub # the reader here takes epub
  language: en
  series-folder: true
  jpeg-quality: 85

# The series to update
series:
  # One Piece, read on mangadex
  - url: https://mangadex.org/title/1/one-piece
    volumes: auto
  - https://mangadex.org/title/2/horimiya
  # the sequel, in Spanish
  - url: https://example.com/series/3
    language: es
`

// docAt writes text to a series.yaml in a fresh folder and loads it as a Doc
func docAt(t *testing.T, text string) (*Doc, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "series.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := LoadDoc(path)
	if err != nil {
		t.Fatalf("LoadDoc: %v", err)
	}

	return d, path
}

// mustDo fails the test when err is set
func mustDo(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// wantText asserts the document's text is want
func wantText(t *testing.T, d *Doc, want string) {
	t.Helper()
	if got := d.Text(); got != want {
		t.Errorf("text =\n%s\nwant\n%s", got, want)
	}
}

// urls returns the URL of each entry of d's file, in order
func urls(d *Doc) []string {
	var out []string
	for _, e := range d.File().Series {
		out = append(out, e.URL)
	}

	return out
}

func TestDocKeepsCommentsAndKeyOrder(t *testing.T) {
	d, _ := docAt(t, docFixture)

	mustDo(t, d.SetDefault("format", "cbz"))
	mustDo(t, d.SetEntryOption(1, "language", "no"))
	mustDo(t, d.MoveEntry(2, 0))
	_, err := d.AddEntry("https://example.com/new")
	mustDo(t, err)

	// normalised: the blank line between the defaults and the series is lost,
	// and the bare URL became a map on its first option, keeping its place
	want := `# manga-downloader library: every series here is updated by ` + "`manga-downloader library`" + `.
# Edit by hand, or let the app do it.

# Settings every series takes
defaults:
  format: cbz # the reader here takes epub
  language: en
  series-folder: true
  jpeg-quality: 85
# The series to update
series:
  # the sequel, in Spanish
  - url: https://example.com/series/3
    language: es
  # One Piece, read on mangadex
  - url: https://mangadex.org/title/1/one-piece
    volumes: auto
  - url: https://mangadex.org/title/2/horimiya
    language: "no"
  - https://example.com/new
`
	wantText(t, d, want)
}

func TestDocSetDefaultAddsDefaultsBlock(t *testing.T) {
	d, _ := docAt(t, "series:\n  - https://a.example/x\n")
	mustDo(t, d.SetDefault("format", "epub"))
	wantText(t, d, "series:\n  - https://a.example/x\ndefaults:\n  format: epub\n")

	d, _ = docAt(t, "defaults:\nseries:\n  - https://a.example/x\n")
	mustDo(t, d.SetDefault("format", "epub"))
	wantText(t, d, "defaults:\n  format: epub\nseries:\n  - https://a.example/x\n")

	d, _ = docAt(t, "defaults: {}\n")
	mustDo(t, d.SetDefault("format", "epub"))
	wantText(t, d, "defaults:\n  format: epub\n")

	d, _ = docAt(t, "")
	mustDo(t, d.SetDefault("format", "epub"))
	wantText(t, d, "defaults:\n  format: epub\n")
}

func TestDocSetEntryOptionTurnsAURLIntoAMap(t *testing.T) {
	d, _ := docAt(t, "series:\n  # the one\n  - https://a.example/x # read at night\n  - https://b.example/y\n")
	mustDo(t, d.SetEntryOption(0, "language", "en"))
	wantText(t, d, "series:\n  # the one\n  - url: https://a.example/x # read at night\n    language: en\n  - https://b.example/y\n")

	mustDo(t, d.SetEntryOption(0, "language", "es"))
	if e := d.File().Series[0]; e.URL != "https://a.example/x" || len(e.Settings) != 1 || e.Settings[0].Value != "es" {
		t.Errorf("entry after a second option = %+v", e)
	}
}

func TestDocClearEntryOptionKeepsOtherKeys(t *testing.T) {
	d, _ := docAt(t, "series:\n  - url: https://a.example/x\n    language: en\n    volumes: auto\n")
	mustDo(t, d.ClearEntryOption(0, "language", "not-there"))
	wantText(t, d, "series:\n  - url: https://a.example/x\n    volumes: auto\n")

	mustDo(t, d.ClearEntryOption(0, "volumes"))
	wantText(t, d, "series:\n  - url: https://a.example/x\n")

	// clearing what isn't there changes nothing
	mustDo(t, d.ClearEntryOption(0, "volumes"))
	wantText(t, d, "series:\n  - url: https://a.example/x\n")

	if err := d.ClearEntryOption(0, "url"); err == nil {
		t.Error("clearing the url succeeded")
	}
}

func TestDocAddMoveRemoveEntry(t *testing.T) {
	d, _ := docAt(t, "series:\n  - https://a.example/1\n  - https://a.example/2\n  - https://a.example/3\n")

	i, err := d.AddEntry("https://a.example/4")
	mustDo(t, err)
	if i != 3 {
		t.Errorf("AddEntry index = %d, want 3", i)
	}

	mustDo(t, d.MoveEntry(0, 2))
	if got, want := urls(d), []string{"https://a.example/2", "https://a.example/3", "https://a.example/1", "https://a.example/4"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after move urls = %v, want %v", got, want)
	}

	mustDo(t, d.RemoveEntry(1))
	if got, want := urls(d), []string{"https://a.example/2", "https://a.example/1", "https://a.example/4"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after remove urls = %v, want %v", got, want)
	}

	mustDo(t, d.RemoveEntry(0))
	mustDo(t, d.RemoveEntry(0))
	mustDo(t, d.RemoveEntry(0))
	wantText(t, d, "series: []\n")
	if len(d.File().Series) != 0 {
		t.Errorf("series = %+v, want none", d.File().Series)
	}
}

func TestDocClearLastDefaultLeavesValidFile(t *testing.T) {
	d, _ := docAt(t, "defaults:\n  format: epub\nseries:\n  - https://a.example/x\n")
	mustDo(t, d.ClearDefault("format"))
	wantText(t, d, "defaults: {}\nseries:\n  - https://a.example/x\n")
	if len(d.File().Defaults) != 0 {
		t.Errorf("defaults = %+v, want none", d.File().Defaults)
	}

	// a key that isn't there is no change at all
	mustDo(t, d.ClearDefault("format"))
	wantText(t, d, "defaults: {}\nseries:\n  - https://a.example/x\n")
}

func TestDocQuotesValuesThatWouldChangeType(t *testing.T) {
	d, _ := docAt(t, "series:\n  - https://a.example/x\n")
	mustDo(t, d.SetEntryOption(0, "language", "no"))
	mustDo(t, d.SetEntryOption(0, "filename-template", "{{.Series}} {{.Number}}"))
	mustDo(t, d.SetEntryOption(0, "volumes", "1-7/8-16"))
	wantText(t, d, "series:\n  - url: https://a.example/x\n    language: \"no\"\n    filename-template: '{{.Series}} {{.Number}}'\n    volumes: 1-7/8-16\n")

	// each value must come back as the same text when the file is parsed again
	for _, value := range []string{
		"no", "yes", "On", "off", "null", "~", "90", "1.5", "true",
		"a: b", "c #d", "*x", "&x", "!x", "-x", "[x]", "{x}", "{{.Series}}", "'q'", `"dq"`, "x\ny",
	} {
		d, _ := docAt(t, "series:\n  - https://a.example/x\n")
		mustDo(t, d.SetEntryOption(0, "filename-template", value))
		e := d.File().Series[0]
		if e.Err != nil || len(e.Settings) != 1 || e.Settings[0].Value != value {
			t.Errorf("value %q came back as %+v (err %v)", value, e.Settings, e.Err)
		}
	}

	d, _ = docAt(t, "series:\n  - https://a.example/x\n")
	for _, key := range []string{"format", "jpeg-quality", "output-dir", "compress"} {
		if err := d.SetEntryOption(0, key, ""); !errors.Is(err, ErrNoValue) {
			t.Errorf("%s: empty value error = %v, want ErrNoValue", key, err)
		}
	}

	// an int-typed setting keeps its value too
	d, _ = docAt(t, "defaults:\n  jpeg-quality: 80\n")
	mustDo(t, d.SetDefault("jpeg-quality", "90"))
	wantText(t, d, "defaults:\n  jpeg-quality: 90\n")
}

func TestDocRoundTripParsesTheSame(t *testing.T) {
	d, _ := docAt(t, docFixture)
	steps := []func() error{
		func() error { return d.SetDefault("format", "cbz") },
		func() error { return d.SetDefault("browser-visible", "false") },
		func() error { return d.SetEntryOption(1, "language", "no") },
		func() error { return d.SetEntryOption(0, "filename-template", "{{.Series}}") },
		func() error { return d.ClearEntryOption(2, "language") },
		func() error { return d.MoveEntry(2, 0) },
		func() error { _, err := d.AddEntry("https://example.com/new"); return err },
		func() error { return d.SetEntryURL(3, "https://example.com/changed") },
		func() error { return d.RemoveEntry(1) },
		func() error { return d.ClearDefault("format") },
		func() error { return d.ClearDefault("browser-visible") },
	}
	for n, step := range steps {
		mustDo(t, step())
		parsed, err := Parse([]byte(d.Text()), d.Path())
		if err != nil {
			t.Fatalf("step %d: the text no longer parses: %v", n, err)
		}
		if !reflect.DeepEqual(parsed, d.File()) {
			t.Fatalf("step %d: File() differs from parsing Text()\nFile: %+v\nparsed: %+v", n, d.File(), parsed)
		}
	}
}

func TestDocRefusedAndUnknownKeysLeaveItUntouched(t *testing.T) {
	d, _ := docAt(t, docFixture)
	before := d.Text()

	for _, c := range []struct {
		name string
		err  func() error
		want string
	}{
		{"refused default", func() error { return d.SetDefault("bundle", "true") }, refusedReason(t, "bundle")},
		{"range key", func() error { return d.SetEntryOption(0, "range", "1-3") }, refusedReason(t, "range")},
		{"skip-existing on an entry", func() error { return d.SetEntryOption(0, "skip-existing", "false") }, refusedReason(t, "skip-existing")},
		{"browser-visible on an entry", func() error { return d.SetEntryOption(0, "browser-visible", "true") }, refusedReason(t, "browser-visible")},
		{"unknown default", func() error { return d.SetDefault("formt", "epub") }, `unknown setting "formt"; the settings are the command line's long flag names`},
		{"unknown entry option", func() error { return d.SetEntryOption(0, "l", "en") }, `unknown setting "l"; the settings are the command line's long flag names`},
		{"url as an option", func() error { return d.SetEntryOption(0, "url", "https://x.example") }, `unknown setting "url"; the settings are the command line's long flag names`},
	} {
		err := c.err()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error = %v, want it to contain %q", c.name, err, c.want)
		}
		if d.Text() != before {
			t.Fatalf("%s changed the document", c.name)
		}
	}
}

// refusedReason is the reason the package refuses key on an entry, asserted
// to exist so a test can't pass on an empty reason
func refusedReason(t *testing.T, key string) string {
	t.Helper()
	reason, ok := RejectedReason(key)
	if !ok {
		t.Fatalf("%s is not refused", key)
	}

	return reason
}

func TestDocOutOfRangeIndicesAreErrors(t *testing.T) {
	d, _ := docAt(t, docFixture)
	before := d.Text()

	for name, err := range map[string]error{
		"SetEntryURL past the end": d.SetEntryURL(3, "https://x.example"),
		"SetEntryOption negative":  d.SetEntryOption(-1, "language", "en"),
		"ClearEntryOption past":    d.ClearEntryOption(9, "language"),
		"RemoveEntry past":         d.RemoveEntry(3),
		"MoveEntry from past":      d.MoveEntry(3, 0),
		"MoveEntry to negative":    d.MoveEntry(0, -1),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if d.Text() != before {
		t.Error("an out-of-range edit changed the document")
	}
}

func TestDocAliasEntryOnlyRemovesAndMoves(t *testing.T) {
	d, _ := docAt(t, "series:\n  - &a https://a.example/x\n  - https://b.example/y\n")
	if e := d.File().Series[0]; e.Err == nil {
		t.Fatal("an anchored entry is not an entry error")
	}

	if err := d.SetEntryURL(0, "https://c.example"); err == nil {
		t.Error("SetEntryURL on an anchored entry succeeded")
	}
	if err := d.SetEntryOption(0, "language", "en"); err == nil {
		t.Error("SetEntryOption on an anchored entry succeeded")
	}
	mustDo(t, d.MoveEntry(0, 1))
	mustDo(t, d.RemoveEntry(0))
	wantText(t, d, "series:\n  - &a https://a.example/x\n")
}

func TestDocCommentOnlyFileKeepsItsComments(t *testing.T) {
	d, _ := docAt(t, "# nothing yet\n")
	mustDo(t, d.SetDefault("format", "epub"))
	wantText(t, d, "# nothing yet\ndefaults:\n  format: epub\n")
}

func TestLoadDocUnreadableKeepsTextAndHash(t *testing.T) {
	text := "series:\n  - url: [unclosed\n"
	path := filepath.Join(t.TempDir(), "series.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	d, err := LoadDoc(path)
	var fe *FileError
	if !errors.As(err, &fe) {
		t.Fatalf("LoadDoc error = %v, want a FileError", err)
	}
	if d == nil {
		t.Fatal("LoadDoc returned no Doc for an unparsable file")
	}
	if d.Text() != text {
		t.Errorf("Text = %q, want %q", d.Text(), text)
	}
	sum := sha256.Sum256([]byte(text))
	if d.Sum() != hex.EncodeToString(sum[:]) {
		t.Errorf("Sum = %s, want the file's sha256", d.Sum())
	}
	if d.File() != nil || !d.Exists() {
		t.Errorf("File = %v, Exists = %v", d.File(), d.Exists())
	}

	if err := d.SetDefault("format", "epub"); !errors.Is(err, ErrUnreadable) {
		t.Errorf("SetDefault error = %v, want ErrUnreadable", err)
	}
	if _, err := d.AddEntry("https://a.example/x"); !errors.Is(err, ErrUnreadable) {
		t.Errorf("AddEntry error = %v, want ErrUnreadable", err)
	}
	if err := d.Save(); !errors.Is(err, ErrUnreadable) {
		t.Errorf("Save error = %v, want ErrUnreadable", err)
	}
	if got, _ := os.ReadFile(path); string(got) != text {
		t.Error("Save rewrote an unparsable file")
	}
}

func TestDocSaveRefusesAFileChangedOnDisk(t *testing.T) {
	d, path := docAt(t, docFixture)
	mustDo(t, d.SetDefault("format", "cbz"))

	external := "series:\n  - https://other.example/z\n"
	if err := os.WriteFile(path, []byte(external), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := d.Changed()
	mustDo(t, err)
	if !changed {
		t.Error("Changed = false after an outside write")
	}

	if err := d.Save(); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("Save error = %v, want ErrChangedOnDisk", err)
	}
	if got, _ := os.ReadFile(path); string(got) != external {
		t.Errorf("Save wrote over the outside change: %q", got)
	}

	// a file that was missing at load and appeared since is a change too
	missing := filepath.Join(t.TempDir(), "series.yaml")
	d, err = LoadDoc(missing)
	mustDo(t, err)
	mustDo(t, d.SetDefault("format", "epub"))
	if err := os.WriteFile(missing, []byte("series: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.Save(); !errors.Is(err, ErrChangedOnDisk) {
		t.Errorf("Save of a file created since load = %v, want ErrChangedOnDisk", err)
	}
}

func TestDocSaveIsAtomicAndKeepsTheMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not kept on Windows")
	}
	d, path := docAt(t, docFixture)
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	d, err := LoadDoc(path)
	mustDo(t, err)
	mustDo(t, d.SetDefault("format", "cbz"))
	mustDo(t, d.Save())

	info, err := os.Stat(path)
	mustDo(t, err)
	if info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, want 0640 kept", info.Mode().Perm())
	}
	// the temp file is renamed over the old one, and nothing is left behind
	entries, err := os.ReadDir(filepath.Dir(path))
	mustDo(t, err)
	if len(entries) != 1 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("folder holds %v, want only series.yaml", names)
	}
}

func TestDocSaveCreatesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library", "series.yaml")
	d, err := LoadDoc(path)
	mustDo(t, err)
	if d.Exists() {
		t.Fatal("a missing file reports Exists")
	}
	if d.File() == nil || len(d.File().Series) != 0 {
		t.Fatalf("a missing file's File = %+v, want an empty one", d.File())
	}

	_, err = d.AddEntry("https://a.example/x")
	mustDo(t, err)
	mustDo(t, d.Save())

	got, err := os.ReadFile(path)
	mustDo(t, err)
	if string(got) != "series:\n  - https://a.example/x\n" {
		t.Errorf("created file = %q", got)
	}
	if !d.Exists() {
		t.Error("Exists is false after Save")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		mustDo(t, err)
		if info.Mode().Perm() != 0o600 {
			t.Errorf("new file mode = %v, want 0600", info.Mode().Perm())
		}
	}
}

func TestDocSecondSaveSucceeds(t *testing.T) {
	d, path := docAt(t, docFixture)
	mustDo(t, d.SetDefault("format", "cbz"))
	mustDo(t, d.Save())

	mustDo(t, d.SetEntryOption(0, "language", "en"))
	mustDo(t, d.Save())

	changed, err := d.Changed()
	mustDo(t, err)
	if changed {
		t.Error("Changed = true right after Save")
	}

	// a later change outside is seen again
	if err := os.WriteFile(path, []byte("series: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.Save(); !errors.Is(err, ErrChangedOnDisk) {
		t.Errorf("Save after an outside change = %v, want ErrChangedOnDisk", err)
	}
}

func TestDocSymlinkStaysASymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir := t.TempDir()
	real := filepath.Join(dir, "real.yaml")
	if err := os.WriteFile(real, []byte(docFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "series.yaml")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}

	d, err := LoadDoc(link)
	mustDo(t, err)
	mustDo(t, d.SetDefault("format", "cbz"))
	mustDo(t, d.Save())

	info, err := os.Lstat(link)
	mustDo(t, err)
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("series.yaml is no longer a symlink")
	}
	got, err := os.ReadFile(real)
	mustDo(t, err)
	if !strings.Contains(string(got), "format: cbz") {
		t.Errorf("the target was not written:\n%s", got)
	}
}

// countComments counts the lines of text that hold a comment
func countComments(text string) int {
	n := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "#") {
			n++
		}
	}

	return n
}

func TestDocKeepsCommentsThatFollowAnEntry(t *testing.T) {
	for _, c := range []struct {
		name, text, want string
		edit             func(d *Doc) error
	}{
		{
			name: "remove the entry above a paused line",
			text: "series:\n  - https://a/1\n  - https://a/2\n  # - https://a/3 paused\n",
			want: "series:\n  - https://a/1\n  # - https://a/3 paused\n",
			edit: func(d *Doc) error { return d.RemoveEntry(1) },
		},
		{
			name: "remove the first entry above a commented-out line",
			text: "series:\n  - https://a/1\n  # - https://a/old\n\n  - https://a/2\n",
			// the comment stays a foot, written after the next entry, so removing
			// that entry later hands it on instead of deleting it
			want: "series:\n  - https://a/2\n  # - https://a/old\n",
			edit: func(d *Doc) error { return d.RemoveEntry(0) },
		},
		{
			name: "remove the only entry",
			text: "series:\n  - https://a/1\n  # - https://a/3 paused\n",
			want: "series: []\n# - https://a/3 paused\n",
			edit: func(d *Doc) error { return d.RemoveEntry(0) },
		},
		{
			name: "move the entry above a paused line",
			text: "series:\n  - https://a/1\n  - https://a/2\n  # - https://a/3 paused\n",
			want: "series:\n  - https://a/2\n  - https://a/1\n  # - https://a/3 paused\n",
			edit: func(d *Doc) error { return d.MoveEntry(1, 0) },
		},
		{
			name: "clear the last default above a commented-out default",
			text: "defaults:\n  format: epub\n  # language: es\n",
			want: "defaults: {}\n# language: es\n",
			edit: func(d *Doc) error { return d.ClearDefault("format") },
		},
		{
			name: "clear an entry option above a commented-out option",
			text: "series:\n  - url: https://a/1\n    format: epub\n    # language: es\n",
			want: "series:\n  - url: https://a/1\n    # language: es\n",
			edit: func(d *Doc) error { return d.ClearEntryOption(0, "format") },
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := docAt(t, c.text)
			mustDo(t, c.edit(d))
			wantText(t, d, c.want)
		})
	}
}

func TestDocRepeatedEditsKeepEveryCommentLine(t *testing.T) {
	// comments in every position: above a key, on a line, after an entry, on an
	// empty-looking entry gap, and in the defaults
	d, _ := docAt(t, "# top\ndefaults:\n  format: epub\n  # language: es\nseries:\n  # first\n  - https://a/1 # line\n  # - https://a/2 paused\n  - https://a/3\n  # - https://a/4 paused\n")
	paused := []string{"# top", "# language: es", "# - https://a/2 paused", "# - https://a/4 paused"}

	steps := []struct {
		name string
		loss int // comment lines the step may remove: a removed entry's head and line comments
		edit func() error
	}{
		{"move 1 to 0", 0, func() error { return d.MoveEntry(1, 0) }},
		{"add", 0, func() error { _, err := d.AddEntry("https://a/5"); return err }},
		{"move 2 to 0", 0, func() error { return d.MoveEntry(2, 0) }},
		{"remove 2", 2, func() error { return d.RemoveEntry(2) }},
		{"clear format", 0, func() error { return d.ClearDefault("format") }},
		{"set format", 0, func() error { return d.SetDefault("format", "cbz") }},
		{"set option", 0, func() error { return d.SetEntryOption(0, "language", "en") }},
		{"clear option", 0, func() error { return d.ClearEntryOption(0, "language") }},
		{"remove 0", 0, func() error { return d.RemoveEntry(0) }},
	}
	for _, s := range steps {
		before := countComments(d.Text())
		mustDo(t, s.edit())
		if after := countComments(d.Text()); after != before-s.loss {
			t.Errorf("%s: %d comment lines, want %d\n%s", s.name, after, before-s.loss, d.Text())
		}
		for _, p := range paused {
			if !strings.Contains(d.Text(), p) {
				t.Fatalf("%s lost %q:\n%s", s.name, p, d.Text())
			}
		}
	}
}

func TestDocTypedValuesWriteNoTag(t *testing.T) {
	values := []string{
		"true", "false", "yes", "no", "y", "1", "0", "90", "08", "-3", "1.5",
		"abc", "x: y", " #c", "null", "~", "{{.Series}}", "*x", "&x", "!x", "-x", "[x]",
	}
	for _, key := range Keys() {
		for _, value := range values {
			d, _ := docAt(t, "")
			mustDo(t, d.SetDefault(key.Name, value))
			if strings.Contains(d.Text(), "!!") {
				t.Fatalf("%s = %q writes a tag:\n%s", key.Name, value, d.Text())
			}
			f, err := Parse([]byte(d.Text()), d.Path())
			if err != nil || len(f.Defaults) != 1 || f.Defaults[0].Value != value {
				t.Fatalf("%s = %q reads back as %+v (err %v)", key.Name, value, f.Defaults, err)
			}
		}
	}
}

func TestDocEditErrorsMatchSentinels(t *testing.T) {
	d, _ := docAt(t, "series:\n  - &a https://a/1\n  - ~\n")

	for name, c := range map[string]struct {
		err  error
		want error
	}{
		"refused key":     {d.SetDefault("bundle", "true"), ErrKey},
		"unknown key":     {d.SetEntryOption(0, "formt", "epub"), ErrKey},
		"empty value":     {d.SetDefault("format", ""), ErrNoValue},
		"empty url":       {d.SetEntryURL(0, "  "), ErrNoURL},
		"add without url": {func() error { _, err := d.AddEntry(""); return err }(), ErrNoURL},
		"index past end":  {d.SetEntryOption(9, "language", "en"), ErrNoEntry},
		"anchored entry":  {d.SetEntryURL(0, "https://b.example"), ErrNotEditable},
		"option, no url":  {d.SetEntryOption(1, "language", "en"), ErrNoURL},
	} {
		if !errors.Is(c.err, c.want) {
			t.Errorf("%s: error = %v, want %v", name, c.err, c.want)
		}
	}
}

func TestDocRefusesAnEditThatWouldNotParse(t *testing.T) {
	// the anchor and its alias trade places, or the anchor goes: either way the
	// alias is left without an anchor the file can read
	for name, edit := range map[string]func(d *Doc) error{
		"move the anchor after its alias": func(d *Doc) error { return d.MoveEntry(0, 1) },
		"remove the anchor":               func(d *Doc) error { return d.RemoveEntry(0) },
	} {
		d, _ := docAt(t, "series:\n  - &a https://a/1\n  - *a\n")
		before := d.Text()
		if err := edit(d); !errors.Is(err, ErrWouldNotParse) {
			t.Errorf("%s: error = %v, want ErrWouldNotParse", name, err)
		}
		if d.Text() != before {
			t.Errorf("%s changed the document:\n%s", name, d.Text())
		}
	}
}

func TestDocSaveWithoutEditsWritesNothing(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "series.yaml")
	d, err := LoadDoc(missing)
	mustDo(t, err)
	mustDo(t, d.Save())
	if _, err := os.Stat(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a bare Save created the missing file: %v", err)
	}

	d, path := docAt(t, docFixture)
	before, err := os.Stat(path)
	mustDo(t, err)
	mustDo(t, d.ClearDefault("not-set"))
	mustDo(t, d.Save())
	after, err := os.Stat(path)
	mustDo(t, err)
	if !os.SameFile(before, after) {
		t.Error("a Save with no change replaced the file")
	}

	if err := os.WriteFile(path, []byte("series: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.Save(); !errors.Is(err, ErrChangedOnDisk) {
		t.Errorf("Save with no edit after an outside change = %v, want ErrChangedOnDisk", err)
	}
}

func TestDocDanglingSymlinkStaysALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir := t.TempDir()
	link := filepath.Join(dir, "series.yaml")
	if err := os.Symlink("library/missing.yaml", link); err != nil {
		t.Fatal(err)
	}

	d, err := LoadDoc(link)
	mustDo(t, err)
	if d.Exists() {
		t.Fatal("a dangling link reports its file as existing")
	}
	mustDo(t, d.SetDefault("format", "epub"))
	mustDo(t, d.Save())

	info, err := os.Lstat(link)
	mustDo(t, err)
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced by a regular file")
	}
	got, err := os.ReadFile(filepath.Join(dir, "library", "missing.yaml"))
	mustDo(t, err)
	if string(got) != "defaults:\n  format: epub\n" {
		t.Errorf("the target = %q", got)
	}
}

func TestDocCloneIsIndependent(t *testing.T) {
	d, path := docAt(t, docFixture)
	c := d.Clone()

	mustDo(t, c.SetDefault("format", "cbz"))
	mustDo(t, c.RemoveEntry(0))
	if d.Text() != docFixture {
		t.Error("editing the clone changed the original")
	}

	cloned := c.Text()
	mustDo(t, d.SetEntryOption(0, "language", "no"))
	if c.Text() != cloned {
		t.Error("editing the original changed the clone")
	}

	// a clone saves to the same path, with its own changes
	mustDo(t, c.Save())
	got, err := os.ReadFile(path)
	mustDo(t, err)
	if !strings.Contains(string(got), "format: cbz") {
		t.Errorf("the clone's save did not write its change:\n%s", got)
	}
}

func TestDocKeepsCommentsBeforeAnEmptyDocumentMarker(t *testing.T) {
	d, _ := docAt(t, "# a\n---\n# b\n")
	mustDo(t, d.SetDefault("format", "epub"))
	wantText(t, d, "# a\n# b\ndefaults:\n  format: epub\n")
}

func TestDocEmptyValueOverridesATextDefault(t *testing.T) {
	// skip-pages has no "none" spelling, so "" is how an entry drops a default
	d, _ := docAt(t, "defaults:\n  skip-pages: 2\n  language: es\nseries:\n  - https://a.example/x\n")
	for _, key := range []string{"skip-pages", "language", "scanlator", "volumes"} {
		mustDo(t, d.SetEntryOption(0, key, ""))
	}
	mustDo(t, d.SetDefault("scanlator", ""))
	want := "defaults:\n  skip-pages: 2\n  language: es\n  scanlator: \"\"\nseries:\n  - url: https://a.example/x\n    skip-pages: \"\"\n    language: \"\"\n    scanlator: \"\"\n    volumes: \"\"\n"
	wantText(t, d, want)
	for _, s := range d.File().Series[0].Settings {
		if s.Value != "" {
			t.Errorf("%s reads back as %q", s.Key, s.Value)
		}
	}
}

func TestDocKeepsMarkerLineComments(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"null marker", "~ # nothing yet\n", "# nothing yet\ndefaults:\n  format: epub\n"},
		{"document marker", "--- # library\n", "# library\ndefaults:\n  format: epub\n"},
		{"crlf comments", "# a\r\n# b\r\n", "# a\n# b\ndefaults:\n  format: epub\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := docAt(t, c.text)
			mustDo(t, d.SetDefault("format", "epub"))
			wantText(t, d, c.want)
			mustDo(t, d.SetDefault("language", "en"))
			wantText(t, d, strings.Replace(c.want, "epub\n", "epub\n  language: en\n", 1))
		})
	}
}

func TestDocAppendedOptionKeepsTrailingCommentTrailing(t *testing.T) {
	d, _ := docAt(t, "series:\n  - url: https://a/1\n    format: epub\n    # language: es\n  - https://b/2\n")
	mustDo(t, d.SetEntryOption(0, "volumes", "auto"))
	wantText(t, d, "series:\n  - url: https://a/1\n    format: epub\n    volumes: auto\n    # language: es\n  - https://b/2\n")

	d, _ = docAt(t, "defaults:\n  format: epub\n  # language: es\n")
	mustDo(t, d.SetDefault("jpeg-quality", "80"))
	wantText(t, d, "defaults:\n  format: epub\n  jpeg-quality: 80\n  # language: es\n")
}

func TestDocBlankLineAfterACommentAttachesItToTheNextItem(t *testing.T) {
	// yaml.v3's own attachment: a comment, then a blank line, then an item is that
	// item's foot comment, so it is written below b, even before any edit
	d, _ := docAt(t, "series:\n  - url: https://a/1\n  # paused a\n\n  - https://b/2\n  - https://c/3\n")
	mustDo(t, d.MoveEntry(0, 2))
	wantText(t, d, "series:\n  - https://b/2\n  # paused a\n\n  - https://c/3\n  - url: https://a/1\n")
}

// commentsIn returns the comment of every line of text that has one, in order
func commentsIn(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			out = append(out, strings.TrimSpace(line[i:]))
		}
	}

	return out
}

// unindentComments drops the indent of the lines that are only a comment
func unindentComments(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if t := strings.TrimLeft(line, " "); strings.HasPrefix(t, "#") {
			lines[i] = t
		}
	}

	return strings.Join(lines, "\n")
}

// sortedCopy returns s sorted, leaving s as it was
func sortedCopy(s []string) []string {
	s = slices.Clone(s)
	slices.Sort(s)

	return s
}

// lineOf is the index of the first line of text that contains s, or -1
func lineOf(text, s string) int {
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(line, s) {
			return i
		}
	}

	return -1
}

func TestDocTrailingCommentsStayWhereTheyWere(t *testing.T) {
	// what can follow the series list: another key, a comment block, nothing
	tails := map[string]string{
		"key":     "defaults:\n  format: epub\n",
		"comment": "\n# block one\n",
		"nothing": "",
	}
	for _, c := range []struct {
		name, series string
		edit         func(d *Doc) error
		want         string // the series list as written after the edit, "" to skip
	}{
		{"remove a map before a paused line", "  - url: https://a/1\n  - url: https://b/2\n  # paused\n",
			func(d *Doc) error { return d.RemoveEntry(1) }, "  - url: https://a/1\n    # paused\n"},
		{"remove a bare entry after a map", "  - url: https://b/2\n    language: es\n  - https://c/3\n  # paused\n",
			func(d *Doc) error { return d.RemoveEntry(1) }, "  - url: https://b/2\n    language: es\n    # paused\n"},
		{"remove the first map above a paused line", "  - url: https://b/2\n    language: es\n  # paused\n  - https://c/3\n",
			func(d *Doc) error { return d.RemoveEntry(0) }, "  # paused\n  - https://c/3\n"},
		{"remove the only map", "  - url: https://b/2\n    language: es\n  # paused\n",
			func(d *Doc) error { return d.RemoveEntry(0) }, ""},
		{"move a bare entry past a map", "  - url: https://b/2\n    language: es\n  - url: https://c/3\n    format: pdf\n  - https://d/4\n  # paused: https://d/4\n",
			func(d *Doc) error { return d.MoveEntry(2, 0) }, ""},
		{"move a map entry before a paused line", "  - https://b/2\n  - url: https://c/3\n    format: pdf\n  # paused: https://d/4\n",
			func(d *Doc) error { return d.MoveEntry(1, 0) }, ""},
		{"remove a map after a map", "  - url: https://b/2\n    language: es\n  - url: https://c/3\n    format: pdf\n  # paused: https://d/4\n",
			func(d *Doc) error { return d.RemoveEntry(1) }, ""},
		{"set an option on a bare entry", "  - https://a/1\n  # paused\n",
			func(d *Doc) error { return d.SetEntryOption(0, "language", "en") }, "  - url: https://a/1\n    language: en\n    # paused\n"},
		{"set an option on a bare entry before a map", "  - https://a/1\n  # A foot\n  - url: https://b/2\n    format: pdf\n",
			func(d *Doc) error { return d.SetEntryOption(0, "language", "ca") }, ""},
		{"clear the option again", "  - https://a/1\n  # A foot\n  - url: https://b/2\n    format: pdf\n",
			func(d *Doc) error {
				if err := d.SetEntryOption(0, "language", "ca"); err != nil {
					return err
				}
				return d.ClearEntryOption(0, "language")
			}, ""},
		{"remove the last of two maps", "  - url: https://b/2\n  - https://c/3\n  # paused\n",
			func(d *Doc) error { return d.RemoveEntry(1) }, "  - url: https://b/2\n    # paused\n"},
	} {
		for name, tail := range tails {
			t.Run(c.name+" before "+name, func(t *testing.T) {
				text := "series:\n" + c.series + tail
				d, _ := docAt(t, text)
				before := commentsIn(text)
				mustDo(t, c.edit(d))

				got := d.Text()
				if after := commentsIn(got); !reflect.DeepEqual(after, before) {
					t.Fatalf("comments = %q, want %q\n%s", after, before, got)
				}
				// the encoder indents a comment at the end of the file less, so compare
				// the comment lines unindented
				if c.want != "" && !strings.HasPrefix(unindentComments(got), unindentComments("series:\n"+c.want)) {
					t.Errorf("text =\n%s\nwant it to start with\nseries:\n%s", got, c.want)
				}
				// nothing that was in the series list ends up after what follows it
				if i, j := lineOf(got, "# paused"), lineOf(got, "defaults:"); i >= 0 && j >= 0 && i > j {
					t.Errorf("a paused line moved into the defaults:\n%s", got)
				}
				if i, j := lineOf(got, "# paused"), lineOf(got, "# block one"); i >= 0 && j >= 0 && i > j {
					t.Errorf("a paused line moved below the end block:\n%s", got)
				}
				f, err := Parse([]byte(got), d.Path())
				mustDo(t, err)
				if !reflect.DeepEqual(f, d.File()) {
					t.Error("File() differs from the parse of Text()")
				}
			})
		}
	}
}

// propertyFixture is a series.yaml with every kind of comment: header, around
// entries and options, commented-out entries after bare and map entries, a
// defaults block and a file-end block. Tags: F free-standing, E on an entry, D a default
const propertyFixture = `# Fh1 header one
# Fh2 header two

defaults:
  # Dk-format head
  format: epub # Dv-format
  # retry: 3 # Kk2
  language: en
  # Fd1 - language: es
series:
  # E1h
  - url: https://s/1 # E1l
    # E1k-language
    language: es # E1v-language
    volumes: auto
    # Fo1 - jpeg-quality: 70
  # Fs1 - https://s/p1
  # - https://s/k1 # Kc1
  # - url: https://s/k2 # Kc2
  #   filename-template: |
  #     {{.Series}} # Kc3
  - https://s/2 # E2l
  # Fs2 - https://s/p2
  - url: https://s/3
    # language: es # Kk1
    format: pdf # E3v-format
    # Fo2 - volumes: auto
  - {url: https://s/5, language: es} # E5l
  - https://s/4
  # Fs3 - https://s/p3

# Fe1 end of file
`

var tagRe = regexp.MustCompile(`# ([A-Z][a-z]?[0-9a-z]*(?:-[a-z]+)?)\b`)

// tagsIn returns the tags of the comments in text, in order
func tagsIn(text string) []string {
	var out []string
	for _, m := range tagRe.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}

	return out
}

// sectionOf returns the lines of text from the top-level key to the next one
func sectionOf(lines []string, key string) (int, int) {
	start := -1
	for i, line := range lines {
		if line != "" && line[0] != ' ' && line[0] != '#' && line[0] != '-' {
			if start >= 0 {
				return start, i
			}
			if strings.HasPrefix(line, key+":") {
				start = i
			}
		}
	}

	return start, len(lines)
}

func TestDocEditsKeepEveryCommentThroughManyOperations(t *testing.T) {
	// defaults before the series, and after it
	after := func(fixture string) string {
		i, j := strings.Index(fixture, "defaults:"), strings.Index(fixture, "series:")
		k := strings.Index(fixture, "\n# Fe1")
		return fixture[:i] + fixture[j:k+1] + fixture[i:j] + fixture[k+1:]
	}
	flowDefaults := func(fixture string) string {
		i, j := strings.Index(fixture, "defaults:"), strings.Index(fixture, "series:")
		return fixture[:i] + "defaults: {format: epub, language: en} # Dl-defaults\n" + fixture[j:]
	}
	for i, fixture := range []string{propertyFixture, after(propertyFixture), flowDefaults(propertyFixture), after(flowDefaults(propertyFixture))} {
		for _, seed := range []uint32{7, 11, 23} {
			t.Run(fmt.Sprintf("layout %d seed %d", i, seed), func(t *testing.T) {
				runPropertySequence(t, fixture, seed)
			})
		}
	}
}

// commentOrigins maps each fixture tag to what it was a head or line comment of
// in the fixture's own parse: "e<n>", "e<n>|key", "d|key"; "" for a foot or a
// free-standing comment, which no edit may ever lose
func commentOrigins(t *testing.T, text string) map[string]string {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	origin := map[string]string{}
	for _, tag := range tagsIn(text) {
		origin[tag] = ""
	}
	var walk func(n *yaml.Node, owner string)
	walk = func(n *yaml.Node, owner string) {
		for _, tag := range tagsIn(n.HeadComment + "\n" + n.LineComment) {
			origin[tag] = owner
		}
		for _, c := range n.Content {
			walk(c, owner)
		}
	}
	top := doc.Content[0]
	for i := 0; i+1 < len(top.Content); i += 2 {
		switch top.Content[i].Value {
		case "defaults":
			m := top.Content[i+1]
			for j := 0; j+1 < len(m.Content); j += 2 {
				walk(m.Content[j], "d|"+m.Content[j].Value)
				walk(m.Content[j+1], "d|"+m.Content[j].Value)
			}
		case "series":
			for n, item := range top.Content[i+1].Content {
				id := fmt.Sprintf("e%d", n)
				for _, tag := range tagsIn(item.HeadComment + "\n" + item.LineComment) {
					origin[tag] = id
				}
				for j := 0; item.Kind == yaml.MappingNode && j+1 < len(item.Content); j += 2 {
					owner := id
					if key := item.Content[j].Value; key != "url" {
						owner = id + "|" + key
					}
					walk(item.Content[j], owner)
					walk(item.Content[j+1], owner)
				}
			}
		}
	}

	// commented-out content is user data: it never goes with a removed item
	for tag := range origin {
		if tag[0] == 'K' {
			origin[tag] = ""
		}
	}

	return origin
}

// attachedTags returns the tags in the head and line comments of the nodes of
// entry i of text, which is where an entry's own comments have to stay
func attachedTags(t *testing.T, text string, i int) []string {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	top := doc.Content[0]
	for k := 0; k+1 < len(top.Content); k += 2 {
		if top.Content[k].Value == "series" {
			var out []string
			var walk func(n *yaml.Node)
			walk = func(n *yaml.Node) {
				out = append(out, tagsIn(n.HeadComment+"\n"+n.LineComment)...)
				for _, c := range n.Content {
					walk(c)
				}
			}
			walk(top.Content[k+1].Content[i])

			return out
		}
	}

	return nil
}

// innerFeet returns the tags in the foot comments inside entry i of text, when
// it is a map: what a move has to take along with it
func innerFeet(t *testing.T, text string, i int) []string {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	var out []string
	top := doc.Content[0]
	for k := 0; k+1 < len(top.Content); k += 2 {
		if top.Content[k].Value != "series" || top.Content[k+1].Content[i].Kind != yaml.MappingNode {
			continue
		}
		var walk func(n *yaml.Node)
		walk = func(n *yaml.Node) {
			for _, c := range n.Content {
				walk(c)
			}
			out = append(out, tagsIn(n.FootComment)...)
		}
		walk(top.Content[k+1].Content[i])
	}

	return out
}

func runPropertySequence(t *testing.T, fixture string, seed uint32) {
	d, _ := docAt(t, fixture)
	origin := commentOrigins(t, fixture)
	alive := map[string]bool{}
	for tag := range origin {
		alive[tag] = true
	}
	order := tagsIn(fixture)
	ids := make([]int, len(d.File().Series)) // the fixture's entries, as they stand in the list
	for i := range ids {
		ids[i] = i
	}
	nextID := len(ids)
	kill := func(owner string, prefix bool) {
		for tag, o := range origin {
			if o == owner || (prefix && strings.HasPrefix(o, owner+"|")) {
				alive[tag] = false
			}
		}
	}

	next := func(n int) int {
		seed = seed*1664525 + 1013904223
		return int(seed>>8) % n
	}
	options := []string{"language", "format", "volumes", "scanlator", "jpeg-quality"}
	values := map[string]string{"language": "ca", "format": "pdf", "volumes": "auto", "scanlator": "x", "jpeg-quality": "80"}
	newURL := 10
	done := map[string]int{}
	emptied := false
	defer func() {
		total := 0
		for _, n := range done {
			total += n
		}
		t.Logf("%d operations (list emptied: %v): %v", total, emptied, done)
		if total < 100 || !emptied {
			t.Errorf("the sequence did not cover enough: %d operations, emptied %v", total, emptied)
		}
	}()

	for step := 0; step < 400; step++ {
		n, prev := len(ids), d.Text()
		var desc string
		var err error
		carried, movedTo := []string(nil), -1
		strict := false // the edit moves no comment, so the order of the rest is kept
		switch op := next(10); {
		case n == 0 || (op == 0 && n < 3):
			newURL++
			desc = "AddEntry"
			ids = append(ids, nextID)
			nextID++
			_, err = d.AddEntry(fmt.Sprintf("https://s/%d", newURL))
			strict = true
		case op == 1:
			i, key := next(n), options[next(len(options))]
			desc = fmt.Sprintf("SetEntryOption(%d, %s)", i, key)
			err = d.SetEntryOption(i, key, values[key])
			strict = true
		case op == 2:
			i, key := next(n), options[next(len(options))]
			desc = fmt.Sprintf("ClearEntryOption(%d, %s)", i, key)
			err = d.ClearEntryOption(i, key)
			kill(fmt.Sprintf("e%d|%s", ids[i], key), false)
		case op == 3 || op == 4:
			// removals are as likely as additions, down to an empty list and back
			i := next(n)
			desc = fmt.Sprintf("RemoveEntry(%d)", i)
			err = d.RemoveEntry(i)
			kill(fmt.Sprintf("e%d", ids[i]), true)
			ids = slices.Delete(ids, i, i+1)
			emptied = emptied || len(ids) == 0
		case op == 5 && n > 1:
			from, to := next(n), next(n)
			desc = fmt.Sprintf("MoveEntry(%d, %d)", from, to)
			carried = innerFeet(t, d.Text(), from)
			err = d.MoveEntry(from, to)
			movedTo = to
			id := ids[from]
			ids = slices.Insert(slices.Delete(ids, from, from+1), to, id)
		case op == 6:
			key := options[next(len(options))]
			desc = "SetDefault " + key
			err = d.SetDefault(key, values[key])
			strict = true
		case op == 7:
			key := options[next(len(options))]
			desc = "ClearDefault " + key
			err = d.ClearDefault(key)
			kill("d|"+key, false)
		case op == 8:
			i := next(n)
			desc = fmt.Sprintf("SetEntryURL(%d)", i)
			newURL++
			err = d.SetEntryURL(i, fmt.Sprintf("https://s/%d", newURL))
			strict = true
		default:
			continue
		}
		if err != nil {
			t.Fatalf("step %d %s: %v\nbefore:\n%s", step, desc, err, prev)
		}
		done[strings.FieldsFunc(desc, func(r rune) bool { return r == 0x28 || r == 0x20 })[0]]++
		text := d.Text()

		// every comment that was not a removed item's own head or line comment is
		// still there, once, whatever happened to it before
		got := tagsIn(text)
		count := map[string]int{}
		for _, tag := range got {
			count[tag]++
		}
		for tag, a := range alive {
			if a && count[tag] != 1 {
				t.Fatalf("step %d %s: %s is there %d times\n%s", step, desc, tag, count[tag], text)
			}
			if !a && count[tag] > 1 {
				t.Fatalf("step %d %s: %s is duplicated\n%s", step, desc, tag, text)
			}
		}
		var want []string
		for _, tag := range order {
			if alive[tag] {
				want = append(want, tag)
			}
		}
		var present []string
		for _, tag := range got {
			if alive[tag] {
				present = append(present, tag)
			}
		}
		if strict && !slices.Equal(present, want) {
			t.Fatalf("step %d %s: comments %q, want %q\n%s", step, desc, present, want, text)
		}
		order = got

		// a moved map takes the comments inside it along
		if movedTo >= 0 {
			have := innerFeet(t, text, movedTo)
			for _, tag := range carried {
				if !slices.Contains(have, tag) {
					t.Fatalf("step %d %s: %s did not move with its entry\n%s", step, desc, tag, text)
				}
			}
		}

		// an entry keeps its own comments, moved or not
		for i, id := range ids {
			have := attachedTags(t, text, i)
			for tag, o := range origin {
				if alive[tag] && (o == fmt.Sprintf("e%d", id) || strings.HasPrefix(o, fmt.Sprintf("e%d|", id))) && !slices.Contains(have, tag) {
					t.Fatalf("step %d %s: %s left entry %d (%s)\n%s", step, desc, tag, i, o, text)
				}
			}
		}

		f, err := Parse([]byte(text), d.Path())
		if err != nil {
			t.Fatalf("step %d %s: %v\n%s", step, desc, err, text)
		}
		if !reflect.DeepEqual(f, d.File()) {
			t.Fatalf("step %d %s: File() differs from the parse of Text()", step, desc)
		}
		if len(f.Series) != len(ids) {
			t.Fatalf("step %d %s: %d entries, want %d", step, desc, len(f.Series), len(ids))
		}
		checkSections(t, step, desc, text)
	}
}

// checkSections asserts each comment is still in the part of the file it was in
func checkSections(t *testing.T, step int, desc, text string) {
	t.Helper()
	lines := strings.Split(text, "\n")
	ds, de := sectionOf(lines, "defaults")
	ss, _ := sectionOf(lines, "series")
	if ds < 0 || ss < 0 {
		return
	}
	first := min(ds, ss)
	for i, line := range lines {
		for _, tag := range tagsIn(line) {
			switch c := tag[:2]; {
			case c == "Fh" && i > first:
				t.Fatalf("step %d %s: %s is below the first key\n%s", step, desc, tag, text)
			case (c == "Fd" || c == "Dk" || c == "Dv" || c == "Dl") && (i < ds || i >= de):
				t.Fatalf("step %d %s: %s left the defaults\n%s", step, desc, tag, text)
			case (c == "Fo" || c == "Fs" || tag[0] == 'E') && (i < ss || (ds > ss && i >= ds) || (i >= ds && i < de)):
				t.Fatalf("step %d %s: %s left the series\n%s", step, desc, tag, text)
			}
		}
	}
}

func TestDocKeptCommentsSurviveTheNextRemoval(t *testing.T) {
	for _, c := range []struct {
		name, text string
		edits      []func(d *Doc) error
		want       string
	}{
		{
			name: "remove the first entry twice",
			text: "series:\n  - https://a/1\n  # - https://p/1 paused\n\n  - https://b/2\n  - https://c/3\n",
			edits: []func(d *Doc) error{
				func(d *Doc) error { return d.RemoveEntry(0) }, func(d *Doc) error { return d.RemoveEntry(0) }},
			want: "series:\n  - https://c/3\n  # - https://p/1 paused\n",
		},
		{
			name: "move the first entry, then remove the one that took its place",
			text: "series:\n  - https://a/1\n  # - https://p/1 paused\n\n  - https://b/2\n  - https://c/3\n",
			edits: []func(d *Doc) error{
				func(d *Doc) error { return d.MoveEntry(0, 1) }, func(d *Doc) error { return d.RemoveEntry(0) }},
			want: "series:\n  - https://a/1\n  # - https://p/1 paused\n\n  - https://c/3\n",
		},
		{
			name: "clear the first default, then the next",
			text: "defaults:\n  format: epub\n  # language: es\n\n  retry: 2\n",
			edits: []func(d *Doc) error{
				func(d *Doc) error { return d.ClearDefault("format") }, func(d *Doc) error { return d.ClearDefault("retry") }},
			want: "defaults: {}\n# language: es\n",
		},
		{
			name: "remove from the end, add, remove from the start",
			text: "series:\n  - https://a/1\n  # fa\n\n  - https://b/2\n  # fb\n\n  - https://c/3\n  # fc\n\n  - https://d/4\n  # fd\n",
			edits: []func(d *Doc) error{
				func(d *Doc) error { return d.RemoveEntry(3) }, func(d *Doc) error { return d.RemoveEntry(2) },
				func(d *Doc) error { return d.RemoveEntry(1) }, func(d *Doc) error { _, err := d.AddEntry("https://e/5"); return err },
				func(d *Doc) error { return d.RemoveEntry(0) }, func(d *Doc) error { return d.RemoveEntry(0) }},
			want: "",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := docAt(t, c.text)
			before := commentsIn(c.text)
			for _, e := range c.edits {
				mustDo(t, e(d))
			}
			if c.want != "" {
				wantText(t, d, c.want)
			}
			if got := commentsIn(d.Text()); !slices.Equal(got, before) {
				t.Errorf("comments = %q, want %q\n%s", got, before, d.Text())
			}
		})
	}
}

func TestDocMovedMapKeepsItsInnerComments(t *testing.T) {
	text := "series:\n  - https://a/1\n  - url: https://b/2\n    language: en\n    # format: epub (try later)\n  - https://c/3\n"
	d, _ := docAt(t, text)
	mustDo(t, d.MoveEntry(1, 2))
	wantText(t, d, "series:\n  - https://a/1\n  - https://c/3\n  - url: https://b/2\n    language: en\n    # format: epub (try later)\n")

	// a comment after a bare entry follows what the entry leaves behind
	d, _ = docAt(t, "series:\n  - https://a/1\n  # paused a\n\n  - https://b/2\n")
	mustDo(t, d.MoveEntry(0, 1))
	wantText(t, d, "series:\n  - https://b/2\n  # paused a\n\n  - https://a/1\n")
}

func TestDocRemovedMapHandsItsInnerCommentsOn(t *testing.T) {
	// nothing is dropped on a removal, so a comment inside the entry is kept by a neighbour
	d, _ := docAt(t, "series:\n  - https://a/1\n  - url: https://b/2\n    language: en\n    # format: epub (try later)\n  - https://c/3\n")
	mustDo(t, d.RemoveEntry(1))
	wantText(t, d, "series:\n  - https://a/1\n  # format: epub (try later)\n\n  - https://c/3\n")
}

func TestDocFlowEntriesTakeCommentsOutsideTheirBraces(t *testing.T) {
	d, _ := docAt(t, "series:\n  - {url: https://a/1, language: en}\n  # paused\n  - https://b/2\n  # paused b\n")
	mustDo(t, d.RemoveEntry(1))
	// "# paused" was b's head comment, which goes with b
	wantText(t, d, "series:\n  - url: https://a/1\n    language: en\n    # paused b\n")

	d, _ = docAt(t, "series:\n  - {url: https://a/1, language: en}\n  - https://b/2\n")
	mustDo(t, d.SetEntryOption(0, "format", "pdf"))
	if got := d.Text(); strings.Contains(got, "{") {
		t.Errorf("a flow entry that gained a key is still in braces:\n%s", got)
	}

	d, _ = docAt(t, "series: [{url: https://a/1}, https://b/2]\n")
	mustDo(t, d.SetEntryOption(1, "language", "en"))
	mustDo(t, d.RemoveEntry(0))
	if got := d.Text(); strings.Contains(got, "[") || strings.Contains(got, "{") {
		t.Errorf("a flow list was left in flow style:\n%s", got)
	}
}

func TestDocSetEntryOptionOnABareEntryBeforeAMap(t *testing.T) {
	const text = `series:
  # A head
  - https://a/1 # A line
  # A foot

  # B head
  - url: https://b/2 # B line
    # B lang head
    language: es # B lang line
    # B foot inside
  # C head
  - https://c/3
  # paused: https://d/4
`
	d, _ := docAt(t, text)
	mustDo(t, d.SetEntryOption(0, "language", "ca"))
	if got := d.Text(); !strings.Contains(got, "  # A head\n  - url: https://a/1 # A line\n    language: ca\n    # A foot\n") {
		t.Errorf("after the set:\n%s", got)
	}
	setB := d.Text()[strings.Index(d.Text(), "# B head"):]

	mustDo(t, d.ClearEntryOption(0, "language"))
	if got := d.Text(); !strings.Contains(got, "  # A head\n  - url: https://a/1 # A line\n    # A foot\n") {
		t.Errorf("after the clear:\n%s", got)
	}
	if got := d.Text(); got[strings.Index(got, "# B head"):] != setB {
		t.Errorf("entry B changed:\n%s", got)
	}
	if got, want := commentsIn(d.Text()), commentsIn(text); !slices.Equal(got, want) {
		t.Errorf("comments = %q, want %q", got, want)
	}
}

func TestDocLineCommentOfAFlowCollectionSurvivesBlockStyle(t *testing.T) {
	for _, c := range []struct {
		name, text, want string
		edit             func(d *Doc) error
	}{
		{"last entry", "series:\n  - https://b/2\n  - {url: https://a/1} # keep me\n",
			"series:\n  - https://b/2\n  - url: https://a/1 # keep me\n    format: cbz\n",
			func(d *Doc) error { return d.SetEntryOption(1, "format", "cbz") }},
		{"entry before another", "series:\n  - {url: https://a/1} # keep me\n  - https://b/2\n",
			"series:\n  - url: https://a/1 # keep me\n    format: cbz\n  - https://b/2\n",
			func(d *Doc) error { return d.SetEntryOption(0, "format", "cbz") }},
		{"entry with a foot", "series:\n  - {url: https://a/1, language: es} # E1l\n  # paused\n\n  - https://b/2\n",
			"series:\n  - url: https://a/1 # E1l\n    language: es\n    format: cbz\n    # paused\n  - https://b/2\n",
			func(d *Doc) error { return d.SetEntryOption(0, "format", "cbz") }},
		{"defaults before a key", "defaults: {format: epub, language: en} # about defaults\nseries:\n  - https://a/1\n",
			"defaults: # about defaults\n  format: epub\n  language: en\n  retry: 2\nseries:\n  - https://a/1\n",
			func(d *Doc) error { return d.SetDefault("retry", "2") }},
		{"series before a key", "series: [https://a/1, https://b/2] # my list\ndefaults:\n  format: epub\n",
			"series: # my list\n  - https://b/2\ndefaults:\n  format: epub\n",
			func(d *Doc) error { return d.RemoveEntry(0) }},
		{"series last", "series: [https://a/1, https://b/2] # my list\n",
			"series: # my list\n  - https://a/1\n  - https://b/2\n  - https://c/3\n",
			func(d *Doc) error { _, err := d.AddEntry("https://c/3"); return err }},
		{"empty flow series", "series: [] # my list\n",
			"series: # my list\n  - https://c/3\n",
			func(d *Doc) error { _, err := d.AddEntry("https://c/3"); return err }},
		{"flow list of flow entries", "series: [{url: https://a/1} # one\n  , {url: https://b/2}] # my list\n",
			"series: # my list\n  - url: https://a/1 # one\n    language: en\n  - {url: 'https://b/2'}\n",
			func(d *Doc) error { return d.SetEntryOption(0, "language", "en") }},
		{"list entry", "series:\n  - [https://a/1, https://b/2] # a list\n  - https://c/3\n  # paused\n",
			"series:\n  - - https://a/1 # a list\n    - https://b/2\n    # paused\n",
			func(d *Doc) error { return d.RemoveEntry(1) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := docAt(t, c.text)
			before := commentsIn(c.text)
			slices.Sort(before)
			mustDo(t, c.edit(d))
			if got := commentsIn(d.Text()); !slices.Equal(sortedCopy(got), before) {
				t.Errorf("comments = %q, want %q\n%s", got, before, d.Text())
			}
			if c.want != "" {
				wantText(t, d, c.want)
			}
			// a later edit keeps it too
			n := len(d.File().Series)
			if n > 0 {
				mustDo(t, d.MoveEntry(0, n-1))
				if got := commentsIn(d.Text()); !slices.Equal(sortedCopy(got), before) {
					t.Errorf("a move changed the comments to %q\n%s", got, d.Text())
				}
			}
		})
	}
}

func TestDocKeyCommentSurvivesItsCollectionEmptying(t *testing.T) {
	d, _ := docAt(t, "defaults: # about defaults\n  volumes: auto\nseries:\n  - https://a/1\n")
	mustDo(t, d.ClearDefault("volumes"))
	mustDo(t, d.RemoveEntry(0))
	wantText(t, d, "defaults: {} # about defaults\nseries: []\n")

	d, _ = docAt(t, "series: # my list\n  - https://a/1\n")
	mustDo(t, d.RemoveEntry(0))
	wantText(t, d, "series: [] # my list\n")
	_, err := d.AddEntry("https://b/2")
	mustDo(t, err)
	wantText(t, d, "series: # my list\n  - https://b/2\n")
}

// a flow entry's own foot (a comment, then a blank line) goes to its tail when
// the entry turns block style, so it never lands in another entry or section
func TestDocFootOfAFlowEntrySurvivesBlockStyle(t *testing.T) {
	const tail = "defaults:\n  format: epub\n"
	for _, c := range []struct {
		name, text string
		edit       func(d *Doc) error
	}{
		{"the next entry removed", "series:\n  - {url: https://a/1}\n  # paused\n\n  - https://b/2\n  # after b\n" + tail,
			func(d *Doc) error { return d.RemoveEntry(1) }},
		{"an option set on the last entry", "series:\n  - https://b/2\n  - {url: https://a/1}\n  # paused\n\n" + tail,
			func(d *Doc) error { return d.SetEntryOption(1, "format", "cbz") }},
		{"an option set before another entry's head", "series:\n  - {url: https://a/1}\n  # paused\n\n  # B head\n  - https://b/2\n" + tail,
			func(d *Doc) error { return d.SetEntryOption(0, "format", "cbz") }},
		{"flow defaults after it", "series:\n  - {url: 'https://s/1', language: es} # E1l\n  # Fs1\n\n  # E2h\n  - language: en\n    url: https://s/11\ndefaults: {format: epub} # Dv\n",
			func(d *Doc) error { return d.RemoveEntry(1) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := docAt(t, c.text)
			mustDo(t, c.edit(d))
			text := d.Text()
			for _, tag := range []string{"# paused", "# Fs1"} {
				if strings.Contains(c.text, tag) && strings.Count(text, tag) != 1 {
					t.Errorf("%q is there %d times\n%s", tag, strings.Count(text, tag), text)
				}
			}
			// the comment stays in series: nothing sits between defaults and its first key
			if i := strings.Index(text, "defaults:"); i >= 0 && strings.HasPrefix(strings.TrimLeft(text[i+len("defaults:"):], " \n"), "#") && !strings.Contains(c.text, "# Dv") {
				t.Errorf("a comment moved into defaults\n%s", text)
			}
			if strings.Contains(c.text, tail) && !strings.Contains(text, tail) {
				t.Errorf("defaults changed\n%s", text)
			}
			if _, err := Parse([]byte(text), "series.yaml"); err != nil {
				t.Errorf("the result doesn't parse: %v\n%s", err, text)
			}
		})
	}
}

func TestDocRemovalKeepsCommentedOutContentAboveTheItem(t *testing.T) {
	rm := func(i int) func(d *Doc) error { return func(d *Doc) error { return d.RemoveEntry(i) } }
	for _, c := range []struct {
		name, text, want string
		edit             func(d *Doc) error
	}{
		{"a paused series above", "series:\n  - https://a.example/1\n  # - https://commented.example/x\n  - https://b.example/2\n",
			"series:\n  - https://a.example/1\n  # - https://commented.example/x\n", rm(1)},
		{"a multi-line paused entry", "series:\n  - https://a/1\n  # - url: https://x/1\n  #   language: es\n  - https://b/2\n",
			"series:\n  - https://a/1\n  # - url: https://x/1\n  #   language: es\n", rm(1)},
		{"prose directly above goes with the item", "series:\n  - https://a/1\n  # describes b\n  - https://b/2\n",
			"series:\n  - https://a/1\n", rm(1)},
		{"prose above a paused entry is not obviously about the item", "series:\n  - https://a/1\n  # about b\n  # - https://x/1\n  - https://b/2\n",
			"series:\n  - https://a/1\n  # about b\n  # - https://x/1\n", rm(1)},
		{"prose below a paused entry is directly above the item", "series:\n  - https://a/1\n  # - https://x/1\n  # about b\n  - https://b/2\n",
			"series:\n  - https://a/1\n  # - https://x/1\n", rm(1)},
		{"a colon alone does not make content", "series:\n  - https://a/1\n  # note: reads right to left\n  # TODO: check this\n  - https://b/2\n",
			"series:\n  - https://a/1\n", rm(1)},
		{"prose separated by a blank line is kept", "series:\n  - https://a/1\n  # about b\n\n  - https://b/2\n",
			"series:\n  - https://a/1\n  # about b\n", rm(1)},
		{"a line comment still goes", "series:\n  - https://a/1\n  # about b\n  - https://b/2 # line\n",
			"series:\n  - https://a/1\n", rm(1)},
		{"a default option above a cleared one", "defaults:\n  # language: es\n  format: epub\n  retry: 2\n",
			"defaults:\n  retry: 2\n  # language: es\n", func(d *Doc) error { return d.ClearDefault("format") }},
		{"an entry option above a cleared one", "series:\n  - url: https://a/1\n    # language: es\n    format: epub\n",
			"series:\n  - url: https://a/1\n    # language: es\n", func(d *Doc) error { return d.ClearEntryOption(0, "format") }},
		{"the first entry", "series:\n  # - https://x/1\n  - https://a/1\n  - https://b/2\n",
			"series:\n  - https://b/2\n  # - https://x/1\n", rm(0)},
		{"the only entry", "series:\n  # - https://x/1\n  - https://a/1\n",
			"series: []\n# - https://x/1\n", rm(0)},
		{"two spaces after the hash", "series:\n  - https://a/1\n  #  - https://x/1\n  - https://b/2\n",
			"series:\n  - https://a/1\n  #  - https://x/1\n", rm(1)},
		{"a tab after the hash", "series:\n  - https://a/1\n  #\t- https://x/1\n  - https://b/2\n",
			"series:\n  - https://a/1\n  #\t- https://x/1\n", rm(1)},
		{"a block scalar under a paused entry", "series:\n  - https://a/1\n  # - url: https://x/1\n  #   filename-template: |\n  #     {{.Series}} {{.Number}}\n  - https://b/2\n",
			"series:\n  - https://a/1\n  # - url: https://x/1\n  #   filename-template: |\n  #     {{.Series}} {{.Number}}\n", rm(1)},
		{"a list under a paused entry", "series:\n  - https://a/1\n  # - url: https://x/1\n  #   skip:\n  #     - 1\n  - https://b/2\n",
			"series:\n  - https://a/1\n  # - url: https://x/1\n  #   skip:\n  #     - 1\n", rm(1)},
		{"a paused URL without a dash", "series:\n  - https://a/1\n  # https://x/1\n  - https://b/2\n",
			"series:\n  - https://a/1\n  # https://x/1\n", rm(1)},
		{"a paused URL with a note", "series:\n  - https://a/1\n  # https://x/1 paused\n  - https://b/2\n",
			"series:\n  - https://a/1\n  # https://x/1 paused\n", rm(1)},
		{"a dash and a tab", "series:\n  - https://a/1\n  #-\thttps://x/1\n  - https://b/2\n",
			"series:\n  - https://a/1\n  #-\thttps://x/1\n", rm(1)},
		{"prose that holds a URL is prose", "series:\n  - https://a/1\n  # see https://x/1\n  - https://b/2\n",
			"series:\n  - https://a/1\n", rm(1)},
		{"a move takes head comments along", "series:\n  - https://a/1\n  # - https://x/1\n  - https://b/2\n",
			"series:\n  # - https://x/1\n  - https://b/2\n  - https://a/1\n", func(d *Doc) error { return d.MoveEntry(1, 0) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := docAt(t, c.text)
			mustDo(t, c.edit(d))
			wantText(t, d, c.want)
			if _, err := Parse([]byte(d.Text()), d.Path()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDocChaptersOnAnEntry(t *testing.T) {
	d, _ := docAt(t, "series:\n  - https://a.example\n")
	mustDo(t, d.SetEntryOption(0, "chapters", "1000"))
	if !strings.Contains(d.Text(), `chapters: "1000"`) {
		t.Fatalf("chapters is not written as a quoted string:\n%s", d.Text())
	}
	if s := d.File().Series[0].Settings; len(s) != 1 || s[0].Value != "1000" {
		t.Fatalf("re-parsed settings = %+v", s)
	}

	before := d.Text()
	if err := d.SetDefault("chapters", "1-10"); !errors.Is(err, ErrKey) || d.Text() != before {
		t.Errorf("chapters as a default: error = %v, want ErrKey and no change", err)
	}
	if err := d.SetEntryOption(0, "chapters", ""); !errors.Is(err, ErrNoValue) {
		t.Errorf("empty chapters: error = %v, want ErrNoValue", err)
	}

	mustDo(t, d.ClearEntryOption(0, "chapters"))
	if strings.Contains(d.Text(), "chapters") {
		t.Errorf("chapters not cleared:\n%s", d.Text())
	}
}
