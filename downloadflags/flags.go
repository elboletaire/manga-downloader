// Copyright (C) 2023-2026 Òscar Casajuana Alonso

// Package downloadflags registers the download command's flags on a flag
// set, bound to a grabber.Settings. The download command registers them on
// its own flags, and the library (series.yaml, #502) on a set of its own,
// so the file's keys are these flags, read by the same parsers: a flag added
// here is a key of the file too. --version isn't here, since it isn't a
// download setting.
package downloadflags

import (
	"github.com/spf13/pflag"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
)

// Add registers the download flags but --output-dir on fs, bound to s's
// fields; registering sets those fields to the flags' defaults
func Add(fs *pflag.FlagSet, s *grabber.Settings) {
	fs.BoolVarP(&s.Bundle, "bundle", "b", false, "bundle all specified chapters into a single file")
	fs.Uint8VarP(&s.MaxConcurrency.Chapters, "concurrency", "c", 5, "number of concurrent chapter downloads, hard-limited to 5")
	fs.Uint8VarP(&s.MaxConcurrency.Pages, "concurrency-pages", "C", 10, "number of concurrent page downloads, hard-limited to 10")
	fs.StringVarP(&s.Language, "language", "l", "", `only download the specified language ("all" downloads every language, on sites listing several)`)
	fs.StringVarP(&s.Scanlator, "scanlator", "s", "", `only download the releases of the specified scanlation group, for sites hosting several groups' versions of the same chapters (the default, and "all", keep every group's)`)
	fs.StringVarP(&s.FilenameTemplate, "filename-template", "t", packer.FilenameTemplateDefault, "template for the resulting filename: {{.Series}}, {{.Number}}, {{.Title}}, {{.SiteTitle}}, {{.Group}}, {{.Volume}} and {{.Version}}; {{pad .Number 4}} zero-pads a number")
	fs.StringVarP(&s.Format, "format", "f", packer.FormatCBZ, "output format: cbz, cbr, raw (a folder with the images), epub or pdf")
	fs.StringVar(&s.ReadingDirection, "reading-direction", packer.ReadingDirectionRTL, `reading direction for epub (page turns) and pdf (two-page spreads): "rtl" for manga, "ltr" for western comics`)
	fs.StringVar(&s.ConvertImages, "convert-images", grabber.ConvertImagesDefault, `comma-separated source image formats to convert to jpeg for e-reader compatibility: "avif", "webp" or "none"`)
	fs.BoolVar(&s.Compress, "compress", false, "re-encode pages (all but gif) to jpeg when that's smaller, keeping the original otherwise; jpeg pages only shrink at a lower --jpeg-quality")
	fs.IntVar(&s.JPEGQuality, "jpeg-quality", grabber.JPEGQualityDefault, "quality (1-100) of the jpeg pages made by --convert-images and --compress")
	fs.StringVar(&s.Volumes, "volumes", "", `pack one file per volume: "auto" uses the site's volumes, "parts" packs the parts of a chapter into one file named after it, or give chapter ranges, one group per volume ("1-7/8-16"), "N:" giving a group's number ("16:112-114"); chapters outside every volume are packed on their own`)
	fs.BoolVar(&s.BrowserVisible, "browser-visible", false, "always show the browser window; rarely needed, as it opens on its own for sites that need it")
	fs.Uint8VarP(&s.Retry, "retry", "r", 1, "number of retries for failed page downloads, hard-limited to 3 (0 disables retrying)")
	// no shorthand on purpose: a long flag takes the next argument verbatim as
	// its value (pflag never looks for a leading "-" there), so `--skip-pages
	// -1` works just like `--skip-pages=-1`. A shorthand wouldn't: "-S-1"
	// would have to be spelled that way, with no space
	fs.StringVar(&s.SkipPages, "skip-pages", "", `pages to exclude from every chapter, as a range ("2", "2,5-7"); negative positions count from the end of each chapter, so "-1" is its last page`)
	fs.BoolVar(&s.SeriesFolder, "series-folder", false, "save each series into a folder named after it inside the output directory, created when missing; later runs of the series reuse it")
	fs.BoolVar(&s.SkipExisting, "skip-existing", false, "skip the chapters, volumes and bundles whose file is already in the output directory, without fetching them; nothing is deleted or overwritten, so to download a broken file again, delete it first")
}

// AddOutputDir registers --output-dir on fs, bound to s.OutputDir. It's
// apart from Add because the download command makes it persistent, so the
// version command doesn't refuse the -o that Docker's entrypoint passes.
func AddOutputDir(fs *pflag.FlagSet, s *grabber.Settings) {
	fs.StringVarP(&s.OutputDir, "output-dir", "o", "./", "output directory for the downloaded files")
}
