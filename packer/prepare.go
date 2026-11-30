// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"github.com/elboletaire/manga-downloader/downloader"
	"github.com/elboletaire/manga-downloader/grabber"
)

// namePages preserves the preparation callback order for progress renderers.
func namePages(pages []*downloader.File, always, whenSmaller grabber.ConvertFormats, quality int, format string, prepared ...func()) []File {
	named := make([]File, len(pages))
	for i, page := range pages {
		named[i] = preparePage(i, page, always, whenSmaller, quality, format)
		for _, f := range prepared {
			if f != nil {
				f()
			}
		}
	}
	return named
}
