// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"unicode"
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
	// siteTemplate is the New site request form, for a site no grabber recognises
	siteTemplate = "2-site-request.yml"
	// siteTitlePrefix is the form's own title, which the host follows
	siteTitlePrefix = "[Site request]: "
	siteBare        = reportBase + "?template=" + siteTemplate
)

// driveHome matches a Windows home folder, which the tests run on any OS
var driveHome = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// report is what the bug form is prefilled with
type report struct {
	Link    string
	Version string
	// Home is replaced by "~" in the log; empty or relative means none
	Home string
	// Library is set for the library update's log, whose errors name their own series
	Library bool
	Log     []LogLine
}

// reportURL is the bug form's link with r's fields, the link and the log cut so
// the whole link is at most limit characters
func reportURL(r report, limit int) string {
	version := strings.ToValidUTF8(r.Version, "\uFFFD")
	if len(reportQuery("", "", version, "")) > limit {
		return reportBare
	}
	fullLink := reportLink(strings.ToValidUTF8(r.Link, "\uFFFD"))
	// half the room at most for the link and the title, so the log always has the rest
	link := fitRunes(cutRunes(fullLink, reportLinkRunes), func(s string) bool {
		return len(reportQuery("", s, version, "")) <= limit/2
	})
	title := fitTitle(reportTitle(fullLink, r.Library, r.Log, r.Home), func(s string) bool {
		return len(reportQuery(s, link, version, "")) <= limit/2
	})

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

// reportTitle is the form's title: the newest error's message, after the host of
// the link when that error is about the link (a library update's line names its
// own series). Without an error it's the prefix alone.
func reportTitle(link string, library bool, log []LogLine, home string) string {
	var newest *LogLine
	for i := len(log) - 1; i >= 0; i-- {
		if log[i].Level == LogError {
			newest = &log[i]
			break
		}
	}
	if newest == nil {
		return reportTitlePrefix
	}
	message := reportErrorMessage(*newest, home)
	if message == "" {
		return reportTitlePrefix
	}

	host := ""
	switch {
	case library && link == "":
		host = reportHost(newest.series)
	case link != "" && reportLink(newest.series) == link:
		host = reportHost(link)
	}
	if host == "" {
		return cutRunes(reportTitlePrefix+message, reportTitleRunes)
	}

	return cutRunes(reportTitlePrefix+host+": "+message, reportTitleRunes)
}

// reportErrorMessage is the message of an error line for the title: its reason
// when it has one, else its whole text, with the home folder written as "~" as in
// the log, and on one line without control or format characters
func reportErrorMessage(l LogLine, home string) string {
	text := l.Text
	if l.reason != "" {
		text = l.reason
	}

	return cleanTitle(homeTilde(strings.ToValidUTF8(text, "\uFFFD"), home))
}

// cleanTitle is s on one line: control characters become spaces, format characters
// (zero-width joiners, bidi marks) go, and the runs of spaces collapse
func cleanTitle(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Cf, r):
			return -1
		case unicode.IsControl(r):
			return ' '
		}

		return r
	}, s)

	return strings.Join(strings.Fields(s), " ")
}

// fitTitle is fitRunes for a title, which keeps its prefix and some text after it,
// else the bare prefix
func fitTitle(title string, ok func(string) bool) string {
	if title == reportTitlePrefix {
		return title
	}
	hasText := func(s string) bool {
		return strings.HasPrefix(s, reportTitlePrefix) &&
			utf8.RuneCountInString(strings.TrimSuffix(s, "…")) > utf8.RuneCountInString(reportTitlePrefix)
	}
	if fitted := fitRunes(title, func(s string) bool { return hasText(s) && ok(s) }); fitted != "" {
		return fitted
	}

	return reportTitlePrefix
}

// reportHost is the host of link without "www.", or "" when it has none
func reportHost(link string) string {
	u, err := url.Parse(reportLink(link))
	if err != nil {
		return ""
	}

	return cleanTitle(strings.TrimPrefix(u.Host, "www."))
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

// siteRequestURL is the site request form's link for an unrecognised site: its
// host, the series link and the app's version. Over limit it drops the notes, then
// cuts the link, then falls back to the bare form.
func siteRequestURL(link, version string, limit int) string {
	host := reportHost(link)
	series := cutRunes(reportLink(strings.ToValidUTF8(link, "\uFFFD")), reportLinkRunes)
	query := func(series, notes string) string {
		values := url.Values{}
		values.Set("template", siteTemplate)
		values.Set("title", siteTitlePrefix+host)
		if host != "" {
			values.Set("site-name", host)
		}
		if series != "" {
			values.Set("series-url", series)
		}
		if notes != "" {
			values.Set("notes", notes)
		}

		return reportBase + "?" + values.Encode()
	}

	notes := "App version: " + version
	if full := query(series, notes); len(full) <= limit {
		return full
	}
	if short := query(series, ""); len(short) <= limit {
		return short
	}
	fitted := fitRunes(series, func(s string) bool { return len(query(s, "")) <= limit })
	if fitted == "" {
		return siteBare
	}

	return query(fitted, "")
}

// ReportProblem opens the bug form prefilled with the link, the version and the
// log's end. An empty link is the Series view's URL, unless library picks the
// library update's log, which has no link. A Series link no grabber recognises
// opens the site request form instead. Nothing is posted until the person
// submits the form.
func (a *App) ReportProblem(link string, library bool) error {
	if link == "" && !library {
		link = a.ctrl.URL()
	}
	version := a.version + " (" + hostOS + "/" + runtime.GOARCH + ")"
	limit := reportLimit
	if hostOS == "windows" {
		limit = reportLimitWindows
	}
	if !library && a.ctrl.reportsUnknownSite(link) {
		return a.sink.OpenURL(siteRequestURL(link, version, limit))
	}
	log := a.ctrl.Log()
	if library {
		log = a.ctrl.libraryLog()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}

	return a.sink.OpenURL(reportURL(report{
		Link:    link,
		Version: version,
		Home:    home,
		Library: library,
		Log:     log,
	}, limit))
}
