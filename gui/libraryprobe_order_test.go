// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/browser"
)

// watchKicks records the browser holds standing at each kick of the probes, which an
// operation makes as it ends: its own hold must be gone by then
func watchKicks(c *Controller) func() []int {
	var mu sync.Mutex
	var holds []int
	c.onKick = func() {
		mu.Lock()
		defer mu.Unlock()
		holds = append(holds, browser.Holds())
	}

	return func() []int {
		mu.Lock()
		defer mu.Unlock()
		return append([]int(nil), holds...)
	}
}

// wantKicksWithoutHolds fails when a kick found the browser held
func wantKicksWithoutHolds(t *testing.T, kicks func() []int) {
	t.Helper()
	got := kicks()
	if len(got) == 0 {
		t.Error("the operation never kicked the probes")
	}
	for i, h := range got {
		if h != 0 {
			t.Errorf("kick %d found %d browser holds, want none (the operation releases first)", i, h)
		}
	}
}

// wantOwnHold fails when a probe began while another hold of the browser stood: its
// own is the only one a probe may see, or it would reuse the browser (and any window)
// of the operation that ended
func wantOwnHold(t *testing.T, calls *probeCalls, probed int) {
	t.Helper()
	calls.mu.Lock()
	defer calls.mu.Unlock()
	if len(calls.holds) <= probed {
		t.Fatalf("%d identifications, want the probe's as number %d", len(calls.holds), probed+1)
	}
	for i, h := range calls.holds {
		if h != 1 {
			t.Errorf("identification %d saw %d browser holds, want only its own", i, h)
		}
	}
	if browser.Holds() != 0 {
		t.Errorf("%d holds left after the probe", browser.Holds())
	}
}

func TestProbeQueuedDuringALoadStartsAfterItsRelease(t *testing.T) {
	a, _, _ := newTestApp(t, 2)
	c := a.ctrl
	const probed, loaded = "https://probe.test/order-probed", "https://probe.test/order-loaded"
	gate := make(chan struct{})
	calls := serveProbes(c, map[string]probeSite{probed: fakeProbe("P", 2), loaded: fakeProbe("L", 2)}, nil, gate)
	kicks := watchKicks(c)

	if err := c.BeginLoad(loaded); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := c.FinishLoad(loaded)
		done <- err
	}()
	waitUntil(t, "the load", func() bool { return calls.count() == 1 })
	if _, err := a.AddLibraryEntry(probed); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if n := calls.count(); n != 1 {
		t.Fatalf("the probe started during the load (%d identifications)", n)
	}
	close(gate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	waitProbes(t, c)

	wantOwnHold(t, calls, 1)
	wantKicksWithoutHolds(t, kicks)
}

func TestProbeQueuedDuringADownloadStartsAfterItsRelease(t *testing.T) {
	gate := make(chan struct{})
	c, site, _ := newTestController(t, false, gate, chapters(1, 1)...)
	a := newApp(c, &fakeSink{}, filepath.Join(t.TempDir(), "gui.json"), "", "v1.2.3")
	t.Cleanup(a.loads.Wait)
	a.interval = time.Millisecond
	c.notify = a.notify
	const probed = "https://probe.test/order-download"
	kicks := watchKicks(c)

	if err := a.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the load", func() bool { return !a.State().Loading })
	if _, err := c.SelectRange("1"); err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	<-site.entered
	calls := serveProbes(c, map[string]probeSite{probed: fakeProbe("P", 2)}, nil, nil)
	if _, err := a.AddLibraryEntry(probed); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if n := calls.count(); n != 0 {
		t.Fatalf("the probe started during the download (%d identifications)", n)
	}
	close(gate)
	waitFinished(t, c)
	waitProbes(t, c)

	wantOwnHold(t, calls, 0)
	wantKicksWithoutHolds(t, kicks)
}

func TestProbeQueuedDuringAnUpdateStartsAfterItsRelease(t *testing.T) {
	c, _, _ := newTestController(t, false, nil)
	server := libraryServer(t)
	const updated, probed = "https://library-probe.test/order-updated", "https://library-probe.test/order-probed"
	gate := make(chan struct{})
	site := serveLibrary(t, server, updated, &fakeSite{chapters: chapters(1, 1), gate: gate, entered: make(chan struct{}, 4)})
	writeLibraryFile(t, c, t.TempDir(), updated, probed)
	a := newApp(c, &fakeSink{}, "", "", "v1.2.3")
	a.interval = time.Millisecond
	c.notify = a.notify
	calls := serveProbes(c, map[string]probeSite{probed: fakeProbe("P", 2)}, nil, nil)
	kicks := watchKicks(c)

	// the library can't be edited during an update, so the entry is in the file and
	// only the updated one runs; the probe of the other is queued as an edit would
	var updatedID, probedID int
	for _, e := range c.lib.snapshot().Entries {
		if e.URL == updated {
			updatedID = e.ID
		} else {
			probedID = e.ID
		}
	}
	if err := c.UpdateLibrary([]int{updatedID}, false); err != nil {
		t.Fatal(err)
	}
	<-site.entered
	c.queueProbe(probedID)
	time.Sleep(50 * time.Millisecond)
	if n := calls.count(); n != 0 {
		t.Fatalf("the probe started during the update (%d identifications)", n)
	}
	close(gate)
	waitLibrary(t, c)
	waitProbes(t, c)

	wantOwnHold(t, calls, 0)
	wantKicksWithoutHolds(t, kicks)
}
