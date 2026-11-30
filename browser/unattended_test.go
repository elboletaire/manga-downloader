// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package browser

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"
)

func withUnattended(t *testing.T) {
	t.Helper()
	SetUnattended(true)
	t.Cleanup(func() { SetUnattended(false) })
}

// in an unattended run a headless load that hits a check fails at once,
// naming the site, without a visible window, and the site isn't remembered
// as one that needs a window
func TestUnattendedChallengeFailsWithoutAVisibleWindow(t *testing.T) {
	f, notices := withFake(t)
	withUnattended(t)

	err := run(challenge)
	var person *NeedsPersonError
	if !errors.As(err, &person) || person.Host != "example.com" {
		t.Fatalf("got %v, want a NeedsPersonError for example.com", err)
	}
	if got := f.launched; len(got) != 1 || got[0] {
		t.Errorf("launches (headed) = %v, want one headless browser only", got)
	}
	if hasNotice(notices(), "visible browser window") {
		t.Errorf("announced a visible window: %q", notices())
	}
	if _, closed := f.counts(); closed != 1 {
		t.Errorf("closed %d browsers, want the failed one closed", closed)
	}

	// an attended run afterwards starts headless as before, and escalates
	SetUnattended(false)
	calls := 0
	if err := run(func(ctx context.Context, h hooks) error {
		calls++
		if calls == 1 {
			return challenge(ctx, h)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := f.launched; len(got) != 3 || got[1] || !got[2] {
		t.Errorf("launches (headed) = %v, want headless, then headless and visible", got)
	}
}

// a page that waits on the user (a puzzle) fails at once in an unattended
// run, instead of waiting the whole timeout
func TestIntegrationUnattendedPuzzleFailsAtOnce(t *testing.T) {
	srv := integration(t)
	withUnattended(t)

	began := time.Now()
	_, _, err := GetPageRequests(srv.URL+"/never", PageWait{Match: regexp.MustCompile(`\.jpg$`), Puzzle: "true", Ready: "false", Count: "0"}, 25*time.Second)
	var person *NeedsPersonError
	if !errors.As(err, &person) {
		t.Fatalf("got %v, want a NeedsPersonError", err)
	}
	if waited := time.Since(began); waited > 15*time.Second {
		t.Errorf("failed after %s, want at once", waited)
	}
	mustLoad(t, srv.URL+"/ok")
}

// in a real browser too, an unattended load stuck behind a check fails with
// NeedsPersonError, without trying a visible window
func TestIntegrationUnattendedCheckFailsWithoutAWindow(t *testing.T) {
	srv := integration(t)
	withUnattended(t)

	_, err := GetHTML(srv.URL+"/never", "#ok", 3*time.Second)
	var person *NeedsPersonError
	if !errors.As(err, &person) {
		t.Fatalf("got %v, want a NeedsPersonError", err)
	}
	mustLoad(t, srv.URL+"/ok")
}
