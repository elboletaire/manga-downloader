# manga downloader website

The project site, published to GitHub Pages at <https://mangadownloader.cat/> by
[`.github/workflows/pages.yaml`](../.github/workflows/pages.yaml) once a
release's build workflows succeed, so the site only shows what's released. A
manual run (dispatched from `master`, the only branch the Pages environment
deploys from) covers urgent fixes, and the daily stats refresh rebuilds the
latest release, or the manual deploy when it's newer: the build writes its
commit to `build-sha.txt`, which the refresh reads from the live site, so a
dispatch stays up until the next release replaces it.

One static page per language (English at `/en/`, Spanish at `/es/`, Catalan at `/ca/`, Japanese at `/ja/`; `/` redirects to the visitor's, see [Languages](#languages)): Vite and TypeScript, no UI framework. Everything is in
the built HTML, so it works and indexes without JavaScript; the script only
picks the right download for the visitor's OS, filters the sites list, opens the
header's menus on narrow screens and adds copy buttons. The page text is translated at build time with i18next.

## Develop

```bash
pnpm install
pnpm dev       # http://localhost:5173/manga-downloader/ (English; also serves /en/, /es/, /ca/ and /ja/)
pnpm test      # vitest
pnpm build     # typecheck + build to dist/
pnpm preview   # serve dist/
```

## Where things come from

- **Supported sites**: parsed at build time from the `## Supported sites`
  section of the repo's [`README.md`](../README.md) (`build/sites.ts`, wired in
  by the `site-data` plugin in `vite.config.ts`), so the list never drifts.
  The section is a table (`Site | Notes | Last verified`); rows marked `\*` get
  the "browser" tag, and the last-verified state becomes a small line under each item
  (`sites.verified.*` in the locales; the date is formatted per language at build
  time, and `—` rows read "not checked"). Its test
  checks the parsed count against the README's "Show all N supported sites" line.
  A note that says NSFW in any form gets `data-nsfw`, which the "Hide sites
  marked NSFW" box reads; the filter's per-site rule is `matchSite` (`src/sites.ts`).
- **Download button**: `src/release.ts` (pure, tested) detects the OS and
  matches it against the assets of the latest GitHub release. If the API fails
  or the release has no matching desktop app file, it links to the releases
  page. Without a detectable OS it offers the desktop app downloads section, as
  it does on Android while the release has no APK.
- **Download stats**: fetched at build time from the GitHub releases API (all
  releases, checksums and the Android certificate excluded) and Docker Hub by
  `build/stats.ts` (pure, tested). The stats appear in the hero and on each
  platform card. A failed fetch hides them instead of breaking the build. A
  daily schedule in `.github/workflows/pages.yaml` refreshes them. Skip the
  fetch offline with `STATS=off pnpm dev`.
- **AltStore source**: `build/altstore.ts` (pure, tested) turns the published releases
  that ship an IPA (`manga-downloader-ios-<tag>.ipa`) into `altstore.json`, served at
  `/altstore.json` for AltStore and SideStore, with the app icon as `altstore-icon.png`.
  It uses the releases the stats fetched; with no IPA yet the source lists no apps, so
  the file still exists. Its privacy strings come from `gui/build/ios/Info.plist`, which
  has to match the IPA, or AltStore refuses it. `REQUIRE_RELEASES=1` fails the build when
  the releases can't be fetched; `pages.yaml` sets it, so the site never goes out without
  its source.
  The same build also writes `altstore-pal.json`, the AltStore PAL source: one app with a
  `marketplaceID`, listing the published releases whose notarized package (ADP) is complete:
  `manifest.json`, `signature`, and a `<publicId>.ipa` asset for every variant and delta the
  manifest lists, with at least one variant, matching its tag. PAL and Classic
  refuse each other's file, so the two stay apart. `PAL_SOURCE_REPO=owner/name` builds only
  that file from another repository's releases, for the rehearsal.
- **Latest release**: the build also embeds the latest GitHub release (skipping
  drafts and pre-releases) so the download button works even when the browser's
  API request hits the rate limit. The browser fetches it again to show a newer
  release if one was published since the build.
- **Brand assets**: copied from the approved brand kit into `src/assets/brand/`
  and `public/` (favicons). Don't redraw them.
- **Sonor banner**: the wide and narrow light/dark WebPs in `src/assets/sonor/` (and
  `../assets/sonor/` for the README) come from the Sonor repo's promo-strip build, one set
  per language (`sonor-promo-{wide,narrow}-<lang>-{light,dark}.webp`). Don't edit them by
  hand: change the copy in that build and render all four languages again.
- **Manuals**: `docs/cli.md` and `docs/app.md` render to English pages at `/docs/cli/`
  and `/docs/app/` (`build/docs.ts`, wired in by the `site-data` plugin). Links between
  them point to the pages, other repo files to GitHub, and the screenshots and demo GIFs
  are copied to `docs/media/` from the checkout, so they match the release built. Their
  titles and descriptions live in `MANUALS`; they're not translated and not in `hreflang`.
  The privacy policy is the exception: `docs/privacy.md` (English) and `docs/privacy.{es,ca,ja}.md`
  render at `/en/privacy/`, `/es/privacy/`, `/ca/privacy/` and `/ja/privacy/`, each with its own `lang`
  (the header and footer stay English, marked `lang="en"`) and links to the other three above the text.
  The home page's footer links to the page of its language (`footer.privacy`), and the manuals' to the English one.
- **Social cards**: each language's `og:image`, `twitter:image` and JSON-LD image
  point to its own card (`%OG_IMAGE%`, from `ogImage` in `LANG_INFO`). English is
  `public/opengraph.png`; es, ca and ja are `public/opengraph-<lang>.png`. All four are
  committed and rendered offline by `build/opengraph.mjs` from the brand's master SVG
  (minus its tagline and chips, which the script sets as text from `build/opengraph/card.html`,
  `chips.json` and each locale's `meta.socialTitle`), so the English card's chips can differ
  from the master's. Regenerate after changing one with
  `node build/opengraph.mjs` (default: en es ca ja; `--out DIR` to compare). It needs Chromium (`CHROME` env var,
  default `chromium`; on macOS the path of Chrome's binary inside its `.app`), and ImageMagick
  for the 256-colour PNG. Open every card afterwards: four chips must end before the right
  edge (the Japanese ones are the widest). Each card's `imageAlt` quotes its tagline, so
  update that with the locale.
- **Terminal GIFs**: copied from the repo's `assets/demos/` into the gitignored
  `src/assets/demos/` by the `site-demos` plugin in `vite.config.ts`, so Vite
  fingerprints them like the screenshots. The Pages build checks out the latest
  release, so a re-recorded GIF goes live with the next release (or a manual run),
  not when it lands on `master`. Each GIF has a `-light` twin (`download-light.gif`),
  shown in light mode; the plain GIF is the dark one, shown when the theme is dark.

## Theme

The page follows the OS (`prefers-color-scheme`) unless a visitor picks Light
or Dark in the switch, shown in the desktop app section and the footer (hidden
without JavaScript). The choice is kept in `localStorage` (`md:theme`) and sets
`data-theme` on `<html>`, which the colour tokens in `src/styles.css` honour
both ways. An inline script in `<head>` (`themeScript` in `src/theme.ts`)
applies it before first paint, and `main.ts` rewrites the `media` of the
light/dark `<picture>` sources and `theme-color` metas so images follow the
choice too.

Known limitation: with a forced theme opposite to the OS, the browser's preload
scanner may fetch the OS variant of the header logo and hero mark too (two small
extra requests, no visible flash measured).

## Screenshots

The desktop app section shows its captures from `src/assets/screenshots/`,
each in a light and a dark version. A `<picture>` swaps the dark ones in with
`prefers-color-scheme` (or the theme switch), and Vite fingerprints them into `dist`. WebP only, which
every browser the site cares about reads, so there are no PNG fallbacks.

- `app-overview` is the full window (`02-loaded-{light,dark}.png`), at 1000 and
  1600 px wide: the hero.
- `language-selector`, `chapter-list`, `volumes`, `parts`, `finished-run` and `skip-existing` are crops of the
  2000 px lossless captures in `tools/screenshots/out/en/` (not committed; the
  English WebPs of the README and `docs/` in [`assets/screenshots/`](../assets/screenshots/)
  come from the same captures), at 600 and 1000 px wide.
  They are cut to the part that matters, so they stay readable at the
  ~500 px they are shown at. `language-selector` keeps the window's rounded
  corners; the others are cut to the panel's own 1 px border box and radius
  (24 px on the original), so no window background shows around them. Each
  gets a soft shadow on a transparent margin of 56 px.
- `mobile` is the two phones of the showcase's last item, at 600 and 1000 px wide.
  It isn't a crop: `tools/screenshots/mobile/capture.mjs --install` writes it,
  each language's included (see "Phone picture" in
  [`tools/screenshots/README.md`](../tools/screenshots/README.md)).

The files are converted offline and committed, so the build needs no image tools.
The crop script is [`build/crop-screenshots.sh`](build/crop-screenshots.sh). The
geometry is `WxH+X+Y` on the 2000x1390 original, with the window's top-left at
(85,56), so `03-language-selector-*.png` crops to `740x960+85+56`, the
left-hand part of the window with the Language dropdown open, stopping short of
the range box. The
panel crops start on the panel's border (`finished-run` at x=1203, the Activity
panel's left edge, so no edge of the list shows in it). The numbers assume the
340 px sidebar at the 915 px capture width:

| Crop                | Original                                | Geometry            |
| ------------------- | --------------------------------------- | ------------------- |
| `language-selector` | `03-language-selector-{light,dark}.png` | `740x960+85+56`     |
| `chapter-list`      | `04-downloading-{light,dark}.png`       | `1062x787+117+405`  |
| `volumes`           | `07-volumes-{light,dark}.png`           | `1062x787+117+405`  |
| `parts`             | `08-parts-{light,dark}.png`             | `1062x787+117+405`  |
| `finished-run`      | `05-done-{light,dark}.png`              | `680x787+1203+405`  |
| `skip-existing`     | `14-skip-existing-{light,dark}.png`     | `680x787+1203+405`  |
| `library-list`      | `15-library-{light,dark}.png`           | `1062x834+117+358`  |
| `library-update`    | `17-library-updating-{light,dark}.png`  | `680x834+1203+358`  |

The two Library crops (the list, and the Activity panel during an update) start higher
than the others, as the Library view has no source bar under its header. Their geometry
was measured on the app's mock in a browser, before the shots were first taken: check it
on the real captures at that retake. Their figures in `index.html` are `data-optional`:
`dropMissingShots` (`build/screenshots.ts`) leaves out a figure whose English WebP isn't
in `src/assets/screenshots/`, and the section's text then fills the row, so the Library
section works before and after the retake. Once the WebPs are committed the figures show
with no other change.

To regenerate from the originals, run it with the captures' folder (made by
`tools/screenshots/capture-all.sh`, on macOS) and an output folder, from `website/`:

```bash
build/crop-screenshots.sh ../tools/screenshots/out/en src/assets/screenshots
```

A crop whose original isn't in the folder is skipped with a notice, so a single retaken
shot can be cropped alone (see `tools/screenshots/README.md`). A run that crops nothing
fails, as an empty or wrong folder would, unless it's given `--allow-empty`, which the
capture script passes for a partial retake (a shot without a crop, such as the Options one).

The shadow widens each derivative beyond the crop plus its 56 px margin, so the
`<img>` sizes in `index.html` come from the output, not from the geometry.

Each translated app language has its own set in `src/assets/screenshots/<lang>/`
(`es`, `ca`; `ja` has none yet), made by `tools/screenshots/capture-all.sh --install` from
`tools/screenshots/out/<lang>/`. The es, ca and ja pages use a file from there when it
exists, and the English one for any image that doesn't (so ja shows English
screenshots until its set is taken), so the site never shows
a missing image. The crop geometry above assumes the panels sit where they do
in English; a translated label that changes a panel's size needs its crop checked.

The hero (`app-overview`) is not cropped. Its WebP derivatives come from
`tools/screenshots/out/en/02-loaded-{light,dark}.png` with ImageMagick:

```bash
magick IN.png -filter Lanczos -resize 1600x -strip -define webp:method=6 -quality 85 OUT-1600.webp
```

Repeat with `1000x` for the smaller width.

Each crop is resized with ImageMagick to 1000 and 600 px wide, converted with
`-define webp:method=6 -quality 85`, and stripped of metadata. The `<img>`
`width` and `height` are the largest derivative's size, so the layout doesn't shift. Every
screenshot is `loading="lazy"`: none of them is above the fold at 1440×900, and
the hero text is the LCP element.

## Languages

Strings live in `locales/{en,es,ca,ja}.json` (i18next JSON v4: nested keys, `_one`/`_other` plurals, `{{var}}`). The same format will be used by the GUI's react-i18next and by Weblate.

`index.html` is the template. `{{t:key}}` inserts HTML, `{{a:key}}` attribute-escaped text, `{{j:key}}` JSON-escaped text, and an optional `:sites|others|browsers` picks the plural count.

The `site-data` plugin renders it with i18next at build time. `en/`, `es/`, `ca/` and `ja/` `index.html` are stubs it replaces. `/` is built from the template itself, as a second copy of the English page.

Asset URLs in the template must be root-absolute (`/src/...`).

Strings that scripts write live under `runtime` and are embedded as JSON (`#i18n-runtime`). `src/i18n.ts` formats them without i18next.

In production `/` is never served: the `manga-downloader-lang` Worker (see [`worker/README.md`](../worker/README.md#language-redirect-manga-downloader-lang)) answers it with a 302 to `/<lang>/`, the language the visitor picked before, else the first published one in `Accept-Language`, else English. Only `/` redirects, so every language URL stays put for search engines. Without the Worker (the `github.io` build, `pnpm dev`, the Cloudflare proxy turned off) `/` shows the English page.

A click in the header's switcher saves that language in the `md_lang` cookie (`langCookie` in `src/lang.ts`: one year, `Path=/`, `SameSite=Lax`, `Secure`), which the Worker reads. Only a language the visitor chose is stored, never a detected one, so it falls under the ePrivacy exemption for user-chosen preferences and the site needs no cookie banner.

The header's language switcher is a pill of the four languages; at 480 px and below it becomes a `<details>` menu with the same links (`build/switcher.ts`), so it works without JavaScript, and `main.ts` only closes it on Escape, an outside click or focus leaving it.

The build also emits `404.html` (no script, `noindex`, the site's stylesheet) for GitHub Pages to serve on missing paths.

Each page gets `hreflang` alternates (plus `x-default` pointing to `/en/`), `og:locale` and its alternates, and its own canonical URL. The `/` copy's canonical, `og:url` and JSON-LD `url` are `/en/`. `sitemap.xml` lists the four language pages, not `/`.

Tests check that every locale has en's keys, placeholders and tags.

Japanese uses Murecho (body) and M PLUS Rounded 1c (headings), imported from
`@fontsource` by `src/japanese-fonts.css`. The site-data plugin links that file on
the ja page only, through the `<!-- fonts:ja -->` placeholder in `index.html`, so the
other pages never load those font files. Their stacks are set under `:root:lang(ja)` in
`styles.css`. Only the weight 700 of M PLUS Rounded 1c is shipped: headings asking for 600 get it.

The supported-sites notes are translated part by part: each comma-separated part found in `sites.notes` is replaced, and names like "former asuratoon.com" pass through. The site filter matches both the English and the translated note.

The download statistics in the hero section (numbers and labels like "downloads", "Docker pulls") live under `stats.*` in each locale file. The compact numbers (`11K+`) stay in that notation across all languages, even though `Intl.NumberFormat('compact')` would produce language-specific text like "11 mil"; see `build/stats.ts`.

To add a language: add it to `LANGS`/`LANG_INFO`, and create `locales/xx.json` and an `xx/index.html` stub. The Worker imports `LANGS` from `src/lang.ts`, and the worker workflows watch that file, so the merge redeploys it with the new language.

## Another domain

`BASE_PATH` (default `/`) and `SITE_URL` (default
`https://mangadownloader.cat/`) set the base path, the
canonical and social URLs, `robots.txt` and `sitemap.xml`. SITE_URL also drives the per-language canonicals and hreflang links. For a custom domain,
set `SITE_URL=https://example.com/` in the workflow; without one, the
project site needs `BASE_PATH=/manga-downloader/` and
`SITE_URL=https://elboletaire.github.io/manga-downloader/`.
The language Worker's route is `mangadownloader.cat/*` only, so on any other domain `/` is plain English.
