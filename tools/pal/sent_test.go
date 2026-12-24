package main

import (
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

// sentBody is the checklist after -sent: the upload box ticked and the build
// recorded as sent at sentAt.
func sentBody(build string, sentAt time.Time) string {
	body := checklist.SetState(palBody, checklist.State{Sent: &checklist.Sent{Build: build, At: sentAt}})
	return checklist.Tick(body, checklist.BoxUpload)
}

// expectHold fails unless the checklist holds the passes under key.
func (h *harness) expectHold(key string) {
	h.t.Helper()
	if _, st, _ := checklist.Parse(h.body()); st.Hold != key {
		h.t.Errorf("hold = %q, want %q", st.Hold, key)
	}
}

// TestSentRecordsBuildAndTime: -sent records the build it was given, or the
// version's own number, which is what resign builds by default.
func TestSentRecordsBuildAndTime(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-build", "30.0.2"}, "30.0.2"},
		{nil, "30.0.1"},
	} {
		h := newHarness(t, false)
		args := append([]string{"uploaded", "-tag", testTag, "-sent"}, tc.args...)
		if code, _, errOut := runMain(h, args...); code != 0 {
			t.Fatalf("%q: exit = %d: %s", args, code, errOut)
		}
		h.expectTicks(checklist.BoxUpload)
		if _, st, _ := checklist.Parse(h.body()); st.Sent == nil || st.Sent.Build != tc.want || !st.Sent.At.Equal(testNow) {
			t.Errorf("%q: sent = %+v, want build %s at %v", args, st.Sent, tc.want, testNow)
		}
	}
}

// TestSentBuildWaitsUntilListed: an older build that Apple lists doesn't stand
// in for the sent one.
func TestSentBuildWaitsUntilListed(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body = sentBody("30.0.2", testNow.Add(-time.Hour))
	h.asc.builds = []fakeBuild{{id: "b1", number: "30.0.1", state: "VALID"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("uploaded, waiting for Apple to list build 30.0.2")
	h.expectComments(0, "")
	h.noAppleWrites()
}

// TestSentBuildIsUsedExactly: the sent build is the one prepared, not the older
// valid build listed beside it.
func TestSentBuildIsUsedExactly(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body = sentBody("30.0.2", testNow.Add(-time.Hour))
	h.asc.builds = []fakeBuild{{id: "b2", number: "30.0.2", state: "VALID"}, {id: "b1", number: "30.0.1", state: "VALID"}}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectComments(1, "build 30.0.2")
	if got := h.asc.versions[0].build; got != "b2" {
		t.Errorf("version build = %q, want b2", got)
	}
}

// TestSentBuildComparesNumbersByParts: 30.0.02 is the build sent as 30.0.2.
func TestSentBuildComparesNumbersByParts(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body = sentBody("30.0.2", testNow.Add(-time.Hour))
	h.asc.builds = []fakeBuild{{id: "b2", number: "30.0.02", state: "VALID"}}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if got := h.asc.versions[0].build; got != "b2" {
		t.Errorf("version build = %q, want b2", got)
	}
}

// TestSentBuildFailedHoldsWithoutFallback: Apple refusing the sent build holds
// the pass, and an older valid build is never prepared in its place.
func TestSentBuildFailedHoldsWithoutFallback(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body = sentBody("30.0.2", testNow.Add(-time.Hour))
	h.asc.builds = []fakeBuild{{id: "b2", number: "30.0.2", state: "FAILED"}, {id: "b1", number: "30.0.1", state: "VALID"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("Apple could not process build 30.0.2, see the comment")
	h.expectComments(1, "could not process build 30.0.2")
	h.expectHold("build-invalid:30.0.1:30.0.2")
	h.noAppleWrites()
}

// TestSentBuildExpiredHoldsWithoutFallback: an expired sent build is not
// replaced by an older valid one.
func TestSentBuildExpiredHoldsWithoutFallback(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body = sentBody("30.0.2", testNow.Add(-time.Hour))
	h.asc.builds = []fakeBuild{{id: "b2", number: "30.0.2", state: "VALID", expired: true}, {id: "b1", number: "30.0.1", state: "VALID"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectComments(1, "build 30.0.2")
	h.expectHold("build-invalid:30.0.1:30.0.2")
	h.noAppleWrites()
}

// TestHigherBuildSupersedesSent: a build numbered above the sent one is a later
// hand upload, so the pass prepares it instead of waiting or holding.
func TestHigherBuildSupersedesSent(t *testing.T) {
	cases := map[string][]fakeBuild{
		"sent not listed": {{id: "b3", number: "30.0.3", state: "VALID"}, {id: "b1", number: "30.0.1", state: "VALID"}},
		"sent failed": {{id: "b3", number: "30.0.3", state: "VALID"}, {id: "b2", number: "30.0.2", state: "FAILED"},
			{id: "b1", number: "30.0.1", state: "VALID"}},
	}
	for name, builds := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, false)
			h.gh.issue.body = sentBody("30.0.2", testNow.Add(-time.Hour))
			h.asc.builds = builds
			if code := h.run(false); code != 0 {
				t.Fatalf("exit = %d", code)
			}
			if got := h.asc.versions[0].build; got != "b3" {
				t.Errorf("version build = %q, want b3", got)
			}
		})
	}
}

// TestSentBuildMissingAfter24HoursHolds: a build Apple still doesn't list a day
// after its upload comments once and holds the passes.
func TestSentBuildMissingAfter24HoursHolds(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body = sentBody("30.0.2", testNow.Add(-25*time.Hour))
	h.asc.builds = []fakeBuild{{id: "b1", number: "30.0.1", state: "VALID"}}
	for range 2 {
		if code := h.run(true); code != 0 {
			t.Fatalf("exit = %d", code)
		}
	}
	h.expectStatus("Apple has not listed build 30.0.2 in 24 hours, see the comment")
	h.expectComments(1, "build 30.0.2")
	h.expectHold("upload-missing:30.0.2")
	h.noAppleWrites()
}

// TestSentBuildWithin24HoursWaits: before the day is out, the pass only waits.
func TestSentBuildWithin24HoursWaits(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body = sentBody("30.0.2", testNow.Add(-23*time.Hour))
	h.asc.builds = []fakeBuild{{id: "b1", number: "30.0.1", state: "VALID"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("uploaded, waiting for Apple to list build 30.0.2")
	h.expectComments(0, "")
}

// TestFailedBuildThenDispatchWaitsForTheNewOne: after a FAILED build holds,
// a dispatch with build N uploads it, and the reconcile of that run waits for N
// without a comment or a hold while Apple still lists only the failed build.
func TestFailedBuildThenDispatchWaitsForTheNewOne(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{{id: "b1", number: "30.0.1", state: "FAILED"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("first pass: exit = %d", code)
	}
	h.expectComments(1, "could not process build 30.0.1")
	if _, st, _ := checklist.Parse(h.body()); st.Hold == "" {
		t.Fatal("first pass did not hold on the failed build")
	}
	// the dispatch: plan -force clears the hold, the upload sends build 30.0.2
	if code, _, errOut := runMain(h, "plan", "-force"); code != 0 {
		t.Fatalf("plan: exit = %d: %s", code, errOut)
	}
	if code, _, errOut := runMain(h, "uploaded", "-tag", testTag, "-build", "30.0.2", "-sent"); code != 0 {
		t.Fatalf("uploaded: exit = %d: %s", code, errOut)
	}
	if code := h.run(true); code != 0 {
		t.Fatalf("reconcile: exit = %d", code)
	}
	h.expectStatus("uploaded, waiting for Apple to list build 30.0.2")
	h.expectComments(1, "could not process build 30.0.1")
	h.expectHold("")
	h.noAppleWrites()
}

// TestHoldSetsItsStatus: a hold says so in the status line, and an upload that
// runs while it is set leaves the status alone and still ticks its box.
func TestHoldSetsItsStatus(t *testing.T) {
	h := newHarness(t, false)
	if code, _, errOut := runMain(h, "hold", "-tag", testTag, "-reason", "upload failed"); code != 0 {
		t.Fatalf("hold: exit = %d: %s", code, errOut)
	}
	h.expectStatus("on hold, see the comment")
	h.asc.builds = []fakeBuild{validBuild}
	if code, _, errOut := runMain(h, "uploaded", "-tag", testTag, "-build", "3", "-mark"); code != 0 {
		t.Fatalf("uploaded: exit = %d: %s", code, errOut)
	}
	h.expectStatus("on hold, see the comment")
	h.expectTicks(checklist.BoxUpload)
}

// TestPlanForceClearsHoldAndPassWritesStatus: -force lifts the hold, so the
// next pass writes its own status.
func TestPlanForceClearsHoldAndPassWritesStatus(t *testing.T) {
	h := newHarness(t, false)
	runMain(h, "hold", "-tag", testTag, "-reason", "upload failed")
	if code, _, errOut := runMain(h, "plan", "-force"); code != 0 {
		t.Fatalf("plan: exit = %d: %s", code, errOut)
	}
	h.asc.builds = []fakeBuild{validBuild}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("ready in App Store Connect, waiting for the submission")
}
