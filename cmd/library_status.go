// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
	"github.com/elboletaire/manga-downloader/options"
	"github.com/elboletaire/manga-downloader/ranges"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

// libraryStatusCmd prints what the library's cache holds of each series, without a request (#502)
var libraryStatusCmd = &cobra.Command{
	Use:   "status [file]",
	Short: "Prints each series of a series.yaml with what the library holds, without updating",
	Long: fmt.Sprintf(`Prints each series of a series.yaml with what the library holds, from its series.cache.json: the files it has, its latest chapter, when it was last updated and how that went. Nothing is fetched or downloaded.

The file is the argument, or %s by default. To name a file called status, give it a path, such as ./status, since the word itself is this subcommand.`, libraryDefaultPath()),
	Example: colorizeHelp(`  manga-downloader library status

Would print the series of the series.yaml in the config folder.

  manga-downloader library status ./library.yaml

Would print the series of ./library.yaml.

  manga-downloader library status --language es

Would print the series of the config folder's series.yaml as the update run with --language es left them.`),
	Args: cobra.MaximumNArgs(1),
	Run:  runLibraryStatus,
}

// runLibraryStatus loads the library file and prints its series with what the cache holds
func runLibraryStatus(cmd *cobra.Command, args []string) {
	path := libraryFile(args)

	f, err := library.Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		red("%s", missingLibraryMessage(path))
		exit(1)
	}
	cerr(err, "")

	// the typed language names the cache entry of each series without its own, as the run's did
	resolved, err := resolveLibrary(f, library.FromFlags(cmd.Flags()))
	cerr(err, "")
	if len(resolved) == 0 {
		yellow("%s lists no series", path)
		return
	}

	// a missing or unreadable cache is empty, so every series reads as never updated
	printLibraryStatus(color.Output, resolved, library.LoadCache(library.CachePath(path)), now())
}

// printLibraryStatus prints each series of resolved with what cache holds of it, as of at.
// An invalid entry is printed with its reason, as a run marks it.
func printLibraryStatus(w io.Writer, resolved []library.Resolved, cache *library.Cache, at time.Time) {
	for i, res := range resolved {
		if res.Err != nil {
			row := libraryRow{URL: res.Entry.URL, Entry: res.Err}
			fmt.Fprintf(w, "[%d/%d] %s\n", i+1, len(resolved), row.name())
			color.New(color.FgRed).Fprintln(w, res.Err.Error())
			continue
		}

		// an entry the cache doesn't know is the zero entry, which reads as never updated
		e, _ := cache.Get(res.Entry.URL, res.Settings.Language)
		row := libraryRow{URL: res.Entry.URL, Title: e.Title}
		fmt.Fprintf(w, "[%d/%d] %s\n", i+1, len(resolved), row.name())
		for _, line := range libraryStatusLines(e, res.Chapters, at) {
			fmt.Fprintf(w, "  %s\n", line)
		}
	}
}

// libraryStatusLines describes a series' cache entry: its chapter range when it has one,
// its files or chapters, then its last update and its folder. A series no run has recorded
// reads as never updated; one whose first run failed before it opened keeps no chapter
// count, so only its last update shows.
func libraryStatusLines(e library.CacheEntry, chapters []ranges.Range, at time.Time) []string {
	var counts []string
	switch {
	case e.Files != nil:
		counts = append(counts, fmt.Sprintf("%d files", *e.Files))
	case e.SiteTitle != "":
		counts = append(counts, fmt.Sprintf("%d chapters listed", e.Chapters))
	case e.Updated.IsZero():
		counts = append(counts, "never updated")
	}
	if e.Latest > 0 {
		counts = append(counts, fmt.Sprintf("latest ch. %g", e.Latest))
	}
	if e.Locked > 0 {
		counts = append(counts, fmt.Sprintf("%d locked", e.Locked))
	}
	var lines []string
	if len(chapters) > 0 {
		lines = append(lines, "chapters "+ranges.Format(chapters))
	}
	if len(counts) > 0 {
		lines = append(lines, strings.Join(counts, ", "))
	}

	if !e.Updated.IsZero() {
		line := "last update " + libraryAgo(e.Updated, at) + ": "
		if e.Result == library.CacheFailed {
			line += "failed"
			if e.Error != "" {
				line += ": " + e.Error
			}
		} else {
			line += "ok"
		}
		lines = append(lines, line)
	}
	if e.Folder != "" {
		lines = append(lines, "folder "+e.Folder)
	}

	return lines
}

// libraryAgo is how long before at the time t was, in words, or its local date once a month old
func libraryAgo(t, at time.Time) string {
	d := at.Sub(t)
	days := int(d.Hours() / 24)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	case days == 1:
		return "1 day ago"
	case days < 30:
		return fmt.Sprintf("%d days ago", days)
	}

	return t.Local().Format("2006-01-02")
}

func init() {
	// the run's --language names the cache entry of a series without its own, so status takes it too
	language := *options.Flags(&grabber.Settings{}).Lookup("language")
	language.Usage = "read each series' cache entry for this language, as the update was run with it"
	libraryStatusCmd.Flags().AddFlag(&language)
	libraryCmd.AddCommand(libraryStatusCmd)
}
