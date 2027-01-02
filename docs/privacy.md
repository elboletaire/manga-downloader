# Privacy policy

Effective date: 30 December 2026

This policy covers the manga downloader apps: the command line tool (CLI), the
desktop app for Windows, macOS and Linux, and the iOS and Android apps. The website at
mangadownloader.cat is covered in its own section.

## In short

- The apps have no accounts, no ads and no crash reports, and they don't tell the project what you load or download.
- The apps request pages directly from the sites you load. The project doesn't sit in between.
- Your settings and downloads stay on your device.
- The desktop app, the CLI and, from version 30.1.0, the mobile apps check for new releases, and those checks are counted to know how many people use each version. You can turn the check off. Mobile apps before version 30.1.0 never check.
- The app's *Report this problem* button opens a GitHub form in your browser, and only when you press it. Its section says what GitHub receives.
- The website uses cookieless analytics. Its section says what it records.

## Who is responsible

The data controller is Òscar Casajuana Alonso, the maintainer of the project. For private
questions, write to [hello@mangadownloader.cat](mailto:hello@mangadownloader.cat). Problems and public questions go to GitHub issues,
as described under Contact.

## The sites you load

Loading a series or downloading chapters sends requests from your device straight
to the site you chose. As with any visit to a website, the site sees your IP address.

Some sites need a browser. On desktop, the CLI and the app open them in a Chrome,
Chromium, Edge or Brave already installed on your computer, with a temporary profile
that is removed when the browser exits. The browser's own privacy settings and its
vendor's connections still apply. Nothing is sent to the project. The mobile apps
can't run these sites.

For MANGA Plus, the first time it's needed the app registers a device with MANGA Plus's
API. The device ID is a random value generated on your device,
not tied to its hardware. MANGA Plus returns a secret for it, which the app keeps in your
user config folder, where later runs reuse it.

## Settings and downloads

- The desktop app saves its options and preferences in a `gui.json` file in your user config folder.
- From version 30, the desktop and mobile apps also keep the last 100 series you loaded (title, link and date) in `history.json`, next to `gui.json` (on mobile, in the app's private storage), for the URL box's list. You can remove one, or all with *Clear history*, in that list.
- The library files, `series.yaml` and `series.cache.json`, are used by the CLI's library mode and by the desktop app's Library tab. By default `series.yaml` is in your user config folder, and `series.cache.json` sits next to it.
- The CLI saves no other settings.
- Downloads go to the output folder you choose. By default that's your Downloads folder in the desktop app, and the folder you run it from in the CLI. On iPhone and iPad it's the app's Documents folder, shown in the Files app. On Android it's the `Download/Manga Downloader` folder on shared storage, shown in the file manager.
- On mobile, the app's own settings stay in its private storage. Android's backup is off for the app. On iPhone and iPad, device and iCloud backups can include the app's data, its settings and your downloads, unless you turn that off for the app in the system settings.
- The apps don't upload your files anywhere.

## Update check

The desktop app checks for a newer release when it starts, and again when you turn the
check back on. From version 30.1.0 the iOS and Android apps do the same, and once more when
you return to an app whose last check is over a day old. The CLI checks only when you
run `version` or `--version`. Development builds never check, and mobile apps before
version 30.1.0 make no check and no request to the update server.

The check sends a request to the update server, `releases.mangadownloader.cat`, which
runs on Cloudflare. It contains:

- the client (app or CLI) and its version;
- your operating system (Windows, macOS, Linux, iOS or Android) and CPU architecture;
- the app's language setting (English, Español, Català, 日本語 or system) and, when it follows the system, your system's locale, such as `fr-FR`. The CLI sends its system locale when it knows it;
- your IP address, which the server receives as any web host does.

The server reads nothing else from the request.

For each check the server records one data point, in Cloudflare's Workers Analytics
Engine. It holds the fields above, the date (UTC) and a hash of your IP address. No IP
address is stored. The hash is salted with a random key that is replaced at the start of
each month (UTC) and deleted then, so hashes from different months can't be linked. Once
a month's key is gone, its hashes can't be matched to a person or a device, so there is
nothing to find, delete or hand over. One limit:
backups of the key last about 30 days more. Analytics Engine keeps data points for three months, after which
Cloudflare deletes them.

Once a day, a job in the project's repository reads those data points and publishes totals
on the public [`stats-data` branch](https://github.com/elboletaire/manga-downloader/tree/stats-data). For each day
they give the number of checks and of distinct hashes, in total and per client, version,
operating system, CPU architecture, app language and system locale. A total can be as small
as one check. The published totals hold no hashes and no IP addresses, and they are kept
indefinitely.

The server's code writes no request logs, and Workers logging is turned off. Cloudflare,
which hosts the server, handles the request as any web host does, under
[Cloudflare's privacy policy](https://www.cloudflare.com/privacypolicy/).

If the update server doesn't answer, the check asks GitHub's API directly instead. GitHub
then sees your IP address, under [GitHub's privacy statement](https://docs.github.com/en/site-policy/privacy-policies/github-privacy-statement).

The full details of the server are in its [README](https://github.com/elboletaire/manga-downloader/blob/master/worker/README.md).

To turn the check off:

- **Desktop and mobile apps:** open Settings, go to Updates and switch off *Check for new versions at startup*. It's on by default.
- **CLI:** set the environment variable `MANGA_DOWNLOADER_NO_UPDATE_CHECK=1`.

When you choose to install an update from the desktop app, it downloads the release
package and its checksums from GitHub. Nothing is downloaded without that choice.

The mobile apps never download or install an update themselves. On Android the notice
links to the release's APK, which you open to install (Obtainium can do it too). On iPhone
and iPad it tells you to update in AltStore or SideStore. A copy installed from AltStore
PAL is told of a version only once AltStore PAL has it.

## Reporting a problem

The desktop and mobile apps have a *Report this problem* button, shown when a series
doesn't load or a chapter fails, and *Report a problem* in Settings. Nothing below
happens unless you press one of them.

When the app already knows of a newer version, the button shows the update notice first.
Showing it makes no request and copies nothing: what follows happens when you press
*Report it anyway* there.

The button opens the project's bug report form on GitHub in your browser. The text that
fills the form is in the page's address: a title with the series' host and the last error (when there is one), the series' link (none from the Library), the app's version with your
operating system and CPU architecture, and lines of the app's log, which can name the
series you loaded and the folders your files went to. So GitHub receives that text when
the page opens, before you submit anything, together with your IP address, under
[GitHub's privacy statement](https://docs.github.com/en/site-policy/privacy-policies/github-privacy-statement).
In that text your home folder is written as `~`, and a user name or password in the link
is left out.

When the app read the page and no supported site matched it, the button, labelled
*Request this site*, opens the project's *New site request* form instead. Its address carries a title and a site name,
both the host of the series' link, that link without any user name or password, and the
app's version with your operating system and CPU architecture. GitHub receives that text
the same way. This form gets no log, and nothing is copied to your clipboard.

With the bug report form, the button also copies the whole log to your clipboard, to paste if the form opens
empty. That copy is the log as it is, with your home folder's real path. It goes nowhere
unless you paste it.

Nothing is posted until you submit the form, which needs a GitHub account. Once
submitted, the issue is public. The button itself sends nothing to the project.

The CLI has no such button.

## Website

The website at mangadownloader.cat is separate from the apps:

- It's hosted on GitHub Pages and served through Cloudflare. Both receive your IP address and request details as any web host does, under Cloudflare's privacy policy and GitHub's privacy statement.
- AltStore and SideStore, if you use them to install the iOS app, fetch the app's source file (`altstore.json`, or `altstore-pal.json` for AltStore PAL) from mangadownloader.cat, and the app itself from the project's GitHub releases. GitHub Pages, Cloudflare and GitHub receive your IP address for those requests, and those apps have their own privacy policies.
- An install through AltStore PAL also goes through AltStore's servers and through Apple, which reviews that build and lets your device install it. What they record is under their own privacy policies. It changes nothing in what the app itself sends.
- Its page code asks GitHub's API for the latest release, so GitHub receives your IP address for that request too. The answer is kept in your browser's session storage for a short time.
- It keeps your chosen theme in your browser's local storage, and the language you pick in the header in a cookie, `md_lang`, which lasts a year. Both are there only so the site remembers them. It sets no other cookies.
- It uses PostHog for cookieless analytics. PostHog processes the data for the project. It records pageviews and pageleaves, with the page's address, the referrer, and browser and device details. Autocapture, session recordings and surveys are off, and no person profiles are created. The events are stored in the EU. PostHog sees your IP address and may derive an approximate location from it. It keeps the events for the retention period set in the project's PostHog account. There is no consent banner, because the analytics store nothing on your device.
- The manual and privacy pages don't load PostHog.

## Legal basis and transfers

The update check's counts and the website's analytics rest on the project's legitimate
interest in knowing how many people use each version, on which systems, and how the site
is used (Article 6(1)(f) of the GDPR). That holds for every app that makes the check. It is
on by default, and turning it off stops both the check and its counts.

Cloudflare and GitHub can process the data described here in the United States and in
other countries. Both are certified under the EU-U.S. Data Privacy Framework and also rely
on standard contractual clauses, as their policies explain. PostHog stores the website's
analytics in the EU.

## Your rights

You can ask for access to the data held about you, and for its correction, deletion or
restriction. You can object to the update check's counts and to the website's analytics;
turning the update check off also stops its counts. You can also
complain to a data protection supervisory authority in your country. Because the update
server keeps only the salted hashes described above, there is usually nothing identifiable
to find. Send requests to the contact below.

## Children

The apps don't knowingly collect data from anyone, children included. They ask for no
personal details.

## Contact

For private questions, write to [hello@mangadownloader.cat](mailto:hello@mangadownloader.cat). For problems and public questions,
open an issue on [GitHub](https://github.com/elboletaire/manga-downloader/issues).

## Changes

If this policy changes, its effective date changes too. Earlier versions are in the
project's repository history.
