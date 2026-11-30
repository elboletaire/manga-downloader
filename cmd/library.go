// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"sync"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
	"github.com/elboletaire/manga-downloader/notice"
	"github.com/elboletaire/manga-downloader/ranges"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// libraryList prints the entries and their settings instead of downloading
var libraryList bool

// libraryStopSignals stops the run's interrupt handler, for a Ctrl+C on a
// series' progress bars (see showDownload)
var libraryStopSignals = func() {}

// libraryCmd updates every series of series.yaml (#502)
var libraryCmd = &cobra.Command{
	Use:   "library [flags] [file]",
	Short: "Downloads what's missing of every series in series.yaml",
	Long: `Downloads what's missing of every series listed in series.yaml (next to the app's gui.json), or in the file given: every chapter, into each series' own folder, skipping the files already there.

The file has a defaults block and a series list; each entry is a url plus options named after this command's long flags:

  defaults:
    output-dir: /home/me/Manga
    format: cbz
  series:
    - url: https://mangadex.org/title/…
      language: en

An entry's options win over the command line's flags, which win over defaults. A series that fails is reported and the next one goes on; the run ends with a summary, and exit code 1 when anything failed.

--list prints the entries and their settings without downloading.`,
	Example: colorizeHelp(`  manga-downloader library

Would update every series in series.yaml.

  manga-downloader library --list ~/series.yaml

Would print the entries of ~/series.yaml and the settings each would download with.`),
	Args: cobra.MaximumNArgs(1),
	Run:  runLibraryCmd,
}

var addLibraryFlagsOnce sync.Once

// addLibraryFlags gives the library command the download command's flags
// that series.yaml takes, the same flags (output-dir is persistent already)
func addLibraryFlags() {
	addLibraryFlagsOnce.Do(func() {
		for _, k := range library.Keys() {
			if f := rootCmd.Flags().Lookup(k); f != nil {
				libraryCmd.Flags().AddFlag(f)
			}
		}
	})
}

func init() {
	libraryCmd.Flags().BoolVar(&libraryList, "list", false, "print the entries and the settings each would download with, without downloading")
	rootCmd.AddCommand(libraryCmd)
}

// libraryFlag looks a library key up among the download command's flags
func libraryFlag(k string) *pflag.Flag {
	if f := rootCmd.Flags().Lookup(k); f != nil {
		return f
	}
	return rootCmd.PersistentFlags().Lookup(k)
}

// librarySource is where an entry's value of a key came from
type librarySource struct {
	value, from string
}

// libraryBase is the settings of a download given no flags, from the flags'
// defaults
func libraryBase() grabber.Settings {
	var s grabber.Settings
	for _, k := range library.Keys() {
		if f := libraryFlag(k); f != nil {
			_ = (library.Options{k: {Text: f.DefValue}}).Apply(&s)
		}
	}
	return s
}

// libraryOverrides are the flags given on the command line, by key
func libraryOverrides() library.Options {
	opts := library.Options{}
	for _, k := range library.Keys() {
		if f := libraryFlag(k); f != nil && f.Changed {
			opts[k] = library.Value{Text: f.Value.String()}
		}
	}
	return opts
}

func runLibraryCmd(_ *cobra.Command, args []string) {
	path := ""
	if len(args) == 1 {
		path = args[0]
	} else {
		p, err := library.DefaultPath()
		if err != nil {
			red("Error: %s", err)
			exit(1)
		}
		path = p
	}
	f, err := library.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		red("Error: there's no %s; write one with a defaults block and a series list (see manga-downloader library --help)", path)
		exit(1)
	}
	if err != nil {
		red("Error: %s", err)
		exit(1)
	}
	over := libraryOverrides()
	if libraryList {
		exit(listLibrary(color.Output, f, over))
		return
	}

	defer browser.Close()
	stopSignals := closeBrowserOnInterrupt()
	defer stopSignals()
	libraryStopSignals = stopSignals
	notice.SetHandler(printNotice)
	defer notice.SetHandler(nil)
	browser.SetAttentionHandler(printAttention)
	defer browser.SetAttentionHandler(nil)

	exit(runLibrary(color.Output, f, libraryBase(), over, openLibrarySeries))
}

// openLibrarySeries identifies the site of url and opens its series with s,
// holding the browser only while loading
func openLibrarySeries(url string, s *grabber.Settings) (*core.Series, error) {
	release := browser.Hold()
	defer release()
	site, errs := core.Identify(url, s)
	if site == nil {
		if len(errs) > 0 {
			return nil, fmt.Errorf("site not recognised (a site may be down): %w", errors.Join(errs...))
		}
		return nil, errors.New("site not recognised")
	}
	return core.Open(site, s)
}

// libraryResult is how one entry went, for the summary
type libraryResult struct {
	name string
	u    core.LibraryUpdate
	err  error
}

// librarySettings are the settings entry e downloads with, the command
// line's flags over the file's defaults (see library.File.Resolve)
func librarySettings(f *library.File, base grabber.Settings, over library.Options, e library.Entry) (grabber.Settings, []ranges.Range, error) {
	return f.Resolve(base, func(s *grabber.Settings) { _ = over.Apply(s) }, e)
}

// runLibrary updates each entry of f in turn and prints a summary; the exit
// code is 1 when an entry or a chapter failed
func runLibrary(out io.Writer, f *library.File, base grabber.Settings, over library.Options, open func(string, *grabber.Settings) (*core.Series, error)) int {
	if len(f.Series) == 0 {
		fmt.Fprintf(out, "%s lists no series\n", f.Path)
		return 0
	}
	// nobody may be watching (cron, Docker): a check that needs a person
	// fails its series at once, and the next one goes on
	browser.SetUnattended(true)
	defer browser.SetUnattended(false)
	results := make([]libraryResult, 0, len(f.Series))
	for i, e := range f.Series {
		name := e.URL
		if name == "" {
			name = fmt.Sprintf("the entry at line %d", e.Line)
		}
		fmt.Fprintf(out, "%s %s\n", color.CyanString("[%d/%d]", i+1, len(f.Series)), name)
		r := libraryResult{name: name}
		r.u, r.err = updateLibraryEntry(out, f, base, over, i, open, &r.name)
		if r.err != nil {
			fmt.Fprintf(out, "- %s %s\n", color.RedString("failed:"), r.err)
		} else {
			fmt.Fprintf(out, "- %s\n", libraryCounts(r.u))
		}
		results = append(results, r)
	}

	code := 0
	fmt.Fprintf(out, "\nLibrary %s: %d series\n", f.Path, len(results))
	for _, r := range results {
		switch {
		case r.err != nil:
			code = 1
			fmt.Fprintf(out, "- %s: %s %s\n", r.name, color.RedString("failed:"), r.err)
		default:
			if r.u.Failed > 0 {
				code = 1
			}
			fmt.Fprintf(out, "- %s: %s\n", r.name, libraryCounts(r.u))
		}
	}
	return code
}

// updateLibraryEntry opens and updates the at-th entry; name becomes the
// series' title once it's known
func updateLibraryEntry(out io.Writer, f *library.File, base grabber.Settings, over library.Options, at int, open func(string, *grabber.Settings) (*core.Series, error), name *string) (core.LibraryUpdate, error) {
	e := f.Series[at]
	s, skip, err := librarySettings(f, base, over, e)
	if err != nil {
		return core.LibraryUpdate{}, err
	}
	browser.SetVisible(s.BrowserVisible)
	series, err := open(e.URL, &s)
	if err != nil {
		return core.LibraryUpdate{}, err
	}
	*name = series.Title
	showLang := core.HasDuplicateChapterNumbers(series.Chapters)
	showGroup := core.HasGroupDuplicates(series.Chapters)
	release := browser.Hold()
	defer release()
	fmt.Fprintf(out, "- %s, %d chapters listed\n", series.Title, len(series.Chapters))
	chapters, u := series.PrepareLibrary()
	if len(chapters) > 0 {
		// the bars on a terminal, plain lines otherwise, as a download shows
		run := showDownload(series.Title, core.AllChaptersRange(chapters).String(), s.Bundle, showLang, showGroup, libraryStopSignals, func(ev core.Events) (string, error) {
			return series.DownloadLibrary(context.Background(), chapters, skip, &u, ev)
		})
		// a bundle already there is counted, not a failure
		if !errors.Is(run.err, core.ErrExists) {
			err = run.err
		}
	}
	if u.Locked > 0 {
		fmt.Fprintf(out, "- %d locked chapters left out\n", u.Locked)
	}
	fmt.Fprintf(out, "- folder: %s\n", u.Dir)
	return u, err
}

// libraryCounts writes an update's counts
func libraryCounts(u core.LibraryUpdate) string {
	failed := fmt.Sprintf("%d failed", u.Failed)
	if u.Failed > 0 {
		failed = color.RedString(failed)
	}
	return fmt.Sprintf("%d saved, %d already there, %s", u.Saved, u.Existing, failed)
}

// listLibrary prints each entry with the settings it would download with,
// and where each came from; 1 when an entry's settings don't work
func listLibrary(out io.Writer, f *library.File, over library.Options) int {
	if len(f.Series) == 0 {
		fmt.Fprintf(out, "%s lists no series\n", f.Path)
		return 0
	}
	code := 0
	base := libraryBase()
	for i, e := range f.Series {
		name := e.URL
		if name == "" {
			name = "(no url)"
		}
		fmt.Fprintf(out, "%d. %s (line %d)\n", i+1, name, e.Line)
		from := map[string]librarySource{
			"series-folder": {"true", "library"},
			"skip-existing": {"true", "library"},
		}
		for _, layer := range []struct {
			opts library.Options
			name string
		}{{f.Defaults, "defaults"}, {over, "command line"}, {e.Options, "entry"}} {
			for k, v := range layer.opts {
				from[k] = librarySource{v.Text, layer.name}
			}
		}
		keys := make([]string, 0, len(from))
		for k := range from {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(out, "   %s: %s (%s)\n", k, from[k].value, from[k].from)
		}
		if _, ok := from["output-dir"]; !ok {
			fmt.Fprintf(out, "   output-dir: %s (-o)\n", base.OutputDir)
		}
		if _, _, err := librarySettings(f, base, over, e); err != nil {
			code = 1
			fmt.Fprintf(out, "   %s %s\n", color.RedString("error:"), err)
		}
	}
	return code
}
