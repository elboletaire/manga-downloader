import { readFileSync } from 'node:fs'
import { describe, expect, it, vi } from 'vitest'
import { altstorePalSource, altstoreSource, fetchPalManifests, minimumOSVersion, usageDescriptions, type AltStoreOptions, type AltStorePalManifest } from './altstore'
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

  it('lists only the newest IPA release, with the tag without its v', () => {
    const source = altstoreSource(releases, OPTIONS)!
    const app = source.apps[0]

    expect(app.versions.map((v) => v.version)).toEqual(['1.2.0'])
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

  it('leaves the HTML comments of the notes out: the PAL state line and the What\'s New block', () => {
    const commented: Release = {
      ...releases[1],
      body: 'Faster page loads.\n<!-- whats-new -->\n<!-- pal-state: {"hold":"x"} -->',
    }
    const [version] = altstoreSource([commented], OPTIONS)!.apps[0].versions
    expect(version.localizedDescription).toBe('Faster page loads.\n\nhttps://github.com/elboletaire/manga-downloader/releases/tag/v1.2.0')

    const onlyComment: Release = { ...releases[1], body: '<!-- pal-state: {} -->\n' }
    const [bare] = altstoreSource([onlyComment], OPTIONS)!.apps[0].versions
    expect(bare.localizedDescription).toBe('https://github.com/elboletaire/manga-downloader/releases/tag/v1.2.0')
  })

  it('lists one version even when many releases ship an IPA', () => {
    const many: Release[] = Array.from({ length: 12 }, (_, i) => ({
      tag_name: `v1.${i}.0`,
      published_at: `2026-01-${String(i + 1).padStart(2, '0')}T00:00:00Z`,
      assets: [ipa(`v1.${i}.0`)],
    }))
    const versions = altstoreSource(many, OPTIONS)!.apps[0].versions

    expect(versions.map((v) => v.version)).toEqual(['1.11.0'])
  })
})

const ADP_VARIANT = '6F1C2B3A-0000-4000-8000-000000000001'

const palManifest = (tag: string, overrides: Partial<AltStorePalManifest> = {}): AltStorePalManifest => ({
  appleItemId: '1234567890',
  bundleId: 'com.github.elboletaire.mangadownloader',
  bundleVersion: tag.replace(/\D/g, ''),
  shortVersionString: tag.replace(/^v/, ''),
  minimumSystemVersions: { ios: '17.4' },
  variants: [{ publicId: ADP_VARIANT }],
  deltas: [],
  ...overrides,
})

/** A release with a complete notarized package (ADP): manifest.json, signature and the IPA under Apple's name. */
const adp = (tag: string, published: string, extra: Partial<Release> = {}): Release => ({
  tag_name: tag,
  html_url: `https://github.com/elboletaire/manga-downloader/releases/tag/${tag}`,
  published_at: published,
  body: 'Notes.',
  assets: [
    { name: 'manifest.json', download_count: 0, browser_download_url: `https://example.com/${tag}/manifest.json` },
    { name: 'signature', download_count: 0, browser_download_url: `https://example.com/${tag}/signature` },
    { name: `${ADP_VARIANT}.ipa`, download_count: 0, browser_download_url: `https://example.com/${tag}/6F1C.ipa`, size: 500 },
  ],
  ...extra,
})

describe('altstorePalSource', () => {
  const tag = 'v1.3.0'
  const manifests = new Map([[tag, palManifest(tag)]])

  it('has no apps when no release has a complete ADP', () => {
    const source = altstorePalSource([releases[1]], manifests, OPTIONS)
    expect(source.apps).toEqual([])
    expect(source.identifier).toBe('com.github.elboletaire.mangadownloader.source.pal')
  })

  it('lists a complete ADP with its marketplace ID and exact asset URLs', () => {
    const source = altstorePalSource([adp(tag, '2026-04-01T10:00:00Z')], manifests, OPTIONS)
    const app = source.apps[0]

    expect(app.marketplaceID).toBe('1234567890')
    expect(app).not.toHaveProperty('version')
    expect(app).not.toHaveProperty('downloadURL')
    expect(app.versions).toEqual([
      {
        version: '1.3.0',
        buildVersion: '130',
        date: '2026-04-01',
        localizedDescription: 'Notes.\n\nhttps://github.com/elboletaire/manga-downloader/releases/tag/v1.3.0',
        downloadURL: 'https://example.com/v1.3.0/manifest.json',
        size: 500,
        minOSVersion: '17.4',
        assetURLs: {
          manifest: 'https://example.com/v1.3.0/manifest.json',
          signature: 'https://example.com/v1.3.0/signature',
          '6F1C2B3A-0000-4000-8000-000000000001': 'https://example.com/v1.3.0/6F1C.ipa',
        },
      },
    ])
  })

  it('reads a manifest shaped like Apple\'s, with variants and deltas, and sizes the variants only', () => {
    const shaped = {
      appleItemId: 1234567890,
      bundleId: 'com.github.elboletaire.mangadownloader',
      bundleVersion: '130',
      shortVersionString: '1.3.0',
      minimumSystemVersions: { ios: '17.4' },
      variants: [{ publicId: 'V1', assetPath: 'variant/V1.ipa' }],
      deltas: [{ publicId: 'D1', assetPath: 'delta/D1.ipa' }],
    }
    const release = adp(tag, '2026-04-01T10:00:00Z', {
      assets: [
        ...adp(tag, '').assets.filter((a) => a.name !== `${ADP_VARIANT}.ipa`),
        { name: 'V1.ipa', download_count: 0, browser_download_url: 'https://example.com/V1.ipa', size: 500 },
        { name: 'D1.ipa', download_count: 0, browser_download_url: 'https://example.com/D1.ipa', size: 9999 },
      ],
    })

    const [version] = altstorePalSource([release], new Map([[tag, shaped as unknown as AltStorePalManifest]]), OPTIONS).apps[0].versions

    expect(version.size).toBe(500)
    expect(version.assetURLs).toEqual({
      manifest: 'https://example.com/v1.3.0/manifest.json',
      signature: 'https://example.com/v1.3.0/signature',
      V1: 'https://example.com/V1.ipa',
      D1: 'https://example.com/D1.ipa',
    })
  })

  it('leaves out a partly attached package: a missing variant, a missing delta, or no variant at all', () => {
    const shaped = (variants: unknown[], deltas: unknown[]) => palManifest(tag, { variants, deltas } as Partial<AltStorePalManifest>)
    const ipa = (id: string) => ({ name: `${id}.ipa`, download_count: 0, browser_download_url: `https://example.com/${id}.ipa`, size: 1 })
    const base = adp(tag, '2026-04-01T10:00:00Z').assets.filter((a) => a.name !== `${ADP_VARIANT}.ipa`)
    const cases: [string, Release, AltStorePalManifest][] = [
      ['missing variant', adp(tag, '2026-04-01T10:00:00Z', { assets: [...base, ipa('V2')] }), shaped([{ publicId: 'V1' }], [])],
      ['missing delta', adp(tag, '2026-04-01T10:00:00Z', { assets: [...base, ipa('V1')] }), shaped([{ publicId: 'V1' }], [{ publicId: 'D1' }])],
      ['no variants', adp(tag, '2026-04-01T10:00:00Z', { assets: [...base, ipa('D1')] }), shaped([], [{ publicId: 'D1' }])],
    ]
    for (const [, release, manifest] of cases) {
      expect(altstorePalSource([release], new Map([[tag, manifest]]), OPTIONS).apps).toEqual([])
    }
  })

  it('lists a package whose manifest names no deltas', () => {
    const plain = new Map([[tag, palManifest(tag, { deltas: undefined })]])
    expect(altstorePalSource([adp(tag, '2026-04-01T10:00:00Z')], plain, OPTIONS).apps[0].versions).toHaveLength(1)
  })

  it('leaves out a malformed variants or deltas value rather than failing', () => {
    const bad: unknown[][] = [
      [null, [{ publicId: 'V1' }]],
      ['V1', []],
      [[{ publicId: 7 }], []],
      [[{ publicId: 'V1' }], 'D1'],
    ]
    for (const [variants, deltas] of bad) {
      const manifest = palManifest(tag, { variants, deltas } as unknown as Partial<AltStorePalManifest>)
      expect(altstorePalSource([adp(tag, '2026-04-01T10:00:00Z')], new Map([[tag, manifest]]), OPTIONS).apps).toEqual([])
    }
  })

  it('leaves out a manifest whose bundleVersion or shortVersionString is not a non-empty string', () => {
    const bad: Partial<AltStorePalManifest>[] = [
      { bundleVersion: '' },
      { bundleVersion: undefined as unknown as string },
      { bundleVersion: 7 as unknown as string },
      { shortVersionString: '' },
      { shortVersionString: null as unknown as string },
    ]
    for (const overrides of bad) {
      const manifest = palManifest(tag, overrides)
      expect(altstorePalSource([adp(tag, '2026-04-01T10:00:00Z')], new Map([[tag, manifest]]), OPTIONS).apps).toEqual([])
    }
  })

  it('leaves out a pre-release, as the other sources do', () => {
    const pre = adp(tag, '2026-04-01T10:00:00Z', { prerelease: true })
    expect(altstorePalSource([pre], manifests, OPTIONS).apps).toEqual([])
  })

  it('falls back to the option for the minimum OS when the manifest has none', () => {
    const plain = new Map([[tag, palManifest(tag, { minimumSystemVersions: undefined })]])
    const [version] = altstorePalSource([adp(tag, '2026-04-01T10:00:00Z')], plain, OPTIONS).apps[0].versions
    expect(version.minOSVersion).toBe('16.0')
  })

  it('leaves out a release with no signature, a wrong bundle ID, a version off its tag, or a draft', () => {
    const noSignature = adp('v1.4.0', '2026-05-01T10:00:00Z', { assets: adp('v1.4.0', '').assets.filter((a) => a.name !== 'signature') })
    const wrongBundle = adp('v1.5.0', '2026-06-01T10:00:00Z')
    const wrongVersion = adp('v1.6.0', '2026-07-01T10:00:00Z')
    const draft = adp('v1.7.0', '2026-08-01T10:00:00Z', { draft: true })
    const all = new Map([
      ['v1.4.0', palManifest('v1.4.0')],
      ['v1.5.0', palManifest('v1.5.0', { bundleId: 'com.example.other' })],
      ['v1.6.0', palManifest('v1.6.0', { shortVersionString: '1.6.1' })],
      ['v1.7.0', palManifest('v1.7.0')],
      [tag, palManifest(tag)],
    ])

    const source = altstorePalSource([noSignature, wrongBundle, wrongVersion, draft, adp(tag, '2026-04-01T10:00:00Z')], all, OPTIONS)

    expect(source.apps[0].versions.map((v) => v.version)).toEqual(['1.3.0'])
  })

  it('lists releases newest first', () => {
    const older = adp('v1.2.0', '2026-03-01T10:00:00Z')
    const newer = adp(tag, '2026-04-01T10:00:00Z')
    const both = new Map([
      ['v1.2.0', palManifest('v1.2.0')],
      [tag, palManifest(tag)],
    ])

    const source = altstorePalSource([older, newer], both, OPTIONS)

    expect(source.apps[0].versions.map((v) => v.version)).toEqual(['1.3.0', '1.2.0'])
  })

  it('throws when the manifests name different Apple item IDs', () => {
    const both = new Map([
      ['v1.2.0', palManifest('v1.2.0', { appleItemId: '111' })],
      [tag, palManifest(tag, { appleItemId: '222' })],
    ])

    expect(() => altstorePalSource([adp('v1.2.0', '2026-03-01T10:00:00Z'), adp(tag, '2026-04-01T10:00:00Z')], both, OPTIONS)).toThrow(/Apple item IDs/)
  })
})

describe('fetchPalManifests', () => {
  const url = 'https://example.com/v1.3.0/manifest.json'
  const release = adp('v1.3.0', '2026-04-01T10:00:00Z')

  it('reads the manifest of each release that has one', async () => {
    const fetchFn = vi.fn(async (_url: string) => ({ ok: true, json: async () => palManifest('v1.3.0') }))
    const manifests = await fetchPalManifests([release, releases[0]], fetchFn as unknown as typeof fetch, true)

    expect(fetchFn).toHaveBeenCalledTimes(1)
    expect(fetchFn.mock.calls[0]?.[0]).toBe(url)
    expect(manifests.get('v1.3.0')?.bundleId).toBe('com.github.elboletaire.mangadownloader')
  })

  it('throws on a body that is not JSON when strict, and warns when not', async () => {
    const broken = { ok: true, json: async () => { throw new SyntaxError('Unexpected token <') } }
    await expect(fetchPalManifests([release], vi.fn(async () => broken) as unknown as typeof fetch, true)).rejects.toThrow(/v1\.3\.0/)

    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    const manifests = await fetchPalManifests([release], vi.fn(async () => broken) as unknown as typeof fetch, false)
    expect(manifests.size).toBe(0)
    expect(warn).toHaveBeenCalled()
    warn.mockRestore()
  })

  it('does not fetch drafts or pre-releases', async () => {
    const fetchFn = vi.fn(async () => ({ ok: true, json: async () => palManifest('v1.3.0') }))
    await fetchPalManifests(
      [adp('v1.3.0', '2026-04-01T10:00:00Z', { draft: true }), adp('v1.4.0', '2026-05-01T10:00:00Z', { prerelease: true })],
      fetchFn as unknown as typeof fetch,
      true,
    )
    expect(fetchFn).not.toHaveBeenCalled()
  })

  it('throws on a failed fetch when strict', async () => {
    const fetchFn = vi.fn(async () => ({ ok: false, status: 404 }))
    await expect(fetchPalManifests([release], fetchFn as unknown as typeof fetch, true)).rejects.toThrow(/v1\.3\.0/)
  })

  it('skips a failed fetch with a warning when not strict', async () => {
    const fetchFn = vi.fn(async () => ({ ok: false, status: 404 }))
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})

    const manifests = await fetchPalManifests([release], fetchFn as unknown as typeof fetch, false)

    expect(manifests.size).toBe(0)
    expect(warn).toHaveBeenCalled()
    warn.mockRestore()
  })
})
