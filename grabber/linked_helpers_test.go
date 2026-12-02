// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

// listedAt returns the ID of the chapter site's link names in chapters, "" when none
func listedAt(site Site, chapters Filterables) string {
	idx, _ := LinkedIndex(site, chapters)
	if idx < 0 {
		return ""
	}
	return chapters[idx].(interface{ GetID() string }).GetID()
}
