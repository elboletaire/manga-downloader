// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/notice"
	"github.com/elboletaire/manga-downloader/packer"
)

// OptionsDTO are the options the window exposes. The frontend edits them and
// gui.json stores them, so the JSON names are part of the saved file.
type OptionsDTO struct {
	OutputDir        string `json:"outputDir"`
	Format           string `json:"format"`
	ReadingDirection string `json:"readingDirection"`
	PackAs           string `json:"packAs"`
	Language         string `json:"language"`
	Scanlator        string `json:"scanlator"`
	ConvertImages    string `json:"convertImages"`
	JPEGQuality      int    `json:"jpegQuality"`
	Concurrency      int    `json:"concurrency"`
	ConcurrencyPages int    `json:"concurrencyPages"`
	Retry            int    `json:"retry"`
	Compress         bool   `json:"compress"`
	SkipPages        string `json:"skipPages"`
	SeriesFolder     bool   `json:"seriesFolder"`
	SkipExisting     bool   `json:"skipExisting"`
	FilenameTemplate string `json:"filenameTemplate"`
	BrowserVisible   bool   `json:"browserVisible"`
}

// PrefsDTO are the app-only preferences, which the CLI has no flag for, so they
// stay out of grabber.Settings. gui.json stores them next to OptionsDTO.
type PrefsDTO struct {
	// UILanguage is the window's language: "" follows the system, else en, es, ca or ja
	UILanguage string `json:"uiLanguage,omitempty"`
	// CheckUpdates is whether the app checks for a newer release at startup
	CheckUpdates bool `json:"checkUpdates"`
	// SimpleStart is whether the window opens on the bare URL box, until a load starts
	SimpleStart bool `json:"simpleStart"`
	// StartOnLibrary is whether a fresh launch opens on the Library view; it turns
	// SimpleStart off, as the simple view hides the Series | Library switch
	StartOnLibrary bool `json:"startOnLibrary"`
}

// optionsVersion is the version of the saved options: 1 means convertImages
// knows svg, so an older file's AVIF-only choice gains it once on load
const optionsVersion = 1

// guiFile is what gui.json holds: the options and the preferences, flat
type guiFile struct {
	OptionsDTO
	PrefsDTO
	OptionsVersion int `json:"optionsVersion"`
}

// defaultPrefs are the preferences of a first run, and of any key gui.json leaves out
func defaultPrefs() PrefsDTO {
	return PrefsDTO{CheckUpdates: true, SimpleStart: true}
}

// validUILanguage reports whether lang is one the window is translated into, or
// "" for the system's
func validUILanguage(lang string) bool {
	switch lang {
	case "", "en", "es", "ca", "ja":
		return true
	}

	return false
}

// How the chapters are packed: the window's "Pack as" choice
const (
	// PackChapters is one file per chapter
	PackChapters = "chapters"
	// PackParts is one file per chapter, its parts merged (--volumes parts)
	PackParts = "parts"
	// PackVolumes is one file per volume (--volumes)
	PackVolumes = "volumes"
	// PackBundle is one file for everything (--bundle)
	PackBundle = "bundle"
)

// packAsOf returns the "Pack as" choice the settings amount to
func packAsOf(s grabber.Settings) string {
	switch {
	case s.Bundle:
		return PackBundle
	case s.Volumes == core.VolumesParts:
		return PackParts
	case s.Volumes != "":
		return PackVolumes
	}
	return PackChapters
}

// applyPackAs sets the settings for a "Pack as" choice. Volumes keeps the
// volumes the settings already have; the Volumes box replaces them at Start,
// so "auto" only stands for the choice until then.
func applyPackAs(s *grabber.Settings, packAs string) {
	// a phone doesn't offer one file, so a saved one packs chapters
	if packAs == PackBundle && isMobile() {
		packAs = PackChapters
	}
	switch packAs {
	case PackBundle:
		s.Bundle, s.Volumes = true, ""
	case PackParts:
		s.Bundle, s.Volumes = false, core.VolumesParts
	case PackVolumes:
		s.Bundle = false
		if s.Volumes == "" || s.Volumes == core.VolumesParts {
			s.Volumes = core.VolumesAuto
		}
	default:
		s.Bundle, s.Volumes = false, ""
	}
}

// The CLI's defaults and hard limits for --concurrency, --concurrency-pages and
// --retry (cmd/root.go, grabber.Site's settings)
const (
	DefaultChapterConcurrency = 5
	MaxChapterConcurrency     = 5
	DefaultPageConcurrency    = 10
	MaxPageConcurrency        = 10
	DefaultRetry              = 3
	MaxRetry                  = 3
)

// The phone's defaults for the two concurrency counts: the same maximums, fewer
// downloads at once
const (
	mobileChapterConcurrency = 2
	mobilePageConcurrency    = 4
)

// defaultChapterConcurrency is the chapter concurrency a first run starts from
func defaultChapterConcurrency() int {
	if isMobile() {
		return mobileChapterConcurrency
	}

	return DefaultChapterConcurrency
}

// defaultPageConcurrency is the page concurrency a first run starts from
func defaultPageConcurrency() int {
	if isMobile() {
		return mobilePageConcurrency
	}

	return DefaultPageConcurrency
}

// defaultFormat is the output format a first run starts from. Apple Books reads
// EPUB but not CBZ, so an iPhone or iPad starts with EPUB.
func defaultFormat() string {
	if platformName() == "ios" {
		return packer.FormatEPUB
	}

	return packer.FormatCBZ
}

// convertImagesDefault is the --convert-images a first run starts from. A phone
// starts with none: its AVIF decoder runs interpreted there, which is too slow.
func convertImagesDefault() string {
	if isMobile() {
		return "none"
	}

	return grabber.ConvertImagesDefault
}

// savedCount returns a saved count when it's within [low, high], and def
// otherwise, with a warning naming the CLI flag
func savedCount(flag string, value, low, high, def int) int {
	if value < low || value > high {
		notice.Warn("ignoring the saved %s %d, using %d", flag, value, def)
		return def
	}

	return value
}

// defaultSettings are the settings the CLI starts from, with the output
// directory the GUI picks for a first run
func defaultSettings() *grabber.Settings {
	return &grabber.Settings{
		MaxConcurrency:   grabber.MaxConcurrency{Chapters: uint8(defaultChapterConcurrency()), Pages: uint8(defaultPageConcurrency())},
		Retry:            DefaultRetry,
		Format:           defaultFormat(),
		ReadingDirection: packer.ReadingDirectionRTL,
		ConvertImages:    convertImagesDefault(),
		JPEGQuality:      grabber.JPEGQualityDefault,
		FilenameTemplate: packer.FilenameTemplateDefault,
		OutputDir:        defaultOutputDir(),
	}
}

// defaultOutputDir is the Downloads folder when there is one, the home folder
// otherwise, and the working directory as a last resort. A phone has its own
// (mobileOutputDir).
func defaultOutputDir() string {
	if isMobile() {
		return mobileOutputDir()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "./"
	}
	downloads := filepath.Join(home, "Downloads")
	if info, err := os.Stat(downloads); err == nil && info.IsDir() {
		return downloads
	}
	return home
}

// mobileOutputDir is where a phone's downloads go: the shared Download folder on
// Android, where the user finds them in the file manager, and the app's Documents
// folder on iOS, the only place the app may write to (its home is its container)
func mobileOutputDir() string {
	if platformName() == "ios" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "./"
		}

		return filepath.Join(home, "Documents")
	}

	return filepath.Join(androidStorageRoots()[0], "Download", "Manga Downloader")
}

// androidStorageRoots are the paths the shared storage is reachable at, the
// first being $EXTERNAL_STORAGE when set. The others are the same storage under
// the paths Android also mounts it at.
func androidStorageRoots() []string {
	root := os.Getenv("EXTERNAL_STORAGE")
	if root == "" {
		root = "/storage/emulated/0"
	}

	roots := []string{root}
	for _, alias := range []string{"/storage/emulated/0", "/sdcard"} {
		if !slices.Contains(roots, alias) {
			roots = append(roots, alias)
		}
	}

	return roots
}

// optionsOf returns the options the window shows for s
func optionsOf(s grabber.Settings) OptionsDTO {
	return OptionsDTO{
		OutputDir:        s.OutputDir,
		Format:           s.Format,
		ReadingDirection: s.ReadingDirection,
		PackAs:           packAsOf(s),
		Language:         s.Language,
		Scanlator:        s.Scanlator,
		ConvertImages:    s.ConvertImages,
		JPEGQuality:      s.JPEGQuality,
		Concurrency:      int(s.MaxConcurrency.Chapters),
		ConcurrencyPages: int(s.MaxConcurrency.Pages),
		Retry:            int(s.Retry),
		Compress:         s.Compress,
		SkipPages:        s.SkipPages,
		SeriesFolder:     s.SeriesFolder,
		SkipExisting:     s.SkipExisting,
		FilenameTemplate: s.FilenameTemplate,
		BrowserVisible:   s.BrowserVisible,
	}
}

// applyOptions writes the window's options into s. Everything else in s is
// left alone, and so is a concurrency or retry count outside the CLI's limits
// (the window refuses those before they're sent), as a 0 concurrency would
// never start a download.
func applyOptions(s *grabber.Settings, o OptionsDTO) {
	// a phone's output folder is fixed (mobileOutputDir), so a saved or sent one is ignored
	if !isMobile() {
		s.OutputDir = o.OutputDir
	}
	s.Format = o.Format
	s.ReadingDirection = o.ReadingDirection
	applyPackAs(s, o.PackAs)
	s.Language = o.Language
	s.Scanlator = o.Scanlator
	s.ConvertImages = o.ConvertImages
	s.JPEGQuality = o.JPEGQuality
	if o.Concurrency >= 1 && o.Concurrency <= MaxChapterConcurrency {
		s.MaxConcurrency.Chapters = uint8(o.Concurrency)
	}
	if o.ConcurrencyPages >= 1 && o.ConcurrencyPages <= MaxPageConcurrency {
		s.MaxConcurrency.Pages = uint8(o.ConcurrencyPages)
	}
	if o.Retry >= 0 && o.Retry <= MaxRetry {
		s.Retry = uint8(o.Retry)
	}
	s.Compress = o.Compress
	s.SkipPages = o.SkipPages
	s.SeriesFolder = o.SeriesFolder
	s.SkipExisting = o.SkipExisting
	s.FilenameTemplate = o.FilenameTemplate
	s.BrowserVisible = o.BrowserVisible
}

// guiConfigPath is where the options are saved, next to the Manga Plus secret
func guiConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("could not find a user config dir for the saved options: %w", err)
	}

	return filepath.Join(dir, "manga-downloader", "gui.json"), nil
}

// loadOptions overlays the options saved at path on s. A missing file keeps s
// as it is; keys missing from the file keep their current value; a file that
// doesn't parse is an error and leaves s untouched.
func loadOptions(path string, s *grabber.Settings) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	o := optionsOf(*s)
	if err := json.Unmarshal(data, &o); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	// files from before "Pack as" saved the bundle switch on its own, and files
	// from before optionsVersion lack it (see the svg migration below)
	var legacy struct {
		Bundle         *bool   `json:"bundle"`
		PackAs         *string `json:"packAs"`
		OptionsVersion int     `json:"optionsVersion"`
	}
	_ = json.Unmarshal(data, &legacy)
	if legacy.PackAs == nil && legacy.Bundle != nil {
		o.PackAs = PackChapters
		if *legacy.Bundle {
			o.PackAs = PackBundle
		}
	}
	switch o.PackAs {
	case PackChapters, PackParts, PackVolumes, PackBundle:
	default:
		notice.Warn("ignoring the saved pack-as %q, using %q", o.PackAs, PackChapters)
		o.PackAs = PackChapters
	}
	o.FilenameTemplate = packer.MigrateFilenameTemplate(o.FilenameTemplate)
	// an unknown format would only fail at Start, so fall back to the default now
	o.Format = strings.ToLower(strings.TrimSpace(o.Format))
	switch o.Format {
	case packer.FormatCBZ, packer.FormatCBR, packer.FormatRaw, packer.FormatEPUB, packer.FormatPDF:
	default:
		notice.Warn("ignoring the saved format %q, using %q", o.Format, defaultFormat())
		o.Format = defaultFormat()
	}
	// the same normalisation core.Validate applies at Start, so a saved "RTL" is kept
	o.ReadingDirection = packer.NormalizeReadingDirection(o.ReadingDirection)
	switch o.ReadingDirection {
	case packer.ReadingDirectionRTL, packer.ReadingDirectionLTR:
	default:
		notice.Warn("ignoring the saved reading-direction %q, using %q", o.ReadingDirection, packer.ReadingDirectionRTL)
		o.ReadingDirection = packer.ReadingDirectionRTL
	}
	// a value the parser rejects would only fail at Start, once a series is
	// loaded, so fall back to the default now and say so
	if _, err := grabber.ParseConvertFormats(o.ConvertImages); err != nil {
		notice.Warn("ignoring the saved convert-images %q, using %q: %v", o.ConvertImages, convertImagesDefault(), err)
		o.ConvertImages = convertImagesDefault()
	}
	// before optionsVersion SVG pages were always flattened, so an older choice
	// gains svg once; "none" and empty stay as they are
	if formats, _ := grabber.ParseConvertFormats(o.ConvertImages); legacy.OptionsVersion < optionsVersion && len(formats) > 0 && !formats.Has(grabber.ConvertSVG) {
		o.ConvertImages = strings.TrimSpace(o.ConvertImages) + "," + grabber.ConvertSVG
	}
	// the range core.Validate enforces at Start, so a saved 0 falls back now
	if o.JPEGQuality < 1 || o.JPEGQuality > 100 {
		notice.Warn("ignoring the saved jpeg-quality %d, using %d", o.JPEGQuality, grabber.JPEGQualityDefault)
		o.JPEGQuality = grabber.JPEGQualityDefault
	}
	// the CLI's limits (--concurrency, --concurrency-pages, --retry), so a
	// hand-edited value never reaches a download
	o.Concurrency = savedCount("concurrency", o.Concurrency, 1, MaxChapterConcurrency, defaultChapterConcurrency())
	o.ConcurrencyPages = savedCount("concurrency-pages", o.ConcurrencyPages, 1, MaxPageConcurrency, defaultPageConcurrency())
	o.Retry = savedCount("retry", o.Retry, 0, MaxRetry, DefaultRetry)
	applyOptions(s, o)

	return nil
}

// loadPrefs reads the preferences saved at path. Keys missing from the file
// keep their defaults; a file that doesn't parse gives the defaults, which
// loadOptions reports.
func loadPrefs(path string) PrefsDTO {
	p := defaultPrefs()
	data, err := os.ReadFile(path)
	if err != nil {
		return p
	}
	f := guiFile{PrefsDTO: p}
	if err := json.Unmarshal(data, &f); err != nil {
		return p
	}
	p = f.PrefsDTO
	if !validUILanguage(p.UILanguage) {
		notice.Warn("ignoring the saved ui-language %q, following the system", p.UILanguage)
		p.UILanguage = ""
	}
	// a phone has no Library to open on
	if isMobile() {
		p.StartOnLibrary = false
	}
	// a hand-edited file with both on opens on the Library, as the switch would have it
	if p.StartOnLibrary {
		p.SimpleStart = false
	}

	return p
}

// saveOptions writes the options and the preferences to path, replacing the file
// in one step so a crash mid-write can't leave a truncated file behind. The file
// is private to the user, like the Manga Plus secret.
func saveOptions(path string, o OptionsDTO, p PrefsDTO) error {
	data, err := json.MarshalIndent(guiFile{OptionsDTO: o, PrefsDTO: p, OptionsVersion: optionsVersion}, "", "  ")
	if err != nil {
		return err
	}

	return writeFileAtomic(path, append(data, '\n'))
}

// writeFileAtomic writes data to path (0600, its folder 0700) through a
// temporary file, so a crash never leaves half a file
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed

	if _, err := tmp.Write(data); err != nil {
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
	if err := os.Chmod(tmp.Name(), 0600); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), path)
}

// disableUpdateCheck turns the update check off in the gui.json at path and
// keeps everything else saved. The Windows installer runs it from its privacy
// page. A file that doesn't parse is an error and is left as it is.
func disableUpdateCheck(path string) error {
	s := defaultSettings()
	if err := loadOptions(path, s); err != nil {
		return err
	}
	p := loadPrefs(path)
	p.CheckUpdates = false

	return saveOptions(path, optionsOf(*s), p)
}
