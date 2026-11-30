// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
)

// a library run is unattended while it runs (a check that needs a person
// fails its series at once), and only then; the series behind the check
// fails alone
func TestRunLibraryIsUnattended(t *testing.T) {
	noColor(t)
	f, _ := libraryFile(t, `defaults:
  output-dir: OUT
series:
  - url: https://checked.example/one
  - url: https://d.example/two
`)
	open := libraryOpener(t, map[string]*librarySite{
		"https://d.example/two": {title: "Two", pages: map[float64]int{1: 1}},
	})
	var during []bool
	checked := func(url string, s *grabber.Settings) (*core.Series, error) {
		during = append(during, browser.Unattended())
		if strings.Contains(url, "checked") {
			return nil, &browser.NeedsPersonError{Host: "checked.example"}
		}
		return open(url, s)
	}
	var buf bytes.Buffer

	code := runLibrary(&buf, f, libraryTestBase(), library.Options{}, checked)

	text := buf.String()
	if len(during) != 2 || !during[0] || !during[1] {
		t.Errorf("unattended while opening = %v, want on for both series", during)
	}
	if browser.Unattended() {
		t.Error("still unattended after the run")
	}
	if code != 1 {
		t.Errorf("exit code %d, want 1\n%s", code, text)
	}
	for _, want := range []string{
		"- https://checked.example/one: failed: a check on checked.example needs a person",
		"- Two: 1 saved, 0 already there, 0 failed",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
}
