// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
	"github.com/elboletaire/manga-downloader/options"
)

const statusURL = "https://mangadex.org/title/abc/one-piece"

// statusOutput is statusOutputTyped with no flags typed
func statusOutput(t *testing.T, seriesYAML, cacheJSON string, at time.Time) string {
	t.Helper()
	return statusOutputTyped(t, seriesYAML, cacheJSON, nil, at)
}

// statusOutputTyped writes a series.yaml and, when cacheJSON isn't "", a series.cache.json
// into a new folder, then prints the library's status the way the command does, with typed
// as the flags typed on the command line
func statusOutputTyped(t *testing.T, seriesYAML, cacheJSON string, typed []library.Setting, at time.Time) string {
	t.Helper()
	plainLibraryOutput(t)
	path := filepath.Join(t.TempDir(), "series.yaml")
	if err := os.WriteFile(path, []byte(seriesYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	if cacheJSON != "" {
		if err := os.WriteFile(library.CachePath(path), []byte(cacheJSON), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	f, err := library.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveLibrary(f, typed)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	printLibraryStatus(&buf, resolved, library.LoadCache(library.CachePath(path)), at)

	return buf.String()
}

// statusCache is a series.cache.json of one series, in the default language
func statusCache(entry string) string {
	return `{"version": 1, "series": {"` + statusURL + `": {"": ` + entry + `}}}`
}

var statusAt = time.Date(2026, 11, 30, 6, 0, 0, 0, time.UTC)

func TestLibraryStatusNeverUpdated(t *testing.T) {
	series := "series:\n  - " + statusURL + "\n  - https://inmanga.com/ver/manga/x\n"

	// no cache file at all
	got := statusOutput(t, series, "", statusAt)
	for _, want := range []string{"[1/2] " + statusURL, "[2/2] https://inmanga.com/ver/manga/x", "never updated"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing cache: output lacks %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "never updated"); n != 2 {
		t.Errorf("missing cache: %d series read never updated, want 2:\n%s", n, got)
	}

	// a cache that doesn't list the series is the same
	got = statusOutput(t, series, `{"version": 1, "series": {}}`, statusAt)
	if n := strings.Count(got, "never updated"); n != 2 {
		t.Errorf("empty cache: %d series read never updated, want 2:\n%s", n, got)
	}
}

func TestLibraryStatusUpdatedOK(t *testing.T) {
	cache := statusCache(`{"title": "One Piece", "siteTitle": "One Piece", "folder": "One-Piece",
		"chapters": 1100, "updated": "2026-11-29T06:00:00Z", "result": "ok", "saved": 2, "failed": 0,
		"files": 142, "latest": 1100.5, "locked": 2}`)
	got := statusOutput(t, "series:\n  - "+statusURL+"\n", cache, statusAt)

	for _, want := range []string{
		"[1/1] One Piece (mangadex.org)",
		"142 files, latest ch. 1100.5, 2 locked",
		"last update 1 day ago: ok",
		"folder One-Piece",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "never updated") {
		t.Errorf("an updated series reads never updated:\n%s", got)
	}
}

func TestLibraryStatusChaptersListedWithoutFiles(t *testing.T) {
	cache := statusCache(`{"title": "One Piece", "siteTitle": "One Piece", "chapters": 12,
		"updated": "2026-11-30T05:59:50Z", "result": "ok"}`)
	got := statusOutput(t, "series:\n  - "+statusURL+"\n", cache, statusAt)

	for _, want := range []string{"12 chapters listed", "last update just now: ok"} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

func TestLibraryStatusFailed(t *testing.T) {
	cache := statusCache(`{"title": "One Piece", "siteTitle": "One Piece", "chapters": 0,
		"updated": "2026-11-20T06:00:00Z", "result": "failed", "error": "site not recognised"}`)
	got := statusOutput(t, "series:\n  - "+statusURL+"\n", cache, statusAt)

	for _, want := range []string{
		"last update 10 days ago: failed: site not recognised",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

func TestLibraryStatusInvalidEntry(t *testing.T) {
	series := "series:\n  - ftp://example.com/series\n  - " + statusURL + "\n"
	got := statusOutput(t, series, statusCache(`{"title": "One Piece", "siteTitle": "One Piece", "files": 3,
		"updated": "2026-11-29T06:00:00Z", "result": "ok"}`), statusAt)

	if !strings.Contains(got, "[1/2] ftp://example.com/series") {
		t.Errorf("the invalid entry isn't printed under its header:\n%s", got)
	}
	if !strings.Contains(got, "series 1") {
		t.Errorf("the invalid entry's reason doesn't name it:\n%s", got)
	}
	if !strings.Contains(got, "[2/2] One Piece (mangadex.org)") || !strings.Contains(got, "3 files") {
		t.Errorf("the valid entry after the invalid one isn't printed with its cache:\n%s", got)
	}
}

func TestLibraryStatusFailedBeforeOpeningReadsAsLastUpdateOnly(t *testing.T) {
	cache := statusCache(`{"updated": "2026-11-29T06:00:00Z", "result": "failed", "error": "site not recognised"}`)
	got := statusOutput(t, "series:\n  - "+statusURL+"\n", cache, statusAt)

	if strings.Contains(got, "never updated") {
		t.Errorf("a series whose first run failed reads never updated:\n%s", got)
	}
	if !strings.Contains(got, "last update 1 day ago: failed: site not recognised") {
		t.Errorf("output lacks the last update:\n%s", got)
	}
}

func TestLibraryStatusTypedLanguageNamesTheCacheEntry(t *testing.T) {
	// the Spanish run kept the series under "es", as library -l es does for a series without its own language
	cache := `{"version": 1, "series": {"` + statusURL + `": {"es": {"title": "One Piece", "siteTitle": "One Piece",
		"chapters": 5, "files": 5, "updated": "2026-11-29T06:00:00Z", "result": "ok"}}}}`
	series := "series:\n  - " + statusURL + "\n"

	if got := statusOutput(t, series, cache, statusAt); !strings.Contains(got, "never updated") {
		t.Errorf("without the language the Spanish entry is found:\n%s", got)
	}

	fs := options.Flags(&grabber.Settings{})
	if err := fs.Parse([]string{"-l", "es"}); err != nil {
		t.Fatal(err)
	}
	got := statusOutputTyped(t, series, cache, library.FromFlags(fs), statusAt)
	if !strings.Contains(got, "5 files") {
		t.Errorf("typed -l es doesn't name the Spanish entry:\n%s", got)
	}
}

func TestLibraryStatusTakesTheLanguageFlag(t *testing.T) {
	f := libraryStatusCmd.Flags().Lookup("language")
	if f == nil || f.Shorthand != "l" {
		t.Fatalf("library status doesn't take -l/--language: %v", f)
	}
}

// TestLibraryStatusIsASubcommand checks the parent link only: calling Find on
// libraryCmd would merge the root's persistent flags into it for the later tests
func TestLibraryStatusIsASubcommand(t *testing.T) {
	if libraryStatusCmd.Parent() != libraryCmd {
		t.Error("library status isn't a subcommand of library")
	}
}

func TestLibraryStatusShowsTheChapterRange(t *testing.T) {
	cache := statusCache(`{"title": "One Piece", "siteTitle": "One Piece", "files": 142,
		"updated": "2026-11-29T06:00:00Z", "result": "ok"}`)

	series := "series:\n  - url: " + statusURL + "\n    chapters: \"1000-\"\n"
	got := statusOutput(t, series, cache, statusAt)
	if !strings.Contains(got, "chapters 1000-\n  142 files\n") {
		t.Errorf("output lacks the chapter range above the counts:\n%s", got)
	}

	got = statusOutput(t, "series:\n  - "+statusURL+"\n", cache, statusAt)
	if strings.Contains(got, "chapters 1000") {
		t.Errorf("a series without a range shows one:\n%s", got)
	}
}
