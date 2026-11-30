// The Library's option helpers: Pack as in the file's volumes setting, a default
// write against its built-in value, the JPEG quality box, and the count of series
// that set an option themselves. Pure, so the form and its tests share one rule.

import type { T } from './i18n';
import type { LibraryKey, LibraryEntry, Options, PackAs } from './types';

/** The Pack-as choices a library offers: "One file" is a single bundle, which a library file can't hold */
export type LibraryPackAs = Exclude<PackAs, 'bundle'>;

/** The volumes value a Pack-as choice writes; null for chapters, the built-in one, which clears the key */
export function volumesValueOf(packAs: LibraryPackAs): string | null {
  switch (packAs) {
    case 'chapters':
      return null;
    case 'parts':
      return 'parts';
    case 'volumes':
      return 'auto';
  }
}

/**
 * The Pack-as a file's volumes value stands for: none (or a "no" spelling) is chapters,
 * parts is merged, and anything else (auto, or ranges) is volumes
 */
export function packAsOfVolumes(value: string): LibraryPackAs {
  const v = value.trim().toLowerCase();
  if (v === '' || ['no', 'none', 'off', 'false'].includes(v)) {
    return 'chapters';
  }

  return v === 'parts' ? 'parts' : 'volumes';
}

/**
 * The volumes value an entry's Pack-as choice writes. Chapters writes "no" rather than clearing
 * the key, so the series overrides a default that packs volumes; volumes writes its ranges, or auto.
 */
export function entryVolumesValue(packAs: LibraryPackAs, ranges: string): string {
  switch (packAs) {
    case 'chapters':
      return 'no';
    case 'parts':
      return 'parts';
    case 'volumes':
      return ranges.trim() || 'auto';
  }
}

/** The value in force for an option: the series' own when it sets one, else the library's default */
export function inForce<F extends keyof Options>(
  entry: { own: string[]; values: Options },
  defaults: Options,
  field: F,
): Options[F] {
  return entry.own.includes(field) ? entry.values[field] : defaults[field];
}

/** What a text box writes to a series: an empty box clears its own value, so the library's default applies */
export function entryTextWrite(text: string): { clear: true } | { clear: false; value: string } {
  const value = text.trim();

  return value === '' ? { clear: true } : { clear: false, value };
}

/** A write to the file's defaults: the key is set to value, or removed so the built-in one applies */
export type DefaultWrite = { clear: true; key: string } | { clear: false; key: string; value: string };

/**
 * What a default write does: a value the setting's built-in default stands for
 * clears the key, so the file keeps only what differs. output-dir is the
 * exception: it's always written, as the file names the folder it saves to.
 */
export function defaultWrite(key: string, value: string, builtin: string): DefaultWrite {
  if (key !== 'output-dir' && value === builtin) {
    return { clear: true, key };
  }

  return { clear: false, key, value };
}

/** The write a Pack-as choice makes to the defaults' volumes setting */
export function packAsWrite(packAs: LibraryPackAs): DefaultWrite {
  return defaultWrite('volumes', volumesValueOf(packAs) ?? '', '');
}

/** The library key that writes an option the window shows as field, or undefined when no key does */
export function keyOf(keys: LibraryKey[], field: keyof Options): LibraryKey | undefined {
  return keys.find((k) => k.field === field);
}

/**
 * The JPEG quality a box holds, as the file writes it: '' when the box is empty
 * (the key is cleared), null when it isn't a whole number from 1 to 100
 */
export function jpegQualityOf(text: string): string | null {
  const value = text.trim();
  if (value === '') {
    return '';
  }
  const quality = Number(value);

  return Number.isInteger(quality) && quality >= 1 && quality <= 100 ? String(quality) : null;
}

/** The text a setting's value is written as in the file, as the Options hold it */
export function valueText(value: Options[keyof Options]): string {
  return typeof value === 'boolean' || typeof value === 'number' ? String(value) : value;
}

/** The entries that set the option themselves; Pack as is set by volumes, or by packAs when a range names it */
export function othersOwn(entries: { own: LibraryEntry['own'] }[], field: keyof Options): number {
  const names = field === 'packAs' ? ['packAs', 'volumes'] : [field];

  return entries.filter((e) => e.own.some((name) => names.includes(name))).length;
}

/** The format's name as the Options panel words it */
export function formatName(format: Options['format'], t: T): string {
  switch (format) {
    case 'cbz':
      return t('options.format.cbz');
    case 'cbr':
      return t('options.format.cbr');
    case 'raw':
      return t('options.format.raw');
    case 'epub':
      return t('options.format.epub');
    case 'pdf':
      return t('options.format.pdf');
  }
}

/**
 * Whether a reset gives the focus back to its field once its write settles. `asked` is what had the
 * focus when the request was made, `active` what has it now (null for nothing or the page body).
 * It does only while the focus is still where the request left it, or in the panel: never when the
 * user has moved on to something outside.
 */
export function shouldRefocus(asked: unknown, active: unknown, insidePanel: boolean): boolean {
  return active === null || active === undefined || active === asked || insidePanel;
}
