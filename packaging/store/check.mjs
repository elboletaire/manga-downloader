// Checks the store listings against the stores' length limits and the store
// policy: a listing may not name a third-party site or brand.
import { existsSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const readme = readFileSync(path.join(here, '..', '..', 'README.md'), 'utf8')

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

// The site names come from the README's supported-sites table, so the list
// follows it; the brand is listed by hand, as no table row names it.
const BANNED = [
  'mangadex',
  ...new Set([...readme.matchAll(/^\| \[([^\]]+)\]\(/gm)].map((m) => m[1].toLowerCase())),
]

const problems = []
const fail = (file, message) => problems.push(`${path.relative(here, file)}: ${message}`)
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
      for (const term of BANNED) {
        if (lower.includes(term)) fail(file, `names "${term}", a third-party site`)
      }
    }
  }
}

if (problems.length > 0) {
  console.error(problems.join('\n'))
  console.error(`store listings: ${problems.length} problem(s)`)
  process.exitCode = 1
} else {
  console.log(`store listings: ${checked} files ok, ${BANNED.length} banned names`)
}
