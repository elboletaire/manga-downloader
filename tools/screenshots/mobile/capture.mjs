#!/usr/bin/env node
// Takes the phone picture of the README and the website: two phones side by side showing
// the app's mock, in light and dark, with headless Chrome. Usage and options are in
// ../README.md, "Phone picture".
import { spawn } from 'node:child_process'
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { launch } from './cdp.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const root = process.env.REPO ?? path.resolve(here, '../../..')

// The two screens. Sizes are CSS px and must match frame.html's --w/--h; top and bottom are
// the system bars the app pads for (--inset-*, what native code sets on a real phone).
const PHONES = [
  { id: 'ios', query: 'platform=ios&scenario=loaded', width: 393, height: 852, top: 54, bottom: 30 },
  { id: 'android', query: 'platform=android&scenario=done&chapters=12', width: 412, height: 915, top: 40, bottom: 22 },
]
const CANVAS = { width: 1000, height: 1040 } // frame.html's page
const README = { name: '21-mobile', width: 1600, quality: 90 }
const WEBSITE = { name: 'mobile', widths: [1000, 600], quality: 85 }

const args = process.argv.slice(2)
const flag = (name) => args.includes(name)
const option = (name, fallback) => (args.includes(name) ? args[args.indexOf(name) + 1] : fallback)
const shotLang = process.env.SHOT_LANG ?? 'en'
const langs = shotLang === 'all' ? ['en', 'es', 'ca', 'ja'] : [shotLang]
if (langs.some((lang) => !['en', 'es', 'ca', 'ja'].includes(lang))) throw new Error('SHOT_LANG must be en, es, ca, ja or all')
const chrome = process.env.CHROME
if (!chrome || !existsSync(chrome)) throw new Error("set CHROME to Chrome's binary (inside its .app on macOS)")
const out = path.resolve(option('--out', path.join(root, 'tools/screenshots/out/mobile')))

/** Runs the frontend's dev server (the mock is always in it) and resolves to its URL and a stop function. */
async function serve() {
  const port = 5199
  const vite = spawn('pnpm', ['exec', 'vite', '--port', String(port), '--strictPort'], {
    cwd: path.join(root, 'gui/frontend'),
    stdio: ['ignore', 'ignore', 'inherit'],
  })
  const url = `http://localhost:${port}/`
  for (let tries = 0; tries < 50; tries++) {
    if (vite.exitCode !== null) throw new Error(`vite stopped: see its error above (port ${port} taken, another dev server of this folder, or no pnpm install in gui/frontend)`)
    if (await fetch(url).then((res) => res.ok, () => false)) return { url, stop: () => vite.kill() }
    await new Promise((resolve) => setTimeout(resolve, 200))
  }
  vite.kill()
  throw new Error('vite did not answer')
}

const write = (file, data) => {
  mkdirSync(path.dirname(file), { recursive: true })
  writeFileSync(file, data)
  console.log(path.relative(process.cwd(), file))
}

const server = flag('--url') ? { url: option('--url'), stop() {} } : await serve()
let browser
try {
  browser = await launch(chrome)
  for (const lang of langs) {
    for (const theme of ['light', 'dark']) {
      // 1. the source captures: each screen alone, lossless, at 3 device px per CSS px
      const sources = {}
      for (const phone of PHONES) {
        await browser.viewport(phone.width, phone.height, 3, theme)
        const url = new URL(server.url)
        url.search = `?mock&${phone.query}&freeze&shot&nosimple&lang=${lang}`
        await browser.open(url.href)
        await browser.eval(`document.documentElement.style.setProperty('--inset-top', '${phone.top}px');
          document.documentElement.style.setProperty('--inset-bottom', '${phone.bottom}px')`)
        await new Promise((resolve) => setTimeout(resolve, 300))
        sources[phone.id] = path.join(out, lang, `mobile-${phone.id}-${theme}.png`)
        write(sources[phone.id], await browser.shot())
      }

      // 2. the picture: frame.html with both captures, at each width it's published at
      const frame = pathToFileURL(path.join(here, 'frame.html'))
      frame.search = new URLSearchParams({ theme, ios: pathToFileURL(sources.ios).href, android: pathToFileURL(sources.android).href })
      const compose = async (width, format, quality) => {
        await browser.viewport(CANVAS.width, CANVAS.height, width / CANVAS.width, theme)
        await browser.open(frame.href, 100)
        await browser.eval('window.ready.then(() => true)')
        return browser.shot(format, quality)
      }
      write(path.join(out, lang, `mobile-${theme}.png`), await compose(2000, 'png'))
      if (!flag('--install')) continue
      if (lang === 'en') {
        write(path.join(root, 'assets/screenshots', `${README.name}-${theme}.webp`), await compose(README.width, 'webp', README.quality))
      }
      const site = path.join(root, 'website/src/assets/screenshots', lang === 'en' ? '' : lang)
      for (const width of WEBSITE.widths) {
        write(path.join(site, `${WEBSITE.name}-${theme}-${width}.webp`), await compose(width, 'webp', WEBSITE.quality))
      }
    }
  }
} finally {
  // vite is ours to stop whatever Chrome did, at launch or at close
  try {
    await browser?.close()
  } finally {
    server.stop()
  }
}
