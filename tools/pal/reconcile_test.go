package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

var errAttach = errors.New("fetch failed")

var validBuild = fakeBuild{id: "b3", number: "3", state: "VALID"}

// Each test drives one pass, or two where a second pass is the point, through
// the real clients against the fakes.

func TestNoBuildWaitsForTheUpload(t *testing.T) {
	h := newHarness(t, false)
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("waiting for the upload")
	h.noAppleWrites()
	h.expectComments(0, "")
}

func TestProcessingBuildWaits(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{{id: "b3", number: "3", state: "PROCESSING"}}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("Apple is processing the build")
	h.noAppleWrites()
}

func TestInvalidBuildCommentsOnceAndHolds(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{{id: "b3", number: "3", state: "INVALID"}}
	for range 2 {
		if code := h.run(false); code != 0 {
			t.Fatalf("exit = %d", code)
		}
	}
	h.expectComments(1, "could not process build 3")
	if !strings.Contains(h.body(), `"hold":"build-invalid:30.0.1:3"`) {
		t.Errorf("state has no hold:\n%s", h.body())
	}
	h.noAppleWrites()
}

func TestPrepareWithoutSubmitCreatesNoSubmission(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if n := len(h.asc.writesTo("POST", "/v1/appStoreVersions")); n != 1 {
		t.Errorf("version creates = %d, want 1", n)
	}
	created := h.asc.writesTo("POST", "/v1/appStoreVersions")[0].body
	a := attrsOf(created)
	if a["reviewType"] != "NOTARIZATION" || a["releaseType"] != "MANUAL" || a["versionString"] != "30.0.1" {
		t.Errorf("created with %v", a)
	}
	if n := len(h.asc.writesTo("PATCH", "/v1/appStoreVersions/v-1/relationships/build")); n != 1 {
		t.Errorf("build sets = %d, want 1", n)
	}
	if got := h.asc.locs["v-1"][0].whatsNew; got == "" {
		t.Error("What's New not set")
	}
	for _, c := range h.asc.writes {
		if strings.Contains(c.path, "reviewSubmission") {
			t.Errorf("a submission write without -submit: %s %s", c.method, c.path)
		}
	}
	h.expectComments(1, "is ready in [App Store Connect]")
	h.expectStatus("ready in App Store Connect, waiting for the submission")

	// The second pass finds the version as it was left and writes nothing.
	before := len(h.asc.writes)
	if code := h.run(false); code != 0 {
		t.Fatalf("second exit = %d", code)
	}
	if len(h.asc.writes) != before {
		t.Errorf("second pass wrote %d requests, want none", len(h.asc.writes)-before)
	}
	h.expectComments(1, "")
}

func TestPrepareWithSubmitSendsTheSubmissionInOrder(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	var order []string
	for _, c := range h.asc.writes {
		order = append(order, c.method+" "+c.path)
	}
	want := []string{
		"POST /v1/appStoreVersions",
		"PATCH /v1/appStoreVersions/v-1/relationships/build",
		"PATCH /v1/appStoreVersionLocalizations/loc-2",
		"POST /v1/reviewSubmissions",
		"POST /v1/reviewSubmissionItems",
		"PATCH /v1/reviewSubmissions/s-3",
	}
	if strings.Join(order, "\n") != strings.Join(want, "\n") {
		t.Errorf("writes:\n%s\nwant:\n%s", strings.Join(order, "\n"), strings.Join(want, "\n"))
	}
	h.expectTicks(checklist.BoxUpload, checklist.BoxSubmit)
	h.expectStatus("submitted to Apple, waiting for its review")
}

func TestFirstVersionRefusesWhatsNewAndStillPrepares(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.whatsNewStatus = 409
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectComments(1, "is ready in [App Store Connect]")
}

func TestReviewTypeThatDoesNotReadBackHolds(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.keepReview = true
	if code := h.run(true); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	h.expectComments(1, "did not read back")
	if !strings.Contains(h.body(), `"hold":"error:readback"`) {
		t.Errorf("no hold:\n%s", h.body())
	}
	if n := len(h.asc.writesTo("POST", "/v1/reviewSubmissions")); n != 0 {
		t.Errorf("a submission was created after a failed readback")
	}
}

func TestOlderVersionInReviewBlocksWithoutWrites(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-0", vs: "30.0.0", state: "WAITING_FOR_REVIEW"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("waiting for 30.0.0 with Apple or an open message")
	h.noAppleWrites()
	h.expectComments(1, "waits for 30.0.0")
}

func TestOlderEditableVersionIsRenamedByOnePatch(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-0", vs: "30.0.0", state: "PREPARE_FOR_SUBMISSION",
		review: "NOTARIZATION", release: "MANUAL"}}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	renames := 0
	for _, c := range h.asc.writesTo("PATCH", "/v1/appStoreVersions/v-0") {
		if attrsOf(c.body)["versionString"] == "30.0.1" {
			renames++
		}
	}
	if renames != 1 {
		t.Errorf("renames = %d, want 1", renames)
	}
	if n := len(h.asc.writesTo("POST", "/v1/appStoreVersions")); n != 0 {
		t.Errorf("a version was created instead of renamed")
	}
}

func TestHigherEditableVersionIsNotRenamed(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-0", vs: "30.0.2", state: "PREPARE_FOR_SUBMISSION"}}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if n := len(h.asc.writesTo("PATCH", "/v1/appStoreVersions/v-0")); n != 0 {
		t.Errorf("the higher version was written %d times, want 0", n)
	}
	if n := len(h.asc.writesTo("POST", "/v1/appStoreVersions")); n != 1 {
		t.Errorf("creates = %d, want 1", n)
	}
}

func TestRejectedCommentsOnceWithoutHold(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "REJECTED", build: "b3"}}
	for range 2 {
		if code := h.run(true); code != 0 {
			t.Fatalf("exit = %d", code)
		}
	}
	h.expectComments(1, "rejected 30.0.1")
	if strings.Contains(h.body(), `"hold"`) {
		t.Error("a rejection holds the passes; it must keep polling")
	}
	h.noAppleWrites()
}

func TestAcceptedWithoutPackageWaits(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "ACCEPTED", build: "b3"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("accepted, waiting for Apple's package")
	h.noAppleWrites()
	h.expectComments(0, "")
}

func TestAcceptedWithPackageAttachesDispatchesAndCloses(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body = checklist.Tick(palBody, checklist.BoxUpload) // ticked by uploaded -mark, before the pass
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "ACCEPTED", build: "b3"}}
	h.asc.pkgs["v-1"] = "adp-9"
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if len(h.attached) != 1 || h.attached[0] != "adp-9 v30.0.1" {
		t.Errorf("attach calls = %q, want one for adp-9 v30.0.1", h.attached)
	}
	if len(h.gh.dispatched) != 1 || h.gh.dispatched[0] != "master" {
		t.Errorf("dispatches = %q, want one on master", h.gh.dispatched)
	}
	h.expectTicks(checklist.BoxUpload, checklist.BoxSubmit, checklist.BoxAttach, checklist.BoxWebsite)
	if h.gh.issue.state != "closed" {
		t.Errorf("issue state = %q, want closed", h.gh.issue.state)
	}
}

func TestAnotherSectionsUntickedBoxKeepsTheIssueOpen(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body += "\n## Other\n\n- [ ] unrelated\n"
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "ACCEPTED", build: "b3"}}
	h.asc.pkgs["v-1"] = "adp-9"
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if h.gh.issue.state != "open" {
		t.Errorf("issue closed with an unticked box elsewhere")
	}
	if len(h.gh.dispatched) != 1 {
		t.Errorf("the website was not dispatched")
	}
}

func TestAttachFailureTicksSubmitOnlyAndCommentsOnce(t *testing.T) {
	h := newHarness(t, false)
	h.attachErr = errAttach
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "ACCEPTED", build: "b3"}}
	h.asc.pkgs["v-1"] = "adp-9"
	for range 2 {
		if code := h.run(true); code != 1 {
			t.Fatalf("exit = %d, want 1", code)
		}
	}
	h.expectTicks(checklist.BoxUpload, checklist.BoxSubmit)
	h.expectComments(1, "could not be fetched and attached")
	if len(h.gh.dispatched) != 0 {
		t.Error("the website was dispatched after a failed attach")
	}
}

func TestForbiddenKeyCommentsAndHolds(t *testing.T) {
	h := newHarness(t, false)
	h.asc.forbid = true
	if code := h.run(true); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	h.expectComments(1, "refused the key")
	if !strings.Contains(h.body(), `"hold":"forbidden"`) {
		t.Errorf("no hold:\n%s", h.body())
	}
}

func TestTransientErrorExitsZeroWithoutComment(t *testing.T) {
	h := newHarness(t, false)
	h.asc.limit = true
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	h.expectComments(0, "")
	if strings.Contains(h.body(), `"hold"`) {
		t.Error("a transient error held the passes")
	}
}

func TestDryRunSendsNoWriteToEitherServer(t *testing.T) {
	h := newHarness(t, true)
	h.asc.builds = []fakeBuild{validBuild}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.noAppleWrites()
	if len(h.gh.writes) != 0 {
		t.Errorf("GitHub writes = %q, want none", h.gh.writes)
	}
	if !strings.Contains(h.out.String(), "would: create version 30.0.1") {
		t.Errorf("log does not say what it would write:\n%s", h.out.String())
	}
}

func TestFailedSaveBeforeCommentPostsNothing(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{{id: "b3", number: "3", state: "INVALID"}}
	h.gh.failPatch = true
	if code := h.run(false); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	h.expectComments(0, "")
}

func TestFailedCommentIsNeverPostedTwice(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{{id: "b3", number: "3", state: "INVALID"}}
	h.gh.failComment = true
	if code := h.run(false); code != 1 {
		t.Fatalf("first exit = %d, want 1", code)
	}
	h.gh.failComment = false
	if code := h.run(false); code != 0 {
		t.Fatalf("second exit = %d, want 0", code)
	}
	h.expectComments(0, "")
}

func TestOpenEmptySubmissionIsReused(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.subs = []*fakeSub{{id: "s-0", state: "READY_FOR_REVIEW"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if n := len(h.asc.writesTo("POST", "/v1/reviewSubmissions")); n != 0 {
		t.Errorf("created %d submissions, want the empty one reused", n)
	}
	if n := len(h.asc.writesTo("PATCH", "/v1/reviewSubmissions/s-0")); n != 1 {
		t.Errorf("submit writes to s-0 = %d, want 1", n)
	}
	h.expectTicks(checklist.BoxUpload, checklist.BoxSubmit)
}

func TestSubmissionHoldingAnotherItemHolds(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.subs = []*fakeSub{{id: "s-0", state: "READY_FOR_REVIEW", items: []string{"v-other"}}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectComments(1, "holds an item other than")
	if n := len(h.asc.writesTo("PATCH", "/v1/reviewSubmissions/s-0")); n != 0 {
		t.Error("a submission holding another item was submitted")
	}
}

func TestUnreadableSectionIsAnError(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body = "## AltStore PAL\n\nold wording\n"
	if code := h.run(false); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	h.noAppleWrites()
}
