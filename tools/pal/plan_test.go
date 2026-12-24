package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

// planNoIssue is the output key the plan no longer writes.
const planNoIssue = "issue="

func TestPlanDefaultFloorLeavesLastManualAlone(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.after = ""
	_, out, _ := runMain(h, "plan")
	if out != "tag=\nversion=\nupload=false\nreconcile=false\n" {
		t.Errorf("no tag: outputs %q, want nothing", out)
	}
	if len(h.gh.writes) != 0 {
		t.Errorf("writes = %q, want none", h.gh.writes)
	}
	_, out, _ = runMain(h, "plan", "-tag", testTag)
	if out != "tag=v30.0.1\nversion=30.0.1\nupload=true\nreconcile=true\n" {
		t.Errorf("-tag: outputs %q", out)
	}
}

func TestPlanPlansTheNewestAndClosesTheOlderIssue(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.gh.addRelease("v30.0.2", false, false)
	h.gh.issues = []*fakeIssue{{number: 1, title: checklist.Title(testTag), author: checklist.Author, state: "open"}}
	code, out, _ := runMain(h, "plan")
	if code != 0 || out != "tag=v30.0.2\nversion=30.0.2\nupload=false\nreconcile=true\n" {
		t.Fatalf("exit %d, outputs %q", code, out)
	}
	if strings.Contains(out, planNoIssue) {
		t.Errorf("outputs carry an issue: %q", out)
	}
	if h.gh.issue(1).state != "closed" {
		t.Errorf("the older release's issue is %s, want closed", h.gh.issue(1).state)
	}
	h.expectComments(1, "Replaced by v30.0.2: AltStore PAL can skip versions.")
}

func TestPlanDryRunClosesNothingOfTheOlderIssue(t *testing.T) {
	h := newHarness(t, true)
	h.gh.addRelease("v30.0.2", false, false)
	h.gh.issues = []*fakeIssue{{number: 1, title: checklist.Title(testTag), author: checklist.Author, state: "open"}}
	if code, out, _ := runMain(h, "plan", "-dry-run"); code != 0 || !strings.HasPrefix(out, "tag=v30.0.2\n") {
		t.Fatalf("exit %d, outputs %q", code, out)
	}
	if h.gh.issue(1).state != "open" || len(h.gh.writes) != 0 {
		t.Errorf("a dry run wrote: issue %s, writes %q", h.gh.issue(1).state, h.gh.writes)
	}
}

func TestPlanSkipsDraftsAndPreReleases(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.gh.addRelease("v30.0.3", false, true)
	h.gh.addRelease("v30.0.4", true, false)
	if _, out, _ := runMain(h, "plan"); !strings.HasPrefix(out, "tag=v30.0.1\n") {
		t.Errorf("no tag: outputs %q, want v30.0.1", out)
	}
	if _, out, _ := runMain(h, "plan", "-tag", "v30.0.3"); out != "tag=\nversion=\nupload=false\nreconcile=false\n" {
		t.Errorf("pre-release by tag: outputs %q, want nothing", out)
	}
}

func TestPlanWithWebsiteDoneRunsNothing(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.setState(checklist.State{Steps: []string{checklist.StepUpload, checklist.StepAttach, checklist.StepWebsite}})
	if _, out, _ := runMain(h, "plan", "-tag", testTag); out != "tag=v30.0.1\nversion=30.0.1\nupload=false\nreconcile=false\n" {
		t.Errorf("outputs %q, want both booleans false", out)
	}
}

func TestPlanWithUnreadableStateRunsNothingAndWritesNothing(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.gh.releaseBody = "Notes.\n<!-- pal-state: {\"tag\":\"v30.0.1\"} -->\n<!-- pal-state: {\"tag\":\"v30.0.1\"} -->\n"
	code, out, errOut := runMain(h, "plan", "-tag", testTag, "-force")
	if code != 0 || out != "tag=\nversion=\nupload=false\nreconcile=false\n" {
		t.Errorf("exit %d, outputs %q", code, out)
	}
	if !strings.Contains(errOut, "::warning::the pal-state line in v30.0.1's release notes can't be read") {
		t.Errorf("no warning naming the release: %q", errOut)
	}
	if len(h.gh.writes) != 0 {
		t.Errorf("writes = %q, want none", h.gh.writes)
	}
}

func TestPlanStopHoldsWithoutAnIssueAndForceResumes(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	code, out, errOut := runMain(h, "plan", "-tag", testTag, "-stop")
	if code != 0 || out != "tag=v30.0.1\nversion=30.0.1\nupload=false\nreconcile=false\n" {
		t.Fatalf("exit %d, outputs %q: %s", code, out, errOut)
	}
	if h.state().Hold != "stopped" {
		t.Errorf("hold = %q, want stopped", h.state().Hold)
	}
	if want := []string{"PATCH /repos/" + testRepo + "/releases/42"}; !slices.Equal(h.gh.writes, want) {
		t.Errorf("writes = %q, want only the release edit", h.gh.writes)
	}
	if len(h.gh.issues) != 0 || len(h.gh.comments) != 0 {
		t.Errorf("a stop opened an issue or sent a message: %d, %q", len(h.gh.issues), h.gh.comments)
	}

	_, out, _ = runMain(h, "plan", "-tag", testTag, "-force")
	if out != "tag=v30.0.1\nversion=30.0.1\nupload=true\nreconcile=true\n" {
		t.Errorf("-force: outputs %q", out)
	}
	if h.state().Hold != "" {
		t.Errorf("-force kept the stop: hold %q", h.state().Hold)
	}
}

// TestStopWinsOverForce: the workflow passes -force on every run by hand, so
// a -stop next to it still holds the release.
func TestStopWinsOverForce(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.setState(checklist.State{Hold: "error:attach"})
	_, out, _ := runMain(h, "plan", "-tag", testTag, "-stop", "-force")
	if out != "tag=v30.0.1\nversion=30.0.1\nupload=false\nreconcile=false\n" {
		t.Errorf("outputs %q, want both booleans false", out)
	}
	if h.state().Hold != "stopped" {
		t.Errorf("hold = %q, want stopped", h.state().Hold)
	}
}

// TestHeldWithoutForceRunsNothing: a hold stops the release until a run by
// hand clears it, and reconcile stays false meanwhile.
func TestHeldWithoutForceRunsNothing(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.setState(checklist.State{Hold: "error:attach"})
	if _, out, _ := runMain(h, "plan", "-tag", testTag); out != "tag=v30.0.1\nversion=30.0.1\nupload=false\nreconcile=false\n" {
		t.Errorf("outputs %q", out)
	}
	if h.state().Hold != "error:attach" {
		t.Errorf("a plan without -force cleared the hold")
	}
}

// TestStopDryRunWritesNothing: -stop -dry-run reports the stop and edits nothing.
func TestStopDryRunWritesNothing(t *testing.T) {
	h := newHarness(t, true)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	_, out, _ := runMain(h, "plan", "-tag", testTag, "-stop", "-dry-run")
	if out != "tag=v30.0.1\nversion=30.0.1\nupload=false\nreconcile=false\n" {
		t.Errorf("outputs %q", out)
	}
	if len(h.gh.writes) != 0 || h.state().Hold != "" {
		t.Errorf("a dry run stopped the release: writes %q, hold %q", h.gh.writes, h.state().Hold)
	}
}
