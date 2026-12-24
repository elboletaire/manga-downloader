> This year's present fits in your pocket. Some sideloading required.

## Highlights

Manga Downloader now runs on Android phones and tablets, iPhones and iPads: paste a link or share one from your browser, pick chapters, download. The app also remembers the series you loaded before, on every platform. It now supports **603 sites** (the mobile versions don't support browser based websites).

<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/elboletaire/manga-downloader/0cc208b9a54282e41bbc7d4e8206ec54cbe1bc76/assets/screenshots/21-mobile-dark.webp">
  <img alt="The phone app on an iPhone and an Android phone: a series' chapter list, and a finished run with its Open in Files and Share buttons" src="https://raw.githubusercontent.com/elboletaire/manga-downloader/0cc208b9a54282e41bbc7d4e8206ec54cbe1bc76/assets/screenshots/21-mobile-light.webp" width="600">
</picture>

</div>

### ✨ New

- **Android and iOS apps**: the desktop app's series flow in a touch layout, for Android 11 or newer and iOS/iPadOS 16 or newer. Share a series' link from your browser to load it, send the finished files to a reader app with *Share*, or find them with *Open in Files*. On iPhone and iPad, each EPUB or PDF has a button to add it to Books. Two limits: there's no Library, and the sites that need a browser window don't load. They aren't on the App Store or Google Play, so they're installed by hand:
  - **Android**: download `manga-downloader-android-v30.0.0-arm64.apk` from this release and open it.
  - **iPhone and iPad**: add `https://mangadownloader.cat/altstore.json` as a source in AltStore Classic or SideStore. Both need a computer the first time, and with a free Apple ID they have to refresh the app every 7 days or it stops opening. AltStore PAL can't install it for now.

  The [README](https://github.com/elboletaire/manga-downloader/blob/master/README.md#installing-the-mobile-app) has the install steps, and the [app guide](https://github.com/elboletaire/manga-downloader/blob/master/docs/app.md#mobile-app-ios-and-android) lists every difference from the desktop app and how to check a download. (#607)
- **URL history** (app). The arrow at the end of the URL box, or the down arrow key, lists the series you loaded before, newest first. Type to filter by title or link, and pick one to load it. Each row has a × to remove it, and *Clear history* removes them all. The app keeps the last 100. Thanks @gmaples! (#531, #568)
- **Privacy policy**: [mangadownloader.cat/en/privacy](https://mangadownloader.cat/en/privacy/) says what the apps, the update check and the website send and keep, in English, Spanish, Catalan and Japanese. (#700)

### 🐛 Fixed

- **mangadot.net** downloads again now that its images are behind Cloudflare. Listing a series opens no browser; the first chapter of a run opens one once. Thanks @Codingkingsman for the report! (#685, #695)
- **MangaDex**: series rated pornographic list their chapters again. Thanks @MeHalogen, and @christopherjmartin1973 for the report! (#687, #691)
- **montetaiscanlator, adonisfansub, scan-inmortal, lelscan.net and magustoon** download again after their sites changed. (#661, #696)
- **Moved sites found again**: izanamiscans (now asmori.my.id), mistscans (mistscans.to), ichi-the-witch.com (ww2.readichithewitch.com) and kombatch (kumapoi.cc). (#696)
- **Pages cut short**: when a server cuts a page mid-download, as kamisama's does, the next requests to that host use HTTP/1.1, which gets the pages whole. (#696)
- **Unsolved browser checks**: when a site's check goes unsolved three times in a row, the remaining chapters are marked as failed instead of opening the browser again for each one, a minute at a time. Thanks @siri-northpaw for the report! (#692, #697)
- **File names valid everywhere**: titles with `*`, `|` or a trailing dot made files that Windows can't open or delete, and an Android SD card is just as strict. Names are now valid on Windows, macOS, Linux and Android; see *Changed* below. Thanks @gmaples! (#531, #560)
- **Bundles of a series with `:` in its title** (`Tokyo Ghoul:re`) were saved on Windows as an empty file. The bundle's name now gets the same clean-up as chapter names. Thanks @zzoraemon043, and @MenkOrd for the report! (#688, #689)
- **Memory**: the image memory a run used is given back to the system when it ends, in the command line and the app. Thanks @SamMikaelson! (#517, #518)
- **`--compress` help** lists the formats it re-encodes: JPEG, PNG, WebP and AVIF. Thanks @himanshujain112! (#686)

### 🗑️ Removed

Two sites that are gone: harmony-scan.fr and manga.smuglo.li. (#696)

### ⚠️ Changed

Some files are named differently, so `--skip-existing` (and a library update) won't find the ones saved before under the old name and downloads them once more. Names with none of the following stay exactly as they were:

- `<`, `>`, `|`, `*` and control characters become `_`.
- A leading dot becomes `_`.
- A name Windows reserves (`CON`, `NUL`, `COM1`, …) gets a `_`: `CON_.cbz`.
- A name over 255 bytes, extension included, loses its middle.
- A `--format raw` folder loses its trailing dots and spaces.
- A bundle's series title is cleaned like a chapter's, so `/ \ : ? "` in it no longer reach the file name.

The clean-up now covers the text of `--filename-template` too, not only the titles: a `/` typed in the template becomes `_`, so a template can't make subfolders. Use `--series-folder` for that. The full rules are in [File names](https://github.com/elboletaire/manga-downloader/blob/master/docs/cli.md#file-names).

mangadot.net now needs a browser to download, so it doesn't work in the mobile apps.

**Full Changelog**: https://github.com/elboletaire/manga-downloader/compare/v29.0.0...v30.0.0

