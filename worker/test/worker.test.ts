import { env, runDurableObjectAlarm, runInDurableObject } from "cloudflare:test";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import worker from "../src/index";
import { CACHE_TTL_MS } from "../src/state";

// Whitespace and non-ASCII on purpose: the Worker must not re-serialise the body.
const RELEASE = '{ "tag_name":"v23.0.0",  "name":"Ünïcode ☃", "assets":[] }\n';
const NEWER = '{"tag_name":"v23.1.0"}';
const IP = "203.0.113.77";
const BASE = "https://updates.test";

const stub = () => env.UPDATE_STATE.getByName("updates");
const points: AnalyticsEngineDataPoint[] = [];
const testEnv = {
  UPDATE_STATE: env.UPDATE_STATE,
  UPDATE_CHECKS: { writeDataPoint: (p: AnalyticsEngineDataPoint) => points.push(p) },
} as Cloudflare.Env;

const latest = (query = "client=gui&version=23.0.0&os=linux&arch=amd64", ip = IP) =>
  worker.fetch(new Request(`${BASE}/v1/latest?${query}`, { headers: { "CF-Connecting-IP": ip } }), testEnv);
const request = (path: string, init: RequestInit = {}) => worker.fetch(new Request(`${BASE}${path}`, init), testEnv);

// The release lookup runs inside the Durable Object, so tests drive it there with a stand-in for GitHub.
const ok = (body: string) => async () => new Response(body, { headers: { "Content-Type": "application/json; charset=utf-8" } });
const fail = async () => new Response("rate limited", { status: 403 });
const upstream = (fetchFn: typeof fetch) => runInDurableObject(stub(), (instance) => instance.latest(fetchFn));

// Expires the cached release by moving its fetch time back past the TTL.
const expireCache = () =>
  runInDurableObject(stub(), async (_, state) => {
    const cached = await state.storage.get<{ body: string; fetchedAt: number }>("release");
    await state.storage.put("release", { ...cached, fetchedAt: Date.now() - CACHE_TTL_MS - 1 });
  });
const primeCache = (body: string) =>
  runInDurableObject(stub(), (_, state) => state.storage.put("release", { body, fetchedAt: Date.now() }));

const today = () => new Date().toISOString().slice(0, 10);

beforeEach(async () => {
  points.length = 0;
  // Storage isn't always reset between tests, so start each one empty.
  await runInDurableObject(stub(), (_, state) => state.storage.deleteAll());
});

describe("GitHub release lookup", () => {
  it("returns GitHub's JSON byte-for-byte, with the headers GitHub expects", async () => {
    const body = await upstream(async (url, init) => {
      const headers = new Headers(init?.headers);
      const expected = headers.get("User-Agent") && headers.get("Accept") === "application/vnd.github+json";
      return expected && url === "https://api.github.com/repos/elboletaire/manga-downloader/releases/latest"
        ? new Response(RELEASE)
        : new Response("bad request", { status: 400 });
    });
    expect(body).toBe(RELEASE);
  });

  it("caches the release for five minutes", async () => {
    expect(await upstream(ok(RELEASE))).toBe(RELEASE);
    expect(await upstream(ok(NEWER))).toBe(RELEASE);

    await expireCache();
    expect(await upstream(ok(NEWER))).toBe(NEWER);
  });

  it("serves the stale copy when GitHub fails", async () => {
    await upstream(ok(RELEASE));
    await expireCache();
    expect(await upstream(fail)).toBe(RELEASE);
  });

  it("serves the stale copy when GitHub is unreachable", async () => {
    await upstream(ok(RELEASE));
    await expireCache();
    expect(await upstream(() => Promise.reject(new TypeError("network down")))).toBe(RELEASE);
  });

  it("waits a minute before asking GitHub again after a failed refresh", async () => {
    await upstream(ok(RELEASE));
    await expireCache();
    expect(await upstream(fail)).toBe(RELEASE);
    expect(await upstream(ok(NEWER))).toBe(RELEASE);

    await expireCache();
    expect(await upstream(ok(NEWER))).toBe(NEWER);
  });

  it("shares one GitHub request between concurrent callers", async () => {
    const counts = await runInDurableObject(stub(), async (instance) => {
      let calls = 0;
      const slow = async () => {
        calls++;
        await new Promise((resolve) => setTimeout(resolve, 10));
        return new Response('{"tag_name":"v23.0.0"}');
      };
      const bodies = await Promise.all([instance.latest(slow), instance.latest(slow), instance.latest(slow)]);
      return { calls, bodies };
    });
    expect(counts.calls).toBe(1);
    expect(counts.bodies).toEqual(['{"tag_name":"v23.0.0"}', '{"tag_name":"v23.0.0"}', '{"tag_name":"v23.0.0"}']);
  });

  it("returns null when GitHub fails and nothing is cached", async () => {
    expect(await upstream(fail)).toBeNull();
  });
});

describe("GET /v1/latest", () => {
  it("answers with the cached release as JSON", async () => {
    await primeCache(RELEASE);
    const res = await latest();
    expect(res.status).toBe(200);
    expect(res.headers.get("Content-Type")).toBe("application/json");
    expect(await res.text()).toBe(RELEASE);
  });

  it("answers 502 when the release can't be had", async () => {
    const down = {
      UPDATE_CHECKS: testEnv.UPDATE_CHECKS,
      UPDATE_STATE: { getByName: () => ({ identify: async () => ({ day: today(), hash: "x" }), latest: async () => null }) },
    } as unknown as Cloudflare.Env;
    const res = await worker.fetch(new Request(`${BASE}/v1/latest`), down);
    expect(res.status).toBe(502);
  });

  it("clamps and sanitises the query params to 32 characters of [A-Za-z0-9._-]", async () => {
    await primeCache(RELEASE);
    await latest(`client=${"a".repeat(40)}&version=${encodeURIComponent("1.2 3/x")}&os=%3Cscript%3E&arch=`);
    expect(points[0].blobs?.slice(0, 4)).toEqual(["a".repeat(32), "1.23x", "script", "unknown"]);
  });

  it("records the UTC day as the fifth blob and one as the double", async () => {
    await primeCache(RELEASE);
    await latest();
    expect(points[0].blobs?.[4]).toBe(today());
    expect(points[0].doubles).toEqual([1]);
  });

  it("records the app's language and the system locale as blobs 6 and 7", async () => {
    await primeCache(RELEASE);
    await latest("client=gui&version=23.0.0&os=linux&arch=amd64&lang=system&syslang=zh-Hant-TW");
    expect(points[0].blobs?.slice(5)).toEqual(["system", "zh-Hant-TW"]);
  });

  it("records '' for a missing language, so it isn't mistaken for 'unknown'", async () => {
    await primeCache(RELEASE);
    await latest("client=cli&version=23.0.0&os=linux&arch=amd64");
    expect(points[0].blobs?.slice(5)).toEqual(["", ""]);
  });

  it("clamps and sanitises the language params like the others", async () => {
    await primeCache(RELEASE);
    // "e<n>" is 4 characters and keeps "en" once the brackets are dropped, so 20 of them clamp to 16 pairs.
    await latest(`client=gui&lang=${encodeURIComponent("e<n>".repeat(20))}&syslang=${encodeURIComponent("pt BR/x")}`);
    expect(points[0].blobs?.slice(5)).toEqual(["en".repeat(16), "ptBRx"]);
  });
});

describe("the check's fields as headers", () => {
  beforeEach(() => primeCache(RELEASE));

  const withHeaders = (headers: Record<string, string>, query = "") =>
    worker.fetch(new Request(`${BASE}/v1/latest${query}`, { headers: { "CF-Connecting-IP": IP, ...headers } }), testEnv);

  it("records the X-MD-* headers", async () => {
    await withHeaders({
      "X-MD-Client": "gui",
      "X-MD-Version": "23.0.1",
      "X-MD-OS": "linux",
      "X-MD-Arch": "amd64",
      "X-MD-Lang": "system",
      "X-MD-Syslang": "fr-FR",
    });
    expect(points[0].blobs?.slice(0, 4)).toEqual(["gui", "23.0.1", "linux", "amd64"]);
    expect(points[0].blobs?.slice(5)).toEqual(["system", "fr-FR"]);
  });

  it("still records the query params of older clients", async () => {
    await latest("client=cli&version=23.0.0&os=linux&arch=amd64&syslang=de-DE");
    expect(points[0].blobs?.slice(0, 4)).toEqual(["cli", "23.0.0", "linux", "amd64"]);
    expect(points[0].blobs?.slice(5)).toEqual(["", "de-DE"]);
  });

  it("prefers a header over the query param of the same name", async () => {
    await withHeaders({ "X-MD-Client": "cli", "X-MD-Version": "23.0.1", "X-MD-Lang": "ja" }, "?client=gui&version=23.0.0&lang=en&os=linux&arch=amd64");
    expect(points[0].blobs?.slice(0, 2)).toEqual(["cli", "23.0.1"]);
    expect(points[0].blobs?.[5]).toBe("ja");
    expect(points[0].blobs?.slice(2, 4)).toEqual(["linux", "amd64"]);
  });

  it("sanitises and clamps the headers like the params", async () => {
    await withHeaders({ "X-MD-Client": "a".repeat(40), "X-MD-Syslang": "pt BR/x" });
    expect(points[0].blobs?.[0]).toBe("a".repeat(32));
    expect(points[0].blobs?.[6]).toBe("ptBRx");
  });

  it("records 'unknown' or '' for absent headers and params", async () => {
    await withHeaders({});
    expect(points[0].blobs?.slice(0, 4)).toEqual(["unknown", "unknown", "unknown", "unknown"]);
    expect(points[0].blobs?.slice(5)).toEqual(["", ""]);
  });
});

describe("recording failures", () => {
  beforeEach(() => primeCache(RELEASE));

  it("still answers when the data point can't be written", async () => {
    const broken = { ...testEnv, UPDATE_CHECKS: { writeDataPoint: () => { throw new Error("binding down"); } } } as Cloudflare.Env;
    const res = await worker.fetch(new Request(`${BASE}/v1/latest`), broken);
    expect(res.status).toBe(200);
    expect(await res.text()).toBe(RELEASE);
  });

  it("still answers when the salt can't be read", async () => {
    const broken = {
      ...testEnv,
      UPDATE_STATE: { getByName: () => ({ identify: async () => { throw new Error("do down"); }, latest: async () => RELEASE }) },
    } as unknown as Cloudflare.Env;
    const res = await worker.fetch(new Request(`${BASE}/v1/latest`), broken);
    expect(res.status).toBe(200);
    expect(await res.text()).toBe(RELEASE);
  });
});

describe("monthly salt", () => {
  beforeEach(() => primeCache(RELEASE));
  afterEach(() => vi.useRealTimers());

  // Moves the Worker's clock; only Date is faked, so the Durable Object's timers keep running.
  const at = (iso: string) => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date(iso));
  };
  const storedSalt = () => runInDurableObject(stub(), (_, state) => state.storage.get<{ month: string; value: string }>("salt"));

  it("gives the same IP the same hash in one month, and different IPs different hashes", async () => {
    await latest();
    await latest();
    await latest("client=cli", "198.51.100.1");
    expect(points[0].indexes).toEqual(points[1].indexes);
    expect(points[0].indexes?.[0]).not.toEqual(points[2].indexes?.[0]);
    expect(points[0].indexes?.[0]).toMatch(/^[0-9a-f]{64}$/);
  });

  it("keeps the same salt across two days in one month, so a user links within the month", async () => {
    at("2026-03-05T12:00:00Z");
    await latest();
    const salt = await storedSalt();

    at("2026-03-20T08:00:00Z");
    await latest();
    expect(points[1].blobs?.[4]).toBe("2026-03-20");
    expect(points[1].indexes).toEqual(points[0].indexes);
    expect(await storedSalt()).toEqual(salt);
  });

  it("rotates the salt on a new month and deletes the old one", async () => {
    at("2026-03-31T23:00:00Z");
    await latest();
    const oldHash = points[0].indexes?.[0];
    const oldSalt = (await storedSalt())?.value;

    at("2026-04-01T00:00:05Z");
    await latest();
    expect(points[1].blobs?.[4]).toBe("2026-04-01");
    expect(points[1].indexes?.[0]).not.toEqual(oldHash);

    const salt = await storedSalt();
    expect(salt?.month).toBe("2026-04");
    expect(salt?.value).not.toBe(oldSalt);
    const stored = await runInDurableObject(stub(), (_, state) => state.storage.list());
    expect(JSON.stringify([...stored.entries()])).not.toContain(oldSalt);
  });

  it("sets the alarm for the next UTC month start", async () => {
    // A far-future December: workerd drops an alarm set in the past, and it pins the year rollover.
    at("2099-12-15T10:00:00Z");
    await latest();
    expect(await runInDurableObject(stub(), (_, state) => state.storage.getAlarm())).toBe(Date.UTC(2100, 0, 1));
  });

  it("drops the salt at the next month start, even without traffic", async () => {
    await latest();
    const now = new Date();
    const nextMonth = Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 1);
    expect(await runInDurableObject(stub(), (_, state) => state.storage.getAlarm())).toBe(nextMonth);

    // The alarm runs after the month starts, so the stored salt is last month's by then.
    await runInDurableObject(stub(), (_, state) => state.storage.put("salt", { month: "1999-01", value: "old" }));
    expect(await runDurableObjectAlarm(stub())).toBe(true);
    expect(await storedSalt()).toBeUndefined();
  });

  it("keeps this month's salt when the alarm lands after a request already started the month", async () => {
    await latest();
    const salt = await storedSalt();

    expect(await runDurableObjectAlarm(stub())).toBe(true);
    expect(await storedSalt()).toEqual(salt);
  });

  it("replaces an old per-day salt on the first request, without failing", async () => {
    await runInDurableObject(stub(), (_, state) => state.storage.put("salt", { day: today(), value: "old-daily" }));
    const res = await latest();
    expect(res.status).toBe(200);
    expect(points[0].indexes?.[0]).toMatch(/^[0-9a-f]{64}$/);

    const salt = await storedSalt();
    expect(salt?.month).toBe(today().slice(0, 7));
    expect(salt?.value).not.toBe("old-daily");
    expect(salt).not.toHaveProperty("day");
  });

  it("deletes an old per-day salt at the alarm", async () => {
    await latest();
    await runInDurableObject(stub(), (_, state) => state.storage.put("salt", { day: "1999-01-01", value: "old" }));
    expect(await runDurableObjectAlarm(stub())).toBe(true);
    expect(await storedSalt()).toBeUndefined();
  });

  it("never stores or records the raw IP", async () => {
    await latest();
    const stored = await runInDurableObject(stub(), (_, state) => state.storage.list());
    expect(JSON.stringify(points)).not.toContain(IP);
    expect(JSON.stringify([...stored.entries()])).not.toContain(IP);
  });
});

describe("other requests", () => {
  beforeEach(() => primeCache(RELEASE));

  it("answers HEAD without a body and without recording a check", async () => {
    const res = await request("/v1/latest", { method: "HEAD" });
    expect(res.status).toBe(200);
    expect(await res.text()).toBe("");
    expect(points).toHaveLength(0);
  });

  it("answers OPTIONS with the allowed methods", async () => {
    const res = await request("/v1/latest", { method: "OPTIONS" });
    expect(res.status).toBe(204);
    expect(res.headers.get("Allow")).toBe("GET, HEAD");
  });

  it("rejects other methods on the endpoint", async () => {
    expect((await request("/v1/latest", { method: "POST" })).status).toBe(405);
  });

  it("404s everything else", async () => {
    expect((await request("/")).status).toBe(404);
    expect((await request("/v2/latest")).status).toBe(404);
    expect(points).toHaveLength(0);
  });
});

describe("macOS stepping stone", () => {
  const LATEST = '{"tag_name":"v28.2.0","name":"latest"}';
  const STEP = '{"tag_name":"v28.1.0","name":"step"}';
  const primeTag = (tag: string, body: string) =>
    runInDurableObject(stub(), (_, state) => state.storage.put(`release:${tag}`, { body, fetchedAt: Date.now() }));
  const stepKey = "release:v28.1.0";
  const notFound = async () => new Response("Not Found", { status: 404 });

  // Answers with the body the Worker serves, for a check sent as query params or as headers.
  const check = async (query: string, headers: Record<string, string> = {}) => {
    const res = await worker.fetch(
      new Request(`${BASE}/v1/latest${query}`, { headers: { "CF-Connecting-IP": IP, ...headers } }),
      testEnv,
    );
    return res.text();
  };
  const darwinGui = (version: string) => ({ "X-MD-Client": "gui", "X-MD-Version": version, "X-MD-OS": "darwin", "X-MD-Arch": "arm64" });

  beforeEach(async () => {
    await primeCache(LATEST);
    await primeTag("v28.1.0", STEP);
  });

  it("serves the step to an older macOS app", async () => {
    expect(await check("", darwinGui("28.0.0"))).toBe(STEP);
    expect(await check("", darwinGui("27.9.12"))).toBe(STEP);
  });

  it("serves the step to older clients that send query params", async () => {
    expect(await check("?client=gui&version=28.0.0&os=darwin&arch=arm64")).toBe(STEP);
  });

  it("serves the latest to a macOS app at or after the step", async () => {
    expect(await check("", darwinGui("28.1.0"))).toBe(LATEST);
    expect(await check("", darwinGui("29.0.0"))).toBe(LATEST);
  });

  it("serves the latest to the CLI, other OSes and other clients", async () => {
    expect(await check("", { ...darwinGui("28.0.0"), "X-MD-Client": "cli" })).toBe(LATEST);
    expect(await check("", { ...darwinGui("28.0.0"), "X-MD-OS": "windows" })).toBe(LATEST);
    expect(await check("", { ...darwinGui("28.0.0"), "X-MD-OS": "linux" })).toBe(LATEST);
    expect(await check("", { ...darwinGui("28.0.0"), "X-MD-Client": "web" })).toBe(LATEST);
  });

  it("serves the latest to phones, and counts them by their OS", async () => {
    for (const os of ["ios", "android"]) {
      points.length = 0;
      expect(await check("", { ...darwinGui("28.0.0"), "X-MD-OS": os })).toBe(LATEST);
      expect(points[0].blobs?.slice(0, 4)).toEqual(["gui", "28.0.0", os, "arm64"]);
    }
  });

  it("serves the latest when the version doesn't parse", async () => {
    expect(await check("", darwinGui("dev"))).toBe(LATEST);
    expect(await check("", darwinGui("28.0.0-5-gabc"))).toBe(LATEST);
    expect(await check("", { "X-MD-Client": "gui", "X-MD-OS": "darwin" })).toBe(LATEST);
  });

  it("serves the latest without fetching the step when the latest is no newer than it", async () => {
    await primeCache(STEP);
    await runInDurableObject(stub(), (_, state) => state.storage.delete(stepKey));
    expect(await check("", darwinGui("28.0.0"))).toBe(STEP);
    expect(await runInDurableObject(stub(), (_, state) => state.storage.get(stepKey))).toBeUndefined();
  });

  it("serves the latest when the step isn't published yet, and remembers the 404", async () => {
    await runInDurableObject(stub(), (_, state) => state.storage.delete(stepKey));
    expect(await runInDurableObject(stub(), (instance) => instance.tagged("v28.1.0", notFound))).toBeNull();
    expect(await check("", darwinGui("28.0.0"))).toBe(LATEST);

    // Within the TTL the 404 isn't asked again, so the step's absence can't add GitHub calls.
    const ok = await runInDurableObject(stub(), (instance) => instance.tagged("v28.1.0", async () => new Response(STEP)));
    expect(ok).toBeNull();
  });

  it("serves the latest when the step can't be fetched and nothing is cached", async () => {
    await runInDurableObject(stub(), (_, state) => state.storage.delete(stepKey));
    // A stub for the Durable Object, so the fallback doesn't reach GitHub.
    const down = {
      ...testEnv,
      UPDATE_STATE: { getByName: () => ({ identify: async () => ({ day: today(), hash: "x" }), latest: async () => LATEST, tagged: async () => null }) },
    } as unknown as Cloudflare.Env;
    const res = await worker.fetch(new Request(`${BASE}/v1/latest`, { headers: darwinGui("28.0.0") }), down);
    expect(await res.text()).toBe(LATEST);
  });

  it("stores nothing for a failed step fetch with no cached copy", async () => {
    await runInDurableObject(stub(), (_, state) => state.storage.delete(stepKey));
    expect(await runInDurableObject(stub(), (instance) => instance.tagged("v28.1.0", fail))).toBeNull();
    expect(await runInDurableObject(stub(), (_, state) => state.storage.get(stepKey))).toBeUndefined();
  });
});
