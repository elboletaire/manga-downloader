package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

// outsideState returns notes without their state line, CRs included.
func outsideState(notes string) string {
	var keep []string
	for _, line := range strings.SplitAfter(notes, "\n") {
		if !strings.HasPrefix(line, "<!-- pal-state:") {
			keep = append(keep, line)
		}
	}
	return strings.Join(keep, "")
}

// submitWrites counts the requests that submit a review.
func submitWrites(h *harness) int {
	n := 0
	for _, c := range h.asc.writes {
		if c.method == "PATCH" && strings.HasPrefix(c.path, "/v1/reviewSubmissions/") {
			n++
		}
	}
	return n
}

// TestQuietPathOpensNoIssue: with the variable on, a release goes from the
// upload to the website without an issue or a message, and its notes keep
// their bytes outside the state line.
func TestQuietPathOpensNoIssue(t *testing.T) {
	h := newHarness(t, false)
	h.gh.releaseBody = "## Notes\r\n- A fix.\r\n"
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	notes := h.gh.releaseBody

	if code, _, errOut := runMain(h, "uploaded", "-tag", testTag, "-build", "3", "-sent"); code != 0 {
		t.Fatalf("uploaded: exit %d: %s", code, errOut)
	}
	h.asc.builds = []fakeBuild{validBuild}
	if code := h.run(true); code != 0 {
		t.Fatalf("submit pass: exit %d", code)
	}
	h.asc.versions[0].state = "ACCEPTED"
	h.asc.pkgs[h.asc.versions[0].id] = "adp-9"
	if code := h.run(true); code != 0 {
		t.Fatalf("publish pass: exit %d", code)
	}

	h.expectTicks(checklist.StepUpload, checklist.StepAttach, checklist.StepWebsite)
	if len(h.gh.issues) != 0 || len(h.gh.comments) != 0 {
		t.Errorf("issues %d, messages %q: want none", len(h.gh.issues), h.gh.comments)
	}
	for _, w := range h.gh.writes {
		if strings.Contains(w, "/issues") {
			t.Errorf("an issue write: %s", w)
		}
	}
	if got := outsideState(h.body()); got != outsideState(notes) {
		t.Errorf("notes outside the state line changed:\n%q\nwant\n%q", got, outsideState(notes))
	}
}

// TestReadyWithoutSubmitOpensOneIssueThenCloses: the owner gets one issue when
// the version is ready, a repeat pass adds nothing, and the issue closes once
// Apple has the version.
func TestReadyWithoutSubmitOpensOneIssueThenCloses(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if len(h.gh.issues) != 1 {
		t.Fatalf("issues = %d, want 1", len(h.gh.issues))
	}
	is := h.gh.issues[0]
	if is.title != checklist.Title(testTag) || is.state != "open" || !slices.Equal(is.assignees, []string{"elboletaire"}) {
		t.Errorf("issue = %+v", is)
	}
	h.expectComments(1, "is ready")

	if code := h.run(false); code != 0 {
		t.Fatalf("repeat exit %d", code)
	}
	if len(h.gh.issues) != 1 || len(h.gh.comments) != 1 {
		t.Errorf("a repeat pass added issues %d or messages %d", len(h.gh.issues), len(h.gh.comments))
	}

	h.asc.versions[0].state = "WAITING_FOR_REVIEW"
	if code := h.run(false); code != 0 {
		t.Fatalf("with-Apple exit %d", code)
	}
	if is.state != "closed" {
		t.Errorf("issue is %s once Apple has the version, want closed", is.state)
	}
}

// TestVariableOnAfterReadySubmitsOnceAndCloses: the variable turned on after
// the ready issue opened submits on the next pass and closes the issue.
func TestVariableOnAfterReadySubmitsOnceAndCloses(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.run(false)
	h.expectComments(1, "is ready")

	if code := h.run(true); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if n := submitWrites(h); n != 1 {
		t.Errorf("submit writes = %d, want 1", n)
	}
	if h.gh.issues[0].state != "closed" {
		t.Errorf("issue is %s, want closed", h.gh.issues[0].state)
	}
	h.expectComments(1, "is ready")
}

// TestHoldIssueSurvivesUploadAndReopens: a hold opens one issue, uploads
// leave it open, and a closed issue is reopened by the next alert, not
// replaced.
func TestHoldIssueSurvivesUploadAndReopens(t *testing.T) {
	h := newHarness(t, false)
	if code, _, errOut := runMain(h, "hold", "-tag", testTag, "-reason", "upload failed"); code != 0 {
		t.Fatalf("hold: exit %d: %s", code, errOut)
	}
	if len(h.gh.issues) != 1 || h.gh.issues[0].state != "open" {
		t.Fatalf("issues = %+v, want one open", h.gh.issues)
	}
	runMain(h, "uploaded", "-tag", testTag, "-build", "3", "-sent")
	h.asc.builds = []fakeBuild{validBuild}
	runMain(h, "uploaded", "-tag", testTag, "-build", "3", "-mark")
	if h.gh.issues[0].state != "open" {
		t.Errorf("an upload closed the hold's issue")
	}

	h.gh.issues[0].state = "closed"
	h.asc.builds = []fakeBuild{{id: "b4", number: "4", state: "INVALID"}}
	if code := h.run(false); code != 0 {
		t.Fatalf("reconcile exit %d", code)
	}
	if len(h.gh.issues) != 1 {
		t.Errorf("issues = %d, want the one reopened", len(h.gh.issues))
	}
	if h.gh.issues[0].state != "open" {
		t.Errorf("the new alert did not reopen the issue")
	}
	h.expectComments(2, "upload failed")
}

// TestDryRunOfEveryCommandWritesNothing: no command writes to either server in
// a dry run, whatever it would do.
func TestDryRunOfEveryCommandWritesNothing(t *testing.T) {
	cases := [][]string{
		{"plan", "-dry-run"},
		{"plan", "-tag", testTag, "-stop", "-dry-run"},
		{"plan", "-tag", testTag, "-force", "-dry-run"},
		{"uploaded", "-tag", testTag, "-build", "3", "-mark", "-dry-run"},
		{"uploaded", "-tag", testTag, "-build", "3", "-sent", "-dry-run"},
		{"hold", "-tag", testTag, "-reason", "x", "-dry-run"},
		{"reconcile", "-tag", testTag, "-submit", "-dry-run"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			h := newHarness(t, true)
			h.asc.builds = []fakeBuild{validBuild}
			h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
			h.gh.addRelease("v30.0.2", false, false)
			h.gh.issues = []*fakeIssue{{number: 1, title: checklist.Title(testTag), author: checklist.Author, state: "open"}}
			h.setState(checklist.State{Hold: "error:x"})
			runMain(h, args...)
			if len(h.gh.writes) != 0 {
				t.Errorf("GitHub writes = %q, want none", h.gh.writes)
			}
			h.noAppleWrites()
		})
	}
}
