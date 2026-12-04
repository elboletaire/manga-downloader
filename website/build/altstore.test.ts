import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { altstoreSource, minimumOSVersion, usageDescriptions, type AltStoreOptions } from './altstore'
import type { Release } from './stats'

const plist = (name: string) => readFileSync(new URL(`../../gui/build/ios/${name}`, import.meta.url), 'utf8')

const OPTIONS: AltStoreOptions = {
  siteURL: 'https://mangadownloader.cat/',
  iconURL: 'https://mangadownloader.cat/altstore-icon.png',
  privacy: { NSCameraUsageDescription: 'Never asked.' },
  minOSVersion: '16.0',
}

const ipa = (tag: string, size = 1000) => ({
  name: `manga-downloader-ios-${tag}.ipa`,
  download_count: 0,
  browser_download_url: `https://github.com/elboletaire/manga-downloader/releases/download/${tag}/manga-downloader-ios-${tag}.ipa`,
  size,
})

const releases: Release[] = [
  {
    tag_name: 'v1.0.0',
    html_url: 'https://github.com/elboletaire/manga-downloader/releases/tag/v1.0.0',
    published_at: '2026-01-01T10:00:00Z',
    body: 'First iOS build.',
    assets: [ipa('v1.0.0', 111)],
  },
  {
    tag_name: 'v1.2.0',
    html_url: 'https://github.com/elboletaire/manga-downloader/releases/tag/v1.2.0',
    published_at: '2026-03-01T10:00:00Z',
    body: '  Faster page loads.\n',
    assets: [ipa('v1.2.0', 222)],
  },
  {
    // Listed last although published before v1.2.0, and with no IPA, so it is left out.
    tag_name: 'v1.1.0',
    published_at: '2026-02-01T10:00:00Z',
    body: null,
    assets: [{ name: 'manga-downloader-android-v1.1.0-arm64.apk', download_count: 0, size: 5 }],
  },
]

describe('usageDescriptions', () => {
  it('reads the six usage strings of the app Info.plist', () => {
    const found = usageDescriptions(plist('Info.plist'))
    expect(Object.keys(found).sort()).toEqual([
      'NSCameraUsageDescription',
      'NSFaceIDUsageDescription',
      'NSLocationWhenInUseUsageDescription',
      'NSMicrophoneUsageDescription',
      'NSMotionUsageDescription',
      'NSPhotoLibraryUsageDescription',
    ])
    expect(found.NSCameraUsageDescription).toMatch(/^Manga Downloader never asks for camera access\./)
  })

  it('unescapes XML entities', () => {
    const xml = '<key>NSMotionUsageDescription</key>\n<string>A &amp; B &lt;C&gt; &#169; &#xE9;</string>'
    expect(usageDescriptions(xml)).toEqual({ NSMotionUsageDescription: 'A & B <C> © é' })
  })

  it('ignores keys that are not usage descriptions', () => {
    expect(usageDescriptions('<key>CFBundleName</key><string>x</string>')).toEqual({})
  })
})

describe('minimumOSVersion', () => {
  it('reads MinimumOSVersion of the app Info.plist', () => {
    expect(minimumOSVersion(plist('Info.plist'))).toBe('16.0')
  })
})

describe('altstoreSource', () => {
  it('has no apps when no release ships an IPA, so the file still exists', () => {
    const source = altstoreSource([releases.find((r) => r.tag_name === 'v1.1.0')!], OPTIONS)
    expect(source.apps).toEqual([])
    expect(source.name).toBe('Manga Downloader')
    expect(altstoreSource([], OPTIONS).apps).toEqual([])
  })

  it('lists the IPA releases newest first, with the tag without its v', () => {
    const source = altstoreSource(releases, OPTIONS)!
    const app = source.apps[0]

    expect(app.versions.map((v) => v.version)).toEqual(['1.2.0', '1.0.0'])
    expect(app.versions[0]).toEqual({
      version: '1.2.0',
      buildVersion: '1.2.0',
      date: '2026-03-01',
      localizedDescription: 'Faster page loads.\n\nhttps://github.com/elboletaire/manga-downloader/releases/tag/v1.2.0',
      downloadURL: 'https://github.com/elboletaire/manga-downloader/releases/download/v1.2.0/manga-downloader-ios-v1.2.0.ipa',
      size: 222,
      minOSVersion: '16.0',
    })
  })

  it('describes the app with its permissions and the newest version', () => {
    const app = altstoreSource(releases, OPTIONS)!.apps[0]

    expect(app).toMatchObject({
      name: 'Manga Downloader',
      bundleIdentifier: 'com.github.elboletaire.mangadownloader',
      developerName: 'elboletaire',
      category: 'utilities',
      iconURL: OPTIONS.iconURL,
      version: '1.2.0',
      versionDate: '2026-03-01',
      downloadURL: 'https://github.com/elboletaire/manga-downloader/releases/download/v1.2.0/manga-downloader-ios-v1.2.0.ipa',
      size: 222,
      appPermissions: { entitlements: [], privacy: OPTIONS.privacy },
    })
  })

  it('describes the source itself, with the official-only statement', () => {
    const source = altstoreSource(releases, OPTIONS)!

    expect(source).toMatchObject({
      name: 'Manga Downloader',
      identifier: 'com.github.elboletaire.mangadownloader.source',
      website: OPTIONS.siteURL,
      iconURL: OPTIONS.iconURL,
      news: [],
    })
    expect(source.description).toContain('The app is not on the App Store')
  })

  it('leaves minOSVersion out when none is given', () => {
    const source = altstoreSource(releases, { ...OPTIONS, minOSVersion: undefined })!
    expect(source.apps[0].versions[0]).not.toHaveProperty('minOSVersion')
  })

  it('cuts long release notes', () => {
    const long: Release = { ...releases[0], tag_name: 'v3.0.0', body: 'a'.repeat(3000), assets: [ipa('v3.0.0')] }
    const [version] = altstoreSource([long], OPTIONS)!.apps[0].versions
    expect(version.localizedDescription.length).toBeLessThan(1600)
    expect(version.localizedDescription).toMatch(/…\n\nhttps:\/\/github\.com\/\S+\/v1\.0\.0$/)
  })

  it('keeps the ten newest versions', () => {
    const many: Release[] = Array.from({ length: 12 }, (_, i) => ({
      tag_name: `v1.${i}.0`,
      published_at: `2026-01-${String(i + 1).padStart(2, '0')}T00:00:00Z`,
      assets: [ipa(`v1.${i}.0`)],
    }))
    const versions = altstoreSource(many, OPTIONS)!.apps[0].versions

    expect(versions).toHaveLength(10)
    expect(versions[0].version).toBe('1.11.0')
    expect(versions[9].version).toBe('1.2.0')
  })
})
