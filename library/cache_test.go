// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/core"
)

func TestCachePath(t *testing.T) {
	if got, want := CachePath(filepath.Join("/cfg", "manga", "series.yaml")), filepath.Join("/cfg", "manga", "series.cache.json"); got != want {
		t.Errorf("CachePath = %q, want %q", got, want)
	}
	if got, want := CachePath("series.yaml"), "series.cache.json"; got != want {
		t.Errorf("CachePath of a bare name = %q, want %q", got, want)
	}
}

func TestCacheRoundTripKeepsLanguages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	c := LoadCache(path)
	when := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	en := CacheEntry{Title: "Old Name", SiteTitle: "New Name", Folder: "Old Name", Chapters: 12, Updated: when, Result: CacheFailed, Saved: 2, Failed: 1, Error: "boom"}
	es := CacheEntry{Title: "Nombre", SiteTitle: "Nombre", Folder: "Nombre", Chapters: 3, Updated: when, Result: CacheOK}
	c.Set("https://example.com/a", "en", en)
	c.Set("https://example.com/a", "es", es)
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}

	loaded := LoadCache(path)
	if got, ok := loaded.Get("https://example.com/a", "en"); !ok || got != en {
		t.Errorf("en round trip = %+v, %t; want %+v", got, ok, en)
	}
	if got, ok := loaded.Get("https://example.com/a", "es"); !ok || got != es {
		t.Errorf("es round trip = %+v, %t; want %+v", got, ok, es)
	}
	if _, ok := loaded.Get("https://example.com/a", ""); ok {
		t.Error("a language with no entry was found")
	}
}

func TestLoadCacheUnusableIsEmpty(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"missing":      "",
		"invalid JSON": "{not json",
		"older format": `{"version": 0, "series": {"https://example.com/a": {"": {"title": "A"}}}}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".json")
			if content != "" {
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			c := LoadCache(path)
			if _, ok := c.Get("https://example.com/a", ""); ok {
				t.Error("an unusable cache held an entry")
			}
			c.Set("https://example.com/b", "", CacheEntry{Title: "B"})
			if err := c.Save(path); err != nil {
				t.Fatalf("saving over an unusable file: %v", err)
			}
			if _, ok := LoadCache(path).Get("https://example.com/b", ""); !ok {
				t.Error("the rebuilt cache doesn't hold the new entry")
			}
		})
	}
}

func TestLoadCacheNewerVersionIsLeftAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	// a newer layout: the series are not even a map of languages here
	newer := `{"version": 2, "series": ["https://example.com/a"]}`
	if err := os.WriteFile(path, []byte(newer), 0o600); err != nil {
		t.Fatal(err)
	}

	c := LoadCache(path)
	if _, ok := c.Get("https://example.com/a", ""); ok {
		t.Error("a newer file was read as entries")
	}
	c.Set("https://example.com/a", "", CacheEntry{Title: "A"})
	if err := c.Save(path); !errors.Is(err, ErrCacheNewer) {
		t.Fatalf("Save = %v, want ErrCacheNewer", err)
	}
	if got, _ := os.ReadFile(path); string(got) != newer {
		t.Errorf("the newer file was changed to %s", got)
	}
}

func TestCacheSaveIsAtomicAndKeepsTheMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "series.cache.json")
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}

	c := LoadCache(path)
	c.Set("https://example.com/a", "", CacheEntry{Title: "A"})
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "series.cache.json" {
		t.Errorf("folder holds %d entries after a save, want only series.cache.json", len(entries))
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Errorf("an existing file's mode became %v, want 0640 kept", info.Mode().Perm())
	}
}

func TestCacheNewFileIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not kept on Windows")
	}
	path := filepath.Join(t.TempDir(), "series.cache.json")
	c := LoadCache(path)
	c.Set("https://example.com/a", "", CacheEntry{Title: "A"})
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("new file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestCachePrune(t *testing.T) {
	c := LoadCache(filepath.Join(t.TempDir(), "none.json"))
	c.Set("https://example.com/a", "", CacheEntry{Title: "A"})
	c.Set("https://example.com/a", "es", CacheEntry{Title: "A es"})
	c.Set("https://example.com/gone", "", CacheEntry{Title: "G"})

	c.Prune([]string{"https://example.com/a"})

	if _, ok := c.Get("https://example.com/gone", ""); ok {
		t.Error("Prune kept a URL no longer in the file")
	}
	if _, ok := c.Get("https://example.com/a", ""); !ok {
		t.Error("Prune dropped a URL in the file")
	}
	if _, ok := c.Get("https://example.com/a", "es"); !ok {
		t.Error("Prune dropped another language of a URL in the file")
	}
}

func TestCacheSaveIsStable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	c := LoadCache(path)
	c.Set("https://example.com/b?x=1&y=2", "es", CacheEntry{Title: "B", Updated: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)})
	c.Set("https://example.com/b?x=1&y=2", "", CacheEntry{Title: "B"})
	c.Set("https://example.com/a", "", CacheEntry{Title: "A", Result: CacheOK})
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(path)
	// a load and a save of the same content gives the same bytes
	if err := LoadCache(path).Save(path); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if string(a) != string(b) {
		t.Errorf("saving twice differs:\n%s\n---\n%s", a, b)
	}
	if !strings.Contains(string(a), `"https://example.com/b?x=1&y=2"`) {
		t.Errorf("URL escaped or missing in:\n%s", a)
	}
	if strings.Index(string(a), `"https://example.com/a"`) > strings.Index(string(a), `"https://example.com/b`) {
		t.Errorf("URLs not sorted in:\n%s", a)
	}
}

func TestCacheSaveMergesAnOverlappingRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	seed := LoadCache(path)
	seed.Set("https://example.com/a", "", CacheEntry{Title: "A", Folder: "A", Saved: 1})
	seed.Set("https://example.com/b", "", CacheEntry{Title: "B", Folder: "B", Saved: 1})
	if err := seed.Save(path); err != nil {
		t.Fatal(err)
	}

	// two runs load the same file; the first writes a, then the second writes b
	first := LoadCache(path)
	second := LoadCache(path)
	first.Set("https://example.com/a", "", CacheEntry{Title: "A", Folder: "A", Saved: 5})
	if err := first.Save(path); err != nil {
		t.Fatal(err)
	}
	second.Set("https://example.com/b", "", CacheEntry{Title: "B", Folder: "B", Saved: 6})
	if err := second.Save(path); err != nil {
		t.Fatal(err)
	}

	got := LoadCache(path)
	if a, _ := got.Get("https://example.com/a", ""); a.Saved != 5 {
		t.Errorf("the first run's write to a was lost: %+v", a)
	}
	if b, _ := got.Get("https://example.com/b", ""); b.Saved != 6 {
		t.Errorf("the second run's write to b was lost: %+v", b)
	}
}

func TestCacheSaveKeepsAPinSomeoneElseWrote(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	seed := LoadCache(path)
	seed.Set("https://example.com/a", "", CacheEntry{Title: "Old", Folder: "Old"})
	if err := seed.Save(path); err != nil {
		t.Fatal(err)
	}

	// this run loads Old, another run repairs the pin to Fixed, and this run
	// writes its own result without changing the pin
	run := LoadCache(path)
	repairer := LoadCache(path)
	repairer.Set("https://example.com/a", "", CacheEntry{Title: "Fixed", Folder: "Fixed"})
	if err := repairer.Save(path); err != nil {
		t.Fatal(err)
	}
	e, _ := run.Get("https://example.com/a", "")
	e.Saved = 9
	run.Set("https://example.com/a", "", e)
	if err := run.Save(path); err != nil {
		t.Fatal(err)
	}

	got, _ := LoadCache(path).Get("https://example.com/a", "")
	if got.Title != "Fixed" || got.Folder != "Fixed" || got.Saved != 9 {
		t.Errorf("entry = %+v, want the other run's pin and this run's result", got)
	}
}

func TestCacheSaveLetsARepairWin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	seed := LoadCache(path)
	seed.Set("https://example.com/a", "", CacheEntry{Title: "..", Folder: "..."})
	if err := seed.Save(path); err != nil {
		t.Fatal(err)
	}

	// this run loaded the bad pin and repairs it: its value wins over the file's
	run := LoadCache(path)
	e, _ := run.Get("https://example.com/a", "")
	e.Title, e.Folder = "Good", "Good"
	run.Set("https://example.com/a", "", e)
	if err := run.Save(path); err != nil {
		t.Fatal(err)
	}

	got, _ := LoadCache(path).Get("https://example.com/a", "")
	if got.Title != "Good" || got.Folder != "Good" {
		t.Errorf("repair lost: %+v", got)
	}
}

func TestCacheLanguageChangeKeepsTheOtherName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	seed := LoadCache(path)
	seed.Set("https://example.com/a", "es", CacheEntry{Title: "Nombre", Folder: "Nombre"})
	if err := seed.Save(path); err != nil {
		t.Fatal(err)
	}

	// the entry now asks for English: it starts with no name, and the Spanish one
	// stays, as the URL is still listed
	run := LoadCache(path)
	if _, ok := run.Get("https://example.com/a", "en"); ok {
		t.Fatal("the English key starts with a name")
	}
	run.Set("https://example.com/a", "en", CacheEntry{Title: "Name", Folder: "Name"})
	run.Prune([]string{"https://example.com/a"})
	if err := run.Save(path); err != nil {
		t.Fatal(err)
	}
	if es, ok := LoadCache(path).Get("https://example.com/a", "es"); !ok || es.Title != "Nombre" {
		t.Errorf("the Spanish name was lost while its URL is listed: %+v, %t", es, ok)
	}

	// once the URL leaves the file, every language goes
	run = LoadCache(path)
	run.Prune(nil)
	if err := run.Save(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadCache(path).Get("https://example.com/a", "es"); ok {
		t.Error("the Spanish name survived its URL leaving the file")
	}
}

func TestCacheSaveKeepsTheLoadedEntriesWhenTheFileIsUnreadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	seed := LoadCache(path)
	seed.Set("https://example.com/a", "", CacheEntry{Title: "A"})
	seed.Set("https://example.com/b", "", CacheEntry{Title: "B"})
	if err := seed.Save(path); err != nil {
		t.Fatal(err)
	}

	run := LoadCache(path)
	// a hand edit breaks the file between this run's load and its save
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	run.Set("https://example.com/c", "", CacheEntry{Title: "C"})
	if err := run.Save(path); err != nil {
		t.Fatalf("saving over an unreadable file: %v", err)
	}

	got := LoadCache(path)
	for _, url := range []string{"https://example.com/a", "https://example.com/b", "https://example.com/c"} {
		if _, ok := got.Get(url, ""); !ok {
			t.Errorf("%s was lost when the file became unreadable", url)
		}
	}
}

func TestCacheSaveWithAMissingFileWritesOnlyThisRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	seed := LoadCache(path)
	seed.Set("https://example.com/a", "", CacheEntry{Title: "A"})
	if err := seed.Save(path); err != nil {
		t.Fatal(err)
	}

	run := LoadCache(path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	run.Set("https://example.com/c", "", CacheEntry{Title: "C"})
	if err := run.Save(path); err != nil {
		t.Fatal(err)
	}

	got := LoadCache(path)
	if _, ok := got.Get("https://example.com/a", ""); ok {
		t.Error("a missing file was refilled from the loaded entries")
	}
	if _, ok := got.Get("https://example.com/c", ""); !ok {
		t.Error("this run's entry is missing")
	}
}

// the fields a run adds survive a round trip and a merge with another run's write
func TestCacheRoundTripKeepsTheUpdateCounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	seed := LoadCache(path)
	files := 7
	seed.Set("https://example.com/a", "", CacheEntry{Title: "A", Folder: "A", Existing: 3, Locked: 2, Latest: 341.5, LastSaved: "A 341.cbz", Files: &files})
	seed.Set("https://example.com/b", "", CacheEntry{Title: "B", Folder: "B", Saved: 1})
	if err := seed.Save(path); err != nil {
		t.Fatal(err)
	}

	// another run writes b, which must not drop a's counts
	other := LoadCache(path)
	b, _ := other.Get("https://example.com/b", "")
	b.Saved = 4
	other.Set("https://example.com/b", "", b)
	if err := other.Save(path); err != nil {
		t.Fatal(err)
	}

	got := LoadCache(path)
	if a, _ := got.Get("https://example.com/a", ""); a.Existing != 3 || a.Locked != 2 || a.Latest != 341.5 || a.LastSaved != "A 341.cbz" || a.Files == nil || *a.Files != 7 {
		t.Errorf("a after the merge = %+v, want its counts kept", a)
	}
	if b, _ := got.Get("https://example.com/b", ""); b.Saved != 4 || b.LastSaved != "" || b.Latest != 0 {
		t.Errorf("b after the merge = %+v", b)
	}
}

// a cache written before the counts existed loads with them empty, and a
// series without any leaves them out of the file
func TestCacheWithoutTheUpdateCounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	old := `{"version": 1, "series": {"https://example.com/a": {"": {"title": "A", "folder": "A", "chapters": 5, "saved": 2}}}}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}

	c := LoadCache(path)
	a, ok := c.Get("https://example.com/a", "")
	if !ok || a.Title != "A" || a.Saved != 2 || a.Existing != 0 || a.Latest != 0 || a.LastSaved != "" {
		t.Errorf("old entry = %+v, %t; want its fields and the new ones empty", a, ok)
	}

	c.Set("https://example.com/b", "", CacheEntry{Title: "B", Folder: "B"})
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"existing", "locked", "latest", "lastSaved", "files"} {
		if strings.Contains(string(data), `"`+key+`"`) {
			t.Errorf("the file holds %q for an entry without it: %s", key, data)
		}
	}
	if version := LoadCache(path); version.newer {
		t.Error("a file of this version reads as newer")
	}
}

// Record keeps the source a series opened with, and keeps the one it has when a
// run doesn't open the series
func TestCacheRecordKeepsSource(t *testing.T) {
	cache := LoadCache(filepath.Join(t.TempDir(), cacheName))
	at := time.Unix(0, 0)
	const url = "https://example.com/a"

	cache.Record(url, "", core.SeriesResult{SiteTitle: "A", Title: "A", Source: "#aaa111", SourceScanlator: "Alpha Scans"}, at)
	if e, _ := cache.Get(url, ""); e.Source != "#aaa111" || e.SourceScanlator != "Alpha Scans" {
		t.Fatalf("Source = %q under %q, want #aaa111 under Alpha Scans", e.Source, e.SourceScanlator)
	}

	cache.Record(url, "", core.SeriesResult{SiteTitle: "A", Title: "A"}, at)
	cache.Record(url, "", core.SeriesResult{Source: "#bbb222", SourceScanlator: "Beta Team"}, at)
	if e, _ := cache.Get(url, ""); e.Source != "#aaa111" || e.SourceScanlator != "Alpha Scans" {
		t.Errorf("Source = %q under %q after runs with none or unopened, want #aaa111 under Alpha Scans", e.Source, e.SourceScanlator)
	}
}

// the source is omitted from the file when empty, and round-trips when set
func TestCacheSourceIsOmittedWhenEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), cacheName)
	cache := LoadCache(path)
	cache.Set("https://example.com/plain", "", CacheEntry{Title: "Plain"})
	cache.Set("https://example.com/kept", "", CacheEntry{Title: "Kept", Source: "#aaa111"})
	if err := cache.Save(path); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), `"source"`); n != 1 {
		t.Errorf("the file has %d source keys, want 1 (the kept series only):\n%s", n, data)
	}
	if e, _ := LoadCache(path).Get("https://example.com/kept", ""); e.Source != "#aaa111" {
		t.Errorf("Source round-trip = %q, want #aaa111", e.Source)
	}
}

// a source another run wrote is kept, as a pin is, unless this run changed it
func TestCacheSaveKeepsASourceSomeoneElseWrote(t *testing.T) {
	path := filepath.Join(t.TempDir(), cacheName)
	seed := LoadCache(path)
	seed.Set("https://example.com/a", "", CacheEntry{Title: "A", Source: "#aaa111"})
	if err := seed.Save(path); err != nil {
		t.Fatal(err)
	}

	run := LoadCache(path)
	other := LoadCache(path)
	other.Set("https://example.com/a", "", CacheEntry{Title: "A", Source: "#ccc333"})
	if err := other.Save(path); err != nil {
		t.Fatal(err)
	}
	e, _ := run.Get("https://example.com/a", "")
	e.Saved = 2
	run.Set("https://example.com/a", "", e)
	if err := run.Save(path); err != nil {
		t.Fatal(err)
	}

	if got, _ := LoadCache(path).Get("https://example.com/a", ""); got.Source != "#ccc333" || got.Saved != 2 {
		t.Errorf("entry = %+v, want the other run's source and this run's result", got)
	}
}

// a source taken under another scanlator by another run is kept with that scanlator
// a run that keeps the source under another scanlator saves that scanlator
func TestCacheSaveUpdatesTheScanlatorOfAKeptSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), cacheName)
	for _, scanlator := range []string{"", "Alpha Scans", "all", ""} {
		run := LoadCache(path)
		run.Set("https://example.com/a", "", CacheEntry{Title: "A", Source: "#aaa111", SourceScanlator: scanlator})
		if err := run.Save(path); err != nil {
			t.Fatal(err)
		}
		if got, _ := LoadCache(path).Get("https://example.com/a", ""); got.SourceScanlator != scanlator {
			t.Errorf("saved scanlator %q, want %q", got.SourceScanlator, scanlator)
		}
	}
}

func TestCacheSaveKeepsASourceScanlatorWithItsSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), cacheName)
	seed := LoadCache(path)
	seed.Set("https://example.com/a", "", CacheEntry{Title: "A", Source: "#aaa111", SourceScanlator: "Alpha Scans"})
	if err := seed.Save(path); err != nil {
		t.Fatal(err)
	}

	run := LoadCache(path)
	other := LoadCache(path)
	other.Set("https://example.com/a", "", CacheEntry{Title: "A", Source: "#ccc333"})
	if err := other.Save(path); err != nil {
		t.Fatal(err)
	}
	e, _ := run.Get("https://example.com/a", "")
	run.Set("https://example.com/a", "", e)
	if err := run.Save(path); err != nil {
		t.Fatal(err)
	}

	if got, _ := LoadCache(path).Get("https://example.com/a", ""); got.Source != "#ccc333" || got.SourceScanlator != "" {
		t.Errorf("entry = %+v, want the other run's source with its own (empty) scanlator", got)
	}
}
