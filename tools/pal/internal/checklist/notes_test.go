package checklist

import (
	"fmt"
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

- Options on phones and tablets: with a series loaded, the link box and *Reload* showed on top of the Options panel, covering its title. They stay under it now.`

func TestWhatsNewPlainNotes(t *testing.T) {
	if got := WhatsNew(v3001Notes); got != v3001WhatsNew {
		t.Errorf("WhatsNew(v30.0.1) =\n%s\nwant\n%s", got, v3001WhatsNew)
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

func TestWhatsNewLimitCutsAtALine(t *testing.T) {
	var lines []string
	for i := range 200 {
		lines = append(lines, fmt.Sprintf("%04d %s", i, strings.Repeat("x", 44))) // 49 runes each
	}
	body := strings.Join(lines, "\n")

	got := WhatsNew(body)
	if n := utf8.RuneCountInString(got); n > whatsNewLimit {
		t.Fatalf("WhatsNew has %d runes, want at most %d", n, whatsNewLimit)
	}
	if !strings.HasPrefix(body, got+"\n") {
		t.Errorf("WhatsNew doesn't end on a whole line: ends %q", got[len(got)-20:])
	}
	if utf8.RuneCountInString(got) < whatsNewLimit-50 {
		t.Errorf("WhatsNew kept only %d runes", utf8.RuneCountInString(got))
	}
}

func TestWhatsNewLongFirstLine(t *testing.T) {
	got := WhatsNew(strings.Repeat("é", 5000))
	if n := utf8.RuneCountInString(got); n != whatsNewLimit {
		t.Errorf("WhatsNew of one long line has %d runes, want %d", n, whatsNewLimit)
	}
}
