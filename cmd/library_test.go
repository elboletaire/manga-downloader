// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
	"github.com/elboletaire/manga-downloader/options"
	"github.com/elboletaire/manga-downloader/ranges"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// plainLibraryOutput turns colours off and captures what the run prints
func plainLibraryOutput(t *testing.T) *bytes.Buffer {
	t.Helper()
	savedNoColor, savedOutput := color.NoColor, color.Output
	t.Cleanup(func() { color.NoColor, color.Output = savedNoColor, savedOutput })
	color.NoColor = true
	var buf bytes.Buffer
	color.Output = &buf
	return &buf
}

func TestLibraryRejectsBundleFlag(t *testing.T) {
	if libraryCmd.Flags().Lookup("bundle") != nil {
		t.Error("library declares --bundle, which a library refuses")
	}
	if libraryCmd.Flags().Lookup("language") == nil {
		t.Error("library doesn't declare --language, which it takes")
	}
	if libraryCmd.Flags().Lookup("browser-visible") == nil {
		t.Error("library doesn't declare --browser-visible, which the run takes from the command line")
	}
	if libraryCmd.Flags().Lookup("output-dir") != nil {
		t.Error("library declares --output-dir itself, but it inherits the root's -o")
	}
}

func TestLibraryRejectsRangeArgument(t *testing.T) {
	if err := libraryCmd.Args(libraryCmd, []string{"series.yaml", "1-10"}); err == nil {
		t.Error("a range argument was accepted, want an error")
	}
	if err := libraryCmd.Args(libraryCmd, []string{"series.yaml"}); err != nil {
		t.Errorf("one file argument: %v", err)
	}
	if err := libraryCmd.Args(libraryCmd, nil); err != nil {
		t.Errorf("no argument: %v", err)
	}
}

func TestRootCommandFlagsUnchanged(t *testing.T) {
	var names []string
	rootCmd.Flags().VisitAll(func(f *pflag.Flag) { names = append(names, f.Name) })
	want := []string{"browser-visible", "bundle", "compress", "concurrency", "concurrency-pages",
		"convert-images", "filename-template", "format", "jpeg-quality", "language",
		"reading-direction", "retry", "scanlator", "series-folder", "skip-existing", "skip-pages",
		"version", "volumes"}
	if !slices.Equal(names, want) {
		t.Errorf("root flags = %v, want %v", names, want)
	}
	if rootCmd.PersistentFlags().Lookup("output-dir") == nil {
		t.Error("root lost the persistent -o/--output-dir")
	}
	if got := rootCmd.Use; got != "manga-downloader [flags] [url] [ranges]" {
		t.Errorf("root Use = %q", got)
	}
	if !slices.ContainsFunc(rootCmd.Commands(), func(c *cobra.Command) bool { return c.Name() == "library" }) {
		t.Error("the library command isn't registered on the root")
	}
}

func TestLibraryMissingFileMessage(t *testing.T) {
	_, err := library.Load(t.TempDir() + "/series.yaml")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: err = %v, want fs.ErrNotExist", err)
	}
	want := `No library file at /x/series.yaml: create one with a "series:" list (see docs/cli.md#library)`
	if got := missingLibraryMessage("/x/series.yaml"); got != want {
		t.Errorf("message = %q\nwant      %q", got, want)
	}
}

func TestLibrarySummary(t *testing.T) {
	rows := []libraryRow{
		{URL: "https://mangadex.org/title/a1c7c817-4e59-43b7-9365-09675a149a6f/one-piece", Title: "One Piece", Res: &core.SeriesResult{Saved: 2, Existing: 1187}},
		{URL: "https://mangadex.org/title/a25e46ec-30f7-4db6-89df-cacbc1d9a900", Title: "Horimiya", Res: &core.SeriesResult{Existing: 10}},
		{URL: "https://mangadex.org/title/3f9b2c7e-5a41-4d86-9c0e-7b1d2a6e48f5", Title: "Lantern Street", Res: &core.SeriesResult{Saved: 1, Failed: 2}},
		{URL: "https://mangadex.org/title/0b1d6a0e-2c8e-4f7a-9d3b-5e6f7a8b9c0d", Title: "Blue Lock", Res: &core.SeriesResult{Existing: 4, Locked: 3}},
		{URL: "https://mangadex.org/title/oops", Entry: &library.EntryError{Index: 5, URL: "https://mangadex.org/title/oops", Err: errors.New(`"bundle" can't be used in a library`)}},
		{URL: "https://example.com/x", Res: &core.SeriesResult{Err: core.ErrSiteNotRecognised}},
		{URL: "https://example.org/y", Res: &core.SeriesResult{Err: fmt.Errorf("example.org: %w", browser.ErrNeedsPerson)}},
		{URL: "https://example.net/z", Res: &core.SeriesResult{Err: fmt.Errorf("%w: %w: the challenge may not have been solved in time", browser.ErrNeedsPerson, errors.New("challenge widget"))}},
	}
	buf := plainLibraryOutput(t)

	printLibrarySummary(buf, rows)

	want := `
Library: 8 series, 5 failed
  ok      One Piece (mangadex.org)          2 saved, 1187 already there
  ok      Horimiya (mangadex.org)           up to date (10 already there)
  failed  Lantern Street (mangadex.org)     1 saved, 2 failed
  ok      Blue Lock (mangadex.org)          up to date (4 already there), 3 locked
  failed  https://mangadex.org/title/oops   "bundle" can't be used in a library
  failed  https://example.com/x             site not recognised
  failed  https://example.org/y             example.org: needs a person to pass a check in the browser, and this run is unattended
  failed  https://example.net/z             needs a person to pass a check in the browser, and this run is unattended: challenge widget: the challenge may not have been solved in time
`
	if got := buf.String(); got != want {
		t.Errorf("summary =\n%s\nwant\n%s", got, want)
	}
}

func TestLibraryExitCode(t *testing.T) {
	bad := &library.EntryError{Index: 2, URL: "https://example.com/bad", Err: errors.New("unknown setting")}
	tests := []struct {
		name string
		rows []libraryRow
		want int
	}{
		{"nothing to do", nil, 0},
		{"every series ok", []libraryRow{{Res: &core.SeriesResult{Saved: 2}}}, 0},
		{"up to date and locked", []libraryRow{{Res: &core.SeriesResult{Existing: 3, Locked: 2}}}, 0},
		{"a chapter failed", []libraryRow{{Res: &core.SeriesResult{Saved: 1, Failed: 1}}}, 1},
		{"a series failed", []libraryRow{{Res: &core.SeriesResult{Err: errors.New("no chapters")}}}, 1},
		{"an invalid entry", []libraryRow{{Entry: bad}}, 1},
		{"one failure among ok series", []libraryRow{{Res: &core.SeriesResult{Saved: 1}}, {Res: &core.SeriesResult{Err: core.ErrSiteNotRecognised}}}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := libraryExitCode(tt.rows); got != tt.want {
				t.Errorf("exit code = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestLibrarySkipsABadEntryAndRunsTheRest(t *testing.T) {
	buf := plainLibraryOutput(t)
	f, err := library.Parse([]byte(`series:
  - https://example.com/a
  - url: https://example.com/bad
    bundel: true
  - https://example.com/b
`), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := f.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	update := func(ctx context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		for i, e := range entries {
			got = append(got, e.URL)
			ev.SeriesStart(i, len(entries), e)
			ev.SeriesOpened(i, &core.Series{Title: "Title"}, core.SeriesPlan{})
			ev.SeriesDone(i, core.SeriesResult{URL: e.URL, Title: "Title", Saved: 1})
		}
		return nil
	}
	rows := updateResolved(context.Background(), resolved, nil, update)

	if want := []string{"https://example.com/a", "https://example.com/b"}; !slices.Equal(got, want) {
		t.Errorf("series updated = %v, want %v", got, want)
	}
	if len(rows) != 3 || rows[1].Entry == nil || rows[0].Res == nil || rows[2].Res == nil {
		t.Fatalf("rows = %+v, want the good series around the bad entry", rows)
	}
	if !rows[1].failed() || rows[0].failed() {
		t.Errorf("failed flags wrong: %+v", rows)
	}
	out := buf.String()
	bad := strings.Index(out, "bundel")
	second := strings.Index(out, "[3/3] https://example.com/b")
	if bad < 0 || second < 0 || bad > second {
		t.Errorf("bad entry not reported before its turn:\n%s", out)
	}
	if !strings.Contains(out, "[1/3] https://example.com/a") {
		t.Errorf("first series header missing:\n%s", out)
	}
	if !strings.Contains(out, "[2/3] https://example.com/bad") {
		t.Errorf("bad entry has no header of its own:\n%s", out)
	}
}

func TestLibraryRefusesANonURLEntryAndCachesNothingOfIt(t *testing.T) {
	buf := plainLibraryOutput(t)
	f, err := library.Parse([]byte("series:\n  - https://example.com/a\n  - url: notaurl\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveLibrary(f, nil)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	update := func(ctx context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		for i, e := range entries {
			got = append(got, e.URL)
			ev.SeriesStart(i, len(entries), e)
			ev.SeriesOpened(i, &core.Series{Title: "Title"}, core.SeriesPlan{})
			ev.SeriesDone(i, core.SeriesResult{URL: e.URL, Title: "Title", Saved: 1})
		}
		return nil
	}
	path := filepath.Join(t.TempDir(), "series.cache.json")
	cache := &libraryCache{Cache: library.LoadCache(path), path: path}
	rows := updateResolved(context.Background(), resolved, cache, update)
	printLibrarySummary(color.Output, rows)

	if want := []string{"https://example.com/a"}; !slices.Equal(got, want) {
		t.Errorf("series updated = %v, want %v", got, want)
	}
	if code := libraryExitCode(rows); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	out := buf.String()
	if !strings.Contains(out, "series.yaml:3: series 2 (notaurl): not a URL") {
		t.Errorf("bad entry not reported with its line and reason:\n%s", out)
	}
	if !strings.Contains(out, "Library: 2 series, 1 failed") {
		t.Errorf("summary does not count the bad entry:\n%s", out)
	}
	if _, ok := cache.Get("notaurl", ""); ok {
		t.Error("the cache holds the bad entry")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "notaurl") {
		t.Errorf("cache file names the bad entry:\n%s", data)
	}
}

// oneSeriesReport parses a library file with one valid entry and returns its report
func oneSeriesReport(t *testing.T, url string) *libraryReport {
	t.Helper()
	f, err := library.Parse([]byte("series:\n  - "+url+"\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := f.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	return newLibraryReport(resolved, nil)
}

func TestLibrarySeriesDoneReportsErrorsAndWarnings(t *testing.T) {
	buf := plainLibraryOutput(t)
	rep := oneSeriesReport(t, "https://example.com/a")
	rep.SeriesStart(0, 1, rep.entries[0])
	rep.SeriesDone(0, core.SeriesResult{URL: "https://example.com/a", Warnings: []error{errors.New("test warn")}, Err: fmt.Errorf("example.com: %w", browser.ErrNeedsPerson)})

	out := buf.String()
	for _, want := range []string{
		"Errors testing site (a site may be down):",
		"test warn",
		"- example.com: needs a person to pass a check in the browser, and this run is unattended",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}

	buf.Reset()
	rep = oneSeriesReport(t, "https://example.com/x")
	rep.SeriesStart(0, 1, rep.entries[0])
	rep.SeriesDone(0, core.SeriesResult{URL: "https://example.com/x", Err: errors.Join(core.ErrSiteNotRecognised, errors.New("refused GET"))})
	out = buf.String()
	if !strings.Contains(out, "refused GET") || !strings.Contains(out, "- site not recognised") {
		t.Errorf("unrecognised site output wrong:\n%s", out)
	}
}

// the plan line comes once the chapters to download are known, then a mark
// each time the progress moves
func TestLibraryProgressPrintsThePlanAndMarks(t *testing.T) {
	buf := plainLibraryOutput(t)
	rep := oneSeriesReport(t, "https://example.com/a")
	rep.SeriesStart(0, 1, rep.entries[0])
	open := grabber.Filterables{&grabber.Chapter{Number: 1}, &grabber.Chapter{Number: 2}, &grabber.Chapter{Number: 3}}
	rep.SeriesOpened(0, &core.Series{Title: "Title"}, core.SeriesPlan{Open: open})
	rep.SeriesProgress(0, 0, 2)
	rep.SeriesProgress(0, 1, 2)
	rep.SeriesProgress(0, 1, 1)

	want := "[1/1] https://example.com/a\nTitle\n2 of 3 chapters to download\n1/2 chapters done\n1/1 chapters done\n"
	if out := buf.String(); out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}

// releases a chapter range leaves out are said after the locked chapters
func TestLibraryOpenedPrintsUnnumberedReleases(t *testing.T) {
	buf := plainLibraryOutput(t)
	rep := oneSeriesReport(t, "https://example.com/a")
	rep.SeriesStart(0, 1, rep.entries[0])
	unnumbered := grabber.Filterables{&grabber.Chapter{Number: 4}}
	rep.SeriesOpened(0, &core.Series{Title: "Title"}, core.SeriesPlan{Unnumbered: unnumbered})

	if out := buf.String(); !strings.Contains(out, "1 release without a chapter number left out\n") {
		t.Errorf("output = %q, want the unnumbered line", out)
	}
}

func TestLibraryFromFlagsCountsOnlyTypedOutputDir(t *testing.T) {
	outputDir := func(args ...string) (string, bool) {
		var s grabber.Settings
		fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
		options.AddOutputDir(fs, &s)
		if err := fs.Parse(args); err != nil {
			t.Fatal(err)
		}
		for _, st := range library.FromFlags(fs) {
			if st.Key == "output-dir" {
				return st.Value, true
			}
		}
		return "", false
	}
	if v, ok := outputDir("-o", "/downloads"); !ok || v != "/downloads" {
		t.Errorf("typed -o: got %q, %t; want /downloads, true", v, ok)
	}
	if v, ok := outputDir(); ok {
		t.Errorf("untyped -o counted as typed (%q)", v)
	}
}

// exitStop is what the swapped osExit panics with, to stop runLibrary where exit would
type exitStop struct{ code int }

// runLibraryExit runs the library command on args and returns the exit code it asked for
func runLibraryExit(t *testing.T, args ...string) (code int) {
	t.Helper()
	savedExit, savedClose := osExit, closeBrowser
	t.Cleanup(func() { osExit, closeBrowser = savedExit, savedClose })
	osExit = func(c int) { panic(exitStop{c}) }
	closeBrowser = func() {}
	defer func() {
		r := recover()
		if stop, ok := r.(exitStop); ok {
			code = stop.code
			return
		}
		if r != nil {
			panic(r)
		}
		t.Errorf("runLibrary returned without exiting")
		code = -1
	}()
	runLibrary(libraryCmd, args)
	return -1
}

func writeLibraryFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "series.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLibraryEarlyExits(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		buf := plainLibraryOutput(t)
		path := filepath.Join(t.TempDir(), "series.yaml")
		if code := runLibraryExit(t, path); code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		if !strings.Contains(buf.String(), missingLibraryMessage(path)) {
			t.Errorf("output = %q", buf.String())
		}
	})
	t.Run("empty file", func(t *testing.T) {
		buf := plainLibraryOutput(t)
		path := writeLibraryFile(t, "defaults:\n  format: cbz\n")
		if code := runLibraryExit(t, path); code != 0 {
			t.Errorf("exit = %d, want 0", code)
		}
		if !strings.Contains(buf.String(), "lists no series, so there is nothing to update") {
			t.Errorf("output = %q", buf.String())
		}
	})
	t.Run("file-level error", func(t *testing.T) {
		buf := plainLibraryOutput(t)
		path := writeLibraryFile(t, "defaults:\n  bundle: true\nseries:\n  - https://example.com/a\n")
		if code := runLibraryExit(t, path); code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		if !strings.Contains(buf.String(), `"bundle" can't be used in a library`) {
			t.Errorf("output = %q", buf.String())
		}
	})
}

// a run hands each series its chapter range, and the progress line names it
func TestLibraryRunPassesTheEntryChapters(t *testing.T) {
	buf := plainLibraryOutput(t)
	f, err := library.Parse([]byte("series:\n  - url: https://example.com/a\n    chapters: \"1000-\"\n"), "series.yaml")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveLibrary(f, nil)
	if err != nil {
		t.Fatal(err)
	}

	var got []ranges.Range
	update := func(ctx context.Context, entries []core.LibraryEntry, ev core.LibraryEvents) []core.SeriesResult {
		for i, e := range entries {
			got = e.Chapters
			ev.SeriesStart(i, len(entries), e)
			ev.SeriesOpened(i, &core.Series{Title: "Title"}, core.SeriesPlan{Open: grabber.Filterables{&grabber.Chapter{Number: 1000}, &grabber.Chapter{Number: 1001}}})
			ev.SeriesProgress(i, 0, 2)
			ev.SeriesDone(i, core.SeriesResult{URL: e.URL, Title: "Title", Saved: 2})
		}
		return nil
	}
	updateResolved(context.Background(), resolved, nil, update)

	if want := []ranges.Range{{Begin: 1000, End: math.Inf(1)}}; !slices.Equal(got, want) {
		t.Errorf("entry chapters = %v, want %v", got, want)
	}
	if out := buf.String(); !strings.Contains(out, "2 of 2 chapters to download (chapters 1000-)\n") {
		t.Errorf("plan line doesn't name the range:\n%s", out)
	}
}
