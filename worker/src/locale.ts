import { LANG_COOKIE, LANGS, type Lang } from "../../website/src/lang";

// Primary subtags of an Accept-Language header, best first. `*` and q=0 are dropped;
// only the primary subtag is kept, since a regional variant (fr-CA) isn't a published language.
export function parseAcceptLanguage(header: string | null): string[] {
  if (!header) return [];
  const entries: { language: string; quality: number }[] = [];
  for (const part of header.split(",")) {
    const [range, ...params] = part.split(";");
    const language = range.trim().toLowerCase().split(/[-_]/)[0];
    if (!language || language === "*") continue;
    let quality = 1;
    for (const param of params) {
      const [key, value] = param.split("=");
      if (key.trim().toLowerCase() === "q" && value !== undefined) quality = Number(value);
    }
    if (quality > 0) entries.push({ language, quality });
  }
  return entries.sort((a, b) => b.quality - a.quality).map((entry) => entry.language);
}

export function readCookie(header: string | null, name: string): string | null {
  if (!header) return null;
  for (const part of header.split(";")) {
    const cookie = part.trim();
    if (cookie.startsWith(`${name}=`)) return cookie.slice(name.length + 1);
  }
  return null;
}

const isLang = (value: string): value is Lang => (LANGS as readonly string[]).includes(value);

// The language the visitor picked, or null when the cookie is absent or names no published language.
export function savedLang(cookieHeader: string | null): Lang | null {
  const value = readCookie(cookieHeader, LANG_COOKIE);
  return value !== null && isLang(value) ? value : null;
}

// The saved language wins; otherwise the first Accept-Language entry we publish, else English.
export function resolveLang(cookieHeader: string | null, acceptLanguage: string | null): Lang {
  return savedLang(cookieHeader) ?? parseAcceptLanguage(acceptLanguage).find(isLang) ?? "en";
}
