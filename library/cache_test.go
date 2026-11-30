// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestCacheNewFileGetsTheUmaskMode(t *testing.T) {
	dir := t.TempDir()
	// what the process makes of 0666 with its umask, as a plain write does
	ref := filepath.Join(dir, "ref")
	if err := os.WriteFile(ref, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	refInfo, _ := os.Stat(ref)

	path := filepath.Join(dir, "series.cache.json")
	c := LoadCache(path)
	c.Set("https://example.com/a", "", CacheEntry{Title: "A"})
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != refInfo.Mode().Perm() {
		t.Errorf("new file mode = %v, want the umask's %v", info.Mode().Perm(), refInfo.Mode().Perm())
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

func TestCacheSaveDropsPrunedKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	seed := LoadCache(path)
	seed.Set("https://example.com/a", "", CacheEntry{Title: "A"})
	seed.Set("https://example.com/gone", "", CacheEntry{Title: "G"})
	if err := seed.Save(path); err != nil {
		t.Fatal(err)
	}

	run := LoadCache(path)
	run.Prune([]string{"https://example.com/a"})
	if err := run.Save(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadCache(path).Get("https://example.com/gone", ""); ok {
		t.Error("a pruned key came back from the file")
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
