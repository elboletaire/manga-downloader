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
		return seriesReason(res.Err)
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

// seriesReason is why a series failed, in the words the summary uses. An error
// that needs a person keeps its own text, which names the host and, from a
// timeout, the cause: a timeout only probably means a person is needed.
func seriesReason(err error) string {
	if errors.Is(err, core.ErrSiteNotRecognised) {
		return "site not recognised"
	}

	return err.Error()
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
		entry := core.LibraryEntry{URL: res.Entry.URL, Settings: res.Settings}
		if cache != nil {
			if c, ok := cache.Get(entry.URL, res.Settings.Language); ok {
				entry.Title, entry.Folder = c.Title, c.Folder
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
	url, language := r.entries[i].URL, r.entries[i].Settings.Language
	e, _ := r.cache.Get(url, language)
	if res.SiteTitle != "" {
		// the title in use is the pin itself unless the pin was unusable, which repairs it
		e.SiteTitle = res.SiteTitle
		e.Title = res.Title
		if res.Folder != "" {
			e.Folder = res.Folder
		}
		e.Chapters = res.Chapters
	}
	e.Updated = now().UTC().Truncate(time.Second)
	e.Result = library.CacheOK
	if !res.OK() {
		e.Result = library.CacheFailed
	}
	e.Saved, e.Failed = res.Saved, res.Failed
	e.Error = cacheError(res)
	r.cache.Set(url, language, e)
	r.cache.save()
}

// cacheError is the one-line failure a cache entry keeps: the series' error, or
// the count of its failed chapters, "" when it had none
func cacheError(res core.SeriesResult) string {
	if res.Err != nil {
		return strings.ReplaceAll(seriesReason(res.Err), "\n", "; ")
	}
	if res.Failed > 0 {
		return fmt.Sprintf("%d failed", res.Failed)
	}

	return ""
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

func (r *libraryReport) SeriesOpened(i int, s *core.Series, open, locked grabber.Filterables) core.Events {
	r.rows[r.at[i]].Title = s.Title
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
	if len(locked) > 0 {
		yellow("%s", core.LockedMessage(locked))
	}

	return plainEvents{showLang: core.HasDuplicateChapterNumbers(open), showGroup: core.HasGroupDuplicates(open)}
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
		red("- %s", seriesReason(res.Err))
	}
}

// updateResolved updates the valid entries of resolved through update and returns
// a row per entry of the file. Then the cache drops the keys the file no longer lists.
func updateResolved(ctx context.Context, resolved []library.Resolved, cache *libraryCache, update libraryUpdate) []libraryRow {
	report := newLibraryReport(resolved, cache)
	update(ctx, report.entries, report)
	report.flush(len(resolved))
	if cache != nil {
		cache.Prune(fileKeys(resolved, cache.Cache))
		cache.save()
	}

	return report.rows
}

// fileKeys are the cache keys of the file's entries. An invalid entry has no
// resolved language, so it keeps every key its URL has.
func fileKeys(resolved []library.Resolved, cache *library.Cache) []library.CacheKey {
	var keys []library.CacheKey
	for _, res := range resolved {
		if res.Err != nil {
			keys = append(keys, cache.Keys(res.Entry.URL)...)
			continue
		}
		keys = append(keys, library.CacheKey{URL: res.Entry.URL, Language: res.Settings.Language})
	}

	return keys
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

// runLibrary loads the library file, updates its series and prints the outcome
func runLibrary(cmd *cobra.Command, args []string) {
	path := ""
	if len(args) == 1 {
		path = args[0]
	} else {
		p, err := library.DefaultPath()
		cerr(err, "")
		path = p
	}

	f, err := library.Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		red("%s", missingLibraryMessage(path))
		exit(1)
	}
	cerr(err, "")

	// a bad default or a refused typed flag fails the run before anything is fetched
	resolved, err := f.Resolve(library.FromFlags(cmd.Flags()))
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
	cache := &libraryCache{Cache: library.LoadCache(cachePath), path: cachePath}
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
