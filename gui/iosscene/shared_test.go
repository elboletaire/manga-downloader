// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package iosscene

import (
	"slices"
	"testing"
)

// resetShared clears the package state the tests share, and again at the end
func resetShared(t *testing.T) {
	t.Helper()
	reset := func() {
		sharedMu.Lock()
		defer sharedMu.Unlock()
		sharedHandler = nil
		sharedPending = nil
	}
	reset()
	t.Cleanup(reset)
}

func TestSharedTextBufferedUntilHandlerRegistered(t *testing.T) {
	resetShared(t)
	deliver("first")
	deliver("second")

	var got []string
	OnShared(func(text string) { got = append(got, text) })
	if want := []string{"first", "second"}; !slices.Equal(got, want) {
		t.Errorf("handler got %q before registration, want %q", got, want)
	}

	deliver("third")
	if want := []string{"first", "second", "third"}; !slices.Equal(got, want) {
		t.Errorf("handler got %q, want %q", got, want)
	}
}

func TestSharedPendingIsBounded(t *testing.T) {
	resetShared(t)
	for i := range pendingLimit + 3 {
		deliver(string(rune('a' + i)))
	}

	var got []string
	OnShared(func(text string) { got = append(got, text) })
	if len(got) != pendingLimit {
		t.Fatalf("handler got %d texts, want %d", len(got), pendingLimit)
	}
	if got[len(got)-1] != string(rune('a'+pendingLimit+2)) {
		t.Errorf("last queued text is %q, want the newest", got[len(got)-1])
	}
}
