package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/asc"
	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

// TestGitHubTransientReleaseWaitsWithoutHolding covers a 503 on the release read.
func TestGitHubTransientReleaseWaitsWithoutHolding(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.gh.releaseStatus = http.StatusServiceUnavailable
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	h.expectStatus(retryStatus)
	h.expectComments(0, "")
	if strings.Contains(h.body(), `"hold"`) {
		t.Error("a transient GitHub error held the passes")
	}
}

// TestGitHubReleaseFailureHoldsWithOneComment covers a non-transient release read.
func TestGitHubReleaseFailureHoldsWithOneComment(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.gh.releaseStatus = http.StatusNotFound
	if code := h.run(false); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	h.expectStatus("stopped, see the comment")
	h.expectComments(1, "stopped at the release step")
	if !strings.Contains(h.body(), `"hold":"error:release"`) {
		t.Errorf("no hold:\n%s", h.body())
	}
}

// TestWebsiteFailureKeepsAttachAndDoesNotReattach covers a failed dispatch
// after the package is attached: the next pass dispatches without attaching again.
func TestWebsiteFailureKeepsAttachAndDoesNotReattach(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "ACCEPTED", build: "b3"}}
	h.asc.pkgs["v-1"] = "adp-9"
	h.gh.dispatchStatus = http.StatusBadRequest
	if code := h.run(true); code != 1 {
		t.Fatalf("first exit = %d, want 1", code)
	}
	h.expectTicks(checklist.BoxUpload, checklist.BoxSubmit, checklist.BoxAttach)
	h.expectComments(1, "stopped at the website step")
	h.gh.dispatchStatus = 0
	if code := h.run(true); code != 0 {
		t.Fatalf("second exit = %d, want 0", code)
	}
	if len(h.attached) != 1 {
		t.Errorf("attach calls = %d, want 1", len(h.attached))
	}
	if len(h.gh.dispatched) != 1 {
		t.Errorf("dispatches = %d, want 1", len(h.gh.dispatched))
	}
	if h.gh.issue.state != "closed" {
		t.Errorf("issue not closed after the website was dispatched")
	}
}

// TestTransientDispatchWaitsWithStatus covers a 503 on the dispatch.
func TestTransientDispatchWaitsWithStatus(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "ACCEPTED", build: "b3"}}
	h.asc.pkgs["v-1"] = "adp-9"
	h.gh.dispatchStatus = http.StatusServiceUnavailable
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	h.expectStatus(retryStatus)
	h.expectComments(0, "")
}

// TestClosedChecklistIsRefused: a closed checklist is never reconciled.
func TestClosedChecklistIsRefused(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.gh.issue.state = "closed"
	if code := h.run(true); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	h.noAppleWrites()
}

// TestDryRunPublishSendsNothing: a dry run that reaches publish attaches and dispatches nothing.
func TestDryRunPublishSendsNothing(t *testing.T) {
	h := newHarness(t, true)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "ACCEPTED", build: "b3"}}
	h.asc.pkgs["v-1"] = "adp-9"
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if len(h.attached) != 0 {
		t.Errorf("attach ran in a dry run: %q", h.attached)
	}
	if len(h.gh.dispatched) != 0 || len(h.gh.writes) != 0 {
		t.Errorf("GitHub writes in a dry run: dispatched %q, writes %q", h.gh.dispatched, h.gh.writes)
	}
}

// TestDryRunStopsAfterPreparationWrites: a dry run whose preparation would
// write stops before the readback, so no submission is attempted.
func TestDryRunStopsAfterPreparationWrites(t *testing.T) {
	h := newHarness(t, true)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "PREPARE_FOR_SUBMISSION",
		review: "NOTARIZATION", release: "MANUAL"}}
	h.asc.locs["v-1"] = []*fakeLoc{{id: "loc-1", locale: "en-US"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(h.out.String(), "dry run: stopped here") {
		t.Errorf("no stop logged:\n%s", h.out.String())
	}
	if strings.Contains(h.out.String(), "would: add") || strings.Contains(h.out.String(), "would: submit") {
		t.Errorf("submission reached after a preparation write:\n%s", h.out.String())
	}
}

// TestDryRunStopsBeforeSubmitAfterAddVersion: after the refused AddVersion the
// pass stops, so Submit is never called.
func TestDryRunStopsBeforeSubmitAfterAddVersion(t *testing.T) {
	h := newHarness(t, true)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "PREPARE_FOR_SUBMISSION",
		review: "NOTARIZATION", release: "MANUAL", build: "b3"}}
	h.asc.locs["v-1"] = []*fakeLoc{{id: "loc-1", locale: "en-US", whatsNew: checklist.WhatsNew(h.gh.releaseBody)}}
	h.asc.subs = []*fakeSub{{id: "s-0", state: "READY_FOR_REVIEW"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(h.out.String(), "would: add") {
		t.Fatalf("the pass never reached AddVersion:\n%s", h.out.String())
	}
	if strings.Contains(h.out.String(), "would: submit") {
		t.Errorf("Submit was reached after a refused AddVersion:\n%s", h.out.String())
	}
}

// TestDeveloperRejectedWithSubmitSendsNothing: the owner removed it from review,
// so the pass does not resubmit it.
func TestDeveloperRejectedWithSubmitSendsNothing(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "DEVELOPER_REJECTED", build: "b3"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.noAppleWrites()
	h.expectStatus("removed from review, not resubmitted")
}

// TestInReviewStatesTickSubmitted: a version with Apple counts as submitted.
func TestInReviewStatesTickSubmitted(t *testing.T) {
	for _, state := range []string{"WAITING_FOR_REVIEW", "IN_REVIEW"} {
		t.Run(state, func(t *testing.T) {
			h := newHarness(t, false)
			h.asc.builds = []fakeBuild{validBuild}
			h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: state, build: "b3"}}
			if code := h.run(true); code != 0 {
				t.Fatalf("exit = %d", code)
			}
			h.expectTicks(checklist.BoxUpload, checklist.BoxSubmit)
			h.noAppleWrites()
		})
	}
}

// TestUnresolvedSubmissionRejectsVersion: an open message on the version's
// submission is a rejection, whatever the version state says.
func TestUnresolvedSubmissionRejectsVersion(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "REJECTED", build: "b3"}}
	h.asc.subs = []*fakeSub{{id: "s-0", state: "UNRESOLVED_ISSUES", items: []string{"v-1"}}}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("rejected by Apple, answer it in App Store Connect")
	h.expectComments(1, "rejected 30.0.1")
}

// TestUnresolvedOlderSubmissionBlocks: an older version whose submission has
// an open message holds the newer one.
func TestUnresolvedOlderSubmissionBlocks(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-0", vs: "30.0.0", state: "REJECTED"}}
	h.asc.subs = []*fakeSub{{id: "s-0", state: "UNRESOLVED_ISSUES", items: []string{"v-0"}}}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("waiting for 30.0.0 in Apple's review")
	h.noAppleWrites()
}

// TestRenamableRefusesVersionInASubmission: an editable older version in a
// submission keeps its number, and the new version is created.
func TestRenamableRefusesVersionInASubmission(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-0", vs: "30.0.0", state: "PREPARE_FOR_SUBMISSION",
		review: "NOTARIZATION", release: "MANUAL"}}
	h.asc.subs = []*fakeSub{{id: "s-0", state: "READY_FOR_REVIEW", items: []string{"v-0"}}}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if n := len(h.asc.writesTo("PATCH", "/v1/appStoreVersions/v-0")); n != 0 {
		t.Errorf("a version in a submission was renamed")
	}
	if n := len(h.asc.writesTo("POST", "/v1/appStoreVersions")); n != 1 {
		t.Errorf("creates = %d, want 1", n)
	}
}

// TestAcceptedOlderVersionIsNotRenamed: an accepted older version is not editable,
// so the new version is created.
func TestAcceptedOlderVersionIsNotRenamed(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-0", vs: "30.0.0", state: "ACCEPTED", build: "b3"}}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if n := len(h.asc.writesTo("PATCH", "/v1/appStoreVersions/v-0")); n != 0 {
		t.Errorf("the accepted version was written %d times", n)
	}
	if n := len(h.asc.writesTo("POST", "/v1/appStoreVersions")); n != 1 {
		t.Errorf("creates = %d, want 1", n)
	}
}

// TestEditableStates: only versions still with the owner are editable.
func TestEditableStates(t *testing.T) {
	for _, state := range []string{"ACCEPTED", "WAITING_FOR_REVIEW", "IN_REVIEW", "PENDING_DEVELOPER_RELEASE"} {
		if editable(state) {
			t.Errorf("editable(%s) = true, want false", state)
		}
	}
	for _, state := range []string{"PREPARE_FOR_SUBMISSION", "READY_FOR_REVIEW", "DEVELOPER_REJECTED", "REJECTED", "METADATA_REJECTED", "INVALID_BINARY"} {
		if !editable(state) {
			t.Errorf("editable(%s) = false, want true", state)
		}
	}
}

// TestHoldsOtherRefusesBeforeAddVersion: a submission with an item naming no
// version holds the pass before anything is added to it.
func TestHoldsOtherRefusesBeforeAddVersion(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.subs = []*fakeSub{{id: "s-0", state: "READY_FOR_REVIEW", items: []string{""}}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectComments(1, "holds an item other than")
	if n := len(h.asc.writesTo("POST", "/v1/reviewSubmissionItems")); n != 0 {
		t.Error("an item was added to a submission holding another item")
	}
	if n := len(h.asc.writesTo("PATCH", "/v1/reviewSubmissions/s-0")); n != 0 {
		t.Error("the submission was submitted")
	}
}

// TestTickedWebsiteIsNotDispatchedAgain: the website box records the dispatch.
func TestTickedWebsiteIsNotDispatchedAgain(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body = checklist.Tick(palBody, checklist.BoxWebsite)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "ACCEPTED", build: "b3"}}
	h.asc.pkgs["v-1"] = "adp-9"
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if len(h.gh.dispatched) != 0 {
		t.Errorf("dispatched again: %q", h.gh.dispatched)
	}
}

// TestUsableBuildSkipsExpiredBuilds: an expired newest build is not the one attached.
func TestUsableBuildSkipsExpiredBuilds(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{{id: "b4", number: "4", state: "VALID", expired: true}, validBuild}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if n := len(h.asc.writesTo("PATCH", "/v1/appStoreVersions/v-1/relationships/build")); n != 1 {
		t.Fatalf("build sets = %d, want 1", n)
	}
	if got := h.asc.writes[0]; got.method != "POST" {
		t.Errorf("first write = %s %s, want the version create", got.method, got.path)
	}
	for _, c := range h.asc.writesTo("PATCH", "/v1/appStoreVersions/v-1/relationships/build") {
		if c.body["data"].(map[string]any)["id"] != "b3" {
			t.Errorf("attached build %v, want b3", c.body["data"])
		}
	}
}

func TestUsableBuild(t *testing.T) {
	got, ok := usableBuild([]asc.Build{{ProcessingState: "VALID", Expired: true}, {ProcessingState: "PROCESSING"}})
	if ok {
		t.Errorf("usableBuild = %+v, want none", got)
	}
}

// TestReadbackEachFieldAlone: a read-back that differs in any one field holds the pass.
func TestReadbackEachFieldAlone(t *testing.T) {
	skews := map[string]func(*fakeVersion){
		"version string": func(v *fakeVersion) { v.vs = "30.0.9" },
		"build":          func(v *fakeVersion) { v.build = "b9" },
		"review type":    func(v *fakeVersion) { v.review = "APP_STORE" },
		"release type":   func(v *fakeVersion) { v.release = "AFTER_APPROVAL" },
	}
	for name, skew := range skews {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, false)
			h.asc.builds = []fakeBuild{validBuild}
			h.asc.skewRead = skew
			if code := h.run(true); code != 1 {
				t.Fatalf("exit = %d, want 1", code)
			}
			h.expectComments(1, "did not read back")
			if n := len(h.asc.writesTo("POST", "/v1/reviewSubmissions")); n != 0 {
				t.Error("a submission was created after a failed readback")
			}
		})
	}
}

// TestPlanSkipsAssetCheckWhenUploadTicked: a ticked upload box means the upload
// is done, so the release is not read for its asset.
func TestPlanSkipsAssetCheckWhenUploadTicked(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.gh.issue.body = checklist.Tick(palBody, checklist.BoxUpload)
	code, out, _ := runMain(h, "plan")
	if code != 0 || !strings.Contains(out, "upload=false\n") {
		t.Fatalf("exit %d, outputs %q", code, out)
	}
	if slices.ContainsFunc(h.gh.reads, func(p string) bool { return strings.Contains(p, "/releases/") }) {
		t.Error("the release was read although upload is ticked")
	}
}

// TestSentTicksUploadWithoutAppleAccess: -sent marks the upload from the workflow
// without asking App Store Connect.
func TestSentTicksUploadWithoutAppleAccess(t *testing.T) {
	h := newHarness(t, false)
	h.env = map[string]string{"GITHUB_TOKEN": "gh-secret", "GITHUB_REPOSITORY": testRepo}
	code, _, errOut := runMain(h, "uploaded", "-tag", testTag, "-sent")
	if code != 0 {
		t.Fatalf("exit = %d: %s", code, errOut)
	}
	h.expectTicks(checklist.BoxUpload)
	h.expectStatus("uploaded, waiting for Apple to list it")
	if len(h.asc.gets)+len(h.asc.writes) != 0 {
		t.Errorf("App Store Connect was called with -sent")
	}
}

func TestSentWithMarkOrBuildIsUsageError(t *testing.T) {
	h := newHarness(t, false)
	for _, args := range [][]string{
		{"uploaded", "-tag", testTag, "-sent", "-mark"},
		{"uploaded", "-tag", testTag, "-sent", "-build", "3"},
	} {
		if code, _, _ := runMain(h, args...); code != 2 {
			t.Errorf("%q: exit = %d, want 2", args, code)
		}
	}
}

// TestUploadTickedWithoutBuildWaits: after -sent, a build Apple hasn't listed yet
// is a wait, not an error.
func TestUploadTickedWithoutBuildWaits(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.body = checklist.Tick(palBody, checklist.BoxUpload)
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	h.expectStatus("uploaded, waiting for Apple to list it")
	h.expectComments(0, "")
}

// TestUploadTickedWhenBuildIsListed: any build Apple lists ticks upload, whatever its state.
func TestUploadTickedWhenBuildIsListed(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{{id: "b3", number: "3", state: "PROCESSING"}}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectTicks(checklist.BoxUpload)
}

// TestWithAppleIgnoresFailedLaterBuild: a failed newer build doesn't hide a version with Apple.
func TestWithAppleIgnoresFailedLaterBuild(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{{id: "b4", number: "4", state: "INVALID"}, validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "WAITING_FOR_REVIEW", build: "b3"}}
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("with Apple")
	h.expectComments(0, "")
	h.expectTicks(checklist.BoxUpload, checklist.BoxSubmit)
}

// TestPackageIgnoresProcessingBuild: a package is attached whatever the
// newest build is doing.
func TestPackageIgnoresProcessingBuild(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{{id: "b4", number: "4", state: "PROCESSING"}, validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "ACCEPTED", build: "b3"}}
	h.asc.pkgs["v-1"] = "adp-9"
	if code := h.run(true); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if len(h.attached) != 1 {
		t.Errorf("attach calls = %d, want 1", len(h.attached))
	}
}

// TestPlanForceDryRunReportsWithoutEditing: -force -dry-run answers as if the hold were gone.
func TestPlanForceDryRunReportsWithoutEditing(t *testing.T) {
	h := newHarness(t, true)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.gh.issue.body = checklist.SetState(palBody, checklist.State{Hold: "error:attach"})
	code, out, _ := runMain(h, "plan", "-force", "-dry-run")
	if code != 0 || !strings.Contains(out, "upload=true\nreconcile=true\n") {
		t.Fatalf("exit %d, outputs %q", code, out)
	}
	if _, st, _ := checklist.Parse(h.body()); st.Hold != "error:attach" {
		t.Errorf("a dry run cleared the hold")
	}
	if len(h.gh.writes) != 0 {
		t.Errorf("GitHub writes = %q, want none", h.gh.writes)
	}
}

// TestPlanForceDropsTheNotifiedKey: after -force, the same failure comments again.
func TestPlanForceDropsTheNotifiedKey(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{{id: "b3", number: "3", state: "INVALID"}}
	h.run(false)
	h.expectComments(1, "")
	if code, _, _ := runMain(h, "plan", "-force"); code != 0 {
		t.Fatalf("plan exit = %d", code)
	}
	h.run(false)
	h.expectComments(2, "")
}

// TestPlanTransientGitHubExitsZeroWithEmptyOutputs: plan waits out a GitHub outage.
func TestPlanTransientGitHubExitsZeroWithEmptyOutputs(t *testing.T) {
	h := newHarness(t, false)
	h.gh.listStatus = http.StatusServiceUnavailable
	code, out, _ := runMain(h, "plan")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	want := "tag=\nversion=\nissue=\nupload=false\nreconcile=false\n"
	if out != want {
		t.Errorf("outputs %q, want %q", out, want)
	}
}

// TestPlanIgnoresClosedChecklist: a closed checklist gives no outputs, even by tag.
func TestPlanIgnoresClosedChecklist(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.state = "closed"
	_, out, _ := runMain(h, "plan", "-tag", testTag)
	if out != "tag=\nversion=\nissue=\nupload=false\nreconcile=false\n" {
		t.Errorf("closed checklist gave outputs %q", out)
	}
}

// TestNewASCErrorDoesNotPrintTheKeyPath: a missing key file is reported without its path.
func TestNewASCErrorDoesNotPrintTheKeyPath(t *testing.T) {
	h := newHarness(t, false)
	h.env["ASC_KEY_PATH"] = "/nonexistent/secret-key-path.p8"
	code, _, errOut := runMain(h, "uploaded", "-tag", testTag)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if strings.Contains(errOut, "secret-key-path") {
		t.Errorf("the key path was printed: %s", errOut)
	}
	if !strings.Contains(errOut, "loading the App Store Connect key failed") {
		t.Errorf("no fixed message: %s", errOut)
	}
}

// TestUploadedTransientAppleWritesUnknownAndExitsZero: an Apple blip must not
// hold the release, so the job is told the answer is unknown.
func TestUploadedTransientAppleWritesUnknownAndExitsZero(t *testing.T) {
	h := newHarness(t, false)
	h.asc.limit = true
	code, out, errOut := runMain(h, "uploaded", "-tag", testTag)
	if code != 0 || out != "exists=unknown\n" {
		t.Fatalf("exit %d, outputs %q", code, out)
	}
	if !strings.Contains(errOut, "warning") {
		t.Errorf("no warning: %s", errOut)
	}
}

// TestUploadedNonTransientAppleExitsOneWithoutOutput: any other error still fails.
func TestUploadedNonTransientAppleExitsOneWithoutOutput(t *testing.T) {
	h := newHarness(t, false)
	h.asc.forbid = true
	code, out, _ := runMain(h, "uploaded", "-tag", testTag)
	if code != 1 || out != "" {
		t.Fatalf("exit %d, outputs %q; want 1 and none", code, out)
	}
}

// TestUploadedMarkGitHubTransientWritesExistsFirst: exists=true is written
// before the marking, so the job still learns the build exists.
func TestUploadedMarkGitHubTransientWritesExistsFirst(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.gh.listStatus = http.StatusServiceUnavailable
	code, out, _ := runMain(h, "uploaded", "-tag", testTag, "-build", "3", "-mark")
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if out != "exists=true\n" {
		t.Errorf("outputs %q, want exists=true", out)
	}
}

// TestHoldReasonWithURLReadsWell: the workflow's run URL as the reason.
func TestHoldReasonWithURLReadsWell(t *testing.T) {
	h := newHarness(t, false)
	const url = "https://github.com/elboletaire/manga-downloader/actions/runs/42"
	if code, _, errOut := runMain(h, "hold", "-tag", testTag, "-reason", url); code != 0 {
		t.Fatalf("exit = %d: %s", code, errOut)
	}
	h.expectComments(1, "@elboletaire: the AltStore PAL pass is on hold: "+url+". ")
	if _, st, _ := checklist.Parse(h.body()); st.Hold != "hold:"+url {
		t.Errorf("hold = %q", st.Hold)
	}
}

// TestUnresolvedOnOwnVersionRejectsBeforeWrites: a version still in preparation
// whose submission has an open message is refused before anything is written.
func TestUnresolvedOnOwnVersionRejectsBeforeWrites(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	h.asc.versions = []*fakeVersion{{id: "v-1", vs: "30.0.1", state: "PREPARE_FOR_SUBMISSION"}}
	h.asc.subs = []*fakeSub{{id: "s-0", state: "UNRESOLVED_ISSUES", items: []string{"v-1"}}}
	if code := h.run(false); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	h.expectStatus("rejected by Apple, answer it in App Store Connect")
	h.noAppleWrites()
}
