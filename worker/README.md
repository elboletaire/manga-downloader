# Update-check Worker

`manga-downloader-updates` answers the desktop app's and the CLI's update check. It serves GitHub's
`releases/latest` JSON unchanged (macOS apps older than the pinned stepping stone get that release instead, see
below), caches it for five minutes, and counts checks without keeping who made them.

## Endpoint

`GET /v1/latest`, with the check's fields as request headers: `X-MD-Client` (`gui` or `cli`), `X-MD-Version`, `X-MD-OS` (GOOS), `X-MD-Arch` (GOARCH), and `X-MD-Lang` and `X-MD-Syslang` when there are any. A field the client has nothing for isn't sent.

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

- `src/index.ts`: routing, parameter clamping, the data point.
- `src/state.ts`: the `UpdateState` Durable Object (SQLite): the monthly salt and the cached release.
- `wrangler.jsonc`: bindings (`UPDATE_STATE`, `UPDATE_CHECKS`), the SQLite migration, observability off.
- `test/worker.test.ts`: the tests, run inside workerd with `@cloudflare/vitest-plugin`.

## Tests and local run

```sh
make test/worker   # from the repo root: install, pnpm test, pnpm typecheck (what CI runs)
pnpm test          # in worker/: vitest in workerd, no network, GitHub is stubbed
pnpm dev           # wrangler dev on localhost, local bindings only
```

## Deploy

The first deploy is by hand, from `worker/`, so the Durable Object namespace (from the migration) exists before CI touches it:

```sh
pnpm exec wrangler login        # or export CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID
pnpm exec wrangler deploy
```

After that, `worker-deploy.yaml` deploys on every push to master that touches `worker/` (or that workflow), and it can be run by hand from master. It runs `make test/worker` first, then `make deploy/worker`.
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
