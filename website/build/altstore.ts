// The AltStore source the site publishes as altstore.json: AltStore and SideStore
// read it to install and update the iOS app from the GitHub releases' IPAs.
// Pure, so the generator's output is tested without a build.

import type { Release } from './stats.ts'
import { REPO } from '../src/release.ts'

const APP_IDENTIFIER = 'com.github.elboletaire.mangadownloader'
const SOURCE_IDENTIFIER = 'com.github.elboletaire.mangadownloader.source'
const TINT = '#7C5CE0'
/** Newest versions kept in the source; the release pages keep the rest. */
const MAX_VERSIONS = 10
/** Longer release notes are cut here; the release page has the rest. */
const MAX_NOTES = 1500

export interface AltStoreOptions {
  /** Where the site is served, with its trailing slash. */
  siteURL: string
  /** Absolute URL of the app icon. */
  iconURL: string
  /** The Info.plist usage descriptions, see usageDescriptions(). */
  privacy: Record<string, string>
  /** The Info.plist MinimumOSVersion, offered to every version. */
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

/**
 * The AltStore source for the releases that ship an IPA, newest first. Null when
 * none does, so no source is published before the first iOS release.
 */
export function altstoreSource(releases: Release[], options: AltStoreOptions): AltStoreSource | null {
  const versions = releases
    .map((release) => ({
      release,
      ipa: release.assets.find((asset) => asset.name === `manga-downloader-ios-${release.tag_name}.ipa`),
    }))
    .filter((entry) => entry.ipa?.browser_download_url)
    .sort((a, b) => (b.release.published_at ?? '').localeCompare(a.release.published_at ?? ''))
    .slice(0, MAX_VERSIONS)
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
  if (versions.length === 0) return null

  const newest = versions[0]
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
    apps: [
      {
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
        versions,
        version: newest.version,
        versionDate: newest.date,
        downloadURL: newest.downloadURL,
        size: newest.size,
        appPermissions: { entitlements: [], privacy: options.privacy },
      },
    ],
  }
}

/** The release's notes, cut to MAX_NOTES, then the release page's link. */
function releaseNotes(release: Release): string {
  const body = (release.body ?? '').trim()
  const notes = body.length > MAX_NOTES ? `${body.slice(0, MAX_NOTES).trimEnd()}…` : body
  return [notes, release.html_url].filter(Boolean).join('\n\n')
}
