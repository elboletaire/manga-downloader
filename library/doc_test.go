// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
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
	if err := d.SetEntryOption(0, "language", ""); !errors.Is(err, ErrNoValue) {
		t.Errorf("empty value error = %v, want ErrNoValue", err)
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
			want: "series:\n  # - https://a/old\n  - https://a/2\n",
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
