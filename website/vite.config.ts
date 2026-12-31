/// <reference types="vitest/config" />
import { copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import i18next from 'i18next'
import { defineConfig, type Plugin } from 'vite'
import { dropMissingShots, localizeScreenshots } from './build/screenshots.ts'
import { parseSites, renderSites } from './build/sites.ts'
import { switcher } from './build/switcher.ts'
import { themeScript } from './src/theme.ts'
import { LANG_INFO, LANGS, type Lang } from './src/lang.ts'
import { fetchReleases, fetchStats, renderStats, softwareVersion, type Stats } from './build/stats.ts'
import { altstorePalSource, altstoreSource, fetchPalManifests, minimumOSVersion, usageDescriptions, type AltStoreOptions } from './build/altstore.ts'
import { buildManual, manualAlternates, MANUALS, MEDIA, mediaFile } from './build/docs.ts'

// Where the site is served from: the custom domain at its root. Without one,
// GitHub Pages serves a project site under /<repo>/ (BASE_PATH=/manga-downloader/).
const base = process.env.BASE_PATH ?? '/'
const siteURL = process.env.SITE_URL ?? `https://mangadownloader.cat${base}`

const root = fileURLToPath(new URL('.', import.meta.url))
const repoRoot = path.join(root, '..')
const readmePath = path.join(repoRoot, 'README.md')
const templatePath = path.join(root, 'index.html')
const localesDir = path.join(root, 'locales')
// The terminal demos live in the repo's assets/demos (the README uses them); the site copies them, see siteDemos.
const demosSource = fileURLToPath(new URL('../assets/demos', import.meta.url))
const demosDir = path.join(root, 'src/assets/demos')

// Values every translation can interpolate besides the counts.
const GLOBALS = {
  repo: 'https://github.com/elboletaire/manga-downloader',
  author: 'https://github.com/elboletaire',
  filenameTemplate: '{{.Series}} {{.Number}}',
  altstoreSource: siteURL + 'altstore.json',
  // The source URL as a deep link's `url=` value, for the AltStore and SideStore hrefs.
  altstoreSourceEncoded: encodeURIComponent(siteURL + 'altstore.json'),
  altstorePalSource: siteURL + 'altstore-pal.json',
  altstorePalSourceEncoded: encodeURIComponent(siteURL + 'altstore-pal.json'),
  androidCert: '5B:5D:68:DE:BA:DC:A6:75:23:0C:10:5A:25:E4:DD:CC:BF:0C:4F:B4:8C:D7:80:F0:B0:86:46:30:FA:A0:FA:43',
}

type Tree = { [key: string]: string | Tree }

// Fetched once per build (or dev server), shared by every language's page.
let statsPromise: Promise<Stats | null> | undefined

const pageURL = (lang: Lang) => siteURL + LANG_INFO[lang].path
const readLocale = (lang: Lang) => JSON.parse(readFileSync(path.join(localesDir, `${lang}.json`), 'utf8')) as Tree
const escapeAttr = (s: string) =>
  s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!)

/** index.html (the root) and en/index.html are English; en/, es/, ca/ and ja/index.html are stubs rendered from index.html. */
function pageLang(filename: string): Lang {
  const rel = path.relative(root, filename).split(path.sep).join('/')
  if (rel === 'index.html') return 'en'
  const lang = LANGS.find((l) => `${LANG_INFO[l].path}index.html` === rel)
  if (!lang) throw new Error(`site-data: no language for ${rel}`)
  return lang
}

function alternates(): string {
  const links = LANGS.map((l) => `<link rel="alternate" hreflang="${l}" href="${pageURL(l)}" />`)
  links.push(`<link rel="alternate" hreflang="x-default" href="${pageURL('en')}" />`)
  return links.join('\n    ')
}

function ogAlternates(lang: Lang): string {
  return LANGS.filter((l) => l !== lang)
    .map((l) => `<meta property="og:locale:alternate" content="${LANG_INFO[l].ogLocale}" />`)
    .join('\n    ')
}

function sitemap(): string {
  const lastmod = new Date().toISOString().slice(0, 10)
  const alts = [...LANGS.map((l) => [l, pageURL(l)]), ['x-default', pageURL('en')]]
    .map(([l, href]) => `    <xhtml:link rel="alternate" hreflang="${l}" href="${href}" />`)
    .join('\n')
  const urls = LANGS.map((l) => `  <url>\n    <loc>${pageURL(l)}</loc>\n    <lastmod>${lastmod}</lastmod>\n${alts}\n  </url>`).join('\n')
  // Only the privacy pages have alternates; the manuals are English alone.
  const manuals = MANUALS.map((m) => {
    const alts = manualAlternates(m, siteURL).map(([l, href]) => `    <xhtml:link rel="alternate" hreflang="${l}" href="${href}" />\n`).join('')
    return `  <url>\n    <loc>${siteURL}${m.path}</loc>\n    <lastmod>${lastmod}</lastmod>\n${alts}  </url>`
  }).join('\n')
  return (
    '<?xml version="1.0" encoding="UTF-8"?>\n' +
    '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n' +
    `${urls}\n${manuals}\n</urlset>\n`
  )
}

/** Renders the template for one language: translations, counts, sites, SEO tags. */
async function renderPage(html: string, lang: Lang): Promise<string> {
  const sites = parseSites(readFileSync(readmePath, 'utf8'))
  const counts: Record<string, number> = {
    sites: sites.length,
    others: sites.length - 1,
    browsers: sites.filter((s) => s.browser).length,
  }
  const resources = Object.fromEntries(LANGS.map((l) => [l, { translation: readLocale(l) }]))
  const i18n = i18next.createInstance()
  await i18n.init({ lng: lang, fallbackLng: false, resources, interpolation: { escapeValue: false } })
  const translate = i18n.t.bind(i18n) as unknown as (key: string, options?: object) => string

  // `keepDate` leaves "{{date}}" for renderSites to fill in per site.
  const t = (key: string, countName?: string, keepDate = false): string => {
    const options: Record<string, string | number> = { ...GLOBALS, ...counts }
    if (keepDate) options.date = '{{date}}'
    if (countName) {
      if (!(countName in counts)) throw new Error(`site-data: unknown count "${countName}" in ${key}`)
      options.count = counts[countName]
    }
    if (!i18n.exists(key, options)) throw new Error(`site-data: missing translation "${key}" for ${lang}`)
    return String(translate(key, options))
  }

  const badge = { label: t('sites.badge.label'), srPrefix: t('sites.badge.srPrefix'), title: t('sites.badge.title') }
  const verified = { on: t('sites.verified.on', undefined, true), failing: t('sites.verified.failing', undefined, true), unknown: t('sites.verified.unknown') }
  const notes = (readLocale(lang) as { sites: { notes?: Record<string, string> } }).sites.notes ?? {}
  const runtime = JSON.stringify(readLocale(lang).runtime).replace(/</g, '\\u003c')
  statsPromise ??= fetchStats()
  const statsObj = await statsPromise
  const stats = renderStats(statsObj, { downloads: t('stats.downloads'), dockerPulls: t('stats.dockerPulls') })

  // Embed latest release data for the download button, with < escaped to prevent HTML injection
  const releaseData = statsObj?.latest
    ? JSON.stringify(statsObj.latest).replace(/</g, '\\u003c')
    : ''

  // Omitted when no release is known, rather than an empty softwareVersion.
  const version = softwareVersion(statsObj?.latest)
  const softwareLine = version ? `"softwareVersion": ${JSON.stringify(version)},` : ''

  // Function replacers, so a "$" in the inserted text is never a replacement pattern.
  // Translated screenshots where their WebP exists, else the English one; a shot not taken yet is left out.
  const shotExists = (url: string) => existsSync(path.join(root, url))
  return localizeScreenshots(dropMissingShots(html, shotExists), lang, shotExists)
    .replace('<!-- theme:init -->', () => themeScript())
    .replace('<!-- fonts:ja -->', () => (lang === 'ja' ? '<link rel="stylesheet" href="/src/japanese-fonts.css" />' : ''))
    .replace('<!-- i18n:alternates -->', () => alternates())
    .replace('<!-- i18n:og-alternates -->', () => ogAlternates(lang))
    .replace('<!-- i18n:switcher -->', () => switcher(lang, base))
    .replace('<!-- i18n:runtime -->', () => `<script type="application/json" id="i18n-runtime">${runtime}</script>`)
    .replace('<!-- release:data -->', () => (releaseData ? `<script type="application/json" id="latest-release">${releaseData}</script>` : ''))
    .replace('<!-- sites:list -->', () => renderSites(sites, badge, verified, lang, notes))
    .replace(/<!-- (stats:\w+) -->/g, (_m, key: string) => stats[key] ?? '')
    .replace(/\{\{(t|a|j):([\w.]+)(?::(\w+))?\}\}/g, (_m, kind: string, key: string, countName?: string) => {
      const text = t(key, countName)
      if (kind === 'a') return escapeAttr(text)
      if (kind === 'j') return JSON.stringify(text).slice(1, -1)
      return text
    })
    .replaceAll('%PAGE_LANG%', lang)
    .replaceAll('%PAGE_URL%', pageURL(lang))
    .replaceAll('%OG_LOCALE%', LANG_INFO[lang].ogLocale)
    .replaceAll('%OG_IMAGE%', siteURL + LANG_INFO[lang].ogImage)
    .replace('%SOFTWARE_VERSION%', () => softwareLine)
    .replaceAll('%SITE_URL%', siteURL)
    .replaceAll('%ALTSTORE_SOURCE_ENCODED%', GLOBALS.altstoreSourceEncoded)
    .replaceAll('%ALTSTORE_PAL_SOURCE_ENCODED%', GLOBALS.altstorePalSourceEncoded)
    .replaceAll('%PRIVACY%', base + LANG_INFO[lang].path + 'privacy/')
    .replaceAll('%BASE%', base)
}

/** Served by GitHub Pages for any missing path: kept out of search, with the site's styles and theme, no page script. */
function notFoundPage(stylesheet: string): string {
  return `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta http-equiv="content-language" content="en" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <meta name="robots" content="noindex" />
    <title>Page not found · manga downloader</title>
    <meta name="color-scheme" content="light dark" />
    <link rel="icon" href="${base}favicon.svg" type="image/svg+xml" />
    <link rel="stylesheet" href="${base}${stylesheet}" />
    ${themeScript()}
  </head>
  <body>
    <header class="site-header">
      <div class="container header-inner">
        <a class="brand" href="${base}">manga downloader</a>
      </div>
    </header>
    <main class="container not-found">
      <p class="eyebrow">404</p>
      <h1>Page not found</h1>
      <p class="lede">This page doesn't exist or has moved. Pick a language to start again.</p>
      <ul class="not-found-links">
        ${LANGS.map((l) => `<li><a href="${base}${LANG_INFO[l].path}" lang="${l}">${LANG_INFO[l].name}</a></li>`).join('\n        ')}
      </ul>
    </main>
  </body>
</html>
`
}

const MIME: Record<string, string> = { '.webp': 'image/webp', '.gif': 'image/gif', '.png': 'image/png' }

/** Renders every language's page from index.html, plus robots.txt, sitemap.xml, 404.html and the manuals. */
function siteData(): Plugin[] {
  return [
    {
      name: 'site-data',
      configureServer(server) {
        server.watcher.add([readmePath, localesDir])
        server.watcher.on('change', (file) => {
          if (file === readmePath || file.startsWith(localesDir)) server.ws.send({ type: 'full-reload' })
        })
        // The manuals are rendered per request here, and their media served from the repo's assets/.
        const assets = path.join(repoRoot, 'assets')
        server.middlewares.use((req, res, next) => {
          const url = (req.url ?? '').split('?')[0]
          const manual = MANUALS.find((m) => url === `${base}${m.path}`)
          if (manual) {
            const markdown = readFileSync(path.join(repoRoot, manual.source), 'utf8')
            const brand = (name: string) => `${base}src/assets/brand/${name}`
            const page = buildManual(manual, markdown, { base, siteURL, stylesheet: `${base}src/styles.css`, brand: { light: brand('lockup-line.svg'), dark: brand('lockup-line-dark.svg') }, mark: { light: brand('soft-mark-small.svg'), dark: brand('soft-mark-small-dark.svg') } })
            res.setHeader('Content-Type', 'text/html; charset=utf-8')
            res.end(page.html)
            return
          }
          const file = path.resolve(assets, url.slice(`${base}${MEDIA}`.length))
          if (url.startsWith(`${base}${MEDIA}`) && file.startsWith(assets + path.sep) && existsSync(file) && MIME[path.extname(file)]) {
            res.setHeader('Content-Type', MIME[path.extname(file)])
            res.end(readFileSync(file))
            return
          }
          next()
        })
      },
      async generateBundle(_options, bundle) {
        // Crawl files, generated so they follow SITE_URL.
        this.emitFile({ type: 'asset', fileName: 'robots.txt', source: `User-agent: *\nAllow: /\n\nSitemap: ${siteURL}sitemap.xml\n` })
        this.emitFile({ type: 'asset', fileName: 'sitemap.xml', source: sitemap() })
        // The stylesheet's hashed name is only known from the bundle; the main entry's is named main.css.
        const stylesheet = Object.entries(bundle).find(([, chunk]) => (chunk as { names?: string[] }).names?.includes('main.css'))?.[0]
        if (!stylesheet) throw new Error('site-data: no stylesheet for 404.html')
        this.emitFile({ type: 'asset', fileName: '404.html', source: notFoundPage(stylesheet) })
        // The brand lockups in the manuals' header and footer, by their hashed names.
        const brand = (name: string) => {
          const file = Object.entries(bundle).find(([, f]) => 'originalFileNames' in f && f.originalFileNames.includes(`src/assets/brand/${name}`))?.[0]
          if (!file) throw new Error(`site-data: no ${name} for the manuals`)
          return base + file
        }
        // A screenshot or GIF the home page already emits is reused under its hashed name; the rest are copied to docs/media/.
        const hashed = (repoPath: string) =>
          Object.entries(bundle).find(([, f]) => 'originalFileNames' in f && f.originalFileNames.includes(`src/${repoPath}`))?.[0]
        const media = (repoPath: string) => (hashed(repoPath) ? base + hashed(repoPath) : base + mediaFile(repoPath))
        const copied = new Set<string>()
        for (const manual of MANUALS) {
          const markdown = readFileSync(path.join(repoRoot, manual.source), 'utf8')
          const page = buildManual(manual, markdown, { base, siteURL, stylesheet: base + stylesheet, brand: { light: brand('lockup-line.svg'), dark: brand('lockup-line-dark.svg') }, mark: { light: brand('soft-mark-small.svg'), dark: brand('soft-mark-small-dark.svg') }, media })
          this.emitFile({ type: 'asset', fileName: `${manual.path}index.html`, source: page.html })
          page.assets.filter((asset) => !hashed(asset)).forEach((asset) => copied.add(asset))
        }
        for (const asset of copied) this.emitFile({ type: 'asset', fileName: mediaFile(asset), source: readFileSync(path.join(repoRoot, asset)) })
        // The AltStore source lists the releases the stats fetched; REQUIRE_RELEASES=1 (the Pages build) refuses to publish without them.
        const stats = await (statsPromise ??= fetchStats())
        if (process.env.REQUIRE_RELEASES === '1' && !stats) throw new Error('site-data: no releases fetched (REQUIRE_RELEASES=1)')
        const iosDir = path.join(repoRoot, 'gui/build/ios')
        const plist = readFileSync(path.join(iosDir, 'Info.plist'), 'utf8')
        const privacy = { ...usageDescriptions(plist), ...usageDescriptions(readFileSync(path.join(iosDir, 'share/Info.plist'), 'utf8')) }
        const options: AltStoreOptions = { siteURL, iconURL: siteURL + 'altstore-icon.png', privacy, minOSVersion: minimumOSVersion(plist) }
        const source = altstoreSource(stats?.releases ?? [], options)
        this.emitFile({ type: 'asset', fileName: 'altstore.json', source: JSON.stringify(source, null, 2) + '\n' })
        // The PAL source lists the releases whose notarized package is on them, from each one's manifest.json.
        // PAL_SOURCE_REPO (the rehearsal) reads another repository's releases, for this file only.
        const palRepo = process.env.PAL_SOURCE_REPO
        if (palRepo && process.env.REQUIRE_RELEASES === '1') throw new Error('site-data: PAL_SOURCE_REPO is for the rehearsal, not the Pages build (REQUIRE_RELEASES=1)')
        const palReleases = palRepo ? await fetchReleases(palRepo) : (stats?.releases ?? [])
        const manifests = await fetchPalManifests(palReleases, fetch, process.env.REQUIRE_RELEASES === '1')
        const palSource = altstorePalSource(palReleases, manifests, options)
        this.emitFile({ type: 'asset', fileName: 'altstore-pal.json', source: JSON.stringify(palSource, null, 2) + '\n' })
        this.emitFile({ type: 'asset', fileName: 'altstore-icon.png', source: readFileSync(path.join(iosDir, 'appicon.png')) })
      },
      // "pre": runs before Vite parses the page for scripts and assets, in dev and build.
      transformIndexHtml: {
        order: 'pre',
        async handler(html, ctx) {
          const lang = pageLang(ctx.filename)
          // The root page is index.html itself; the stubs (en/ included) render from the same template.
          return renderPage(ctx.filename === templatePath ? html : readFileSync(templatePath, 'utf8'), lang)
        },
      },
    },
    {
      // Needs the bundle, which only the normal-order hook gets (build only).
      name: 'site-data:fonts',
      transformIndexHtml(html, ctx) {
        // Preload the two Latin font files the first screen needs, so text
        // doesn't reflow (and shift the page) when they swap in.
        const fonts = Object.keys(ctx.bundle ?? {}).filter((f) => /(inter|fredoka)-latin-wght-normal-.*\.woff2$/.test(f))
        const preloads = fonts
          .map((f) => `<link rel="preload" href="${base}${f}" as="font" type="font/woff2" crossorigin />`)
          .join('\n    ')
        // The page's own hero WebP (translated when it exists), by its hashed name in the bundle; dev keeps the placeholder.
        const lang = html.match(/<html lang="([^"]+)"/)?.[1] ?? 'en'
        const hero = (source: string) =>
          Object.entries(ctx.bundle ?? {}).find(([, f]) => 'originalFileNames' in f && f.originalFileNames.includes(source))?.[0]
        const screenshot =
          hero(`src/assets/screenshots/${lang}/app-overview-light-1600.webp`) ??
          hero('src/assets/screenshots/app-overview-light-1600.webp')
        return html
          .replace('<!-- font-preloads -->', () => preloads)
          .replace('%SCREENSHOT%', () => (screenshot ? siteURL + screenshot : '%SCREENSHOT%'))
      },
    },
    {
      // Vite injects the stylesheet at the end of <head>, after ~10 KB of data
      // scripts, so slow connections paint unstyled first. Move it up to the
      // viewport meta; post order runs once Vite has injected it.
      name: 'site-data:early-css',
      transformIndexHtml: {
        order: 'post',
        handler(html) {
          const links = html.match(/<link rel="stylesheet"[^>]*>/g)
          if (!links) return html
          const rest = links.reduce((out, link) => out.replace(link, () => ''), html)
          return rest.replace(/(<meta name="viewport"[^>]*\/>)/, (viewport) => `${viewport}\n    ${links.join('\n    ')}`)
        },
      },
    },
    {
      // The Japanese faces are a large CSS file that would block the first paint.
      // Load them async; until then the ja font stack shows system Japanese fonts.
      name: 'site-data:ja-fonts',
      transformIndexHtml: {
        order: 'post',
        handler(html, ctx) {
          if (pageLang(ctx.filename) !== 'ja') return html
          // The Japanese entry's stylesheet is attributed to its page, not to the CSS source.
          const file = Object.entries(ctx.bundle ?? {}).find(([, f]) => 'originalFileNames' in f && f.originalFileNames.includes('ja/index.html'))?.[0]
          if (!file) return html
          const link = html.match(/<link rel="stylesheet"[^>]*>/g)?.find((l) => l.includes(`href="${base}${file}"`))
          if (!link) return html
          const async = link.replace('rel="stylesheet"', 'rel="preload" as="style" onload="this.rel=\'stylesheet\'"')
          return html.replace(link, () => `${async}\n    <noscript>${link}</noscript>`)
        },
      },
    },
  ]
}

/**
 * Copies the terminal demo GIFs from assets/demos into src/assets/demos, so the
 * pages reference them like the screenshots and Vite fingerprints them. The copy is gitignored.
 */
function siteDemos(): Plugin {
  return {
    name: 'site-demos',
    configResolved() {
      // cleared first, so a GIF removed from assets/demos breaks locally as it does in CI
      rmSync(demosDir, { recursive: true, force: true })
      mkdirSync(demosDir, { recursive: true })
      for (const file of readdirSync(demosSource)) {
        if (file.endsWith('.gif')) copyFileSync(path.join(demosSource, file), path.join(demosDir, file))
      }
    },
  }
}

export default defineConfig({
  base,
  plugins: [siteData(), siteDemos()],
  build: {
    // Never inline assets as data: URIs. Firefox doesn't render the SVG data:
    // URI in the dark <picture> source, so the hero mascot disappeared there.
    assetsInlineLimit: 0,
    // One page per language: index.html is the root (the English page, canonical at /en/); en/, es/, ca/ and ja/ are stubs.
    rolldownOptions: {
      input: {
        index: path.join(root, 'index.html'),
        ...Object.fromEntries(LANGS.map((l) => [l, path.join(root, LANG_INFO[l].path, 'index.html')])),
      },
    },
  },
  test: {
    include: ['src/**/*.test.ts', 'build/**/*.test.ts'],
  },
})
