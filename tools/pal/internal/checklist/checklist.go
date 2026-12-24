// Package checklist is the tool's GitHub side: the state line in a release's
// notes, the issue that reaches the owner, and What's New.
package checklist

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Author is the login of the bot that opens the issues.
const Author = "github-actions[bot]"

// stateRe matches a state line; spaces and tabs around it are allowed.
var stateRe = regexp.MustCompile(`^[ \t]*<!-- pal-state: (.*) -->[ \t]*$`)

// State is what the workflow keeps in the release's state line.
type State struct {
	Tag      string     `json:"tag,omitempty"`      // the release the line belongs to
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

// Issue is an AltStore PAL issue, for the release Tag.
type Issue struct {
	Number int
	Tag    string
	Open   bool
}

// mapCRLF applies f to a line without its CR, and puts the CR back, so notes
// that GitHub's web form returned with CRLF keep their bytes.
func mapCRLF(line string, f func(string) string) string {
	content := strings.TrimSuffix(line, "\r")
	return f(content) + line[len(content):]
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
