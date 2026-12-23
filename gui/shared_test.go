// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import "testing"

func TestSharedURL(t *testing.T) {
	tests := []struct {
		name, text, want string
	}{
		{"title then link", "Title\nhttps://a.b/c", "https://a.b/c"},
		{"bare link", "https://mangadex.org/title/1", "https://mangadex.org/title/1"},
		{"uppercase scheme", "HTTP://a.b/c", "HTTP://a.b/c"},
		{"trailing punctuation", "see https://a.b/c.), thanks", "https://a.b/c"},
		{"wrapped in parentheses", "Title (https://a.b/c)", "https://a.b/c"},
		{"angle brackets", "<https://a.b/c>", "https://a.b/c"},
		{"quoted", `"https://a.b/c",`, "https://a.b/c"},
		{"corner brackets", "「https://a.b/c」", "https://a.b/c"},
		{"parenthesis in the link", "https://a.b/wiki/X_(manga)", "https://a.b/wiki/X_(manga)"},
		{"parenthesised link with one", "(https://a.b/wiki/X_(manga)).", "https://a.b/wiki/X_(manga)"},
		{"first link wins", "https://a.b/one and https://a.b/two", "https://a.b/one"},
		{"no link", "just some words", ""},
		{"other scheme", "ftp://a.b/c", ""},
		{"no host", "https:///c", ""},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sharedURL(tt.text); got != tt.want {
				t.Errorf("sharedURL(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestReceiveSharedTakesTheLinkOnce(t *testing.T) {
	a, _, _ := newTestApp(t, 1)
	a.receiveShared("Title\nhttps://a.b/c")

	if !a.State().SharedPending {
		t.Fatal("SharedPending is false after a share with a link")
	}
	if got := a.TakeSharedURL(); got != "https://a.b/c" {
		t.Errorf("TakeSharedURL() = %q, want the shared link", got)
	}
	if got := a.TakeSharedURL(); got != "" {
		t.Errorf("second TakeSharedURL() = %q, want nothing", got)
	}
	if a.State().SharedPending {
		t.Error("SharedPending is still true after the take")
	}
}

func TestReceiveSharedCountsEachLink(t *testing.T) {
	a, _, _ := newTestApp(t, 1)
	a.receiveShared("https://a.b/one")
	if got := a.State().SharedSeq; got != 1 {
		t.Fatalf("SharedSeq = %d after one link, want 1", got)
	}
	a.TakeSharedURL()
	a.receiveShared("https://a.b/two")
	// the window may not have taken the first before the second arrived: the count still moves
	if st := a.State(); st.SharedSeq != 2 || !st.SharedPending {
		t.Errorf("after a second link: SharedSeq = %d, SharedPending = %v; want 2 and true", st.SharedSeq, st.SharedPending)
	}
	a.receiveShared("no link here")
	if got := a.State().SharedSeq; got != 2 {
		t.Errorf("a share without a link moved SharedSeq to %d, want 2", got)
	}
}

func TestReceiveSharedWithoutLinkKeepsThePending(t *testing.T) {
	a, _, _ := newTestApp(t, 1)
	a.receiveShared("https://a.b/c")
	a.receiveShared("no link here")

	if !a.State().SharedPending {
		t.Error("a share without a link cleared the pending link")
	}
	if got := a.TakeSharedURL(); got != "https://a.b/c" {
		t.Errorf("TakeSharedURL() = %q, want the earlier link", got)
	}
}
