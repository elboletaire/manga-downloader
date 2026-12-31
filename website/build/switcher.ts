import { LANG_INFO, LANGS, type Lang } from '../src/lang.ts'

/** The header's language pill and, for narrow screens, the same links as a <details> menu (CSS shows one). */
export function switcher(lang: Lang, base: string): string {
  const link = (l: Lang, label: string) => {
    const current = l === lang ? ' aria-current="page"' : ''
    return `<a href="${base}${LANG_INFO[l].path}" hreflang="${l}" lang="${l}" data-lang="${l}"${current}>${label}</a>`
  }
  const code = (l: Lang) =>
    `<span aria-hidden="true">${l.toUpperCase()}</span><span class="visually-hidden">${LANG_INFO[l].name}</span>`
  const pill = LANGS.map((l) => link(l, code(l))).join('')
  const items = LANGS.map((l) => `<li>${link(l, LANG_INFO[l].name)}</li>`).join('')
  return (
    `<div class="lang-switch">${pill}</div>` +
    `<details class="lang-menu" name="header-menu"><summary>${code(lang)}` +
    '<svg class="lang-menu-chevron" viewBox="0 0 12 12" width="12" height="12" aria-hidden="true"><path d="M3 4.5 6 7.5 9 4.5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>' +
    `</summary><ul>${items}</ul></details>`
  )
}
