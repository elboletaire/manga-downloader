# Desktop app guide

How to use the app, step by step, with its settings and the update check at the
end. For installing it see the [README](../README.md#installing-the-desktop-app).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/01-start-dark.webp">
  <img alt="The app's start screen: the logo over an empty URL box with its Paste button, Load to its right and Settings below" src="../assets/screenshots/01-start-light.webp">
</picture>

The app opens on a simple start screen: the logo, the URL box with its *Paste*
button, *Load* and *Settings*. (To open on the full window instead, turn off
*Open with the simple view* under *Settings* → *Start screen*.) From there:

1. **Paste the series' URL** into the box (or use its *Paste* button). The
   series loads on its own once you paste or stop typing; *Load* or Enter
   loads it at once. The window then turns into the full app, with the URL box
   at the top and the chapter list below it. On mangafire.to, a volume link
   opens the list on that volume, already selected:

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/02-loaded-dark.webp">
     <img alt="The Manga Downloader desktop app with a series loaded" src="../assets/screenshots/02-loaded-light.webp">
   </picture>

2. **Pick chapters** in the list. Type a range such as `1-10,12` and press
   Enter (or the + in the box), Shift+click to select a span, or use *All* and
   *None*. The arrow keys and Space work too. Locked chapters (paid or members-only) show
   a lock and can't be selected.
3. **Choose a language and a scanlation group** when the site offers them. The
   selectors tell you when a series has none, and picking one reloads the
   chapter list. Sites that support it also offer *All*.

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/03-language-selector-dark.webp">
     <img alt="The language selector open, with English selected" src="../assets/screenshots/03-language-selector-light.webp">
   </picture>

4. **Set the options** in the *Options* tab: the folder the files go to (the
   app creates it if it's missing),
   *Skip existing files* (chapters already in the folder aren't downloaded
   again), the format (CBZ, CBR, Folder, EPUB or PDF; EPUB and PDF add a *Reading
   direction*) and *Pack as*: *Chapters* (a file each), *Merged* (a chapter's
   parts in one file), *Volumes* (a file per volume) or *One file* (everything
   together). Under *Pages*, *Convert to JPEG* ticks *AVIF* (on by default,
   and always on for EPUB, since readers can't show it) and *WebP* (both *AVIF*
   and *WebP* are always on for PDF), and
   *Compress pages* saves a page as JPEG when that makes it smaller. *Skip
   pages* drops positions from every chapter (`2`, or `-1` for the last page).
   Under *Advanced* are the *Filename template*, the *JPEG quality* of every
   page saved as JPEG, and *Show the browser window*, which you rarely need: a
   site that needs the window opens it by itself.

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/06-options-dark.webp">
     <img alt="The Options tab with EPUB chosen, showing the Skip existing files switch above the format, reading direction and Pack as options" src="../assets/screenshots/06-options-light.webp">
   </picture>

   *Pack as → Volumes* adds a *Volumes* box above the chapter list. Left empty,
   it packs the site's own volumes; a line under it offers them as chapter
   ranges when they can be written that way, and the list is grouped by volume.

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/07-volumes-dark.webp">
     <img alt="Packing by volume: the Volumes box above the chapter list, the list grouped by volume, and the Download button naming the volumes" src="../assets/screenshots/07-volumes-light.webp">
   </picture>

   *Pack as → Merged* packs a chapter's parts (19-① and 19-②) into one file named
   after the chapter, and leaves the chapters without parts as one file each.

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/08-parts-dark.webp">
     <img alt="Pack as Merged: the chapter list with each chapter's parts grouped under it" src="../assets/screenshots/08-parts-light.webp">
   </picture>

   When a site's browser window needs you (a captcha or a puzzle to solve), an
   alert says so, with *Show the browser window* to bring it to the front and
   *Dismiss* to hide the alert.

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/09-browser-alert-dark.webp">
     <img alt="The app's alert saying the browser needs you, with Dismiss and Show the browser window buttons" src="../assets/screenshots/09-browser-alert-light.webp">
   </picture>

5. **Press Download.** The *Activity* tab shows each chapter as it's fetched and
   packed. *Cancel* lets the chapters already downloading finish, and starts no
   new ones. A log is one click away in the status bar, and its *Clear* button
   empties it without touching a download that's running.

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/04-downloading-dark.webp">
     <img alt="A download in progress" src="../assets/screenshots/04-downloading-light.webp">
   </picture>

6. **When it's done**, the summary shows what was downloaded. Press
   *Open folder* to go straight to the files.

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/05-done-dark.webp">
     <img alt="The finished download summary" src="../assets/screenshots/05-done-light.webp">
   </picture>

   If a chapter fails, the summary names it and says why; the other chapters
   are still saved.

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/11-failed-dark.webp">
     <img alt="A finished download where one chapter failed, with the reason" src="../assets/screenshots/11-failed-light.webp">
   </picture>

   With *Skip existing files*, a chapter whose file is already in the folder is
   left out before anything is fetched: it shows as skipped in the Activity tab,
   and the summary says how many were there.

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/14-skip-existing-dark.webp">
     <img alt="A download in progress where the first two chapters were already in the folder, listed as skipped, while the others download" src="../assets/screenshots/14-skip-existing-light.webp">
   </picture>

The app saves your options to `gui.json` in the `manga-downloader` folder of
your user config folder (`~/.config` on Linux, `~/Library/Application Support`
on macOS, `%AppData%` on Windows), so they're still there the next time you
open it. Files go to your Downloads folder (or your home folder, if there isn't
one) unless you choose another folder.

The app downloads up to five chapters at once, ten pages each, and retries a
failed page once, the command line's defaults; there's no setting for them.
Sites whose image servers limit the request rate get lower limits on their own.

Downloads go through the proxy in `HTTPS_PROXY` or `HTTP_PROXY` when the app is
started with one set, as on the [command line](cli.md#environment-variables).

## Settings and the update check

The gear icon (below the URL box on the start screen, in the header of the full
app) or Ctrl+, / ⌘, opens Settings: the app's language (English, Español,
Català or 日本語), whether it opens with the simple start screen, and whether it
checks for new versions at startup.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/13-settings-dark.webp">
  <img alt="The Settings dialog, with the app's language, the start screen and the update check" src="../assets/screenshots/13-settings-light.webp">
</picture>

When a newer release is out, a yellow *!* next to the version in the status bar
links to it. If the app was installed by the Windows installer or the Linux
`install.sh`, or on macOS sits in a folder you can write to, the *!* opens a
dialog instead that updates the app in one click, after checking the download
against the release's checksums. The Homebrew cask's copy keeps the link, since
`brew upgrade` updates it.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/10-update-dark.webp">
  <img alt="The status bar with a yellow exclamation mark next to the version, linking to a newer release" src="../assets/screenshots/10-update-light.webp">
</picture>

The check asks our update server for the latest release, telling it the
program, its version, your OS and architecture, and the app's language (plus
your system's language when the app follows it). If our server doesn't answer,
the app asks GitHub directly. The server runs on Cloudflare, which sees your IP
address like any web host; only a hash of it, salted with a key deleted monthly,
is kept, to count monthly users.

### Manhwa / continuous scroll

Enable **Options → Manhwa / vertical scroll → Continuous-scroll PDF**, or use `--format pdf --manhwa` from the CLI. Each chapter becomes one uninterrupted vertical PDF page. Images are joined edge to edge at a common width without resampling or cuts through text or panels. Very tall chapters scale their PDF coordinates together to stay within PDF 1.4 page-size limits, while retaining original image pixels. Bundles retain one continuous page per chapter and chapter bookmarks. Source white space is preserved.

In Apple Books, enable **Appearance → Vertical Scrolling** to read downward instead of turning pages. Enable it when multiple chapters are downloaded as a single file so the continuous chapter strips scroll vertically. The file requests fit-to-width and a continuous single-column layout, but the reader controls the final zoom and scrolling. Existing PDFs need to be re-downloaded; disable Skip existing files or use a new output folder.

### Live progress counters

The bottom of the Options/Activity panel shows Downloaded chapters, Prepared images, Creating output, and Saved files as counters that update in place. Preparation includes image conversion, so this count continues during the former 80-percent pause before bundle creation. Counters remain visible after completion. Only successful chapter downloads count as downloaded; only completed output files count as saved. Image totals cover output jobs discovered so far and become exact once all chapters are ready. Creating-output counts processed source images; unreadable images may still be skipped with existing warnings. A large individual image can take time between updates.


### Image processing and memory cleanup

Choose **CPU** or **GPU** under **Options → Image processing**. CPU uses
bounded parallel conversion without GPU helpers. GPU accelerates JPEG encoding
for supported opaque lossy WebP images when the optional Windows NVIDIA helper
is installed; WebP decoding still uses the CPU. Missing or failed helpers fall
back to CPU conversion. See the [helper build guide](../tools/gpu-image-helper/README.md).

GPU workers defaults to 4. The app offers **4**, **8**, and a custom count,
saved for the next download. Too many workers can fill RAM or GPU memory and
may crash the app or system. The CPU fallback has a separate shared limit of
four conversions and an estimated 768 MiB temporary-image budget.

The CLI uses `--cpu-only` to disable GPU preparation and `--gpu-workers N` to
set the GPU process limit. Both options apply to conversion during all packing
modes. Original-image CBZ output avoids unnecessary conversion.

Helpers stay warm within a run, then close after success, cancellation or
failure. Unused image-buffer memory is returned to the operating system before
the app becomes idle. Large bundles still retain downloaded and prepared images
during the run; this cleanup does not cap their peak memory use.
