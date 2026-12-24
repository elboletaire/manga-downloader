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

// palTitle is the title of the issue the workflow opens for testTag.
const palTitle = "Release v30.0.1: AltStore PAL"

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

func TestListingPaginates(t *testing.T) {
	g, calls := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			writeJSON(w, []map[string]any{issue(2, palTitle, bot, "open", "", false)})
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<http://%s/repos/owner/repo/issues?state=open&per_page=100&page=2>; rel="next"`, r.Host))
		writeJSON(w, []map[string]any{issue(1, "Release v30.0.0: AltStore PAL", bot, "open", "", false)})
	})
	got, err := g.checklists(context.Background(), "open")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].Number != 2 || got[1].Tag != "v30.0.1" {
		t.Fatalf("checklists on page two = %+v", got)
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
	if _, err := g.checklists(context.Background(), "open"); err == nil {
		t.Fatal("the listing followed a next link outside the API")
	}
	if len(*calls) != 1 {
		t.Errorf("made %d requests, want 1: the foreign page must not be fetched", len(*calls))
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
			writeJSON(w, issue(7, palTitle, bot, "open", "", false))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	ctx := context.Background()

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
			writeJSON(w, issue(1, "Release v30.0.1: an old title", bot, "open", "old", false))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	g.DryRun = true
	ctx := context.Background()

	writes := []error{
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
