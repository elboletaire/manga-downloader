// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"strings"
	"time"

	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
	"github.com/elboletaire/manga-downloader/options"
	"github.com/elboletaire/manga-downloader/ranges"
	"github.com/fatih/color"
	"github.com/mattn/go-runewidth"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// libraryCmd updates every series of a series.yaml, one after another (#502)
var libraryCmd = &cobra.Command{
	Use:   "library [flags] [file]",
	Short: "Updates every series listed in a series.yaml, one after another",
	Long: fmt.Sprintf(`Updates every series listed in a series.yaml, one after another: each one downloads the chapters it doesn't have yet and skips the files it already has, so a run after the first one only fetches what's new.

The file is the argument, or %s by default. The settings are resolved in this order: the file's defaults, then the flags typed here, then a series' own settings, so the last one wins. A series that can't be updated is reported and skipped, and the others still update. See docs/cli.md#library for the file's format.`, libraryDefaultPath()),
	Example: colorizeHelp(`  manga-downloader library

Would update every series of the series.yaml in the config folder.

  manga-downloader library --language es ./library.yaml

Would update the series of ./library.yaml, downloading the Spanish releases of those that don't set their own language.`),
	Args: cobra.MaximumNArgs(1),
	Run:  runLibrary,
}

// libraryDefaultPath is the series.yaml of the config folder, for the help text
func libraryDefaultPath() string {
	path, err := library.DefaultPath()
	if err != nil {
		return "the config folder's series.yaml (there is no config folder here)"
	}

	return path
}

// now is the clock of the cache's Updated times, a variable so the tests can fix it
var now = time.Now

// libraryCache is the series.cache.json of a run, saved to path after each series
type libraryCache struct {
	*library.Cache
	path string
	// file is the series.yaml the run read, read again before the prune; "" skips that
	file string
	// warned is set by the run's first warning, so a cache that can't be saved warns once
	warned bool
}

// save writes the cache. A failure warns once per run, and the run goes on without the cache.
func (c *libraryCache) save() {
	err := c.Save(c.path)
	if err == nil || c.warned {
		return
	}
	c.warned = true
	if errors.Is(err, library.ErrCacheNewer) {
		yellow("series.cache.json was written by a newer version: leaving it alone")
		return
	}
	yellow("could not save %s, the run goes on without it: %v", c.path, err)
}

// dim prints a line in the faint style the library uses for notes under a series
func dim(format string, a ...any) {
	color.New(color.Faint).Fprintf(color.Output, format+"\n", a...)
}

// libraryUpdate is the signature of core.UpdateLibrary, so the tests can serve
// their own series in its place
type libraryUpdate func(context.Context, []core.LibraryEntry, core.LibraryEvents) []core.SeriesResult

// libraryRow is one entry of the file as the run reports it: an invalid entry,
// which is not downloaded (Entry), or the series' result (Res), nil when it didn't run
type libraryRow struct {
	URL   string
	Title string
	Entry *library.EntryError
	Res   *core.SeriesResult
	// listed is the chapters the listing opened, and planned is set once the
	// plan line is printed
	listed  int
	planned bool
}

// failed reports whether the row counts against the run's exit code
func (r libraryRow) failed() bool {
	return r.Entry != nil || (r.Res != nil && !r.Res.OK())
}

// name is what the summary calls the row: the title and host once known, else the URL
func (r libraryRow) name() string {
	if r.URL == "" {
		return fmt.Sprintf("series %d", r.Entry.Index)
	}
	if r.Title == "" {
		return r.URL
	}
	if host := libraryHost(r.URL); host != "" {
		return fmt.Sprintf("%s (%s)", r.Title, host)
	}

	return r.Title
}

// detail is what the row says after its name: why it failed, or what it did
func (r libraryRow) detail() string {
	if r.Entry != nil {
		return r.Entry.Reason()
	}
	res := r.Res
	if res.Err != nil {
		return library.SeriesReason(res.Err)
	}

	var parts []string
	if res.Saved == 0 && res.Failed == 0 {
		up := "up to date"
		if res.Existing > 0 {
			up += fmt.Sprintf(" (%d already there)", res.Existing)
		}
		parts = append(parts, up)
	} else {
		if res.Saved > 0 {
			parts = append(parts, fmt.Sprintf("%d saved", res.Saved))
		}
		if res.Failed > 0 {
			parts = append(parts, fmt.Sprintf("%d failed", res.Failed))
		}
		if res.Existing > 0 {
			parts = append(parts, fmt.Sprintf("%d already there", res.Existing))
		}
	}
	if res.Locked > 0 {
		parts = append(parts, fmt.Sprintf("%d locked", res.Locked))
	}
	if res.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", res.Skipped))
	}

	return strings.Join(parts, ", ")
}

// libraryHost is the host of a series URL without "www.", "" when it has none
func libraryHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}

	return strings.TrimPrefix(u.Hostname(), "www.")
}

// testErrors are the site's test errors to print for a series: the warnings of
// a site found, or the errors an unrecognised URL's join holds besides the sentinel
func testErrors(res core.SeriesResult) []error {
	if !errors.Is(res.Err, core.ErrSiteNotRecognised) {
		return res.Warnings
	}
	var out []error
	if j, ok := res.Err.(interface{ Unwrap() []error }); ok {
		for _, err := range j.Unwrap() {
			if err != core.ErrSiteNotRecognised {
				out = append(out, err)
			}
		}
	}

	return out
}

// libraryReport is the CLI's core.LibraryEvents. It prints each series at its
// turn with the invalid entries before it, and keeps a row per entry in file order.
type libraryReport struct {
	entries []core.LibraryEntry
	// at is the file position of each entry UpdateLibrary gets, by its index
	at   []int
	rows []libraryRow
	// next is the first row not printed yet
	next int
	// cache is nil when the run keeps none
	cache *libraryCache
}

// newLibraryReport takes the valid entries of resolved to update, pinned to what
// cache knows of them, and keeps a row for each entry of the file
func newLibraryReport(resolved []library.Resolved, cache *libraryCache) *libraryReport {
	r := &libraryReport{rows: make([]libraryRow, len(resolved)), cache: cache}
	for p, res := range resolved {
		r.rows[p] = libraryRow{URL: res.Entry.URL, Entry: res.Err}
		if res.Err != nil {
			continue
		}
		entry := core.LibraryEntry{URL: res.Entry.URL, Settings: res.Settings, Chapters: res.Chapters}
		if cache != nil {
			if c, ok := cache.Get(entry.URL, res.Settings.Language); ok {
				entry.Title, entry.Folder = c.Title, c.Folder
				entry.Source, entry.SourceScanlator = c.Source, c.SourceScanlator
				r.rows[p].Title = c.Title
			}
		}
		r.entries = append(r.entries, entry)
		r.at = append(r.at, p)
	}

	return r
}

// remember stores the outcome of entry i in the cache and saves it, so an
// interrupted run keeps what it did. A series that never opened keeps what the
// cache knows of it: a site being down erases nothing.
func (r *libraryReport) remember(i int, res core.SeriesResult) {
	if r.cache == nil {
		return
	}
	r.cache.Record(r.entries[i].URL, r.entries[i].Settings.Language, res, now())
	r.cache.save()
}

// flush prints the invalid entries before the row upTo, which are not downloaded,
// each under its own header so the numbering of the series doesn't skip
func (r *libraryReport) flush(upTo int) {
	for ; r.next < upTo; r.next++ {
		if e := r.rows[r.next].Entry; e != nil {
			fmt.Fprintf(color.Output, "[%d/%d] %s\n", r.next+1, len(r.rows), r.rows[r.next].name())
			red("%s", e.Error())
		}
	}
}

func (r *libraryReport) SeriesStart(i, _ int, e core.LibraryEntry) {
	p := r.at[i]
	r.flush(p)
	r.next = p + 1
	fmt.Fprintf(color.Output, "[%d/%d] %s\n", p+1, len(r.rows), e.URL)
}

func (r *libraryReport) SeriesOpened(i int, s *core.Series, p core.SeriesPlan) core.Events {
	r.rows[r.at[i]].Title = s.Title
	r.rows[r.at[i]].listed = len(p.Open)
	color.New(color.Bold).Fprintln(color.Output, s.Title)
	pinned := r.entries[i]
	if pinned.Title != "" && s.Title != pinned.Title {
		dim("ignoring the cached title %q: not a safe name", pinned.Title)
	}
	if pinned.Folder != "" && s.Folder() != "" && s.Folder() != pinned.Folder {
		dim("ignoring the cached folder %q: not a safe folder name", pinned.Folder)
	}
	if s.SiteTitle != "" && s.SiteTitle != s.Title {
		dim("keeping the name %q (the site now calls it %q)", s.Title, s.SiteTitle)
	}
	if len(p.Locked) > 0 {
		yellow("%s", core.LockedMessage(p.Locked))
	}
	if len(p.Unnumbered) > 0 {
		yellow("%s", core.UnnumberedMessage(len(p.Unnumbered)))
	}

	return plainEvents{showLang: core.HasDuplicateChapterNumbers(p.Open), showGroup: core.HasGroupDuplicates(p.Open)}
}

// SeriesProgress prints how many chapters the series downloads once that's
// known, then a mark after each change
func (r *libraryReport) SeriesProgress(i, done, total int) {
	row := &r.rows[r.at[i]]
	if !row.planned {
		row.planned = true
		// the range says why fewer chapters are listed than the series has
		line := fmt.Sprintf("%d of %d chapters to download", total, row.listed)
		if len(r.entries[i].Chapters) > 0 {
			line += fmt.Sprintf(" (chapters %s)", ranges.Format(r.entries[i].Chapters))
		}
		fmt.Fprintln(color.Output, line)
		return
	}
	dim("%d/%d chapters done", done, total)
}

func (r *libraryReport) SeriesDone(i int, res core.SeriesResult) {
	row := &r.rows[r.at[i]]
	row.Res = &res
	if res.Title != "" {
		row.Title = res.Title
	}
	r.remember(i, res)
	if errs := testErrors(res); len(errs) > 0 {
		red("Errors testing site (a site may be down):")
		for _, err := range errs {
			red("%s", err.Error())
		}
	}
	if res.Err != nil {
		red("- %s", library.SeriesReason(res.Err))
	}
}

// updateResolved updates the valid entries of resolved through update and returns
// a row per entry of the file. Then the cache drops the keys the file no longer lists,
// when the file can be read again.
func updateResolved(ctx context.Context, resolved []library.Resolved, cache *libraryCache, update libraryUpdate) []libraryRow {
	report := newLibraryReport(resolved, cache)
	update(ctx, report.entries, report)
	report.flush(len(resolved))
	if cache != nil {
		urls, ok := keptURLs(resolved, cache)
		// without the re-read the series added mid-run aren't known, so nothing is pruned
		if ok {
			cache.Prune(urls)
		}
		cache.save()
	}

	return report.rows
}

// keptURLs are the URLs the cache keeps: those the file listed at the start of the
// run and those it lists now, since a series added during the run (the app's, say)
// keeps its entry. ok is false when the file can't be read again.
func keptURLs(resolved []library.Resolved, cache *libraryCache) (urls []string, ok bool) {
	urls = fileURLs(resolved)
	if cache.file == "" {
		return urls, true
	}
	f, err := library.Load(cache.file)
	if err != nil {
		return nil, false
	}
	for _, e := range f.Series {
		urls = append(urls, e.URL)
	}

	return urls, true
}

// fileURLs are the URLs the file lists. A URL keeps the names of all its
// languages, so a run with another language leaves them alone.
func fileURLs(resolved []library.Resolved) []string {
	urls := make([]string, 0, len(resolved))
	for _, res := range resolved {
		urls = append(urls, res.Entry.URL)
	}

	return urls
}

// libraryExitCode is 1 when any row failed, which covers an invalid entry, a
// series that failed and a chapter that did; nothing new and locked are fine
func libraryExitCode(rows []libraryRow) int {
	for _, r := range rows {
		if r.failed() {
			return 1
		}
	}

	return 0
}

// printLibrarySummary prints the run's outcome, one line per entry in file order.
// A row that never ran is left out: nothing reaches that today, as Ctrl+C exits
// before the summary, but a loop given a cancellable context would.
func printLibrarySummary(w io.Writer, rows []libraryRow) {
	var shown []libraryRow
	failed := 0
	for _, r := range rows {
		if r.Entry == nil && r.Res == nil {
			continue
		}
		shown = append(shown, r)
		if r.failed() {
			failed++
		}
	}
	fmt.Fprintf(w, "\nLibrary: %d series, %d failed\n", len(shown), failed)

	width := 0
	for _, r := range shown {
		width = max(width, runewidth.StringWidth(r.name()))
	}
	for _, r := range shown {
		status := color.GreenString(runewidth.FillRight("ok", 6))
		if r.failed() {
			status = color.RedString(runewidth.FillRight("failed", 6))
		}
		name := r.name() + strings.Repeat(" ", width-runewidth.StringWidth(r.name()))
		fmt.Fprintf(w, "  %s  %s   %s\n", status, name, r.detail())
	}
}

// missingLibraryMessage is what a run says when the library file doesn't exist
func missingLibraryMessage(path string) string {
	return fmt.Sprintf(`No library file at %s: create one with a "series:" list (see docs/cli.md#library)`, path)
}

// resolveLibrary resolves the entries of f, then refuses an entry whose URL isn't
// an http(s) URL as one with a problem, so the run reports it and skips it. The
// app marks such a row invalid itself, through the same library.URLProblem.
func resolveLibrary(f *library.File, typed []library.Setting) ([]library.Resolved, error) {
	resolved, err := f.Resolve(typed)
	if err != nil {
		return nil, err
	}
	for i, res := range resolved {
		e := res.Entry
		if err := library.URLProblem(e.URL); err != nil && res.Err == nil {
			resolved[i].Err = &library.EntryError{File: f.Path, Line: e.Line, Index: e.Index, URL: e.URL, Err: err}
		}
	}

	return resolved, nil
}

// libraryFile is the series.yaml a library command reads: the argument, or the config folder's
func libraryFile(args []string) string {
	if len(args) == 1 {
		return args[0]
	}
	p, err := library.DefaultPath()
	cerr(err, "")

	return p
}

// runLibrary loads the library file, updates its series and prints the outcome
func runLibrary(cmd *cobra.Command, args []string) {
	path := libraryFile(args)

	f, err := library.Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		red("%s", missingLibraryMessage(path))
		exit(1)
	}
	cerr(err, "")

	// a bad default or a refused typed flag fails the run before anything is fetched
	resolved, err := resolveLibrary(f, library.FromFlags(cmd.Flags()))
	cerr(err, "")
	if len(resolved) == 0 {
		yellow("%s lists no series, so there is nothing to update", path)
		exit(0)
	}

	// browser-visible is refused per series, so every valid series has the run's value
	visible := false
	for _, r := range resolved {
		if r.Err == nil {
			visible = r.Settings.BrowserVisible
			break
		}
	}
	cachePath := library.CachePath(path)
	cache := &libraryCache{Cache: library.LoadCache(cachePath), path: cachePath, file: path}
	exit(libraryExitCode(runLibraryEntries(resolved, visible, cache)))
}

// runLibraryEntries updates the valid entries of resolved and prints the
// summary. The browser and the handlers are torn down by defer, so a panic in
// a series still closes them, and exit (which doesn't run defers) comes after.
func runLibraryEntries(resolved []library.Resolved, visible bool, cache *libraryCache) []libraryRow {
	// Ctrl+C ends the run at once through the same handler as a download, so
	// the loop never gets to the next series and no summary is printed
	_, done := startRun(visible)
	defer done()
	browser.SetUnattended(true)
	// held for the whole run, so a check passed for one series serves the next ones of its site
	release := browser.Hold()
	defer release()

	rows := updateResolved(context.Background(), resolved, cache, core.UpdateLibrary)
	release()

	printLibrarySummary(color.Output, rows)
	return rows
}

func init() {
	// the download flags, except those a library refuses (library.Keys is the
	// list). -o is the root's, inherited, so it isn't declared again.
	keys := map[string]bool{}
	for _, k := range library.Keys() {
		keys[k.Name] = true
	}
	options.Flags(&grabber.Settings{}).VisitAll(func(f *pflag.Flag) {
		if keys[f.Name] && f.Name != "output-dir" {
			libraryCmd.Flags().AddFlag(f)
		}
	})
	rootCmd.AddCommand(libraryCmd)
}
