package checklist

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

// v30.0.1's notes, as gh release view returns them.
const v3001Notes = `> You unwrapped it, you turned it on, and something was in the way. Here are the batteries.

## Highlights

A small fix for the **Android, iPhone and iPad** apps. Nothing changes in the desktop app or the command line, so there's no hurry to update those.

### 🐛 Fixed

- **Options on phones and tablets**: with a series loaded, the link box and *Reload* showed on top of the Options panel, covering its title. They stay under it now. (#703)

**Full Changelog**: https://github.com/elboletaire/manga-downloader/compare/v30.0.0...v30.0.1`

const v3001WhatsNew = `You unwrapped it, you turned it on, and something was in the way. Here are the batteries.

Highlights

A small fix for the Android, iPhone and iPad apps. Nothing changes in the desktop app or the command line, so there's no hurry to update those.

Fixed

- Options on phones and tablets: with a series loaded, the link box and Reload showed on top of the Options panel, covering its title. They stay under it now.`

// v30.0.0's notes hold raw HTML (a picture, an image with alt text) and a
// long Changed section, so they run past the limit.
func TestWhatsNewV3000(t *testing.T) {
	notes, err := os.ReadFile("testdata/release-v30.0.0.md")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/release-v30.0.0-whatsnew.txt")
	if err != nil {
		t.Fatal(err)
	}
	got := WhatsNew(string(notes))
	if got != string(want) {
		t.Errorf("WhatsNew(v30.0.0) =\n%s\nwant\n%s", got, want)
	}
	for _, markup := range []string{"<div", "<picture", "<img", "](", "![", "`"} {
		if strings.Contains(got, markup) {
			t.Errorf("WhatsNew kept %q", markup)
		}
	}
}

func TestWhatsNewPlainNotes(t *testing.T) {
	if got := WhatsNew(v3001Notes); got != v3001WhatsNew {
		t.Errorf("WhatsNew(v30.0.1) =\n%s\nwant\n%s", got, v3001WhatsNew)
	}
}

func TestWhatsNewMarkdown(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{
			"italics go, code spans keep their markup",
			"Titles with `*`, `|` survive, *this* goes and so does _this_ stays.",
			"Titles with *, | survive, this goes and so does _this_ stays.",
		},
		{
			"images are dropped whole and a badge link with them",
			"Before ![shot](https://x/a.webp) [![CI](https://x/ci.svg)](https://x/ci) after",
			"Before after",
		},
		{
			"autolinks keep their address",
			"See <https://x.y/z> now",
			"See https://x.y/z now",
		},
		{
			"several PR references go",
			"- Fixed a thing (#531, #568)",
			"- Fixed a thing",
		},
		{
			"table separator rows go, nested lists keep their indent",
			"| a | b |\n|:--|-:|\n| --- | :---: |\n- top\n  - nested",
			"| a | b |\n- top\n  - nested",
		},
		{
			"HTML tags go, their text stays",
			"<div align=\"center\">\n<img alt=\"hidden\" src=\"x.png\">\nVisible <b>bold</b>\n</div>",
			"Visible bold",
		},
	}
	for _, c := range cases {
		if got := WhatsNew(c.in); got != c.want {
			t.Errorf("%s: WhatsNew(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestWhatsNewOverrideBlock(t *testing.T) {
	body := "<!-- whats-new\nFixed a thing.\n\nNew: option X.\n-->\n## Changes\n- **foo** (#1)"
	if got := WhatsNew(body); got != "Fixed a thing.\n\nNew: option X." {
		t.Errorf("WhatsNew with a block = %q", got)
	}
	if got := WhatsNew("<!-- whats-new\n   \n-->\n## Changes"); got != whatsNewFallback {
		t.Errorf("WhatsNew with an empty block = %q, want the fallback", got)
	}
}

func TestWhatsNewEmpty(t *testing.T) {
	for _, body := range []string{"", "  \n\n", "<!-- only a comment -->"} {
		if got := WhatsNew(body); got != "Bug fixes and improvements." {
			t.Errorf("WhatsNew(%q) = %q, want the fallback", body, got)
		}
	}
}

func TestWhatsNewLimitEndsWithTheMoreLine(t *testing.T) {
	var lines []string
	for i := range 200 {
		lines = append(lines, fmt.Sprintf("%04d %s", i, strings.Repeat("x", 44))) // 49 runes each
	}
	text := strings.Join(lines, "\n")

	got := WhatsNew(text)
	if n := utf8.RuneCountInString(got); n > whatsNewLimit {
		t.Fatalf("WhatsNew has %d runes, want at most %d", n, whatsNewLimit)
	}
	if !strings.HasSuffix(got, "\n\n"+whatsNewMore) {
		t.Fatalf("WhatsNew doesn't end with the more line: %q", got[len(got)-60:])
	}
	head := strings.TrimSuffix(got, "\n\n"+whatsNewMore)
	if !strings.HasPrefix(text, head+"\n") {
		t.Errorf("the cut doesn't fall on a whole line")
	}
	if utf8.RuneCountInString(head) < whatsNewLimit-100 {
		t.Errorf("WhatsNew kept only %d runes before the more line", utf8.RuneCountInString(head))
	}
}

func TestWhatsNewLongFirstLine(t *testing.T) {
	got := WhatsNew(strings.Repeat("é", 5000))
	if n := utf8.RuneCountInString(got); n > whatsNewLimit || !strings.HasSuffix(got, whatsNewMore) {
		t.Errorf("WhatsNew of one long line = %d runes, ends %q", n, got[len(got)-40:])
	}
}

// The pal-state line is never part of What's New, with or without a block.
func TestWhatsNewLeavesOutTheStateLine(t *testing.T) {
	const state = `<!-- pal-state: {"steps":["upload"]} -->`
	for name, notes := range map[string]string{
		"plain": "## Fixed\n\n- A fix.\n\n" + state,
		"block": "<!-- whats-new\nA fix for everyone.\n-->\n\n## Fixed\n\n- A fix.\n\n" + state,
	} {
		if got := WhatsNew(notes); strings.Contains(got, "pal-state") {
			t.Errorf("%s: WhatsNew kept the state line:\n%s", name, got)
		}
	}
}
