package checklist

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const testRepoPath = "/repos/owner/repo"

// release is one entry of the releases listing.
func release(tag string, draft, prerelease bool) map[string]any {
	return map[string]any{"tag_name": tag, "draft": draft, "prerelease": prerelease,
		"body": "notes of " + tag, "assets": []map[string]any{{"name": "a.ipa"}}}
}

func TestNewestPicksTheHighestVersion(t *testing.T) {
	list := []map[string]any{
		release("v30.0.9", false, false),
		release("v31.0.0", true, false),  // a draft
		release("v30.5.0", false, true),  // a pre-release
		release("nightly", false, false), // not a version
		release("30.6.0", false, false),  // no v
		release("v30.1.1", false, false),
		release("v30.1.0", false, false),
	}
	g, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, list) })

	tag, body, assets, err := g.Newest(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if tag != "v30.1.1" || body != "notes of v30.1.1" || len(assets) != 1 {
		t.Errorf("Newest = %q, %q, %v; want v30.1.1 with its notes", tag, body, assets)
	}
}

func TestNewestAfterSkipsAtOrBelowTheFloor(t *testing.T) {
	list := []map[string]any{release("v30.0.8", false, false), release("v30.0.9", false, false)}
	g, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, list) })

	for after, want := range map[string]string{"v30.0.8": "v30.0.9", "v30.0.9": "", "v30.1.0": ""} {
		tag, _, _, err := g.Newest(context.Background(), after)
		if err != nil || tag != want {
			t.Errorf("Newest after %s = %q, %v; want %q", after, tag, err, want)
		}
	}
}

func TestNewestNoneIsEmpty(t *testing.T) {
	g, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, []any{}) })
	tag, _, _, err := g.Newest(context.Background(), "")
	if err != nil || tag != "" {
		t.Errorf("Newest = %q, %v; want none", tag, err)
	}
}

func TestEditReleasePatchesOnlyTheBody(t *testing.T) {
	g, calls := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSON(w, map[string]any{"id": 42, "body": "old"})
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	ctx := context.Background()

	if err := g.EditRelease(ctx, "v30.0.1", func(body string) string { return body }); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0].Method != http.MethodGet {
		t.Fatalf("an unchanged release sent %+v, want one GET", *calls)
	}

	if err := g.EditRelease(ctx, "v30.0.1", func(string) string { return "new" }); err != nil {
		t.Fatal(err)
	}
	last := (*calls)[len(*calls)-1]
	if last.Method != http.MethodPatch || last.Path != testRepoPath+"/releases/42" {
		t.Fatalf("changed release sent %s %s, want PATCH /releases/42", last.Method, last.Path)
	}
	if len(last.Body) != 2 || last.Body["body"] != "new" || last.Body["make_latest"] != "legacy" {
		t.Errorf("PATCH body = %v, want the new body and make_latest legacy", last.Body)
	}
}

// palIssues answers the issue listing with list, and records the writes.
func palIssues(list []map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSON(w, list)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}

func TestNotifyOpensTheIssueWhenNoneExists(t *testing.T) {
	list := []map[string]any{
		issue(1, "Release v30.0.1: an old title", bot, "open", "steps", false),  // another title
		issue(2, "Release v30.0.1: AltStore PAL", "someone", "open", "", false), // another author
	}
	g, calls := fakeGitHub(t, palIssues(list))

	if err := g.Notify(context.Background(), "v30.0.1", "elboletaire", "@elboletaire: ready"); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 2 {
		t.Fatalf("made %d requests, want the listing and one create: %+v", len(*calls), *calls)
	}
	create := (*calls)[1]
	if create.Method != http.MethodPost || create.Path != testRepoPath+"/issues" {
		t.Fatalf("second request = %s %s, want POST /issues", create.Method, create.Path)
	}
	if create.Body["title"] != "Release v30.0.1: AltStore PAL" {
		t.Errorf("title = %v", create.Body["title"])
	}
	if fmt.Sprint(create.Body["assignees"]) != "[elboletaire]" {
		t.Errorf("assignees = %v, want the owner", create.Body["assignees"])
	}
	body, _ := create.Body["body"].(string)
	if !strings.HasPrefix(body, "@elboletaire: ready\n\n---\n\n") || !strings.Contains(body, "closes it once nothing is needed from a person") {
		t.Errorf("body = %q", body)
	}
}

func TestNotifyReopensAClosedIssueAndComments(t *testing.T) {
	g, calls := fakeGitHub(t, palIssues([]map[string]any{
		issue(5, "Release v30.0.1: AltStore PAL", bot, "closed", "", false)}))

	if err := g.Notify(context.Background(), "v30.0.1", "elboletaire", "again"); err != nil {
		t.Fatal(err)
	}
	want := []call{
		{Method: "GET"},
		{Method: "PATCH", Path: testRepoPath + "/issues/5", Body: map[string]any{"state": "open"}},
		{Method: "POST", Path: testRepoPath + "/issues/5/comments", Body: map[string]any{"body": "again"}},
	}
	checkCalls(t, *calls, want)
}

func TestNotifyCommentsOnAnOpenIssue(t *testing.T) {
	g, calls := fakeGitHub(t, palIssues([]map[string]any{
		issue(5, "Release v30.0.1: AltStore PAL", bot, "open", "", false)}))

	if err := g.Notify(context.Background(), "v30.0.1", "elboletaire", "again"); err != nil {
		t.Fatal(err)
	}
	want := []call{
		{Method: "GET"},
		{Method: "POST", Path: testRepoPath + "/issues/5/comments", Body: map[string]any{"body": "again"}},
	}
	checkCalls(t, *calls, want)
}

// checkCalls fails unless got has the methods, paths and bodies of want.
func checkCalls(t *testing.T, got, want []call) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d requests, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.Method != w.Method || (w.Path != "" && g.Path != w.Path) || (w.Body != nil && fmt.Sprint(g.Body) != fmt.Sprint(w.Body)) {
			t.Errorf("request %d = %s %s %v, want %s %s %v", i, g.Method, g.Path, g.Body, w.Method, w.Path, w.Body)
		}
	}
}

func TestCloseOpenClosesOnlyMatchingPALIssues(t *testing.T) {
	g, calls := fakeGitHub(t, palIssues([]map[string]any{
		issue(1, "Release v30.0.1: AltStore PAL", bot, "open", "", false),
		issue(2, "Release v30.0.2: AltStore PAL", bot, "open", "", false),
		issue(3, "Release v30.0.1: AltStore PAL", "someone", "open", "", false),
		issue(4, "Release v30.0.1: an old title", bot, "open", "", false),
	}))

	err := g.CloseOpen(context.Background(), "Replaced", func(tag string) bool { return tag == "v30.0.1" })
	if err != nil {
		t.Fatal(err)
	}
	want := []call{
		{Method: "GET"},
		{Method: "POST", Path: testRepoPath + "/issues/1/comments", Body: map[string]any{"body": "Replaced"}},
		{Method: "PATCH", Path: testRepoPath + "/issues/1", Body: map[string]any{"state": "closed", "state_reason": "completed"}},
	}
	checkCalls(t, *calls, want)
}

func TestCloseOpenWithoutACommentJustCloses(t *testing.T) {
	g, calls := fakeGitHub(t, palIssues([]map[string]any{
		issue(1, "Release v30.0.1: AltStore PAL", bot, "open", "", false)}))

	if err := g.CloseOpen(context.Background(), "", func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 2 || (*calls)[1].Method != http.MethodPatch {
		t.Errorf("calls = %+v, want the listing and one close", *calls)
	}
}

// TestPALWritesRefuseADryRun: each write of the new calls is refused, and
// nothing but GET reaches the server.
func TestPALWritesRefuseADryRun(t *testing.T) {
	cases := map[string]struct {
		list []map[string]any
		do   func(g *GitHub) error
	}{
		"edit release": {nil, func(g *GitHub) error {
			return g.EditRelease(context.Background(), "v30.0.1", func(string) string { return "x" })
		}},
		"notify, no issue": {nil, func(g *GitHub) error {
			return g.Notify(context.Background(), "v30.0.1", "o", "x")
		}},
		"notify, closed": {[]map[string]any{issue(5, "Release v30.0.1: AltStore PAL", bot, "closed", "", false)},
			func(g *GitHub) error { return g.Notify(context.Background(), "v30.0.1", "o", "x") }},
		"notify, open": {[]map[string]any{issue(5, "Release v30.0.1: AltStore PAL", bot, "open", "", false)},
			func(g *GitHub) error { return g.Notify(context.Background(), "v30.0.1", "o", "x") }},
		"close open": {[]map[string]any{issue(5, "Release v30.0.1: AltStore PAL", bot, "open", "", false)},
			func(g *GitHub) error {
				return g.CloseOpen(context.Background(), "x", func(string) bool { return true })
			}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			g, calls := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/releases/tags/v30.0.1") {
					writeJSON(w, map[string]any{"id": 42, "body": "old"})
					return
				}
				palIssues(tc.list)(w, r)
			})
			g.DryRun = true
			if err := tc.do(g); !errors.Is(err, ErrDryRun) {
				t.Errorf("err = %v, want ErrDryRun", err)
			}
			for _, c := range *calls {
				if c.Method != http.MethodGet {
					t.Errorf("dry run sent %s %s", c.Method, c.Path)
				}
			}
		})
	}
}

// Notify comments on the open issue of the tag, never reopens a closed one
// while an open one exists.
func TestNotifyPrefersTheOpenIssue(t *testing.T) {
	g, calls := fakeGitHub(t, palIssues([]map[string]any{
		issue(5, "Release v30.0.1: AltStore PAL", bot, "closed", "", false),
		issue(2, "Release v30.0.1: AltStore PAL", bot, "open", "", false),
	}))

	if err := g.Notify(context.Background(), "v30.0.1", "elboletaire", "again"); err != nil {
		t.Fatal(err)
	}
	want := []call{
		{Method: "GET"},
		{Method: "POST", Path: testRepoPath + "/issues/2/comments", Body: map[string]any{"body": "again"}},
	}
	checkCalls(t, *calls, want)
}

// A pull request titled like a PAL issue is not one.
func TestPullRequestsAreNotPALIssues(t *testing.T) {
	g, calls := fakeGitHub(t, palIssues([]map[string]any{
		issue(3, "Release v30.0.1: AltStore PAL", bot, "open", "", true),
	}))

	if err := g.Notify(context.Background(), "v30.0.1", "elboletaire", "x"); err != nil {
		t.Fatal(err)
	}
	if (*calls)[1].Method != http.MethodPost || (*calls)[1].Path != testRepoPath+"/issues" {
		t.Errorf("a pull request was taken for the issue: %+v", *calls)
	}
}
