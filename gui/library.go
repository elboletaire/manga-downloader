// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
)

// libraryControls maps each setting of a library file to the window's option it
// is shown as (the OptionsDTO JSON name). volumes is "Pack as" unless it names
// ranges (see ownOf); chapters, no OptionsDTO field, is the entry's ChapterRange.
var libraryControls = map[string]string{
	"output-dir":        "outputDir",
	"format":            "format",
	"reading-direction": "readingDirection",
	"volumes":           "packAs",
	"language":          "language",
	"scanlator":         "scanlator",
	"convert-images":    "convertImages",
	"jpeg-quality":      "jpegQuality",
	"compress":          "compress",
	"skip-pages":        "skipPages",
	"series-folder":     "seriesFolder",
	"filename-template": "filenameTemplate",
	"browser-visible":   "browserVisible",
	"concurrency":       "concurrency",
	"concurrency-pages": "concurrencyPages",
	"retry":             "retry",
	"chapters":          "chapters",
}

// panelExcluded are the controlled settings the own-options panel never clears:
// it has no folder control on a series, so Reset all leaves output-dir in the file.
var panelExcluded = map[string]bool{"output-dir": true}

// LibraryDTO is the library the window shows: the series.yaml, its entries and
// what the cache knows of each. Path is "" when there's no config folder.
type LibraryDTO struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	// Rev is the file's sha256 as it was read, which a write checks against
	Rev string `json:"rev"`
	// Error is set when the file can't be read or resolved, and then the whole
	// library is locked (there is no separate flag). The entries stay listed.
	Error *LibraryFileErrorDTO `json:"error"`
	// Notice counts the changes since the notice's baseline, the last dismissal
	// or the first read. Null when there are none.
	Notice   *LibraryNoticeDTO `json:"notice"`
	Defaults LibraryValuesDTO  `json:"defaults"`
	// OutputDir is the defaults' folder, "" when the file names none yet
	OutputDir string            `json:"outputDir"`
	Entries   []LibraryEntryDTO `json:"entries"`
	// Text is the file as it is on disk, for the drawer
	Text string `json:"text"`
}

// LibraryFileErrorDTO is why the file can't be read or resolved; Line is 0 when
// the problem has no line
type LibraryFileErrorDTO struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// LibraryNoticeDTO counts what changed in the file since the notice's baseline
type LibraryNoticeDTO struct {
	Added   int `json:"added"`
	Changed int `json:"changed"`
	Removed int `json:"removed"`
}

// LibraryValuesDTO is a set of settings, the file's defaults or an entry's own.
// Volumes is the range text of a volume spec, "" for none, auto or parts.
type LibraryValuesDTO struct {
	Values  OptionsDTO `json:"values"`
	Volumes string     `json:"volumes"`
	Own     []string   `json:"own"`
}

// LibraryEntryDTO is one series. Values are what it runs with, the working ones where
// a setting of its own is bad (Invalid holds the first error). Its cached title and
// counts follow the language it runs with, or the file's while the defaults don't resolve.
type LibraryEntryDTO struct {
	ID   int    `json:"id"`
	URL  string `json:"url"`
	Host string `json:"host"`
	Line int    `json:"line"`
	// Title, Chapters and Updated are what the cache knows of the series
	Title    string            `json:"title"`
	Chapters int               `json:"chapters"`
	Updated  string            `json:"updated"`
	Last     *LibraryResultDTO `json:"last"`
	// Files, Existing, Locked, Latest and LastSaved are library.CacheEntry's,
	// with the same meanings (Files is null before a checked update)
	Files     *int       `json:"files"`
	Existing  int        `json:"existing"`
	Locked    int        `json:"locked"`
	Latest    float64    `json:"latest"`
	LastSaved string     `json:"lastSaved"`
	Values    OptionsDTO `json:"values"`
	// Volumes is the range text of the entry's volumes, "" for auto, parts or none
	Volumes string `json:"volumes"`
	// ChapterRange is the entry's chapters setting as written, so an invalid one shows
	ChapterRange string             `json:"chapterRange"`
	Own          []string           `json:"own"`
	Invalid      *LibraryInvalidDTO `json:"invalid"`
	Probing      bool               `json:"probing"`
	// ProbeError is the probe's error text. The window shows ProbeErrorMsg, translated,
	// when it's set, and ProbeError otherwise.
	ProbeError    string   `json:"probeError"`
	ProbeErrorMsg *Message `json:"probeErrorMsg,omitempty"`
	FileTag       string   `json:"fileTag"`
}

// LibraryResultDTO is the outcome of the series' last update, from the cache
type LibraryResultDTO struct {
	Result string `json:"result"`
	Saved  int    `json:"saved"`
	Failed int    `json:"failed"`
	Error  string `json:"error"`
}

// LibraryInvalidDTO says why an entry can't run. Editable is false for an entry
// the file can't parse, which is only fixed in the file.
type LibraryInvalidDTO struct {
	Reason    string   `json:"reason"`
	ReasonMsg *Message `json:"reasonMsg,omitempty"`
	Key       string   `json:"key"`
	Editable  bool     `json:"editable"`
}

// LibraryKeyDTO is a setting a library file can hold: its flag name, the option
// it's shown as ("" for none), its type and its default
type LibraryKeyDTO struct {
	Name         string `json:"name"`
	Field        string `json:"field"`
	Type         string `json:"type"`
	Default      string `json:"default"`
	DefaultsOnly bool   `json:"defaultsOnly"`
}

// LibraryRunDTO is the library update in progress, or the last one
type LibraryRunDTO struct {
	Running    bool               `json:"running"`
	Cancelling bool               `json:"cancelling"`
	Attended   bool               `json:"attended"`
	Done       int                `json:"done"`
	Total      int                `json:"total"`
	Fraction   float64            `json:"fraction"`
	Rows       []LibraryRowDTO    `json:"rows"`
	Summary    *LibrarySummaryDTO `json:"summary"`
}

// LibraryRowDTO is the progress of one entry of a library update
type LibraryRowDTO struct {
	ID          int      `json:"id"`
	Title       string   `json:"title"`
	State       string   `json:"state"`
	Saved       int      `json:"saved"`
	Failed      int      `json:"failed"`
	Existing    int      `json:"existing"`
	Locked      int      `json:"locked"`
	Fraction    float64  `json:"fraction"`
	Done        int      `json:"done"`
	Total       int      `json:"total"`
	Reason      string   `json:"reason"`
	ReasonMsg   *Message `json:"reasonMsg,omitempty"`
	NeedsPerson bool     `json:"needsPerson"`
}

// LibrarySummaryDTO is the outcome of a finished library update. Failures and
// FailedIDs are empty, not null, when there are none.
type LibrarySummaryDTO struct {
	Cancelled bool         `json:"cancelled"`
	Updated   int          `json:"updated"`
	UpToDate  int          `json:"upToDate"`
	Failed    int          `json:"failed"`
	Saved     int          `json:"saved"`
	LeftOut   int          `json:"leftOut"`
	Dir       string       `json:"dir"`
	Failures  []FailureDTO `json:"failures"`
	FailedIDs []int        `json:"failedIDs"`
}

// LibraryStateDTO is the library's part of State: what the nav and the start
// view show of it, without the library itself
type LibraryStateDTO struct {
	Count    int  `json:"count"`
	Running  bool `json:"running"`
	Failed   int  `json:"failed"`
	Finished bool `json:"finished"`
}

// libraryState is the library the window shows: the series.yaml as last read,
// its entries with their window IDs, and the view built from them and the cache.
// File and cache IO happen under mu, taken before the controller's mu.
type libraryState struct {
	mu sync.Mutex
	// path is the series.yaml, "" when there's no config folder, so no library
	path string
	// running is set while a library update runs (see updating). Atomic, as the
	// controller reads it under its own mu, which comes after this one.
	running atomic.Bool
	// notify tells the window the view changed; it's called without mu held
	notify func()
	// doc is the file as it was last read, nil before the first read
	doc *library.Doc
	// ioErr is set when the last read failed, so the next check reads again
	ioErr bool
	// file and rows are the last listing. defaults are the settings its defaults
	// give; namesFolder says whether they name an output folder (valuesOf checks
	// the entries).
	file        *library.File
	rows        []libraryRow
	defaults    grabber.Settings
	namesFolder bool
	nextID      int
	// base is the listing the notice counts from: the first one, then the one
	// at the last dismissal. hasBase is set once there is one.
	base    []libraryRow
	hasBase bool
	// tags are each entry's FileTag, notice what changed since base
	tags   map[int]string
	notice *LibraryNoticeDTO
	// fileErr is why the file can't be read or resolved now, nil when it can
	fileErr *LibraryFileErrorDTO
	// view is the DTO as last built, gen counts its changes
	view LibraryDTO
	gen  uint64
	// probes is the background probe of the entries (see probeQueue)
	probes probeQueue
}

// libraryRow is an entry of a listing: its ID, what the file resolves it to and
// the settings the window shows. lang is its cache language, sig what a change
// to it is judged by.
type libraryRow struct {
	ID     int
	Res    library.Resolved
	values grabber.Settings
	lang   string
	sig    string
}

// baselineDefaults are the settings a file with no defaults runs with: the
// library's baseline (series folders on) and the flags' own defaults
func baselineDefaults() grabber.Settings {
	s, _ := (&library.File{}).DefaultSettings()
	return s
}

// newLibraryState returns an empty library that tells the window through notify
func newLibraryState(notify func()) *libraryState {
	return &libraryState{notify: notify, defaults: baselineDefaults(), tags: map[int]string{}, probes: probeQueue{failed: map[int]probeFailure{}}}
}

// refresh reads the file again when reread is set or it changed on disk, then
// the cache, and rebuilds the view. The window is told only when the view changed.
// The view is returned as it stands, with the error of a failed read.
func (l *libraryState) refresh(reread bool) (LibraryDTO, error) {
	l.mu.Lock()
	before := l.view
	if reread {
		// a reload forgets the probes' errors; nothing is probed again on its own
		l.probes.failed = map[int]probeFailure{}
	}
	var err error
	if l.path != "" {
		err = l.readLocked(reread)
	}
	l.view = l.buildLocked()
	changed := !reflect.DeepEqual(before, l.view)
	if changed {
		l.gen++
	}
	view := l.view
	l.mu.Unlock()

	if changed {
		l.notify()
	}

	return view, err
}

// snapshot returns the view as last built, without reading anything
func (l *libraryState) snapshot() LibraryDTO {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.view
}

// updating reports whether a library update runs
func (l *libraryState) updating() bool {
	return l.running.Load()
}

// generation counts the changes to the view, so a push can skip an unchanged one
func (l *libraryState) generation() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.gen
}

// stateDTO is the library's part of State
func (l *libraryState) stateDTO() LibraryStateDTO {
	l.mu.Lock()
	defer l.mu.Unlock()
	return LibraryStateDTO{Count: len(l.rows)}
}

// rebaseLocked makes the listing after an app write the baseline, so the write
// is no change on disk. prev is the listing the write started from: a change on
// disk that prev already had stays in the notice.
func (l *libraryState) rebaseLocked(prev []libraryRow) {
	l.base = keptBase(l.base, prev, l.rows)
	l.tags, l.notice = tagRows(l.base, l.rows)
}

// keptBase is the baseline after a write, from the baseline base, the listing
// prev the write started from and the listing rows it left. A change on disk
// already in prev stays a change, and what the write removed is no change.
func keptBase(base, prev, rows []libraryRow) []libraryRow {
	outside, _ := tagRows(base, prev)
	inPrev := map[int]bool{}
	for _, r := range prev {
		inPrev[r.ID] = true
	}
	now := map[int]libraryRow{}
	for _, r := range rows {
		now[r.ID] = r
	}

	var out []libraryRow
	inBase := map[int]bool{}
	for _, b := range base {
		inBase[b.ID] = true
		r, kept := now[b.ID]
		switch {
		case !inPrev[b.ID]:
			// removed on disk, which stays a change against the baseline
			out = append(out, b)
		case !kept:
			// removed by the write itself
		case outside[b.ID] == "changed":
			out = append(out, b)
		default:
			out = append(out, r)
		}
	}
	for _, r := range rows {
		// an entry prev had and the baseline didn't was added on disk and stays
		// an addition; one neither had was added by the write
		if !inBase[r.ID] && !inPrev[r.ID] {
			out = append(out, r)
		}
	}

	return out
}

// dismissNotice makes the listing the baseline, which hides the notice and
// clears the entries' tags
func (l *libraryState) dismissNotice() {
	l.mu.Lock()
	if l.hasBase {
		l.base = l.rows
	}
	l.tags, l.notice = map[int]string{}, nil
	before := l.view
	l.view = l.buildLocked()
	changed := !reflect.DeepEqual(before, l.view)
	if changed {
		l.gen++
	}
	l.mu.Unlock()

	if changed {
		l.notify()
	}
}

// outputDir is the folder the file's defaults write to, "" when it names none
func (l *libraryState) outputDir() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.namesFolder {
		return ""
	}

	return l.defaults.OutputDir
}

// seriesDir is the folder of the entry with id (core.SeriesDir, from its resolved
// settings and the title and folder its cache entry pins), with those settings
func (l *libraryState) seriesDir(id int) (grabber.Settings, string, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i, err := rowIndex(l.rows, id)
	if err != nil {
		return grabber.Settings{}, "", false, err
	}
	row := l.rows[i]
	var cache *library.Cache
	if l.path != "" {
		cache = library.LoadCache(library.CachePath(l.path))
	}
	var title, folder string
	if c, ok := cache.Get(row.Res.Entry.URL, row.lang); ok {
		title, folder = core.PinnedTitle(c.Title, c.SiteTitle), c.Folder
	}
	dir, known := core.SeriesDir(&row.values, title, folder)

	return row.values, dir, known, nil
}

// readLocked reads the file when it's new (reread forces it), or when the last
// read failed. A broken file keeps the last listing. A read error that isn't a
// broken file is returned.
func (l *libraryState) readLocked(reread bool) error {
	if !reread && l.doc != nil && !l.ioErr {
		if changed, err := l.doc.Changed(); err == nil && !changed {
			return nil
		}
	}
	doc, err := library.LoadDoc(l.path)
	if doc == nil {
		l.ioErr = true
		l.fileErr = &LibraryFileErrorDTO{Reason: ioReason(err)}
		return err
	}
	l.useDocLocked(doc, err)

	return nil
}

// useDocLocked makes doc the file as last read. loadErr is the error that came
// with it: a parse problem, which the file's listing then shows.
func (l *libraryState) useDocLocked(doc *library.Doc, loadErr error) {
	l.ioErr, l.doc, l.fileErr = false, doc, nil
	err := loadErr
	if err == nil {
		err = l.listLocked(doc.File())
	}
	if err != nil {
		l.fileErr = libraryFileError(err)
	}
}

// listLocked takes the file as the listing when its defaults and entries
// resolve. When they don't, the series are listed as the file gives them, with
// the baseline settings, and the error is returned.
func (l *libraryState) listLocked(f *library.File) error {
	defaults, err := f.DefaultSettings()
	var resolved []library.Resolved
	if err == nil {
		resolved, err = f.Resolve(nil)
	}
	if err != nil {
		l.adoptLocked(f, baselineDefaults(), lockedRows(f))
		return err
	}

	rows := make([]libraryRow, len(resolved))
	for i, r := range resolved {
		rows[i] = rowOf(f, r, defaults)
	}
	l.adoptLocked(f, defaults, rows)

	return nil
}

// adoptLocked makes rows, with the file they came from, the current listing
func (l *libraryState) adoptLocked(f *library.File, defaults grabber.Settings, rows []libraryRow) {
	rows = l.matchRows(l.rows, l.base, rows)
	if !l.hasBase {
		l.base, l.hasBase = rows, true
	}
	l.tags, l.notice = tagRows(l.base, rows)
	l.file, l.rows, l.defaults = f, rows, defaults
	l.namesFolder = ownsKey(f.Defaults, "output-dir")
}

// rowOf is the row of a resolved entry: it runs with its own settings, or, when
// it has a problem of its own, with the ones that work (library.File.ResolveSkipping),
// and with the defaults when the file can't parse it at all
func rowOf(f *library.File, r library.Resolved, defaults grabber.Settings) libraryRow {
	row := libraryRow{Res: r, values: defaults}
	switch {
	case r.Entry.Err != nil:
		// the file can't parse this series, so it shows the defaults
	case r.Err == nil:
		row.values = r.Settings
	default:
		row.values, _ = f.ResolveSkipping(r.Entry)
	}
	row.lang = row.values.Language

	return row
}

// lockedRows lists the series of a file whose defaults don't resolve, with the
// baseline settings. Their cache language is the one the file names, when it does.
func lockedRows(f *library.File) []libraryRow {
	base := baselineDefaults()
	rows := make([]libraryRow, len(f.Series))
	for i, e := range f.Series {
		rows[i] = libraryRow{
			Res:    library.Resolved{Entry: e, Err: e.Err},
			values: base,
			lang:   rawLanguage(e.Settings, f.Defaults),
		}
	}

	return rows
}

// matchRows gives each entry of next its ID in prev (by URL and language, then URL),
// else its URL's ID in base, else its position's in prev, so a read of a half-saved
// file doesn't renumber the baseline. A new entry is numbered after the last.
func (l *libraryState) matchRows(prev, base, next []libraryRow) []libraryRow {
	rows := slices.Clone(next)
	taken := make([]bool, len(rows))
	used := map[int]bool{}
	claim := func(i, id int) {
		rows[i].ID, taken[i], used[id] = id, true, true
	}
	byURL := func(from []libraryRow) {
		for pass := range 2 {
			for i := range rows {
				if taken[i] {
					continue
				}
				for _, p := range from {
					if used[p.ID] || p.Res.Entry.URL != rows[i].Res.Entry.URL {
						continue
					}
					if pass == 0 && p.lang != rows[i].lang {
						continue
					}
					claim(i, p.ID)
					break
				}
			}
		}
	}
	byURL(prev)
	byURL(base)
	for i := range rows {
		if !taken[i] && i < len(prev) && !used[prev[i].ID] {
			claim(i, prev[i].ID)
		}
	}
	for i := range rows {
		if !taken[i] {
			rows[i].ID = l.nextID
			l.nextID++
		}
		rows[i].sig = entrySig(rows[i].Res)
	}

	return rows
}

// tagRows says what changed from base to rows: an entry new to the listing is
// "added", one whose URL or settings differ "changed", and the notice counts
// them with the entries that went away. The notice is nil when nothing changed.
func tagRows(base, rows []libraryRow) (map[int]string, *LibraryNoticeDTO) {
	before := map[int]libraryRow{}
	for _, r := range base {
		before[r.ID] = r
	}
	tags := map[int]string{}
	var n LibraryNoticeDTO
	kept := map[int]bool{}
	for _, r := range rows {
		kept[r.ID] = true
		old, ok := before[r.ID]
		switch {
		case !ok:
			tags[r.ID] = "added"
			n.Added++
		case old.sig != r.sig:
			tags[r.ID] = "changed"
			n.Changed++
		}
	}
	for _, r := range base {
		if !kept[r.ID] {
			n.Removed++
		}
	}
	if n == (LibraryNoticeDTO{}) {
		return tags, nil
	}

	return tags, &n
}

// entrySig is what a change to an entry is judged by: its URL, its settings as
// the file writes them and its parse error. A resolver error is left out, since
// it follows the defaults, not the entry.
func entrySig(r library.Resolved) string {
	var b strings.Builder
	b.WriteString(r.Entry.URL)
	for _, s := range r.Entry.Settings {
		fmt.Fprintf(&b, "\n%s=%s", s.Key, s.Value)
	}
	if r.Entry.Err != nil {
		fmt.Fprintf(&b, "\n!%s", r.Entry.Err.Reason())
	}

	return b.String()
}

// rawLanguage is the language the file names for a series as written, the
// series' own word before the defaults', "" when neither names one
func rawLanguage(own, defaults []library.Setting) string {
	for _, settings := range [][]library.Setting{own, defaults} {
		for _, s := range settings {
			if s.Key == "language" {
				return s.Value
			}
		}
	}

	return ""
}

// ownsKey is whether settings set key
func ownsKey(settings []library.Setting, key string) bool {
	for _, s := range settings {
		if s.Key == key {
			return true
		}
	}

	return false
}

// valuesOf is the options s gives, with the output folder blanked unless the
// file names one for the defaults or for own
func (l *libraryState) valuesOf(s grabber.Settings, own []library.Setting) OptionsDTO {
	o := optionsOf(s)
	if !l.namesFolder && !ownsKey(own, "output-dir") {
		o.OutputDir = ""
	}

	return o
}

// buildLocked builds the view from the listing, the cache and the read state
func (l *libraryState) buildLocked() LibraryDTO {
	dto := LibraryDTO{
		Path:      l.path,
		Error:     l.fileErr,
		Notice:    l.notice,
		Defaults:  LibraryValuesDTO{Values: l.valuesOf(l.defaults, nil), Volumes: volumesText(l.defaults.Volumes), Own: []string{}},
		OutputDir: l.valuesOf(l.defaults, nil).OutputDir,
		Entries:   []LibraryEntryDTO{},
	}
	if l.doc != nil {
		dto.Exists, dto.Rev, dto.Text = l.doc.Exists(), l.doc.Sum(), l.doc.Text()
	}
	if l.file != nil {
		dto.Defaults.Own = ownOf(l.file.Defaults)
	}

	var cache *library.Cache
	if l.path != "" {
		cache = library.LoadCache(library.CachePath(l.path))
	}
	for _, row := range l.rows {
		dto.Entries = append(dto.Entries, l.entryDTO(row, cache))
	}

	return dto
}

// entryDTO is the window's view of one row
func (l *libraryState) entryDTO(row libraryRow, cache *library.Cache) LibraryEntryDTO {
	e := row.Res.Entry
	dto := LibraryEntryDTO{
		ID:           row.ID,
		URL:          e.URL,
		Host:         hostOf(e.URL),
		Line:         e.Line,
		Values:       l.valuesOf(row.values, e.Settings),
		Volumes:      volumesText(row.values.Volumes),
		ChapterRange: chapterRangeOf(e.Settings),
		Own:          ownOf(e.Settings),
		FileTag:      l.tags[row.ID],
		Invalid:      invalidOf(row.Res),
	}
	dto.Probing, dto.ProbeError, dto.ProbeErrorMsg = l.probes.stateOf(row)
	if c, ok := cache.Get(e.URL, row.lang); ok {
		dto.Title, dto.Chapters, dto.Updated = c.Title, c.Chapters, libraryTime(c.Updated)
		if dto.Title == "" {
			dto.Title = c.SiteTitle
		}
		// a probe's entry has no update behind it yet
		if c.Result != "" {
			dto.Last = &LibraryResultDTO{Result: c.Result, Saved: c.Saved, Failed: c.Failed, Error: c.Error}
		}
		dto.Files = c.Files
		dto.Existing, dto.Locked, dto.Latest, dto.LastSaved = c.Existing, c.Locked, c.Latest, c.LastSaved
	}

	return dto
}

// libraryFileError is err as the window shows a file that can't be read
func libraryFileError(err error) *LibraryFileErrorDTO {
	var fe *library.FileError
	if errors.As(err, &fe) {
		return &LibraryFileErrorDTO{Line: fe.Line, Reason: fe.Err.Error()}
	}

	return &LibraryFileErrorDTO{Reason: err.Error()}
}

// invalidOf says why r can't run, nil when it can. A URL that isn't http or
// https with a host is the window's to name, the rest comes from the resolver.
func invalidOf(r library.Resolved) *LibraryInvalidDTO {
	if r.Err != nil {
		return &LibraryInvalidDTO{Reason: r.Err.Reason(), Key: r.Err.Key, Editable: r.Entry.Err == nil}
	}
	if library.URLProblem(r.Entry.URL) != nil {
		m := msg("library.invalid.notURL", nil)
		return &LibraryInvalidDTO{Reason: m.Text, ReasonMsg: &m, Editable: true}
	}

	return nil
}

// hostOf is the host of s, "" when it has none
func hostOf(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}

	return u.Host
}

// ownOf lists the options the settings set, by their OptionsDTO names
func ownOf(settings []library.Setting) []string {
	own := []string{}
	seen := map[string]bool{}
	add := func(field string) {
		if !seen[field] {
			seen[field] = true
			own = append(own, field)
		}
	}
	for _, s := range settings {
		field, ok := libraryControls[s.Key]
		if !ok {
			continue
		}
		add(field)
		if s.Key == "volumes" && volumesRanges(s.Value) {
			add("volumes")
		}
	}

	return own
}

// chapterRangeOf is the last chapters setting of settings as written, "" when it has none
func chapterRangeOf(settings []library.Setting) string {
	text := ""
	for _, s := range settings {
		if s.Key == "chapters" {
			text = s.Value
		}
	}

	return text
}

// volumesRanges is whether a volumes setting names chapter ranges, rather than
// the spellings for the whole series (auto, parts) or for one file per chapter (no)
func volumesRanges(v string) bool {
	v = strings.TrimSpace(v)
	return v != "" && !strings.EqualFold(v, core.VolumesAuto) && !strings.EqualFold(v, core.VolumesParts) && !core.IsNoVolumes(v)
}

// volumesText is the range text of a resolved volumes setting, "" when it names none
func volumesText(v string) string {
	if volumesRanges(v) {
		return v
	}

	return ""
}

// libraryTime is t as RFC 3339, "" when it's unset
func libraryTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.Format(time.RFC3339)
}

// libraryKeys lists the settings a library file can hold, in library.Keys' order
func libraryKeys() []LibraryKeyDTO {
	keys := make([]LibraryKeyDTO, 0)
	for _, k := range library.Keys() {
		keys = append(keys, LibraryKeyDTO{Name: k.Name, Field: libraryControls[k.Name], Type: k.Type, Default: k.Default, DefaultsOnly: k.DefaultsOnly})
	}

	return keys
}

// Library returns the library as CheckLibrary does. The first good read of a file
// that names no output-dir gives it the app's download folder (nameOutputDir), and
// only that once per launch: a key the user removed stays removed.
func (a *App) Library() LibraryDTO {
	if isMobile() {
		return LibraryDTO{}
	}
	dto, _ := a.ctrl.lib.refresh(false)
	if !dto.Exists || dto.Error != nil || a.libraryNamed.Load() {
		return dto
	}
	if slices.Contains(dto.Defaults.Own, "outputDir") {
		a.libraryNamed.Store(true)
		return dto
	}

	return a.nameOutputDir()
}

// LibraryRun returns the library update in progress, or the last one
func (a *App) LibraryRun() LibraryRunDTO {
	if isMobile() {
		return LibraryRunDTO{}
	}
	return a.ctrl.libraryRunDTO()
}

// LibraryKeys returns the settings a library file can hold
func (a *App) LibraryKeys() []LibraryKeyDTO {
	if isMobile() {
		return []LibraryKeyDTO{}
	}
	return libraryKeys()
}

// ReloadLibrary reads the file and the cache again, whether or not the file
// changed. An error is a file that couldn't be read at all; a broken file is in
// the view. It's refused while a library update runs.
func (a *App) ReloadLibrary() (LibraryDTO, error) {
	if isMobile() {
		return LibraryDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	if a.ctrl.lib.updating() {
		return a.ctrl.lib.snapshot(), uiErr("errors.libraryUpdating", nil, nil)
	}
	return a.ctrl.lib.refresh(true)
}

// CheckLibrary looks at the file and the cache, and reads the file again only
// when it changed on disk. The window calls it when it gets the focus.
func (a *App) CheckLibrary() LibraryDTO {
	if isMobile() {
		return LibraryDTO{}
	}
	dto, _ := a.ctrl.lib.refresh(false)
	return dto
}

// DismissLibraryNotice hides the notice of what changed on disk and clears the
// entries' file tags (see LibraryDTO.Notice)
func (a *App) DismissLibraryNotice() {
	if isMobile() {
		return
	}
	a.ctrl.lib.dismissNotice()
}

// OpenLibraryFile opens the series.yaml in the system's handler for it
func (a *App) OpenLibraryFile() error {
	if isMobile() {
		return uiErr("errors.mobileLibrary", nil, nil)
	}
	path := a.ctrl.lib.path
	if _, err := os.Stat(path); path == "" || err != nil {
		return uiErr("errors.libraryMissing", map[string]any{"path": path}, nil)
	}

	return openPath(path)
}

// OpenLibraryFolder opens the folder the file's defaults write to in the system's
// file manager. It's refused while the file names no folder, so the window should
// also disable the button when outputDir is "".
func (a *App) OpenLibraryFolder() error {
	if isMobile() {
		return uiErr("errors.mobileLibrary", nil, nil)
	}
	dir := a.ctrl.lib.outputDir()
	if dir == "" {
		return uiErr("errors.libraryNoFolder", nil, nil)
	}
	abs, err := folderPath(dir)
	if err != nil {
		return err
	}

	return openPath(abs)
}

// libraryFilesCap is how many files LibraryFiles lists, the rest are counted in More
const libraryFilesCap = 200

// LibraryFileDTO is a file or folder in a series' folder. Size is left out for a
// folder, which has no size to show.
type LibraryFileDTO struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime string `json:"modTime"`
	IsDir   bool   `json:"isDir"`
}

// LibraryFilesDTO is what a series' folder holds, newest first. Shared is set when
// series folders are off: the files are then the output directory's, so none are
// listed. Known is false for a series with no folder yet (never downloaded, or a
// folder the cache names that isn't on disk).
type LibraryFilesDTO struct {
	Files  []LibraryFileDTO `json:"files"`
	More   int              `json:"more"`
	Shared bool             `json:"shared"`
	Known  bool             `json:"known"`
}

// LibraryFiles lists the files in the folder of the library series with id, hidden
// ones left out. A folder that isn't there yet is not known. It's allowed
// during a run, as the folder only changes by it.
func (a *App) LibraryFiles(id int) (LibraryFilesDTO, error) {
	if isMobile() {
		return LibraryFilesDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	out := LibraryFilesDTO{Files: []LibraryFileDTO{}}
	settings, dir, known, err := a.ctrl.lib.seriesDir(id)
	if err != nil {
		return out, err
	}
	if !settings.SeriesFolder {
		out.Shared = true
		return out, nil
	}
	out.Known = known && settings.OutputDir != ""
	if !out.Known {
		return out, nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		// the cache names a folder that was never made (or was removed): nothing is downloaded
		out.Known = false
		return out, nil
	}
	if err != nil {
		return out, err
	}

	var infos []os.FileInfo
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		// a file removed since the listing is left out
		if info, err := e.Info(); err == nil {
			infos = append(infos, info)
		}
	}
	slices.SortFunc(infos, func(x, y os.FileInfo) int {
		if c := y.ModTime().Compare(x.ModTime()); c != 0 {
			return c
		}

		return strings.Compare(x.Name(), y.Name())
	})
	out.More = max(len(infos)-libraryFilesCap, 0)
	for _, info := range infos[:len(infos)-out.More] {
		f := LibraryFileDTO{Name: info.Name(), ModTime: libraryTime(info.ModTime()), IsDir: info.IsDir()}
		if !f.IsDir {
			f.Size = info.Size()
		}
		out.Files = append(out.Files, f)
	}

	return out, nil
}

// OpenLibrarySeriesFolder opens the folder of the library series with id in the
// system's file manager. It's refused when the series has no folder of its own yet
// or series folders are off; the window hides the button then.
func (a *App) OpenLibrarySeriesFolder(id int) error {
	if isMobile() {
		return uiErr("errors.mobileLibrary", nil, nil)
	}
	settings, dir, known, err := a.ctrl.lib.seriesDir(id)
	if err != nil {
		return err
	}
	if !known || settings.OutputDir == "" {
		return uiErr("errors.librarySeriesNoFolder", nil, nil)
	}
	abs, err := folderPath(dir)
	if err != nil {
		return err
	}

	return openPath(abs)
}

// folderPath is dir as an absolute path, or the error when it isn't a folder there
func folderPath(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		return "", uiErr("errors.folderMissing", map[string]any{"path": abs}, nil)
	}

	return abs, nil
}

// libraryOp is a write to the file. It changes d, and finds an entry by its ID in
// rows, the entries as the window lists them, which are in the file's order
type libraryOp func(d *library.Doc, rows []libraryRow) error

// libraryCheck is what a write sets, which the check before it is saved judges:
// key and value are checked on their own. inPlace is set for a write that keeps
// the series' order and count, so each series' problems can be compared one by one.
type libraryCheck struct {
	key, value string
	inPlace    bool
}

// libraryDefault is the built-in value of the setting key, and whether key is one
func libraryDefault(key string) (string, bool) {
	for _, k := range library.Keys() {
		if k.Name == key {
			return k.Default, true
		}
	}

	return "", false
}

// rowIndex is the position in the file of the entry with id
func rowIndex(rows []libraryRow, id int) (int, error) {
	for i, r := range rows {
		if r.ID == id {
			return i, nil
		}
	}

	return 0, uiErr("errors.libraryNoEntry", nil, nil)
}

// libraryErr is err as the window shows it: a file that can't be parsed and a
// series that isn't there are the window's to name, the rest is the Doc's reason
func libraryErr(err error) error {
	switch {
	case errors.Is(err, library.ErrUnreadable):
		return uiErr("errors.libraryUnreadable", nil, err)
	case errors.Is(err, library.ErrNoEntry):
		return uiErr("errors.libraryNoEntry", nil, err)
	}

	return err
}

// libraryProblems is what a file's resolution reports: file is the file-level
// reason, "" for none, and series holds each series' reason by position
type libraryProblems struct {
	file   string
	series []string
}

// problemsOf is what the resolution of f reports (see libraryProblems)
func problemsOf(f *library.File) libraryProblems {
	rs, err := f.Resolve(nil)
	if err != nil {
		var fe *library.FileError
		if errors.As(err, &fe) {
			return libraryProblems{file: fe.Err.Error()}
		}
		return libraryProblems{file: err.Error()}
	}

	p := libraryProblems{series: make([]string, len(rs))}
	for i, r := range rs {
		if r.Err != nil {
			p.series[i] = r.Err.Reason()
		}
	}

	return p
}

// refusedEdit refuses a write whose value is invalid on its own, and an in-place
// write that gives the file or a series a problem it didn't have. Problems
// already there are left alone, so a write that fixes or moves one passes.
func refusedEdit(before, after *library.File, c libraryCheck) error {
	if c.key != "" {
		if err := library.CheckSetting(c.key, c.value); err != nil {
			return err
		}
	}
	if !c.inPlace {
		return nil
	}
	b, a := problemsOf(before), problemsOf(after)
	if b.file == "" && a.file != "" {
		// the defaults stopped resolving, which locks every series
		return errors.New(a.file)
	}
	if b.file != "" || a.file != "" || len(b.series) != len(a.series) {
		return nil
	}
	for i := range a.series {
		if b.series[i] == "" && a.series[i] != "" {
			return errors.New(a.series[i])
		}
	}

	return nil
}

// languageOf is the language the series at index i of f runs with, as far as its
// own settings resolve
func languageOf(f *library.File, i int) string {
	s, _ := f.ResolveSkipping(f.Series[i])
	return s.Language
}

// duplicateAt is whether the series at index i of f has the URL and language of
// another series
func duplicateAt(f *library.File, i int) bool {
	url, lang := strings.TrimSpace(f.Series[i].URL), languageOf(f, i)
	for j := range f.Series {
		if j != i && strings.TrimSpace(f.Series[j].URL) == url && languageOf(f, j) == lang {
			return true
		}
	}

	return false
}

// duplicateErr refuses a write that gives the series at index i another series'
// URL and language. A write that leaves both as they were is let through, so a
// file that already has one can still be edited.
func duplicateErr(before, after *library.File, i int) error {
	if !duplicateAt(after, i) {
		return nil
	}
	if i < len(before.Series) && strings.TrimSpace(before.Series[i].URL) == strings.TrimSpace(after.Series[i].URL) && languageOf(before, i) == languageOf(after, i) {
		return nil
	}

	return uiErr("errors.libraryDuplicate", map[string]any{"url": strings.TrimSpace(after.Series[i].URL)}, nil)
}

// newDuplicateErr refuses a defaults write that makes a series duplicate another
// one's URL and language, which a language default can do to any of them. The
// series that already were duplicates stay as they are.
func newDuplicateErr(before, after *library.File) error {
	if len(before.Series) != len(after.Series) {
		return nil
	}
	for i := range after.Series {
		if duplicateAt(after, i) && !duplicateAt(before, i) {
			return uiErr("errors.libraryDuplicate", map[string]any{"url": strings.TrimSpace(after.Series[i].URL)}, nil)
		}
	}

	return nil
}

// ioReason is the last part of an IO error's message, without the path
func ioReason(err error) string {
	reason := err.Error()
	if i := strings.LastIndex(reason, ": "); i >= 0 {
		reason = reason[i+2:]
	}

	return reason
}

// ioFailed records that the file can't be read or written, so the library shows
// it until a read works, and returns the window's error. The reason is the
// cause's last part, so the path and a temp file's name stay out of the window.
func (l *libraryState) ioFailed(err error) error {
	reason := ioReason(err)
	l.ioErr = true
	l.fileErr = &LibraryFileErrorDTO{Reason: reason}

	return uiErr("errors.librarySaveFailed", map[string]any{"reason": reason}, err)
}

// edit runs op on the file and saves it, for every write the window makes. check
// is what the write sets. It returns the view as it stands after the write, and
// the error when the write was refused.
func (l *libraryState) edit(op libraryOp, check libraryCheck) (LibraryDTO, error) {
	l.mu.Lock()
	before := l.view
	err := l.editLocked(op, check)
	l.view = l.buildLocked()
	changed := !reflect.DeepEqual(before, l.view)
	if changed {
		l.gen++
	}
	view := l.view
	l.mu.Unlock()

	if changed {
		l.notify()
	}

	return view, err
}

// editLocked saves op. The file is as it was last read, so when the save fails
// and the file has changed since, it's read again and op runs on what it holds
// now, once. That covers a change on disk that makes op fail too.
func (l *libraryState) editLocked(op libraryOp, check libraryCheck) error {
	if l.path == "" {
		return uiErr("errors.libraryNoConfig", nil, nil)
	}
	if l.updating() {
		return errLibraryUpdating
	}

	err := l.saveLocked(op, check)
	if err == nil {
		return nil
	}
	changed, cerr := l.changedOnDisk()
	if cerr != nil {
		return l.ioFailed(cerr)
	}
	if !changed {
		return err
	}
	if err := l.readLocked(true); err != nil {
		return l.ioFailed(err)
	}
	err = l.saveLocked(op, check)
	if errors.Is(err, library.ErrChangedOnDisk) {
		return uiErr("errors.libraryChangedAgain", nil, err)
	}

	return err
}

// changedOnDisk is whether the file on disk differs from the one last read
func (l *libraryState) changedOnDisk() (bool, error) {
	if l.doc == nil {
		return false, nil
	}

	return l.doc.Changed()
}

// saveLocked runs op on a copy of the file as last read, refuses what check
// refuses, and saves it. The saved copy becomes the file as read, and the
// listing is rebased on the write, with the listing it started from as prev.
func (l *libraryState) saveLocked(op libraryOp, check libraryCheck) error {
	if l.doc == nil || l.doc.File() == nil {
		return uiErr("errors.libraryUnreadable", nil, nil)
	}

	before := l.doc.File()
	d := l.doc.Clone()
	prev := l.rows
	if err := op(d, prev); err != nil {
		return libraryErr(err)
	}
	if err := refusedEdit(before, d.File(), check); err != nil {
		return err
	}
	if err := d.Save(); err != nil {
		if errors.Is(err, library.ErrChangedOnDisk) {
			return err
		}
		return l.ioFailed(err)
	}
	l.useDocLocked(d, nil)
	l.rebaseLocked(prev)

	return nil
}

// AddLibraryEntry adds url as the last series. The URL is saved as typed
// (trimmed), and one the library has for the same language already is refused.
// A file that doesn't exist yet also gets the app's download folder as output-dir.
func (a *App) AddLibraryEntry(url string) (LibraryDTO, error) {
	if isMobile() {
		return LibraryDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	dto, id, err := a.addEntry(url, grabber.Settings{})
	if err != nil {
		return dto, err
	}
	a.ctrl.queueProbe(id)

	return a.ctrl.lib.snapshot(), nil
}

// addEntry is AddLibraryEntry without its probe: it writes the entry with filters'
// language and scanlator as its own options (see writeFilters) and returns the new
// entry's ID
func (a *App) addEntry(url string, filters grabber.Settings) (LibraryDTO, int, error) {
	url = strings.TrimSpace(url)
	dir := a.libraryFolder()

	dto, err := a.ctrl.lib.edit(func(d *library.Doc, _ []libraryRow) error {
		if url == "" {
			return uiErr("errors.libraryNoURL", nil, nil)
		}
		before := d.File()
		if !d.Exists() && dir != "" {
			if err := d.SetDefault("output-dir", dir); err != nil {
				return libraryErr(err)
			}
		}
		i, err := d.AddEntry(url)
		if err != nil {
			return libraryErr(err)
		}
		if err := writeFilters(d, i, a.ctrl.lib.defaults, filters); err != nil {
			return libraryErr(err)
		}

		return duplicateErr(before, d.File(), i)
	}, libraryCheck{})
	if err != nil || len(dto.Entries) == 0 {
		return dto, -1, err
	}

	// the entry added is the last one
	return dto, dto.Entries[len(dto.Entries)-1].ID, nil
}

// SetLibraryEntryURL sets the URL of the series with id, saved as typed. An empty
// URL removes the series, as RemoveLibraryEntry does.
func (a *App) SetLibraryEntryURL(id int, url string) (LibraryDTO, error) {
	if isMobile() {
		return LibraryDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	url = strings.TrimSpace(url)

	return a.ctrl.editEntry(id, func(d *library.Doc, rows []libraryRow) error {
		i, err := rowIndex(rows, id)
		if err != nil {
			return err
		}
		if url == "" {
			return libraryErr(d.RemoveEntry(i))
		}
		before := d.File()
		if err := d.SetEntryURL(i, url); err != nil {
			return libraryErr(err)
		}

		return duplicateErr(before, d.File(), i)
	}, libraryCheck{})
}

// RemoveLibraryEntry removes the series with id
func (a *App) RemoveLibraryEntry(id int) (LibraryDTO, error) {
	if isMobile() {
		return LibraryDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	return a.ctrl.lib.edit(func(d *library.Doc, rows []libraryRow) error {
		i, err := rowIndex(rows, id)
		if err != nil {
			return err
		}

		return libraryErr(d.RemoveEntry(i))
	}, libraryCheck{})
}

// MoveLibraryEntry moves the series with id so that it ends at position to, a
// 0-based index. A position past either end moves it to that end.
func (a *App) MoveLibraryEntry(id, to int) (LibraryDTO, error) {
	if isMobile() {
		return LibraryDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	return a.ctrl.lib.edit(func(d *library.Doc, rows []libraryRow) error {
		from, err := rowIndex(rows, id)
		if err != nil {
			return err
		}

		return libraryErr(d.MoveEntry(from, min(max(to, 0), len(rows)-1)))
	}, libraryCheck{})
}

// SetLibraryDefault sets key in the file's defaults. A value that is the setting's
// built-in default clears the key instead, except for output-dir, which is always
// written.
func (a *App) SetLibraryDefault(key, value string) (LibraryDTO, error) {
	if isMobile() {
		return LibraryDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	return a.ctrl.lib.edit(func(d *library.Doc, _ []libraryRow) error {
		before := d.File()
		if def, ok := libraryDefault(key); ok && key != "output-dir" && value == def {
			if err := d.ClearDefault(key); err != nil {
				return libraryErr(err)
			}
		} else if err := d.SetDefault(key, value); err != nil {
			return libraryErr(err)
		}

		return newDuplicateErr(before, d.File())
	}, libraryCheck{key: key, value: value, inPlace: true})
}

// ClearLibraryDefault removes key from the file's defaults
func (a *App) ClearLibraryDefault(key string) (LibraryDTO, error) {
	if isMobile() {
		return LibraryDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	return a.ctrl.lib.edit(func(d *library.Doc, _ []libraryRow) error {
		before := d.File()
		if err := d.ClearDefault(key); err != nil {
			return libraryErr(err)
		}

		return newDuplicateErr(before, d.File())
	}, libraryCheck{inPlace: true})
}

// SetLibraryOption sets key to value on the series with id. A value the setting
// refuses on its own is refused, whatever else the series has wrong.
func (a *App) SetLibraryOption(id int, key, value string) (LibraryDTO, error) {
	if isMobile() {
		return LibraryDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	return a.ctrl.editEntry(id, func(d *library.Doc, rows []libraryRow) error {
		i, err := rowIndex(rows, id)
		if err != nil {
			return err
		}
		before := d.File()
		if err := d.SetEntryOption(i, key, value); err != nil {
			return libraryErr(err)
		}

		return duplicateErr(before, d.File(), i)
	}, libraryCheck{key: key, value: value, inPlace: true})
}

// ClearLibraryOption removes key from the series with id
func (a *App) ClearLibraryOption(id int, key string) (LibraryDTO, error) {
	if isMobile() {
		return LibraryDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	return a.ctrl.editEntry(id, func(d *library.Doc, rows []libraryRow) error {
		i, err := rowIndex(rows, id)
		if err != nil {
			return err
		}
		before := d.File()
		if err := d.ClearEntryOption(i, key); err != nil {
			return libraryErr(err)
		}

		return duplicateErr(before, d.File(), i)
	}, libraryCheck{inPlace: true})
}

// ClearLibraryOptions removes from the series with id every setting the
// own-options panel can clear. output-dir stays as it is.
func (a *App) ClearLibraryOptions(id int) (LibraryDTO, error) {
	if isMobile() {
		return LibraryDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	keys := panelKeys()

	return a.ctrl.editEntry(id, func(d *library.Doc, rows []libraryRow) error {
		i, err := rowIndex(rows, id)
		if err != nil {
			return err
		}
		before := d.File()
		if err := d.ClearEntryOption(i, keys...); err != nil {
			return libraryErr(err)
		}

		return duplicateErr(before, d.File(), i)
	}, libraryCheck{inPlace: true})
}

// panelKeys are the controlled settings a series' Reset all clears: every control
// but panelExcluded. The frontend's CLEARABLE mirrors it.
func panelKeys() []string {
	keys := []string{}
	for _, key := range slices.Sorted(maps.Keys(libraryControls)) {
		if !panelExcluded[key] {
			keys = append(keys, key)
		}
	}

	return keys
}

// ChooseLibraryFolder asks for the folder with the native picker and writes it as
// the defaults' output-dir. A cancelled picker changes nothing.
func (a *App) ChooseLibraryFolder(title string) (LibraryDTO, error) {
	if isMobile() {
		return LibraryDTO{}, uiErr("errors.mobileLibrary", nil, nil)
	}
	dto := a.ctrl.lib.snapshot()
	if a.ctrl.lib.updating() {
		return dto, errLibraryUpdating
	}
	current := dto.OutputDir
	if current == "" {
		current = a.ctrl.Settings().OutputDir
	}
	dir, err := a.sink.ChooseDirectory(title, existingDir(current))
	if err != nil || dir == "" {
		return dto, err
	}

	return a.SetLibraryDefault("output-dir", dir)
}

// nameOutputDir writes the app's download folder as the output-dir of a file that
// names none, and logs it. Nothing is logged when it's refused, as while an update runs.
func (a *App) nameOutputDir() LibraryDTO {
	dir := a.libraryFolder()
	if dir == "" {
		return a.ctrl.lib.snapshot()
	}

	named := false
	dto, err := a.ctrl.lib.edit(func(d *library.Doc, _ []libraryRow) error {
		if ownsKey(d.File().Defaults, "output-dir") {
			return nil
		}
		named = true

		return libraryErr(d.SetDefault("output-dir", dir))
	}, libraryCheck{key: "output-dir", value: dir, inPlace: true})
	if err == nil {
		a.libraryNamed.Store(true)
	}
	if err == nil && named {
		a.ctrl.addLog(LogInfo, "series.yaml now names the output folder "+dir)
	}

	return dto
}

// libraryFolder is the app's download folder as an absolute path, "" when it has none
func (a *App) libraryFolder() string {
	dir := a.ctrl.Settings().OutputDir
	if dir == "" {
		return ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}

	return abs
}
