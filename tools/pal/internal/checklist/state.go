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

// parseLine returns the state of a state line, and false for any other line.
// A state line that isn't JSON is reported by ReadState, not here.
func parseLine(line string) (State, bool) {
	m := stateRe.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
	if m == nil {
		return State{}, false
	}
	var st State
	if json.Unmarshal([]byte(m[1]), &st) != nil {
		return State{}, false
	}
	return st, true
}

// ReadState returns the state of the release tag in its notes. A line of
// another release, copied in with the notes, is foreign and reads as nothing.
// ok is false when a state line isn't JSON, or the notes have two lines of tag,
// so the caller must not write over them.
func ReadState(notes, tag string) (State, bool) {
	var own []State
	for _, line := range strings.Split(notes, "\n") {
		if !stateRe.MatchString(strings.TrimSuffix(line, "\r")) {
			continue
		}
		st, ok := parseLine(line)
		if !ok {
			return State{}, false
		}
		if st.Tag == tag {
			own = append(own, st)
		}
	}
	switch len(own) {
	case 0:
		return State{}, true
	case 1:
		return own[0], true
	default:
		return State{}, false
	}
}

// WriteState returns notes with st as the state line of tag. It replaces the
// line of tag in place, keeping its CR; without one, the first foreign line
// takes its place, and any other foreign line is dropped. With no line at all,
// the empty state adds nothing and the rest is appended. Notes that ReadState
// refuses come back unchanged.
func WriteState(notes, tag string, st State) string {
	if _, ok := ReadState(notes, tag); !ok {
		return notes
	}
	zero := isZero(st)
	st.Tag = tag
	// State holds only strings, slices and times, so Marshal can't fail
	raw, _ := json.Marshal(st)
	line := "<!-- pal-state: " + string(raw) + " -->"
	hasOwn := false
	for _, l := range strings.Split(notes, "\n") {
		if cur, ok := parseLine(l); ok && cur.Tag == tag {
			hasOwn = true
		}
	}
	var out []string
	placed := false
	for _, l := range strings.Split(notes, "\n") {
		cur, ok := parseLine(l)
		if !ok {
			out = append(out, l)
			continue
		}
		if cur.Tag == tag || (!hasOwn && !placed) {
			out = append(out, mapCRLF(l, func(string) string { return line }))
			placed = true
		}
	}
	if placed {
		return strings.Join(out, "\n")
	}
	switch {
	case zero:
		return notes
	case notes == "":
		return line
	case strings.HasSuffix(notes, "\n"):
		return notes + line
	default:
		return notes + "\n\n" + line
	}
}

// isZero reports whether st, without its tag, writes as "{}".
func isZero(st State) bool {
	st.Tag = ""
	raw, _ := json.Marshal(st)
	return string(raw) == "{}"
}
