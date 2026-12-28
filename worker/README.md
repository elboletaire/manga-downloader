# Workers

Two Cloudflare Workers share this folder: `manga-downloader-updates`, the update check, which most of this file is about, and `manga-downloader-lang`, the website's [language redirect](#language-redirect-manga-downloader-lang).

`manga-downloader-updates` answers the update check of the apps (desktop, and iOS and Android from version 30.0.2) and of the CLI. It serves GitHub's
`releases/latest` JSON unchanged (macOS apps older than the pinned stepping stone get that release instead, see
below), caches it for five minutes, and counts checks without keeping who made them.

## Endpoint

`GET /v1/latest`, with the check's fields as request headers: `X-MD-Client` (`gui` or `cli`), `X-MD-Version`, `X-MD-OS` (GOOS, so `ios` and `android` for the mobile apps), `X-MD-Arch` (GOARCH), and `X-MD-Lang` and `X-MD-Syslang` when there are any. A field the client has nothing for isn't sent.

Clients up to 23.0.1 sent the same fields as query params (`?client=…&version=…&os=…&arch=…&lang=…&syslang=…`). The Worker still reads them when a header is missing, and a header wins when both are there.

- `200` with GitHub's release JSON, byte-for-byte, as `application/json`.
- A macOS app (`X-MD-Client` `gui`, `X-MD-OS` `darwin`) older than `DARWIN_STEP` (`src/index.ts`, v28.1.0) gets that release instead of the latest, since the Wails 3 build needs macOS 12. A newer macOS app, every other client, and any version that isn't plain `MAJOR.MINOR.PATCH` get the latest. The step is served only when it's older than the latest, and the latest is served while the step isn't published yet.
- `502` when GitHub fails and nothing is cached. Clients fall back to GitHub directly, so this is never fatal for them.
- Missing or odd fields are fine: each one keeps `[A-Za-z0-9._-]` characters, is cut to 32, and becomes `unknown` when empty (`lang` and `syslang`: `""`).
- `HEAD` answers like `GET` without a body and without counting. `OPTIONS` gets `204`. Other methods get `405`, other paths `404`.

## What is recorded

One Analytics Engine data point per `GET` (dataset `manga_downloader_checks`):

| Field | Value |
| --- | --- |
| `index1` | hex SHA-256 of (the month's salt + the client IP) |
| `blob1`–`blob4` | `client`, `version`, `os`, `arch` (clamped as above) |
| `blob5` | UTC date, `YYYY-MM-DD` |
| `blob6` | the app's UI language setting (`lang`: `en`, `es`, `ca`, `ja` or `system`), clamped as above, `""` when not sent |
| `blob7` | the system's locale (`syslang`, e.g. `fr-FR`), sent by the CLI when it knows the locale and by the app only with `X-MD-Lang: system`, clamped as above, `""` when not sent |
| `double1` | `1` |

The salt is 32 random bytes, created on the first request of each UTC month and held in the Durable Object.
The first request of a new month overwrites last month's salt, and an alarm set for the next UTC month start (00:00 UTC on the 1st) deletes it even without traffic.
So the code never keeps a salt past its month, and hashes from different months can't be linked.

Honest limit: SQLite-backed Durable Objects keep about 30 days of point-in-time recovery, so the account owner could restore a deleted salt from there.
The deletion is what the code does, not an unrecoverable erase.

**Not recorded:** the IP itself, any other header (only the `X-MD-*` ones and the query params above are read), the User-Agent, the path, request logs.
Observability is disabled in `wrangler.jsonc`, and the code never logs requests, headers, IPs or the salt.
The only log line is GitHub's answer when the release fetch fails (status and rate-limit headers), visible live with `wrangler tail`.

An optional `GITHUB_TOKEN` secret (a fine-grained, read-only token for public repositories) gives the fetch its own GitHub rate limit instead of the one Cloudflare's shared IPs use up: `pnpm exec wrangler secret put GITHUB_TOKEN`.

## Layout

`manga-downloader-updates`:

- `src/index.ts`: routing, parameter clamping, the data point.
- `src/state.ts`: the `UpdateState` Durable Object (SQLite): the monthly salt and the cached release.
- `wrangler.jsonc`: bindings (`UPDATE_STATE`, `UPDATE_CHECKS`), the SQLite migration, observability off.
- `test/worker.test.ts`: the tests, run inside workerd with `@cloudflare/vitest-plugin`.

`manga-downloader-lang`:

- `src/lang.ts`: the redirect of `/`, everything else passed through.
- `src/locale.ts`: the `Accept-Language` and cookie parsing, and the choice of language (pure).
- `wrangler.lang.jsonc`: the route, `workers_dev` off, observability off. No bindings.
- `test/lang.test.ts`: its tests.
- `../website/src/lang.ts`: the languages and the cookie's name, imported from the website so the two can't drift.

## Tests and local run

```sh
make test/worker   # from the repo root: install, pnpm test, pnpm typecheck, for both Workers (what CI runs)
pnpm test          # in worker/: vitest in workerd, no network, GitHub is stubbed
pnpm dev           # wrangler dev on localhost, local bindings only (the update check)
pnpm exec wrangler dev -c wrangler.lang.jsonc   # the language redirect
```

## Deploy

The update-check Worker's first deploy is by hand, from `worker/`, so the Durable Object namespace (from the migration) exists before CI touches it:

```sh
pnpm exec wrangler login        # or export CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID
pnpm exec wrangler deploy
```

After that, `worker-deploy.yaml` deploys both Workers on every push to master that touches `worker/`, `website/src/lang.ts` (the language Worker's list) or that workflow, and it can be run by hand from master. It runs `make test/worker` first, then `make deploy/worker` (`wrangler deploy`, then `wrangler deploy -c wrangler.lang.jsonc`). The language Worker needs no first deploy by hand, but does nothing until the [setup below](#setup-once-by-hand) is done.
It needs two repository secrets:

- `CLOUDFLARE_API_TOKEN`: a token from the "Edit Cloudflare Workers" template, scoped to the one account.
- `CLOUDFLARE_ACCOUNT_ID`: the account's ID.

The Analytics Engine dataset is created on the first write, so it needs no setup.

## Custom domain (`releases.mangadownloader.cat`)

The apps ask `https://releases.mangadownloader.cat`, a Workers custom domain set in `wrangler.jsonc` (`routes`), so a deploy creates its DNS record and certificate. `workers_dev` stays on, so `manga-downloader-updates.elboletaire.workers.dev` keeps working too.

## Querying the counts

Analytics Engine SQL runs through the API, with a token that can read Analytics:

```sh
curl -s "https://api.cloudflare.com/client/v4/accounts/$CLOUDFLARE_ACCOUNT_ID/analytics_engine/sql" \
  -H "Authorization: Bearer $CLOUDFLARE_API_TOKEN" \
  --data "SELECT blob5 AS day, count(DISTINCT index1) AS uniques, sum(_sample_interval) AS checks FROM manga_downloader_checks GROUP BY day ORDER BY day DESC LIMIT 30"
```

`uniques` is distinct salted hashes per day. The hash stays the same all month, so a user counts once per day in this query, and once per month when grouped by month (`substring(blob5, 1, 7)`).

The phones' counts are rougher, as a hash is an address, not a device. A carrier puts many phones behind one address, which counts them as one. A phone that moves between Wi-Fi and mobile data, or gets a new IPv6 prefix, counts several times in a month, less so in a day. A phone and a computer on the same Wi-Fi share a hash: the total counts them once, and the split by `os` shows both. Nothing fixes this without a device ID, which the project doesn't keep.

## Language redirect (`manga-downloader-lang`)

The website has one page per language (`/en/`, `/es/`, `/ca/`, `/ja/`). This Worker sits in front of it on the route `mangadownloader.cat/*` and answers `GET` and `HEAD` `/` with a `302` to `/<lang>/`; every other request goes to GitHub Pages untouched. The language is, in order:

1. the `md_lang` cookie, when it names a published language. The website sets it when a visitor picks a language in the switcher, and the Worker sends it again with the redirect to renew its year (Safari caps the life of cookies set by scripts).
2. the first published language in `Accept-Language`, by q-value, matched on the primary subtag only (`ja-JP` is `ja`, `fr-CA` matches nothing).
3. `en`.

The query string is kept (`/?a=1` goes to `/en/?a=1`), and the browser keeps the `#fragment` itself. The answer carries `Cache-Control: private, no-store` and `Vary: Accept-Language, Cookie`, so no cache gives one visitor another's language.

It reads only that cookie and that header. It stores nothing, sets no cookie of its own (a detected language is never saved, only the visitor's own choice is renewed), and logs nothing: observability is off in `wrangler.lang.jsonc`. `workers_dev` is off too, as the Worker is only of use on the route.

The languages are `LANGS` in `website/src/lang.ts`, so a language added to the website reaches the Worker with the deploy that merge triggers.

Without the Worker (the proxy off, or the site on another domain) `/` is GitHub Pages' own copy of the English page, whose canonical is `/en/`.

### Setup, once, by hand

The route only works while Cloudflare proxies the apex, so the order matters:

1. Merge, so `worker-deploy.yaml` deploys the Worker. Its route does nothing while the apex is DNS-only.
2. Run the Website workflow (`pages.yaml`) by hand from master, the only branch Pages deploys from, and check `https://mangadownloader.cat/en/` answers `200`. The Worker would redirect to a 404 otherwise.
3. In the zone's SSL/TLS settings, set the mode to **Full** (not Full (strict)) and turn on **Always Use HTTPS**. GitHub Pages may not renew its own certificate while it's behind the proxy (unverified), and Full accepts an expired one.
4. Add a Workers Route `mangadownloader.cat/assets/*` with Worker **None**, so the hashed assets don't count against the free plan's 100,000 requests a day, which the account's Workers share. Set the `/*` route to fail open, so the site stays up past that limit.
5. Keep **Bot Fight Mode** off, or check that the daily Pages job can still read `build-sha.txt` from the live site with it on.
6. Turn the proxy on for the apex `A` and `AAAA` records. Leave `www` DNS-only.
7. Verify:

```sh
curl -sI https://mangadownloader.cat/ | grep -i '^location'                               # /en/
curl -sI -H 'Accept-Language: ja' https://mangadownloader.cat/ | grep -i '^location'      # /ja/
curl -sI -H 'Cookie: md_lang=ca' https://mangadownloader.cat/ | grep -i '^location'       # /ca/
curl -sI 'https://mangadownloader.cat/?a=1' | grep -i '^location'                         # /en/?a=1
curl -s -o /dev/null -w '%{http_code}\n' https://mangadownloader.cat/es/                  # 200, and the same for a file under /assets/
curl -s -o /dev/null -w '%{http_code}\n' https://releases.mangadownloader.cat/v1/latest   # 200: the update check is untouched
```

To roll back, turn the proxy off on those records: the route stops matching and `/` is the English page again.
