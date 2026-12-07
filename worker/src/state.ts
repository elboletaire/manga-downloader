import { DurableObject } from "cloudflare:workers";

const REPO_RELEASES = "https://api.github.com/repos/elboletaire/manga-downloader/releases";
export const RELEASE_URL = `${REPO_RELEASES}/latest`;
export const CACHE_TTL_MS = 5 * 60 * 1000;
// Shorter than the client's own 5 s timeout, so a slow GitHub never outlasts the client.
const UPSTREAM_TIMEOUT_MS = 2500;
// After a failed refresh, the stale copy is served this long before GitHub is asked again.
const RETRY_AFTER_FAILURE_MS = 60 * 1000;

interface Salt {
  month: string;
  value: string;
}

// A null body is a remembered 404 of a tagged release, so one that isn't published yet isn't asked for on every check.
interface CachedRelease {
  body: string | null;
  fetchedAt: number;
}

const hex = (bytes: Uint8Array) => Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");

const nextUtcMonth = (now: number) => {
  const date = new Date(now);
  return Date.UTC(date.getUTCFullYear(), date.getUTCMonth() + 1, 1);
};

// One instance for the whole app: it holds the month's salt and the cached releases.
export class UpdateState extends DurableObject {
  private inFlight = new Map<string, Promise<string | null>>();

  // Keeps a single salt key, so a new UTC month replaces last month's salt; an alarm drops it at the month's start even without traffic.
  // A salt in the old per-day shape has no month, so it's replaced here too.
  async identify(ip: string): Promise<{ day: string; hash: string }> {
    const now = Date.now();
    const day = new Date(now).toISOString().slice(0, 10);
    const month = day.slice(0, 7);
    let salt = await this.ctx.storage.get<Salt>("salt");
    if (!salt || salt.month !== month) {
      salt = { month, value: hex(crypto.getRandomValues(new Uint8Array(32))) };
      await this.ctx.storage.put("salt", salt);
      await this.ctx.storage.setAlarm(nextUtcMonth(now));
    }
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(salt.value + ip));
    return { day, hash: hex(new Uint8Array(digest)) };
  }

  // Runs at the start of a UTC month. A request that already started this month's salt keeps it.
  async alarm(): Promise<void> {
    const salt = await this.ctx.storage.get<Salt>("salt");
    if (salt && salt.month !== new Date().toISOString().slice(0, 7)) await this.ctx.storage.delete("salt");
  }

  // Serves the cached latest GitHub release, and the last good copy when GitHub fails; null if there is none.
  // Concurrent callers share one upstream request.
  latest(upstream: typeof fetch = fetch): Promise<string | null> {
    return this.release(RELEASE_URL, "release", upstream, false);
  }

  // Same as latest, for the release published under one tag.
  tagged(tag: string, upstream: typeof fetch = fetch): Promise<string | null> {
    return this.release(`${REPO_RELEASES}/tags/${tag}`, `release:${tag}`, upstream, true);
  }

  private release(url: string, key: string, upstream: typeof fetch, cacheMissing: boolean): Promise<string | null> {
    const pending = this.inFlight.get(key) ?? this.load(url, key, upstream, cacheMissing).finally(() => this.inFlight.delete(key));
    this.inFlight.set(key, pending);
    return pending;
  }

  private async load(url: string, key: string, upstream: typeof fetch, cacheMissing: boolean): Promise<string | null> {
    const cached = await this.ctx.storage.get<CachedRelease>(key);
    if (cached && Date.now() - cached.fetchedAt < CACHE_TTL_MS) return cached.body;
    try {
      const headers: Record<string, string> = {
        "User-Agent": "manga-downloader-updates",
        Accept: "application/vnd.github+json",
      };
      // Anonymous calls share Cloudflare's IPs and GitHub's 60/hour limit; a token gets its own.
      const token = (this.env as { GITHUB_TOKEN?: string }).GITHUB_TOKEN;
      if (token) headers.Authorization = `Bearer ${token}`;
      const res = await upstream(url, { headers, signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS) });
      if (res.ok) {
        const body = await res.text();
        await this.ctx.storage.put(key, { body, fetchedAt: Date.now() });
        return body;
      }
      if (res.status === 404 && cacheMissing && !cached?.body) {
        await this.ctx.storage.put(key, { body: null, fetchedAt: Date.now() });
        return null;
      }
      // Only GitHub's answer is logged, never anything about the client; `wrangler tail` shows it.
      console.warn("github release fetch failed", res.status, "remaining", res.headers.get("x-ratelimit-remaining"), "reset", res.headers.get("x-ratelimit-reset"));
    } catch (err) {
      // Network error or timeout: fall through to the stale copy.
      console.warn("github release fetch error", String(err));
    }
    if (!cached?.body) return null;
    // Backdates the copy so it reads as stale only after the retry delay.
    await this.ctx.storage.put(key, { body: cached.body, fetchedAt: Date.now() - CACHE_TTL_MS + RETRY_AFTER_FAILURE_MS });
    return cached.body;
  }
}
