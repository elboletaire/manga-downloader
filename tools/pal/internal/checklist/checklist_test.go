package checklist

import (
	"strings"
	"testing"
)

const palSection = `## AltStore PAL

The ` + "`AltStore PAL`" + ` workflow does these by itself, and nothing in the release waits for them. You only act when a comment here asks you to.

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
	for _, box := range []string{"upload", "submit", "attach", "website"} {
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
