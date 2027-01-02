# Desktop app guide

How to use the app, step by step, then the mobile app, how to report a problem, and
the settings and update check at the end. For installing it see the [README](../README.md#installing-the-desktop-app).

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
   at the top and the chapter list below it. The arrow at the end of the box
   (or the down arrow key) lists the series you loaded before, with the date
   of each, newest first; typing filters the list by title or link, the arrow
   keys and Enter or a click load one. While the list is open, nothing typed
   loads by itself: Esc closes it and puts the box back as it was, and leaving
   it keeps a typed link but drops a filter word. A pasted link still loads.
   The × of a row, or Shift+Del on the highlighted one (fn+Shift+Delete on a
   Mac laptop), removes that series, and *Clear history*, pressed twice,
   removes them all and deletes the file. If the file can't be read, the list
   says so and offers *Clear history* alone. The app keeps the last 100 in
   `history.json`, next to `gui.json`. A chapter link and the series link of
   the same series are listed separately. The list is the app's alone: the
   command line has no history.

   A chapter link opens the list on that chapter, already selected (a volume
   link on mangafire.to, on that volume), on the sites that can tell which one
   it names; only that release is selected when several groups or languages
   released the chapter. The link only selects: *Pack as* packs it as it would
   any selection. When the linked chapter isn't in the list (another language
   or group, or locked), the activity log says so and nothing is selected:

   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/02-loaded-dark.webp">
     <img alt="The Manga Downloader desktop app with a series loaded" src="../assets/screenshots/02-loaded-light.webp">
   </picture>

   When a series doesn't load, the app says why, with *Try again* and
   [*Report this problem*](#reporting-a-problem) under the message.

2. **Pick chapters** in the list. Type a range such as `1-10,12`, or `1000-` for
   chapter 1000 and up, and press Enter (or the + in the box), Shift+click to
   select a span, or use *All* and
   *None*. The arrow keys and Space work too. Locked chapters (paid or members-only) show
   a lock and can't be selected.
3. **Choose a language and a scanlation group** when the site offers them. The
   selectors tell you when a series has none, and picking one reloads the
   chapter list. Sites that support it also offer *All*. A title link of xcomic.me
   or comik.to lists one source, the longest by default, and its group selector lists
   the groups and the `#token` of each ungrouped source, with no *All*.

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
   together). Under *Pages*, *Convert to JPEG* ticks *AVIF*, *WebP* and *SVG* (a
   page served as an SVG of image tiles, flattened to one JPEG): *AVIF* and
   *SVG* are on by default, and always on for EPUB, since readers can't show
   them, and all three are always on for PDF. Untick *SVG* to keep such pages
   as the site served them. *Compress pages* saves a page as JPEG when that
   makes it smaller (SVG pages are left alone). Some scanlation groups upload
   each manga page cut in two, a tall image and a short one: when most of a
   chapter is such pairs, each pair is joined into one JPEG, on any site, and
   the log says how many. Webtoon strips and whole pages are never joined,
   and a pair that fails to join is kept as two pages, with a warning. To keep
   the pages as the site served them, untick all three formats under *Convert
   to JPEG* and pick CBZ, CBR or Folder: EPUB and PDF always join. *Skip
   pages* drops positions from every chapter (`2`, or `-1` for the last page),
   counting the site's pages, before any are joined.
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

   When the check goes unsolved three times in a row (the window timed out or
   was closed), it isn't opened again for that download: the chapters left fail
   with "not fetched: the browser check went unsolved three times in a row", without
   being fetched.
   Downloading again, or reloading the series, tries the check again.

5. **Press Download.** The *Activity* tab shows each chapter as it's fetched and
   packed. *Cancel* lets the chapters already downloading finish, and starts no
   new ones. A log is one click away in the status bar, and its *Clear* button
   empties it without touching a download that's running. The log is always in
   English, whatever the app's language, so it can be pasted into an issue as it is.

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
   image (a host's placeholder). The summary then has a
   [*Report this problem*](#reporting-a-problem) button too.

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

   File names are made valid on Windows, macOS, Linux and Android: characters
   and names those systems refuse are replaced (a `/` in the *Filename
   template* too, so it can't make subfolders) and a name over 255 bytes is
   shortened, as [File names](cli.md#file-names) lists. A file saved by an
   earlier version under a name this changes isn't found by *Skip existing
   files*, so that chapter is downloaded once more.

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

A big download needs memory while it runs, a bundle most of all. When it ends,
whether it finished, failed or was cancelled, the app gives back the memory it
no longer needs, so it doesn't stay large while the app sits open.

Downloads go through the proxy in `HTTPS_PROXY` or `HTTP_PROXY` when the app is
started with one set, as on the [command line](cli.md#environment-variables).

## Library

The Library keeps a list of series and updates them all at once. Each series
downloads the chapters it doesn't have yet, and skips the files already in its
folder. It's the same list the command line's [`library`](cli.md#library)
command reads, so both see the same series.

Switch to it with *Series | Library* at the top of the window, or with the
*Library · N series* button on the start screen. The app opens on Series, unless
*Open on the Library* is on under *Settings* → *Start screen*, which makes
Library the start view of every launch. It opens on Library anyway when an
update is running, or has finished in this session, which only happens when the
window is reloaded: a fresh launch has no update yet. Turning *Open on the
Library* on also turns *Open with the simple view* off, since the simple view
has no Series | Library switch. The view you leave isn't kept between launches.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/15-library-dark.webp">
  <img alt="The Library view, with the list of series, each with its title, files and latest chapter, and the Defaults tab beside it" src="../assets/screenshots/15-library-light.webp">
</picture>

**The file.** The list is `series.yaml` in your config folder: on Linux
`$XDG_CONFIG_HOME/manga-downloader/series.yaml` (or
`~/.config/manga-downloader/series.yaml`), on macOS
`~/Library/Application Support/manga-downloader/series.yaml`, and on Windows
`%AppData%\manga-downloader\series.yaml`. The file doesn't exist until the first
series is added. Every change is saved to it at once. The app keeps the file's
comments, key order and quoting, but it normalises the layout: indentation
becomes two spaces, lists are indented under their key, and blank lines between
series can be lost. Removing a series doesn't delete its files.

**Adding a series.** Type or paste a URL in the box at the end of the list, then
press Enter or leave the box. The app doesn't check the URL before it adds it.
Paste several URLs, one per line, and each line adds a series. A line the app
refuses stops the paste: that line stays in the box, and the lines after it
aren't added. The app refuses a URL the library already has for the same
language. A URL that doesn't start with `http://` or `https://` is added anyway,
but its row says "Not a URL: it must start with http:// or https://", and the
update leaves that series out until its URL is fixed.

A series added by URL is looked up in the background for its title and chapter
count, and its row says *Checking the URL…* meanwhile. The lookup never opens a
browser window. A site that needs one isn't looked up, so its row shows only its
host and "not updated yet" until the first update. A lookup that fails shows
*Lookup failed* and the reason on its row. The series is still updated at its
turn.

**Adding from the Series screen.** *Add to library* on the Series screen adds the
series you have loaded, with its title and chapter count, so nothing is looked up
again. Its language and scanlation group are written as the series' own options,
when they differ from the defaults. Once the library has the series, the button
reads *In the library* and is disabled. The button checks the URL and the
language together. When the library sets a default language and the loaded
series' language can't be told, a series already in the library under another
language also shows *In the library*. To add that other language, use the box in
the Library list.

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
*JPEG quality*, *Chapters at once*, *Pages at once*, *Retries* and *Show the
browser window*. *Skip existing files* is always on in a library, and the tab says
so.

A series' own options are set from its row: open the row's options button
(*Uses the defaults* or *N own options*). An option the series sets shows *Set
here*, with a ↻ button that takes it back to the library default. An option it
doesn't set shows *Library default*. Changing an option there applies to that
series only. *Reset all* clears every option the panel shows for the series. The
one setting the panel has no control for is the series' own folder: it's listed
under *Also set in the file* and stays in the file. *Show the browser
window* is a default only, so a series can't set it. If a series has it in the
file anyway, its row shows the reason and *Fix it in the file*, and the series
stays out of the update until you delete that line in the file.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/16-library-options-dark.webp">
  <img alt="A series' own options opened from its row, with options set here and the others taking the library default" src="../assets/screenshots/16-library-options-light.webp">
</picture>

The first row of a series' options is *Chapters* beside *Skip pages*. *Chapters*
takes a range such as `1000-` or `1-10,12` for that series only; empty, the
default, means every chapter. It reads *This series only* until a range is set,
then *Set here*, with a *Download every chapter* button that clears it. *Reset
all* clears it too, and there is no library-wide default for it. When the range
starts past the latest chapter, a hint reads *Nothing listed from chapter N yet
(latest is L)*. With *Pack as → Volumes*, a hint notes that a volume starting
before the range holds only its chapters from the range. The series' row in the
list shows the range as `from ch. 1000` (or `ch. 1-10,12`).

Under the options, *Files on disk* lists the files in the series' folder, newest
first, with each file's size and date. A folder with more than 200 shows the newest 200 and
counts the rest ("and N more"), and one that isn't there yet reads "Not downloaded
yet". It's read when opened and again when an update ends, and *Open folder*
opens the folder. With *Series folders* off, the files go in the output folder
itself, shared by every series, so the list says so and shows nothing. The
command line has no counterpart: [`library status`](cli.md#library-status) prints
the counts, not the files.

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
problem is left out, and the line says how many.

An update always skips the files already in a folder. It uses the defaults'
*Show the browser window*, and it runs unattended: a site that needs a person to
pass a browser check fails with "needs a person to pass a check in the browser
window", and the update doesn't wait for you. *Retry* on a failed row, or *Retry N
failed* in the summary, runs those series attended instead. If a site needs a check
then, the browser window opens in front of you and the browser alert waits for
you. Either way, a check that goes unsolved three times in a row isn't opened
again for that series, as on the Series screen, and the next series starts
the count over.

While an update runs, the dock shows "N of M series done" with a percentage and a
bar, and *Cancel*, with the note "Chapters already downloading finish; no new
chapter or series starts." Cancelling reads "Cancelling…" until the chapters in
flight have finished. While the library updates, the Series screen can't load or
download, and the library can't be changed.

Each row shows its state:

- *Waiting*, for a series whose turn hasn't come.
- *Checking…*, while its listing is read.
- *Downloading…*, with a progress bar. Once the series' plan is known, it reads
  *Downloading · 12 of 40 chapters*: the chapters done, out of the ones left to
  download (files already on disk aren't counted).
- *Saved N chapters*, or *Saved N volumes* when its *Pack as* is *Volumes*.
- *Up to date*, when nothing new was saved.
- *Failed*, with the reason after a dot, such as "1 chapter failed".
- *Cancelled*, when the update stopped before the series finished.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/17-library-updating-dark.webp">
  <img alt="A library update running, with series downloading, waiting and done, and the update's progress in the dock" src="../assets/screenshots/17-library-updating-light.webp">
</picture>

A series that saved files before it failed or was cancelled shows both, as
"Saved 3 chapters · 1 chapter failed" or "Saved 3 chapters · Cancelled". Each
failed row has a *Retry* button once the update is over.

The *Activity* tab lists the series of the update as they start, under "This
update · N of M finished". Series still waiting are counted as "N more series
waiting". When the update ends, a summary goes on top. It gives how many series
were updated, were up to date and failed. Then it says how many new files were
saved and where, or "No new files were saved.", and how many entries had a
problem and were left out. The failed series follow, with their reasons. The
summary ends with *Open folder* and *Retry N failed*. Before any update, the tab
says "No update yet." The summary isn't kept across a restart.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/18-library-finished-dark.webp">
  <img alt="The Activity tab after an update, with its summary of updated, up-to-date and failed series" src="../assets/screenshots/18-library-finished-light.webp">
</picture>

While the Library is open, the status bar and its log show the update's own
lines, such as why a chapter failed, in English as the Series log is. Back on Series they show that screen's log.

The Library tab shows a spinner while an update runs. Afterwards it shows how many
series failed in the last update, except while the Library is open. The Activity
tab's summary lists those series.

A row also says when its series was last updated, in words such as "updated 3
days ago". After an update it names the files, such as "340 files", and the highest
chapter the site lists, such as "latest ch. 341", in place of the chapter count.
The files are what the last update found or saved among the chapters it checked,
a volume counting as one: locked chapters and those the site no longer lists
aren't counted. A run that opened the series but never checked its files keeps
the previous count, and a series never checked shows the chapter count. A series
whose last update failed, and that wasn't updated again since
the app started, shows *Failed last time: <reason>* in the danger colour.

**Comments.** The app keeps the comments in the file when it removes or moves a
series. When a series is removed, a plain note written directly above it, with no
blank line in between, goes with it. A commented-out series or option above it
stays, and so does a note separated from it by a blank line. A comment on the same
line as its URL goes with it. Comments under the removed series are handed to the
series before it, or to the one after it when it was the first. When a series is
moved, the comments above it move with it, and a comment under it stays in place.

**When the file changes on disk.** The app checks the file when its window gets
focus, and reads it again when it has changed. A strip then says what changed:
series added, changed or removed. *Dismiss* hides it.

**When the file can't be read.** A file that doesn't parse, such as one with a
bad line, locks the Library. The strip names the reason and the line. The list
still shows the series as they last were, but nothing can be changed until the
file is fixed. *Open file* opens it in the system's handler, and *Reload* reads it
again.

**Show.** The *Show* button on the file bar opens the file as it is on disk right
now, read-only, with its YAML coloured. *Copy* copies the text, and *Open file*
opens the file itself in the system's editor. The button stays disabled until the
file exists.

**What the app writes.** Besides the series and the edits you make:

- `output-dir`. The first time the Library is read after the app starts, if the
  file names no output folder, the app writes the download folder from your
  Options into the file's `defaults`. Creating the file with its first series
  does the same. *Browse…* under *Save · for every series* changes it. If you
  delete the key by hand while the app is open, it isn't written back until the
  next launch.
- `series.cache.json`, next to the file. It keeps each series' first name and
  folder, its chapter count and the result of its last run. Each save merges what
  is on disk first, so the app and a command-line run can share it. Deleting it is
  safe, and the next update rebuilds it, but it forgets the names: a series the site
  has since renamed then takes the new name and downloads into a new folder. For a
  title link of xcomic.me or comik.to it also keeps the source the first update took,
  and the group it took that under.
  The [command line guide](cli.md#library) has the details.

## Mobile app (iOS and Android)

The app also runs on phones and tablets: iOS 16 or newer, and Android 11 or
newer. It's the desktop app's series flow in a touch layout, with the differences
below. For installing it see the [README](../README.md#installing-the-mobile-app)
and [Installing and verifying the mobile app](#installing-and-verifying-the-mobile-app)
below.

<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/21-mobile-dark.webp">
  <img alt="The phone app on an iPhone and an Android phone: a series' chapter list with 24 chapters selected, and a finished run with its Open in Files and Share buttons" src="../assets/screenshots/21-mobile-light.webp" width="600">
</picture>

</div>

On a phone the window shows one panel at a time: the chapter list, the *Activity*
tab, and *Options* in a sheet from the header. The chapter list fills the screen
edge to edge, and a phone stays in portrait. On a tablet, wider than 700 px, the
chapter list sits beside the activity and the download bar, and *Options* is a
side panel; a tablet turns with the screen. The chapter rows are big enough to tap.

- **Load and pick chapters** as on desktop: paste a series' link, then select
  chapters by range or by tapping. The language and scanlation group selectors
  appear when the site offers them.
- **Series loaded before.** The arrow in the URL box lists them without bringing up the
  keyboard; tap the box to type and filter, and tap a series to load it. Every row has
  its ×, and *Clear history*, tapped twice, removes them all. Right after a ×, a tap on
  that same spot doesn't count for *Clear history*: tap it elsewhere, or pause for a
  second first. Tap outside the list, the arrow again or Android's Back to close it. The
  history stays in the app's private storage.
- **Pack as** offers *Chapters*, *Merged* and *Volumes*. There's no *One file*.
  The format list is the same as on desktop: CBZ, CBR, image folders, EPUB and PDF.
  A new install on iPhone or iPad starts with EPUB; Android starts with CBZ, as the
  command line does. A format you've chosen is kept. On iPhone and iPad, with EPUB and
  *Chapters* or *Merged*, the *Options* panel adds a hint under *Pack as*: Books shows
  each chapter as its own book, so *Volumes* gives fewer, longer ones. Nothing changes
  on its own.
- **Where the files go.** There's no folder picker, and the output folder is fixed:
  - **iPhone and iPad:** the app's *Documents* folder, in the Files app under
    *On My iPhone* (or *On My iPad*) → *Manga Downloader*.
  - **Android:** the *Download/Manga Downloader* folder, in your file manager.

  *Series folders* still works inside that folder. The *Options* folder line, the
  dock and the activity summary show that place as the Files app names it, such as
  `Files › On My iPhone › Manga Downloader` on iPhone and iPad, or
  `Download › Manga Downloader` on Android, with a series folder after it.
- **Open in Files** opens the Files app at the downloads folder (*On My iPhone* →
  *Manga Downloader* on iPhone and iPad, or *Download/Manga Downloader* in Android's
  Files), or at the series folder with *Series folders* on. It's offered after any
  run, raw output included, in the run summary and, on a phone, in the dock between
  *Options* and *Download* while no run is going. If Files can't open the folder, on
  iPhone and iPad the share sheet opens instead: with the saved files, or with the
  folder itself when nothing was saved. On Android, the phone's storage root opens
  first, and only if that fails too, the share sheet with the saved files. The phone's
  dock shows it as a folder button, icon only.
- **Add to Books** is on iPhone and iPad, for EPUB and PDF files. Once a run ends,
  each chapter or volume in *Activity* has a book button at the end of its row, for
  the files the run saved and for the files *Skip existing files* found already in
  the folder. Tapping it opens the share sheet with that one file: choose Books to
  add it. The file stays in the app and the button stays too, so you can send it
  again, or to another app. Rows that failed get no button.
- **Share** sends the last run's files to another app through the system share
  sheet, such as a CBZ to a reader. It's in the run summary, after *Open in Files*,
  for every format. Raw folder output can't be shared, since its files are folders,
  so the button isn't offered after one.
- **Open a link from another app.** On Android, share a series' link from your
  browser to Manga Downloader. On iPhone and iPad, choose Manga Downloader in the
  share sheet of Safari or another app. The first link in the shared text loads
  the series. Any open *Options*, *Settings* or *Log* sheet closes, and the phone
  shows the chapter list. A link that arrives while a series loads or a download
  runs waits in the URL box, and a link already loaded isn't loaded again.
- **Sites that need a browser** aren't available, except those the README marks
  as working on phones too: the app says so when you load one.
- **Convert to JPEG** starts with *AVIF* and *SVG* both off in the mobile app,
  since its AVIF decoder is too slow there. EPUB and PDF always convert AVIF pages, and PDF
  converts WebP too, whatever the switch says. If an AVIF chapter shows blank
  pages on your e-reader, tick *AVIF* under *Convert to JPEG*. With all three
  formats off, pages that come cut in two aren't joined in CBZ, CBR or Folder
  output: tick any of them to join them.
- **Chapters at once** starts at 2 and **Pages at once** at 4 in the mobile app,
  rather than 5 and 10, to go easier on the phone and its connection. The
  maximums are the same.
- **The Library isn't in the mobile app.** Keep your list of series in the desktop
  app or on the command line for now.
- **Settings** has the app's language and, from version 30.1.0, the update check, but no
  start screen choice. From that version the app checks when it starts, and once more
  when you return to it and its last check is over a day old. When a newer release is
  out, tap the yellow *!* next to the version. On Android the notice links to the
  release's APK, which you open to install (Obtainium can do it too). On iPhone and
  iPad it tells you to update in AltStore or SideStore; if the app came from AltStore
  PAL, it tells you of a version only once AltStore PAL has it. The app never
  installs an update itself. Before version 30.1.0 the mobile apps don't check: install
  a newer APK, or update through AltStore or SideStore.
- **Downloads and the screen.** The screen stays on while a download runs, on both
  systems. Android also keeps the download running in the background, with a
  notification that shows its progress, *Downloading: 3 of 12 done*, until the
  download ends or is cancelled. On iPhone and iPad the app needs to stay open:
  when you leave it, iOS pauses the download.
- **Privacy.** Apart from the update check, the mobile apps send nothing to the
  project. The [privacy policy](privacy.md) covers them, including where the files
  are kept and what backups can include.

### Installing and verifying the mobile app

Get the mobile apps only from the [GitHub releases](https://github.com/elboletaire/manga-downloader/releases)
and from the AltStore source on [mangadownloader.cat](https://mangadownloader.cat). They aren't on the App Store or Google
Play, and any listing there isn't ours.

Each release has a tag such as `v28.0.1`, and the file names below carry it as
`<tag>`.

**Android.** Every release attaches an APK for each kind of processor:
`manga-downloader-android-<tag>-arm64.apk` for most phones, and
`manga-downloader-android-<tag>-x86_64.apk` for Chromebooks and emulators. Open
the APK from your browser or file manager to install it; Android asks once for
permission to install from that app (*Install unknown apps*), and may warn that
the app comes from an unknown source.

To update, install the newer APK over the old one. Every APK is signed with the
same key, so the app keeps its files and settings. [Obtainium](https://github.com/ImranR98/Obtainium)
does this for you: add `https://github.com/elboletaire/manga-downloader` and set
its APK filter to `arm64`, so it picks the phone's build.

That key's SHA-256 fingerprint is `5B:5D:68:DE:BA:DC:A6:75:23:0C:10:5A:25:E4:DD:CC:BF:0C:4F:B4:8C:D7:80:F0:B0:86:46:30:FA:A0:FA:43`. To check an APK,
print its certificate with `apksigner verify --print-certs` (from the Android SDK's
build-tools) or with an APK verifier app that shows the signing certificate's
SHA-256. `apksigner` prints lowercase hex without colons, so compare ignoring colons
and case. Compare with the fingerprint in this guide and the README, outside the
release: the release's `manga-downloader-android-<tag>-certificate.txt` is only a copy
for convenience, since it comes from the same release as the APK.

**iPhone and iPad.** The IPA isn't signed for your device: AltStore Classic or
SideStore (free apps that install it with your own Apple ID) sign it when they
install it. AltStore PAL installs only apps Apple has notarized, which this one isn't, so use AltStore Classic.
Add the source in AltStore Classic or SideStore with `https://mangadownloader.cat/altstore.json`,
then install Manga Downloader from it. Both need a computer the first time, to
set them up. The source lists the newest release only.
You can also download `manga-downloader-ios-<tag>.ipa` from the release and open it
in AltStore Classic or SideStore.

With a free Apple ID, the signature lasts 7 days, and then the app stops opening
until it's signed again. AltStore and SideStore sign it again when they can reach
their helper (on a computer, or on the device itself); the app's files and settings
stay. When they ask whether to install the app's extensions, say yes: the Share
extension is what puts Manga Downloader in the share sheet, and without it *Share*
from other apps doesn't offer the app.

**Checking the files.** Every release has `manga-downloader-mobile-<tag>-SHA256SUMS.txt`,
with the checksums of the APKs, the IPA and the certificate file. In the folder you
downloaded them to, run `sha256sum -c --ignore-missing manga-downloader-mobile-<tag>-SHA256SUMS.txt`
(on macOS, `shasum -a 256 -c --ignore-missing manga-downloader-mobile-<tag>-SHA256SUMS.txt`).
The APKs and the IPA also carry build provenance: `gh attestation verify <file> -R elboletaire/manga-downloader`
(with the [GitHub CLI](https://cli.github.com)) shows that the release workflow of
this repository built the file.

## Reporting a problem

*Report this problem* opens the project's bug report form with part of it already
filled in. The button is in three places:

- under the message of a series that doesn't load, after *Try again*. A site that
  needs a desktop browser, loaded on a phone, gets no button: that's a known limit.
- in the summary of a download, when a chapter failed or the download stopped with
  an error.
- at the end of *Settings*, as *Report a problem*, whatever the app is doing.

When the app knows of a newer version, the button opens the
[update notice](#settings-and-the-update-check) first, saying that the newer version
may already fix the problem. Update as it says, or press *Report it anyway* to go on to
the form. Closing the notice reports nothing.

Pressing the button, or *Report it anyway*, does two things:

1. It copies the whole log to the clipboard.
2. It opens the bug report form on GitHub in your browser, with the title and three
   fields filled in. The title is the newest error's message, after the series' host when
   that error came from the series; without an error it's the form's own "[Bug]: ". The fields: the series'
   link (from the Library, the library update's log and no link), the app's version with
   your system, and the end of the log.

Then pick the dropdowns, write the steps and what happened, and submit the form,
which needs a GitHub account. Nothing is posted until you submit it, and the issue is
public once you do.

When the app read the page and no supported site matched it ("site not recognised"), the
button is labelled *Request this site* and opens the *New site request* form instead,
since that's a site to add and not a bug. The form has its title, the site name (the
link's host), the series link (without a user name or password) and, under additional
context, the app's version with your system filled in. It gets no log, and nothing is
copied to the clipboard. The bug report form stays for a page the app couldn't load,
even when the message is the same, for a site that needs a desktop browser on a phone
(reported from *Settings*), and for the Library.

If the form opens empty, as it can in GitHub's own app on a phone, paste the log into
the form's *Log or output* box: it's already on the clipboard. If the app couldn't
copy it, the note under the button says so: open the *Log*, press *Copy* and paste.

A short log goes into the form whole. Of a long one the form gets the warnings and
errors first, then the newest lines, under a line saying that older lines were left
out; the clipboard has them all. In the form your home folder is written as `~`, and
a user name or password in the link is left out. The copy on the clipboard is the log
as it is, so read it before you paste it. The [privacy policy](privacy.md#reporting-a-problem)
says what GitHub receives, and when.

The command line has no such button, as its output can be copied from the terminal.

## Settings and the update check

The gear icon (below the URL box on the start screen, in the header of the full
app) or Ctrl+, / ⌘, opens Settings: the app's language (English, Español,
Català or 日本語), whether it opens with the simple start screen or on the
Library, and whether it checks for new versions at startup. The start screen
settings are app-only, as the CLI has no views to open on.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/13-settings-dark.webp">
  <img alt="The Settings dialog, with the app's language, the start screen and the update check" src="../assets/screenshots/13-settings-light.webp">
</picture>

When a newer release is out, a yellow *!* next to the version in the status bar
links to it. If the app was installed by the Windows installer or the Linux
`install.sh`, or on macOS sits in a folder you can write to, the *!* opens a
dialog instead that updates the app in one click, after checking the download
against the release's checksums. The Homebrew cask's copy keeps the link, since
`brew upgrade` updates it. A copy that keeps the link still gets the dialog when
you [report a problem](#reporting-a-problem), with *Open release page* in place of
the update. If the new version needs a newer macOS than yours,
the update stops before anything is replaced, says which macOS it needs, and the
current app stays installed.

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
