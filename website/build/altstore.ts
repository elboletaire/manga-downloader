// The AltStore sources the site publishes: altstore.json (AltStore Classic and SideStore) and
// altstore-pal.json (AltStore PAL, notarized ADPs), both built from the GitHub releases.
// Pure, so the generator's output is tested without a build.

import type { Release } from './stats.ts'
import { REPO } from '../src/release.ts'

const APP_IDENTIFIER = 'com.github.elboletaire.mangadownloader'
const SOURCE_IDENTIFIER = 'com.github.elboletaire.mangadownloader.source'
const PAL_SOURCE_IDENTIFIER = 'com.github.elboletaire.mangadownloader.source.pal'
const TINT = '#7C5CE0'
/** Longer release notes are cut here; the release page has the rest. */
const MAX_NOTES = 1500

export interface AltStoreOptions {
  /** Where the site is served, with its trailing slash. */
  siteURL: string
  /** Absolute URL of the app icon. */
  iconURL: string
  /** The Info.plist usage descriptions, see usageDescriptions(). */
  privacy: Record<string, string>
  /** The Info.plist MinimumOSVersion, offered to the listed version. */
  minOSVersion?: string
}

export interface AltStoreVersion {
  version: string
  buildVersion: string
  date: string
  localizedDescription: string
  downloadURL: string
  size: number
  minOSVersion?: string
}

export interface AltStoreSource {
  name: string
  identifier: string
  subtitle: string
  description: string
  iconURL: string
  website: string
  tintColor: string
  news: []
  apps: {
    name: string
    bundleIdentifier: string
    developerName: string
    subtitle: string
    localizedDescription: string
    iconURL: string
    tintColor: string
    category: string
    versions: AltStoreVersion[]
    // The first app format's fields, for clients that still read them; they describe the newest version.
    version: string
    versionDate: string
    downloadURL: string
    size: number
    appPermissions: {
      // AltStore refuses an IPA whose entitlements differ from this list; ours has none.
      entitlements: string[]
      // Must list every usage description the IPA declares, or AltStore refuses it too.
      privacy: Record<string, string>
    }
  }[]
}

/** One version of the PAL source: the notarized package (ADP) of a release, see altstorePalSource. */
export interface AltStorePalVersion extends AltStoreVersion {
  /** Every file of the ADP by its name, which PAL checks against the manifest. */
  assetURLs: Record<string, string>
}

export type AltStorePalApp = Omit<AltStoreSource['apps'][number], 'versions' | 'version' | 'versionDate' | 'downloadURL' | 'size'> & {
  /** The manifest's appleItemId, which PAL uses to find the app on the marketplace. */
  marketplaceID: string
  versions: AltStorePalVersion[]
}

export type AltStorePalSource = Omit<AltStoreSource, 'apps'> & { apps: AltStorePalApp[] }

/** The fields of an ADP's manifest.json that the PAL source reads. */
export interface AltStorePalManifest {
  appleItemId: string | number
  bundleId: string
  bundleVersion: string
  shortVersionString: string
  minimumSystemVersions?: { ios?: string }
  /** The package's IPAs: each one is the release's `<publicId>.ipa` asset. */
  variants: { publicId: string }[]
  deltas?: { publicId: string }[]
}

/** A release that is published, not a draft or a pre-release: the only ones the sources and fetches read. */
function isPublished(release: Release): boolean {
  return !release.draft && !release.prerelease
}

/** The `NS…UsageDescription` strings of an Info.plist, unescaped. */
export function usageDescriptions(plistXML: string): Record<string, string> {
  const found: Record<string, string> = {}
  const pattern = /<key>(NS\w+UsageDescription)<\/key>\s*<string>([\s\S]*?)<\/string>/g
  for (const [, key, value] of plistXML.matchAll(pattern)) {
    found[key] = unescapeXML(value)
  }
  return found
}

/** The `MinimumOSVersion` of an Info.plist, or undefined. */
export function minimumOSVersion(plistXML: string): string | undefined {
  return plistXML.match(/<key>MinimumOSVersion<\/key>\s*<string>([^<]+)<\/string>/)?.[1]
}

const ENTITIES: Record<string, string> = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'" }

function unescapeXML(s: string): string {
  return s.replace(/&(#x[0-9a-f]+|#\d+|\w+);/gi, (match, entity: string) => {
    if (entity[0] === '#') {
      const hex = entity[1] === 'x' || entity[1] === 'X'
      return String.fromCodePoint(hex ? parseInt(entity.slice(2), 16) : parseInt(entity.slice(1), 10))
    }
    return ENTITIES[entity] ?? match
  })
}

/** The app's identity, the same in the Classic and the PAL source. */
function appFields(options: AltStoreOptions) {
  return {
    name: 'Manga Downloader',
    bundleIdentifier: APP_IDENTIFIER,
    developerName: 'elboletaire',
    subtitle: 'Download manga chapters to CBZ, EPUB or PDF',
    localizedDescription:
      'Download manga chapters and pack them into CBZ, EPUB or PDF files. ' +
      `Source and releases: https://github.com/${REPO}. Website: ${options.siteURL}`,
    iconURL: options.iconURL,
    tintColor: TINT,
    category: 'utilities',
  }
}

/**
 * The AltStore source for the newest release that ships an IPA. With none yet,
 * the source has no apps, so altstore.json still exists and never 404s.
 */
export function altstoreSource(releases: Release[], options: AltStoreOptions): AltStoreSource {
  // Only the newest: the minimum OS and the usage keys come from the plists checked out
  // now, so an older IPA could no longer match them.
  const versions = releases
    .map((release) => ({
      release,
      ipa: release.assets.find((asset) => asset.name === `manga-downloader-ios-${release.tag_name}.ipa`),
    }))
    .filter((entry) => entry.ipa?.browser_download_url)
    .sort((a, b) => (b.release.published_at ?? '').localeCompare(a.release.published_at ?? ''))
    .slice(0, 1)
    .map(({ release, ipa }): AltStoreVersion => {
      const version = release.tag_name.replace(/^v/, '')
      return {
        version,
        buildVersion: version,
        date: (release.published_at ?? '').slice(0, 10),
        localizedDescription: releaseNotes(release),
        downloadURL: ipa!.browser_download_url!,
        size: ipa!.size ?? 0,
        ...(options.minOSVersion ? { minOSVersion: options.minOSVersion } : {}),
      }
    })
  const newest = versions[0]
  const app = newest && {
    ...appFields(options),
    versions,
    version: newest.version,
    versionDate: newest.date,
    downloadURL: newest.downloadURL,
    size: newest.size,
    appPermissions: { entitlements: [], privacy: options.privacy },
  }
  return {
    name: 'Manga Downloader',
    identifier: SOURCE_IDENTIFIER,
    subtitle: 'The official source, from the GitHub releases',
    description:
      'The only official source of Manga Downloader for iOS. Every version is the IPA of a GitHub release. ' +
      'The app is not on the App Store, and any other listing is not ours.',
    iconURL: options.iconURL,
    website: options.siteURL,
    tintColor: TINT,
    news: [],
    apps: app ? [app] : [],
  }
}

/**
 * The AltStore PAL source: every release whose notarized package (ADP) is complete,
 * newest first. PAL refuses a source whose apps lack a marketplaceID, so this file
 * is served apart from altstore.json, which the Classic and SideStore clients read.
 */
export function altstorePalSource(
  releases: Release[],
  manifests: Map<string, AltStorePalManifest>,
  options: AltStoreOptions,
): AltStorePalSource {
  const listed = releases
    .filter(isPublished)
    .flatMap((release) => {
      const manifest = manifests.get(release.tag_name)
      const version = manifest && palVersion(release, manifest, options)
      if (manifest && !version) {
        console.warn(`altstore: ${release.tag_name} is left out of the PAL source: its package is incomplete or doesn't match the tag`)
      }
      return manifest && version ? [{ release, manifest, version }] : []
    })
    .sort((a, b) => (b.release.published_at ?? '').localeCompare(a.release.published_at ?? ''))

  // One app has one marketplace ID, so releases naming different ones can't share a source.
  const itemIDs = new Set(listed.map(({ manifest }) => String(manifest.appleItemId)))
  if (itemIDs.size > 1) {
    throw new Error(`altstore: manifests name different Apple item IDs: ${[...itemIDs].join(', ')}`)
  }

  const apps: AltStorePalApp[] = listed.length
    ? [
        {
          ...appFields(options),
          marketplaceID: [...itemIDs][0],
          versions: listed.map(({ version }) => version),
          appPermissions: { entitlements: [], privacy: options.privacy },
        },
      ]
    : []
  return {
    name: 'Manga Downloader',
    identifier: PAL_SOURCE_IDENTIFIER,
    subtitle: 'The AltStore PAL source, with the builds Apple notarized',
    description:
      'The AltStore PAL source of Manga Downloader for iOS. Every version is the notarized package of a GitHub release. ' +
      'The app is not on the App Store, and any other listing is not ours.',
    iconURL: options.iconURL,
    website: options.siteURL,
    tintColor: TINT,
    news: [],
    apps,
  }
}

/** The publicIds of a manifest's variants or deltas, or undefined when the list or one of its entries is malformed. */
function publicIDs(entries: unknown): string[] | undefined {
  if (!Array.isArray(entries)) {
    return undefined
  }
  const ids: string[] = []
  for (const entry of entries) {
    const id = (entry as { publicId?: unknown } | null)?.publicId
    if (typeof id !== 'string') {
      return undefined
    }
    ids.push(id)
  }
  return ids
}

/**
 * A release's PAL version, or undefined when its package is incomplete or doesn't match its tag.
 * Complete means every variant and delta the manifest lists is on the release as `<publicId>.ipa`.
 */
function palVersion(release: Release, manifest: AltStorePalManifest, options: AltStoreOptions): AltStorePalVersion | undefined {
  const asset = (name: string) => release.assets.find((a) => a.name === name)
  const manifestAsset = asset('manifest.json')
  const signature = asset('signature')
  const variantIDs = publicIDs(manifest.variants)
  // a first version has no older one to patch, so its manifest may name no deltas at all
  const deltaIDs = publicIDs(manifest.deltas ?? [])
  const text = (value: unknown) => typeof value === 'string' && value.length > 0
  if (
    !manifestAsset?.browser_download_url ||
    !signature?.browser_download_url ||
    !variantIDs?.length ||
    !deltaIDs ||
    !text(manifest.bundleVersion) ||
    !text(manifest.shortVersionString)
  ) {
    return undefined
  }
  const files = [...variantIDs, ...deltaIDs].map((id) => asset(`${id}.ipa`))
  if (files.some((file) => !file?.browser_download_url)) {
    return undefined
  }
  if (manifest.bundleId !== APP_IDENTIFIER || release.tag_name !== `v${manifest.shortVersionString}`) {
    return undefined
  }

  const minOSVersion = manifest.minimumSystemVersions?.ios ?? options.minOSVersion
  return {
    version: manifest.shortVersionString,
    buildVersion: manifest.bundleVersion,
    date: (release.published_at ?? '').slice(0, 10),
    localizedDescription: releaseNotes(release),
    downloadURL: manifestAsset.browser_download_url,
    // The variants only: a delta is a patch from an older version, not a download of this one.
    size: Math.max(...variantIDs.map((id) => asset(`${id}.ipa`)?.size ?? 0)),
    ...(minOSVersion ? { minOSVersion } : {}),
    assetURLs: {
      manifest: manifestAsset.browser_download_url,
      signature: signature.browser_download_url,
      ...Object.fromEntries([...variantIDs, ...deltaIDs].map((id, i) => [id, files[i]!.browser_download_url!])),
    },
  }
}

/**
 * The manifest.json of each release that has one, by tag. A failed fetch or parse throws
 * when strict (the Pages build); otherwise it is warned about and the release is left out.
 */
export async function fetchPalManifests(
  releases: Release[],
  fetchFn: typeof fetch = fetch,
  strict = false,
): Promise<Map<string, AltStorePalManifest>> {
  const manifests = new Map<string, AltStorePalManifest>()
  for (const release of releases) {
    const url = release.assets.find((a) => a.name === 'manifest.json')?.browser_download_url
    if (!url || !isPublished(release)) {
      continue
    }
    try {
      const response = await fetchFn(url, { signal: AbortSignal.timeout(10000) })
      if (!response.ok) {
        throw new Error(`HTTP ${response.status}`)
      }
      const manifest: unknown = await response.json()
      if (typeof manifest !== 'object' || manifest === null) {
        throw new Error('not a JSON object')
      }
      manifests.set(release.tag_name, manifest as AltStorePalManifest)
    } catch (error) {
      const message = `manifest.json of ${release.tag_name}: ${error instanceof Error ? error.message : String(error)}`
      if (strict) {
        throw new Error(message)
      }
      console.warn(`${message}, left out of the PAL source`)
    }
  }
  return manifests
}

/**
 * The release's notes without their HTML comments (the PAL state line, the What's New block),
 * cut to MAX_NOTES, then the release page's link.
 */
function releaseNotes(release: Release): string {
  const body = (release.body ?? '').replace(/<!--[\s\S]*?-->\s*/g, '').trim()
  const notes = body.length > MAX_NOTES ? `${body.slice(0, MAX_NOTES).trimEnd()}…` : body
  return [notes, release.html_url].filter(Boolean).join('\n\n')
}
