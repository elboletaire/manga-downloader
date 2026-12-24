package checklist

import (
	"strings"
	"testing"
)

const palSection = `## AltStore PAL

The ` + "`AltStore PAL`" + ` workflow does these by itself, and nothing in the release waits for them. What each step does, and how to do one by hand, is in the [checklist](https://example.com/SKILL.md#checklist-b-each-release). You only act when a comment here asks you to.

- [ ] Store build uploaded to App Store Connect <!-- pal:upload -->
- [ ] Submitted to Apple for notarization <!-- pal:submit -->
- [ ] Accepted by Apple, and its package attached to the release <!-- pal:attach -->
- [ ] Website deployed with the new version <!-- pal:website -->

Status: waiting for the upload <!-- pal:status -->
<!-- pal-state: {} -->`

const oldBody = `Opened automatically for v30.0.1. Close it by hand once the steps below are done.

## AltStore PAL

Nothing in the release waits for these. The steps are in the [checklist](https://example.com).

- [ ] Build and upload the store build from the tag
- [ ] Submit it for notarization in App Store Connect
`

// wrap puts the section between two other sections, as another workflow may.
func wrap(section string) string {
	return "Opened automatically for v30.1.0.\n\n## Signing\n\n- [ ] Sign it\n\n" + section + "\n\n## Notes\n\nDone.\n"
}

func TestParseSection(t *testing.T) {
	boxes, st, ok := Parse(wrap(palSection))
	if !ok {
		t.Fatal("Parse: ok = false, want true")
	}
	if len(boxes) != 4 {
		t.Errorf("boxes = %v, want the four PAL boxes", boxes)
	}
	for name, ticked := range boxes {
		if ticked {
			t.Errorf("box %s ticked, want unticked", name)
		}
	}
	if st.Hold != "" || len(st.Notified) != 0 {
		t.Errorf("state = %+v, want empty", st)
	}
}

func TestParseRefusesAnIncompleteSection(t *testing.T) {
	cases := map[string]string{
		"renamed heading":   strings.Replace(palSection, "## AltStore PAL", "## AltStore", 1),
		"no status line":    strings.Replace(palSection, "<!-- pal:status -->", "", 1),
		"two status lines":  palSection + "\nStatus: again <!-- pal:status -->",
		"no state line":     strings.Replace(palSection, "<!-- pal-state: {} -->", "", 1),
		"broken state":      strings.Replace(palSection, "{}", "{", 1),
		"box twice":         palSection + "\n- [ ] Again <!-- pal:upload -->",
		"box marker absent": strings.Replace(palSection, "<!-- pal:attach -->", "", 1),
	}
	for name, section := range cases {
		if _, _, ok := Parse(wrap(section)); ok {
			t.Errorf("%s: Parse ok = true, want false", name)
		}
	}
}

func TestEditsStayInsideTheSection(t *testing.T) {
	// a box with the same marker outside the section must not be ticked
	body := strings.Replace(wrap(palSection), "- [ ] Sign it", "- [ ] Sign it <!-- pal:upload -->", 1)
	got := Tick(body, "upload")
	want := strings.Replace(body, "- [ ] Store build", "- [x] Store build", 1)
	if got != want {
		t.Errorf("Tick changed a line outside the section:\n%s", got)
	}
}

func TestTickChangesOnlyItsLine(t *testing.T) {
	body := wrap(palSection)
	got := Tick(body, "upload")
	want := strings.Replace(body, "- [ ] Store build", "- [x] Store build", 1)
	if got != want {
		t.Errorf("Tick(upload) changed more than its line:\n%s", got)
	}
	boxes, _, _ := Parse(got)
	if !boxes["upload"] || boxes["submit"] {
		t.Errorf("boxes after Tick = %v", boxes)
	}
	if Tick(got, "upload") != got {
		t.Error("Tick on a ticked box changed the body")
	}
	if Tick(body, "missing") != body {
		t.Error("Tick on an unknown box changed the body")
	}
}

func TestAllTicked(t *testing.T) {
	body := wrap(palSection)
	if AllTicked(body) {
		t.Fatal("AllTicked = true with unticked boxes")
	}
	for _, box := range []string{BoxUpload, BoxSubmit, BoxAttach, BoxWebsite} {
		body = Tick(body, box)
	}
	// the "Sign it" box above the section is unticked too
	if AllTicked(body) {
		t.Error("AllTicked = true while a box outside the section is unticked")
	}
	if !AllTicked(strings.Replace(body, "- [ ] Sign it", "- [x] Sign it", 1)) {
		t.Error("AllTicked = false with every box ticked")
	}
}

func TestSetStatusKeepsTheRest(t *testing.T) {
	body := wrap(palSection)
	got := SetStatus(body, "with Apple")
	want := strings.Replace(body,
		"Status: waiting for the upload <!-- pal:status -->",
		"Status: with Apple <!-- pal:status -->", 1)
	if got != want {
		t.Errorf("SetStatus changed more than its line:\n%s", got)
	}
	if SetStatus(got, "with Apple") != got {
		t.Error("SetStatus with the same text changed the body")
	}
}

func TestSetStatusSanitisesTheText(t *testing.T) {
	got := SetStatus(wrap(palSection), "line one\nline <<!--!-- two --> end")
	var status string
	for _, line := range strings.Split(got, "\n") {
		if strings.HasPrefix(line, "Status: ") {
			status = line
		}
	}
	if strings.Count(status, "<!--") != 1 || strings.Count(status, "-->") != 1 {
		t.Errorf("status line keeps comment markers in its text: %q", status)
	}
	if !strings.HasPrefix(status, "Status: line one line &lt;&lt;!--!-- two --&gt; end ") || !strings.HasSuffix(status, statusMark) {
		t.Errorf("status line = %q", status)
	}
	if _, _, ok := Parse(got); !ok {
		t.Error("the sanitised status made the section unparsable")
	}
}

func TestSetStateRoundTrip(t *testing.T) {
	body := wrap(palSection)
	st := State{Hold: "rejected", Notified: []string{"rejected:1.2.3"}}
	got := SetState(body, st)
	want := strings.Replace(body, "<!-- pal-state: {} -->",
		`<!-- pal-state: {"hold":"rejected","notified":["rejected:1.2.3"]} -->`, 1)
	if got != want {
		t.Fatalf("SetState:\n%s", got)
	}
	_, back, ok := Parse(got)
	if !ok || back.Hold != st.Hold || len(back.Notified) != 1 || back.Notified[0] != st.Notified[0] {
		t.Errorf("Parse after SetState = %+v, %v", back, ok)
	}
}

// Every edit of a CRLF body gives the CRLF body of the LF edit.
func TestCRLFBodies(t *testing.T) {
	lf := wrap(palSection)
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")
	toCRLF := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }

	boxes, _, ok := Parse(crlf)
	if !ok || len(boxes) != 4 {
		t.Fatalf("Parse of a CRLF body: ok = %v, boxes = %v", ok, boxes)
	}
	if got, want := Tick(crlf, BoxUpload), toCRLF(Tick(lf, BoxUpload)); got != want {
		t.Errorf("Tick on CRLF:\n%q\nwant\n%q", got, want)
	}
	if got, want := SetStatus(crlf, "with Apple"), toCRLF(SetStatus(lf, "with Apple")); got != want {
		t.Errorf("SetStatus on CRLF:\n%q\nwant\n%q", got, want)
	}
	st := State{Hold: "x"}
	if got, want := SetState(crlf, st), toCRLF(SetState(lf, st)); got != want {
		t.Errorf("SetState on CRLF:\n%q\nwant\n%q", got, want)
	}
}

func TestOldWordingIsNeverEdited(t *testing.T) {
	if _, _, ok := Parse(oldBody); ok {
		t.Fatal("Parse of the old wording: ok = true, want false")
	}
	if Tick(oldBody, "upload") != oldBody {
		t.Error("Tick edited the old wording")
	}
	if SetStatus(oldBody, "x") != oldBody {
		t.Error("SetStatus edited the old wording")
	}
	if SetState(oldBody, State{Hold: "x"}) != oldBody {
		t.Error("SetState edited the old wording")
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v30.1.0", "v30.0.9", true},
		{"v30.0.9", "v30.1.0", false},
		{"v31.0.0", "v30.9.9", true},
		{"v30.0.1", "v30.0.1", false},
	}
	for _, c := range cases {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%s, %s) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
