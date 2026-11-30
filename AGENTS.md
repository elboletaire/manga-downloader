# AGENTS.md

Guidance for coding agents working in this repository.

## Project

Go CLI (cobra) that downloads manga chapters from supported websites and packs them into CBZ, CBR, EPUB or PDF files, plus a Wails desktop app in `gui/` (see the `gui` skill). Module: `github.com/elboletaire/manga-downloader`, targeting Go 1.26 (the `go` directive in `go.mod` and `gui/go.mod` is the minimum, 1.26.0; every workflow builds with the newest 1.26 patch through `go-version: "1.26"` and `check-latest`).

## On-demand guides

These guides are not loaded with every session. Open the file when the task matches; agents that load skills by name can use the skill instead.

- **Sites and grabbers** (adding, fixing or investigating a site (new or supported), smoke-test failures, Cloudflare/browser problems): the `grabbers` skill, `.agents/skills/grabbers/SKILL.md`.
- **Desktop app** (`gui/`: Go backend, React frontend, bindings, packaging, theme, options): the `gui` skill, `.agents/skills/gui/SKILL.md`.
- **Release assets** (retaking the README and website screenshots and demo GIFs before a release; macOS only): the `pre-release` skill, `.agents/skills/pre-release/SKILL.md`.

## Commands

```bash
make install            # go mod download
make build              # clean + test + build unix binary (injects version via ldflags)
make build/all          # unix + windows binaries
make build/demo         # the VHS tapes' binary, served from demo/series (demo tag, see demo/README.md)
make test/demo          # the demo build's tests
make build/gui/windows  # the release's GUI build (also /linux, /darwin; options in the makefile)
make test/gui           # the GUI's vet, race tests and frontend tests
make check/website      # the website's tests, then its build, as CI runs them
make test/worker        # the update-check Worker's tests and typecheck, as worker-test.yaml runs them
make verify-cbz         # checks the CBZs in the directory hold images (FILES="a.cbz" to pick)
make smoke              # one rotation of the smoke targets, as smoke.yaml runs them (TARGETS="a b" to pick)
GOOS=windows GOARCH=386 make build/release   # one release binary, built as release.yaml does
make test               # go test -v ./... (uses richgo if installed)
go test ./ranges -run TestParse   # run a single test
make clean              # remove built binaries and *.cbz, *.cbr, *.epub and *.pdf files
```

Unit test coverage is thin; real verification is the makefile smoke targets, which download from live sites — run them selectively. `make grabber` runs everything, `make grabber/html` all `PlainHTML` sites, `make grabber/<site>` just one; check the archives with `tools/verify-cbz`, since a run can succeed with empty or junk CBZs. Sites that 403 outside Japan sit in `SMOKE_JAPAN`, which `smoke.yaml`'s `smoke-japan` job checks on a self-hosted runner, through its Tokyo proxy (gluetun), never on the hosted rotation.

The makefile is tracked lowercase; on macOS `git add` needs the lowercase name. macOS also has no `timeout`.

Releases: the version lives only in the git tag (the makefile injects the short sha, the release workflow also injects `git describe`). There's no CHANGELOG and no hardcoded version. **`release.yaml` triggers on a *published GitHub Release*, not on a tag push** — pushing a tag alone releases nothing. The macOS app and the CLI's darwin archives (the `darwin` job in `release.yaml`, on a macOS runner) are signed and notarized from the `MACOS_CERT_P12`, `MACOS_CERT_PASSWORD`, `ASC_KEY_P8`, `ASC_KEY_ID` and `ASC_ISSUER_ID` secrets, and without them a release fails in this repository.

From v23.0.0 the tags stay `vX.Y.Z` but the numbers mean: major for new CLI/GUI features (v24.0.0, …), minor for new sites or grabbers (including a site added through an existing grabber, like `PlainHTML`), patch for fixes. The module path has no `/vN` suffix on purpose, so `go install …@latest` stays on v1.x and isn't supported.

- **User docs**: the README is the landing page (features, installation, a quick start of each program and the sites table); the manuals are `docs/cli.md` (every flag, the options table, environment variables) and `docs/app.md` (the app walkthrough, settings). A new option is documented in both guides, and reaches the README's Features list or quick start only when it's a headline. The release archives ship `README.md` and `docs/`.
- **Website**: `website/` is the GitHub Pages site (Vite + TS, pnpm, deployed by `pages.yaml`). Its supported-sites list is parsed from this README's "Supported sites" section at build time, so keep that table's `| [domain](url) \* | notes | last verified |` row format and the "Show all N" count in sync. The "Last verified" column holds a date, `❌ failing since <date> (checked <date>)` or `—` (never checked; a new site starts with the date of its verified download, from `make site-status`): `tools/site-status` rewrites only that column from smoke results, run by the last job of `smoke.yaml` (which commits the README) and by hand with `make site-status TARGETS="toonily"` for the browser sites CI can't run. It maps a smoke target to its row by the host of its first URL, and reports unmapped targets and rows (CI `::warning::`s); a row with no smoke target keeps `—` until one exists. The job commits through the GraphQL `createCommitOnBranch` (master requires signed commits), and the website shows the new dates at the next daily Pages run. It's published in English, Spanish, Catalan and Japanese: page text lives in `website/locales/*.json` (i18next format, rendered at build time), so add or change a string in all four files. See `website/README.md`.
- **Homebrew**: `packaging/homebrew/tap/` holds the formula (`manga-downloader`, CLI) and cask (`manga-downloader-app`, desktop app; `Casks/manga-downloader.rb` is its deprecated old-name alias) for `elboletaire/homebrew-tap`. Each published release runs a `homebrew` job in `release.yaml` and `release-gui.yaml`, which copies them into the tap and sets the version and sha256s with `scripts/update-homebrew.sh`. Both jobs share one concurrency group. Keep the asset names in those files in step with the release workflows. See `packaging/homebrew/README.md`.
- **Update-check Worker**: `worker/` is a Cloudflare Worker (`manga-downloader-updates`, pnpm, vitest with the Workers plugin) serving `GET /v1/latest` for the apps' update check, with a monthly-salted hash per IP and no logs. `worker-deploy.yaml` deploys it from master after `make test/worker`; the first deploy is by hand. See `worker/README.md`.

## Commits

Every commit is authored by the person running you, with their own `user.name` and `user.email`: never set an AI as the author, and never add a `Co-authored-by` trailer for one. Use Conventional Commits. `master` takes only signed commits, which squash merges get from GitHub. Fix a pull request in place (new commits, or a rebase and force-push), never by opening a new one. See `CONTRIBUTING.md`.

## Architecture

The download flow lives in `core` (`core/download.go`, `Series.Download`), UI-agnostic so the CLI and the GUI share it. `cmd/root.go` (`Run`) is the CLI shell around it: it parses flags and renders the `core.Events` through `cmd/progress.go`.

The steps:

1. `grabber.NewSite(url, settings)` → `IdentifySite()` calls `Test()` on each registered grabber (`grabber/site.go`), matching by domain or by fetching the URL. **Order matters**: domain-matching grabbers first, then the platforms' `...ByMarkup` testers (TanStack, RSC comic, Manganelo, Toivo Lite, PizzaReader, Meowing, MangaHub, Luascans), then `PlainHTML`, then the remaining fetch-testing ones. The markup testers share one page GET per `IdentifySite` (`identifyPage`, see the grabbers skill). After all grabbers decline, `PlainHTML` gets a final chance via `resolveSeriesURL()`, and only then `WordPressCategory` and `Blogger` are tried by markup (themesia chapter pages are WordPress posts too).
2. The matched `Site` fetches title and chapters; the range argument (`ranges.Parse`, `1-10,12,15-20`) filters them.
3. Each fetched chapter is passed through `Chapter.SkipPages` (`--skip-pages`, see below) before anything is downloaded, inside `core.Download`.
4. Each chapter's page list is fetched after `Events.Fetching` (renderers show the row as "fetching pages" until `Started`; `--bundle`'s totals pre-pass doesn't emit it). Chapters download concurrently (`downloader.FetchChapter`), bounded by `--concurrency` (max 5) and `--concurrency-pages` (max 10). Pages are plain GETs with a Referer. Then `core.Download` fails a chapter whose pages are one repeated image (`pagecheck`, shared with `tools/verify-cbz`, one rule), so a host's placeholder is never packed.
5. `packer` writes CBZ, CBR, EPUB, PDF or raw output (`PackSingle`, or `PackBundle` with `--bundle`), named via a text/template (`--filename-template`, `packer/filename.go`; `{{.Title}}` is `grabber.ChapterLabel`, `{{.SiteTitle}}` the site's title alone); duplicate names get a `v{{.Version}}` suffix. Both paths go through `namePages` (`packer/pack.go`), which sniffs each page's format to name it `000.jpg`, `001.png`, … and transcodes per `--convert-images`.

**Chapter URL resolution**: both series and chapter links are accepted; see the grabbers skill for the full pattern. A grabber implementing `grabber.Linker` also names the volume a volume link points at (`core.Series.Linked`), which the CLI downloads when no range is given and the app selects; a chapter link is always treated as its series.

**Design every feature for both the CLI and the desktop app.** They're meant to stay (almost) 1:1: a new option or behaviour lands in `core` where possible, then gets a flag in `cmd/` *and* a control in `gui/` (see the `gui` skill), with the same name, default and semantics, in the same change. The deliberate exception is that the app selects chapters from a list (with a range box that takes the same `1-10,12` syntax) instead of a positional range argument — so don't treat "the CLI already has it" as done, and say so explicitly when a feature is intentionally one-sided.

### Volumes (`--volumes`)

One file per volume, between the per-chapter default and `--bundle`. `core/volumes.go` groups the chapters (`GroupVolumes`): `auto` by `grabber.VolumeOf` (the listing's `Chapter.Volume`, 0 = unknown, filled only by grabbers whose listing already says: mangadex, mangalib, mangaball, bigsolo, sacachispa, guya, fansubscat, comicwalker, PizzaReader, MangaHub's "Vol.N" titles, the mangahere family's `v98/c1195` URLs (mangahere, fanfox, mangatown), Madara's "Volume N" wrappers in `tcb`, `PlainHTML` rows that put a whole volume before their chapter ("Vol.2 Chapter 15") or name only a volume (sushiscan's "Volume 18"), and `PlainHTML` volume headers (`SiteSelector.VolumeHeader`); a new API grabber decodes it with `grabber.jsonVolume`, as mangaball, bigsolo, sacachispa and guya do, so a mistyped field never fails a listing), or by `ranges.ParseVolumes` groups (`"1-7/8-16"`, `/`-separated so it never clashes with `ranges.Parse`, volume N = Nth group, overlaps refused). A group can name its number (`"16:112-114"`, whole numbers only, as `Chapter.Volume` is an `int`); unnamed groups count on from the previous one, a number given twice is refused, and `core.SiteVolumes` names a volume only at a gap so the contiguous case stays `"1-7/8-16"`. `ranges/testdata/volumes.json` holds cases both the Go tests and `volumes.test.ts` run. Chapters outside every volume are packed one file each, never dropped.

A site that serves a whole volume as one release (mangafire's volume links) lists it with `grabber.LabelVolume` ("Volume 3 - Title", `grabber.IsVolume`), so names and messages never read it as the chapter of that number.

`parts` (`VolumesParts`) is the other spec: `groupParts` groups chapters sharing a number, `grabber.GroupsOf` and language (a chapter without a number of its own, `grabber.Unnumbered`, stays loose), each multi-chapter group a `Volume` with `Parts` set, packed by `packer.PackParts` under the chapter template with the part dropped from its title; a lone chapter stays a per-chapter file.

- **No totals pre-pass**: unlike `--bundle`, each chapter is fetched once (`VolumeStart` comes first, then the chapter events, routed by `VolumeChapter`). A volume is packed by whichever of its chapters finishes last, so memory holds one volume at a time, not the run.
- **Progress is `VolumeProgress`, a 0–1 fraction core computes**, not page counts: with no pre-pass the page total is only known at the end, and growing it as chapters started pulled the bars back. Each chapter weighs the same in the download share, 80% of the fraction (by its pages once started, in full once done or failed), and the archive's pages make up the other 20%. Core emits it under the volume's lock, so it never decreases and arrives in order; renderers (`cmd/progress.go`, the controller) only set it, ignoring `Page` for a volume's chapters.
- **Naming**: `packer.VolumeTemplate` swaps in `FilenameVolumeTemplateDefault` only while `--filename-template` is the chapter default; a custom template names volumes too. The default carries the exact chapters the volume packed, as runs of the full listing (`Series Vol. 01 (1-10,13-28)`; a gap or a failed chapter shows, a site with no 11-12 reads `1-28`), so two groupings of one volume number don't collide. `core.volumeRangeText` writes it, and `packer.NewVolumeFileTemplateParts` falls back to the first and last chapter when given none. It's checked before anything is fetched, since a volume failing to name would waste every chapter in it. The pre-`{{.Group}}` default (`filenameTemplateLegacyDefault`) still counts as the chapter default, and the GUI store migrates it with `packer.MigrateFilenameTemplate`.
- **App**: "Pack as" (`packAs` in `gui.json`, migrated from the old `bundle` key) maps onto `Bundle`/`Volumes`; the Volumes box is per load and starts empty (auto, the site's own volumes), not an option, and replaces `Settings.Volumes` at `Start`. `core.SiteVolumes` offers the site's volumes as ranges, "" when they can't be written so (repeated numbers, mixed tags), and `core.ListedVolumes` counts them then. `frontend/src/volumes.ts` mirrors the parsing and grouping for the list; keep it in step with `ranges.ParseVolumes`/`core.GroupVolumes`/`core.SiteVolumes`.

### Scanlation groups (`--scanlator`)

A release's group is a field of the chapter, never part of its title: `Chapter.Group` is the display string and `Chapter.Groups` the names apart (a name can hold ", "), both set by `Chapter.SetGroups`, and `GetGroups` falls back to splitting `Group` when a grabber didn't set them. `core.Open` keeps every release by default (and with `all`), and `--scanlator <name>` keeps the group's releases, matched ignoring case (releases that name no group are left out then); the listing's own groups are what it picks from (`grabber.GroupOptions`, `grabber.SelectGroup`), so every site that sets its groups through `SetGroups` gets the same behaviour. A site that can only list one group per request implements `ScanlatorLister` and does its own filtering through `SelectGroup`, so the unknown-group error and the match are the same either way. The app keeps the unfiltered listings of its loads (`gui/listings.go`, the last 8, per URL and language; per group too for a `ScanlatorLister`), so a group change re-filters the cached listing without a request and switching language back is instant; an explicit reload always fetches. `core.Fetch` and `Listing.Series` are the two steps of `core.Open` for that. `grabber.Refilterable` is for the sites whose cached walk serves another language without a new walk. The group reaches the CLI and app chapter lists (`core.HasGroupDuplicates`), `{{.Group}}` in file names (empty for a volume or bundle whose chapters name different groups), and the EPUB identity key (`chapterKey`, which falls back to the group and title without an ID). A `PlainHTML` site whose rows list several uploads per chapter (zonatmo) sets `SiteSelector.Uploads`, one chapter per upload; see the grabbers skill for the fields and the default `ID`. CLI messages and app activity name a release via `core.ReleaseLabel`, with the group only when a number has several releases (`core.HasGroupDuplicates`), whereas default file names carry the group whenever the release has one.

### Page conversion (`--convert-images`, #155)

Some sites serve pages e-readers can't render — AVIF (atsu.moe, mistscans, mangalib) and WebP (unreliable on e-ink). `packer/convert.go` re-encodes to JPEG at `--jpeg-quality` (default 90): AVIF by default, WebP opt-in (`avif,webp`), `none` disables both. `--convert-images` is for compatibility only, so it rejects `png` and has no `all`: size compression is the separate `--compress` (below), and the two don't share a knob.

- **The decoder is `github.com/gen2brain/avif` with `-tags nodynamic`** — libavif/dav1d as WASM under wazero, so `CGO_ENABLED=0` and the 8-way cross-compile matrix keep working (any cgo decoder is disqualified by that). The tag forces the embedded WASM instead of `dlopen`ing a system libavif. **It's set in one place, `BUILD_TAGS` in the `makefile`**: the binaries built by `release.yaml` (via `make build/release`), `release-gui.yaml` (via the `build/gui/<os>` targets, which pass the tags to `wails build`), the Dockerfiles (via `make build/unix`), and `gui-test.yaml` (via `make test/gui`) all use it; the grabber smoke targets run plain `go run .` without the tag. Don't pass build flags from a workflow directly: without the tag the library silently tries a system libavif first, so a mismatch is easy to miss.
- **The seam is `namePages`, not `grabber.Page.Transform`**: a `Transform` error re-runs the download retry loop, so a decode failure would pointlessly refetch the page. `namePages` is also where extensions are assigned, so converting there makes the `.jpg` follow automatically.
- **`flattenAlpha` composites onto white first**, because `jpeg.Encode` drops alpha rather than compositing — transparent margins would otherwise come out as solid black bars. Already-opaque images pass through untouched to keep `jpeg.Encode`'s fast path.
- **A page that fails to convert keeps its original bytes *and* extension**, with a warning: `pack()` has no partial-success path, so erroring would lose the whole chapter (or bundle) over one page. The extension must never claim `.jpg` for non-JPEG bytes.
- **`--compress` is for size, not compatibility**: `pageFormats` returns two sets. `always` is what `--convert-images` (and EPUB's AVIF) asks for, converted whatever the size; `whenSmaller` is JPEG, PNG, WebP and AVIF under `--compress`, converted only when the JPEG isn't bigger, else the original bytes and extension are kept. GIF is never in it (re-encoding keeps only the first frame). A format in both is always converted, and `--convert-images none` still lets `--compress` run. It applies to every output format, and doesn't resize: max resolution is out of scope.
- **`tools/verify-cbz` is what actually proves conversion happened in CI**, precisely because that failure is non-fatal: it rejects `.avif` entries (`-allow-avif` for `--convert-images=none` archives) and checks entry names against sniffed content.
- The WebP test fixture is a real file inlined as bytes (`x/image/webp` is decode-only, and Go has no test-only dependency scope), which also pins the load-bearing blank import in `convert.go`.

### Page skipping (`--skip-pages`)

Scanlation groups reserve pages for credits/ads (tcbscans: always page 2, often the last one too), and a page that 404s on the site's end fails the *whole* chapter with no way around it — `https://tcbonepiecechapters.com/chapters/7855/one-piece-chapter-1146` was flatly undownloadable until this flag existed. `Chapter.SkipPages` (`grabber/chapter.go`) drops the selected pages, called from `core.Download` right after `FetchChapter`.

- **Positions are 1-based indices into `chapter.Pages`, never `Page.Number`.** That field is not a position: most grabbers set `i+1`, a couple (`mgeko`, `projectsuki`) set a bare `i`, and `tcb` sets the *reader page* number, which several images share. `SkipPages` deliberately leaves `Page.Number` alone afterwards, so a download error still names the page the site numbers; the archive stays contiguous anyway because `namePages` numbers by slice index.
- **Skipping happens before the download, not at packing time.** That's the entire point (a skipped page costs nothing and can't 404 the chapter), and `downloader.FetchChapter` aborts the chapter on the first page error, so a post-download filter could never rescue a broken page.
- **`core.Download` calls `FetchChapter` twice in `--bundle` mode** — once in the totals loop that sizes the progress bar, once in the download goroutine. Any per-chapter filtering has to be applied at *both*, the same way. The download's fetch can still find other pages than the totals one (or the totals one can fail), so `core.Download` counts `len(Pages)` on both sides and, when they differ, corrects the total and emits `BundleStart` again.
- **`ranges.Parse` rejects negatives; `ranges.ParseRelative` accepts them.** Two entry points rather than one, because counting from the end is meaningless for chapter *numbers* (and chapter 0 exists), so the chapter-range caller should fail loudly on a negative instead of filtering nothing. `ranges.Resolve(rngs, total)` is what turns `-1` into a position, per chapter.
- The parser is regex-based now: it used to `strings.Split(part, "-")`, which can't tell `-3--1` apart from anything. Reversed ranges still clamp to their first bound (`10-5` → just 10) as they always have, but only when both bounds share a sign — `2--1` ("page 2 to the last") is ordered, just not comparably so until `Resolve` knows the total.
- **pflag takes the argument after a long flag verbatim, dash and all**, so `--skip-pages -1` works and the `=` form isn't actually required (`parseLongArg` never inspects the value for a leading `-`). A *shorthand* would be a different story, which is why this flag has none. `docs/cli.md` documents both forms.

### Skipping existing files (`--skip-existing`)

`Settings.SkipExisting` skips a chapter, volume or bundle whose file is already in the output directory, before its pages are fetched. The check is against the name the first try gets (no ` v2`), through the packer's name helpers. With `Settings.SeriesFolder` the check is made in the series folder (`core.Series.Dir`), where the files go, not in the output directory.

- **One source of names**: `packer.ChapterName`, `VolumeName`, `PartsName` and `BundleName` build the version-1 name from the same `namedFile` the `Pack*` functions render with, so a change to how a file is named has to go through those, or the check and the packed file drift apart.
- **Events**: a chapter gets `Events.Exists(listed, name)` before its fetch, with its listing entry, and again after the fetch when the name only came out then, with the fetched chapter. A volume is `VolumeStart` then `VolumePacked(v, name, ErrExists)`, and a bundle makes `Download` return `(name, ErrExists)` before the totals pass, so neither fetches anything.
- **Name drift**: a grabber must list a chapter with the title, label and groups its fetch gives it (`TestListedChapterNamesAsFetched` in `demo`, mangadex's listing label), or the pre-check never matches and every chapter costs a fetch; the second check is the safety net for a grabber that still drifts. A volume is checked from its listed chapters only, so when one of them fails its packed name can differ and the volume is written again as a ` v2` copy.
- **Raw output** is a folder; `packer.Exists` (`os.Stat`) finds it like a file. Nothing is deleted or overwritten, so a broken file has to be removed by hand.

### EPUB output (`--format epub`)

EPUB is another archive next to CBZ, grouped the same way (per chapter, `--volumes`, `--bundle`). `packer/epub.go` writes it with no new dependency.

- **`ArchiveEPUB` takes a `BookInfo`, not just the files.** The series, the volume or chapter number (`group-position`), the reading direction and the table of contents labels can't be recovered from the entry names, so the `Pack*` functions pass them in. Labels are keyed by folder (`chapterLabel`: "Chapter 265 - Title"), and a folder without one is named after the folder.
- **AVIF is always converted for EPUB**, whatever `--convert-images` says, since readers can't show it: `pageFormats` adds it for `epub`, and every Pack function goes through it.
- **A page EPUB can't show is left out with a warning**, rather than failing the book: anything but JPEG, PNG, GIF or WebP, or a page whose size can't be read. It still counts towards progress, since the archive's total is the pages downloaded. The book fails only when no page is left.
- **Reading direction** is `--reading-direction rtl|ltr` (default `rtl`) and a control in the app, shown only for EPUB. It sets the spine's `page-progression-direction`. Deriving it from the series' language is deferred.
- **`dc:language` is `und` on purpose.** `Settings.Language` is the site's filter (`en`, `es`, `all`, or a site's own code), not a BCP 47 tag, so it can't be written as the book's language.
- **The identifier is a UUID v5 of the series and what the book holds** (`chapter`, `volume N` or `bundle` plus each chapter's number, language and `Chapter.ID`, or its group and title without one), so a repack keeps it and two releases of one chapter don't share it. A grabber that lists several releases per number sets their groups and `Chapter.ID` as described in "Scanlation groups", and `FetchChapter` keeps both on what it returns.
- **Pages are fixed layout**: one XHTML per image, with a viewport at the image's size, and the first page is the cover. Calibre ignores fixed layout and stretches the image box to the screen, so the `<img>` carries `object-fit: scale-down` (a no-op in readers that honour the viewport).
- **epubcheck isn't in CI yet**: check a change by running epubcheck on a real download, the way `tools/verify-cbz` checks CBZs.

### PDF output (`--format pdf`)

PDF is a pure-Go PDF 1.4 writer (`packer/pdf.go`) with zero new dependencies, sharing `BookInfo` and the `Pack*` entry points with EPUB.

- **AVIF and WebP are always converted for PDF**, whatever `--convert-images` says: `pageFormats` adds both for `pdf`. `namePages` still keeps conversion failure warnings visible for PDF so a broken decode shows its real cause before `ArchivePDF` skips the unembeddable page.
- **Image embedding**: YCbCr and grayscale JPEGs are embedded raw with `/DCTDecode`; other JPEG color models (such as CMYK) fall back to `reencodeFallbackJPEG` at `BookInfo.JPEGQuality` (defaulting to `JPEGQualityDefault`); PNG and GIF are decoded, alpha-flattened onto white, and compressed with `/FlateDecode` (animated GIFs keep only their first frame).
- **Page sizing & viewer preferences**: pages are sized `1 px = 1 pt`, scaled proportionally only when exceeding PDF 1.4's `14400` pt limit. `/ViewerPreferences << /Direction /R2L|/L2R >>` follows `--reading-direction` (ordering two-page spreads), and multi-chapter PDFs (bundles, volumes, merged parts) emit `/Outlines` chapter bookmarks from `BookInfo.Labels`.

### Library mode (`library`, #502)

`library` updates every series of a `series.yaml` in one run. `options.Flags` declares the download flags on any flag set, so the command and `Run` share their names, defaults and usage. The `library` package reads the file and resolves each entry in three layers (the file's defaults, the flags typed, the entry's own settings), refusing the keys a library can't use (`bundle`, `skip-existing`, the range keys) and marking a bad entry without failing the file. `core.UpdateLibrary` runs the valid entries one series after another through `Series.Download`, with `SkipExisting` forced on and the locked chapters left out. `cmd/library.go` ties them together: it holds the browser once for the run, shares `Run`'s browser and notice setup (`startRun`), prints each series with the plain renderer, and exits 1 when a series, a chapter or an entry failed. Library mode is CLI only for now, a deliberate one-sided feature: the app's Library tab is planned in the same epic (#502).
