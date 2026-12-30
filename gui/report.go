// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"
)

const (
	reportBase     = "https://github.com/elboletaire/manga-downloader/issues/new"
	reportTemplate = "1-bug-report.yml"
	// reportLimit is the longest prefilled link: GitHub drops the prefill
	// through its login redirect above about 4500 characters
	reportLimit = 3500
	// reportLimitWindows is what Windows's opener takes
	reportLimitWindows = 2000
	reportLineRunes    = 300
	reportLinkRunes    = 500
	reportNote         = "(older lines left out; the whole log is on the clipboard)"
)

// driveHome matches a Windows home folder, which the tests run on any OS
var driveHome = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// report is what the bug form is prefilled with
type report struct {
	Link    string
	Version string
	// Home is replaced by "~" in the log; empty or relative means none
	Home string
	Log  []LogLine
}

// reportURL is the bug form's link with r's fields, its log cut so the whole
// link is at most limit characters
func reportURL(r report, limit int) string {
	link := cutRunes(r.Link, reportLinkRunes)
	if len(reportQuery(link, r.Version, "")) > limit {
		link = ""
	}

	lines := reportLines(r.Log, r.Home)
	if whole := strings.Join(lines, "\n"); len(reportQuery(link, r.Version, whole)) <= limit {
		return reportQuery(link, r.Version, whole)
	}

	// the warnings and errors go first, then the other lines, both newest first;
	// each pass stops at the first line that doesn't fit
	kept := make([]bool, len(lines))
	output := func() string {
		out := []string{reportNote}
		for i, line := range lines {
			if kept[i] {
				out = append(out, line)
			}
		}
		return strings.Join(out, "\n")
	}
	fits := func(i int) bool {
		kept[i] = true
		if len(reportQuery(link, r.Version, output())) <= limit {
			return true
		}
		kept[i] = false
		return false
	}
	for _, important := range []bool{true, false} {
		for i := len(lines) - 1; i >= 0; i-- {
			if (r.Log[i].Level != LogInfo) != important {
				continue
			}
			if !fits(i) {
				break
			}
		}
	}

	// without a line kept, the note would only claim lines it doesn't show
	for _, k := range kept {
		if k {
			return reportQuery(link, r.Version, output())
		}
	}

	return reportQuery(link, r.Version, "")
}

// reportQuery is the bug form's link with the given fields; url and output are
// left out when empty
func reportQuery(link, version, output string) string {
	values := url.Values{}
	values.Set("template", reportTemplate)
	if link != "" {
		values.Set("url", link)
	}
	values.Set("version", version)
	if output != "" {
		values.Set("output", output)
	}

	return reportBase + "?" + values.Encode()
}

// reportLines formats log lines as the window's copy does, with the home folder
// written as "~" and each line cut to reportLineRunes
func reportLines(log []LogLine, home string) []string {
	out := make([]string, 0, len(log))
	for _, l := range log {
		text := homeTilde(l.Text, home)
		if l.Level != LogInfo {
			text = strings.ToUpper(logLevelName(l.Level)) + ": " + text
		}
		out = append(out, cutRunes(text, reportLineRunes))
	}

	return out
}

// homeTilde writes "~" for home where text holds it as a whole path part, so
// /Users/ana leaves /Users/anabel alone
func homeTilde(text, home string) string {
	if utf8.RuneCountInString(home) <= 1 || !(strings.HasPrefix(home, "/") || driveHome.MatchString(home)) {
		return text
	}

	var b strings.Builder
	for {
		i := strings.Index(text, home)
		if i < 0 {
			break
		}
		end := i + len(home)
		b.WriteString(text[:i])
		if end == len(text) || text[end] == '/' || text[end] == '\\' {
			b.WriteString("~")
		} else {
			b.WriteString(home)
		}
		text = text[end:]
	}
	b.WriteString(text)

	return b.String()
}

// cutRunes returns s cut to n runes, the last one an ellipsis when it cut
func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}

	return string([]rune(s)[:n-1]) + "…"
}

// ReportProblem opens the bug form in the browser, prefilled with the link, the
// version and the end of the log. An empty link is the Series view's URL, and
// library picks the library update's log. Nothing is posted until the person
// submits the form.
func (a *App) ReportProblem(link string, library bool) error {
	if link == "" {
		link = a.ctrl.URL()
	}
	log := a.ctrl.Log()
	if library {
		log = a.ctrl.libraryLog()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	limit := reportLimit
	if hostOS == "windows" {
		limit = reportLimitWindows
	}

	return a.sink.OpenURL(reportURL(report{
		Link:    link,
		Version: a.version + " (" + hostOS + "/" + runtime.GOARCH + ")",
		Home:    home,
		Log:     log,
	}, limit))
}
