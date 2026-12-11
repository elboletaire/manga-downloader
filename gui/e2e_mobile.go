// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build mobilee2e

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// This file is the test-only end-to-end hook for the phone builds: with an
// e2e.json in the config folder the app drives one download by itself, so a
// run needs no taps. It never compiles into a normal build (see the gui skill).

// e2eFileName is the config file the driver reads, next to gui.json
const e2eFileName = "e2e.json"

// e2eTimeout bounds one run, so a stuck download fails the check rather than hanging the device
const e2eTimeout = 30 * time.Minute

// e2ePoll is how often the driver reads the state
const e2ePoll = 100 * time.Millisecond

// e2eConfig is what e2e.json asks for: a series URL, the chapters to select
// (a range as the app's box takes it) and an optional language filter
type e2eConfig struct {
	URL      string `json:"url"`
	Chapters string `json:"chapters"`
	Language string `json:"language,omitempty"`
}

// The hook runs once the window is up, on its own goroutine
func init() {
	startHooks = append(startHooks, func(a *App) {
		go e2eFromConfig(a, log.Printf)
	})
}

// e2eFromConfig runs the driver for the e2e.json in the config folder. No file
// means nothing happens, so a build with the tag still starts normally.
func e2eFromConfig(a *App, logf func(string, ...any)) {
	path, err := e2eConfigPath()
	if err != nil {
		logf("E2E done fail %v", err)
		return
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		logf("E2E done fail %v", err)
		return
	}
	var cfg e2eConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		logf("E2E done fail reading %s: %v", path, err)
		return
	}
	_ = e2eRun(a, cfg, logf)
}

// e2eConfigPath is e2e.json, in the folder gui.json lives in
func e2eConfigPath() (string, error) {
	gui, err := guiConfigPath()
	if err != nil {
		return "", err
	}

	return filepath.Join(filepath.Dir(gui), e2eFileName), nil
}

// e2eRun drives one download through the App's own methods, the calls the
// window makes, and logs its progress. It always ends with one "E2E done" line
// and returns the failure, if any.
func e2eRun(a *App, cfg e2eConfig, logf func(string, ...any)) (err error) {
	defer func() {
		if err != nil {
			logf("E2E done fail %v", err)
			return
		}
		logf("E2E done ok")
	}()
	if cfg.URL == "" || cfg.Chapters == "" {
		return errors.New("e2e.json needs a url and chapters")
	}

	if cfg.Language != "" {
		// the window applies a picked language and reloads in one step, so do the same
		o := a.Options()
		o.Language = cfg.Language
		err = a.SetOptionsAndLoad(o, cfg.URL)
	} else {
		err = a.Load(cfg.URL)
	}
	if err != nil {
		return err
	}
	st, err := e2eWait(a, logf, func(st State) bool { return !st.Loading })
	if err != nil {
		return err
	}
	if st.LoadError != "" {
		return errors.New(st.LoadError)
	}

	// the window's select-none, then the range box, which adds to the selection
	if err := a.SetAll(false); err != nil {
		return err
	}
	n, err := a.SelectRange(cfg.Chapters)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("no chapter of %q matches %q", st.Title, cfg.Chapters)
	}
	if err := a.Start(); err != nil {
		return err
	}
	done, err := e2eWait(a, logf, func(st State) bool { return st.Summary != nil && !st.Running })
	if err != nil {
		return err
	}

	return e2eCheckRun(*done.Summary, a.ctrl.Log(), logf)
}

// e2eCheckRun fails the run unless it saved something new, then logs and checks
// the saved files. A re-run with skip-existing saves nothing: that's a failure
// too, since it proves no download landed.
func e2eCheckRun(sum SummaryDTO, lines []LogLine, logf func(string, ...any)) error {
	switch {
	case sum.Error != "":
		return errors.New(sum.Error)
	case sum.Cancelled:
		return errors.New("the run was cancelled")
	case len(sum.Failures) > 0:
		f := sum.Failures[0]
		return fmt.Errorf("%d failure(s), first: %s: %s", len(sum.Failures), f.Label, f.Reason)
	case sum.Saved == 0 && sum.Existing > 0:
		return fmt.Errorf("nothing new was saved: %d file(s) already existed, clear the output folder and run again", sum.Existing)
	case sum.Saved == 0:
		return errors.New("nothing was saved")
	}

	return e2eCheckSaved(sum, lines, logf)
}

// e2eCheckSaved logs the path of each file the run saved and fails when one
// isn't on disk. A bundle is named by the summary; chapters and volumes are
// named only by the packer's "saved <name>" log lines.
func e2eCheckSaved(sum SummaryDTO, lines []LogLine, logf func(string, ...any)) error {
	if sum.Bundled {
		if sum.Bundle == "" {
			return errors.New("the bundle run saved no file")
		}
		return e2eCheckFile(filepath.Join(sum.Dir, sum.Bundle), logf)
	}

	const prefix = "saved "
	saved := 0
	for _, line := range lines {
		name, ok := strings.CutPrefix(line.Text, prefix)
		if !ok {
			continue
		}
		if err := e2eCheckFile(filepath.Join(sum.Dir, name), logf); err != nil {
			return err
		}
		saved++
	}
	if saved == 0 {
		return errors.New("no saved file was logged")
	}

	return nil
}

// e2eCheckFile logs path as saved and fails when it's missing or empty
func e2eCheckFile(path string, logf func(string, ...any)) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("saved file is missing: %w", err)
	}
	if info.Size() == 0 {
		return fmt.Errorf("saved file is empty: %s", path)
	}
	logf("E2E saved %s", path)

	return nil
}

// e2eWait polls the App's state until done reports true, logging each change,
// and cancels the run and fails when e2eTimeout passes first
func e2eWait(a *App, logf func(string, ...any), done func(State) bool) (State, error) {
	deadline := time.Now().Add(e2eTimeout)
	last := ""
	for {
		st := a.State()
		if line := e2eStateLine(st); line != last {
			last = line
			logf("E2E state %s", line)
		}
		if done(st) {
			return st, nil
		}
		if time.Now().After(deadline) {
			a.Cancel()
			return st, errors.New("timed out waiting for the app")
		}
		time.Sleep(e2ePoll)
	}
}

// e2eStateLine is the state as one greppable line
func e2eStateLine(st State) string {
	switch {
	case st.Loading:
		return "loading"
	case st.LoadError != "":
		return "load-failed " + st.LoadError
	case st.Summary != nil && !st.Running:
		return fmt.Sprintf("finished saved=%d failures=%d", st.Summary.Saved, len(st.Summary.Failures))
	case st.Running:
		return "running"
	case st.Loaded:
		return fmt.Sprintf("loaded chapters=%d", st.ChapterCount)
	}

	return "idle"
}
