import { LANG_COOKIE } from "../../website/src/lang";
import { resolveLang, savedLang } from "./locale";

// Only the bare root is redirected; everything else is GitHub Pages' to serve.
export default {
  async fetch(request: Request): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname !== "/" || (request.method !== "GET" && request.method !== "HEAD")) return fetch(request);

    const cookie = request.headers.get("Cookie");
    const lang = resolveLang(cookie, request.headers.get("Accept-Language"));
    // English is served at the root itself, so there is no `/en/` to redirect to.
    if (lang === "en") return fetch(request);

    const headers = new Headers({
      Location: `/${lang}/${url.search}`,
      "Cache-Control": "private, no-store",
      Vary: "Accept-Language, Cookie",
    });
    // Safari caps cookies that scripts set, so a chosen preference is re-sent on each visit.
    if (savedLang(cookie)) {
      headers.append("Set-Cookie", `${LANG_COOKIE}=${lang}; Path=/; Max-Age=31536000; SameSite=Lax; Secure`);
    }
    return new Response(null, { status: 302, headers });
  },
};
