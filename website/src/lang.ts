// Languages the site is published in, and the cookie that remembers the one a
// visitor picked. Imported by the site and by the language Worker
// (worker/src/lang.ts), so it stays free of imports.

export const LANGS = ['en', 'es', 'ca', 'ja'] as const
export type Lang = (typeof LANGS)[number]
export const LANG_COOKIE = 'md_lang'

export const LANG_INFO: Record<Lang, { name: string; ogLocale: string; path: string; ogImage: string }> = {
  en: { name: 'English', ogLocale: 'en_US', path: 'en/', ogImage: 'opengraph.png' },
  es: { name: 'Español', ogLocale: 'es_ES', path: 'es/', ogImage: 'opengraph-es.png' },
  ca: { name: 'Català', ogLocale: 'ca_ES', path: 'ca/', ogImage: 'opengraph-ca.png' },
  ja: { name: '日本語', ogLocale: 'ja_JP', path: 'ja/', ogImage: 'opengraph-ja.png' },
}

/** The cookie that stores `lang` for a year, sent on every path of the site. */
export function langCookie(lang: Lang): string {
  return `${LANG_COOKIE}=${lang}; Path=/; Max-Age=31536000; SameSite=Lax; Secure`
}

/** The link's href with `hash` as its fragment (any existing one replaced, dropped when `hash` is empty). */
export function withHash(href: string, hash: string): string {
  return href.split('#')[0] + (hash.length < 2 ? '' : hash)
}
