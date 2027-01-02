# Command line guide

Every flag and behaviour of `manga-downloader`, with the [table of all
flags](#options) at the end. For installing it see the
[README](../README.md#installing-the-command-line-tool).

## Usage

~~~bash
manga-downloader [flags] [url] [chapters]
~~~

- `url` is the manga's **index page**, the page that lists all its chapters.
  The URL of a single chapter works too: it resolves to the whole series.
- `chapters` is a comma-separated list of numbers and ranges, such as
  `1,3,5-10`, or `all` for every chapter. `1000-` is chapter 1000 and up. Leave
  it out and the tool asks whether to download the whole series, defaulting to
  "no"; `all` skips the question, as cron jobs and Docker runs without a
  terminal need.
  A chapter link with no range downloads that chapter, without the question
  (on mangafire.to, a volume link downloads that volume); give a range, or
  `all`, for others. Sites that can't tell which chapter a link names still
  ask. The link is matched by the release it names, never by the number in
  its URL, so when several groups or languages released that chapter, only
  the linked one is downloaded. If it isn't in the listing (another language
  or group, or locked), the tool says so and asks about the whole series.
  With `--volumes` and no range, the volume that chapter is in is downloaded
  (`auto` uses the volume the site files it under, a range spec the group its
  number falls in, and `parts` the parts of that chapter). A chapter in no
  volume is saved as a chapter file, as before, and so is `--bundle`, which
  has no volume to expand to; give a range to pack other volumes. On mangafire.to a volume link lists its
  volume's language and a chapter link its chapter's, unless `--language` is
  given; `--language all` lists every language.

Arguments aren't positional, so `manga-downloader 1-50 [url]` works too.
`list` and `library` are subcommands: see [Listing a series](#listing-a-series)
and [Library](#library).

Chapters the site marks as locked (coins, early access or members-only) are
skipped, with a line saying which.

Without a range, the question looks like this:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/demos/prompt.gif">
  <img alt="The command line asking whether to download every chapter of a series, then downloading them" src="../assets/demos/prompt-light.gif">
</picture>

## Listing a series

`list` prints what a series offers without downloading anything: each
chapter's number, title, language, group, volume and whether it's locked, the
languages and groups `--language` and `--scanlator` take, and the site's
volumes as a `--volumes` value.

~~~bash
manga-downloader list https://mangadex.org/title/a1c7c817-4e59-43b7-9365-09675a149a6f
~~~

`--language` and `--scanlator` filter the listing as they filter a download,
so it shows what the download would take. `--json` prints it as JSON on
stdout, for scripts, with messages and errors on stderr:

~~~json
{
  "title": "Fire Punch",
  "grabber": "Inmanga",
  "chapters": [
    { "id": "87A4882C-1FA2-4162-B335-C1EA75EB477A", "number": 1, "title": "Capítulo 1" }
  ],
  "languages": null,
  "scanlators": null,
  "volumes": ""
}
~~~

A chapter's `id` is the release's ID on the site, left out on sites whose
grabber has none; `language`, `group`, `volume`, `locked` and `unnumbered` are
left out when empty. `group` names the release's groups for display, and
`groups` lists them apart, each one a value `--scanlator` takes (a group's name
can hold a comma, so splitting `group` isn't safe). `languages` and
`scanlators` are `null` when the site doesn't list that filter, else
`{"values": [...], "all": true}`, plus `current`, the value listed when no
filter is set, on sites that list one edition at a time. The desktop app has
no `list`: its chapter panel shows the same listing.

## Library

`library` keeps a list of series up to date. It reads a `series.yaml`, updates
every series in it one after another, and downloads the chapters each one
doesn't have yet. Run it again later and it only fetches what's new.

~~~bash
manga-downloader library [flags] [file]
~~~

The file is `series.yaml` in the config folder, unless you name another:

- Linux: `$XDG_CONFIG_HOME/manga-downloader/series.yaml`, or
  `~/.config/manga-downloader/series.yaml` when `XDG_CONFIG_HOME` is unset.
- macOS: `~/Library/Application Support/manga-downloader/series.yaml`.
- Windows: `%AppData%\manga-downloader\series.yaml`.
- Docker: `/home/manga/.config/manga-downloader/series.yaml`.

The file holds a `defaults` map and a `series` list. The defaults are the settings
every series takes, written with the long names of the [options](#options)
table. Each series is a URL, or a map with a `url` and its own settings:

~~~yaml
defaults:
  format: epub
  language: en
  output-dir: ~/Manga
  filename-template: "{{.Series}} - {{pad .Number 4}}"

series:
  # takes the defaults
  - https://mangadex.org/title/a1c7c817-4e59-43b7-9365-09675a149a6f/one-piece
  # the defaults, but Spanish
  - url: https://mangadex.org/title/a25e46ec-30f7-4db6-89df-cacbc1d9a900
    language: es
  # the defaults, but its own folder
  - url: https://inmanga.com/ver/manga/One-Piece/dfc7ecb5-e9b3-4aa5-a61b-a498993cd935
    output-dir: ./One-Piece-inmanga
~~~

The desktop app's [Library tab](app.md#library) edits this same file. It writes
`output-dir` into the file's `defaults` the first time it reads a file that names
none, and it shares the `series.cache.json` next to the file with this command.

The settings resolve in three layers, the last one winning: the file's
`defaults`, then the flags typed on the command line, then the series' own
settings. Flags typed on the command line are the download flags of this
guide, with the same names and values, except the ones a library refuses
(below); `manga-downloader library --help` lists them.

Without `chapters` on its entry, every run downloads every chapter the listing
has, and skips the files already in the output folder (as `--skip-existing` does). Each series
is saved in its own folder inside the output folder: `--series-folder` is on by
default in a library (the flag's help shows the default of the download
command, off). Turn it off with `series-folder: false` in the file, or
`--series-folder=false` on the command line.

A series can set `chapters` on its entry to download only some of its chapters:
`chapters: "1000-"` takes chapter 1000 and up, `chapters: 1-10,12` takes those,
and a bare number works too. It takes the chapters argument's syntax, `N-` included,
and only on an entry: `defaults:` refuses it ("chapter numbers belong to one
series"), and the `library` command has no flag for it. A value it can't read
marks the entry invalid, such as `invalid chapters "abc": write them like 1-10,12
or 1000-`, and that series is skipped.

With a range set, only the chapters in it download. Releases without a real chapter
number (unnumbered ones and whole-volume releases) are left out, and the run says
how many ("N releases without a chapter number left out"). "N chapters listed" and
"latest ch." still cover the whole listing; the files and locked counts and the
"N of M chapters to download" line cover the range. A range that matches nothing
isn't an error: the series reads up to date and keeps its previous files count.
`library status` prints a `chapters 1000-` line for it, and narrowing a range later
deletes nothing.

With volumes (`volumes` in the file, or `--volumes`), the range filters before the
chapters are grouped, so a volume starting before the range packs only its chapters
from it, and its default name says so (`Series Vol. 98 (1000-1005)`). If the whole
volume's file exists from before the range was set (`Series Vol. 100 (995-1005)`),
the partial one is written next to it, as the names differ.

A library keeps each series' first name, for its folder and its file names,
even if the site later renames it. The run writes `series.cache.json` next to
the `series.yaml`: for each series, by its URL and language, the name it's kept
under, the site's current title, its folder, its chapter count, and what its
last run found: the files it has, its latest chapter, its locked chapters and
how the run went. [`library status`](#library-status) prints it. The program
writes it, never you. A missing or unreadable file
is rebuilt by the next run, and a cache written by a newer version is left alone.
Deleting it is safe, but forgets those names: a series the site has renamed then
takes the new name and downloads its chapters again, into a new folder. Editing
an entry's URL forgets that series' name in the same way. The URL is compared as
written, with its spaces trimmed, so another spelling of it is another series.

Changing the language, on the entry, in `defaults:` or with a typed `--language`,
makes the series use that language's own kept name. The other language's name
stays in the cache until its URL leaves the file.

A title link of xcomic.me or comik.to loads one of the title's sources. The cache also
keeps the source the first update took and the `scanlator:` it took it under
(`sourceScanlator`), so a later update stays on it even when another source grows
longer. While the entry keeps that `scanlator:`, a kept source gone from the site fails
the series. After a change of `scanlator:`, the series stays on the kept source if the
new value still allows it, and takes the longest one it allows otherwise.

Some flags make no sense for a library, so a library refuses them, in the file
and on the command line: `bundle` (a bundle's file name holds its chapter
range, so each new chapter would download the whole series again into a new
file), `skip-existing` (it's always on, so `false` would be ignored), and
`range` and `ranges` (a library downloads every chapter, unless its entry sets
`chapters`).
`browser-visible` applies to the whole run, so it goes in `defaults` or on the
command line, not in a series.

A bad series is reported and skipped, at its turn, while the others still
update. A series whose URL isn't an http or https address is one too. A problem
with the file as a whole, or with its defaults or the flags typed, stops the run
before anything is fetched. Keys are the long flag names: an unknown one is an
error, and so is a `filename-template` that isn't quoted, as an unquoted
`{{.Series}}` is a YAML flow map.

A relative `output-dir` in the file is relative to the file's folder, not to
the working directory, and `~` is your home folder.

A site that needs a person (a puzzle or a check the browser didn't pass on its
own) fails the series, or the chapter whose pages it was loading, with "needs a
person to pass a check in the browser" (a timeout says so too, with its cause).
A library never waits for you. A chapter that fails that way counts as failed
in the summary, which reads `N failed`. The browser stays open for the whole
run, so a check passed for one series serves the others of the same site.

When a check goes unsolved three times in a row (its window timed out or was
closed), it isn't opened again for that series: the chapters left fail with
"skipped: the browser check went unsolved three times in a row", without being
fetched. The count starts over with each series. A plain download does the same
for its chapters left, and running it again tries the check again.

The run prints each series as it goes, then a summary with one line per
series, in the file's order:

~~~text
Library: 3 series, 1 failed
  ok      One Piece (mangadex.org)          2 saved, 1098 already there
  ok      Berserk (mangadex.org)            up to date (380 already there), 3 locked
  failed  Omniscient Reader (toonily.com)   1 saved, 1 failed, 266 already there
~~~

It exits with `0` when every series is up to date or updated (locked chapters
and nothing new are fine), and with `1` when a series failed, a chapter failed
or a series was invalid. A file that doesn't exist or can't be read exits with
`1` too, before anything is fetched, and a file that lists no series exits with
`0`. Ctrl+C stops the run at once, with the usual exit code for an interrupt,
and prints no summary.

Under a series' title the run prints "N of M chapters to download" once the series'
plan is known: N are left after skip-existing, out of the M listed. Each change after that
prints a "d/t chapters done" mark: d chapters ended, out of the t still to download.

A cron job that updates the library every morning, logging to a file:

~~~bash
0 6 * * * manga-downloader library >> ~/manga-library.log 2>&1
~~~

In Docker, mount the config folder as well as the output folder. The image's
entrypoint passes `-o /downloads`, which counts as a typed flag: it overrides
the file's `output-dir` defaults, but not a series' own `output-dir`. A relative
`output-dir` written in the file resolves inside the mounted config folder
(`/home/manga/.config/manga-downloader/...`), not under `/downloads`, so leave
`output-dir` out of the file to write to `/downloads`.

~~~bash
docker run --rm -v "$PWD:/downloads" \
    -v ~/.config/manga-downloader:/home/manga/.config/manga-downloader \
    elboletaire/manga-downloader library
~~~

### Library status

`library status [file]` prints each series of the `series.yaml` with what the
library holds, from the `series.cache.json` next to it. It makes no request and
downloads nothing, so it's the quick way to see the state of a library. The file
is the argument, or the config folder's `series.yaml`, as for `library`. A file
named `status` is given with a path, such as `library ./status`, since the word
itself is this subcommand.

~~~bash
manga-downloader library status
manga-downloader library status --language es
~~~

A series without a language of its own is kept under the language the update
was run with, so give the same `--language` the update was run with (`-l`, or
the `language` of the file's `defaults`, which needs no flag) to see what that
update recorded.

Each series prints its index, its title (or its URL until a run names it) and
host, then what the cache holds: its files, or its chapters listed when no file
count is known yet, its latest chapter and its locked chapters, when it was last
updated and how that went, and its folder. A series the cache doesn't know reads
`never updated`, and an invalid entry is printed with its reason, as a run
prints it. A missing cache is the same as an empty one. The command exits with
`0` unless the file is missing or can't be read, or its defaults are invalid.
The desktop app has no `status`: its Library rows show the same.

~~~text
[1/2] One Piece (mangadex.org)
  142 files, latest ch. 1100.5, 2 locked
  last update 1 day ago: ok
  folder One-Piece
[2/2] https://inmanga.com/ver/manga/One-Piece/dfc7ecb5-e9b3-4aa5-a61b-a498993cd935
  never updated
~~~

## Language and scanlation group

Some sites, such as MangaDex, list each chapter once per language. Use
`--language` to download only one of them:

~~~bash
manga-downloader --language es https://mangadex.org/title/a1c7c817-4e59-43b7-9365-09675a149a6f 1-10
~~~

On sites that list several languages, `--language all` downloads every one of them.

Some sites host several scanlation groups' versions of the same chapter. By
default every release is kept, and each one is told apart by its group: the
chapter list shows the group, and `{{.Group}}` in `--filename-template` names
it. Use `--scanlator <name>` to keep only one group's releases (the name is
matched ignoring case; an unknown one lists the groups the series has), or
`--scanlator all` for every group, which is the same as the default. Releases
that name no group are left out whenever a group is selected.

A title link of xcomic.me or comik.to lists one source, the longest in the language
by default. `--scanlator '#token'` picks another source by its token, and a source with
no group is named by that token in the file names, as `[#3gk8o]`. A source with a group
chosen by its token is named by both, as `[Asura Scans #z78nxl]`, so moving to or from
the token downloads its chapters again under the other name. Outside a library nothing
remembers the source: when one group has several, a later `--skip-existing` run can
continue from another of them, so choose it by its token to stay on one.

The default file name adds the release's group in brackets when it names one
(`One Piece 5 - Chapter 5 [Alpha]`), so each release keeps its own file. A
template without `{{.Group}}` only tells the releases apart by a version
suffix (`v2`, `v3`…), in no particular group order.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/demos/groups.gif">
  <img alt="The command line downloading a series with several scanlation groups per chapter, with the group in brackets after each title and a long title cut with an ellipsis, then again with --scanlator keeping one group's releases" src="../assets/demos/groups-light.gif">
</picture>

Manga Plus publishes **one edition per language**, and their chapter lists
differ: some list the whole series, others only a handful of chapters. A URL
points at one edition, and `--language` downloads another one instead
(`--language en` on a Spanish URL downloads the English edition).

Anime-Sama also lists **one edition per URL**: a series' scans, its specials or
colour edition (`scan_special`, `scan_noir-et-blanc`...) and each language (`vf`,
`va`) are separate lists. A series page downloads its first scan edition and
names the others; paste an edition's URL for it, and `--language va` (or `en`)
on a French URL downloads the English edition when the site has one.

## Bundling and output format

`--bundle` packs every chapter you asked for into one file, with a folder per
chapter inside, and `--format` picks what's written: CBZ (the default), CBR,
EPUB, PDF, or `raw` for plain image folders. EPUB pages turn right to left
unless `--reading-direction ltr` says otherwise; for PDF, `--reading-direction`
sets the viewer preference (`/Direction`) that orders two-page spreads in
readers that honour it. PDF pages are sized at 1 pixel = 1 point (roughly
50×74 cm for a typical scan, scaled down only above the 14,400 pt PDF 1.4
limit).

With an open range such as `1000-`, the bundle is named up to the last listed
chapter (`1000-1150`), as `all` is, so a later run with newer chapters writes a
new bundle.

~~~bash
# all chapters in a single CBZ, one folder per chapter inside it, numbered in
# reading order ("001 Chapter 0001", "002 Chapter 0001.5")
manga-downloader --bundle [url] 1-8

# CBR archives instead of CBZ files, for readers that prefer RAR
manga-downloader --format cbr [url] 1-8

# plain image folders instead of CBZ files
manga-downloader --format raw [url] 1-8

# EPUB e-books, read left to right (western comics)
manga-downloader --format epub --reading-direction ltr [url] 1-8

# PDF files
manga-downloader --format pdf [url] 1-8
~~~

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/demos/bundle.gif">
  <img alt="The same chapters downloaded with --bundle, packed into a single CBZ file" src="../assets/demos/bundle-light.gif">
</picture>

## Volumes

`--volumes` packs one file per volume. `no` packs one file per chapter, as leaving
the flag out does (`none`, `off` and `false` work too, in any case). `auto` uses
the volumes the site files chapters under (not every site lists them); otherwise
give the chapters of each volume, separated by slashes, in the chapter range syntax
(closed ranges only, so no `N-`):

~~~bash
manga-downloader --volumes 1-7/8-16 [url] 1-20
~~~

That writes `Series Vol. 01 (1-7).cbz` and `Series Vol. 02 (8-16).cbz` (`.cbr`
with `--format cbr`, `.epub` with `--format epub`, `.pdf` with `--format pdf`), with a folder per chapter
inside (multi-chapter PDFs add chapter outline bookmarks). The parentheses list the chapters in the file as runs of the site's list
(`(1-10,13-28)` when 11 and 12 aren't in the volume, `(1,3)` when 2 failed), so
two groupings of one volume number don't collide. Chapters 17 to 20, outside
every volume, get one file each. The chapters argument still picks what's
downloaded: a volume holds only the chapters of it you asked for. A group can give
its volume number with `N:`, and the groups after it count on from there:

~~~bash
manga-downloader --volumes 16:112-114/115-118 [url] 112-118
~~~

That's volumes 16 and 17. An empty group also skips a number (`1-7//20-30` has
no volume 2), and `--volumes` can't be combined with `--bundle`.

`parts` packs the parts of a chapter (the releases sharing its number, group and language,
like 19-① and 19-②) into one file named after the chapter, with a folder per part:

~~~bash
manga-downloader --volumes parts [url] 18-19
~~~

That writes `Series 19 - Chapter 19 [Group].cbz` next to the chapters without parts.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/demos/volumes.gif">
  <img alt="The command line downloading thirteen chapters with --volumes auto, packed into one CBZ file per volume" src="../assets/demos/volumes-light.gif">
</picture>

## Image conversion

Most e-readers can't display AVIF, so a chapter with AVIF pages looks empty on
the device even though the download succeeded. **AVIF pages are converted to
JPEG by default**, and so are SVG pages (see below). WebP renders fine in phone
apps but is unreliable on e-ink, so converting it is opt-in:

~~~bash
manga-downloader --convert-images avif,webp,svg [url] 1-10   # strict e-ink setup
manga-downloader --convert-images none [url] 1-10            # keep pages untouched
~~~

The value is the whole list of formats to convert (`avif`, `webp` and `svg`;
the default is `avif,svg`), not an addition to the default: with
`--convert-images avif,webp`, SVG pages aren't converted.

JPEG, PNG and GIF pages are never re-encoded by `--convert-images`, except the
pages that come cut in two (see below). If a page fails to convert, it's kept as
it was and a warning is shown, so the rest of the chapter isn't lost.

Some sites serve a page as an SVG file that only stacks image tiles. With `svg`
in the list, such a page is flattened into one JPEG at `--jpeg-quality`. Without
it (or with `none`), the page is saved as the site served it, as `NNN.svg`: use
that to keep the original files, after checking that your reader opens SVG. An
SVG holding anything else (drawings, text, linked files) can't be flattened, so
it's kept as it is with a warning, and nothing is fetched from it.

Some scanlation groups upload each manga page cut in two: a tall image and a
short one that together make the whole page. When most of a chapter is made of
such pairs, each pair is joined into one JPEG at `--jpeg-quality`, on any site,
and a line says how many pages were joined. Webtoon strips and whole pages are
never joined. If a pair fails to join, both pages are kept as they were, with a
warning. To keep the pages as the site served them, use `--convert-images none`
with CBZ, CBR or raw output: nothing is joined then. A chapter with SVG pages is
also left alone when `svg` isn't in the list.

`--compress` is for file size instead: it re-encodes JPEG, PNG, WebP and AVIF
pages to JPEG, but only when the JPEG comes out smaller, and keeps the original
otherwise (flat artwork is often smaller as a PNG). GIF pages are left alone,
since re-encoding one keeps only its first frame, and so are SVG pages, which
only `--convert-images` flattens. It works with any
`--convert-images` value, and doesn't resize pages. A format `--convert-images`
asks for is always converted, whatever the size.

`--jpeg-quality` (1-100, default 90) sets the quality of every page written as
JPEG, by `--convert-images` and `--compress` alike. JPEG pages only shrink
noticeably at a lower quality, so `--compress --jpeg-quality 70` is the setting
to try on a JPEG-heavy site; at 90 most of them come out bigger and are kept.

EPUB is an exception, since readers can't show AVIF or SVG pages at all: both
are always converted for it, even with `--convert-images none`, and pages cut in
two are always joined. A page an EPUB
can't show (anything but JPEG, PNG, GIF or WebP, such as an AVIF that failed to
convert) is left out with a warning instead of being kept.

PDF converts AVIF, WebP and SVG pages to JPEG automatically (even with
`--convert-images none`), always joins pages cut in two, embeds JPEG directly
and PNG/GIF losslessly (animated GIFs keep only their first frame), and skips
unreadable pages with a warning.

> [!NOTE]
> The AVIF decoder is embedded as WebAssembly, so you don't need to install any
> system library. It's slower on the 32-bit builds (`linux-386` and
> `windows-32bit-legacy`), so use `--convert-images none` there if speed
> matters.

## Skipping pages

Scanlation groups often reserve a page or two of every chapter for their own
credits or ads. `--skip-pages` drops them, using the same range syntax as the
chapter argument (but not its open `N-`), applied to each chapter's pages:

~~~bash
manga-downloader --skip-pages 2 [url] 1100-1110       # just the credits page
manga-downloader --skip-pages 2,5-7 [url] 1100-1110   # several at once
~~~

Pages count from 1, and **negative positions count backwards from the end of
the chapter**: `-1` is its last page, `-3--1` the last three. They're resolved
per chapter, so `-1` means each chapter's own last page however long it is:

~~~bash
manga-downloader --skip-pages 2,-1 [url] 1100-1110    # one at each end
~~~

The pages are dropped **before** they're downloaded, so they cost no time or
bandwidth, and a page that's broken on the site's end can't fail the chapter
around it — which is the only way to download a chapter whose page 404s.

The archive is still numbered `000`, `001`, … in order, with no holes left by
the skipped pages. A position the chapter doesn't have is ignored.

Positions count the pages the site serves, before any that come cut in two are
joined (see [Image conversion](#image-conversion)): on such a chapter, the two
halves of a page are two positions.

> [!TIP]
> Both `--skip-pages -1` and `--skip-pages=-1` work: the value right after the
> flag is taken verbatim, dash and all. Use the `=` form if a shell or a
> wrapper script trips on the leading dash.

A chapter whose pages are all one repeated image fails with "all N pages are
the same image, probably the host's placeholder" and isn't saved. That's
usually an image host serving a "not available" picture for every page, which
`--skip-pages` can't fix.

## File names

Use `--filename-template` to change file names. It takes a
[Go text/template][go template] string, and the default is:

~~~
{{.Series}} {{.Number}} - {{.Title}}{{if .Group}} [{{.Group}}]{{end}}{{if gt .Version 1}} v{{.Version}}{{end}}
~~~

`{{.Title}}` is the chapter's label: its title, or `Chapter 12` when the site
gives none. `{{.SiteTitle}}` is the site's own title alone, empty when it gives
none and for a volume or a bundle.

`{{.Group}}` is the scanlation group that made the release (empty when the site
doesn't say). A volume or a bundle gets its group only when all of its chapters
were made by the same one, so mixed groups leave it empty.

`{{.Version}}` counts the files that would share a name, so the second one is
`X v2`, the third `X v3`, and so on. A template that leaves it out still gets
the suffix when names collide, so `{{.Series}} {{.Number}} [{{.Group}}]` never
overwrites a release. `{{.Volume}}` is the volume number (0 when the site
doesn't say); `{{printf "%02d" .Volume}}` pads it.

Volume files (`--volumes`) get their own default name while the template is
left as is:

~~~
{{.Series}} Vol. {{printf "%02d" .Volume}}{{if .Number}} ({{.Number}}){{end}}{{if .Group}} [{{.Group}}]{{end}}{{if gt .Version 1}} v{{.Version}}{{end}}
~~~

A custom template names them too, with `{{.Number}}` being the runs the volume
holds (`1-7`, or `1-10,13-28` when it has a gap) and `{{.Title}}` `Vol. 01`.
`{{.Number}}` is empty for a volume a site serves whole (a mangafire.to volume
link), which holds no chapter numbers.

`pad` zero-pads a number's whole part and keeps its decimals: `{{pad .Number 4}}`
is `0005` for chapter 5 and `0010.5` for 10.5. This template, for instance,
names chapters with a padded label, the way older versions named MangaDex
downloads (with `Capítulo` in place of `Chapter` for InManga):

~~~
{{.Series}} {{.Number}} - Chapter {{pad .Number 4}}{{if .SiteTitle}} {{.SiteTitle}}{{end}}{{if .Group}} [{{.Group}}]{{end}}{{if gt .Version 1}} v{{.Version}}{{end}}
~~~

Whatever the template and the site's titles hold, a name is made valid on
Windows, macOS, Linux and Android:

- `/`, `\`, `<`, `>`, `|`, `*` and control characters become `_`, `:` becomes
  `;`, `?` becomes `¿` and `"` becomes `'`. A `/` typed in the template is
  replaced too, so a template can't make subfolders (use `--series-folder`).
- A leading dot becomes `_`, so the file isn't hidden.
- A name Windows reserves (`CON`, `NUL`, `COM1`, …) gets a `_`: `CON_.cbz`.
- A name over 255 bytes, extension included, loses its middle to `…` and eight
  characters that tell it apart from another name cut the same way. Its start
  and its end (40 bytes, so a ` v2` too) are kept.
- A `--format raw` folder loses its trailing dots and spaces.
- A name left empty is `Untitled`.

## Series folders

`--series-folder` saves each series in a folder named after its title, inside
the output folder. The folder is created when it's missing and later runs of
the series reuse it, so `--skip-existing` finds the files there. Off by default.

The folder is named after the title the site gives, so a site that renames a
series, or a title that differs by `--language`, lands in a different folder.
Two downloads of one series in different languages share a folder, and their
default file names, unless each has its own output folder or filename
template. Titles that differ only in characters a file name can't hold, or only
in letter case on Windows and macOS, share a folder too. The name is made safe
for every system: characters that Windows refuses are replaced, a name Windows
reserves (such as `CON`) gets a `_`, and one longer than 150 bytes is cut.

~~~bash
manga-downloader --series-folder --skip-existing -o ~/Manga "<series url>" all
~~~

## Skipping existing files

`--skip-existing` leaves out a chapter, volume or bundle whose file is already
in the output folder, before its pages are fetched. It looks for the file's
plain name (without a ` v2` suffix), usually without a request to the site, and
never deletes or overwrites anything: to download a broken or partial file
again, delete it first. It assumes the template tells chapters apart: one that
names only the series would skip every chapter after the first. A file saved
by an earlier version under a name the [rules above](#file-names) change (one
with `*`, `|`, `<` or `>`, say) isn't found, so that chapter is downloaded once
more under its new name. To keep a folder up to date, run it from cron:

~~~bash
0 6 * * * manga-downloader --skip-existing -o ~/Manga/Series "<series url>" all
~~~

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../assets/demos/skip-existing.gif">
  <img alt="The command line downloading five chapters, then the same series with --skip-existing: the five are listed as skipped and three new ones are downloaded" src="../assets/demos/skip-existing-light.gif">
</picture>

## Environment variables

| Variable                           | Description                                                   |
| ---------------------------------- | ------------------------------------------------------------- |
| `HTTPS_PROXY`, `HTTP_PROXY`        | Proxy for the downloads: `http://`, `https://` or `socks5://` |
| `NO_PROXY`                         | Hosts that skip the proxy, comma-separated                    |
| `MANGAPLUS_SECRET`                 | Anonymous device secret to use for Manga Plus                 |
| `MANGA_DOWNLOADER_NO_UPDATE_CHECK` | `1` skips the update check of `version` and `--version`       |

**A proxy** reaches sites that answer only some countries, like the Japanese
publishers that block requests from abroad. Sites read through a browser don't
use it yet.

```bash
HTTPS_PROXY=socks5://127.0.0.1:1080 manga-downloader <url>
```

**Manga Plus** answers the complete chapter list only to an app client, which
authenticates with an anonymous device secret. manga-downloader registers one
on first use and caches it in `manga-downloader/mangaplus-secret` inside your
user config folder (`$XDG_CONFIG_HOME` or `~/.config` on Linux,
`~/Library/Application Support` on macOS, `%AppData%` on Windows): no account is
ever needed. Secrets are 32 lowercase hexadecimal characters, and anything that
isn't one is treated as absent — so exporting a malformed `MANGAPLUS_SECRET`,
or deleting the cached file, makes the next run register a fresh device, as
does a cached secret the API stops accepting. Export a valid
`MANGAPLUS_SECRET` to reuse a secret registered elsewhere, such as the one of a
device with your Manga Plus subscription.

In **Docker**, the cached secret lives inside the container and is lost with
it, so every run registers a new device. To keep one, either pass it with
`-e MANGAPLUS_SECRET=...`, or mount your own config folder so the container
shares the secret of your local install (create the folder first, or Docker
creates it owned by root):

~~~bash
mkdir -p ~/.config/manga-downloader
docker run --rm -it -v "$PWD:/downloads" \
    -v ~/.config/manga-downloader:/home/manga/.config/manga-downloader \
    elboletaire/manga-downloader [url] [chapters]
~~~

`manga-downloader version` (and `--version`) prints the version and checks for
a newer release, asking our update server with the program, its version, your
OS and architecture, and your system's language. If the server doesn't answer,
it asks GitHub directly. The server runs on Cloudflare, which sees your IP
address like any web host; only a hash of it, salted with a key deleted monthly,
is kept, to count monthly users. Set `MANGA_DOWNLOADER_NO_UPDATE_CHECK=1` to skip
the check.

## Options

| Flag                  | Short | Description                                                    | Default        |
| --------------------- | ----- | -------------------------------------------------------------- | -------------- |
| `--output-dir`        | `-o`  | Folder to write the downloaded files to (created if missing)   | current folder |
| `--bundle`            | `-b`  | Bundle all chapters into a single file                         | off            |
| `--volumes`           |       | `no` (one file per chapter), `auto`, `parts`, `1-7/8-16`       | off            |
| `--format`            | `-f`  | Output format: `cbz`, `cbr`, `raw`, `epub` or `pdf`            | `cbz`          |
| `--reading-direction` |       | Reading direction for EPUB (page turns) and PDF (two-page spreads): `rtl` or `ltr` | `rtl` |
| `--filename-template` | `-t`  | Template for the file names                                    | [see File names](#file-names) |
| `--language`          | `-l`  | Only download the specified language                           | site default   |
| `--scanlator`         | `-s`  | Only download the specified scanlation group, or a `#token` on a title link (or `all`) | `all`          |
| `--convert-images`    |       | Formats to JPEG: `avif`, `webp`, `svg` or `none`               | `avif,svg`     |
| `--compress`          |       | Re-encode pages to JPEG when that's smaller (not GIF or SVG)    | off            |
| `--jpeg-quality`      |       | JPEG quality of re-encoded pages (1-100); lower shrinks JPEG pages more | `90`           |
| `--skip-pages`        |       | Pages to exclude from every chapter (`-1` is the last)         | none           |
| `--series-folder`     |       | Save each series in a folder named after it inside the output folder | off (on in `library`) |
| `--skip-existing`     |       | Skip chapters, volumes or bundles already in the output folder | off            |
| `--concurrency`       | `-c`  | Number of chapters downloaded at once (max 5)                  | 5              |
| `--concurrency-pages` | `-C`  | Number of pages downloaded at once per chapter (max 10)        | 10             |
| `--retry`             | `-r`  | Retries per failed page (max 3, `0` disables retrying)         | 3              |
| `--browser-visible`   |       | Always show the browser window (rarely needed)                 | off            |
| `--json`              |       | `list` only: print the listing as JSON on stdout               | off            |
| `--version`           | `-v`  | Show version information                                       |                |

Run `manga-downloader help` to list them in your terminal.

Some sites cap the concurrency lower, because their image servers refuse
requests that come too fast; a lower value still applies there. Pages refused
for coming too fast (a 429) are retried after the wait the server asks for, up
to a minute. Other failed pages are retried a second apart. A URL without a
query gets a unique `retry=` query on each retry (one with a query is retried
as is), so a cached error isn't served again. An HTML page served instead of an
image is retried too, except a bot-check page, which fails at once.

[go template]: https://pkg.go.dev/text/template
