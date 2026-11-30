// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// cacheName is the cache's file name, in the folder of the series.yaml it belongs to
const cacheName = "series.cache.json"

// cacheVersion is the cache file's format. A file of an older version is read as
// empty; one of a newer version is left alone (ErrCacheNewer)
const cacheVersion = 1

// ErrCacheNewer is Save's error for a cache file written by a newer version, which it leaves alone
var ErrCacheNewer = errors.New("written by a newer version")

// The Result of a CacheEntry: CacheOK when the series' last run had no error and
// no failed chapter or volume, CacheFailed otherwise
const (
	CacheOK     = "ok"
	CacheFailed = "failed"
)

// CacheKey identifies a cache entry: the series URL and its language, "" for the
// site's default. URLs are compared exactly as the series.yaml gives them, after
// the parser trims spaces, so a different spelling is another series.
type CacheKey struct {
	URL, Language string
}

// Cache is what a library run keeps of each series, one entry per CacheKey. The
// program writes the file, never a person; a missing or unreadable one is empty.
type Cache struct {
	entries map[CacheKey]CacheEntry
	// loaded is the file as Save last read or wrote it, touched the keys this run
	// set and pruned the keys it dropped
	loaded  map[CacheKey]CacheEntry
	touched map[CacheKey]bool
	pruned  map[CacheKey]bool
	// newer is set when the file was written by a newer version
	newer bool
}

// CacheEntry is what the cache holds of one series. Title is the title the series
// is named with (pinned at its first open), SiteTitle the site's title at the last
// open, Folder its folder in the output directory (one path element).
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

// cacheFile is the file's layout: the entries by URL, then by language
type cacheFile struct {
	Version int                              `json:"version"`
	Series  map[string]map[string]CacheEntry `json:"series"`
}

// CachePath is the cache of the series.yaml at file: series.cache.json in its folder
func CachePath(file string) string {
	return filepath.Join(filepath.Dir(file), cacheName)
}

// LoadCache reads the cache at path. It never fails: a missing, unreadable or
// invalid file is an empty cache, and one of a newer version is empty and left alone.
func LoadCache(path string) *Cache {
	disk := readCache(path)
	return &Cache{
		entries: disk.entries,
		loaded:  copyEntries(disk.entries),
		touched: map[CacheKey]bool{},
		pruned:  map[CacheKey]bool{},
		newer:   disk.newer,
	}
}

// diskCache is the cache file as read from disk
type diskCache struct {
	entries map[CacheKey]CacheEntry
	newer   bool
}

// readCache reads the entries of the file at path, empty when it can't be used
func readCache(path string) diskCache {
	out := diskCache{entries: map[CacheKey]CacheEntry{}}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	// the version alone first, so a newer file with another layout isn't misread
	var head struct {
		Version int `json:"version"`
	}
	if json.Unmarshal(data, &head) != nil {
		return out
	}
	if head.Version > cacheVersion {
		out.newer = true
		return out
	}
	var f cacheFile
	if head.Version != cacheVersion || json.Unmarshal(data, &f) != nil {
		return out
	}
	for url, langs := range f.Series {
		for lang, e := range langs {
			out.entries[CacheKey{URL: url, Language: lang}] = e
		}
	}

	return out
}

// copyEntries returns a copy of entries
func copyEntries(entries map[CacheKey]CacheEntry) map[CacheKey]CacheEntry {
	out := make(map[CacheKey]CacheEntry, len(entries))
	for k, e := range entries {
		out[k] = e
	}

	return out
}

// Get returns the entry of url in language, and whether the cache has one
func (c *Cache) Get(url, language string) (CacheEntry, bool) {
	e, ok := c.entries[CacheKey{URL: url, Language: language}]
	return e, ok
}

// Set stores the entry of url in language
func (c *Cache) Set(url, language string, e CacheEntry) {
	k := CacheKey{URL: url, Language: language}
	c.entries[k] = e
	c.touched[k] = true
}

// Keys returns the keys the cache holds for url, in any language
func (c *Cache) Keys(url string) []CacheKey {
	var out []CacheKey
	for k := range c.entries {
		if k.URL == url {
			out = append(out, k)
		}
	}

	return out
}

// Prune drops the entries whose key isn't in keep
func (c *Cache) Prune(keep []CacheKey) {
	want := make(map[CacheKey]bool, len(keep))
	for _, k := range keep {
		want[k] = true
	}
	for k := range c.entries {
		if !want[k] {
			delete(c.entries, k)
			delete(c.touched, k)
			c.pruned[k] = true
		}
	}
}

// Save writes the cache to path, reading the file first so a run that overlaps
// another keeps the other's entries. An entry this run didn't set keeps the
// file's value; for one it set, a Title or Folder the file has wins unless this
// run changed the pin it loaded. The other fields are last writer wins. A file
// of a newer version is left alone with ErrCacheNewer.
func (c *Cache) Save(path string) error {
	if c.newer {
		return ErrCacheNewer
	}
	disk := readCache(path)
	if disk.newer {
		return ErrCacheNewer
	}

	merged := make(map[CacheKey]CacheEntry, len(disk.entries)+len(c.entries))
	for k, e := range disk.entries {
		if !c.pruned[k] {
			merged[k] = e
		}
	}
	for k, e := range c.entries {
		if !c.touched[k] {
			continue
		}
		if d, ok := disk.entries[k]; ok {
			e.Title = pin(d.Title, e.Title, c.loaded[k].Title)
			e.Folder = pin(d.Folder, e.Folder, c.loaded[k].Folder)
		}
		merged[k] = e
	}

	if err := writeCache(path, merged); err != nil {
		return err
	}
	c.entries = merged
	c.loaded = copyEntries(merged)
	c.touched = map[CacheKey]bool{}
	c.pruned = map[CacheKey]bool{}

	return nil
}

// pin is the Title or Folder a save writes: the file's when it has one and this
// run didn't change the pin it loaded, else the run's
func pin(disk, run, loaded string) string {
	if disk != "" && (loaded == "" || run == loaded) {
		return disk
	}

	return run
}

// writeCache writes the entries to path, indented with the keys sorted so the
// file diffs cleanly. It goes through a temp file and a rename, so an interrupted
// save keeps the old file.
func writeCache(path string, entries map[CacheKey]CacheEntry) error {
	series := map[string]map[string]CacheEntry{}
	for k, e := range entries {
		if series[k.URL] == nil {
			series[k.URL] = map[string]CacheEntry{}
		}
		series[k.URL][k.Language] = e
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cacheFile{Version: cacheVersion, Series: series}); err != nil {
		return err
	}

	// a new file gets the umask's mode, an existing one keeps its own
	info, statErr := os.Stat(path)
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+"."+strconv.Itoa(os.Getpid())+".tmp")
	_ = os.Remove(tmp) // a leftover of an interrupted save of this process
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	defer os.Remove(tmp) // a no-op once renamed

	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		return err
	}
	// sync before the rename, or a power cut can leave the new name pointing
	// at data that never reached the disk
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if statErr == nil {
		if err := os.Chmod(tmp, info.Mode().Perm()); err != nil {
			return err
		}
	}

	return os.Rename(tmp, path)
}
