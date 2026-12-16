// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/grabber"
)

// waitKeepAliveOff waits until the sink's last KeepAlive call turns the keep-alive off
func waitKeepAliveOff(t *testing.T, sink *fakeSink) {
	t.Helper()
	waitUntil(t, "the keep-alive to end", func() bool {
		calls := sink.keepAliveCalls()
		return len(calls) > 0 && !calls[len(calls)-1].on
	})
}

func TestKeepAliveOnAtStartOffAtEnd(t *testing.T) {
	forceHost(t, "android")
	a, sink := loadedApp(t, 3)
	a.ctrl.SetAll(true)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	waitKeepAliveOff(t, sink)

	calls := sink.keepAliveCalls()
	if len(calls) != 2 || !calls[0].on || calls[1].on {
		t.Fatalf("keep-alive calls = %+v, want one on, then one off", calls)
	}
	if calls[0].text == "" {
		t.Errorf("the keep-alive on has no notification text")
	}
}

func TestKeepAliveOffWhenTheRunFails(t *testing.T) {
	forceHost(t, "android")
	a, sink, _ := newTestApp(t, 2)
	if err := a.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the load", func() bool { return !a.State().Loading })
	// the output folder is a file, so the run can't write anything and fails
	file := filepath.Join(t.TempDir(), "not-a-folder")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.ctrl.Configure(func(s *grabber.Settings) { s.OutputDir = file }); err != nil {
		t.Fatal(err)
	}
	a.ctrl.SetAll(true)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	waitKeepAliveOff(t, sink)

	if calls := sink.keepAliveCalls(); len(calls) != 2 || !calls[0].on {
		t.Fatalf("keep-alive calls = %+v, want one on, then one off", calls)
	}
}

func TestKeepAliveOffWhenTheRunIsCancelled(t *testing.T) {
	forceHost(t, "android")
	gate := make(chan struct{})
	c, site, _ := newTestController(t, false, gate, chapters(4, 1)...)
	sink := &fakeSink{}
	a := newApp(c, sink, filepath.Join(t.TempDir(), "gui.json"), "", "v1.2.3")
	if err := a.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the load", func() bool { return !a.State().Loading })
	c.SetAll(true)
	if err := c.Configure(func(s *grabber.Settings) { s.MaxConcurrency.Chapters = 1 }); err != nil {
		t.Fatal(err)
	}
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	<-site.entered
	a.ctrl.Cancel()
	close(gate)
	waitKeepAliveOff(t, sink)

	if calls := sink.keepAliveCalls(); len(calls) != 2 || !calls[0].on {
		t.Fatalf("keep-alive calls = %+v, want one on, then one off", calls)
	}
}

// TestKeepAliveNeverRunsOnDesktop drives the hook the run calls. A real run isn't
// used: its goroutine reads the host after the test ends, which the race detector
// flags, and the guard is the same either way.
func TestKeepAliveNeverRunsOnDesktop(t *testing.T) {
	forceHost(t, "linux")
	a, sink := loadedApp(t, 2)
	a.keepRunning(true)
	a.refreshKeepAlive()
	a.keepRunning(false)
	if calls := sink.keepAliveCalls(); len(calls) != 0 {
		t.Errorf("keep-alive calls on desktop = %+v, want none", calls)
	}
}

// TestKeepAliveOffFromAnotherRunIsIgnored stands for a finished run's off landing
// while a newer run is on: the off is skipped, and the newer run's own end sends it
func TestKeepAliveOffFromAnotherRunIsIgnored(t *testing.T) {
	forceHost(t, "android")
	gate := make(chan struct{})
	c, site, _ := newTestController(t, false, gate, chapters(4, 1)...)
	sink := &fakeSink{}
	a := newApp(c, sink, filepath.Join(t.TempDir(), "gui.json"), "", "v1.2.3")
	if err := a.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the load", func() bool { return !a.State().Loading })
	c.SetAll(true)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	<-site.entered
	a.keepRunning(false)

	if calls := sink.keepAliveCalls(); len(calls) != 1 || !calls[0].on {
		t.Fatalf("keep-alive calls = %+v, want the run's on alone", calls)
	}
	close(gate)
	waitKeepAliveOff(t, sink)
}

// TestKeepAliveTextIsHeldBackWithinASecond checks that a change inside the
// window waits for it to close, and then is sent, not dropped
func TestKeepAliveTextIsHeldBackWithinASecond(t *testing.T) {
	forceHost(t, "android")
	a, sink := loadedApp(t, 2)
	onAt := time.Now()
	a.keepRunning(true)
	a.SetKeepAliveText("Idle", "Idle {{done}} of {{total}}")
	if calls := sink.keepAliveCalls(); len(calls) != 1 {
		t.Fatalf("keep-alive calls = %+v, want the on alone inside the window", calls)
	}

	waitUntil(t, "the held-back text", func() bool {
		calls := sink.keepAliveCalls()
		return len(calls) == 2 && calls[1].text == "Idle"
	})
	if since := time.Since(onAt); since < keepAliveEvery {
		t.Errorf("the held-back text came %v after the on, want at least %v", since, keepAliveEvery)
	}
	a.keepRunning(false)
}

// TestKeepAliveTextFillsInTheCount checks the window's template gets the run's
// count, with a gate holding the run so the count doesn't move under the check
func TestKeepAliveTextFillsInTheCount(t *testing.T) {
	forceHost(t, "android")
	gate := make(chan struct{})
	c, site, _ := newTestController(t, false, gate, chapters(4, 1)...)
	sink := &fakeSink{}
	a := newApp(c, sink, filepath.Join(t.TempDir(), "gui.json"), "", "v1.2.3")
	if err := a.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the load", func() bool { return !a.State().Loading })
	a.SetKeepAliveText("Idle", "{{done}}/{{total}} done")
	c.SetAll(true)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	<-site.entered
	if got := a.keepAliveText(); got != "0/4 done" {
		t.Errorf("keepAliveText() = %q, want 0/4 done", got)
	}
	close(gate)
	waitKeepAliveOff(t, sink)
}
