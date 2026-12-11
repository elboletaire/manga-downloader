<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/brand/readme/readme-header-dark.svg">
  <img alt="manga downloader" src="assets/brand/readme/readme-header-light.svg">
</picture>

[![Tests][tests badge]][tests]
[![GitHub release][release badge]][releases]
[![GitHub downloads][downloads badge]][releases]
[![GitHub stars][stars badge]][stargazers]
[![Docker Pulls][pulls badge]][docker hub]
[![License][license badge]][license]

⭐ If you like this project, star it on GitHub!

[Website][website] • [Features](#features) • [Installation](#installation) • [Desktop app](#using-the-desktop-app---guide) • [Command line](#using-the-command-line---guide) • [Supported sites](#supported-sites) • [Troubleshooting](#troubleshooting) • [Code signing policy](#code-signing-policy)

</div>

Manga Downloader downloads manga chapters from MangaDex and more than 500 other sites and
packs them into CBZ, CBR, EPUB or PDF files, ready to read on your e-reader or in
your favorite comic app. It comes as a **desktop app** for Windows, macOS and
Linux, as a **[phone and tablet app](#installing-the-mobile-app)** for Android
and iOS, and as a **command line tool** for scripts, servers and Docker.

<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/02-loaded-dark.webp">
  <img alt="The Manga Downloader desktop app with a series loaded" src="assets/screenshots/02-loaded-light.webp">
</picture>

</div>

<div align="center">

<a href="https://sonor.fi"><picture><source media="(prefers-color-scheme: dark)" srcset="assets/sonor/sonor-promo-en-dark.webp"><img alt="Into music too? Sonor: your music, everywhere. And more to discover. sonor.fi" src="assets/sonor/sonor-promo-en-light.webp"></picture></a>

</div>

## Features

- **[603 supported sites](#supported-sites)**, from big aggregators to small
  scanlation groups.
- In the app, **paste a URL and it loads**: the series, its chapters and the
  languages and scanlation groups it offers appear on their own.
- **Pick what you need**: chapter ranges such as `1,3,5-10` (Shift+click or
  *All* in the app), and the language or scanlation group you want, on sites
  that host several versions of a chapter.
- **Keep a folder up to date**: `--skip-existing` leaves out the chapters you
  already have, so a scheduled run only fetches the new ones.
- **A library of the series you follow**: list them once and
  `manga-downloader library` downloads what's new of each, one after another,
  from cron or Docker. The desktop app's Library tab edits and updates the same
  list (a `series.yaml`), with defaults, each series' own options and progress
  per series.
- **E-reader friendly output**: AVIF pages are converted to JPEG, so they don't
  show up blank on Kobo, KOReader or Calibre (WebP too, if you ask).
- **Flexible output**: one file per chapter, per volume or for everything, as
  CBZ, CBR, EPUB, PDF or plain image folders, named from a template.
- **Skip pages** such as credits or ads (`--skip-pages`).
- In the app, **live progress**: every chapter shows up as it's fetched and
  packed, with a summary and an *Open folder* button when it's done.
- **Sites that need a browser** (JavaScript or Cloudflare) work too: the tool
  drives a Chromium-based browser you already have and clicks the "Verify you
  are human" box for you.
- **Concurrent downloads** with retries.
- **Command line**: a single binary with no runtime, no dependencies and no
  config file needed (an optional `series.yaml` for library mode), plus Docker
  images.
- **Desktop app**: native folder picker, and a window that follows your system's
  light or dark theme.
- **Phone and tablet app** (Android and iOS): the same series flow, Share to
  other apps, opening links shared from the browser, and no Library (see
  [installing the mobile app](#installing-the-mobile-app)).

## Installation

### Installing the desktop app

[![Desktop app downloads][app downloads badge]][releases]

The easiest way is the [website][website], which picks the right download for
your system. Or get it from the [releases page][releases]:

- **Windows**: `manga-downloader-gui-<tag>-windows-amd64-installer.exe`, or
  `-windows-arm64-installer.exe` for ARM devices such as Snapdragon laptops. It
  installs for your user alone (`%LOCALAPPDATA%\Programs\Manga Downloader`), or
  for everyone (`C:\Program Files\Manga Downloader`) when run as administrator,
  and adds a Start menu shortcut. For a portable copy, use the `.zip` of the
  same name instead: unzip it and run `manga-downloader-gui.exe`.
- **macOS**: `manga-downloader-gui-<tag>-darwin-universal.dmg`. Open it and drag
  `Manga Downloader.app` to Applications (the `.zip` of the same name holds the
  same app). It needs macOS 12 or newer. Or install it with
  [Homebrew][homebrew], which also puts
  `manga-downloader-gui` on your `PATH`:

  ~~~bash
  brew install --cask elboletaire/tap/manga-downloader-app
  ~~~

  If you installed the app under its old name, `manga-downloader`, run
  `brew uninstall --cask manga-downloader` first.

- **Linux**: `manga-downloader-gui-<tag>-linux-amd64.tar.gz`, or
  `-linux-arm64.tar.gz`. Extract it and run `install.sh` to add the app to
  your applications menu. It installs for your user only, into `~/.local`,
  with no root needed. Run it again to update, or with `--uninstall` to
  remove it (set the same `XDG_DATA_HOME`, if you used one):

  ~~~bash
  tar -xzf manga-downloader-gui-<tag>-linux-amd64.tar.gz
  ./manga-downloader-gui-<tag>-linux-amd64/install.sh
  ~~~

  Or just run `manga-downloader-gui` from the extracted folder. It needs
  WebKitGTK 4.1 (`libwebkit2gtk-4.1-0` on Debian and Ubuntu), which most
  desktops already have; `install.sh` tells you how to get it if it's
  missing.

  **Arch Linux (community-maintained)**: Install the desktop app from the
  [AUR](https://aur.archlinux.org/packages/manga-downloader-gui-bin):

  ~~~bash
  yay -S manga-downloader-gui-bin
  ~~~

  Maintained by [@Cypher-Monarch](https://aur.archlinux.org/account/Cypher-Monarch)
  on the AUR, not by this project. It repackages the official release archives.

> [!NOTE]
> The Windows desktop app is signed under the
> [code signing policy](#code-signing-policy); releases from before signing began
> aren't. SmartScreen may still show *"Windows protected your PC"*: click **More
> info** → **Run anyway** ([FAQ][faq-smartscreen]). The app also needs the
> Microsoft Edge WebView2 runtime, which Windows 11 and current Windows 10 already
> have; without it, the app offers to install it on first launch.

To uninstall the Windows app:

- **Installer**: open Settings → Apps → Installed apps (Apps & features on
  Windows 10), choose Manga Downloader and select Uninstall. Or run
  `uninstall.exe` in the install folder.
- **Portable zip**: delete the folder you extracted it to.

Your settings, library and its cache stay in `%AppData%\manga-downloader`, and
the app's WebView2 data in `%AppData%\manga-downloader-gui.exe`. Uninstalling
the installer removes the WebView2 folder but keeps your settings; the portable
zip removes neither, so delete both folders by hand to remove everything.

If the desktop app sits next to the command line tool or is on your `PATH` (the
Homebrew cask and the Linux `install.sh` put it there), `manga-downloader ui`
opens it. On Windows, double-clicking `manga-downloader.exe` does the same.

The app checks for a newer release when it starts and offers to update itself.
Settings (the gear icon, or Ctrl+, / ⌘,) turns that off and sets the app's
language; the [app guide](docs/app.md#settings-and-the-update-check) says what
the check sends.

### Installing the mobile app

<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/21-mobile-dark.webp">
  <img alt="The phone app on an iPhone and an Android phone: a series' chapter list with 24 chapters selected, and a finished run with its Open in Files and Share buttons" src="assets/screenshots/21-mobile-light.webp" width="600">
</picture>

</div>

The app's series flow on Android, iPhone and iPad: paste a link or share one
from your browser, pick chapters, download. It has no Library, and the sites
that need a browser don't load in it; the
[app guide](docs/app.md#mobile-app-ios-and-android) lists every difference. It
isn't on the App Store or Google Play: get it from the [website][website] or the
[releases page][releases], and any listing in a store isn't ours.

- **Android** (11 or newer): install `manga-downloader-android-<tag>-arm64.apk`
  (`-x86_64.apk` is for Chromebooks and emulators) and allow installs from that
  app when Android asks. To get updates with
  [Obtainium](https://github.com/ImranR98/Obtainium), add
  `https://github.com/elboletaire/manga-downloader` and filter the APKs with
  `arm64`.
- **iPhone and iPad** (iOS 16 or newer): add
  `https://mangadownloader.cat/altstore.json` as a source in AltStore Classic or
  SideStore and install the app from it. Both need a computer the first time.
  With a free Apple ID they sign the app for 7 days, so let them refresh it or it
  stops opening. AltStore PAL can't install it for now. If they ask about the
  app's extensions, keep them: they put the app in the Share sheet.

<details>
<summary>Checking a download</summary>

The APKs are signed with the key whose SHA-256 fingerprint is
`5B:5D:68:DE:BA:DC:A6:75:23:0C:10:5A:25:E4:DD:CC:BF:0C:4F:B4:8C:D7:80:F0:B0:86:46:30:FA:A0:FA:43`.
Trust this fingerprint, not the certificate file a release ships. How to compare
it, the checksums of every file and the build attestations are in
[installing and verifying the mobile app](docs/app.md#installing-and-verifying-the-mobile-app).

</details>

### Installing the command line tool

[![CLI downloads][cli downloads badge]][releases]

#### Homebrew

On macOS and Linux, install the command line tool from [Homebrew][homebrew]:

~~~bash
brew install elboletaire/tap/manga-downloader
~~~

`brew upgrade manga-downloader` updates it. Completions for bash, zsh and fish
are installed as well.

That's the command line tool alone; the [desktop app](#installing-the-desktop-app) is the
`manga-downloader-app` cask. Install both and `manga-downloader ui` opens the
app:

~~~bash
brew install elboletaire/tap/manga-downloader elboletaire/tap/manga-downloader-app
~~~

#### Arch Linux (AUR)

Community-maintained packages are available in the [AUR](https://aur.archlinux.org/packages/manga-downloader-bin).

Install using an AUR helper:

~~~bash
yay -S manga-downloader-bin
~~~

Maintained by [@Cypher-Monarch](https://aur.archlinux.org/account/Cypher-Monarch)
on the AUR, not by this project. It repackages the official release archives.

#### Prebuilt binary

Builds are published for Linux, macOS and Windows on amd64 and arm64, plus
32-bit builds for Linux and Windows (the latter named `windows-32bit-legacy`).

Download the archive for your system from the [releases page][releases], extract
it and run the binary:

~~~bash
./manga-downloader --help
~~~

To verify the download, check it against `manga-downloader-<tag>-SHA256SUMS.txt`
from the same release: `sha256sum -c --ignore-missing manga-downloader-<tag>-SHA256SUMS.txt`.

To run it from any folder, move the binary to a folder in your `PATH`, such as
`/usr/local/bin` on Linux and macOS.

`manga-downloader completion bash|zsh|fish|powershell` prints a shell
completion script. For zsh, for example:

~~~bash
manga-downloader completion zsh > "${fpath[1]}/_manga-downloader"
~~~

`manga-downloader completion --help` explains how to set up the other shells.

<details open>
<summary><b>Windows</b>: step-by-step setup</summary>
<br>

> [!IMPORTANT]
> This is the command line tool, so run it from a terminal as shown below:
> double-clicking `manga-downloader.exe` only shows the help ([FAQ][faq-exe]).

1. Open **PowerShell**: press the Start button, type `PowerShell` and press
   <kbd>Enter</kbd>.
2. Paste this line and press <kbd>Enter</kbd>:

   ~~~powershell
   irm https://raw.githubusercontent.com/elboletaire/manga-downloader/master/install.ps1 | iex
   ~~~

3. Close the terminal and open a new one. Then run it from any folder:

   ~~~cmd
   manga-downloader https://mangadex.org/title/a1c7c817-4e59-43b7-9365-09675a149a6f/one-piece 1-10
   ~~~

The [install script](./install.ps1) downloads the latest release to
`%LOCALAPPDATA%\Programs\manga-downloader` and adds that folder to your `PATH`.
It doesn't need administrator rights. Run the same line again to update, and
delete that folder to uninstall.

> [!TIP]
> Files are saved in the folder the terminal is in. To download straight into
> a folder, open it in File Explorer, type `cmd` in the address bar and press
> <kbd>Enter</kbd>. A terminal opens there, ready to use.

<details>
<summary>Prefer not to run a script?</summary>
<br>

Download the `windows-amd64` zip from the [releases page][releases] (or
`windows-arm64` if you have an ARM device, such as a Snapdragon laptop), extract
it, and copy `manga-downloader.exe` to `C:\Windows\System32`. Windows asks for
administrator permission. After that, `manga-downloader` works in any terminal.

> [!WARNING]
> It works, but `System32` is Windows' own folder: it needs administrator
> rights, and updating or uninstalling means replacing or deleting the file
> there yourself.

If SmartScreen shows *"Windows protected your PC"*, click **More info** →
**Run anyway** ([FAQ][faq-smartscreen]). The command line is signed under the
[code signing policy](#code-signing-policy); releases from before signing began
aren't.

</details>

</details>

#### Docker

[![Docker Pulls][pulls badge]][docker hub]

~~~bash
docker run --rm -it -v "$PWD:/downloads" elboletaire/manga-downloader [url] [chapters]
~~~

Files are written to the mounted `/downloads` folder, owned by user and group
`1000`; if yours differ, add `-e USER_ID=$(id -u) -e GROUP_ID=$(id -g)`.

The default image has no browser. For sites marked with `*`, use the `:browser`
image, which ships Chromium and a virtual display:

~~~bash
docker run --rm -it -v "$PWD:/downloads" elboletaire/manga-downloader:browser [url] [chapters]
~~~

`:latest` and `:browser` follow releases; `:master` and `:master-browser` are
the development version.

<details>
<summary>Showing the browser window on your own display</summary>
<br>

The `:browser` image passes Cloudflare challenges on its own. If a challenge
needs a real person, the browser window opens by itself, so forward your display
to see it on your Linux desktop. You may need to run `xhost +local:` first:

~~~bash
docker run --rm -it -e DISPLAY=$DISPLAY -v /tmp/.X11-unix:/tmp/.X11-unix \
    -v "$PWD:/downloads" elboletaire/manga-downloader:browser [url] [chapters]
~~~

</details>

## Using the desktop app - [guide](docs/app.md)

Not installed yet? Get it from the [website][website], or see
[Installation](#installing-the-desktop-app).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/01-start-dark.webp">
  <img alt="The app's start screen: the logo over an empty URL box with its Paste button, Load to its right and Settings below" src="assets/screenshots/01-start-light.webp">
</picture>

Paste a URL and it loads. Pick chapters with the range box, Shift+click or
*All*, choose the language and scanlation group when the site offers them, set
the folder, format and packing in *Options*, then press *Download*. The
*Activity* tab shows progress, and the summary's *Open folder* button takes you
to the files. Files go to your Downloads folder unless you choose another, and
your options are remembered for next time. To update several series at once,
list them in the *Library* tab, which edits the same `series.yaml` the command
line reads.

The [desktop app guide](docs/app.md) walks through every step and option, with screenshots.

## Using the command line - [guide](docs/cli.md)

Not installed yet? See [Installation](#installing-the-command-line-tool).

~~~bash
manga-downloader [flags] [url] [chapters]
~~~

- `url` is the manga's **index page**, the page that lists all its chapters.
  The URL of a single chapter works too: it resolves to the whole series.
- `chapters` is a list of numbers and ranges, such as `1,3,5-10`, or `all`.
  Leave it out and the tool asks before downloading the whole series, or,
  for a chapter link on a site that can tell which chapter it names,
  downloads that chapter.

Arguments aren't positional, so `manga-downloader 1-50 [url]` works too.
`manga-downloader list [url]` prints the chapters, languages, groups and
volumes without downloading, as JSON with `--json`; the app has no
counterpart, as its chapter panel shows the same ([guide](docs/cli.md#listing-a-series)).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/demos/download.gif">
  <img alt="The command line downloading eight chapters at once, with the range typed before the URL, each chapter with its own progress bar" src="assets/demos/download-light.gif">
</picture>

A few of its flags:

~~~bash
# one language, where the site lists several
manga-downloader --language es [url] 1-10
# one file per volume, as the site files them
manga-downloader --volumes auto [url] 1-20
# everything in a single file
manga-downloader --bundle [url] 1-8
# EPUB instead of CBZ
manga-downloader --format epub [url] 1-8
# PDF instead of CBZ
manga-downloader --format pdf [url] 1-8
# only the chapters not in the folder yet, no questions asked
manga-downloader --skip-existing -o ~/Manga/Series [url] all
# what's new of every series listed in your series.yaml
manga-downloader library
~~~

`manga-downloader help` lists every flag; the [command line guide](docs/cli.md)
explains them: languages and scanlation groups, bundles and volumes, image
conversion, skipping pages, skipping existing files, file name templates,
environment variables and the [library](docs/cli.md#library), with its
`series.yaml`.

## Supported sites

<details>
<summary><b>Show all 603 supported sites</b></summary>
<br>

| Site | Notes | Last verified |
| --- | --- | --- |
| [02.ngomik.cc](https://02.ngomik.cc) | Indonesian | 2026-12-21 |
| [108read.com](https://www.108read.com) | Thai | 2026-12-15 |
| [1manga.co](https://1manga.co) | 1Manga, English | 2026-12-15 |
| [1punchman.com](https://1punchman.com) | English, single series | 2026-12-15 |
| [3asq.online](https://3asq.online) | Arabic, former 3asq.org | 2026-12-15 |
| [4porncomic.com](https://4porncomic.com) | English, mostly NSFW | 2026-12-15 |
| [a.zazaza.me](https://a.zazaza.me) | ReadManga, Russian, GroupLe platform | 2026-12-10 |
| [adulto.seinagi.org.es](https://adulto.seinagi.org.es) | Spanish, NSFW | 2026-12-15 |
| [afroditscans.com](https://afroditscans.com) | Turkish | 2026-12-15 |
| [akanebanashimanga.website](https://akanebanashimanga.website) | English, single series | 2026-12-15 |
| [akazascans.org](https://akazascans.org) | English | 2026-12-15 |
| [allporncomic.com](https://allporncomic.com) | English, mostly NSFW | 2026-12-15 |
| [allporncomic.io](https://allporncomic.io) | English, mostly NSFW | 2026-12-15 |
| [amangaplanet.com.tr](https://www.amangaplanet.com.tr) | Turkish | 2026-12-15 |
| [anikiga.com](https://anikiga.com) | Turkish | 2026-12-15 |
| [anime-sama.tv](https://anime-sama.tv) | French, also English editions; each scan edition (specials, colour) has its own URL; former anime-sama.to | 2026-12-15 |
| [animeallstar1.com](https://www.animeallstar1.com) | AnimeAllStar, Spanish | 2026-11-30 |
| [animeallstar30.com](https://animeallstar30.com) | AnimeAllStar, Spanish | 2026-12-15 |
| [animeshinigami.com](https://www.animeshinigami.com) | Italian | 2026-12-15 |
| [animexnovel.com](https://www.animexnovel.com) | Portuguese, also novels | 2026-12-15 |
| [anzmanga25.com](https://www.anzmanga25.com) | AnzManga, Spanish | 2026-12-15 |
| [apcomics.org](https://apcomics.org) | English | 2026-12-21 |
| [apenasuma-fa.blogspot.com](https://apenasuma-fa.blogspot.com) | Portuguese | 2026-11-30 |
| [apollcomics.es](https://apollcomics.es) | Spanish | 2026-12-15 |
| [aquamanga.io](https://aquamanga.io) | English, manhua | 2026-12-21 |
| [arbxcomix.com](https://arbxcomix.com) | Arabic, mostly NSFW | 2026-12-21 |
| [archiviumbar.com](https://archiviumbar.com) | Spanish | 2026-12-15 |
| [arcurafansub.com](https://arcurafansub.com) \* | Turkish | 2026-12-15 |
| [arenascan.com](https://arenascan.com) |  | 2026-12-21 |
| [arhentai.net](https://arhentai.net) | Arabic, mostly NSFW | 2026-12-15 |
| [arlas.online](https://www.arlas.online) | Indonesian | 2026-12-15 |
| [arthurscan.xyz](https://arthurscan.xyz) | Portuguese | 2026-12-21 |
| [artlapsa.com](https://artlapsa.com) | English, locked chapters skipped | 2026-12-15 |
| [asacomi.jp](https://asacomi.jp) | Japanese (Comici), locked chapters skipped | 2026-12-21 |
| [asialotuss.com](https://asialotuss.com) | Spanish | 2026-12-15 |
| [asmori.my.id](https://asmori.my.id) | Indonesian | 2026-12-22 |
| [asmotoon.com](https://asmotoon.com) \* | Asmodeus Scans | 2026-12-15 |
| [asterscans.com](https://asterscans.com) | English | 2026-12-21 |
| [asurascans.com](https://asurascans.com) | Asura Scans, former asuratoon.com | 2026-12-21 |
| [athreascans.com](https://athreascans.com) | English | 2026-12-15 |
| [atsu.moe](https://atsu.moe) | Atsumaru | 2026-12-21 |
| [aurorascans.com](https://aurorascans.com) | redirects to qimanga.com | 2026-12-21 |
| [azorafly.com](https://azorafly.com) | Azorafly, Arabic | 2026-12-21 |
| [bacakomik.my](https://bacakomik.my) | Indonesian | 2026-12-15 |
| [bananascans.com](https://bananascans.com) | English | ❌ failing since 2026-12-07 (checked 2026-12-21) |
| [batcave.biz](https://batcave.biz) | English, western comics | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [berserkkmanga.com](https://berserkkmanga.com) | English, single series, use a chapter URL | 2026-12-21 |
| [beyondtheataraxia.com](https://www.beyondtheataraxia.com) | Italian | 2026-12-21 |
| [bibibi-comic.com](https://bibibi-comic.com) | Japanese (Comici) | 2026-12-21 |
| [bigcomics.jp](https://bigcomics.jp) | Japanese, Big Comics (Comici) | 2026-12-21 |
| [bigsolo.org](https://bigsolo.org) |  | 2026-12-15 |
| [blackcloveronline.com](https://blackcloveronline.com) | Black Clover | 2026-12-15 |
| [bokunohero-academia.online](https://bokunohero-academia.online) | English, single series | 2026-12-21 |
| [boruto2bluevortex.com](https://boruto2bluevortex.com) | English, single series | 2026-12-21 |
| [bunmanga.com](https://bunmanga.com) | English | 2026-12-21 |
| [bymichiby.com](https://bymichiby.com) | Spanish | 2026-12-21 |
| [cafecomyaoi.com.br](https://cafecomyaoi.com.br) | Portuguese, mostly NSFW | 2026-12-21 |
| [cat-300.com](https://cat-300.com) | Thai | 2026-12-21 |
| [chainsawman-chapter.online](https://chainsawman-chapter.online) | Chainsaw Man | 2026-12-21 |
| [chainsawmannmanga.com](https://chainsawmannmanga.com) | Chainsaw Man | 2026-12-15 |
| [championcross.jp](https://championcross.jp) | Japanese, Champion Cross (Comici) | 2026-12-21 |
| [chikari.moe](https://chikari.moe) | English | 2026-12-15 |
| [cocomic.co](https://cocomic.co) | English, mostly NSFW | 2026-12-15 |
| [coffeemanga.net](https://coffeemanga.net) \* | English | 2026-12-15 |
| [comic-action.com](https://comic-action.com) | Japanese, Web Action (GigaViewer) | 2026-12-21 |
| [comic-days.com](https://comic-days.com) | Japanese, Comic DAYS (GigaViewer) | 2026-12-21 |
| [comic-earthstar.com](https://comic-earthstar.com) | Japanese, Comic Earth Star (GigaViewer) | 2026-12-21 |
| [comic-gardo.com](https://comic-gardo.com) | Japanese, Comic Gardo (GigaViewer) | 2026-12-21 |
| [comic-growl.com](https://comic-growl.com) | Japanese, Comic Growl (Comici) | 2026-12-21 |
| [comic-ogyaaa.com](https://comic-ogyaaa.com) | Japanese, Comic Ogyaaa (GigaViewer) | 2026-12-21 |
| [comic-room-base.com](https://comic-room-base.com) | Japanese (Comici) | 2026-12-21 |
| [comic-ryu.jp](https://comic-ryu.jp) | Japanese, Comic Ryu (Comici) | 2026-12-21 |
| [comic-seasons.com](https://comic-seasons.com) | Japanese, Seasons (GigaViewer) | 2026-12-21 |
| [comic-trail.com](https://comic-trail.com) | Japanese, Comic Trail (GigaViewer) | 2026-12-15 |
| [comic-walker.com](https://comic-walker.com) | Japanese, KadoComi (KADOKAWA) | 2026-12-21 |
| [comic-y-ours.com](https://comic-y-ours.com) | Japanese, Comic Y-Ours (GigaViewer) | 2026-12-21 |
| [comic-zenon.com](https://comic-zenon.com) | Japanese, Comic Zenon (GigaViewer) | 2026-12-21 |
| [comic.j-nbooks.jp](https://comic.j-nbooks.jp) | Japanese (Comici) | 2026-12-21 |
| [comic.naver.com](https://comic.naver.com) | Naver Webtoon, Korean, free episodes only | 2026-12-15 |
| [comicborder.com](https://comicborder.com) | Japanese, Comic Border (GigaViewer) | 2026-12-21 |
| [comicride.jp](https://comicride.jp) | Japanese, Comic Ride (Comici) | 2026-12-21 |
| [comics.comici.jp](https://comics.comici.jp) | Japanese (Comici), portal | 2026-12-21 |
| [comics.manga-bang.com](https://comics.manga-bang.com) | Japanese (Comici), locked chapters skipped | 2026-12-21 |
| [comirela.com](https://comirela.com) | Japanese (Comici) | 2026-12-21 |
| [comix.li](https://comix.li) \* | former comix.to, also comix.st and comix.ws | 2026-12-10 |
| [covendasbruxonas.com](https://covendasbruxonas.com) | Coven Scan, Portuguese, mostly NSFW | 2026-12-15 |
| [csmmangafree.com](https://www.csmmangafree.com) | English, single series | 2026-12-15 |
| [cucumbermanga.com](https://cucumbermanga.com) | English | 2026-12-21 |
| [dandadanmangas.online](https://dandadanmangas.online) | English, single series | 2026-12-21 |
| [danke.moe](https://danke.moe) | Danke fürs Lesen | 2026-12-21 |
| [datgarscanlation.blogspot.com](https://datgarscanlation.blogspot.com) | Spanish | 2026-11-30 |
| [deatte5.com](https://www.deatte5.com) | English | 2026-11-30 |
| [decadencescans.com](https://reader.decadencescans.com) | Decadence Scans, slow image host | 2026-12-21 |
| [deathtollscans.net](https://reader.deathtollscans.net) |  | 2026-12-21 |
| [demonicscans.org](https://demonicscans.org) | MangaDemon / Demonic Scans | 2026-12-15 |
| [demonslayermanga.us.com](https://demonslayermanga.us.com) | English, single series, use a chapter URL | 2026-12-21 |
| [desirescans.com](https://desirescans.com) | English | 2026-12-21 |
| [diamondfansub.com](https://diamondfansub.com) | Turkish | 2026-12-15 |
| [divascans.org](https://divascans.org) | English, locked chapters skipped | 2026-12-21 |
| [dojing.net](https://dojing.net) | Indonesian, mostly NSFW | 2026-12-15 |
| [doodmanga.com](https://www.doodmanga.com) | Thai | 2026-12-15 |
| [doujin-lc.net](https://doujin-lc.net) | Thai, mostly NSFW | 2026-12-21 |
| [doujin.desu.xxx](https://doujin.desu.xxx) | Indonesian, mostly NSFW, works against downloaders and may break without warning | 2026-11-29 |
| [doujin69.com](https://doujin69.com) | Thai, mostly NSFW | 2026-12-21 |
| [doujindistrict.com](https://doujindistrict.com) | English, mostly NSFW | 2026-12-21 |
| [doujinmoon.com](https://doujinmoon.com) | Thai, mostly NSFW | 2026-12-15 |
| [doujinx-h.com](https://doujinx-h.com) | Thai, mostly NSFW | 2026-12-21 |
| [dragonballsupermanga.com](https://dragonballsupermanga.com) | English, single series, use a chapter URL | 2026-12-21 |
| [dragontea.ink](https://dragontea.ink) \* |  | 2026-12-15 |
| [dragontranslation.org](https://dragontranslation.org) | Spanish, mostly NSFW | 2026-12-21 |
| [drakecomic.net](https://drakecomic.net) | Drake Scans, former drakecomic.org | 2026-12-21 |
| [duoscanlators.blogspot.com](https://duoscanlators.blogspot.com) | Portuguese | 2026-11-30 |
| [dynasty-scans.com](https://dynasty-scans.com) | Dynasty Reader | 2026-12-07 |
| [ecchi-doujin.com](https://ecchi-doujin.com) | Thai, mostly NSFW | 2026-12-07 |
| [eldermanga.com](https://eldermanga.com) |  | 2026-12-15 |
| [elftoon.net](https://elftoon.net) | Elf Toon, former elftoon.com | 2026-12-07 |
| [en-hijala.com](https://en-hijala.com) | Hijala Translations | ❌ failing since 2026-12-15 (checked 2026-12-15) |
| [en-thunderscans.com](https://en-thunderscans.com) | Thunderscans | 2026-12-15 |
| [erisscans.com](https://erisscans.com) | English, locked chapters skipped | 2026-12-07 |
| [eskimangalar.com](https://eskimangalar.com) |  | 2026-12-15 |
| [euphoriascan.com](https://euphoriascan.com) | Portuguese | 2026-12-07 |
| [evascans.net](https://evascans.net) | former evascans.org | 2026-12-07 |
| [fanfox.net](https://fanfox.net) | Manga Fox | 2026-12-15 |
| [feelweb.jp](https://feelweb.jp) | Japanese, Feel Web (GigaViewer) | 2026-12-07 |
| [fenixproject.website](https://fenixproject.website) | Portuguese | 2026-12-07 |
| [fin-manga.com](https://www.fin-manga.com) | Thai, some NSFW | 2026-12-15 |
| [fireforcemanga.org](https://fireforcemanga.org) | English, single series | 2026-12-07 |
| [flamecomics.xyz](https://flamecomics.xyz) | Flame Comics, former Flame Scans | 2026-12-21 |
| [flash-manga.net](https://www.flash-manga.net) | Thai | 2026-12-07 |
| [fmteam.fr](https://fmteam.fr) |  | 2026-12-07 |
| [frieren.online](https://ww5.frieren.online) | English | 2026-11-30 |
| [furyosociety.com](https://furyosociety.com) |  | 2026-12-07 |
| [g-comi.jp](https://g-comi.jp) | Japanese (Comici), comic-medu.com redirects here | 2026-12-21 |
| [gaiatoon.com](https://gaiatoon.com) \* | Turkish | 2026-12-15 |
| [gakamangas.com](https://gakamangas.com) | English | 2026-12-07 |
| [galaxscanlator.blogspot.com](https://galaxscanlator.blogspot.com) | Portuguese | 2026-12-15 |
| [gdscans.com](https://gdscans.com) | GalaxyDegenScans | 2026-12-15 |
| [genztoons.net](https://genztoons.net) | Genz Toon, former genztoons.org, genzupdates.com | 2026-12-07 |
| [ghostoon.com](https://ghostoon.com) | Turkish, mostly NSFW | 2026-12-07 |
| [globalcomix.com](https://globalcomix.com) | Western comics, free issues only | 2026-12-07 |
| [go-mangax.com](https://www.go-mangax.com) | Thai, some NSFW, former go-manga.com | 2026-12-07 |
| [god-doujin.com](https://god-doujin.com) | Thai, mostly NSFW | 2026-12-07 |
| [godhman.net](https://www.godhman.net) | Thai | 2026-12-07 |
| [gourmetsupremacy.com](https://gourmetsupremacy.com) | Gourmet Scans, free chapters only | 2026-12-15 |
| [grabber.zone](https://grabber.zone) | Spanish | 2026-12-15 |
| [grimscans.com](https://grimscans.com) | English, locked chapters skipped | ❌ failing since 2026-11-23 (checked 2026-12-15) |
| [gutsberserk.com](https://www.gutsberserk.com) | English, single series | 2026-11-29 |
| [guya.moe](https://guya.moe) | Guya, Kaguya-sama | 2026-12-15 |
| [hachirumi.com](https://hachirumi.com) | Hachirumi, Guya instance, has an NSFW section | 2026-12-07 |
| [hanamiheaven.org](https://hanamiheaven.org) | Portuguese, mostly NSFW | 2026-12-15 |
| [hanayume.com](https://hanayume.com) | Japanese (Comici), free episodes only | 2026-12-21 |
| [hanmokkuscan.blogspot.com](https://hanmokkuscan.blogspot.com) | Portuguese | 2026-11-30 |
| [hayacomic.jp](https://hayacomic.jp) | Japanese (Comici) | 2026-12-21 |
| [heavenly-delusion.com](https://heavenly-delusion.com) | Heavenly Delusion | 2026-12-15 |
| [heavenmanga.com](https://heavenmanga.com) | Spanish | 2026-12-15 |
| [heckscans.blogspot.com](https://heckscans.blogspot.com) | Portuguese | 2026-11-30 |
| [hentai-origines.com](https://hentai-origines.com) | French, mostly NSFW | 2026-12-15 |
| [hentai-scantrad.org](https://hentai-scantrad.org) | French, mostly NSFW | 2026-12-15 |
| [hentai1.io](https://hentai1.io) | English, mostly NSFW | 2026-12-15 |
| [hentai20.io](https://hentai20.io) | English, mostly NSFW | 2026-12-15 |
| [hentai20.lol](https://hentai20.lol) | English, mostly NSFW | 2026-12-07 |
| [hentaidesi.com](https://hentaidesi.com) | English, mostly NSFW | 2026-12-15 |
| [hentaimanga.me](https://hentaimanga.me) | English, mostly NSFW | 2026-12-07 |
| [hentaiteca.online](https://hentaiteca.online) | Portuguese, mostly NSFW | 2026-12-15 |
| [hentaivn.show](https://hentaivn.show) | Vietnamese, mostly NSFW | ❌ failing since 2026-11-16 (checked 2026-12-15) |
| [hentaixcomic.com](https://hentaixcomic.com) | English, mostly NSFW | 2026-12-15 |
| [hentaixdickgirl.com](https://hentaixdickgirl.com) | English, mostly NSFW | 2026-12-15 |
| [hentaixyuri.com](https://hentaixyuri.com) | English, mostly NSFW | 2026-12-15 |
| [heros-web.com](https://heros-web.com) | Japanese, Hero's Web (Comici) | 2026-12-21 |
| [hhentai.fr](https://hhentai.fr) | French, mostly NSFW | ❌ failing since 2026-11-29 (checked 2026-12-15) |
| [hirayareads.com](https://hirayareads.com) | English | 2026-12-07 |
| [hivetoons.org](https://hivetoons.org) \* | HiveToons, VoidScans | 2026-12-15 |
| [hni-scantrad.net](https://hni-scantrad.net) | HNI-scantrad, French and English | 2026-12-07 |
| [hotcabaretscan.com](https://hotcabaretscan.com) | Portuguese | 2026-12-15 |
| [houseofotakusv2.xyz](https://houseofotakusv2.xyz) | Spanish | 2026-12-15 |
| [hunlightcomics.com](https://hunlightcomics.com) | English | 2026-12-15 |
| [ww2.readichithewitch.com](https://ww2.readichithewitch.com) | English, single series | 2026-12-22 |
| [ichicomi.com](https://ichicomi.com) | Japanese, Ichi Comic (GigaViewer) | 2026-12-07 |
| [ikuhentai.net](https://ikuhentai.net) | Spanish, NSFW | 2026-12-15 |
| [imanevilgod.com](https://imanevilgod.com) | English, single series | 2026-12-07 |
| [infrafandub.com](https://infrafandub.com) | Spanish | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [inkapk.net](https://inkapk.net) | Portuguese | 2026-12-21 |
| [inmanga.com](https://inmanga.com) |  | 2026-12-21 |
| [inu-manga.net](https://www.inu-manga.net) | Thai | 2026-12-21 |
| [inventariooculto.com](https://inventariooculto.com) | Spanish | 2026-12-21 |
| [japscan.foo](https://www.japscan.foo) \* | French; solve a puzzle in the browser window about every second chapter | 2026-11-28 |
| [jellycomics.online](https://jellycomics.online) | Vietnamese, mostly NSFW, use a series URL | 2026-12-21 |
| [jestful.net](https://jestful.net) |  | 2026-12-21 |
| [jjmhw.cc](https://jjmhw.cc) | Chinese, Jjmhw | 2026-12-21 |
| [joilmang.com](https://joilmang.com) \* | Russian | 2026-11-29 |
| [jojolandsmanga.com](https://jojolandsmanga.com) | The JoJoLands | 2026-12-21 |
| [jujutsukaisenmanga.pro](https://jujutsukaisenmanga.pro) | Jujutsu Kaisen | 2026-12-21 |
| [kaijunochapter.com](https://kaijunochapter.com) | English, single series | 2026-12-21 |
| [kaliscan.org](https://kaliscan.org) | English, mostly NSFW | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [kansai.mag-garden.co.jp](https://kansai.mag-garden.co.jp) | Japanese, Mag Garden Kansai (Comici) | 2026-12-21 |
| [kanzenin.info](https://kanzenin.info) | Indonesian, mostly NSFW | 2026-12-21 |
| [kappabeast.com](https://kappabeast.com) \* |  | 2026-12-15 |
| [kaynscans.com](https://kaynscans.com) | Kayn Scans, former kaynscan.org | 2026-12-21 |
| [kazokuden.com](https://www.kazokuden.com) | Spanish | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [kencomics.com](https://kencomics.com) \* | Ken Scans, English, locked chapters skipped | 2026-12-15 |
| [kensscan.com](https://kensscan.com) | English | 2026-12-15 |
| [keroscans.net](https://keroscans.net) | English, locked chapters skipped | 2026-12-15 |
| [kewnscans.org](https://kewnscans.org) | English | 2026-12-21 |
| [kimicomi.com](https://kimicomi.com) | Japanese (Comici) | 2026-12-21 |
| [kingofshojo.com](https://kingofshojo.com) |  | 2026-12-21 |
| [kitsunedawn.com](https://kitsunedawn.com) | English | 2026-12-21 |
| [klikmanga.org](https://klikmanga.org) | Indonesian | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [kmansin09.top](https://kmansin09.top) | Japanese, raw | 2026-12-07 |
| [kokomangas.com](https://kokomangas.com) | English | 2026-12-21 |
| [komikdewasa.art](https://komikdewasa.art) | Indonesian, mostly NSFW | 2026-12-21 |
| [komikdewasa.mom](https://komikdewasa.mom) | Indonesian, mostly NSFW | 2026-12-21 |
| [komikindo.ch](https://komikindo.ch) |  | 2026-12-21 |
| [komikindo.click](https://komikindo.click) | Indonesian, mostly NSFW, unrelated to komikindo.ch | 2026-12-21 |
| [komikmanga.com](https://komikmanga.com) | English, Indonesian UI | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [komikmu.top](https://komikmu.top) | Indonesian | 2026-12-21 |
| [komikstation.org](https://komikstation.org) | Indonesian | 2026-12-21 |
| [komiktap.info](https://komiktap.info) | Indonesian, mostly NSFW | 2026-12-07 |
| [komiku.org](https://komiku.org) | Indonesian | 2026-12-07 |
| [komikzona.my.id](https://komikzona.my.id) | Indonesian | 2026-12-07 |
| [ksgroupscans.com](https://ksgroupscans.com) | KSGroupScans | 2026-12-21 |
| [kumapoi.cc](https://kumapoi.cc) | Indonesian, mostly NSFW | 2026-12-07 |
| [kuragebunch.com](https://kuragebunch.com) | Japanese, Kurage Bunch (GigaViewer) | 2026-12-07 |
| [lagoonscans.com](https://lagoonscans.com) |  | 2026-12-21 |
| [lavascans.com](https://lavascans.com) | Arabic | 2026-12-07 |
| [lector-darkroomfansub.blogspot.com](https://lector-darkroomfansub.blogspot.com) | Spanish, mostly NSFW | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [lector.lolivault.net](https://lector.lolivault.net) | Spanish, NSFW | 2026-12-07 |
| [lector.pzykosis666hfansub.com](https://lector.pzykosis666hfansub.com) | Spanish, NSFW | 2026-12-21 |
| [lectorhades.latamtoon.com](https://lectorhades.latamtoon.com) | Spanish | 2026-12-21 |
| [lectortaurus.com](https://lectortaurus.com) | Spanish | 2026-12-21 |
| [lectorxd.com](https://lectorxd.com) \* | Spanish | 2026-12-07 |
| [lecturacelestialmoon.site](https://lecturacelestialmoon.site) \* | Spanish, former celestialmoonscan.es | 2026-11-25 |
| [leercapitulo.co](https://www.leercapitulo.co) |  | 2026-12-21 |
| [leermanhwas.com](https://leermanhwas.com) | Spanish, mostly NSFW | 2026-12-21 |
| [legionscans.com](https://legionscans.com) | Spanish | 2026-12-15 |
| [leitor.borutoexplorer.com.br](https://leitor.borutoexplorer.com.br) | Portuguese | 2026-12-21 |
| [leitor.kamisama.com.br](https://leitor.kamisama.com.br) | Portuguese | 2026-12-22 |
| [lelmanga.com](https://www.lelmanga.com) | French | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [lelscan.net](https://lelscan.net) | French | 2026-12-22 |
| [lelscanfr.com](https://www.lelscanfr.com) | French | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [lepoytl.my.id](https://www.lepoytl.my.id) | Indonesian | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [ler999.blogspot.com](https://ler999.blogspot.com) | Portuguese | 2026-12-15 |
| [lgbtics.com](https://lgbtics.com) | English, NSFW | 2026-12-07 |
| [lhtranslation.net](https://lhtranslation.net) | LHTranslation | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [lianscans.com](https://www.lianscans.com) | Indonesian, mostly NSFW | 2026-12-22 |
| [lilymanga.net](https://lilymanga.net) | yuri, some NSFW | 2026-12-15 |
| [limonmanga.com](https://limonmanga.com) |  | 2026-12-15 |
| [linkmanga.com](https://linkmanga.com) \* | English | 2026-11-25 |
| [loner-tl.blogspot.com](https://loner-tl.blogspot.com) | Arabic | 2026-12-15 |
| [lovesjane.site](https://lovesjane.site) | English | 2026-12-21 |
| [luacomic.org](https://luacomic.org) | LuaScans | 2026-11-29 |
| [lunatoons.net](https://lunatoons.net) | English, some NSFW | 2026-12-07 |
| [lupiteam.net](https://lupiteam.net) | LupiTeam, Italian | 2026-12-07 |
| [m1.manhwalist.my.id](https://m1.manhwalist.my.id) | Indonesian | 2026-12-15 |
| [m440.in](https://m440.in) | Spanish, former mangas.in | 2026-12-07 |
| [madaradex.org](https://madaradex.org) | some NSFW | ❌ failing since 2026-11-30 (checked 2026-12-21) |
| [madarascans.net](https://madarascans.net) | former madarascans.org/.com | 2026-12-21 |
| [magcomi.com](https://magcomi.com) | Japanese, Mag Garden (GigaViewer) | 2026-12-07 |
| [magustoon.org](https://magustoon.org) | English, locked chapters skipped | 2026-12-22 |
| [mahoushoujobu.com](https://mahoushoujobu.com) | English | 2026-12-21 |
| [maid.my.id](https://www.maid.my.id) |  | 2026-12-15 |
| [manga-ai-land.blogspot.com](https://manga-ai-land.blogspot.com) | Arabic | 2026-12-15 |
| [manga-corporation.com](https://manga-corporation.com) | Manga-Corporation, French | 2026-12-07 |
| [manga-lc.net](https://manga-lc.net) | Thai | 2026-12-15 |
| [manga-neko.com](https://manga-neko.com) | Thai, some NSFW | 2026-12-07 |
| [manga-oni.com](https://manga-oni.com) | Spanish | 2026-12-21 |
| [manga-zegra.com](https://manga-zegra.com) | Japanese (Comici) | 2026-12-21 |
| [manga.adonisfansub.com](https://manga.adonisfansub.com) | Adonis Fansub, Turkish | 2026-12-22 |
| [manga.fansubs.cat](https://manga.fansubs.cat) | Catalan | 2026-12-15 |
| [manga18.me](https://manga18.me) | English, NSFW | 2026-12-07 |
| [manga18free.com](https://manga18free.com) | English, mostly NSFW | ❌ failing since 2026-11-30 (checked 2026-12-21) |
| [manga18fx.com](https://manga18fx.com) | English, NSFW | 2026-12-07 |
| [mangaball.net](https://mangaball.net) | former mangaball.com | 2026-12-15 |
| [mangabats.com](https://www.mangabats.com) | former mangabat.com | 2026-12-15 |
| [mangaberri.com](https://mangaberri.com) |  | 2026-12-15 |
| [mangabolt.com](https://mangabolt.com) | English, use a series URL | 2026-12-15 |
| [mangabu.jp](https://mangabu.jp) | Japanese (Comici) | 2026-12-21 |
| [mangacrazy.net](https://mangacrazy.net) | English, mostly NSFW | 2026-12-15 |
| [mangadass.com](https://mangadass.com) | English, NSFW | 2026-12-07 |
| [mangadelsiglotvmanga.com.mx](https://www.mangadelsiglotvmanga.com.mx) | Manga del Siglo TV Manga, Spanish | ❌ failing since 2026-11-29 (checked 2026-11-29) |
| [mangadenizi.net](https://www.mangadenizi.net) |  | 2026-12-15 |
| [mangadex.org](https://mangadex.org) | MangaDex | 2026-12-15 |
| [mangadistrict.com](https://mangadistrict.com) | English, mostly NSFW | 2026-12-15 |
| [mangadna.com](https://mangadna.com) | English, NSFW | 2026-12-15 |
| [mangadot.net](https://mangadot.net) \* | MangaDot, multilingual | 2026-12-22 |
| [mangaeclipse.com](https://mangaeclipse.com) | Manga Eclipse | 2026-12-15 |
| [mangafire.to](https://mangafire.to) \* |  | 2026-12-02 |
| [mangaforfree.com](https://mangaforfree.com) | English | 2026-12-15 |
| [mangaforfree.net](https://mangaforfree.net) | multilingual, mostly NSFW | 2026-12-15 |
| [mangafox.fun](https://mangafox.fun) | MangaFox, English | 2026-12-15 |
| [mangafree.info](https://mangafree.info) | English | 2026-12-15 |
| [mangagg.com](https://mangagg.com) | English | 2026-12-15 |
| [mangago.me](https://www.mangago.me) | English | 2026-12-10 |
| [mangahere.cc](https://www.mangahere.cc) | MangaHere | 2026-12-15 |
| [mangahere.onl](https://mangahere.onl) | MangaHere, English | 2026-12-15 |
| [mangahub.io](https://mangahub.io) |  | 2026-12-15 |
| [mangahub.us](https://mangahub.us) | English | 2026-12-15 |
| [mangaisekaithai.net](https://www.mangaisekaithai.net) | Thai | 2026-12-15 |
| [mangak.io](https://mangak.io) | MangaK, former mangabuddy.com | 2026-12-15 |
| [mangakakalot.fun](https://mangakakalot.fun) | MangaKakalot, English | 2026-12-15 |
| [mangakakalot.gg](https://www.mangakakalot.gg) \* | MangaKakalot | 2026-12-15 |
| [mangakakalove.com](https://www.mangakakalove.com) | MangaKakalot, English | 2026-12-07 |
| [mangakatana.com](https://mangakatana.com) |  | 2026-12-15 |
| [mangakimi.com](https://www.mangakimi.com) | Thai | 2026-12-15 |
| [mangakulesi.com](https://mangakulesi.com) | Turkish | 2026-12-15 |
| [mangalami.com](https://mangalami.com) | LamiManga, Thai | ❌ failing since 2026-12-15 (checked 2026-12-15) |
| [mangalib.me](https://mangalib.me) | MangaLib | 2026-12-15 |
| [mangalivre.to](https://mangalivre.to) | Manga Livre, former mangalivre.tv/mangalivre.net | 2026-12-15 |
| [mangalt.jp](https://mangalt.jp) | Japanese (Comici) | 2026-12-21 |
| [mangamaniacs.org](https://mangamaniacs.org) | English, mostly NSFW, yaoi | 2026-12-15 |
| [mangamoins.com](https://mangamoins.com) \* | MangaMoins, French | 2026-11-28 |
| [manganato.gg](https://www.manganato.gg) \* | MangaNato | 2026-12-15 |
| [manganel.me](https://manganel.me) | MangaNel, English | 2026-12-15 |
| [mangaonline.fun](https://mangaonline.fun) | MangaOnline, English | 2026-12-15 |
| [mangaowl.io](https://mangaowl.io) | English | 2026-12-15 |
| [mangapanda.onl](https://mangapanda.onl) | MangaPanda, English | 2026-12-15 |
| [mangapark.cc](https://mangapark.cc) | MangaPark | 2026-12-21 |
| [mangapark.tv](https://mangapark.tv) | English, unrelated to mangapark.cc | 2026-12-15 |
| [mangapill.com](https://mangapill.com) |  | 2026-12-15 |
| [mangaplus.shueisha.co.jp](https://mangaplus.shueisha.co.jp) | Manga Plus, Shueisha's official reader | 2026-11-23 |
| [mangaread.org](https://www.mangaread.org) |  | 2026-12-15 |
| [mangareader.site](https://mangareader.site) | MangaReader, English | 2026-12-15 |
| [mangareadz.com](https://www.mangareadz.com) | English | 2026-12-07 |
| [mangashelf.co.il](https://mangashelf.co.il) | Hebrew | 2026-12-07 |
| [mangaskai.com](https://mangaskai.com) | Mangas Kaï, French, former mangas-origines.fr | 2026-12-15 |
| [mangaspa.nikkan-spa.jp](https://mangaspa.nikkan-spa.jp) | Japanese (Comici), mostly NSFW | 2026-12-21 |
| [mangastep.com](https://mangastep.com) | Thai | 2026-12-15 |
| [mangasushi.org](https://mangasushi.org) |  | 2026-12-15 |
| [mangasusuku.com](https://mangasusuku.com) | Indonesian, mostly NSFW | 2026-12-15 |
| [mangataro.org](https://mangataro.org) |  | 2026-12-07 |
| [mangatime-square.com](https://mangatime-square.com) | Japanese, Mangatime Square (GigaViewer) | 2026-12-07 |
| [mangatoday.fun](https://mangatoday.fun) | MangaToday, English | 2026-12-15 |
| [mangatop.org](https://mangatop.org) | English | 2026-12-15 |
| [mangatown.com](https://www.mangatown.com) |  | 2026-12-07 |
| [mangatrend.org](https://mangatrend.org) | English | 2026-12-07 |
| [mangavault.lat](https://mangavault.lat) | MangaVault | 2026-12-15 |
| [mangaworld.me](https://www.mangaworld.me) | MangaWorld, Italian, former mangaworld.mx | 2026-12-15 |
| [mangawow.org](https://mangawow.org) | MangaWOW, Turkish | 2026-12-07 |
| [mangaxhentai.com](https://mangaxhentai.com) | Arabic, mostly NSFW | 2026-12-07 |
| [mangazin.org](https://mangazin.org) | MANGA ZIN | ❌ failing since 2026-11-29 (checked 2026-12-15) |
| [mangtto.com](https://mangtto.com) | Mangitto | 2026-10-15 |
| [manhua.zaimanhua.com](https://manhua.zaimanhua.com) | Chinese, Zaimanhua | 2026-12-21 |
| [manhuabug.com](https://www.manhuabug.com) | Thai | 2026-12-07 |
| [manhuahot.com](https://manhuahot.com) | English | 2026-12-21 |
| [manhuanext.com](https://manhuanext.com) | English | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [manhuaplus.com](https://manhuaplus.com) |  | 2026-12-21 |
| [manhuaplus.org](https://manhuaplus.org) | English | 2026-12-15 |
| [manhuaplus.top](https://manhuaplus.top) | English | 2026-12-15 |
| [manhuathai.com](https://www.manhuathai.com) | Thai | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [manhuatop.org](https://manhuatop.org) \* |  | 2026-12-15 |
| [manhuaus.com](https://manhuaus.com) \* |  | 2026-10-15 |
| [manhwa-online.com](https://manhwa-online.com) | Spanish | ❌ failing since 2026-11-30 (checked 2026-12-15) |
| [manhwa18.cc](https://manhwa18.cc) | English, NSFW | 2026-12-21 |
| [manhwa18.net](https://manhwa18.net) | English, NSFW | 2026-12-15 |
| [manhwa18tx.com](https://manhwa18tx.com) | English, NSFW | 2026-12-21 |
| [manhwa68.com](https://manhwa68.com) | English, mostly NSFW | ❌ failing since 2026-11-16 (checked 2026-12-15) |
| [manhwabreakup.com](https://www.manhwabreakup.com) | Thai | 2026-12-21 |
| [manhwabuddy.com](https://manhwabuddy.com) | English, raws | 2026-12-15 |
| [manhwaclub.net](https://manhwaclub.net) | multilingual | 2026-12-15 |
| [manhwaddict.com](https://manhwaddict.com) | English, NSFW | 2026-12-21 |
| [manhwaden.com](https://www.manhwaden.com) | English | 2026-12-15 |
| [manhwadesu.email](https://manhwadesu.email) \* | Indonesian, mostly NSFW, former manhwadesu.wiki | 2026-12-15 |
| [manhwagalaxy.com](https://manhwagalaxy.com) | English, NSFW | 2026-12-21 |
| [manhwahub.to](https://manhwahub.to) | English, mostly NSFW | 2026-12-15 |
| [manhwanex.com](https://manhwanex.com) | English | ❌ failing since 2026-11-29 (checked 2026-12-15) |
| [manhwaonline.org](https://manhwaonline.org) |  | 2026-12-15 |
| [manhwaread.com](https://manhwaread.com) \* | English | 2026-12-10 |
| [manhwareads.com](https://manhwareads.com) | English | 2026-12-15 |
| [manhwatop.com](https://manhwatop.com) | MANHWATOP | 2026-12-15 |
| [manhwaus.net](https://manhwaus.net) | English | 2026-12-21 |
| [manhwaweb.com](https://manhwaweb.com) | Spanish, mostly NSFW | 2026-12-21 |
| [marmota.me](https://marmota.me) | Spanish | 2026-12-15 |
| [mehentai.live](https://mehentai.live) | Vietnamese, mostly NSFW | 2026-12-15 |
| [merlinshoujo.com](https://merlinshoujo.com) | Turkish | 2026-12-21 |
| [mgeko.cc](https://www.mgeko.cc) |  | 2026-12-15 |
| [mhscans.com](https://mhscans.com) | Spanish | 2026-12-15 |
| [mihentai.net](https://mihentai.net) | Indonesian, mostly NSFW | 2026-12-15 |
| [mikrokosmosfb.blogspot.com](https://mikrokosmosfb.blogspot.com) | Turkish, mostly NSFW | 2026-12-15 |
| [mindafansub.nl](https://mindafansub.nl) | Turkish, mostly NSFW, former mindafansub.dev | 2026-12-21 |
| [mistscans.to](https://mistscans.to) |  | 2026-12-22 |
| [mkissa.to](https://mkissa.to) \* |  | 2026-12-15 |
| [monopolymanhua.com](https://monopolymanhua.com) | Spanish | 2026-12-15 |
| [montetaiscanlator.xyz](https://montetaiscanlator.xyz) | Portuguese | 2026-12-22 |
| [mrtenzus.com](https://mrtenzus.com) | Portuguese | ❌ failing since 2026-11-23 (checked 2026-12-15) |
| [mundomanhwa.com](https://mundomanhwa.com) | Spanish | 2026-12-15 |
| [myreadingcomic.com](https://myreadingcomic.com) | English, mostly NSFW | 2026-12-21 |
| [myreadingmanga.info](https://myreadingmanga.info) \* | multilingual, NSFW | 2026-12-15 |
| [nabicix.com](https://www.nabicix.com) | Turkish, former nabimanga.com | 2026-12-15 |
| [namicomic.jp](https://namicomic.jp) | Japanese (Comici) | 2026-12-21 |
| [narasininja.net](https://narasininja.net) | Indonesian | 2026-12-15 |
| [natomanga.com](https://www.natomanga.com) \* | MangaNato, former manganato.com/manganelo.com | 2026-12-15 |
| [natsu.one](https://natsu.one) | NatsuID, Indonesian, some NSFW, former natsu.id | 2026-12-15 |
| [nebulosascan.com](https://nebulosascan.com) | Portuguese | 2026-12-21 |
| [nekoproject.org](https://nekoproject.org) | Spanish | 2026-12-21 |
| [ngamenkomik05.blogspot.com](https://ngamenkomik05.blogspot.com) | Indonesian | 2026-12-07 |
| [nhaduong.com](https://nhaduong.com) | Vietnamese | 2026-12-21 |
| [niji-translations.com](https://niji-translations.com) | Niji, Arabic, yuri | 2026-12-15 |
| [ninjacomics.xyz](https://ninjacomics.xyz) | Portuguese | 2026-12-15 |
| [nocfsb.com](https://nocfsb.com) | Portuguese, mostly NSFW | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [nonafansub.com](https://nonafansub.com) | Turkish, NSFW | ❌ failing since 2026-11-23 (checked 2026-12-15) |
| [noranofansub.com](https://www.noranofansub.com) | NoraNoFansub, Spanish | 2026-12-15 |
| [noromax02.my.id](https://noromax02.my.id) | Indonesian | 2026-12-21 |
| [novelcrow.com](https://novelcrow.com) | English, mostly NSFW, Western comics | 2026-12-07 |
| [noxsubs.net](https://noxsubs.net) | Turkish | 2026-12-21 |
| [ntr-manga.net](https://www.ntr-manga.net) | Thai, mostly NSFW | 2026-12-21 |
| [nyanukafe.com](https://nyanukafe.com) | English | 2026-12-21 |
| [nyraxmanga.com](https://nyraxmanga.com) | Nyrax, some NSFW | 2026-12-15 |
| [nyxscans.com](https://nyxscans.com) | English, locked chapters skipped | 2026-12-15 |
| [octopusmanga.com](https://octopusmanga.com) | English | 2026-12-21 |
| [omegascans.org](https://omegascans.org) | English, some chapters paid | 2026-12-15 |
| [omniscientreadersviewpointt.com](https://omniscientreadersviewpointt.com) | English, single series, use a chapter URL | 2026-12-21 |
| [onemanga.info](https://onemanga.info) | OneManga, English | 2026-12-15 |
| [onepunchmannmanga.com](https://onepunchmannmanga.com) | English, single series, use a chapter URL | 2026-12-21 |
| [online.seinagi.org.es](https://online.seinagi.org.es) | Spanish | 2026-12-15 |
| [onlinechainsawmanmanga.us](https://onlinechainsawmanmanga.us) | English, single series, use a chapter URL | 2026-12-21 |
| [onma.me](https://onma.me) | Arabic, former onma.top | 2026-12-21 |
| [orchisasia.org](https://www.orchisasia.org) | English, mostly NSFW | 2026-12-21 |
| [oremanga.net](https://www.oremanga.net) | Oremanga, Thai | 2026-12-15 |
| [orion-scans.com](https://orion-scans.com) | English, locked chapters skipped | 2026-12-21 |
| [orvmanhwa.online](https://orvmanhwa.online) | English, single series, use a chapter URL | 2026-12-21 |
| [ourfeel.jp](https://ourfeel.jp) | Japanese, Our Feel (GigaViewer) | 2026-12-21 |
| [paradise-bl.com](https://paradise-bl.com) \* | Arabic | 2026-12-15 |
| [paritehaber.com](https://www.paritehaber.com) | English, mostly NSFW | 2026-12-21 |
| [petrotechsociety.org](https://www.petrotechsociety.org) | English, mostly NSFW | 2026-12-21 |
| [phoenixscans.com](https://www.phoenixscans.com) | Phoenix Scans, Italian | 2026-12-21 |
| [piacomic.jp](https://piacomic.jp) | Japanese (Comici) | 2026-12-21 |
| [pornhwareader.com](https://pornhwareader.com) | English, NSFW | ❌ failing since 2026-12-15 (checked 2026-12-15) |
| [pornhwaz.com](https://www.pornhwaz.com) | English, mostly NSFW | 2026-12-21 |
| [projectsuki.com](https://projectsuki.com) |  | 2026-12-21 |
| [qimanga.com](https://qimanga.com) |  | 2026-12-21 |
| [r1.richtoon.top](https://r1.richtoon.top) | Spanish | 2026-12-21 |
| [rackusreads.com](https://rackusreads.com) | Rackus | 2026-12-21 |
| [ragnarokscanlation.org](https://ragnarokscanlation.org) | Spanish | 2026-12-21 |
| [rakuentranslations.com](https://rakuentranslations.com) | Spanish | 2026-12-21 |
| [ravenscans.org](https://ravenscans.org) \* |  | 2026-12-15 |
| [rawdex.net](https://rawdex.net) | mostly NSFW | 2026-12-21 |
| [rawkuma.net](https://rawkuma.net) |  | 2026-12-21 |
| [re-yume.my.id](https://www.re-yume.my.id) | Re-Yume, Indonesian | 2026-12-07 |
| [read-nifteam.info](https://read-nifteam.info) | Italian | 2026-12-21 |
| [read.yagami.me](https://read.yagami.me) | Russian | 2026-12-21 |
| [readberserk.com](https://readberserk.com/manga/berserk/) | English | 2026-12-21 |
| [readcomicsonline.ru](https://readcomicsonline.ru) \* | English, western comics | 2026-12-02 |
| [reader.gtothegreatsite.net](https://reader.gtothegreatsite.net) | GTO The Great Site, Italian | 2026-12-07 |
| [reader.mangatellers.gr](https://reader.mangatellers.gr) | Greek | 2026-12-07 |
| [reader.seinagi.org.es](https://reader.seinagi.org.es) | English | 2026-12-15 |
| [readhunters.xyz](https://readhunters.xyz) | Portuguese | ❌ failing since 2026-12-07 (checked 2026-12-21) |
| [readkagura.com](https://readkagura.com) | English, single series | 2026-12-21 |
| [readmanga18.com](https://readmanga18.com) | English, NSFW | 2026-12-21 |
| [readspyxfamilymanga.com](https://readspyxfamilymanga.com) | English, single series, use a chapter URL | 2026-12-21 |
| [reapertrans.com](https://reapertrans.com) | Thai | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [remanga.org](https://remanga.org) | ReManga, Russian | 2026-12-10 |
| [resetscans.net](https://www.resetscans.net) | English, Reset Scans | 2026-12-15 |
| [revivalscans.com](https://www.revivalscans.com) | English | 2026-12-15 |
| [rimacomiplus.jp](https://rimacomiplus.jp) | Japanese (Comici) | 2026-12-21 |
| [ritharscans.com](https://ritharscans.com) |  | 2026-12-21 |
| [rizzfables.com](https://rizzfables.com) |  | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [rokaricomics.com](https://rokaricomics.com) |  | 2026-12-21 |
| [roliascan.com](https://roliascan.com) |  | 2026-12-21 |
| [rosyscans.com](https://rosyscans.com) | Indonesian | 2026-12-21 |
| [ruahapchanhday2.com](https://ruahapchanhday2.com) | Vietnamese | 2026-12-21 |
| [rubycomics.net](https://rubycomics.net) | English | 2026-12-21 |
| [ruyamanga2.com](https://www.ruyamanga2.com) | Rüya Manga, Turkish | 2026-12-21 |
| [s2read.com](https://s2read.com) | English | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [sacachispa.site](https://sacachispa.site) |  | 2026-12-21 |
| [sakamotodays.com.lv](https://sakamotodays.com.lv) | English, single series | 2026-12-15 |
| [samurai.j5z.xyz](https://samurai.j5z.xyz) | Spanish | ❌ failing since 2026-12-07 (checked 2026-12-21) |
| [sanascans.com](https://sanascans.com) | Sana Scans | 2026-12-21 |
| [sasangeyou.net](https://sasangeyou.net) | Indonesian | 2026-12-15 |
| [scan-inmortal.com](https://scan-inmortal.com) | Spanish | 2026-12-22 |
| [scan-vf.net](https://www.scan-vf.net) | ScanVF | 2026-12-15 |
| [scanpinkrosa.blogspot.com](https://scanpinkrosa.blogspot.com) | Portuguese | 2026-11-30 |
| [scythescans.com](https://scythescans.com) | English | 2026-12-15 |
| [sektedoujin.cc](https://sektedoujin.cc) | Indonesian, mostly NSFW | 2026-12-15 |
| [senkuro.com](https://senkuro.com) | Senkuro, Russian | 2026-12-10 |
| [seraphic-deviltry.com](https://seraphic-deviltry.com) | multilingual | 2026-12-15 |
| [sereinscan.com](https://sereinscan.com) | Turkish | 2026-12-15 |
| [setsuscans.com](https://setsuscans.com) \* |  | 2026-12-15 |
| [shademanga.com](https://www.shademanga.com) | Spanish | 2026-12-10 |
| [shadowceviri.blogspot.com](https://shadowceviri.blogspot.com) | Turkish | 2026-12-15 |
| [shijiescans.com](https://shijiescans.com) | Turkish | ❌ failing since 2026-12-15 (checked 2026-12-15) |
| [shinobiscans.com](https://shinobiscans.com) | Italian | ❌ failing since 2026-12-15 (checked 2026-12-22) |
| [shiyurasub.blogspot.com](https://shiyurasub.blogspot.com) | Indonesian | 2026-12-07 |
| [shonenjumpplus.com](https://shonenjumpplus.com) | Japanese, Jump+ (GigaViewer) | 2026-12-21 |
| [siikomik.com](https://siikomik.com) | Indonesian | 2026-12-15 |
| [silentquill.net](https://silentquill.net) | Armageddon Scanlation | 2026-12-15 |
| [sing-manga.com](https://www.sing-manga.com) | Thai | 2026-12-15 |
| [slowmanga.net](https://www.slowmanga.net) | Thai | 2026-12-22 |
| [snscoeurturkey.blogspot.com](https://snscoeurturkey.blogspot.com) | Turkish, mostly NSFW | 2026-11-30 |
| [solooscan.blogspot.com](https://solooscan.blogspot.com) | Portuguese | 2026-12-07 |
| [spanish.seraphic-deviltry.com](https://spanish.seraphic-deviltry.com) | Spanish, NSFW | 2026-12-15 |
| [speed-manga.com](https://speed-manga.com) | Thai, former speed-manga.net | ❌ failing since 2026-11-09 (checked 2026-12-15) |
| [springtoons.com](https://springtoons.com) | English, mostly NSFW, BL | 2026-12-15 |
| [spyxfamilymanga.com](https://spyxfamilymanga.com) | English, single series, use a chapter URL | 2026-12-15 |
| [squadxfbs.com](https://squadxfbs.com) | Fleur Blanche Scan, Portuguese, former fbsquadx.com | 2026-12-15 |
| [stonescape.xyz](https://stonescape.xyz) |  | 2026-12-15 |
| [studio.booklista.co.jp](https://studio.booklista.co.jp) | Japanese (Comici), mostly NSFW | 2026-12-21 |
| [submanhwa.com](https://submanhwa.com) | Spanish | 2026-12-10 |
| [sunday-webry.com](https://www.sunday-webry.com) | Japanese, Sunday Webry (GigaViewer) | 2026-12-21 |
| [sushiscan.net](https://sushiscan.net) \* |  | 2026-12-15 |
| [sxfmanga.net](https://www.sxfmanga.net) | English, single series | 2026-12-15 |
| [taiyo.moe](https://taiyo.moe) |  | ❌ failing since 2026-11-29 (checked 2026-12-15) |
| [takecomic.jp](https://takecomic.jp) | Japanese, Take Comic (Comici) | 2026-12-21 |
| [tankouhentai.com](https://tankouhentai.com) | Portuguese, mostly NSFW | 2026-12-15 |
| [tanuki-manga.net](https://www.tanuki-manga.net) | Thai | 2026-12-15 |
| [tarotscans.com](https://www.tarotscans.com) | Turkish | 2026-12-15 |
| [tcbonepiecechapters.com](https://tcbonepiecechapters.com) | TCB Scans, former tcbscans.com | 2026-12-15 |
| [teamshadowi.org](https://www.teamshadowi.org) \* | former team-shadowi.com | 2026-12-15 |
| [templecomic.com](https://templecomic.com) \* | Temple Scan, former templetoons.com | 2026-12-16 |
| [tenshimanga.com](https://tenshimanga.com) | Turkish | 2026-12-15 |
| [thaimanga.net](https://www.thaimanga.net) | Thai | ❌ failing since 2026-12-15 (checked 2026-12-15) |
| [the-apothecary-diaries.com](https://the-apothecary-diaries.com) | The Apothecary Diaries | 2026-12-21 |
| [thegirlfromrandomchatting.com](https://thegirlfromrandomchatting.com) | English, single series | 2026-12-15 |
| [tilkiscans.com](https://www.tilkiscans.com) | Turkish | ❌ failing since 2026-12-07 (checked 2026-12-21) |
| [timelesstoons.org](https://timelesstoons.org) | English | 2026-12-15 |
| [tmomanhwa.com](https://tmomanhwa.com) | Spanish, mostly NSFW | 2026-12-15 |
| [tonarinoyj.jp](https://tonarinoyj.jp) | Japanese, Young Jump (GigaViewer) | 2026-12-21 |
| [toomtam-manga.com](https://toomtam-manga.com) | Thai | 2026-12-15 |
| [toongod.cc](https://toongod.cc) | English | 2026-12-15 |
| [toongod.org](https://www.toongod.org) \* |  | 2026-12-15 |
| [toonhunter.com](https://toonhunter.com) | Thai, mostly NSFW | 2026-12-15 |
| [toonily.com](https://toonily.com) \* |  | 2026-12-15 |
| [toonizy.com](https://toonizy.com) | English | 2026-12-21 |
| [toonkotsu.com](https://toonkotsu.com) | English, several groups per chapter | 2026-12-15 |
| [toonx.to](https://toonx.to) \* | mostly NSFW | 2026-11-28 |
| [toonz.to](https://toonz.to) \* |  | 2026-11-28 |
| [topcomicporno.com](https://topcomicporno.com) | Spanish, mostly NSFW | 2026-12-21 |
| [tortugaceviri.com](https://tortugaceviri.com) | Tortuga Çeviri | 2026-12-21 |
| [tritinia.org](https://tritinia.org) | Tritinia Scans | 2026-12-21 |
| [trmanga.com](https://trmanga.com) |  | 2026-12-21 |
| [trmangaoku.com](https://trmangaoku.com) | Turkish | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [truyentranhdammy.site](https://truyentranhdammy.site) | Vietnamese, mostly NSFW, only the newest two chapters without an account | 2026-12-21 |
| [tsundoku.com.br](https://tsundoku.com.br) | Portuguese | 2026-12-21 |
| [tumanga.net](https://tumanga.net) | Spanish | 2026-12-15 |
| [turkcemanga.com](https://turkcemanga.com) | Turkce Manga, Turkish | 2026-12-21 |
| [tuttoanimemanga.net](https://tuttoanimemanga.net) | TuttoAnimeManga, Italian | 2026-12-15 |
| [tvymanga3.com](https://tvymanga3.com) | Tv y Manga, Spanish | 2026-12-21 |
| [twmanga.com](https://www.twmanga.com) | 包子漫画, baozimh.com mirror | 2026-12-15 |
| [uchuujinmangas.com](https://uchuujinmangas.com) | Spanish | 2026-12-15 |
| [undertranslations.com](https://undertranslations.com) | Spanish | 2026-12-21 |
| [up-manga.com](https://www.up-manga.com) | Thai | 2026-12-21 |
| [utoon.us](https://www.utoon.us) | English, UToon | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [utsukushii-bg.com](https://utsukushii-bg.com) | Bulgarian | ❌ failing since 2026-12-21 (checked 2026-12-21) |
| [uzaymanga.com](https://uzaymanga.com) |  | 2026-12-15 |
| [v7.kiryuu.to](https://v7.kiryuu.to) | Indonesian | 2026-12-21 |
| [valirscans.org](https://valirscans.org) | English, locked chapters skipped | 2026-12-21 |
| [vermanhwa.com](https://vermanhwa.com) \* | Spanish | 2026-12-15 |
| [vinlandsaga.website](https://vinlandsaga.website) | English, single series | 2026-12-15 |
| [violetmanga.com](https://violetmanga.com) | Violet Scans, former violetscans.org | 2026-12-21 |
| [visorotaku.com](https://visorotaku.com) | Spanish | 2026-12-15 |
| [vortexscans.org](https://vortexscans.org) |  | 2026-12-15 |
| [w14.maid-sama.com](https://w14.maid-sama.com) | English, single series, rotating wNN subdomain | 2026-12-07 |
| [w14.punchonemanga.com](https://w14.punchonemanga.com) | English, single series | 2026-12-21 |
| [w2.dandadanmanga.net](https://w2.dandadanmanga.net) | English, single series | 2026-11-29 |
| [w2.omniscient-readers-viewpoint.online](https://w2.omniscient-readers-viewpoint.online) | English, single series | 2026-12-15 |
| [w2.ruridragon.com](https://w2.ruridragon.com) | English, single series | 2026-12-21 |
| [w22.thebeginningaftertheendmanga.com](https://w22.thebeginningaftertheendmanga.com) | English, single series | 2026-12-15 |
| [w26.boruto-twobluevortex.com](https://w26.boruto-twobluevortex.com) | English, single series | 2026-12-21 |
| [w27.onepunchman-manga.net](https://w27.onepunchman-manga.net) | English, single series | 2026-12-21 |
| [w28.jujutsukaisen-online.com](https://w28.jujutsukaisen-online.com) | English, single series | 2026-12-21 |
| [w28.read-tokyorevengers.com](https://w28.read-tokyorevengers.com) | English, single series | 2026-12-15 |
| [w50.blue-lock-manga.com](https://w50.blue-lock-manga.com) | English, single series | 2026-12-21 |
| [w53.omniscientreaderviewpoint.com](https://w53.omniscientreaderviewpoint.com) | English, single series | 2026-12-21 |
| [w6.dandadan.net](https://w6.dandadan.net) | English, single series | 2026-12-21 |
| [w82.thetowerofgod.com](https://w82.thetowerofgod.com) | English, single series | 2026-12-15 |
| [w9.kaijimanga.com](https://w9.kaijimanga.com) | English, single series | 2026-12-21 |
| [webtoonia.fun](https://webtoonia.fun) | Turkish, former diamondfansub.com, some NSFW | 2026-12-21 |
| [webtoonoku.org](https://webtoonoku.org) | Turkish, OkuToon | 2026-12-22 |
| [webtoons.com](https://www.webtoons.com) | WEBTOON, free episodes only | 2026-12-15 |
| [weebcentral.com](https://weebcentral.com) |  | 2026-12-21 |
| [witchtoons.net](https://witchtoons.net) | WitchToons, former witchscans.com | 2026-12-21 |
| [wolfscanbr.blogspot.com](https://wolfscanbr.blogspot.com) | Portuguese | 2026-12-15 |
| [writerscans.com](https://writerscans.com) |  | 2026-12-21 |
| [ww1.the-blue-lock.com](https://ww1.the-blue-lock.com) | English, single series, use a chapter URL | 2026-12-15 |
| [ww12.readsnk.com](https://ww12.readsnk.com) | English | 2026-12-21 |
| [ww12.tokyoghoulre.com](https://ww12.tokyoghoulre.com) | English | 2026-12-21 |
| [ww13.readonepiece.com](https://ww13.readonepiece.com) | English | 2026-12-21 |
| [ww5.blmangafree.com](https://ww5.blmangafree.com) | English, single series | 2026-12-15 |
| [ww5.readsololeveling.org](https://ww5.readsololeveling.org) | English, use a series URL | 2026-12-15 |
| [ww6.readchainsawman.com](https://ww6.readchainsawman.com) | English | 2026-12-21 |
| [ww6.readjujutsukaisen.com](https://ww6.readjujutsukaisen.com/manga/jujutsu-kaisen/) | English | 2026-12-21 |
| [ww6.readkingdom.com](https://ww6.readkingdom.com) | English | 2026-12-21 |
| [ww7.readopm.com](https://ww7.readopm.com/manga/one-punch-man/) | English | 2026-12-15 |
| [ww8.read7deadlysins.com](https://ww8.read7deadlysins.com) | English | 2026-12-21 |
| [ww9.readfairytail.com](https://ww9.readfairytail.com) | English | 2026-12-21 |
| [www2.gachiakutas.com](https://www2.gachiakutas.com) | English, single series | 2026-12-15 |
| [xcomic.me](https://xcomic.me) | multilingual, one source per language | 2026-12-15 |
| [xn--l3c0azab5a2gta.com](https://www.xn--l3c0azab5a2gta.com) | Thai | 2026-12-21 |
| [xsano-manga.com](https://www.xsano-manga.com) | Arabic | 2026-12-07 |
| [yakshacomics.com](https://yakshacomics.com) | English | 2026-12-21 |
| [yaoiflix.nl](https://yaoiflix.nl) | Turkish, mostly NSFW | 2026-12-15 |
| [yaoihub.io](https://yaoihub.io) | English, mostly NSFW | 2026-12-21 |
| [yaoiscan.me](https://yaoiscan.me) | English, NSFW | 2026-12-21 |
| [yaoiscan.org](https://yaoiscan.org) | English, mostly NSFW, BL | 2026-12-21 |
| [yokai-team.blogspot.com](https://yokai-team.blogspot.com) | Arabic | 2026-12-15 |
| [younganimal.com](https://younganimal.com) | Japanese, Young Animal (Comici) | 2026-12-21 |
| [youngchampion.jp](https://youngchampion.jp) | Japanese (Comici) | 2026-12-21 |
| [yuri-online.com](https://yuri-online.com) | Spanish, mostly NSFW | 2026-12-07 |
| [yurilab.top](https://yurilab.top) | Indonesian, yuri, some NSFW | 2026-12-21 |
| [yurimoonsub.blogspot.com](https://yurimoonsub.blogspot.com) | Arabic, mostly NSFW | 2026-12-15 |
| [yurionair.top](https://yurionair.top) | Yuri Verso, Portuguese, yuri, some NSFW | 2026-12-21 |
| [zenithscans.com](https://zenithscans.com) | Turkish | ❌ failing since 2026-11-23 (checked 2026-12-15) |
| [zenko.online](https://zenko.online) | Zenko, Ukrainian | 2026-12-10 |
| [zinmanga.net](https://www.zinmanga.net) | ZinManga, English | 2026-12-21 |
| [zonatmo.org](https://zonatmo.org) | TuMangaOnline, former zonatmo.com | 2026-12-21 |

Verified weekly by CI. Sites marked `*` open a browser window, so they are checked by hand and their dates are older. `—` means not checked yet.

</details>

> [!NOTE]
> **Sites marked with `*` need a Chromium-based browser** (Google Chrome,
> Chromium, Brave or Edge). They either render with JavaScript or sit behind a
> Cloudflare challenge. Manga Downloader launches the browser itself and only
> shows a window when a site needs one, remembering the sites that
> needed one until it exits. `--browser-visible` shows it for every site, which
> is rarely needed.

Other sites built on the same platforms often work too, even when they aren't
listed. If one doesn't, [open an issue][issues] or send a pull request.

## Troubleshooting

The [FAQ on the website][faq] has the answers (also in Spanish, Catalan and Japanese):

- [Windows says "Windows protected your PC"][faq-smartscreen]
- [Double-clicking `manga-downloader.exe` just flashes a window][faq-exe]
- [The newest chapter downloads empty or is missing][faq-paywall]
- [Old chapters are missing, or a warning says the range starts before the first chapter][faq-old]
- [A browser window pops up][faq-browser]
- [No browser found][faq-nobrowser]
- [Pages don't show up on my e-reader][faq-ereader]
- [My site isn't supported][faq-unsupported]

## Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

- **Signed**: the Windows builds. For the desktop app, its installer, the
  installer's uninstaller and the app in the portable zip; for the command line,
  `manga-downloader.exe` in each Windows zip. Windows shows the publisher as
  *SignPath Foundation*.
- **Team roles**: committers, reviewers and approvers are Òscar Casajuana
  ([elboletaire](https://github.com/elboletaire)). Outside contributions arrive
  as pull requests, which a maintainer reviews before they're merged.
- **Approval**: every release's signing is approved by hand.
- **Privacy**: this program will not transfer any information to other networked
  systems unless specifically requested by the user or the person installing or
  operating it. The update check is the exception, and you can turn it off. The
  [privacy policy][privacy] explains both.

The full policy is on [the website][code-signing].

## Building from source

The command line tool needs Go 1.26 or newer (`go.mod`):

~~~bash
make install   # download dependencies
make build     # test and build ./manga-downloader
~~~

The desktop app is a [Wails 3](https://wails.io) app: a Go program showing a
React frontend in the system's webview. It needs Go 1.26 or newer (`gui/go.mod`),
Node 22, pnpm 12, macOS 12 or newer on macOS, and on Linux the WebKitGTK 4.1 and
GTK 3 development headers (`libgtk-3-dev libwebkit2gtk-4.1-dev` on Debian and
Ubuntu):

~~~bash
make build/gui         # build ./manga-downloader-gui (frontend first)
make build/gui/linux   # the release's build into gui/build/bin/ (also /windows, /darwin)
make test/gui          # the GUI's vet, race tests and frontend tests
make install/wails3    # the wails3 CLI the Windows and macOS builds and the bindings use
~~~

## A note on AI

AI tools have changed what this project can be. For years, manga-downloader
gained maybe one site a year. With AI, it grew a desktop app and went from 10
supported sites to over 500 in a matter of days.

It isn't "vibe coded", though. Its foundations, the way sites are plugged in
and how chapters are fetched and packed, are the ones I wrote by hand long
before AI was involved, and the architecture is still my call. I review every
change before it lands. Each change also has to pass the tests, and a site has
to pass a real download checked with `verify-cbz`. Contributions go through the
same review: pull requests are judged on design, correctness and evidence,
whoever or whatever wrote them. See [CONTRIBUTING.md](CONTRIBUTING.md).

Responsible use of AI is welcome. The repository ships an `AGENTS.md` and
skills for coding agents, so an agent working on it starts from the project's
conventions.

Everyone taking part in the project is expected to follow its
[Code of Conduct](./CODE_OF_CONDUCT.md).

## Star history

<div align="center">

<a href="https://github.com/elboletaire/manga-downloader/stargazers">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/elboletaire/manga-downloader/stats-data/elboletaire/manga-downloader/charts/stars-dark.svg">
    <img alt="Star history chart" src="https://raw.githubusercontent.com/elboletaire/manga-downloader/stats-data/elboletaire/manga-downloader/charts/stars-light.svg">
  </picture>
</a>

</div>

[downloads badge]: https://raw.githubusercontent.com/elboletaire/manga-downloader/stats-data/elboletaire/manga-downloader/badges/downloads.svg
[app downloads badge]: https://raw.githubusercontent.com/elboletaire/manga-downloader/stats-data/elboletaire/manga-downloader/badges/downloads-app.svg
[cli downloads badge]: https://raw.githubusercontent.com/elboletaire/manga-downloader/stats-data/elboletaire/manga-downloader/badges/downloads-cli.svg
[stars badge]: https://raw.githubusercontent.com/elboletaire/manga-downloader/stats-data/elboletaire/manga-downloader/badges/stars.svg
[release badge]: https://img.shields.io/github/release/elboletaire/manga-downloader.svg
[pulls badge]: https://raw.githubusercontent.com/elboletaire/manga-downloader/stats-data/elboletaire/manga-downloader/badges/docker-pulls.svg
[license badge]: https://img.shields.io/github/license/elboletaire/manga-downloader?color=green
[tests badge]: https://github.com/elboletaire/manga-downloader/actions/workflows/test.yaml/badge.svg?branch=master
[tests]: https://github.com/elboletaire/manga-downloader/actions/workflows/test.yaml

[license]: ./LICENSE
[releases]: https://github.com/elboletaire/manga-downloader/releases
[stargazers]: https://github.com/elboletaire/manga-downloader/stargazers
[website]: https://mangadownloader.cat
[faq]: https://mangadownloader.cat/#faq
[faq-smartscreen]: https://mangadownloader.cat/#faq-smartscreen
[privacy]: https://mangadownloader.cat/en/privacy/
[code-signing]: https://mangadownloader.cat/#code-signing-policy
[faq-exe]: https://mangadownloader.cat/#faq-exe
[faq-paywall]: https://mangadownloader.cat/#faq-paywall
[faq-old]: https://mangadownloader.cat/#faq-old
[faq-browser]: https://mangadownloader.cat/#faq-browser
[faq-nobrowser]: https://mangadownloader.cat/#faq-nobrowser
[faq-ereader]: https://mangadownloader.cat/#faq-ereader
[faq-unsupported]: https://mangadownloader.cat/#faq-unsupported
[homebrew]: https://brew.sh
[issues]: https://github.com/elboletaire/manga-downloader/issues
[docker hub]: https://hub.docker.com/r/elboletaire/manga-downloader
