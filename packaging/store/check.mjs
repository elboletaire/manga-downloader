// Checks the store listings against the stores' length limits and the store
// policy: a listing may not name a third-party site or brand.
import { existsSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const readmePath = path.join(here, '..', '..', 'README.md')
const readme = readFileSync(readmePath, 'utf8')

// Play's codes (fastlane supply folders) and App Store Connect's localizations.
const LOCALES = {
  android: ['en-US', 'es-ES', 'ca', 'ja-JP'],
  ios: ['en-US', 'es-ES', 'ca', 'ja'],
}

// max counts characters, or bytes when bytes is set (App Store keywords).
const FIELDS = {
  android: {
    'title.txt': { max: 30 },
    'short_description.txt': { max: 80 },
    'full_description.txt': { max: 4000 },
  },
  ios: {
    'name.txt': { max: 30 },
    'subtitle.txt': { max: 30 },
    'keywords.txt': { max: 100, bytes: true },
    'description.txt': { max: 4000 },
    'promotional_text.txt': { max: 170 },
    'privacy_url.txt': { url: true },
    'support_url.txt': { url: true },
  },
}

const problems = []
const fail = (file, message) => problems.push(`${path.relative(here, file)}: ${message}`)

// The site table is read from the README, so the banned names follow it. Its
// row count must match the table's own "Show all N" line, or a partial read
// would quietly shrink the list.
const rows = [...readme.matchAll(/^\| \[([^\]]+)\]\([^)]*\)(?: \\\*)? \|/gm)].map((m) => ({
  host: m[1].toLowerCase(),
}))
const declared = Number(/Show all (\d+) supported sites/.exec(readme)?.[1])
if (rows.length === 0 || rows.length !== declared) {
  const says = Number.isNaN(declared) ? 'no count' : declared
  fail(readmePath, `the site table has ${rows.length} rows, its "Show all" line says ${says}`)
}

// Hosts, and the brand names the store copy must not name. Hostnames match as
// substrings; the rest match as whole words, so a short label isn't found inside
// a longer word.
const BANNED_TERMS = ['mangadex', 'cloudflare', ...rows.map((r) => r.host)]

// The second-level label of each host (ngomik for 02.ngomik.cc) is a brand
// word; these few are real words in the copy, so they're left out.
const ALLOWED_LABELS = new Set(['maid', 'desu', 'atsu', 'guya', 'onma', '3asq', 'grabber', 'samurai'])
// A part of three characters or fewer before the TLD (co, com, my, us) is a
// second-level suffix, not the label, so maid.my.id gives maid and not my.
const labels = rows.map((r) => {
  const parts = r.host.split('.')
  return parts.length >= 3 && parts.at(-2).length <= 3 ? parts.at(-3) : parts.at(-2)
})

// Platform and publisher names the table's Notes column mentions. Series titles
// there are plain words, so the notes are not scanned for names.
const BRANDS = [
  'naver', 'webtoon', 'comici', 'gigaviewer', 'kadokawa', 'shueisha', 'asura', 'atsumaru', 'manga plus',
]

const wordTerms = [...new Set([...labels, ...BRANDS])].filter((term) => !ALLOWED_LABELS.has(term))
const escape = (term) => term.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
const wordPatterns = wordTerms.map((term) => ({
  term,
  pattern: new RegExp(`(?<![\\p{L}\\p{N}])${escape(term)}(?![\\p{L}\\p{N}])`, 'iu'),
}))
const banned = [...new Set(BANNED_TERMS)]
const BANNED_COUNT = banned.length + wordTerms.length

let checked = 0

for (const [platform, locales] of Object.entries(LOCALES)) {
  for (const locale of locales) {
    const dir = path.join(here, platform, locale)
    if (!existsSync(dir)) {
      fail(dir, 'locale folder missing')
      continue
    }
    for (const [name, rule] of Object.entries(FIELDS[platform])) {
      const file = path.join(dir, name)
      checked++
      if (!existsSync(file)) {
        fail(file, 'missing')
        continue
      }
      // The files end with a newline; the store reads the text without it.
      const text = readFileSync(file, 'utf8').replace(/\n$/, '')
      if (text === '') fail(file, 'empty')
      if (text !== text.trim()) fail(file, 'leading or trailing whitespace')

      if (rule.url) {
        try {
          if (new URL(text).protocol !== 'https:') throw new Error('not https')
        } catch {
          fail(file, 'not an https URL')
        }
      } else if (rule.bytes) {
        const size = Buffer.byteLength(text)
        if (size > rule.max) fail(file, `${size} bytes, the limit is ${rule.max}`)
      } else {
        const size = [...text].length
        if (size > rule.max) fail(file, `${size} characters, the limit is ${rule.max}`)
      }

      if (name === 'keywords.txt' && /,\s/.test(text)) fail(file, 'spaces after commas')

      const lower = text.toLowerCase()
      for (const term of banned) {
        if (lower.includes(term)) fail(file, `names "${term}", a third-party site or brand`)
      }
      for (const { term, pattern } of wordPatterns) {
        if (pattern.test(text)) fail(file, `names "${term}", a third-party site or brand`)
      }
    }
  }
}

if (problems.length > 0) {
  console.error(problems.join('\n'))
  console.error(`store listings: ${problems.length} problem(s)`)
  process.exitCode = 1
} else {
  console.log(`store listings: ${checked} files ok, ${BANNED_COUNT} banned names`)
}
