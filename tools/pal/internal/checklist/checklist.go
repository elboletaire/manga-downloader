// Package checklist reads and edits the "Release vX.Y.Z: manual steps" issues
// that release-checklist.yaml opens and the AltStore PAL workflow ticks. Only
// the lines it owns change, so other sections of the body stay byte for byte.
package checklist

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// Author is the login of the bot that opens the checklists.
const Author = "github-actions[bot]"

const sectionHeading = "## AltStore PAL"

var (
	titleRe    = regexp.MustCompile(`^Release (v[0-9]+\.[0-9]+\.[0-9]+): manual steps$`)
	boxRe      = regexp.MustCompile(`^\s*- \[([ xX])\] .*<!-- pal:([a-z]+) -->`)
	stateRe    = regexp.MustCompile(`^<!-- pal-state: (.*) -->$`)
	statusMark = "<!-- pal:status -->"
)

// State is what the workflow keeps in the body's pal-state line.
type State struct {
	Hold     string   `json:"hold,omitempty"`     // why the hourly passes stopped
	Notified []string `json:"notified,omitempty"` // keys of comments already posted
}

// Issue is a checklist issue, for the release Tag.
type Issue struct {
	Number int
	Tag    string
	Body   string
	Open   bool
}

// Parse returns the boxes by name (true when ticked) and the state. ok is false
// without a valid pal-state line, which is how the old wording (no state) reads:
// the caller must not edit such a body.
func Parse(body string) (boxes map[string]bool, st State, ok bool) {
	boxes = map[string]bool{}
	for _, line := range strings.Split(body, "\n") {
		if m := boxRe.FindStringSubmatch(line); m != nil {
			boxes[m[2]] = m[1] != " "
			continue
		}
		if m := stateRe.FindStringSubmatch(line); m != nil {
			if json.Unmarshal([]byte(m[1]), &st) != nil {
				return boxes, State{}, false
			}
			ok = true
		}
	}
	return boxes, st, ok
}

// Tick ticks the box named by its pal:<box> marker, and returns body unchanged
// when it is already ticked or missing.
func Tick(body, box string) string {
	return mapLines(body, func(line string) string {
		m := boxRe.FindStringSubmatch(line)
		if m == nil || m[2] != box || m[1] != " " {
			return line
		}
		return strings.Replace(line, "[ ]", "[x]", 1)
	})
}

// SetStatus rewrites the "Status:" line, keeping its marker.
func SetStatus(body, text string) string {
	return mapLines(body, func(line string) string {
		if !strings.HasPrefix(line, "Status: ") || !strings.HasSuffix(line, statusMark) {
			return line
		}
		return "Status: " + text + " " + statusMark
	})
}

// SetState rewrites the pal-state line. A body without one is returned unchanged.
func SetState(body string, st State) string {
	// State holds only strings and slices, so Marshal can't fail
	raw, _ := json.Marshal(st)
	return mapLines(body, func(line string) string {
		if !stateRe.MatchString(line) {
			return line
		}
		return "<!-- pal-state: " + string(raw) + " -->"
	})
}

// AllTicked reports whether no unticked box is left in body.
func AllTicked(body string) bool {
	return !strings.Contains(body, "- [ ]")
}

// hasSection reports whether body has the PAL section's heading.
func hasSection(body string) bool {
	for _, line := range strings.Split(body, "\n") {
		if strings.TrimRight(line, " \r") == sectionHeading {
			return true
		}
	}
	return false
}

// tagOf returns the release tag of a checklist title, or "" for any other title.
func tagOf(title string) string {
	if m := titleRe.FindStringSubmatch(title); m != nil {
		return m[1]
	}
	return ""
}

// mapLines applies f to every line. Split and Join on "\n" are exact inverses,
// so the lines f leaves alone keep their bytes.
func mapLines(body string, f func(string) string) string {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = f(line)
	}
	return strings.Join(lines, "\n")
}

// parseVersion reads vX.Y.Z into its three numbers.
func parseVersion(tag string) ([3]int, bool) {
	var v [3]int
	parts := strings.Split(strings.TrimPrefix(tag, "v"), ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// newer reports whether tag a is a later version than tag b.
func newer(a, b string) bool {
	va, okA := parseVersion(a)
	vb, okB := parseVersion(b)
	if !okA || !okB {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}
