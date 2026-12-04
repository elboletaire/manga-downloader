# Privacy policy

Effective date: 4 December 2026

This policy covers the manga downloader apps: the command line tool (CLI), the
desktop app for Windows, macOS and Linux, and the iOS and Android apps.

## In short

- No accounts, no ads, no analytics, no tracking and no crash reports.
- The apps request pages directly from the sites you load. The project doesn't sit in between.
- Your settings and downloads stay on your device.
- The desktop app and the CLI check for new releases, and you can turn that off. The mobile apps never check.

## The sites you load

Loading a series or downloading chapters sends requests from your device straight
to the site you chose. As with any visit to a website, the site sees your IP address.

Some sites need a browser. On desktop, the app opens them in a Chrome, Chromium,
Edge or Brave already installed on your computer. Nothing is sent to the project.
The mobile apps can't run these sites.

For MANGA Plus, the first time it's needed the app registers a device with MANGA
Plus's API and keeps the secret it gets back in your user config folder, where
later runs reuse it.

## Settings and downloads

- The desktop app saves its options and preferences in a `gui.json` file in your user config folder.
- The CLI saves no settings. It writes the files you download and, in library mode, a `series.cache.json` next to your `series.yaml`.
- Downloads go to the output folder you choose. On desktop that's your Downloads folder by default. On iPhone and iPad it's the app's Documents folder, shown in the Files app. On Android it's the `Download/Manga Downloader` folder on shared storage, shown in the file manager.
- The apps don't upload your files anywhere.

## Update check

The desktop app checks for a newer release when it starts. The CLI checks only when
you run `version` or `--version`.

The check sends a request to the update server, `releases.mangadownloader.cat`, which
runs on Cloudflare. It contains:

- the client (desktop app or CLI) and its version;
- your operating system and CPU architecture;
- the app's language setting (English, Español, Català, 日本語 or system) and, when it follows the system, your system's locale, such as `fr-FR`. The CLI sends its system locale when it knows it;
- your IP address, which the server receives as any web host does.

The server reads nothing else from the request.

For each check it keeps one record with those fields, the date (UTC) and a hash of your
IP address. The hash is salted with a random key that is replaced at the start of each
month (UTC) and deleted then, so the same IP address can't be linked across months.
The server keeps no request logs: its code never writes requests or IP addresses to a log.
One limit: the database keeps point-in-time backups for about 30 days, so the project's
account owner could restore a key deleted in that time.

If the update server doesn't answer, the check asks GitHub's API directly instead. GitHub
then sees your IP address, under [GitHub's privacy statement](https://docs.github.com/en/site-policy/privacy-policies/github-privacy-statement).

The full details of the server are in its [README](../worker/README.md).

To turn the check off:

- **Desktop app:** open Settings, go to Updates and switch off *Check for new versions at startup*. It's on by default.
- **CLI:** set the environment variable `MANGA_DOWNLOADER_NO_UPDATE_CHECK=1`.

When you choose to install an update from the desktop app, it downloads the release
package and its checksums from GitHub. Nothing is downloaded without that choice.

The mobile apps make no update check and no request to the update server. The app store
updates them.

## Website

The website at mangadownloader.cat is separate from the apps. It uses PostHog for
cookieless analytics.

## Contact

For questions or problems, open an issue on
[GitHub](https://github.com/elboletaire/manga-downloader/issues).

## Changes

If this policy changes, its effective date changes too. Earlier versions are in the
project's repository history.
