// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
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
		Log:     []LogLine{{LogInfo, "started"}, {LogWarn, "slow"}, {LogError, "failed"}},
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
	log := []LogLine{{LogInfo, "one"}, {LogError, "two"}, {LogInfo, "three"}}
	got := reportOutput(t, reportURL(report{Version: "v1", Log: log}, reportLimit))

	if want := []string{"one", "ERROR: two", "three"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("output = %q, want %q", got, want)
	}
}

// numberedLog is n info lines, each named by its position
func numberedLog(n int) []LogLine {
	log := make([]LogLine, n)
	for i := range log {
		log[i] = LogLine{LogInfo, fmt.Sprintf("line %04d", i)}
	}

	return log
}

func TestReportURLLongLogStaysWithinTheLimit(t *testing.T) {
	for _, limit := range []int{reportLimit, reportLimitWindows} {
		log := numberedLog(3000)
		log[10] = LogLine{LogError, "the failure"}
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
	log := []LogLine{{LogError, "boom"}}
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
		log = append(log, LogLine{LogInfo, strings.Repeat("漫画😀", 20)})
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
	log := []LogLine{{LogError, strings.Repeat("x", 300)}}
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
	got := reportLines([]LogLine{{LogWarn, "/Users/ana/x"}}, "/Users/ana")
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
	log := []LogLine{{LogWarn, "older warning"}, {LogInfo, "older info"}, {LogError, strings.Repeat("漫", 300)}}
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
		log[i] = LogLine{LogWarn, strings.Repeat("/:&=", 60) + fmt.Sprint(i)}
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
		Log:     []LogLine{{LogError, "chapter list failed"}},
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
	log := []LogLine{{LogError, "bad \xff\xfe bytes"}}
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

func TestReportTitle(t *testing.T) {
	tests := []struct {
		name, link string
		log        []LogLine
		want       string
	}{
		{
			"host and error",
			"https://one.mgkomik.to/komik/pick-me-up/",
			[]LogLine{{LogInfo, "Loaded Endless Gacha: 234 chapters"}, {LogInfo, "Downloading 1 chapter of Endless Gacha"}, {LogError, "error downloading Chapter 1: no pages found"}},
			"[Bug]: one.mgkomik.to: no pages found",
		},
		{"www is dropped", "https://www.example.com/x", []LogLine{{LogError, "boom"}}, "[Bug]: example.com: boom"},
		{"port is kept", "http://127.0.0.1:8080/x", []LogLine{{LogError, "boom"}}, "[Bug]: 127.0.0.1:8080: boom"},
		{"no error, link", "https://example.com/x", []LogLine{{LogWarn, "slow"}}, "[Bug]: "},
		{"no log", "", nil, "[Bug]: "},
		{"error, no link", "", []LogLine{{LogError, "error packing X: disk full"}}, "[Bug]: disk full"},
		{"newest error wins", "https://example.com/x", []LogLine{{LogError, "first"}, {LogInfo, "x"}, {LogError, "second"}}, "[Bug]: example.com: second"},
		{"lead without a colon kept", "https://example.com/x", []LogLine{{LogError, "error fetching"}}, "[Bug]: example.com: error fetching"},
		{"multi-line error on one line", "https://example.com/x", []LogLine{{LogError, "first\n  second"}}, "[Bug]: example.com: first second"},
		{"unparseable link", "://bad", []LogLine{{LogError, "boom"}}, "[Bug]: boom"},
		{"userinfo left out", "https://user:secret@example.com/x?token=1", []LogLine{{LogError, "boom"}}, "[Bug]: example.com: boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reportTitle(reportLink(tt.link), tt.log, ""); got != tt.want {
				t.Errorf("reportTitle() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReportTitleHidesTheHomeFolder(t *testing.T) {
	got := reportTitle("", []LogLine{{LogError, "error saving /Users/ana/Manga/x.cbz: denied"}}, "/Users/ana")
	if want := "[Bug]: denied"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
}

func TestReportTitleCutsOnARuneBoundary(t *testing.T) {
	got := reportTitle("https://example.com", []LogLine{{LogError, strings.Repeat("漫", 200)}}, "")

	if n := utf8.RuneCountInString(got); n != reportTitleRunes {
		t.Errorf("title has %d runes, want %d", n, reportTitleRunes)
	}
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
		t.Errorf("title = %q, want valid UTF-8 ending in an ellipsis", got)
	}
}

func TestReportURLCarriesTheTitle(t *testing.T) {
	link := reportURL(report{
		Link:    "https://one.mgkomik.to/komik/pick-me-up/",
		Version: "v30.2.0 (android/arm64)",
		Log: []LogLine{
			{LogInfo, "Loaded Endless Gacha: 234 chapters"},
			{LogInfo, "Downloading 1 chapter of Endless Gacha"},
			{LogError, "error downloading Chapter 1: no pages found"},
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
	values := reportValues(t, reportURL(report{Link: "https://example.com/x", Version: "v1", Log: []LogLine{{LogWarn, "slow"}}}, reportLimit))

	if got := values.Get("title"); got != "[Bug]: " {
		t.Errorf("title = %q, want the prefix alone", got)
	}
}

func TestReportURLKeepsTheTitleWithALongLog(t *testing.T) {
	for _, limit := range []int{reportLimit, reportLimitWindows} {
		log := numberedLog(3000)
		log[10] = LogLine{LogError, "error downloading Chapter 1: " + strings.Repeat("漫", 200)}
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

func TestReportURLTitleWithUnicodeStaysWithinTheLimit(t *testing.T) {
	log := []LogLine{{LogError, "error downloading Chapter 1: " + strings.Repeat("漫😀", 150)}}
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
