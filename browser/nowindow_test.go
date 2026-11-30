// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package browser

import (
	"context"
	"errors"
	"testing"
	"time"
)

// noWindowOn turns SetNoWindow on for one test, and off when it ends
func noWindowOn(t *testing.T) {
	t.Helper()
	SetNoWindow(true)
	t.Cleanup(func() { SetNoWindow(false) })
}

// recordAttention records the Attention reports of a test
func recordAttention(t *testing.T) func() []Attention {
	t.Helper()
	var got []Attention
	SetAttentionHandler(func(a Attention) { got = append(got, a) })
	t.Cleanup(func() { SetAttentionHandler(nil) })
	return func() []Attention { return got }
}

func TestNoWindowKeepsChallengesHeadless(t *testing.T) {
	f, notices := withFake(t)
	noWindowOn(t)

	err := run(challenge)
	if !errors.Is(err, ErrNeedsPerson) {
		t.Fatalf("got %v, want ErrNeedsPerson", err)
	}
	var ce *challengeError
	if !errors.As(err, &ce) {
		t.Errorf("got %v, want the challenge error kept in the chain", err)
	}
	if got := f.launched; len(got) != 1 || got[0] {
		t.Errorf("launches (headed) = %v, want one headless browser and no window", got)
	}
	if hasNotice(notices(), "Opening a visible browser window") {
		t.Errorf("a window was announced: %q", notices())
	}
}

func TestNoWindowStartsHeadlessWhenAWindowIsWanted(t *testing.T) {
	f, _ := withFake(t)
	noWindowOn(t)
	SetVisible(true)

	if err := run(ok); err != nil {
		t.Fatal(err)
	}
	if got := f.launched; len(got) != 1 || got[0] {
		t.Errorf("launches (headed) = %v, want headless", got)
	}
}

func TestNoWindowLeavesTheHostUnremembered(t *testing.T) {
	_, _ = withFake(t)
	noWindowOn(t)

	if err := run(challenge); !errors.Is(err, ErrNeedsPerson) {
		t.Fatalf("got %v, want ErrNeedsPerson", err)
	}
	if NeedsVisible("https://www.example.com/series/1") {
		t.Error("a probe that needed a window marked the host as needing one")
	}
}

func TestNoWindowOffEscalatesAsBefore(t *testing.T) {
	f, _ := withFake(t)
	SetNoWindow(false)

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
	if got := f.launched; len(got) != 2 || got[0] || !got[1] {
		t.Errorf("launches (headed) = %v, want headless then visible", got)
	}
	if !NeedsVisible("https://www.example.com/series/1") {
		t.Error("the escalated host isn't remembered with the switch off")
	}
}

func TestNoWindowRaisesNoAttention(t *testing.T) {
	_, _ = withFake(t)
	got := recordAttention(t)

	al := &alert{a: Attention{Host: "www.example.com"}}
	noWindowOn(t)
	al.raise()
	al.end()
	if n := len(got()); n != 0 {
		t.Errorf("attention reported with no window allowed: %+v", got())
	}

	SetNoWindow(false)
	al2 := &alert{a: Attention{Host: "www.example.com"}}
	al2.raise()
	if n := len(got()); n != 1 || !got()[0].Active {
		t.Errorf("attention with the switch off = %+v, want one active report", got())
	}
}

func TestNoWindowPuzzleNeedsPerson(t *testing.T) {
	noWindowOn(t)
	raised := false
	err := onPuzzle(hooks{attention: func() { raised = true }, rearm: func(time.Duration) {}}, "https://www.example.com/series/1")
	if !errors.Is(err, ErrNeedsPerson) {
		t.Errorf("got %v, want ErrNeedsPerson", err)
	}
	if raised {
		t.Error("a puzzle raised attention with no window allowed")
	}
}

func TestNoWindowDoesNotReuseAHeadedBrowser(t *testing.T) {
	f, _ := withFake(t)
	SetVisible(true)
	if err := run(ok); err != nil {
		t.Fatal(err)
	}
	if got := f.launched; len(got) != 1 || !got[0] {
		t.Fatalf("launches (headed) = %v, want one visible browser", got)
	}

	// two holds, as a load and a probe overlapping would take, must not keep it
	release1, release2 := Hold(), Hold()
	t.Cleanup(release1)
	t.Cleanup(release2)
	noWindowOn(t)
	if err := run(ok); err != nil {
		t.Fatal(err)
	}
	if got := f.launched; len(got) != 2 || got[1] {
		t.Errorf("launches (headed) = %v, want the headed browser replaced by a headless one", got)
	}
	if err := run(ok); err != nil {
		t.Fatal(err)
	}
	if got := len(f.launched); got != 2 {
		t.Errorf("%d launches, want the headless browser reused", got)
	}
}

func TestNoWindowOffReusesAHeadedBrowser(t *testing.T) {
	f, _ := withFake(t)
	SetNoWindow(false)
	SetVisible(true)
	for range 2 {
		if err := run(ok); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.launched; len(got) != 1 || !got[0] {
		t.Errorf("launches (headed) = %v, want the one visible browser reused", got)
	}
}
