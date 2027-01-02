// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/grabber"
)

// reportValues parses link's query, failing the test when the link isn't one
func reportValues(t *testing.T, link string) url.Values {
	t.Helper()
	if !strings.HasPrefix(link, reportBase+"?") {
		t.Fatalf("link = %q, want the bug form's base", link)
	}
	values, err := url.ParseQuery(strings.TrimPrefix(link, reportBase+"?"))
	if err != nil {
		t.Fatalf("ParseQuery(%q) = %v", link, err)
	}

	return values
}

// reportOutput is the log the link carries, split into its lines
func reportOutput(t *testing.T, link string) []string {
	t.Helper()
	output, ok := reportValues(t, link)["output"]
	if !ok {
		t.Fatalf("link has no output: %q", link)
	}

	return strings.Split(output[0], "\n")
}

func TestReportURLCarriesTheFields(t *testing.T) {
	link := reportURL(report{
		Link:    "https://mangadex.org/title/abc?x=1&y=2",
		Version: "v30.0.1 (darwin/arm64)",
		Log:     []LogLine{{Level: LogInfo, Text: "started"}, {Level: LogWarn, Text: "slow"}, {Level: LogError, Text: "failed"}},
	}, reportLimit)

	values := reportValues(t, link)
	want := map[string]string{
		"template": reportTemplate,
		"url":      "https://mangadex.org/title/abc?x=1&y=2",
		"version":  "v30.0.1 (darwin/arm64)",
		"output":   "started\nWARN: slow\nERROR: failed",
	}
	for key, value := range want {
		if got := values.Get(key); got != value {
			t.Errorf("%s = %q, want %q", key, got, value)
		}
	}
}

func TestReportURLLeavesOutEmptyURLAndOutput(t *testing.T) {
	values := reportValues(t, reportURL(report{Version: "v1"}, reportLimit))

	if _, ok := values["url"]; ok {
		t.Errorf("url = %q, want it left out", values.Get("url"))
	}
	if _, ok := values["output"]; ok {
		t.Errorf("output = %q, want it left out", values.Get("output"))
	}
	if got := values.Get("version"); got != "v1" {
		t.Errorf("version = %q, want v1", got)
	}
}

func TestReportURLShortLogGoesWhole(t *testing.T) {
	log := []LogLine{{Level: LogInfo, Text: "one"}, {Level: LogError, Text: "two"}, {Level: LogInfo, Text: "three"}}
	got := reportOutput(t, reportURL(report{Version: "v1", Log: log}, reportLimit))

	if want := []string{"one", "ERROR: two", "three"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("output = %q, want %q", got, want)
	}
}

// numberedLog is n info lines, each named by its position
func numberedLog(n int) []LogLine {
	log := make([]LogLine, n)
	for i := range log {
		log[i] = LogLine{Level: LogInfo, Text: fmt.Sprintf("line %04d", i)}
	}

	return log
}

func TestReportURLLongLogStaysWithinTheLimit(t *testing.T) {
	for _, limit := range []int{reportLimit, reportLimitWindows} {
		log := numberedLog(3000)
		log[10] = LogLine{Level: LogError, Text: "the failure"}
		link := reportURL(report{Link: "https://example.com/x", Version: "v1", Log: log}, limit)

		if n := len(link); n > limit {
			t.Errorf("limit %d: link is %d characters", limit, n)
		}
		lines := reportOutput(t, link)
		if lines[0] != reportNote {
			t.Errorf("limit %d: first line = %q, want the note", limit, lines[0])
		}

		// the kept lines are whole and in their original order
		last := -1
		for _, line := range lines[1:] {
			var n int
			if _, err := fmt.Sscanf(line, "line %d", &n); err == nil {
				if n <= last {
					t.Errorf("limit %d: line %q out of order after %d", limit, line, last)
				}
				last = n
				continue
			}
			if line != "ERROR: the failure" {
				t.Errorf("limit %d: unexpected line %q", limit, line)
			}
		}
		if last != 2999 {
			t.Errorf("limit %d: last kept line is %d, want the newest 2999", limit, last)
		}
	}
}

func TestReportURLKeepsTheErrorAndTheNewestLines(t *testing.T) {
	log := []LogLine{{Level: LogError, Text: "boom"}}
	log = append(log, numberedLog(500)...)
	lines := reportOutput(t, reportURL(report{Version: "v1", Log: log}, reportLimit))

	if lines[0] != reportNote {
		t.Fatalf("first line = %q, want the note", lines[0])
	}
	if lines[1] != "ERROR: boom" {
		t.Errorf("second line = %q, want the error kept", lines[1])
	}
	if last := lines[len(lines)-1]; last != "line 0499" {
		t.Errorf("last line = %q, want the newest", last)
	}
}

func TestReportURLKeepsUTF8WhenCut(t *testing.T) {
	log := []LogLine{}
	for i := 0; i < 400; i++ {
		log = append(log, LogLine{Level: LogInfo, Text: strings.Repeat("漫画😀", 20)})
	}
	link := reportURL(report{Link: strings.Repeat("ñ", 100), Version: "v1", Log: log}, reportLimit)

	values := reportValues(t, link)
	if !utf8.ValidString(values.Get("url")) || !utf8.ValidString(values.Get("output")) {
		t.Errorf("fields are not valid UTF-8 after cutting")
	}
	if n := utf8.RuneCountInString(values.Get("url")); n != 100 {
		t.Errorf("link has %d runes, want 100", n)
	}
	for _, line := range reportOutput(t, link) {
		if utf8.RuneCountInString(line) > reportLineRunes {
			t.Errorf("line has %d runes, want at most %d", utf8.RuneCountInString(line), reportLineRunes)
		}
	}
}

func TestReportURLLeavesOutputOutWhenNoLineFits(t *testing.T) {
	log := []LogLine{{Level: LogError, Text: strings.Repeat("x", 300)}}
	base := reportURL(report{Version: "v1"}, reportLimit)

	link := reportURL(report{Version: "v1", Log: log}, len(base))
	if _, ok := reportValues(t, link)["output"]; ok {
		t.Errorf("output = %q, want it left out", reportValues(t, link).Get("output"))
	}
	if n := len(link); n > len(base) {
		t.Errorf("link is %d characters, want at most %d", n, len(base))
	}
}

func TestHomeTilde(t *testing.T) {
	tests := []struct {
		name, text, home, want string
	}{
		{"unix", "saved to /Users/ana/Manga/x.cbz", "/Users/ana", "saved to ~/Manga/x.cbz"},
		{"windows", `saved to C:\Users\x\Manga`, `C:\Users\x`, `saved to ~\Manga`},
		{"sibling name untouched", "saved to /Users/anabel/x", "/Users/ana", "saved to /Users/anabel/x"},
		{"exact home", "in /Users/ana", "/Users/ana", "in ~"},
		{"windows sibling", `C:\Users\xy\a`, `C:\Users\x`, `C:\Users\xy\a`},
		{"one character home", "/ and /x", "/", "/ and /x"},
		{"relative home", "a/b", "a", "a/b"},
		{"empty home", "a/b", "", "a/b"},
		{"inside another path", "/Volumes/Backup/Users/ana/x", "/Users/ana", "/Volumes/Backup~/x"},
		{"file URL", "file:///Users/ana/x", "/Users/ana", "file://~/x"},
		{"list of paths", "[/Users/ana/a /Users/ana]", "/Users/ana", "[~/a ~]"},
		{"after a line break", "a\n/Users/ana: denied", "/Users/ana", "a\n~: denied"},
		{"end of a sentence", "can't open /Users/ana.", "/Users/ana", "can't open ~."},
		{"non-ASCII sibling", "/Users/anaïs/x", "/Users/ana", "/Users/anaïs/x"},
		{"after a parenthesis", "(/Users/ana/x)", "/Users/ana", "(~/x)"},
		{"windows case and separators", "saved to c:/users/X/a", `C:\Users\x`, "saved to ~/a"},
		{"escaped backslashes too", `C:\\Users\\x\\a`, `C:\Users\x`, `~\\a`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := homeTilde(tt.text, tt.home); got != tt.want {
				t.Errorf("homeTilde(%q, %q) = %q, want %q", tt.text, tt.home, got, tt.want)
			}
		})
	}
}

func TestReportLinesHideTheHomeFolder(t *testing.T) {
	got := reportLines([]LogLine{{Level: LogWarn, Text: "/Users/ana/x"}}, "/Users/ana")
	if want := "WARN: ~/x"; got[0] != want {
		t.Errorf("line = %q, want %q", got[0], want)
	}
}

// the form's id for each field the report prefills, as text fields
var reportTemplateFields = regexp.MustCompile(`(?m)^  - type: (input|textarea)\n    id: (url|version|output)$`)

func TestBugTemplateHasThePrefilledFields(t *testing.T) {
	body, err := os.ReadFile("../.github/ISSUE_TEMPLATE/1-bug-report.yml")
	if err != nil {
		t.Fatal(err)
	}

	found := map[string]bool{}
	for _, m := range reportTemplateFields.FindAllStringSubmatch(string(body), -1) {
		found[m[2]] = true
	}
	for _, id := range []string{"url", "version", "output"} {
		if !found[id] {
			t.Errorf("bug form has no text field with id %q, which the report prefills", id)
		}
	}
}

func TestReportURLCutsTheNewestLineToTheRoom(t *testing.T) {
	log := []LogLine{{Level: LogWarn, Text: "older warning"}, {Level: LogInfo, Text: "older info"}, {Level: LogError, Text: strings.Repeat("漫", 300)}}
	link := reportURL(report{Version: "v1", Log: log}, reportLimitWindows)

	if n := len(link); n > reportLimitWindows {
		t.Fatalf("link is %d characters, want at most %d", n, reportLimitWindows)
	}
	lines := reportOutput(t, link)
	if got := lines[len(lines)-1]; !strings.HasPrefix(got, "ERROR: 漫") || !strings.HasSuffix(got, "…") {
		t.Errorf("last line = %q, want the error cut to the room left", got)
	}
}

func TestReportURLDenseEncodingStaysWithinTheLimit(t *testing.T) {
	log := make([]LogLine, 400)
	for i := range log {
		log[i] = LogLine{Level: LogWarn, Text: strings.Repeat("/:&=", 60) + fmt.Sprint(i)}
	}
	for _, limit := range []int{reportLimit, reportLimitWindows} {
		link := reportURL(report{Link: "https://example.com/" + strings.Repeat("a/", 100), Version: "v1 (linux/amd64)", Log: log}, limit)
		if n := len(link); n > limit {
			t.Errorf("limit %d: link is %d characters", limit, n)
		}
	}
}

func TestReportURLCutsALongLinkToTheRoom(t *testing.T) {
	link := reportURL(report{
		Link:    "https://example.com/" + strings.Repeat("漫", 500),
		Version: "v1",
		Log:     []LogLine{{Level: LogError, Text: "chapter list failed"}},
	}, reportLimitWindows)

	if n := len(link); n > reportLimitWindows {
		t.Fatalf("link is %d characters, want at most %d", n, reportLimitWindows)
	}
	if got := reportValues(t, link).Get("url"); !strings.HasSuffix(got, "…") || utf8.RuneCountInString(got) < 50 {
		t.Errorf("url = %q, want the link cut to half the room", got)
	}
	if lines := reportOutput(t, link); lines[0] != "ERROR: chapter list failed" {
		t.Errorf("output = %q, want the log kept beside a long link", lines)
	}
}

func TestReportURLBareWhenVersionDoesNotFit(t *testing.T) {
	if got := reportURL(report{Link: "https://example.com", Version: strings.Repeat("v", 4000)}, reportLimit); got != reportBare {
		t.Errorf("link = %q, want the bare form", got)
	}
}

func TestReportURLKeepsValidUTF8(t *testing.T) {
	log := []LogLine{{Level: LogError, Text: "bad \xff\xfe bytes"}}
	link := reportURL(report{Link: "https://example.com/\xff\xfe", Version: "v\xff", Log: log}, reportLimit)

	values := reportValues(t, link)
	if got := values.Get("url"); got != "https://example.com/\uFFFD" {
		t.Errorf("url = %q, want the invalid bytes replaced", got)
	}
	if got := values.Get("version"); got != "v\uFFFD" {
		t.Errorf("version = %q, want the invalid bytes replaced", got)
	}
	if lines := reportOutput(t, link); lines[0] != "ERROR: bad \uFFFD bytes" {
		t.Errorf("line = %q, want the invalid bytes replaced", lines[0])
	}
}

func TestReportURLDropsTheUserinfo(t *testing.T) {
	link := reportURL(report{Link: "https://user:secret@example.com/x", Version: "v1"}, reportLimit)

	if got := reportValues(t, link).Get("url"); got != "https://example.com/x" {
		t.Errorf("url = %q, want the link without user and password", got)
	}
	if strings.Contains(link, "secret") {
		t.Errorf("link carries the password: %q", link)
	}
}

// reportErr is an error line of the log, with the reason and series it records
func reportErr(text, reason, series string) LogLine {
	return LogLine{Level: LogError, Text: text, reason: reason, series: series}
}

func TestReportTitle(t *testing.T) {
	const series = "https://one.mgkomik.to/komik/pick-me-up/"
	tests := []struct {
		name    string
		link    string
		library bool
		log     []LogLine
		want    string
	}{
		{"host and reason", series, false,
			[]LogLine{reportErr("error downloading Chapter 1: no pages found", "no pages found", series)},
			"[Bug]: one.mgkomik.to: no pages found"},
		{"reason, not the chapter title with colons", series, false,
			[]LogLine{reportErr("error downloading Chapter 12: The Return: no pages found", "no pages found", series)},
			"[Bug]: one.mgkomik.to: no pages found"},
		{"without a reason the whole line", series, false,
			[]LogLine{reportErr("error fetching Chapter 2: x", "", series)},
			"[Bug]: one.mgkomik.to: error fetching Chapter 2: x"},
		{"www is dropped", "https://www.example.com/x", false,
			[]LogLine{reportErr("", "boom", "https://www.example.com/x")}, "[Bug]: example.com: boom"},
		{"port is kept", "http://127.0.0.1:8080/x", false,
			[]LogLine{reportErr("", "boom", "http://127.0.0.1:8080/x")}, "[Bug]: 127.0.0.1:8080: boom"},
		{"no error", series, false, []LogLine{{Level: LogWarn, Text: "slow"}}, "[Bug]: "},
		{"no log", "", false, nil, "[Bug]: "},
		{"error without link", "", false, []LogLine{reportErr("error packing X: disk full", "disk full", "")}, "[Bug]: disk full"},
		{"newest error wins", series, false, []LogLine{
			reportErr("", "first", series), {Level: LogInfo, Text: "x"}, reportErr("", "second", series),
		}, "[Bug]: one.mgkomik.to: second"},
		{"error of another series has no host", series, false,
			[]LogLine{reportErr("", "boom", "https://other.example/x")}, "[Bug]: boom"},
		{"error with no series has no host", series, false,
			[]LogLine{reportErr("", "boom", "")}, "[Bug]: boom"},
		{"link without an error", series, false, []LogLine{{Level: LogWarn, Text: "slow"}}, "[Bug]: "},
		{"library error names its own series", "", true,
			[]LogLine{reportErr("", "boom", series)}, "[Bug]: one.mgkomik.to: boom"},
		{"library error without a series", "", true,
			[]LogLine{reportErr("", "boom", "")}, "[Bug]: boom"},
		{"no link and not the library: no host", "", false,
			[]LogLine{reportErr("", "boom", series)}, "[Bug]: boom"},
		{"multi-line reason on one line", series, false,
			[]LogLine{reportErr("", "first\n  second", series)}, "[Bug]: one.mgkomik.to: first second"},
		{"control and format characters", series, false,
			[]LogLine{reportErr("", "a\u200bb\tc\x00d", series)}, "[Bug]: one.mgkomik.to: ab c d"},
		{"unparseable link", "://bad", false, []LogLine{reportErr("", "boom", "://bad")}, "[Bug]: boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reportTitle(reportLink(tt.link), tt.library, tt.log, ""); got != tt.want {
				t.Errorf("reportTitle() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReportTitleHidesTheHomeFolder(t *testing.T) {
	got := reportTitle("", false, []LogLine{reportErr("", "saving /Users/ana/Manga/x.cbz: denied", "")}, "/Users/ana")
	if want := "[Bug]: saving ~/Manga/x.cbz: denied"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
}

func TestReportTitleCutsOnARuneBoundary(t *testing.T) {
	got := reportTitle("https://example.com", false, []LogLine{reportErr(strings.Repeat("漫", 200), "", "https://example.com")}, "")

	if n := utf8.RuneCountInString(got); n != reportTitleRunes {
		t.Errorf("title has %d runes, want %d", n, reportTitleRunes)
	}
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
		t.Errorf("title = %q, want valid UTF-8 ending in an ellipsis", got)
	}
}

func TestFitTitleKeepsThePrefixAndSomeText(t *testing.T) {
	fits := func(runes int) func(string) bool {
		return func(s string) bool { return utf8.RuneCountInString(s) <= runes }
	}
	if got := fitTitle("[Bug]: one.example: boom", fits(9)); got != "[Bug]: o…" {
		t.Errorf("fitTitle = %q, want the title cut to some text", got)
	}
	// "[Bug]: …" has no text after its prefix
	if got := fitTitle("[Bug]: one.example: boom", fits(8)); got != reportTitlePrefix {
		t.Errorf("fitTitle = %q, want the prefix alone", got)
	}
	if got := fitTitle(reportTitlePrefix, fits(3)); got != reportTitlePrefix {
		t.Errorf("fitTitle = %q, want the prefix alone", got)
	}
}

func TestReportURLCarriesTheTitle(t *testing.T) {
	link := reportURL(report{
		Link:    "https://one.mgkomik.to/komik/pick-me-up/",
		Version: "v30.2.0 (android/arm64)",
		Log: []LogLine{
			{Level: LogInfo, Text: "Loaded Endless Gacha: 234 chapters"},
			{Level: LogInfo, Text: "Downloading 1 chapter of Endless Gacha"},
			reportErr("error downloading Chapter 1: no pages found", "no pages found", "https://one.mgkomik.to/komik/pick-me-up/"),
		},
	}, reportLimit)

	values := reportValues(t, link)
	if got, want := values.Get("title"), "[Bug]: one.mgkomik.to: no pages found"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got := values.Get("url"); got != "https://one.mgkomik.to/komik/pick-me-up/" {
		t.Errorf("url = %q", got)
	}
	if got := values.Get("version"); got != "v30.2.0 (android/arm64)" {
		t.Errorf("version = %q", got)
	}
}

func TestReportURLWithoutAnErrorHasThePrefixAlone(t *testing.T) {
	values := reportValues(t, reportURL(report{Link: "https://example.com/x", Version: "v1", Log: []LogLine{{Level: LogWarn, Text: "slow"}}}, reportLimit))

	if got := values.Get("title"); got != "[Bug]: " {
		t.Errorf("title = %q, want the prefix alone", got)
	}
}

func TestReportURLKeepsTheTitleWithALongLog(t *testing.T) {
	for _, limit := range []int{reportLimit, reportLimitWindows} {
		log := numberedLog(3000)
		log[10] = reportErr("error downloading Chapter 1: "+strings.Repeat("漫", 200), strings.Repeat("漫", 200), "https://one.mgkomik.to/x")
		link := reportURL(report{Link: "https://one.mgkomik.to/x", Version: "v1", Log: log}, limit)

		if n := len(link); n > limit {
			t.Errorf("limit %d: link is %d characters", limit, n)
		}
		title := reportValues(t, link).Get("title")
		if !strings.HasPrefix(title, "[Bug]: one.mgkomik.to: ") || !strings.HasSuffix(title, "…") {
			t.Errorf("limit %d: title = %q, want the host and the cut error", limit, title)
		}
		if lines := reportOutput(t, link); lines[0] != reportNote {
			t.Errorf("limit %d: output does not start with the note", limit)
		}
	}
}

func TestReportURLLinkArrivesWholeWithAUnicodeTitle(t *testing.T) {
	long := "https://example.com/" + strings.Repeat("ab/", 100)
	log := []LogLine{reportErr("", strings.Repeat("漫", 100), long)}
	link := reportURL(report{Link: long, Version: "v30.2.0 (windows/amd64)", Log: log}, reportLimitWindows)

	values := reportValues(t, link)
	if got := values.Get("url"); got != long {
		t.Errorf("url = %q, want the whole link", got)
	}
	title := values.Get("title")
	if !utf8.ValidString(title) || utf8.RuneCountInString(title) > reportTitleRunes || !strings.HasPrefix(title, "[Bug]: example.com: ") {
		t.Errorf("title = %q, want the host and some of the error", title)
	}
	if len(link) > reportLimitWindows {
		t.Errorf("link is %d characters, want at most %d", len(link), reportLimitWindows)
	}
}

func TestReportURLTitleWithUnicodeStaysWithinTheLimit(t *testing.T) {
	log := []LogLine{reportErr("", strings.Repeat("漫😀", 150), "https://例子.com/x")}
	for _, limit := range []int{reportLimit, reportLimitWindows} {
		link := reportURL(report{Link: "https://例子.com/" + strings.Repeat("ñ", 300), Version: "v1", Log: log}, limit)

		if n := len(link); n > limit {
			t.Errorf("limit %d: link is %d characters", limit, n)
		}
		title := reportValues(t, link).Get("title")
		if !utf8.ValidString(title) || utf8.RuneCountInString(title) > reportTitleRunes {
			t.Errorf("limit %d: title = %q, want valid UTF-8 within %d runes", limit, title, reportTitleRunes)
		}
	}
}

// reportTitleOf is the bug form's title for the controller's log and loaded series
func reportTitleOf(t *testing.T, c *Controller) string {
	t.Helper()
	return reportValues(t, reportURL(report{Link: c.URL(), Version: "v1", Log: c.Log()}, reportLimit)).Get("title")
}

func TestReportTitleOfALaterLoadIgnoresTheEarlierError(t *testing.T) {
	const good = "https://example.com/manga/test"
	const failing = "https://failing.example.org/manga/x"
	c, _, _ := newTestController(t, false, nil, chapters(2, 1)...)
	identify := c.identify
	c.identify = func(url string, s *grabber.Settings) (grabber.Site, []error) {
		if url == failing {
			return nil, []error{errors.New("no grabber for this site")}
		}
		return identify(url, s)
	}

	loadErr := c.Load(failing)
	if loadErr == nil {
		t.Fatal("Load of the failing site succeeded")
	}
	if err := c.Load(good); err != nil {
		t.Fatal(err)
	}

	if got, want := reportTitleOf(t, c), "[Bug]: "+cleanTitle(loadErr.Error()); got != want {
		t.Errorf("title = %q, want %q: the failed load's error, with no host of the loaded series", got, want)
	}
}

func TestReportTitleNamesTheHostOfTheSeriesWithTheError(t *testing.T) {
	c, _, _ := newTestController(t, false, nil, fakeChapter{number: 1, pages: 2, fail: map[int]bool{0: true}})
	if err := c.Load("https://example.com/manga/test"); err != nil {
		t.Fatal(err)
	}
	c.SetAll(true)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	waitFinished(t, c)

	if got := reportTitleOf(t, c); !strings.HasPrefix(got, "[Bug]: example.com: ") || len(got) <= len("[Bug]: example.com: ") {
		t.Errorf("title = %q, want the loaded series' host and the chapter's error", got)
	}
}

func TestLogErrorRecordsTheSeriesOfTheUpdate(t *testing.T) {
	c := NewController(&grabber.Settings{}, nil)
	c.mu.Lock()
	run := &libraryRun{seriesURL: "https://example.com/manga/lib"}
	c.libSeries, c.libRun = run, run
	c.logErrorLocked("error downloading Chapter 1: boom", "boom")
	c.mu.Unlock()

	if got := reportTitle("", true, c.libraryLog(), ""); got != "[Bug]: example.com: boom" {
		t.Errorf("title = %q, want the update's series named", got)
	}
	if got := c.Log(); len(got) != 0 {
		t.Errorf("window log = %v, want the update's line only", got)
	}
}

func TestReportTitleOfAFailedLoadNamesTheWindowsText(t *testing.T) {
	const desktopOnly = "https://example.org/manga/desktop-only"
	c, _, _ := newTestController(t, false, nil, chapters(1, 1)...)
	identify := c.identify
	c.identify = func(url string, s *grabber.Settings) (grabber.Site, []error) {
		if url == desktopOnly {
			return nil, []error{fmt.Errorf("site check: %w", browser.ErrMobileNoBrowser)}
		}
		return identify(url, s)
	}

	loadErr := c.Load(desktopOnly)
	if loadErr == nil {
		t.Fatal("Load of the desktop-only site succeeded")
	}
	text, _ := loadMessage(loadErr)
	if got, want := reportTitleOf(t, c), "[Bug]: example.org: "+cleanTitle(text); got != want {
		t.Errorf("title = %q, want %q: the text the window shows", got, want)
	}
}

// the form's id for each field the site request prefills, as text fields
var siteTemplateFields = regexp.MustCompile(`(?m)^  - type: (input|textarea)\n    id: (site-name|series-url|notes)$`)

func TestSiteTemplateHasThePrefilledFields(t *testing.T) {
	body, err := os.ReadFile("../.github/ISSUE_TEMPLATE/2-site-request.yml")
	if err != nil {
		t.Fatal(err)
	}

	found := map[string]bool{}
	for _, m := range siteTemplateFields.FindAllStringSubmatch(string(body), -1) {
		found[m[2]] = true
	}
	for _, id := range []string{"site-name", "series-url", "notes"} {
		if !found[id] {
			t.Errorf("site request form has no field with id %q, which the request prefills", id)
		}
	}
}

// siteRequestValues is the site request form's link parsed into its fields
func siteRequestValues(t *testing.T, link string) url.Values {
	t.Helper()
	if !strings.HasPrefix(link, reportBase+"?") {
		t.Fatalf("link = %q, want the new issue form's base", link)
	}
	values, err := url.ParseQuery(strings.TrimPrefix(link, reportBase+"?"))
	if err != nil {
		t.Fatalf("ParseQuery(%q) = %v", link, err)
	}

	return values
}

func TestSiteRequestURLPrefillsTheHost(t *testing.T) {
	values := siteRequestValues(t, siteRequestURL("https://user:pw@www.example.com/manga/x", "v1 (linux/amd64)", reportLimit))
	want := map[string]string{
		"template":   siteTemplate,
		"title":      "[Site request]: example.com",
		"site-name":  "example.com",
		"series-url": "https://www.example.com/manga/x",
		"notes":      "App version: v1 (linux/amd64)",
	}
	for key, w := range want {
		if got := values.Get(key); got != w {
			t.Errorf("%s = %q, want %q", key, got, w)
		}
	}
	for _, key := range []string{"url", "output", "version"} {
		if values.Has(key) {
			t.Errorf("%s = %q, want none on the site request", key, values.Get(key))
		}
	}
}

func TestSiteRequestURLWithoutAHostLeavesTheSiteNameOut(t *testing.T) {
	values := siteRequestValues(t, siteRequestURL("not a link", "v1", reportLimit))
	if values.Has("site-name") {
		t.Errorf("site-name = %q, want none", values.Get("site-name"))
	}
	if got := values.Get("title"); got != siteTitlePrefix {
		t.Errorf("title = %q, want the bare prefix", got)
	}
}

func TestSiteRequestURLDropsTheNotesFirst(t *testing.T) {
	link := "https://example.com/" + strings.Repeat("a", 300)
	full := siteRequestURL(link, "v1", reportLimit)
	if !siteRequestValues(t, full).Has("notes") {
		t.Fatalf("link = %q, want the notes with the room there is", full)
	}

	short := siteRequestURL(link, "v1", len(full)-1)
	values := siteRequestValues(t, short)
	if values.Has("notes") {
		t.Errorf("notes = %q, want them dropped first", values.Get("notes"))
	}
	if !values.Has("series-url") {
		t.Errorf("series-url is missing, want the link kept: %q", short)
	}
}

func TestSiteRequestURLStaysWithinTheLimit(t *testing.T) {
	link := "https://example.com/" + strings.Repeat("ab/", 200)
	for limit := len(siteBare); limit <= reportLimit; limit += 7 {
		if got := siteRequestURL(link, "v1 (windows/amd64)", limit); len(got) > limit {
			t.Fatalf("limit %d: link is %d characters", limit, len(got))
		}
	}
}

func TestSiteRequestURLFallsBackToTheBareForm(t *testing.T) {
	if got := siteRequestURL("https://example.com/x", "v1", len(siteBare)); got != siteBare {
		t.Errorf("link = %q, want the bare form %q", got, siteBare)
	}
	if !strings.Contains(siteBare, "template="+siteTemplate) {
		t.Errorf("bare form = %q, want it to pick the site request template", siteBare)
	}
}
