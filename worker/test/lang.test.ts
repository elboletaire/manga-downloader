import { afterEach, beforeEach, describe, expect, it, type MockInstance, vi } from "vitest";
import worker from "../src/lang";

const BASE = "https://mangadownloader.cat";
const SET_COOKIE = "md_lang=ca; Path=/; Max-Age=31536000; SameSite=Lax; Secure";

const get = (path: string, init: RequestInit = {}) => worker.fetch(new Request(`${BASE}${path}`, init));
const withHeaders = (headers: Record<string, string>, path = "/") => get(path, { headers });

let origin: MockInstance<typeof fetch>;

// The method and path of each request the Worker handed to GitHub Pages.
const passedThrough = () =>
  origin.mock.calls.map(([request]) => `${(request as Request).method} ${new URL((request as Request).url).pathname}`);

beforeEach(() => {
  origin = vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response("from origin"));
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("root redirect", () => {
  it("prefers a valid md_lang cookie over Accept-Language", async () => {
    const res = await withHeaders({ Cookie: "md_lang=es", "Accept-Language": "ca" });
    expect(res.status).toBe(302);
    expect(res.headers.get("Location")).toBe("/es/");
  });

  it("ignores an invalid md_lang cookie", async () => {
    const res = await withHeaders({ Cookie: "md_lang=fr", "Accept-Language": "ca" });
    expect(res.headers.get("Location")).toBe("/ca/");
    expect(res.headers.get("Set-Cookie")).toBeNull();
  });

  it("takes the highest-q Accept-Language entry we publish", async () => {
    const res = await withHeaders({ "Accept-Language": "es;q=0.5, ca;q=0.9" });
    expect(res.headers.get("Location")).toBe("/ca/");
  });

  it("matches on the primary subtag", async () => {
    const res = await withHeaders({ "Accept-Language": "ca-ES" });
    expect(res.headers.get("Location")).toBe("/ca/");
  });

  it("drops q=0 and * entries", async () => {
    const res = await withHeaders({ "Accept-Language": "ca;q=0, *;q=0.5, es;q=0.1" });
    expect(res.headers.get("Location")).toBe("/es/");
  });

  it("keeps the query string", async () => {
    const res = await withHeaders({ "Accept-Language": "es" }, "/?ref=x&y=1");
    expect(res.headers.get("Location")).toBe("/es/?ref=x&y=1");
  });

  it("sends the redirect headers", async () => {
    const res = await withHeaders({ "Accept-Language": "es" });
    expect(res.headers.get("Cache-Control")).toBe("private, no-store");
    expect(res.headers.get("Vary")).toBe("Accept-Language, Cookie");
    expect(res.headers.get("Set-Cookie")).toBeNull();
  });

  it("re-sends a valid md_lang cookie as Set-Cookie", async () => {
    const res = await withHeaders({ Cookie: "md_lang=ca", "Accept-Language": "es" });
    expect(res.headers.get("Set-Cookie")).toBe(SET_COOKIE);
  });

  it("answers HEAD with the redirect too", async () => {
    const res = await get("/", { method: "HEAD", headers: { "Accept-Language": "es" } });
    expect(res.status).toBe(302);
    expect(res.headers.get("Location")).toBe("/es/");
    expect(origin).not.toHaveBeenCalled();
  });
});

describe("pass-through to the origin", () => {
  it("serves English at the root, since there is no /en/ page", async () => {
    const res = await withHeaders({ "Accept-Language": "fr-CA" });
    expect(await res.text()).toBe("from origin");
    expect(passedThrough()).toEqual(["GET /"]);
  });

  it("serves English when there is no Accept-Language header", async () => {
    await get("/");
    expect(passedThrough()).toEqual(["GET /"]);
  });

  it("passes POST / through", async () => {
    await get("/", { method: "POST" });
    expect(passedThrough()).toEqual(["POST /"]);
  });

  it("passes GET /es/ through", async () => {
    await get("/es/", { headers: { "Accept-Language": "ca" } });
    expect(passedThrough()).toEqual(["GET /es/"]);
  });

  it("passes assets through", async () => {
    await get("/assets/x.js");
    expect(passedThrough()).toEqual(["GET /assets/x.js"]);
  });
});
