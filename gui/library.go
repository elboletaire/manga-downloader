// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/library"
)

// libraryControls maps each setting of a library file to the window's option it
// is shown as (the OptionsDTO JSON name). volumes is "Pack as" unless it names
// ranges, which also set "volumes" (see ownOf).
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
}

// libraryExtraKeys are the settings with no control: the window lists them as
// the file writes them and keeps them
var libraryExtraKeys = []string{"retry", "concurrency", "concurrency-pages"}

// LibraryDTO is the library the window shows: the series.yaml, its entries and
// what the cache knows of each. Path is "" when there's no config folder.
type LibraryDTO struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	// Rev is the file's sha256 as it was read, which a write checks against
	Rev string `json:"rev"`
	// Error is set when the file can't be read or resolved; the entries are then
	// the last ones that could be, and the window locks them
	Error *LibraryFileErrorDTO `json:"error"`
	// Notice is what changed on disk since the window last dismissed it, null when nothing did
	Notice    *LibraryNoticeDTO `json:"notice"`
	Defaults  LibraryValuesDTO  `json:"defaults"`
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

// LibraryNoticeDTO counts what changed in the file since the window last looked
type LibraryNoticeDTO struct {
	Added   int `json:"added"`
	Changed int `json:"changed"`
	Removed int `json:"removed"`
}

// LibraryValuesDTO is a set of settings: the defaults of the file, which every
// entry takes. Values are the options the settings give, Own the options the
// file sets, and Extra the settings with no control.
type LibraryValuesDTO struct {
	Values OptionsDTO   `json:"values"`
	Own    []string     `json:"own"`
	Extra  []SettingDTO `json:"extra"`
}

// SettingDTO is a setting the window has no control for, as the file writes it
type SettingDTO struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Line  int    `json:"line"`
}

// LibraryEntryDTO is one series of the file. ID is the window's, kept across
// reloads; Volumes is the range text of the entry's volumes, "" for "auto" or
// "parts" or none. FileTag is "added" or "changed" after a change on disk.
type LibraryEntryDTO struct {
	ID   int    `json:"id"`
	URL  string `json:"url"`
	Host string `json:"host"`
	Line int    `json:"line"`
	// Title, Chapters and Updated are what the cache knows of the series in its language
	Title      string             `json:"title"`
	Chapters   int                `json:"chapters"`
	Updated    string             `json:"updated"`
	Last       *LibraryResultDTO  `json:"last"`
	Values     OptionsDTO         `json:"values"`
	Volumes    string             `json:"volumes"`
	Own        []string           `json:"own"`
	Extra      []SettingDTO       `json:"extra"`
	Invalid    *LibraryInvalidDTO `json:"invalid"`
	Probing    bool               `json:"probing"`
	ProbeError string             `json:"probeError"`
	FileTag    string             `json:"fileTag"`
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

// LibraryRunDTO is the library update in progress, or the last one. Its
// libraryRun event is not sent yet: the update is still to come.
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
	Reason      string   `json:"reason"`
	ReasonMsg   *Message `json:"reasonMsg,omitempty"`
	NeedsPerson bool     `json:"needsPerson"`
}

// LibrarySummaryDTO is the outcome of a finished library update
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

// libraryState is the library the window shows: the series.yaml as it was last
// read, its entries with the IDs the window knows them by, and the view built
// from them and the cache. Its file and cache IO happen under mu, which is taken
// before the controller's mu, never after.
type libraryState struct {
	mu sync.Mutex
	// path is the series.yaml, "" when there's no config folder, so no library
	path string
	// notify tells the window the view changed; it's called without mu held
	notify func()
	// doc is the file as it was last read, nil before the first read
	doc *library.Doc
	// file and rows are the last listing that parsed and resolved. The view
	// keeps them while the file is broken.
	file *library.File
	rows []libraryRow
	// defaults are the settings the file's defaults give, before any entry
	defaults grabber.Settings
	nextID   int
	// tags are each entry's FileTag, notice what the last change on disk did
	tags   map[int]string
	notice *LibraryNoticeDTO
	// fileErr is why the file can't be read or resolved now, nil when it can
	fileErr *LibraryFileErrorDTO
	loaded  bool
	// view is the DTO as last built, gen counts its changes
	view LibraryDTO
	gen  uint64
}

// libraryRow is an entry of the listing: its ID, what the file resolves it to,
// and sig, what a change to the entry is judged by
type libraryRow struct {
	ID  int
	Res library.Resolved
	sig string
}

// newLibraryState returns an empty library that tells the window through notify.
// Its defaults are the flags' own, which a file with no defaults runs with.
func newLibraryState(notify func()) *libraryState {
	defaults, _ := (&library.File{}).DefaultSettings()
	return &libraryState{notify: notify, defaults: defaults, tags: map[int]string{}}
}

// refresh reads the file again when reread is set or it changed on disk, then
// the cache, and rebuilds the view. The window is told only when the view changed.
// The view is returned as it stands, with the error of a failed read.
func (l *libraryState) refresh(reread bool) (LibraryDTO, error) {
	l.mu.Lock()
	before := l.view
	var err error
	if l.path != "" {
		err = l.readLocked(reread)
	}
	l.loaded = true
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

// isLoaded reports whether the library has been read at least once
func (l *libraryState) isLoaded() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.loaded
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

// dismissNotice hides the notice of what changed on disk
func (l *libraryState) dismissNotice() {
	l.mu.Lock()
	if l.notice == nil {
		l.mu.Unlock()
		return
	}
	l.notice = nil
	l.view.Notice = nil
	l.gen++
	l.mu.Unlock()
	l.notify()
}

// outputDir is the folder the file's defaults write to
func (l *libraryState) outputDir() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.defaults.OutputDir
}

// readLocked reads the file when it's new (reread forces it), keeping the last
// listing when the file is broken. A read error that isn't a broken file is returned.
func (l *libraryState) readLocked(reread bool) error {
	if !reread && l.doc != nil {
		if changed, err := l.doc.Changed(); err == nil && !changed {
			return nil
		}
	}
	doc, err := library.LoadDoc(l.path)
	if doc == nil {
		l.fileErr = &LibraryFileErrorDTO{Reason: err.Error()}
		return err
	}
	l.doc = doc
	if err == nil {
		err = l.listLocked(doc.File())
	}
	l.fileErr = nil
	if err != nil {
		l.fileErr = libraryFileError(err)
	}

	return nil
}

// listLocked takes f as the listing when its defaults and entries resolve. The
// entries keep their IDs, and once there was a listing, the changes are tagged
// and counted as a notice.
func (l *libraryState) listLocked(f *library.File) error {
	defaults, err := f.DefaultSettings()
	if err != nil {
		return err
	}
	resolved, err := f.Resolve(nil)
	if err != nil {
		return err
	}
	rows := l.matchRows(l.rows, resolved)
	if l.file != nil {
		l.tags, l.notice = tagRows(l.rows, rows)
	}
	l.file, l.rows, l.defaults = f, rows, defaults

	return nil
}

// matchRows gives each resolved entry the ID it had: that of the entry of prev
// with its URL, else of the one at its position, else a new one. An ID is given
// to one entry only.
func (l *libraryState) matchRows(prev []libraryRow, resolved []library.Resolved) []libraryRow {
	rows := make([]libraryRow, len(resolved))
	taken := make([]bool, len(resolved))
	claimed := make([]bool, len(prev))
	for i, r := range resolved {
		for j, p := range prev {
			if !claimed[j] && p.Res.Entry.URL == r.Entry.URL {
				rows[i].ID = p.ID
				claimed[j], taken[i] = true, true
				break
			}
		}
	}
	for i := range resolved {
		if !taken[i] && i < len(prev) && !claimed[i] {
			rows[i].ID = prev[i].ID
			claimed[i], taken[i] = true, true
		}
	}
	for i, r := range resolved {
		if !taken[i] {
			rows[i].ID = l.nextID
			l.nextID++
		}
		rows[i].Res = r
		rows[i].sig = entrySig(r)
	}

	return rows
}

// tagRows says what changed from prev to next: an entry new to the listing is
// "added", one whose URL or settings differ "changed", and the notice counts
// them with the entries that went away. The notice is nil when nothing changed.
func tagRows(prev, next []libraryRow) (map[int]string, *LibraryNoticeDTO) {
	before := map[int]libraryRow{}
	for _, r := range prev {
		before[r.ID] = r
	}
	tags := map[int]string{}
	var n LibraryNoticeDTO
	kept := map[int]bool{}
	for _, r := range next {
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
	for _, r := range prev {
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
// the file writes them, and why it can't run
func entrySig(r library.Resolved) string {
	var b strings.Builder
	b.WriteString(r.Entry.URL)
	for _, s := range r.Entry.Settings {
		fmt.Fprintf(&b, "\n%s=%s", s.Key, s.Value)
	}
	if r.Err != nil {
		fmt.Fprintf(&b, "\n!%s", r.Err.Reason())
	}

	return b.String()
}

// buildLocked builds the view from the listing, the cache and the read state
func (l *libraryState) buildLocked() LibraryDTO {
	dto := LibraryDTO{
		Path:      l.path,
		Error:     l.fileErr,
		Notice:    l.notice,
		OutputDir: l.defaults.OutputDir,
		Defaults:  LibraryValuesDTO{Values: optionsOf(l.defaults), Own: []string{}, Extra: []SettingDTO{}},
		Entries:   []LibraryEntryDTO{},
	}
	if l.doc != nil {
		dto.Exists, dto.Rev, dto.Text = l.doc.Exists(), l.doc.Sum(), l.doc.Text()
	}
	if l.file != nil {
		dto.Defaults.Own = ownOf(l.file.Defaults)
		dto.Defaults.Extra = extraOf(l.file.Defaults)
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

// entryDTO is the window's view of one row: the settings it runs with, or the
// defaults for one that can't run, and what the cache knows of it
func (l *libraryState) entryDTO(row libraryRow, cache *library.Cache) LibraryEntryDTO {
	e := row.Res.Entry
	dto := LibraryEntryDTO{
		ID:      row.ID,
		URL:     e.URL,
		Host:    hostOf(e.URL),
		Line:    e.Line,
		Values:  optionsOf(l.defaults),
		Own:     ownOf(e.Settings),
		Extra:   extraOf(e.Settings),
		FileTag: l.tags[row.ID],
		Invalid: invalidOf(row.Res),
	}
	if row.Res.Err == nil {
		s := row.Res.Settings
		dto.Values = optionsOf(s)
		dto.Volumes = volumesText(s.Volumes)
		if c, ok := cache.Get(e.URL, s.Language); ok {
			dto.Title, dto.Chapters, dto.Updated = c.Title, c.Chapters, libraryTime(c.Updated)
			if dto.Title == "" {
				dto.Title = c.SiteTitle
			}
			dto.Last = &LibraryResultDTO{Result: c.Result, Saved: c.Saved, Failed: c.Failed, Error: c.Error}
		}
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
	if !validURL(r.Entry.URL) {
		m := msg("library.invalid.notURL", nil)
		return &LibraryInvalidDTO{Reason: m.Text, ReasonMsg: &m, Editable: true}
	}

	return nil
}

// validURL is whether s is an http or https address with a host
func validURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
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

// extraOf lists the settings that have no control, as the file writes them
func extraOf(settings []library.Setting) []SettingDTO {
	extra := []SettingDTO{}
	for _, s := range settings {
		if slices.Contains(libraryExtraKeys, s.Key) {
			extra = append(extra, SettingDTO{Key: s.Key, Value: s.Value, Line: s.Line})
		}
	}

	return extra
}

// volumesRanges is whether a volumes setting names chapter ranges, rather than
// the spellings for the whole series (auto, parts) or for one file per chapter (no)
func volumesRanges(v string) bool {
	v = strings.TrimSpace(v)
	return v != "" && !strings.EqualFold(v, core.VolumesAuto) && !strings.EqualFold(v, core.VolumesParts) && !core.IsNoVolumes(v)
}

// volumesText is the Volumes box's text for a resolved volumes setting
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

// Library returns the library the window shows. It reads the file and the cache
// the first time; after that CheckLibrary and ReloadLibrary look again.
func (a *App) Library() LibraryDTO {
	// The output-dir rule (writing output-dir into the file the first time the
	// view opens) is the write side's, and nothing is written here.
	if !a.ctrl.lib.isLoaded() {
		dto, _ := a.ctrl.lib.refresh(false)
		return dto
	}

	return a.ctrl.lib.snapshot()
}

// LibraryRun returns the library update in progress, or the last one. Updates
// don't exist yet, so it's empty.
func (a *App) LibraryRun() LibraryRunDTO {
	return LibraryRunDTO{}
}

// LibraryKeys returns the settings a library file can hold
func (a *App) LibraryKeys() []LibraryKeyDTO {
	return libraryKeys()
}

// ReloadLibrary reads the file and the cache again, whether or not the file
// changed. An error is a file that couldn't be read at all; a broken file is in the view.
func (a *App) ReloadLibrary() (LibraryDTO, error) {
	return a.ctrl.lib.refresh(true)
}

// CheckLibrary looks at the file and the cache, and reads the file again only
// when it changed on disk. The window calls it when it gets the focus.
func (a *App) CheckLibrary() LibraryDTO {
	dto, _ := a.ctrl.lib.refresh(false)
	return dto
}

// DismissLibraryNotice hides the notice of what changed on disk
func (a *App) DismissLibraryNotice() {
	a.ctrl.lib.dismissNotice()
}

// OpenLibraryFile opens the series.yaml in the system's handler for it
func (a *App) OpenLibraryFile() error {
	path := a.ctrl.lib.path
	if _, err := os.Stat(path); path == "" || err != nil {
		return uiErr("errors.libraryMissing", map[string]any{"path": path}, nil)
	}

	return openPath(path)
}

// OpenLibraryFolder opens the folder the file's defaults write to in the system's file manager
func (a *App) OpenLibraryFolder() error {
	abs, err := folderPath(a.ctrl.lib.outputDir())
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
