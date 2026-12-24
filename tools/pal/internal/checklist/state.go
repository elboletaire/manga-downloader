package checklist

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// The steps the workflow finishes, recorded in State.Steps.
const (
	StepUpload  = "upload"
	StepAttach  = "attach"
	StepWebsite = "website"
)

// palTitleRe matches the title of the issue that reaches the owner.
var palTitleRe = regexp.MustCompile(`^Release (v[0-9]+\.[0-9]+\.[0-9]+): AltStore PAL$`)

// Done reports whether step is finished.
func (s State) Done(step string) bool {
	return slices.Contains(s.Steps, step)
}

// Finish records step as finished, once.
func (s *State) Finish(step string) {
	if !s.Done(step) {
		s.Steps = append(s.Steps, step)
	}
}

// Title is the title of the issue that reaches the owner for tag.
func Title(tag string) string {
	return "Release " + tag + ": AltStore PAL"
}

// ReadState returns the state in the release notes. ok is false when the
// notes have more than one state line, or the line isn't JSON, so the caller
// must not write over it.
func ReadState(notes string) (State, bool) {
	var st State
	var raw []string
	for _, line := range strings.Split(notes, "\n") {
		if m := stateRe.FindStringSubmatch(strings.TrimSuffix(line, "\r")); m != nil {
			raw = append(raw, m[1])
		}
	}
	switch len(raw) {
	case 0:
		return st, true
	case 1:
		return st, json.Unmarshal([]byte(raw[0]), &st) == nil
	default:
		return State{}, false
	}
}

// WriteState returns notes with st as their state line. It replaces the line
// in place, keeping its CR, or appends one. Notes that ReadState refuses come
// back unchanged, and so do notes with no line for the empty state.
func WriteState(notes string, st State) string {
	if _, ok := ReadState(notes); !ok {
		return notes
	}
	// State holds only strings, slices and times, so Marshal can't fail
	raw, _ := json.Marshal(st)
	line := "<!-- pal-state: " + string(raw) + " -->"
	lines := strings.Split(notes, "\n")
	for i, l := range lines {
		if stateRe.MatchString(strings.TrimSuffix(l, "\r")) {
			lines[i] = mapCRLF(l, func(string) string { return line })
			return strings.Join(lines, "\n")
		}
	}
	switch {
	case string(raw) == "{}":
		return notes
	case notes == "":
		return line
	case strings.HasSuffix(notes, "\n"):
		return notes + line
	default:
		return notes + "\n\n" + line
	}
}
