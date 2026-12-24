package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

// finishedNotes are the notes of a finished release, state line and all, as a
// person copies them into the notes of the next release.
func finishedNotes(t *testing.T) string {
	t.Helper()
	return checklist.WriteState("## Notes\n- Old.\n", "v30.0.0", checklist.State{
		Hold:     "stopped",
		Notified: []string{"ready:30.0.0:3"},
		Steps:    []string{checklist.StepUpload, checklist.StepAttach, checklist.StepWebsite},
	})
}

// stateLines counts the state lines in the release notes.
func stateLines(h *harness) int {
	return strings.Count(h.gh.releaseBody, "<!-- pal-state:")
}

// TestCopiedNotesDoNotStopAPlan: the steps, hold and keys of another release
// don't decide this one.
func TestCopiedNotesDoNotStopAPlan(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.gh.releaseBody = finishedNotes(t)
	_, out, errOut := runMain(h, "plan", "-tag", testTag)
	if out != "tag=v30.0.1\nversion=30.0.1\nupload=true\nreconcile=true\n" {
		t.Errorf("outputs %q (%s)", out, errOut)
	}
}

// TestCopiedNotesSentRecordReplacesTheForeignLine: the first write of this
// release replaces the copied line, and the copied hold doesn't come with it.
func TestCopiedNotesSentRecordReplacesTheForeignLine(t *testing.T) {
	h := newHarness(t, false)
	h.gh.releaseBody = finishedNotes(t)
	if code, _, errOut := runMain(h, "uploaded", "-tag", testTag, "-build", "3", "-sent"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	st := h.state()
	if !st.Done(checklist.StepUpload) || st.Hold != "" || len(st.Notified) != 0 || st.Tag != testTag {
		t.Errorf("state = %+v, want this release's upload only", st)
	}
	if n := stateLines(h); n != 1 {
		t.Errorf("state lines = %d, want 1", n)
	}
}

// TestCopiedNotesFullPassPublishes: a full pass on copied notes attaches and
// dispatches this release, as its own steps are still open.
func TestCopiedNotesFullPassPublishes(t *testing.T) {
	h := newHarness(t, false)
	h.gh.releaseBody = finishedNotes(t)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "ACCEPTED", build: "b3"}}
	h.asc.pkgs["v-1"] = "adp-9"
	if code := h.run(true); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if len(h.attached) != 1 || len(h.gh.dispatched) != 1 {
		t.Errorf("attached %q, dispatched %q; want one each", h.attached, h.gh.dispatched)
	}
	h.expectTicks(checklist.StepUpload, checklist.StepAttach, checklist.StepWebsite)
	if n := stateLines(h); n != 1 || h.state().Hold != "" {
		t.Errorf("state lines = %d, state %+v", n, h.state())
	}
}

// TestUploadRecordedMeansNoUpload: with the upload step recorded and the
// package attached, the plan asks for no upload but still reconciles.
func TestUploadRecordedMeansNoUpload(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.setState(checklist.State{Steps: []string{checklist.StepUpload}})
	_, out, _ := runMain(h, "plan", "-tag", testTag)
	if out != "tag=v30.0.1\nversion=30.0.1\nupload=false\nreconcile=true\n" {
		t.Errorf("outputs %q", out)
	}
}

// TestTransientCloseWarnsAndExitsZero: a 502 closing the release's issue is
// retried by the next hourly pass, which closes it.
func TestTransientCloseWarnsAndExitsZero(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issuesStatus = 502
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.Contains(h.out.String(), "warning: closing the issue") {
		t.Errorf("no warning: %s", h.out.String())
	}
	h.noAppleWrites()
}

// TestFailedCloseFailsTheRun: a refused close is not retried quietly.
func TestFailedCloseFailsTheRun(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issuesStatus = 403
	if code := h.run(false); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(h.out.String(), "error: closing the issue") {
		t.Errorf("no error line: %s", h.out.String())
	}
}

// TestTransientSaveWarnsAndSendsNothing: a failed state save is redone by the
// next pass, and an alert whose key wasn't saved is never sent.
func TestTransientSaveWarnsAndSendsNothing(t *testing.T) {
	h := newHarness(t, false)
	h.gh.failPatch = true
	h.asc.builds = []fakeBuild{validBuild} // records the upload step, so the pass writes
	if code := h.run(false); code != 0 {
		t.Fatalf("quiet pass: exit = %d, want 0", code)
	}
	if !strings.Contains(h.out.String(), "warning: saving the release state") {
		t.Errorf("no warning: %s", h.out.String())
	}

	h.asc.builds = []fakeBuild{{id: "b3", number: "3", state: "INVALID"}}
	if code := h.run(false); code != 0 {
		t.Fatalf("alert pass: exit = %d, want 0", code)
	}
	h.expectComments(0, "")
}

// TestTransientSaveFailsSentLoudly: a 500 saving the upload leaves the upload
// unrecorded and fails the run, so the job is never told it was recorded.
func TestTransientSaveFailsSentLoudly(t *testing.T) {
	h := newHarness(t, false)
	h.gh.failPatch = true
	code, _, errOut := runMain(h, "uploaded", "-tag", testTag, "-build", "3", "-sent")
	if code != 1 {
		t.Fatalf("exit = %d, want 1: %s", code, errOut)
	}
	if h.state().Done(checklist.StepUpload) {
		t.Errorf("the upload was recorded despite the failed save")
	}
}

// TestStopOverHoldForgetsItsComment: stopping a held release forgets the
// hold's key, so the same failure comments again once the release resumes.
func TestStopOverHoldForgetsItsComment(t *testing.T) {
	h := newHarness(t, false)
	h.setState(checklist.State{Hold: "error:attach", Notified: []string{"error:attach", "ready:30.0.1:3"}})
	if code, _, errOut := runMain(h, "plan", "-tag", testTag, "-stop"); code != 0 {
		t.Fatalf("stop: exit %d: %s", code, errOut)
	}
	st := h.state()
	if st.Hold != "stopped" || slices.Contains(st.Notified, "error:attach") || !slices.Contains(st.Notified, "ready:30.0.1:3") {
		t.Errorf("after stop: %+v", st)
	}
	if code, _, errOut := runMain(h, "plan", "-tag", testTag, "-force"); code != 0 {
		t.Fatalf("resume: exit %d: %s", code, errOut)
	}
	if h.state().Hold != "" {
		t.Errorf("resume kept the stop")
	}
}

// TestFailedCloseOfReplacedIssueWarnsAndPlans: closing the older releases'
// issues is housekeeping; a failure is a warning, and the newest release is
// planned as usual.
func TestFailedCloseOfReplacedIssueWarnsAndPlans(t *testing.T) {
	for _, status := range []int{403, 502} {
		h := newHarness(t, false)
		h.gh.addRelease("v30.0.2", false, false)
		h.gh.issues = []*fakeIssue{{number: 1, title: checklist.Title(testTag), author: checklist.Author, state: "open"}}
		h.gh.issuesStatus = status
		code, out, errOut := runMain(h, "plan")
		if code != 0 || out != "tag=v30.0.2\nversion=30.0.2\nupload=false\nreconcile=true\n" {
			t.Errorf("status %d: exit %d, outputs %q", status, code, out)
		}
		if !strings.Contains(errOut, "::warning::") {
			t.Errorf("status %d: no warning: %s", status, errOut)
		}
	}
}
