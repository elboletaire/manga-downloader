// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package browser

import (
	"fmt"
	"sync/atomic"
)

// unattended is set for runs nobody watches (SetUnattended)
var unattended atomic.Bool

// SetUnattended makes the page loads that follow fail at once when a page
// needs a person, instead of waiting for one: a headless load that hits a
// check (a Cloudflare challenge) doesn't reopen in a visible window, and a
// page waiting on the user (a puzzle) fails rather than wait for it. The
// library's runs turn it on, so a series behind a check fails alone and the
// rest of the list goes on. A window opened for a site that always needs
// one (RequireVisible) still opens, and still passes the checks it passes
// by itself.
func SetUnattended(v bool) {
	unattended.Store(v)
}

// Unattended reports whether SetUnattended is on
func Unattended() bool {
	return unattended.Load()
}

// NeedsPersonError is a page that needs a person to pass a check, refused in
// an unattended run (see SetUnattended)
type NeedsPersonError struct {
	Host string
}

func (e *NeedsPersonError) Error() string {
	return fmt.Sprintf("a check on %s needs a person: download the series once on its own to pass it, then update again", e.Host)
}
