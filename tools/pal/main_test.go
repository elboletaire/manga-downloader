package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

// runMain runs one command against the harness and returns its status and output.
func runMain(h *harness, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), args, h.config(&out, &errOut))
	return code, out.String(), errOut.String()
}

func TestPlanPrintsWhatTheWorkflowNeeds(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	code, out, _ := runMain(h, "plan")
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	want := "tag=v30.0.1\nversion=30.0.1\nissue=1\nupload=true\nreconcile=true\n"
	if out != want {
		t.Errorf("outputs:\n%s\nwant:\n%s", out, want)
	}
}

func TestPlanWithoutIssueOrAssetSaysNothing(t *testing.T) {
	h := newHarness(t, false)
	h.gh.issue.state = "closed"
	code, out, _ := runMain(h, "plan")
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	want := "tag=\nversion=\nissue=\nupload=false\nreconcile=false\n"
	if out != want {
		t.Errorf("no issue:\n%s\nwant:\n%s", out, want)
	}

	h = newHarness(t, false)
	if _, out, _ := runMain(h, "plan"); !strings.Contains(out, "upload=false\nreconcile=true\n") {
		t.Errorf("no asset: outputs\n%s", out)
	}
}

func TestPlanHoldStopsUntilForce(t *testing.T) {
	h := newHarness(t, false)
	h.gh.assets = []string{"manga-downloader-ios-v30.0.1.ipa"}
	h.gh.issue.body = checklist.SetState(palBody, checklist.State{Hold: "error:attach"})

	_, out, _ := runMain(h, "plan")
	if !strings.Contains(out, "issue=1\nupload=false\nreconcile=false\n") {
		t.Errorf("held: outputs\n%s", out)
	}
	if _, st, _ := checklist.Parse(h.body()); st.Hold == "" {
		t.Fatal("a plan without -force cleared the hold")
	}

	_, out, _ = runMain(h, "plan", "-force")
	if !strings.Contains(out, "upload=true\nreconcile=true\n") {
		t.Errorf("forced: outputs\n%s", out)
	}
	if _, st, _ := checklist.Parse(h.body()); st.Hold != "" {
		t.Errorf("-force kept the hold %q", st.Hold)
	}
}

func TestUploadedMarksTheBox(t *testing.T) {
	h := newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	code, out, _ := runMain(h, "uploaded", "-tag", testTag, "-build", "3", "-mark")
	if code != 0 || out != "exists=true\n" {
		t.Fatalf("exit %d, outputs %q", code, out)
	}
	h.expectTicks(checklist.BoxUpload)
	h.expectStatus("uploaded, Apple is processing the build")

	h = newHarness(t, false)
	h.asc.builds = []fakeBuild{validBuild}
	if _, out, _ := runMain(h, "uploaded", "-tag", testTag, "-build", "4", "-mark"); out != "exists=false\n" {
		t.Errorf("build 4 outputs %q, want exists=false", out)
	}
	h.expectTicks()
}

func TestUploadedDryRunWritesNothing(t *testing.T) {
	h := newHarness(t, true)
	h.asc.builds = []fakeBuild{validBuild}
	if code, _, _ := runMain(h, "uploaded", "-tag", testTag, "-mark", "-dry-run"); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if len(h.gh.writes) != 0 {
		t.Errorf("GitHub writes = %q, want none", h.gh.writes)
	}
	h.noAppleWrites()
}

func TestHoldCommentsOnce(t *testing.T) {
	h := newHarness(t, false)
	for range 2 {
		if code, _, errOut := runMain(h, "hold", "-tag", testTag, "-reason", "upload failed"); code != 0 {
			t.Fatalf("exit = %d: %s", code, errOut)
		}
	}
	h.expectComments(1, "on hold: upload failed")
	if _, st, _ := checklist.Parse(h.body()); st.Hold != "hold:upload failed" {
		t.Errorf("hold = %q", st.Hold)
	}
}

func TestHoldDryRunWritesNothing(t *testing.T) {
	h := newHarness(t, true)
	if code, _, _ := runMain(h, "hold", "-tag", testTag, "-reason", "upload failed", "-dry-run"); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if len(h.gh.writes) != 0 {
		t.Errorf("GitHub writes = %q, want none", h.gh.writes)
	}
	h.expectComments(0, "")
}

func TestBadUsageExitsTwo(t *testing.T) {
	h := newHarness(t, false)
	for _, args := range [][]string{{}, {"nope"}, {"reconcile"}, {"hold", "-tag", testTag}, {"plan", "-tag", "30.0.1"}} {
		if code, _, _ := runMain(h, args...); code != 2 {
			t.Errorf("%q: exit = %d, want 2", args, code)
		}
	}
}
