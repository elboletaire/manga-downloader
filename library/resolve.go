// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"errors"
	"fmt"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/ranges"
)

// Resolve is the settings entry e downloads with (see Settings), checked as
// the download command checks its flags, and its --skip-pages: every
// chapter, and the files already there always skipped (#502: a library
// update never downloads a file again), so skip-existing: false is refused.
func (f *File) Resolve(base grabber.Settings, over func(*grabber.Settings), e Entry) (grabber.Settings, []ranges.Range, error) {
	s, err := f.Settings(base, over, e)
	if err != nil {
		return s, nil, err
	}
	if !s.SkipExisting {
		return s, nil, &Problem{Code: "skipExisting", Key: "skip-existing", text: "skip-existing: false: a library update always skips the files already there; take the key out"}
	}
	s.Range = "all"
	skip, err := core.Validate(&s)
	if err != nil {
		var serr *core.SettingError
		if errors.As(err, &serr) {
			return s, nil, fmt.Errorf("%s %q: %w", serr.Setting, serr.Value, serr.Err)
		}
		return s, nil, err
	}

	return s, skip, nil
}
