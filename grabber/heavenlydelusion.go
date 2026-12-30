// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

const heavenlyDelusionDomain = "heavenly-delusion.com"

// HeavenlyDelusion is a grabber for heavenly-delusion.com, a single-manga
// WordPress blog running the "Toivo Lite" theme. Chapter enumeration uses the
// XML sitemap (see SitemapSeries) rather than the homepage widget, which only
// lists 10 chapters.
type HeavenlyDelusion struct {
	SitemapSeries
}

// heavenlyDelusionSite reads the Toivo Lite entry content; tag archives under
// /tag/ match the chapter slug regex, so only /manga/ paths count as chapters.
var heavenlyDelusionSite = SitemapSite{
	TitleSelector: "h1.entry-title",
	ChapterPath:   "/manga/",
	Pages:         toivoLiteEntryContentPages,
}

// NewHeavenlyDelusion returns a new HeavenlyDelusion grabber.
func NewHeavenlyDelusion(g *Grabber) *HeavenlyDelusion {
	return &HeavenlyDelusion{SitemapSeries{Grabber: g, site: heavenlyDelusionSite}}
}

// Test returns true if the URL is a heavenly-delusion.com URL (host check, no fetch).
func (h *HeavenlyDelusion) Test() (bool, error) {
	return hostMatchesDomain(h.URL, heavenlyDelusionDomain), nil
}
