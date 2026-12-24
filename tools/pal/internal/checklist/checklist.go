// Package checklist reads and edits the "Release vX.Y.Z: manual steps" issues
// that release-checklist.yaml opens and the AltStore PAL workflow ticks. Only
// the PAL section changes, and only its own lines, so the rest of the body
// stays byte for byte.
package checklist

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Author is the login of the bot that opens the checklists.
const Author = "github-actions[bot]"

// The boxes of the PAL section, by the name of their pal:<name> marker.
const (
	BoxUpload  = "upload"
	BoxSubmit  = "submit"
	BoxAttach  = "attach"
	BoxWebsite = "website"
)

const (
	sectionHeading = "## AltStore PAL"
	statusMark     = "<!-- pal:status -->"
)

var (
	boxNames = []string{BoxUpload, BoxSubmit, BoxAttach, BoxWebsite}
	titleRe  = regexp.MustCompile(`^Release (v[0-9]+\.[0-9]+\.[0-9]+): manual steps$`)
	boxRe    = regexp.MustCompile(`^\s*- \[([ xX])\] .*<!-- pal:([a-z]+) -->`)
	stateRe  = regexp.MustCompile(`^<!-- pal-state: (.*) -->$`)
	// the status shares its line with a marker, so its text can't open a comment
	statusTextRepl = strings.NewReplacer("\r", " ", "\n", " ", "<", "&lt;", ">", "&gt;")
)

// State is what the workflow keeps in the body's pal-state line.
type State struct {
	Hold     string     `json:"hold,omitempty"`     // why the hourly passes stopped
	Notified []string   `json:"notified,omitempty"` // keys of comments already posted
	Sent     *Sent      `json:"sent,omitempty"`     // the build the last upload sent
	Accepted *time.Time `json:"accepted,omitempty"` // when a pass first saw the version accepted
	Steps    []string   `json:"steps,omitempty"`    // the steps finished: upload, attach, website
}

// Sent is the build number an upload sent, and when.
type Sent struct {
	Build string    `json:"build"`
	At    time.Time `json:"at"`
}

// Issue is a checklist issue, for the release Tag.
type Issue struct {
	Number int
	Tag    string
	Body   string
	Open   bool
}

// Parse reads the PAL section: its boxes by name (true when ticked) and its
// state. ok is false unless each box, the status line and the state line
// appear exactly once in it, so a body from the old wording is never edited.
func Parse(body string) (boxes map[string]bool, st State, ok bool) {
	boxes = map[string]bool{}
	lines := strings.Split(body, "\n")
	start, end, found := sectionRange(lines)
	if !found {
		return boxes, State{}, false
	}
	counts := map[string]int{}
	statuses, states := 0, 0
	stateRaw := ""
	for _, line := range lines[start:end] {
		content := strings.TrimSuffix(line, "\r")
		if m := boxRe.FindStringSubmatch(content); m != nil {
			boxes[m[2]] = m[1] != " "
			counts[m[2]]++
		} else if isStatus(content) {
			statuses++
		} else if m := stateRe.FindStringSubmatch(content); m != nil {
			states++
			stateRaw = m[1]
		}
	}
	for _, name := range boxNames {
		if counts[name] != 1 {
			return boxes, State{}, false
		}
	}
	if statuses != 1 || states != 1 || json.Unmarshal([]byte(stateRaw), &st) != nil {
		return boxes, State{}, false
	}
	return boxes, st, true
}

// Tick ticks the box named by its pal:<box> marker. It returns body unchanged
// when the box is already ticked, missing, or Parse doesn't accept body.
func Tick(body, box string) string {
	if !accepted(body) {
		return body
	}
	return mapSection(body, func(line string) string {
		m := boxRe.FindStringSubmatch(line)
		if m == nil || m[2] != box || m[1] != " " {
			return line
		}
		return strings.Replace(line, "[ ]", "[x]", 1)
	})
}

// SetStatus rewrites the "Status:" line, keeping its marker. It leaves body
// unchanged when Parse doesn't accept it.
func SetStatus(body, text string) string {
	if !accepted(body) {
		return body
	}
	text = statusTextRepl.Replace(text)
	return mapSection(body, func(line string) string {
		if !isStatus(line) {
			return line
		}
		return "Status: " + text + " " + statusMark
	})
}

// SetState rewrites the pal-state line. It leaves body unchanged when Parse
// doesn't accept it.
func SetState(body string, st State) string {
	if !accepted(body) {
		return body
	}
	// State holds only strings and slices, so Marshal can't fail
	raw, _ := json.Marshal(st)
	return mapSection(body, func(line string) string {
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

func accepted(body string) bool {
	_, _, ok := Parse(body)
	return ok
}

func isStatus(content string) bool {
	return strings.HasPrefix(content, "Status: ") && strings.HasSuffix(content, statusMark)
}

// sectionRange returns the lines [start, end) of the PAL section: from its
// heading to the next "## " heading, or the end of the body.
func sectionRange(lines []string) (start, end int, found bool) {
	start = -1
	for i, line := range lines {
		if strings.TrimRight(line, " \t\r") == sectionHeading {
			start = i
			break
		}
	}
	if start < 0 {
		return 0, 0, false
	}
	end = len(lines)
	for j := start + 1; j < len(lines); j++ {
		if strings.HasPrefix(lines[j], "## ") {
			end = j
			break
		}
	}
	return start, end, true
}

// mapSection applies f to the lines of the PAL section only.
func mapSection(body string, f func(string) string) string {
	lines := strings.Split(body, "\n")
	start, end, found := sectionRange(lines)
	if !found {
		return body
	}
	for i := start; i < end; i++ {
		lines[i] = mapCRLF(lines[i], f)
	}
	return strings.Join(lines, "\n")
}

// mapCRLF applies f to a line without its CR, and puts the CR back, so a body
// that GitHub's web form returned with CRLF keeps its bytes.
func mapCRLF(line string, f func(string) string) string {
	content := strings.TrimSuffix(line, "\r")
	return f(content) + line[len(content):]
}

// tagOf returns the release tag of a title that re matches, or "" for any other.
func tagOf(re *regexp.Regexp, title string) string {
	if m := re.FindStringSubmatch(title); m != nil {
		return m[1]
	}
	return ""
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
