# Store listings

The text the mobile app's store pages show, and the answers to the store questionnaires. The Play folders follow the fastlane supply layout; the App Store folders hold the fields App Store Connect asks for.

## Layout

- `android/<locale>/`: `title.txt`, `short_description.txt`, `full_description.txt` (Google Play).
- `ios/<locale>/`: `name.txt`, `subtitle.txt`, `keywords.txt`, `description.txt`, `promotional_text.txt`, `privacy_url.txt`, `support_url.txt` (App Store Connect).

Limits: Play's title is 30 characters, the short description 80, the full one 4000. The App Store's name and subtitle are 30 characters, keywords 100 bytes, the description 4000 and the promotional text 170.

## Locales

- **Google Play: `en-US`, `es-ES`, `ca`, `ja-JP`.** Play's codes are a language with an optional region. Catalan is plain `ca`, and Japanese is `ja-JP`.
- **App Store Connect: `en-US`, `es-ES`, `ca`, `ja`.** Apple's list includes Catalan (`ca`), so it's on iOS too. Confirm that `ca` is offered on the store's localization list before the first upload.

The website's Spanish, Catalan and Japanese copy is the source of the translations, following the gui skill's glossary.

## Policy

The text never names a third-party site or brand (App Store guideline 5.2.3, Google Play's IP policy). It describes the app as a downloader for chapters from sites the user pastes a link to. The check below enforces it.

## Check

`make check/store` runs `node packaging/store/check.mjs`: it has no dependencies and no install step. It fails on any field over its limit, on a missing file or locale, on an empty or padded value, on a non-HTTPS URL, on spaces after the keyword commas, and on any banned name. Banned names are `mangadex` plus every hostname in the README's supported-sites table, matched case-insensitively. The table is read at run time, so the list follows it; brands that aren't sites are added by hand in the script.

The check doesn't run in CI yet.

## Console answers

### Google Play data safety

- Data collected: **none**. Data shared: **none**.
- Data encrypted in transit: **yes**. This assumes the app only contacts sites over HTTPS; the Android manifest doesn't allow cleartext traffic, but confirm that no supported site is reached over plain HTTP.
- Deletion request: **not needed**, since the app collects no data and has no account.

### App Store App Privacy

- **Data Not Collected.**

### Export compliance

- Exempt: the app uses only HTTPS. `ITSAppUsesNonExemptEncryption` is `false` in `gui/build/ios/Info.plist`, so App Store Connect won't ask again.

### Google Play foreground service (dataSync)

> Manga Downloader saves the chapters the user selects as CBZ/EPUB/PDF files on the device. Each download starts only when the user taps Download; the dataSync foreground service keeps that transfer running while the app is in the background, shows its progress in a notification, and stops when the download finishes or is cancelled. Nothing is uploaded.

The declaration asks for a screen recording of the service running, which is a user-only step.

### App Review notes

> Manga Downloader downloads chapters from web pages whose links the user pastes. It doesn't host, index or recommend any content.
>
> To test: open the app, paste the link to a series page from a public site that needs no account (test link: `<TEST LINK, to fill in>`), wait for the title and chapter list, select one or two chapters, and tap Download. The files are saved on the device and open in any reader app that supports CBZ, EPUB or PDF.
>
> The Library of followed series is a desktop feature and isn't in this app. Sites that need a browser (for JavaScript or a Cloudflare check) aren't available on mobile, so please test with a site that works without one.

### Content rating

- **App Store:** Apple's current tiers are 4+, 9+, 13+, 16+ and 18+, with no 17+. Answer the questionnaire honestly; the downloaded content isn't filtered, so expect **18+**. Answer "Unrestricted Web Access: Yes".
- **Google Play (IARC):** answer honestly. Expect a mature rating, since the downloaded content isn't filtered.

## User-only steps

The steps only the account holder can take (store accounts and submissions, the privacy page, the screenshots, the foreground-service video and the rating questionnaires) are listed in the pull request description.
