package checklist

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// isZero reports whether st writes as the empty state, "{}".
func isZero(t *testing.T, st State) bool {
	t.Helper()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) == "{}"
}

func TestReadStateWithoutALineIsEmpty(t *testing.T) {
	st, ok := ReadState("Release notes.\n")
	if !ok || !isZero(t, st) {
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
	notes := WriteState("Release notes.\n", want)
	got, ok := ReadState(notes)
	if !ok {
		t.Fatalf("ReadState of what WriteState wrote: ok = false\n%s", notes)
	}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Errorf("round trip = %s, want %s", a, b)
	}
}

func TestBrokenStateIsRefusedAndLeftAlone(t *testing.T) {
	cases := map[string]string{
		"bad json":  "Notes.\n\n<!-- pal-state: {\"hold\": -->\n",
		"two lines": "Notes.\n\n<!-- pal-state: {} -->\n<!-- pal-state: {} -->\n",
	}
	for name, notes := range cases {
		if _, ok := ReadState(notes); ok {
			t.Errorf("%s: ReadState ok = true, want false", name)
		}
		if got := WriteState(notes, State{Hold: "x"}); got != notes {
			t.Errorf("%s: WriteState changed the notes:\n%q", name, got)
		}
	}
}

func TestWriteStateKeepsCRLF(t *testing.T) {
	notes := "A\r\n\r\n<!-- pal-state: {} -->\r\nB\r\n"
	got := WriteState(notes, State{Hold: "x"})
	want := "A\r\n\r\n<!-- pal-state: {\"hold\":\"x\"} -->\r\nB\r\n"
	if got != want {
		t.Errorf("WriteState on CRLF notes:\n%q\nwant\n%q", got, want)
	}
}

func TestWriteStateAppendsTheLine(t *testing.T) {
	const line = `<!-- pal-state: {"hold":"x"} -->`
	cases := map[string]string{
		"":        line,
		"A\n":     "A\n" + line,
		"A":       "A\n\n" + line,
		"A\n\n\n": "A\n\n\n" + line,
		"A\r\n":   "A\r\n" + line,
	}
	for notes, want := range cases {
		if got := WriteState(notes, State{Hold: "x"}); got != want {
			t.Errorf("WriteState(%q) = %q, want %q", notes, got, want)
		}
	}
}

func TestZeroStateAddsNothing(t *testing.T) {
	for _, notes := range []string{"", "A\n", "A"} {
		if got := WriteState(notes, State{}); got != notes {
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
	for _, title := range []string{"Release v30.0.1: an old title", "Release v30.0.1: AltStore PAL (old)"} {
		if palTitleRe.MatchString(title) {
			t.Errorf("palTitleRe accepts %q", title)
		}
	}
}

func TestWriteStateIsStableOnRewrite(t *testing.T) {
	once := WriteState("A\n", State{Steps: []string{StepUpload}})
	if !strings.Contains(once, `"steps":["upload"]`) {
		t.Fatalf("steps not written: %q", once)
	}
	if twice := WriteState(once, State{Steps: []string{StepUpload}}); twice != once {
		t.Errorf("rewrite changed the notes:\n%q\nwant\n%q", twice, once)
	}
}
