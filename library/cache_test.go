// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCachePath(t *testing.T) {
	if got, want := CachePath("/cfg/manga/series.yaml"), filepath.Join("/cfg/manga", "series.cache.json"); got != want {
		t.Errorf("CachePath = %q, want %q", got, want)
	}
	if got, want := CachePath("series.yaml"), "series.cache.json"; got != want {
		t.Errorf("CachePath of a bare name = %q, want %q", got, want)
	}
}

func TestCacheRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "series.cache.json")
	c := LoadCache(path)
	when := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	want := CacheEntry{Title: "Old Name", SiteTitle: "New Name", Folder: "Old Name", Chapters: 12, Updated: when, Result: CacheFailed, Saved: 2, Failed: 1, Error: "boom"}
	c.Set("https://example.com/a", want)
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}

	got, ok := LoadCache(path).Get("https://example.com/a")
	if !ok {
		t.Fatal("entry lost in the round trip")
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip = %+v, want %+v", got, want)
	}
	if _, ok := LoadCache(path).Get("https://example.com/other"); ok {
		t.Error("Get found an entry the cache never had")
	}
}

func TestLoadCacheUnusableIsEmpty(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"missing":      "",
		"invalid JSON": "{not json",
		"wrong format": `{"version": 99, "series": {"https://example.com/a": {"title": "A"}}}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name+".json")
			if content != "" {
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			c := LoadCache(path)
			if _, ok := c.Get("https://example.com/a"); ok {
				t.Error("an unusable cache held an entry")
			}
			c.Set("https://example.com/b", CacheEntry{Title: "B"})
			if _, ok := c.Get("https://example.com/b"); !ok {
				t.Error("an empty cache doesn't take a new entry")
			}
		})
	}
}

func TestCacheSaveIsAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "series.cache.json")
	if err := os.WriteFile(path, []byte("old contents"), 0o600); err != nil {
		t.Fatal(err)
	}

	c := LoadCache(path)
	c.Set("https://example.com/a", CacheEntry{Title: "A"})
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "series.cache.json" {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("folder holds %v after a save, want only series.cache.json", names)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, want 0644", info.Mode().Perm())
	}
	if _, ok := LoadCache(path).Get("https://example.com/a"); !ok {
		t.Error("the saved cache doesn't hold the entry")
	}
}

func TestCachePrune(t *testing.T) {
	c := LoadCache(filepath.Join(t.TempDir(), "none.json"))
	c.Set("https://example.com/a", CacheEntry{Title: "A"})
	c.Set("https://example.com/b", CacheEntry{Title: "B"})
	c.Set("https://example.com/gone", CacheEntry{Title: "G"})

	c.Prune([]string{"https://example.com/a", "https://example.com/b"})

	if _, ok := c.Get("https://example.com/gone"); ok {
		t.Error("Prune kept a URL no longer in the file")
	}
	if _, ok := c.Get("https://example.com/a"); !ok {
		t.Error("Prune dropped a URL in the file")
	}
}

func TestCacheSaveIsStable(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first.json"), filepath.Join(dir, "second.json")
	c := LoadCache(first)
	c.Set("https://example.com/b?x=1&y=2", CacheEntry{Title: "B", Updated: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)})
	c.Set("https://example.com/a", CacheEntry{Title: "A", Result: CacheOK})
	if err := c.Save(first); err != nil {
		t.Fatal(err)
	}
	// a load and a save of the same content gives the same bytes
	if err := LoadCache(first).Save(second); err != nil {
		t.Fatal(err)
	}

	a, _ := os.ReadFile(first)
	b, _ := os.ReadFile(second)
	if string(a) != string(b) {
		t.Errorf("saving twice differs:\n%s\n---\n%s", a, b)
	}
	if want := `"https://example.com/b?x=1&y=2"`; !strings.Contains(string(a), want) {
		t.Errorf("URL escaped or missing, want %s in:\n%s", want, a)
	}
}
