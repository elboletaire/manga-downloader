package checklist

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const testTag = "v30.0.1"

// emptyJSON reports whether st, without its tag, writes as "{}".
func emptyJSON(t *testing.T, st State) bool {
	t.Helper()
	st.Tag = ""
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) == "{}"
}

func TestReadStateWithoutALineIsEmpty(t *testing.T) {
	st, ok := ReadState("Release notes.\n", testTag)
	if !ok || !emptyJSON(t, st) {
		t.Errorf("ReadState = %+v, %v; want the empty state, true", st, ok)
	}
}

func TestStateRoundTripsEveryField(t *testing.T) {
	at := time.Date(2026, 12, 24, 9, 30, 0, 0, time.UTC)
	want := State{
		Hold:     "hold:reason",
		Notified: []string{"rejected:30.0.1", "ready:30.0.1:3"},
		Sent:     &Sent{Build: "30.0.2", At: at},
		Accepted: &at,
		Steps:    []string{StepUpload, StepAttach},
	}
	notes := WriteState("Release notes.\n", testTag, want)
	got, ok := ReadState(notes, testTag)
	if !ok {
		t.Fatalf("ReadState of what WriteState wrote: ok = false\n%s", notes)
	}
	a, _ := json.Marshal(got)
	want.Tag = testTag
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Errorf("round trip = %s, want %s", a, b)
	}
}

func TestBrokenStateIsRefusedAndLeftAlone(t *testing.T) {
	cases := map[string]string{
		"bad json":           "Notes.\n\n<!-- pal-state: {\"tag\": -->\n",
		"two lines of tag":   "Notes.\n\n<!-- pal-state: {\"tag\":\"v30.0.1\"} -->\n<!-- pal-state: {\"tag\":\"v30.0.1\"} -->\n",
		"two lines, one bad": "<!-- pal-state: {\"tag\":\"v30.0.9\"} -->\n<!-- pal-state: {\"tag\": -->\n",
	}
	for name, notes := range cases {
		if _, ok := ReadState(notes, testTag); ok {
			t.Errorf("%s: ReadState ok = true, want false", name)
		}
		if got := WriteState(notes, testTag, State{Hold: "x"}); got != notes {
			t.Errorf("%s: WriteState changed the notes:\n%q", name, got)
		}
	}
}

func TestWriteStateKeepsCRLF(t *testing.T) {
	notes := "A\r\n\r\n<!-- pal-state: {\"tag\":\"v30.0.1\"} -->\r\nB\r\n"
	got := WriteState(notes, testTag, State{Hold: "x"})
	want := "A\r\n\r\n<!-- pal-state: {\"tag\":\"v30.0.1\",\"hold\":\"x\"} -->\r\nB\r\n"
	if got != want {
		t.Errorf("WriteState on CRLF notes:\n%q\nwant\n%q", got, want)
	}
}

func TestWriteStateAppendsTheLine(t *testing.T) {
	const line = `<!-- pal-state: {"tag":"v30.0.1","hold":"x"} -->`
	cases := map[string]string{
		"":        line,
		"A\n":     "A\n" + line,
		"A":       "A\n\n" + line,
		"A\n\n\n": "A\n\n\n" + line,
		"A\r\n":   "A\r\n" + line,
	}
	for notes, want := range cases {
		if got := WriteState(notes, testTag, State{Hold: "x"}); got != want {
			t.Errorf("WriteState(%q) = %q, want %q", notes, got, want)
		}
	}
}

func TestZeroStateAddsNothing(t *testing.T) {
	for _, notes := range []string{"", "A\n", "A"} {
		if got := WriteState(notes, testTag, State{}); got != notes {
			t.Errorf("WriteState(%q, zero) = %q, want it unchanged", notes, got)
		}
	}
}

func TestFinishRecordsEachStepOnce(t *testing.T) {
	var st State
	if st.Done(StepUpload) {
		t.Fatal("Done on an empty state = true")
	}
	st.Finish(StepUpload)
	st.Finish(StepUpload)
	if !st.Done(StepUpload) || st.Done(StepWebsite) {
		t.Errorf("steps = %v", st.Steps)
	}
	if len(st.Steps) != 1 {
		t.Errorf("steps = %v, want one entry", st.Steps)
	}
}

func TestTitleIsTheAltStorePALIssue(t *testing.T) {
	if got := Title("v30.0.1"); got != "Release v30.0.1: AltStore PAL" {
		t.Errorf("Title = %q", got)
	}
	if !palTitleRe.MatchString(Title("v30.0.1")) {
		t.Error("palTitleRe refuses its own title")
	}
	for _, title := range []string{"Release v30.0.1: manual steps", "Release v30.0.1: AltStore PAL (old)"} {
		if palTitleRe.MatchString(title) {
			t.Errorf("palTitleRe accepts %q", title)
		}
	}
}

func TestWriteStateIsStableOnRewrite(t *testing.T) {
	once := WriteState("A\n", testTag, State{Steps: []string{StepUpload}})
	if !strings.Contains(once, `"steps":["upload"]`) {
		t.Fatalf("steps not written: %q", once)
	}
	if twice := WriteState(once, testTag, State{Steps: []string{StepUpload}}); twice != once {
		t.Errorf("rewrite changed the notes:\n%q\nwant\n%q", twice, once)
	}
}

// A line of another release is foreign: it reads as nothing, so the notes of a
// finished release copied into a new one don't stop the new one.
func TestForeignLineReadsAsEmpty(t *testing.T) {
	notes := "Notes.\n<!-- pal-state: {\"tag\":\"v30.0.0\",\"hold\":\"stopped\",\"steps\":[\"upload\",\"attach\",\"website\"],\"notified\":[\"k\"]} -->\n"
	st, ok := ReadState(notes, testTag)
	if !ok || !emptyJSON(t, st) {
		t.Errorf("ReadState of a copied line = %+v, %v; want the empty state", st, ok)
	}
}

// A line without a tag is foreign too, as the lines of older versions are.
func TestUntaggedLineIsForeign(t *testing.T) {
	notes := "Notes.\n<!-- pal-state: {\"steps\":[\"upload\"]} -->\n"
	if st, ok := ReadState(notes, testTag); !ok || !emptyJSON(t, st) {
		t.Errorf("untagged line = %+v, %v; want the empty state", st, ok)
	}
}

// The first write replaces a foreign line in place rather than appending a second.
func TestWriteReplacesAForeignLine(t *testing.T) {
	notes := "Notes.\n\n<!-- pal-state: {\"tag\":\"v30.0.0\",\"hold\":\"stopped\"} -->\nMore.\n"
	got := WriteState(notes, testTag, State{Steps: []string{StepUpload}})
	want := "Notes.\n\n<!-- pal-state: {\"tag\":\"v30.0.1\",\"steps\":[\"upload\"]} -->\nMore.\n"
	if got != want {
		t.Errorf("WriteState over a foreign line:\n%q\nwant\n%q", got, want)
	}
}

// Several foreign lines are replaced by one, and the own line wins over them.
func TestWriteDropsForeignLinesAroundOwnLine(t *testing.T) {
	notes := "A\n<!-- pal-state: {\"tag\":\"v30.0.0\",\"hold\":\"x\"} -->\n" +
		"<!-- pal-state: {\"tag\":\"v30.0.1\",\"steps\":[\"upload\"]} -->\n" +
		"<!-- pal-state: {\"tag\":\"v29.0.0\"} -->\nB\n"
	st, ok := ReadState(notes, testTag)
	if !ok || !st.Done(StepUpload) || st.Hold != "" {
		t.Fatalf("ReadState = %+v, %v; want the own line", st, ok)
	}
	got := WriteState(notes, testTag, State{Steps: []string{StepUpload, StepAttach}})
	want := "A\n<!-- pal-state: {\"tag\":\"v30.0.1\",\"steps\":[\"upload\",\"attach\"]} -->\nB\n"
	if got != want {
		t.Errorf("WriteState with foreign and own lines:\n%q\nwant\n%q", got, want)
	}
}

// Foreign lines alone are replaced by one, the first one's place.
func TestWriteKeepsOneForeignPlace(t *testing.T) {
	notes := "<!-- pal-state: {\"tag\":\"v30.0.0\"} -->\n<!-- pal-state: {\"tag\":\"v29.0.0\"} -->\n"
	got := WriteState(notes, testTag, State{Hold: "x"})
	want := "<!-- pal-state: {\"tag\":\"v30.0.1\",\"hold\":\"x\"} -->\n"
	if got != want {
		t.Errorf("WriteState over two foreign lines:\n%q\nwant\n%q", got, want)
	}
}

// Whitespace around a state line is part of the line, not a reason to miss it.
func TestStateLineMatchesWithSpacesAndTabs(t *testing.T) {
	notes := "A\n  <!-- pal-state: {\"tag\":\"v30.0.1\",\"hold\":\"x\"} -->  \nB\n"
	st, ok := ReadState(notes, testTag)
	if !ok || st.Hold != "x" {
		t.Fatalf("ReadState = %+v, %v; want hold x", st, ok)
	}
	got := WriteState(notes, testTag, State{Hold: "y"})
	if strings.Count(got, "pal-state") != 1 || !strings.Contains(got, `"hold":"y"`) {
		t.Errorf("WriteState = %q; want one line with hold y", got)
	}
}
