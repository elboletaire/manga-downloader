// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// cacheName is the cache's file name, in the folder of the series.yaml it belongs to
const cacheName = "series.cache.json"

// cacheVersion is the cache file's format. A file of another version is read as
// empty, so a later format can change the layout without misreading this one
const cacheVersion = 1

// The Result of a CacheEntry: CacheOK when the series' last run had no error and
// no failed chapter or volume, CacheFailed otherwise
const (
	CacheOK     = "ok"
	CacheFailed = "failed"
)

// Cache is what a library run remembers of each series, keyed by its URL as the
// series.yaml writes it, trimmed. The program writes the file, never a person;
// a missing or unreadable one is an empty cache, and the run rebuilds it.
type Cache struct {
	entries map[string]CacheEntry
}

// CacheEntry is what the cache holds of one series. Title is the title the
// series first opened with and keeps for its file and folder names; SiteTitle is
// the site's title at the last successful open. Folder is the series folder's
// name in the output directory, one path element.
type CacheEntry struct {
	Title     string    `json:"title"`
	SiteTitle string    `json:"siteTitle"`
	Folder    string    `json:"folder"`
	Chapters  int       `json:"chapters"`
	Updated   time.Time `json:"updated"`
	Result    string    `json:"result"`
	Saved     int       `json:"saved"`
	Failed    int       `json:"failed"`
	Error     string    `json:"error"`
}

// cacheFile is the cache file's layout
type cacheFile struct {
	Version int                   `json:"version"`
	Series  map[string]CacheEntry `json:"series"`
}

// CachePath is the cache of the series.yaml at file: series.cache.json in its folder
func CachePath(file string) string {
	return filepath.Join(filepath.Dir(file), cacheName)
}

// LoadCache reads the cache at path. It never fails: a missing, unreadable or
// invalid file, or one of another version, is an empty cache.
func LoadCache(path string) *Cache {
	c := &Cache{entries: map[string]CacheEntry{}}
	data, err := os.ReadFile(path)
	if err != nil {
		return c
	}
	var f cacheFile
	if err := json.Unmarshal(data, &f); err != nil || f.Version != cacheVersion {
		return c
	}
	for url, e := range f.Series {
		c.entries[url] = e
	}

	return c
}

// Get returns the entry of url, and whether the cache has one
func (c *Cache) Get(url string) (CacheEntry, bool) {
	e, ok := c.entries[url]
	return e, ok
}

// Set stores the entry of url
func (c *Cache) Set(url string, e CacheEntry) { c.entries[url] = e }

// Prune drops the entries whose URL isn't in keep
func (c *Cache) Prune(keep []string) {
	want := make(map[string]bool, len(keep))
	for _, url := range keep {
		want[url] = true
	}
	for url := range c.entries {
		if !want[url] {
			delete(c.entries, url)
		}
	}
}

// Save writes the cache to path, indented with its keys sorted, so the file
// diffs cleanly. It goes through a temp file and a rename, so an interrupted
// save keeps the old file.
func (c *Cache) Save(path string) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cacheFile{Version: cacheVersion, Series: c.entries}); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed

	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		return err
	}
	// sync before the rename, or a power cut can leave the new name pointing
	// at data that never reached the disk
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), path)
}
