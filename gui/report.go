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
	// reportBare is the form with nothing prefilled, for when not even the version fits
	reportBare = reportBase + "?template=" + reportTemplate
	// reportLimit is the longest prefilled link: GitHub drops the prefill
	// through its login redirect above about 4500 characters
	reportLimit = 3500
	// reportLimitWindows is what Windows's opener takes
	reportLimitWindows = 2000
	reportLineRunes    = 300
	reportLinkRunes    = 500
	reportTitleRunes   = 100
	// reportTitlePrefix is the form's own title, kept when there's nothing to add
	reportTitlePrefix = "[Bug]: "
	reportNote        = "(older lines left out; the whole log is on the clipboard)"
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

// reportURL is the bug form's link with r's fields, the link and the log cut so
// the whole link is at most limit characters
func reportURL(r report, limit int) string {
	version := strings.ToValidUTF8(r.Version, "\uFFFD")
	if len(reportQuery("", "", version, "")) > limit {
		return reportBare
	}
	fullLink := reportLink(strings.ToValidUTF8(r.Link, "\uFFFD"))
	// half the room at most for the title and the link, so the log always has the rest
	title := fitRunes(reportTitle(fullLink, r.Log, r.Home), func(s string) bool {
		return len(reportQuery(s, "", version, "")) <= limit/2
	})
	link := cutRunes(fullLink, reportLinkRunes)
	link = fitRunes(link, func(s string) bool { return len(reportQuery(title, s, version, "")) <= limit/2 })

	lines := reportLines(r.Log, r.Home)
	if whole := strings.Join(lines, "\n"); len(reportQuery(title, link, version, whole)) <= limit {
		return reportQuery(title, link, version, whole)
	}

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
	// keep puts line at i when the form still fits with it, and undoes it when not
	keep := func(i int, line string) bool {
		saved, wasKept := lines[i], kept[i]
		lines[i], kept[i] = line, true
		if len(reportQuery(title, link, version, output())) <= limit {
			return true
		}
		lines[i], kept[i] = saved, wasKept
		return false
	}

	// warnings and errors go first, then the other lines, both newest first; a
	// pass stops at the first line that doesn't fit, after cutting that line to
	// the room left when the pass has kept nothing yet
	for _, important := range []bool{true, false} {
		passKept := false
		for i := len(lines) - 1; i >= 0; i-- {
			if (r.Log[i].Level != LogInfo) != important {
				continue
			}
			if keep(i, lines[i]) {
				passKept = true
				continue
			}
			if !passKept {
				// keep stores the cut that fits
				fitRunes(lines[i], func(s string) bool { return keep(i, s) })
			}
			break
		}
	}

	for _, k := range kept {
		if k {
			return reportQuery(title, link, version, output())
		}
	}

	// without a line kept, the note would only claim lines it doesn't show
	return reportQuery(title, link, version, "")
}

// reportQuery is the bug form's link with the given fields; title, url and output
// are left out when empty
func reportQuery(title, link, version, output string) string {
	values := url.Values{}
	values.Set("template", reportTemplate)
	if title != "" {
		values.Set("title", title)
	}
	if link != "" {
		values.Set("url", link)
	}
	values.Set("version", version)
	if output != "" {
		values.Set("output", output)
	}

	return reportBase + "?" + values.Encode()
}

// reportTitle is the form's title: the link's host and the newest error, each
// part left out when missing. A title of the host alone would not say what failed.
func reportTitle(link string, log []LogLine, home string) string {
	message := ""
	for i := len(log) - 1; i >= 0; i-- {
		if log[i].Level == LogError {
			message = reportErrorMessage(log[i].Text, home)
			break
		}
	}
	if message == "" {
		return reportTitlePrefix
	}
	host := reportHost(link)
	if host == "" {
		return cutRunes(reportTitlePrefix+message, reportTitleRunes)
	}

	return cutRunes(reportTitlePrefix+host+": "+message, reportTitleRunes)
}

// reportErrorMessage is an error line's text on one line, without the lead the
// download puts before it ("error downloading Chapter 1: "), and with the home
// folder written as "~" as in the log
func reportErrorMessage(text, home string) string {
	text = homeTilde(strings.ToValidUTF8(text, "\uFFFD"), home)
	if _, rest, ok := strings.Cut(text, ": "); ok && strings.HasPrefix(text, "error ") && rest != "" {
		text = rest
	}

	return strings.Join(strings.Fields(text), " ")
}

// reportHost is the host of link without "www.", or "" when it has none
func reportHost(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}

	return strings.TrimPrefix(u.Host, "www.")
}

// reportLink is link without the user name and password a URL may carry, or ""
// when it doesn't parse, so nothing is sent that can't be checked
func reportLink(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	if u.User == nil {
		return link
	}
	u.User = nil

	return u.String()
}

// reportLines formats log lines as the window's copy does, with the home folder
// written as "~" and each line cut to reportLineRunes
func reportLines(log []LogLine, home string) []string {
	out := make([]string, 0, len(log))
	for _, l := range log {
		text := homeTilde(strings.ToValidUTF8(l.Text, "\uFFFD"), home)
		if l.Level != LogInfo {
			text = strings.ToUpper(logLevelName(l.Level)) + ": " + text
		}
		out = append(out, cutRunes(text, reportLineRunes))
	}

	return out
}

// homeTilde writes "~" for home wherever text holds it, but not for a longer name
// (/Users/anabel). Inside another path too, as the user's name must not show. A
// Windows home matches whatever the case and the separators, and with each \
// doubled too, as a Go %q string writes it.
func homeTilde(text, home string) string {
	if utf8.RuneCountInString(home) <= 1 || !(strings.HasPrefix(home, "/") || driveHome.MatchString(home)) {
		return text
	}
	text = tildeFor(text, home)
	if driveHome.MatchString(home) {
		text = tildeFor(text, strings.ReplaceAll(home, `\`, `\\`))
	}

	return text
}

// tildeFor is homeTilde for one spelling of home
func tildeFor(text, home string) string {
	folded, want := text, home
	if driveHome.MatchString(home) {
		folded, want = foldPath(text), foldPath(home)
	}

	var b strings.Builder
	from := 0
	for {
		j := strings.Index(folded[from:], want)
		if j < 0 {
			break
		}
		i := from + j
		end := i + len(want)
		b.WriteString(text[from:i])
		if end < len(folded) && pathNameByte(folded[end]) {
			b.WriteString(text[i:end])
		} else {
			b.WriteString("~")
		}
		from = end
	}
	b.WriteString(text[from:])

	return b.String()
}

// pathNameByte reports whether c continues a file name. A dot doesn't, as it can
// end the sentence.
func pathNameByte(c byte) bool {
	return c >= utf8.RuneSelf || c == '-' || c == '_' ||
		'0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// foldPath lowercases ASCII and writes / as \, one byte for one byte, so offsets
// in the folded text are offsets in the original
func foldPath(s string) string {
	b := []byte(s)
	for i, c := range b {
		switch {
		case 'A' <= c && c <= 'Z':
			b[i] = c + ('a' - 'A')
		case c == '/':
			b[i] = '\\'
		}
	}

	return string(b)
}

// cutRunes returns s cut to n runes, the last one an ellipsis when it cut
func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}

	return string([]rune(s)[:n-1]) + "…"
}

// fitRunes returns s, or else its longest rune prefix with an ellipsis for which
// ok holds, or "" when none does. ok runs on the longest candidates first.
func fitRunes(s string, ok func(string) bool) string {
	if ok(s) {
		return s
	}
	runes := []rune(s)
	for n := len(runes) - 1; n > 0; n-- {
		if cut := string(runes[:n]) + "…"; ok(cut) {
			return cut
		}
	}

	return ""
}

// ReportProblem opens the bug form prefilled with the link, the version and the
// log's end. An empty link is the Series view's URL, unless library picks the
// library update's log, which has no link. Nothing is posted until the person
// submits the form.
func (a *App) ReportProblem(link string, library bool) error {
	if link == "" && !library {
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
