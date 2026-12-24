package checklist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const bot = "github-actions[bot]"

// call is one request the test server got.
type call struct {
	Method, Path, Query string
	Body                map[string]any
}

// fakeGitHub serves handler and records every request, so a test can check
// what was sent and that nothing reached the network.
func fakeGitHub(t *testing.T, handler http.HandlerFunc) (*GitHub, *[]call) {
	t.Helper()
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := call{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery}
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			_ = json.Unmarshal(raw, &c.Body)
		}
		calls = append(calls, c)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return &GitHub{BaseURL: srv.URL, Repo: "owner/repo", Token: "secret", HTTP: srv.Client()}, &calls
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func issue(n int, title, author, state string, body string, pr bool) map[string]any {
	m := map[string]any{
		"number": n, "title": title, "body": body, "state": state,
		"user": map[string]any{"login": author},
	}
	if pr {
		m["pull_request"] = map[string]any{}
	}
	return m
}

func TestPendingPicksNewestOpenChecklistWithSection(t *testing.T) {
	list := []map[string]any{
		issue(1, "Release v30.0.9: manual steps", bot, "open", palSection, false),
		issue(2, "Release v30.1.0: manual steps", bot, "open", palSection, false),
		issue(3, "Release v30.2.0: manual steps", bot, "open", palSection, true),          // a pull request
		issue(4, "Release v30.3.0: manual steps", "someone", "open", palSection, false),   // not the bot
		issue(5, "Release v30.4.0: manual steps", bot, "closed", palSection, false),       // closed
		issue(6, "Release v30.5.0: manual steps", bot, "open", "no section here", false),  // no section
		issue(7, "Release v30.6.0: manual steps (draft)", bot, "open", palSection, false), // other title
	}
	g, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, list) })

	got, err := g.Pending(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Tag != "v30.1.0" || got.Number != 2 || !got.Open {
		t.Fatalf("Pending = %+v, want v30.1.0 (#2)", got)
	}
}

func TestPendingSkipsTheOldWording(t *testing.T) {
	// the old wording (#707) is newer, so only Parse's refusal keeps it out
	list := []map[string]any{
		issue(1, "Release v30.0.9: manual steps", bot, "open", palSection, false),
		issue(2, "Release v30.1.0: manual steps", bot, "open", oldBody, false),
	}
	g, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, list) })

	got, err := g.Pending(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Tag != "v30.0.9" {
		t.Fatalf("Pending = %+v, want v30.0.9 (#1)", got)
	}
}

func TestPendingNoneIsNil(t *testing.T) {
	g, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, []any{}) })
	got, err := g.Pending(context.Background())
	if err != nil || got != nil {
		t.Fatalf("Pending = %+v, %v; want nil, nil", got, err)
	}
}

func TestListingPaginates(t *testing.T) {
	g, calls := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			writeJSON(w, []map[string]any{issue(2, "Release v30.0.1: manual steps", bot, "open", palSection, false)})
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<http://%s/repos/owner/repo/issues?state=open&per_page=100&page=2>; rel="next"`, r.Host))
		writeJSON(w, []map[string]any{issue(1, "Release v30.0.0: manual steps", bot, "open", palSection, false)})
	})
	got, err := g.ForTag(context.Background(), "v30.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Number != 2 {
		t.Fatalf("ForTag on page two = %+v", got)
	}
	if len(*calls) != 2 {
		t.Errorf("made %d requests, want 2 pages", len(*calls))
	}
}

func TestPaginationRefusesALinkOutsideTheAPI(t *testing.T) {
	g, calls := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", `<https://elsewhere.example/issues?page=2>; rel="next"`)
		writeJSON(w, []any{})
	})
	if _, err := g.ForTag(context.Background(), "v30.0.1"); err == nil {
		t.Fatal("ForTag followed a next link outside the API")
	}
	if len(*calls) != 1 {
		t.Errorf("made %d requests, want 1: the foreign page must not be fetched", len(*calls))
	}
}

func TestForTagNoneIsNil(t *testing.T) {
	g, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, []any{}) })
	got, err := g.ForTag(context.Background(), "v30.0.1")
	if err != nil || got != nil {
		t.Fatalf("ForTag = %+v, %v; want nil, nil", got, err)
	}
}

func TestIssueReadsTheBodyAfresh(t *testing.T) {
	g, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, issue(7, "Release v30.0.1: manual steps", bot, "closed", "now", false))
	})
	got, err := g.Issue(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if got.Number != 7 || got.Tag != "v30.0.1" || got.Body != "now" || got.Open {
		t.Errorf("Issue = %+v", got)
	}
}

func TestEditSendsOnlyAChange(t *testing.T) {
	g, calls := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSON(w, issue(7, "Release v30.0.1: manual steps", bot, "open", "old", false))
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	ctx := context.Background()

	if err := g.Edit(ctx, 7, func(body string) string { return body }); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0].Method != http.MethodGet {
		t.Fatalf("an unchanged edit sent %+v, want one GET", *calls)
	}

	var seen string
	if err := g.Edit(ctx, 7, func(body string) string { seen = body; return "new" }); err != nil {
		t.Fatal(err)
	}
	if seen != "old" {
		t.Errorf("edit started from %q, want the body read now", seen)
	}
	last := (*calls)[len(*calls)-1]
	if last.Method != http.MethodPatch || last.Path != "/repos/owner/repo/issues/7" || last.Body["body"] != "new" {
		t.Errorf("changed edit sent %+v, want PATCH with the new body", last)
	}
}

func TestWritesSendTheDocumentedRequests(t *testing.T) {
	g, calls := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/repos/owner/repo/releases") {
			writeJSON(w, map[string]any{"body": "notes", "prerelease": false,
				"assets": []map[string]any{{"name": "a.ipa"}, {"name": "b.zip"}}})
			return
		}
		if r.Method == http.MethodGet {
			writeJSON(w, issue(7, "Release v30.0.1: manual steps", bot, "open", "old", false))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	ctx := context.Background()

	if err := g.Edit(ctx, 7, func(string) string { return "new body" }); err != nil {
		t.Fatal(err)
	}
	if err := g.Comment(ctx, 7, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := g.Close(ctx, 7, "done"); err != nil {
		t.Fatal(err)
	}
	if err := g.Dispatch(ctx, "pages.yaml", "master"); err != nil {
		t.Fatal(err)
	}
	body, assets, pre, err := g.Release(ctx, "v30.0.1")
	if err != nil || body != "notes" || pre || len(assets) != 2 || assets[0] != "a.ipa" {
		t.Fatalf("Release = %q %v %v %v", body, assets, pre, err)
	}

	want := []call{
		{Method: "GET", Path: "/repos/owner/repo/issues/7"},
		{Method: "PATCH", Path: "/repos/owner/repo/issues/7", Body: map[string]any{"body": "new body"}},
		{Method: "POST", Path: "/repos/owner/repo/issues/7/comments", Body: map[string]any{"body": "hello"}},
		{Method: "POST", Path: "/repos/owner/repo/issues/7/comments", Body: map[string]any{"body": "done"}},
		{Method: "PATCH", Path: "/repos/owner/repo/issues/7", Body: map[string]any{"state": "closed", "state_reason": "completed"}},
		{Method: "POST", Path: "/repos/owner/repo/actions/workflows/pages.yaml/dispatches", Body: map[string]any{"ref": "master"}},
		{Method: "GET", Path: "/repos/owner/repo/releases/tags/v30.0.1"},
	}
	if len(*calls) != len(want) {
		t.Fatalf("got %d requests, want %d: %+v", len(*calls), len(want), *calls)
	}
	for i, w := range want {
		got := (*calls)[i]
		if got.Method != w.Method || got.Path != w.Path || fmt.Sprint(got.Body) != fmt.Sprint(w.Body) {
			t.Errorf("request %d = %+v, want %+v", i, got, w)
		}
	}
}

func TestDryRunSendsNoWrite(t *testing.T) {
	g, calls := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSON(w, issue(1, "Release v30.0.1: manual steps", bot, "open", "old", false))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	g.DryRun = true
	ctx := context.Background()

	writes := []error{
		g.Edit(ctx, 1, func(string) string { return "x" }),
		g.Comment(ctx, 1, "x"),
		g.Close(ctx, 1, "x"),
		g.Dispatch(ctx, "pages.yaml", "master"),
	}
	for i, err := range writes {
		if !errors.Is(err, ErrDryRun) {
			t.Errorf("write %d: err = %v, want ErrDryRun", i, err)
		}
	}
	for _, c := range *calls {
		if c.Method != http.MethodGet {
			t.Errorf("dry run sent %s %s", c.Method, c.Path)
		}
	}
}

func TestHTTPErrorIsReported(t *testing.T) {
	g, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) })
	if err := g.Comment(context.Background(), 1, "x"); err == nil {
		t.Fatal("Comment on 403: no error")
	}
}

func TestIsTransientClassifiesGitHubReplies(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusBadGateway} {
		g, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) })
		err := g.Comment(context.Background(), 1, "x")
		if !IsTransient(err) {
			t.Errorf("status %d: IsTransient = false, want true (%v)", status, err)
		}
	}
	g, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) })
	if err := g.Comment(context.Background(), 1, "x"); IsTransient(err) {
		t.Errorf("403: IsTransient = true, want false")
	}
	dead := &GitHub{BaseURL: "http://127.0.0.1:1", Repo: "o/r", HTTP: http.DefaultClient}
	if err := dead.Comment(context.Background(), 1, "x"); !IsTransient(err) {
		t.Errorf("network failure: IsTransient = false, want true (%v)", err)
	}
}
