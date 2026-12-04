# Store listings

The text the mobile app's store pages show, and the answers to the store questionnaires. The Play folders follow the fastlane supply layout; the App Store folders hold the fields App Store Connect asks for.

## Layout

- `android/<locale>/`: `title.txt`, `short_description.txt`, `full_description.txt` (Google Play).
- `ios/<locale>/`: `name.txt`, `subtitle.txt`, `keywords.txt`, `description.txt`, `promotional_text.txt`, `privacy_url.txt`, `support_url.txt` (App Store Connect).

The images (Play's icon and feature graphic, and both stores' screenshots in the same locales) are in `assets/store/`, retaken with `tools/store-shots/` (see its README).

Limits: Play's title is 30 characters, the short description 80, the full one 4000. The App Store's name and subtitle are 30 characters, keywords 100 bytes, the description 4000 and the promotional text 170.

## Locales

- **Google Play: `en-US`, `es-ES`, `ca`, `ja-JP`.** Play's codes are a language with an optional region. Catalan is plain `ca`, and Japanese is `ja-JP`.
- **App Store Connect: `en-US`, `es-ES`, `ca`, `ja`.** Apple's list includes Catalan (`ca`), so it's on iOS too. Confirm that `ca` is offered on the store's localization list before the first upload.

The website's Spanish, Catalan and Japanese copy is the source of the translations, following the gui skill's glossary.

## Policy

The text never names a third-party site or brand (App Store guideline 5.2.3, Google Play's IP policy). It describes the app as a downloader for chapters from sites the user pastes a link to. The check below enforces it.

## Check

`make check/store` runs `node packaging/store/check.mjs`: it has no dependencies and no install step, and `website-test.yaml` runs it on every change to this folder. It fails on any field over its limit, on a missing file or locale, on an empty or padded value, on a non-HTTPS URL, on spaces after the keyword commas, and on any banned name.

Banned names are `mangadex`, `cloudflare`, every hostname in the README's supported-sites table (matched as substrings), each host's second-level label (a suffix part of three characters or fewer, like `my` in `maid.my.id`, is skipped) and the platform and publisher names in `BRANDS` in the script (`naver`, `webtoon`, `comici`, `shueisha`, ...), matched as whole words. The Notes column isn't scanned, since series titles there are plain words. Add a brand to `BRANDS` when a note starts naming a new platform. The table is read at run time, so the list follows it. Its row count must equal its own "Show all N" line, so a partial read fails. A few labels that are real words are allowed in `ALLOWED_LABELS` in the script.

The listings' privacy URLs (`/privacy/` and its `es`, `ca` and `ja` versions) point at the website's privacy page (`docs/privacy*.md`). It has to be published before release, or the stores' privacy links 404.

## Console answers

### Google Play data safety

- Data collected: **none**. Data shared: **none**.
- Data encrypted in transit: not asked. Play only asks this once some data is declared as collected; with "none" the question doesn't come up. Go's `net/http` ignores Android's cleartext policy, so the manifest doesn't stop plain HTTP either.
- Deletion request: **not needed**, since the app collects no data and has no account.

### App Store App Privacy

- **Data Not Collected.**

### Export compliance

- Exempt: the app uses encryption only for standard TLS (HTTPS, from Go's standard library). `ITSAppUsesNonExemptEncryption` is `false` in `gui/build/ios/Info.plist`, so App Store Connect won't ask again.

### Google Play foreground service (dataSync)

> Manga Downloader saves the chapters the user selects as CBZ/EPUB/PDF files on the device. Each download starts only when the user taps Download; the dataSync foreground service keeps that transfer running while the app is in the background, shows its progress in a notification, and stops when the download finishes or is cancelled. Nothing is uploaded.

The declaration asks for a screen recording of the service running, which is a user-only step.

### App Review notes

> Manga Downloader downloads chapters from web pages whose links the user pastes. It doesn't host, index or recommend any content, and it's meant for content the user is entitled to save.
>
> To test: open the app, paste the link to a series page from a site that clearly allows downloads and needs no account (test link: `<TEST LINK, to fill in: a site that allows downloads>`), wait for the title and chapter list, select one or two chapters, and tap Download. The files are saved on the device and open in any reader app that supports CBZ, EPUB or PDF.
>
> The Library of followed series is a desktop feature and isn't in this app. Some sites only open in a full web browser; those aren't available on mobile, so please test with a site that works without one.

### Content rating

- **App Store:** Apple's current tiers are 4+, 9+, 13+, 16+ and 18+, with no 17+. Answer the questionnaire honestly; the downloaded content isn't filtered, so expect **18+**. Answer "Unrestricted Web Access: Yes".
- **Google Play (IARC):** answer honestly. Expect a mature rating, since the downloaded content isn't filtered.

## User-only steps

The steps only the account holder can take (store accounts and submissions, the screenshots, the foreground-service video and the rating questionnaires) are listed in the pull request description.
