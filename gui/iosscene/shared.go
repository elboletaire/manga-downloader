// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package iosscene

import "sync"

// pendingLimit bounds the shares kept before a handler is registered; a
// newer share is worth more than an older one, so the oldest go first
const pendingLimit = 8

var (
	sharedMu      sync.Mutex
	sharedHandler func(string)
	sharedPending []string
)

// OnShared registers the handler for text shared into the app, and passes it
// what arrived before, since a cold launch by a share can come before main.
func OnShared(handle func(string)) {
	sharedMu.Lock()
	sharedHandler = handle
	queued := sharedPending
	sharedPending = nil
	sharedMu.Unlock()
	for _, text := range queued {
		handle(text)
	}
}

// deliver hands text to the handler, or keeps it until one is registered
func deliver(text string) {
	sharedMu.Lock()
	if sharedHandler == nil {
		sharedPending = append(sharedPending, text)
		if len(sharedPending) > pendingLimit {
			sharedPending = sharedPending[len(sharedPending)-pendingLimit:]
		}
		sharedMu.Unlock()

		return
	}
	handle := sharedHandler
	sharedMu.Unlock()
	handle(text)
}
