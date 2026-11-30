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
   app creates it if it's missing), *Series folders* (each series goes in a
   folder named after it, inside the folder, the same one each time), *Skip
   existing files* (chapters already in the folder aren't downloaded again), the
   format (CBZ, CBR, Folder, EPUB or PDF; EPUB and PDF add a *Reading
   direction*) and *Pack as*: *Chapters* (a file each), *Merged* (a chapter's
   parts in one file), *Volumes* (a file per volume) or *One file* (everything
   together). Under *Pages*, *Convert to JPEG* ticks *AVIF* (on by default,
   and always on for EPUB, since readers can't show it) and *WebP* (both *AVIF*
   and *WebP* are always on for PDF), and
   *Compress pages* saves a page as JPEG when that makes it smaller. *Skip
   pages* drops positions from every chapter (`2`, or `-1` for the last page).
   Under *Advanced* are the *Filename template*, the *JPEG quality* of every
   page saved as JPEG, *Chapters at once* (1 to 5, default 5), *Pages at once*
   (1 to 10, default 10) and *Retries* for a failed page (0 to 3, default 3),
   the CLI's `--concurrency`, `--concurrency-pages` and `--retry`, and *Show
   the browser window*, which you rarely need: a site that needs the window
   opens it by itself. A site that caps the concurrency lower still applies its
   own cap.

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/06-options-dark.webp">
     <img alt="The Options tab with EPUB chosen, showing the Skip existing files switch above the format, reading direction and Pack as options" src="../assets/screenshots/06-options-light.webp">
   </picture>

   *Pack as → Volumes* adds a *Volumes* box above the chapter list. Left empty,
   it packs the site's own volumes; a line under it offers them as chapter
   ranges when they can be written that way, and the list is grouped by volume.
   Typing `no` in it packs one file per chapter instead.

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
   are still saved. That includes a chapter whose pages are all one repeated
   image (a host's placeholder).

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/11-failed-dark.webp">
     <img alt="A finished download where one chapter failed, with the reason" src="../assets/screenshots/11-failed-light.webp">
   </picture>

   With *Skip existing files*, a chapter whose file is already in the folder is
   left out before anything is fetched: it shows as skipped in the Activity tab,
   and the summary says how many were there.

   With *Series folders*, each series goes in a folder named after its title as
   the site gives it, so a site that renames the series, or a title that changes
   with the language, lands in another folder. Two languages of one series share
   that folder and the default file names, unless each has its own output folder
   or filename template. Titles that differ only in characters a file name can't
   hold, or only in letter case on Windows and macOS, share a folder too.

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/14-skip-existing-dark.webp">
     <img alt="A download in progress where the first two chapters were already in the folder, listed as skipped, while the others download" src="../assets/screenshots/14-skip-existing-light.webp">
   </picture>

The app saves your options to `gui.json` in the `manga-downloader` folder of
your user config folder (`~/.config` on Linux, `~/Library/Application Support`
on macOS, `%AppData%` on Windows), so they're still there the next time you
open it. Files go to your Downloads folder (or your home folder, if there isn't
one) unless you choose another folder.

By default the app downloads up to five chapters at once, ten pages each, and
retries a failed page up to three times, the command line's defaults;
*Chapters at once*, *Pages at once* and *Retries* under *Advanced* change them.
Sites whose image servers limit the request rate get lower limits on their own.

Downloads go through the proxy in `HTTPS_PROXY` or `HTTP_PROXY` when the app is
started with one set, as on the [command line](cli.md#environment-variables).

## Library

The Library keeps a list of series and updates them all at once. Each series
downloads the chapters it doesn't have yet, and skips the files already in its
folder. It's the same list the command line's [`library`](cli.md#library)
command reads, so both see the same series.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/15-library-dark.webp">
  <img alt="The Library with its list of series on the left, the Defaults tab and the Update button on the right" src="../assets/screenshots/15-library-light.webp">
</picture>

Switch to it with *Series | Library* at the top of the window, or with the
*Library · N series* button on the start screen. The window opens on Library
while an update is running, and otherwise on Series. The choice isn't kept
between launches.

**The file.** The list is `series.yaml` in your config folder: on Linux
`$XDG_CONFIG_HOME/manga-downloader/series.yaml` (or
`~/.config/manga-downloader/series.yaml`), on macOS
`~/Library/Application Support/manga-downloader/series.yaml`, and on Windows
`%AppData%\manga-downloader\series.yaml`. The file doesn't exist until the first
series is added. Every change is saved to it at once. The app keeps the file's
comments, key order and quoting, but it normalises the layout: indentation
becomes two spaces, lists are indented under their key, and blank lines between
series can be lost. Removing a series doesn't delete its files.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/20-library-empty-dark.webp">
  <img alt="The empty Library: a mascot, the line saying the list is saved to series.yaml, and a box to add the first series' URL" src="../assets/screenshots/20-library-empty-light.webp">
</picture>

**Adding a series.** Type or paste a URL in the box at the end of the list, then
press Enter or leave the box. Paste several URLs, one per line, and each line
adds a series. A line the app refuses stops the paste: that line stays in the
box, and the lines after it aren't added. A URL that doesn't start with `http://`
or `https://` is refused at once, and so is one the library already has for the
same language.

A series added by URL is looked up in the background, for its title and chapter
count, while its row says *Checking the URL…*. The lookup never opens a browser
window. A site that needs one isn't looked up, so its row shows only its host
until the first update. A lookup that fails isn't retried on its own, and the
update still tries the series.

On the Series screen, *Add to library* adds the series you have loaded, with the
language and scanlation group it's loaded with. Its title and chapter count come
from the listing, so it isn't looked up again.

**Editing the list.** Change a series' URL in its row's box, then press Enter or
leave the box. Pressing Enter in an empty box removes the series. Leaving an
empty box never removes it: the URL comes back. To remove a series without
typing, use the row's remove button. Drag a row by its handle, or select the
handle and press ↑ or ↓, to move it. Escape cancels a drag, and so does letting
go outside the list. There is no undo.

A row the file can't read, such as one with an unknown key or an alias, shows its
reason. You can remove it or move it, but its URL can only be fixed in the file.

**Defaults and a series' own options.** The *Defaults* tab sets the file's
`defaults`, the settings every series takes: the folder (*Save · for every
series*), *Series folders*, *Format*, *Reading direction*, *Pack as*, *Language*,
*Scanlator*, the pages options and, under *Advanced*, the *Filename template*, the
*JPEG quality* and *Show the browser window*. *Skip existing files* is always on
in a library, and the tab says so.

A series' own options are set from its row: open the row's options button
(*Uses the defaults* or *N own options*). An option the series sets shows *Set
here*, with a ↻ button that takes it back to the library default. An option it
doesn't set shows *Library default*. Changing an option there applies to that
series only. *Reset all* clears every option the panel shows for the series. The
settings the panel has no control for are listed under *Also set in the file*, and
they, like the series' folder, stay in the file. *Show the browser window* is a
default only, so a series can't set it.

Each setting resolves in one order: the series' own option, then the file's
default, then the built-in default. The Options you save on the Series screen take
no part in an update. A volume range in a series' *Volumes* option, such as
`1-7/8-16`, packs those volumes. `no` packs one file per chapter for that series,
even when the defaults pack volumes.

**Updating.** The *Update N series* button under the side panel updates every
series that the file reads correctly, one at a time, in list order. The line above
it says where the files go. The button stays disabled, with the reason beside it,
while the file can't be read, the library is empty or nothing can be updated, a
Series download runs or loads, or an update is already running. A series with a
problem is left out and the line says how many.

An update always skips the files already in a folder. It uses the defaults'
*Show the browser window*, and it runs unattended: a site that needs a person to
pass a browser check fails with "needs a person to pass a check in the browser
window", and the update doesn't wait for you. *Retry* on a failed row runs it
again with the browser window in front of you, so the browser alert can appear and
wait for you. *Cancel* lets the chapters already downloading finish, and starts no
new chapter or series.

While an update runs, the Series screen can't load or download, and the library
can't be changed. Each row shows its state: waiting, checking, downloading with a
progress bar, saved N, up to date, failed with the reason, or cancelled. The
*Activity* tab lists each series and ends with a summary: how many were updated,
were up to date and failed, the new files saved, the failures, and buttons to
*Open folder* and to *Retry N failed*.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/17-library-updating-dark.webp">
  <img alt="The Library while it updates: the rows show their state, with a progress bar on the one downloading, and the Library tab shows a spinner" src="../assets/screenshots/17-library-updating-light.webp">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/18-library-finished-dark.webp">
  <img alt="The Activity tab after a library update, with its summary of updated, up to date and failed series and a Retry button" src="../assets/screenshots/18-library-finished-light.webp">
</picture>

**Comments and moves.** When a series is removed, the comments above it stay in
the file. Commented-out series and options stay where they were, and a plain note
written directly above the series goes with it. When a series is moved, the
comments above it move with it, and a comment under it stays in place.

**Own options in the file.** A series' own options are its keys under the series
URL, and `volumes: no` on it gives one file per chapter there. Keys the panel
can't show, such as `retry`, stay where they are.

**When the file changes on disk.** The app checks the file when its window gets
focus, and reads it again when it has changed. A strip then says what changed:
series added, changed or removed. *Dismiss* hides it.

**When the file can't be read.** A file that doesn't parse, such as one with a
bad line, locks the Library. The strip names the reason and the line. The list
still shows the series as they last were, but nothing can be changed until the
file is fixed. *Open file* opens it in the system's handler, and *Reload* reads it
again.

**Show.** The *Show* button on the file bar opens the file as it is on disk right
now, read-only, with its YAML coloured. Its *Copy* and *Open file* buttons work on
the text. The button stays disabled until the file exists.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/19-library-yaml-dark.webp">
  <img alt="The Library with the YAML drawer open, showing series.yaml as it is on disk, coloured" src="../assets/screenshots/19-library-yaml-light.webp">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/16-library-options-dark.webp">
  <img alt="A series' own options open under its row, with the options it sets marked Set here and the rest marked Library default" src="../assets/screenshots/16-library-options-light.webp">
</picture>

**What the app writes.** Besides the series and the edits you make:

- `output-dir`. The first time the Library is read after the app starts, if the
  file names no output folder, the app writes the download folder from your
  Options into the file's `defaults`. Creating the file with its first series
  does the same. *Browse…* under *Save · for every series* changes it.
- `series.cache.json`, next to the file. It keeps each series' first name and
  folder, its chapter count and the result of its last run. Each save merges what
  is on disk first, so the app and a command-line run can share it. Deleting it is
  safe, and the next update rebuilds it, but it forgets the names: a series the site
  has since renamed then takes the new name and downloads into a new folder. The
  [command line guide](cli.md#library) has the details.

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
