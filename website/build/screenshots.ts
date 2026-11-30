// Build-time helper: the translated pages show their own screenshots when the
// translated WebP exists, and the English one per image when it doesn't.

const DIR = '/src/assets/screenshots/'

/**
 * Points each `/src/assets/screenshots/<name>.webp` in `html` at `<lang>/<name>.webp`
 * when `exists` says that URL is there. The English page is returned as it is.
 */
export function localizeScreenshots(html: string, lang: string, exists: (url: string) => boolean): string {
  if (lang === 'en') return html
  return html.replace(/\/src\/assets\/screenshots\/([\w-]+\.webp)/g, (url, name: string) => {
    const localized = `${DIR}${lang}/${name}`
    return exists(localized) ? localized : url
  })
}

/**
 * Removes each `<figure class="shot" data-optional>` whose image isn't in the repo yet: a
 * screenshot is committed at the retake after its feature lands, and until then the copy
 * beside it stands alone. `exists` is asked for the English `src`, the one every language
 * falls back to; a figure that stays loses the marker attribute.
 */
export function dropMissingShots(html: string, exists: (url: string) => boolean): string {
  return html.replace(/[ \t]*<figure class="shot" data-optional>[\s\S]*?<\/figure>\n?/g, (figure) => {
    const src = figure.match(/<img\s+src="([^"]+)"/)?.[1]
    return src && exists(src) ? figure.replace(' data-optional', '') : ''
  })
}
