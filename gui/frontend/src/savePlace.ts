// Where a phone's run saves, in the words its Files app uses (On My iPhone, the
// Download folder). The desktop has no such place and keeps the real path.

import type { T } from './i18n';
import type { Platform } from './types';

/**
 * The folder a run saves to, as the phone's Files app names it. Null when there
 * is no such place (the desktop, or no folder yet), so the caller shows the path.
 * A folder under outputDir (a series folder) adds its own folders after it.
 */
export function savePlace(
  platform: Platform,
  outputDir: string,
  dir: string,
  t: T,
  ua: string = userAgent(),
): string | null {
  const place = dir === '' ? null : placeOf(platform, t, ua);
  if (place === null) {
    return null;
  }
  const root = outputDir.replace(/\/+$/, '');
  if (root === '' || !dir.startsWith(`${root}/`)) {
    return place;
  }
  const inside = dir
    .slice(root.length + 1)
    .split('/')
    .filter((folder) => folder !== '');

  return [place, ...inside].join(' › ');
}

function placeOf(platform: Platform, t: T, ua: string): string | null {
  switch (platform) {
    case 'desktop':
      return null;
    case 'android':
      return t('download.place.android');
    case 'ios':
      return isIPad(ua) ? t('download.place.ipad') : t('download.place.iphone');
  }
}

function isIPad(ua: string): boolean {
  if (ua.includes('iPad')) {
    return true;
  }
  // iPadOS asks for the desktop site by default, and its user agent says Macintosh
  const nav = globalThis.navigator as Navigator | undefined;

  return ua.includes('Macintosh') && (nav?.maxTouchPoints ?? 0) > 1;
}

function userAgent(): string {
  return (globalThis.navigator as Navigator | undefined)?.userAgent ?? '';
}
