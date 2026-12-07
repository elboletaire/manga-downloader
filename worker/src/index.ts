import type { UpdateState } from "./state";

export { UpdateState } from "./state";

declare global {
  namespace Cloudflare {
    interface Env {
      UPDATE_CHECKS: AnalyticsEngineDataset;
      UPDATE_STATE: DurableObjectNamespace<UpdateState>;
      // Optional: a read-only GitHub token, so the release fetch isn't rate-limited with other Workers
      GITHUB_TOKEN?: string;
    }
  }
}

const MAX_PARAM_LENGTH = 32;
const ALLOW = "GET, HEAD";
// The Wails 3 build needs macOS 12, and the macOS app's updater refuses such a bundle only from this release on.
const DARWIN_STEP = "v28.1.0";

const text = (body: string, status: number, headers: HeadersInit = {}) =>
  new Response(body, { status, headers: { "Content-Type": "text/plain; charset=utf-8", ...headers } });

// Drops anything outside the charset, so a crafted value can't pollute the dataset.
// `missing` is what an empty value records: "" means "not sent" for the language fields.
const clean = (value: string | null, missing = "unknown") =>
  (value ?? "").replace(/[^A-Za-z0-9._-]/g, "").slice(0, MAX_PARAM_LENGTH) || missing;

// The X-MD-* header wins; the query param of the same name serves clients older than the headers.
const field = (request: Request, url: URL, name: string, missing = "unknown") =>
  clean(request.headers.get(`X-MD-${name}`) || url.searchParams.get(name.toLowerCase()), missing);

// Only plain MAJOR.MINOR.PATCH counts; dev builds and prereleases don't parse, so they get the latest.
const semver = (value: string): number[] | null => {
  const match = /^v?(\d+)\.(\d+)\.(\d+)$/.exec(value);
  return match ? match.slice(1).map(Number) : null;
};

const olderThan = (version: string, than: string) => {
  const a = semver(version);
  const b = semver(than);
  if (!a || !b) return false;
  const i = a.findIndex((n, k) => n !== b[k]);
  return i !== -1 && a[i] < b[i];
};

// The tag_name of a release body, "" when there isn't one.
const tagOf = (body: string): string => {
  try {
    const tag = JSON.parse(body).tag_name;
    return typeof tag === "string" ? tag : "";
  } catch {
    return "";
  }
};

export default {
  async fetch(request: Request, env: Cloudflare.Env): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname !== "/v1/latest") return text("Not found", 404);
    if (request.method === "OPTIONS") return new Response(null, { status: 204, headers: { Allow: ALLOW } });
    if (request.method !== "GET" && request.method !== "HEAD") {
      return text("Method not allowed", 405, { Allow: ALLOW });
    }

    const state = env.UPDATE_STATE.getByName("updates");
    const client = field(request, url, "Client");
    const version = field(request, url, "Version");
    const os = field(request, url, "OS");
    if (request.method === "GET") {
      // Recording must never fail the update check, so errors are dropped on purpose.
      try {
        const { day, hash } = await state.identify(request.headers.get("CF-Connecting-IP") ?? "");
        env.UPDATE_CHECKS.writeDataPoint({
          indexes: [hash],
          blobs: [
            client,
            version,
            os,
            field(request, url, "Arch"),
            day,
            field(request, url, "Lang", ""),
            field(request, url, "Syslang", ""),
          ],
          doubles: [1],
        });
      } catch {}
    }

    const latest = await state.latest();
    if (latest === null) return text("Update check unavailable", 502);
    // A macOS app older than the step is walked through it, unless the latest is no newer than the step.
    const step =
      client === "gui" && os === "darwin" && olderThan(version, DARWIN_STEP) && olderThan(DARWIN_STEP, tagOf(latest))
        ? await state.tagged(DARWIN_STEP)
        : null;
    const release = step ?? latest;
    const headers = { "Content-Type": "application/json", "Cache-Control": "no-store" };
    return new Response(request.method === "HEAD" ? null : release, { headers });
  },
} satisfies ExportedHandler<Cloudflare.Env>;
