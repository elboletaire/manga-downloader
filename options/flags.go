// Copyright (C) 2023-2026 Òscar Casajuana Alonso

// Package options declares the download flags on any flag set, so the same
// names, defaults and usage serve every command that downloads
package options

import (
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
	"github.com/spf13/pflag"
)

// Flags returns a flag set declaring the download flags, bound to s
func Flags(s *grabber.Settings) *pflag.FlagSet {
	fs := pflag.NewFlagSet("download", pflag.ContinueOnError)
	fs.BoolVarP(&s.Bundle, "bundle", "b", false, "bundle all specified chapters into a single file")
	fs.Uint8VarP(&s.MaxConcurrency.Chapters, "concurrency", "c", 5, "number of concurrent chapter downloads, hard-limited to 5")
	fs.Uint8VarP(&s.MaxConcurrency.Pages, "concurrency-pages", "C", 10, "number of concurrent page downloads, hard-limited to 10")
	fs.StringVarP(&s.Language, "language", "l", "", `only download the specified language ("all" downloads every language, on sites listing several)`)
	fs.StringVarP(&s.Scanlator, "scanlator", "s", "", `only download the releases of the specified scanlation group, for sites hosting several groups' versions of the same chapters (the default, and "all", keep every group's)`)
	fs.StringVarP(&s.FilenameTemplate, "filename-template", "t", packer.FilenameTemplateDefault, "template for the resulting filename: {{.Series}}, {{.Number}}, {{.Title}}, {{.SiteTitle}}, {{.Group}}, {{.Volume}} and {{.Version}}; {{pad .Number 4}} zero-pads a number")
	fs.StringVarP(&s.Format, "format", "f", packer.FormatCBZ, "output format: cbz, cbr, raw (a folder with the images), epub or pdf")
	fs.StringVar(&s.ReadingDirection, "reading-direction", packer.ReadingDirectionRTL, `reading direction for epub (page turns) and pdf (two-page spreads): "rtl" for manga, "ltr" for western comics`)
	fs.StringVar(&s.ConvertImages, "convert-images", grabber.ConvertImagesDefault, `comma-separated source image formats to convert to jpeg for e-reader compatibility: "avif", "webp", "svg" or "none"`)
	fs.BoolVar(&s.Compress, "compress", false, "re-encode JPEG, PNG, WebP and AVIF pages to JPEG when that's smaller, keeping the original otherwise; JPEG pages only shrink at a lower --jpeg-quality")
	fs.IntVar(&s.JPEGQuality, "jpeg-quality", grabber.JPEGQualityDefault, "quality (1-100) of the jpeg pages made by --convert-images and --compress")
	fs.StringVar(&s.Volumes, "volumes", "", `pack one file per volume: "auto" uses the site's volumes, "parts" packs the parts of a chapter into one file named after it, or give chapter ranges, one group per volume ("1-7/8-16"), "N:" giving a group's number ("16:112-114"); chapters outside every volume are packed on their own. "no" (also "none", "off", "false") packs one file per chapter, as leaving the flag out does`)
	fs.BoolVar(&s.BrowserVisible, "browser-visible", false, "always show the browser window; rarely needed, as it opens on its own for sites that need it")
	fs.Uint8VarP(&s.Retry, "retry", "r", 3, "number of retries for failed page downloads, hard-limited to 3 (0 disables retrying)")
	// no shorthand on purpose: a long flag takes "-1" verbatim as its value,
	// a shorthand wouldn't (see "Page skipping" in AGENTS.md)
	fs.StringVar(&s.SkipPages, "skip-pages", "", `pages to exclude from every chapter, as a range ("2", "2,5-7"); negative positions count from the end of each chapter, so "-1" is its last page`)
	fs.BoolVar(&s.SkipExisting, "skip-existing", false, "skip the chapters, volumes and bundles whose file is already in the output directory, without fetching them; nothing is deleted or overwritten, so to download a broken file again, delete it first")
	fs.BoolVar(&s.SeriesFolder, "series-folder", false, "save each series into a folder named after it inside the output directory, created when missing; later runs of the series reuse it")
	return fs
}

// AddOutputDir declares -o/--output-dir on fs, bound to s.OutputDir
func AddOutputDir(fs *pflag.FlagSet, s *grabber.Settings) {
	fs.StringVarP(&s.OutputDir, "output-dir", "o", "./", "output directory for the downloaded files")
}
