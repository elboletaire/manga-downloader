package checklist

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// gitHubAt returns a client whose every request is answered by handler.
func gitHubAt(t *testing.T, handler http.HandlerFunc) *GitHub {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &GitHub{BaseURL: srv.URL, Repo: "owner/repo", Token: "t", HTTP: srv.Client()}
}

// TestGitHubRateLimitIsTransient: a 403 that names a rate limit is retried, a
// plain 403 is not.
func TestGitHubRateLimitIsTransient(t *testing.T) {
	cases := []struct {
		name, header, value string
		transient           bool
	}{
		{"retry after", "Retry-After", "60", true},
		{"no requests left", "X-RateLimit-Remaining", "0", true},
		{"plain forbidden", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := gitHubAt(t, func(w http.ResponseWriter, _ *http.Request) {
				if tc.header != "" {
					w.Header().Set(tc.header, tc.value)
				}
				w.WriteHeader(http.StatusForbidden)
			})
			_, _, _, err := g.Release(context.Background(), "v30.0.1")
			if got := IsTransient(err); got != tc.transient {
				t.Errorf("IsTransient(%v) = %v, want %v", err, got, tc.transient)
			}
		})
	}
}

// TestGitHubCutOffReplyIsTransient: a reply cut off while it is read is
// retried; a complete reply that isn't the JSON expected is not.
func TestGitHubCutOffReplyIsTransient(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"cut off": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"number":`))
		},
	}
	for name, handler := range cases {
		t.Run(name, func(t *testing.T) {
			g := gitHubAt(t, handler)
			_, _, _, err := g.Release(context.Background(), "v30.0.1")
			if !IsTransient(err) {
				t.Errorf("IsTransient(%v) = false, want true", err)
			}
		})
	}
	t.Run("not JSON", func(t *testing.T) {
		g := gitHubAt(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("<html>"))
		})
		_, _, _, err := g.Release(context.Background(), "v30.0.1")
		if err == nil || IsTransient(err) {
			t.Errorf("err = %v, want a non-transient error", err)
		}
	})
}
