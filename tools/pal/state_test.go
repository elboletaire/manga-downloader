package main

import (
	"strings"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

// countComments returns how many comments contain text.
func (h *harness) countComments(text string) int {
	n := 0
	for _, c := range h.gh.comments {
		if strings.Contains(c, text) {
			n++
		}
	}
	return n
}

// TestPendingAppleReleaseIsAccepted: a version Apple accepted and is about to
// release waits for its package, with no hold.
func TestPendingAppleReleaseIsAccepted(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "PENDING_APPLE_RELEASE", build: "b3"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("accepted, waiting for Apple's package")
	h.expectHold("")
	h.expectComments(0, "")
	h.noAppleWrites()
}

// TestReplacedVersionOnlyReports: a version replaced by a newer one gets a
// status and nothing else.
func TestReplacedVersionOnlyReports(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "REPLACED_WITH_NEW_VERSION", build: "b3"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("replaced with a newer version, nothing to do")
	h.expectHold("")
	h.expectComments(0, "")
	h.noAppleWrites()
}

// TestRejectionCommentsAgainAfterAResubmission: a rejection is commented once
// per resubmission, so a second rejection is not silent.
func TestRejectionCommentsAgainAfterAResubmission(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "REJECTED", build: "b3"}}
	h.run(true)
	h.expectComments(1, "rejected 30.0.1")
	h.asc.versions[0].state = "WAITING_FOR_REVIEW"
	h.run(true)
	h.asc.versions[0].state = "REJECTED"
	h.run(true)
	if n := h.countComments("rejected 30.0.1"); n != 2 {
		t.Errorf("rejection comments = %d, want 2", n)
	}
	h.expectHold("")
}

// TestBlockedByCommentsAgainOnceNothingBlocks: a version held back by an older
// one comments again when it is blocked anew, after nothing blocked it.
func TestBlockedByCommentsAgainOnceNothingBlocks(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-0", vs: "30.0.0", state: "WAITING_FOR_REVIEW"}}
	h.run(false)
	h.expectComments(1, "waits for 30.0.0")
	h.asc.versions[0].state = "READY_FOR_DISTRIBUTION"
	h.run(false)
	h.asc.versions[0].state = "WAITING_FOR_REVIEW"
	h.run(false)
	if n := h.countComments("waits for 30.0.0"); n != 2 {
		t.Errorf("blocked-by comments = %d, want 2", n)
	}
}

// TestAcceptedWithoutPackageCommentsOnceAfterADay: Apple accepted the version
// but no package came. The first pass records when it was seen; a day later one
// comment asks for the marketplace link, with no hold.
func TestAcceptedWithoutPackageCommentsOnceAfterADay(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "ACCEPTED", build: "b3"}}
	h.run(true)
	if _, st, _ := checklist.Parse(h.body()); st.Accepted == nil || !st.Accepted.Equal(testNow) {
		t.Fatalf("accepted = %v, want %v", st.Accepted, testNow)
	}
	h.run(true)
	h.expectComments(0, "")
	h.now = h.now.Add(25 * time.Hour)
	for range 2 {
		h.run(true)
	}
	h.expectStatus("accepted, waiting for Apple's package")
	h.expectComments(1, "marketplace")
	h.expectHold("")
	h.noAppleWrites()
}

// TestReadyCommentsAgainForAnotherBuild: the ready comment names its build, so
// a new build of the same version comments again, and a repeat doesn't.
func TestReadyCommentsAgainForAnotherBuild(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.run(false)
	h.expectComments(1, "build 3")
	h.asc.builds = []fakeBuild{{id: "b4", number: "4", state: "VALID"}}
	h.run(false)
	h.run(false)
	if n := h.countComments("build 4"); n != 1 {
		t.Errorf("ready comments for build 4 = %d, want 1", n)
	}
	h.expectComments(2, "")
}

// TestUploadedMatchesBuildByParts: a build asked for as 30.0.02 is the listed
// 30.0.2.
func TestUploadedMatchesBuildByParts(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{{id: "b2", number: "30.0.2", state: "VALID"}}
	code, out, _ := runMain(h, "uploaded", "-tag", testTag, "-build", "30.0.02")
	if code != 0 || out != "exists=true\n" {
		t.Errorf("exit %d, outputs %q, want exists=true", code, out)
	}
}
