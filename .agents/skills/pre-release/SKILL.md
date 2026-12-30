---
name: pre-release
description: Use whenever preparing or drafting a release, to find which README, docs and website images its changes affect and retake them without being asked - the desktop-app screenshots (assets/screenshots and the website WebPs) and the terminal demo GIFs (assets/demos), plus the brand rasters when the brand changed. macOS only; check the OS before doing anything.
---

Read this before every release to refresh the images that show the UI. Finding the affected ones is your job, not the maintainer's: compare `git diff <last tag>..origin/master -- gui/frontend cmd` with what each image shows, those used only in `docs/` included. **Retake only the assets whose content changed** since they were last taken, not everything: list what each shot and GIF shows, compare it with what the release changed, and when unsure ask the maintainer. It covers only the assets; the release itself (the version in the git tag, the published GitHub Release that triggers `release.yaml`, the Homebrew jobs) is in `AGENTS.md`.

## Step 0: macOS only

Run `uname -s` first. If it isn't `Darwin`, **stop and tell the maintainer this must run on the maintainer's Mac; don't capture, record or commit anything.** The screenshots are the real Wails window grabbed with `screencapture`, and the GIFs and crops depend on the Mac's fonts, display scale and tools; images made on Linux or WSL look wrong (other fonts, no macOS window frame, wrong size).

## What gets regenerated

Do it from a clean worktree off `origin/master`, at the commit the release will be cut from, so the images show what ships.

| Asset | Source | Used in | Refresh |
|---|---|---|---|
| App screenshots, `assets/screenshots/{01..20}-*-{light,dark}.webp` (English only, WebPs ~100-165 KB each) | `tools/screenshots/` (lossless PNGs in `out/`, not committed) | README and `docs/` | only the shots whose content changed (a new control, a moved panel, new text); a new version number alone doesn't count |
| Website WebPs, `website/src/assets/screenshots/*.webp` and `{es,ca,ja}/*.webp` (`SHOT_LANG=all`) | the lossless PNGs in `tools/screenshots/out/`, cropped by `website/build/crop-screenshots.sh` | website | with the screenshots (`capture-all.sh --install` does it) |
| Phone picture, `assets/screenshots/21-mobile-{light,dark}.webp` and the website's `mobile-{light,dark}-{1000,600}.webp` (and `{es,ca,ja}/`) | `tools/screenshots/mobile/capture.mjs` (headless Chrome; see "Phone picture" in `tools/screenshots/README.md`) | README, `docs/app.md`, website | when the phone layout, the chapter list or the run summary changes. `capture-all.sh` empties `out/`, so run it after that script |
| Terminal GIFs, `assets/demos/*.gif` (dark) and `*-light.gif` | `assets/demos/*.tape` and `*-light.tape` twins | README (`download`), `docs/cli.md` (`prompt`, `groups`, `bundle`, `volumes`, `skip-existing`), website (`download`, `bundle`, `volumes`, `skip-existing`, copied from `assets/demos/` at build time) | only the tapes whose CLI output changed |
| Brand rasters | `assets/brand/**.svg` | see "Brand" below | only when the brand changed |

## 1. App screenshots

Prerequisites: Xcode command line tools (`swiftc`), `cliclick`, ImageMagick (`magick`), python3, Node + pnpm and Wails' build needs (the app is built with `make build/gui`), and Accessibility and Screen Recording permissions for the terminal. The window must be frontmost and nothing may cover it while it runs; leave the Mac alone until it finishes. **The screen must be unlocked**: on a locked screen the app can't come to the front and the script stops with `couldn't bring pid … to the front`. That's why the shots go first, while the maintainer is at the Mac.

**On a locked or headless Mac**, don't wait for an unlock when the retaken shots already exist and the window's frame hasn't changed. Run the frontend's dev server, open the shot's query from `capture-all.sh` in Playwright's WebKit (viewport 915x578, scale 2, the theme as `colorScheme`), and paste that picture at (85, 120) into the shot's current 2000x1390 WebP, which keeps the real macOS frame. Leave the old pixels in the content's first row (the title bar's line), its outer 2 px and its bottom corners, then compare the unchanged areas with the old picture. Playwright and Pillow go in a throwaway folder, never installed globally.

The GIFs record in a headless browser and need no window, but keep the Mac awake while they run (`caffeinate -d`, or the agent's keep-awake tool): a sleeping Mac stalls them too.

```bash
SHOT_LANG=all SHOTS="02-loaded 06-options" tools/screenshots/capture-all.sh --install
```

`SHOTS` names the shots to retake (the names in `capture-all.sh`), and the website crops are rebuilt only for those; leave it out only when every shot changed. This retakes all four app languages (en, es, ca, ja) in one run; the website's es, ca and ja pages use their own WebPs. The app is built once, then each language is captured in turn.

It builds the app with `capture.patch` applied (and reverts it, whatever happens) and `VITE_MOCK=1`, so the mock scenarios in `gui/frontend/src/mock.ts` are used and no site is involved. For each language it then captures the 20 shots in light and dark (the window's own appearance, not the system's), crops them to 2000x1390, and keeps them as lossless PNGs in `tools/screenshots/out/<lang>/` (not committed). With `--install` it writes the README WebPs (English only, `-quality 90 -define webp:method=6`) into `assets/screenshots/`, and rebuilds the website's WebPs from the same `out/` PNGs for each language (es, ca and ja into `<lang>/` folders) (`website/build/crop-screenshots.sh` for the crops, `magick` for the `app-overview` hero). Without `--install` the PNGs stay in `tools/screenshots/out/<lang>/` for a look first. Details are in `tools/screenshots/README.md` and `website/README.md` ("Screenshots").

- **Set the mock's version constants first, every time**: the shots show fixed versions, `RELEASE_VERSION_SHOT` and `UPDATE_VERSION_SHOT` in `gui/frontend/src/mock.ts` (and the tests in `mock.test.ts` that pin them). Set the first to the version being released and the second to the one after it (`v26.0.0` and `v26.0.1`): the `10-update` shot is the "newer release" one, and `12-update-prompt` shows both in the one-click dialog. Work the version out from the last tag (`git describe --tags --abbrev=0 origin/master`) and what the release brings, by the numbering in `AGENTS.md` ("Releases"): a new CLI or app feature is the next major, a new site the next minor, fixes only the next patch. Ask the maintainer when that's unclear. Do this before any capture, partial or full, so whatever is retaken shows the release's version. The new version alone doesn't make a shot need retaking: shots left alone keep the older number until their content changes.
- If a shot's layout changed (new control, different window content), check that the crop geometries still hold: the table in `website/README.md` and `website/build/crop-screenshots.sh`. Changing the crops means checking the `<img>` `width`/`height` in `website/index.html`, which come from the output.
- New or removed screenshots also mean `capture-all.sh`, the README, `docs/app.md` and `website/index.html`.

## 2. Terminal GIFs

Prerequisites: [`vhs`](https://github.com/charmbracelet/vhs) (brings `ttyd` and `ffmpeg`), Go.

1. `make build/demo` writes `./manga-downloader` at the repo root, built with the `demo` tag. It serves `demo/series/*.json` from fake data (pages from `demo.invalid`, delays scaled by `MANGA_DOWNLOADER_DEMO_DELAY`, which each tape sets in its hidden setup line) and never touches the network. See `demo/README.md`. `make test/demo` tests it.
2. From the repo root, record the tapes whose output changed, each with its light twin (all of them only when every demo changed):
   ```bash
   for t in assets/demos/{bundle,bundle-light}.tape; do vhs "$t"; done
   ```
   Each tape writes its own GIF (`Output assets/demos/<name>.gif`) and looks for the binary through `PATH="$PWD:$PATH"`, so run it from the repo root. One tape: `vhs assets/demos/prompt.tape`.
3. **`make build/unix` afterwards**: the demo binary can't download anything, so don't leave it in the checkout. `manga-downloader` is ignored by git, but a later real run would fail.
4. If a demo's range, chapters or series changed, edit `demo/series/*.json` and the tape first, and check the archive with `go run ./tools/verify-cbz` (see `demo/README.md`).

Each tape has a light twin (`OneHalfLight` instead of `OneHalfDark`, otherwise the same commands, output name `-light`). If you change one, change the other; the README and website pick the pair with `prefers-color-scheme`.

## 3. Brand (only when it changed)

The brand rasters are not part of a normal release refresh; redo them only when `assets/brand/` changed, per `assets/brand/brand.md` and the `gui` skill:

- `assets/brand/social/opengraph.png` (from `opengraph.svg`, 1280x640), the master of the social card's artwork.
- `website/public/opengraph.png` and `opengraph-{es,ca,ja}.png`, the website's social cards (English and localized): whenever the master changes, regenerate them with `node build/opengraph.mjs` from `website/` (needs Chromium and ImageMagick; see `website/README.md`). They aren't copies of the master: the script sets their tagline and chips.
- The favicon and PWA PNGs in `website/public/` (from `assets/brand/favicon/`) and the website's copies of the SVGs in `website/src/assets/brand/`.
- The app icons in `gui/build/` (`appicon.png`, `windows/icon.ico`, `linux/icon.png`) from `assets/brand/app/appicon.svg`.
- The README header SVGs are used directly, nothing to render.

Keep the copies identical to their sources (`cmp` them), and don't redraw anything.

## 4. Check before committing

- Open a few frames or files and look: a GIF of each kind (start, middle, end), and the screenshots, a light and dark pair of each at least, in es, ca and ja too (a translated label can overflow or move a panel, and the crops don't know). No stray cursor, no half-drawn progress bar, no leftover terminal text, no grey (inactive) window, no wrong version, no real paths of the Mac in the shots (the `&shot` flag uses fixed ones).
- Light and dark pairs must show the same content and framing.
- File sizes are in the usual range: GIFs 50-250 KB, README WebPs ~100-165 KB, website WebPs 13-100 KB. A big jump means a wrong size or a failed conversion.
- `git status` lists only images (and the mock constant), and `capture.patch` is not applied (`git diff` shows no `gui/main.go` changes).
- Website: `cd website && pnpm install && pnpm build` (and `pnpm test`) still pass.

## 5. Commit

One commit, conventional, like the earlier ones (`docs: retake the screenshots and re-record the demo gifs (#275)`):

```
docs: retake the screenshots and re-record the demo gifs
```

Add the `mock.ts`/`mock.test.ts`/`website` changes in it when they were needed. Then the release goes on as `AGENTS.md` describes ("Releases").
