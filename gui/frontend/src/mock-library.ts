// The mock's library scenarios: a series.yaml as the backend reads it, in the
// states the Library view shows. Its text is the file the backend writes: the
// CLI's flag names and value spellings (MOCK_KEYS), only the defaults the file
// sets and each series' own options.

import { createT, type Vars } from './i18n';
import { addLanguageOf, inLibrary } from './library';
import { jpegQualityOf, packAsOfVolumes, valueText } from './libraryOptions';
import { moveTo } from './reorder';
import type {
  Library,
  LibraryEntry,
  LibraryFile,
  LibraryFiles,
  LibraryInvalid,
  LibraryKey,
  LibraryNotice,
  LibraryResult,
  Options,
} from './types';

export const LIBRARY_SCENARIOS = [
  'library-empty',
  'library',
  'library-invalid',
  'library-changed',
  'library-broken',
  'library-options',
  'library-updating',
  'library-finished',
] as const;

export type LibraryScenario = (typeof LIBRARY_SCENARIOS)[number];

export function isLibraryScenario(name: string): name is LibraryScenario {
  return (LIBRARY_SCENARIOS as readonly string[]).includes(name);
}

/** The library file's path, where the config folder keeps it */
export const FILE = '/Users/reader/Library/Application Support/manga-downloader/series.yaml';
const UPDATED = '2026-11-29T08:30:00Z';

const en = createT('en');
const NOT_URL = { key: 'library.invalid.notURL', text: en('library.invalid.notURL') };
const NOT_URL_INVALID: LibraryInvalid = { reason: NOT_URL.text, reasonMsg: NOT_URL, key: 'url', editable: true };
// the lookup of a URL with "unknown" in it fails with this reason, as the backend's probe does for a site it doesn't know
const NOT_RECOGNISED = { key: 'library.reason.notRecognised', text: en('library.reason.notRecognised') };

/** A series as the file names it: its URL, what the cache knows and its own options */
interface Seed {
  url: string;
  title: string;
  host: string;
  chapters: number;
  own?: Partial<Options>;
  /** The series' own volume ranges, which it sets with its own packAs spec */
  volumes?: string;
  /** The series' own chapter range, as its chapters key writes it; "" or unset for every chapter */
  chapterRange?: string;
  last?: LibraryResult;
  /** the files the last update found, and the highest chapter it listed */
  existing?: number;
  latest?: number;
  lastSaved?: string;
  invalid?: LibraryInvalid;
  probing?: boolean;
}

const SERIES = {
  op: {
    url: 'https://mangaplus.shueisha.co.jp/titles/100020',
    title: 'One Piece',
    host: 'mangaplus.shueisha.co.jp',
    chapters: 1134,
    own: { language: 'es' },
  },
  bk: {
    url: 'https://mangadex.org/title/801513ba-a712-498c-8f57-cae55b38cc92/berserk',
    title: 'Berserk',
    host: 'mangadex.org',
    chapters: 380,
    own: { format: 'epub', packAs: 'volumes' },
  },
  or: {
    url: 'https://toonily.com/serie/omniscient-reader/',
    title: 'Omniscient Reader',
    host: 'toonily.com',
    chapters: 268,
    own: { retry: 3 },
    last: {
      result: 'failed',
      saved: 0,
      failed: 1,
      error: "toonily.com asked for a check in the browser; an update doesn't wait for one",
    },
  },
  bc: {
    url: 'https://tcbonepiecechapters.com/mangas/3/black-clover',
    title: 'Black Clover',
    host: 'tcbonepiecechapters.com',
    chapters: 381,
    own: { skipPages: '2,-1' },
    last: { result: 'ok', saved: 3, failed: 0, error: '' },
    existing: 370,
    latest: 381,
    lastSaved: 'Black Clover Ch. 381.cbz',
  },
  nm: {
    url: 'https://asurascans.com/series/nano-machine',
    title: 'Nano Machine',
    host: 'asurascans.com',
    chapters: 262,
  },
  fr: {
    url: 'https://weebcentral.com/series/01J76XYEMWA55C7XTZHP1HNARM/Sousou-no-Frieren',
    title: "Frieren: Beyond Journey's End",
    host: 'weebcentral.com',
    chapters: 141,
  },
} satisfies Record<string, Seed>;

const SIX: Seed[] = [SERIES.op, SERIES.bk, SERIES.or, SERIES.bc, SERIES.nm, SERIES.fr];

/** The file's defaults the library shows: the baseline, with the folder and the language a first run would have set */
function defaultsOf(baseline: Options, named: boolean, set: Partial<Options> = {}): Options {
  return { ...baseline, ...(named ? { outputDir: '/Users/reader/Manga', language: 'en' } : {}), ...set };
}

/** An entry as the backend gives it: its values are the defaults with its own options set */
function entryOf(id: number, seed: Seed, defaults: Options): LibraryEntry {
  const own = seed.own ?? {};
  const ranges = seed.volumes ?? '';
  return {
    id,
    url: seed.url,
    host: seed.host,
    line: 0,
    title: seed.title,
    chapters: seed.chapters,
    chapterRange: seed.chapterRange ?? '',
    updated: seed.title === '' ? '' : UPDATED,
    last: seed.last ?? null,
    files: seed.last ? seed.last.saved + (seed.existing ?? 0) : null,
    existing: seed.existing ?? 0,
    locked: 0,
    latest: seed.latest ?? 0,
    lastSaved: seed.lastSaved ?? '',
    values: { ...defaults, ...own },
    volumes: ranges,
    own: [...Object.keys(own), ...(ranges === '' ? [] : ['volumes']), ...(seed.chapterRange ? ['chapters'] : [])],
    invalid: seed.invalid ?? null,
    probing: seed.probing ?? false,
    probeError: '',
    fileTag: '',
  };
}

/** The text YAML 1.1 and yaml.v3 read as a number (decimal, hex, octal, exponent, or with underscores): the writer double-quotes it */
const NUMBER = /^[+-]?((0x[\da-f_]+)|(0o?[0-7_]+)|(\d[\d_]*(\.[\d_]*)?([eE][+-]?\d+)?)|(\.\d[\d_]*([eE][+-]?\d+)?))$/i;

/**
 * A value as the writer spells it: a word YAML 1.1 reads as a boolean or a number is double-quoted,
 * other text that needs quotes is single-quoted, and the rest is plain
 */
function scalar(value: string | number | boolean): string {
  if (typeof value !== 'string') {
    return String(value);
  }
  if (value === '' || /^(y|yes|on|n|no|off|true|false|null|~)$/i.test(value) || NUMBER.test(value)) {
    return JSON.stringify(value);
  }

  return /^[\s!&*\[\]{}|>%@`'"#,]|^[-?:](\s|$)|: |\s#|\s$/.test(value) ? `'${value.replace(/'/g, "''")}'` : value;
}

/**
 * The line a setting is written as, with its flag name from MOCK_KEYS; null when the file writes nothing.
 * Pack as is the volumes key: parts is merged, volumes its range text (auto when none), chapters "no" on a series.
 */
function lineOf(field: keyof Options, value: Options[keyof Options], volumes: string, series: boolean): string | null {
  const key = MOCK_KEYS.find((k) => k.field === field);
  if (key === undefined || (field === 'outputDir' && value === '')) {
    return null;
  }
  if (field === 'packAs') {
    if (value === 'parts') return 'volumes: parts';
    if (value === 'volumes') return `volumes: ${scalar(volumes || 'auto')}`;
    return value === 'chapters' && series ? `volumes: ${scalar('no')}` : null;
  }

  return `${key.name}: ${scalar(value as string | number | boolean)}`;
}

/** A series as the mock keeps it: mapped once an option was written to it, which the writer never undoes */
type MockEntry = LibraryEntry & { mapped?: boolean };

/** The defaults the file holds: the options set, with the range text their volumes take */
interface DefaultsOf {
  values: Options;
  own: string[];
  volumes: string;
}

/**
 * The file's text and each entry's line in it, as the backend numbers them. unknown is a setting the app
 * doesn't know: it is written after the defaults, as typed.
 */
function fileOf(
  defaults: DefaultsOf,
  entries: LibraryEntry[],
  unknown?: { key: string; value: string },
): { text: string; entries: LibraryEntry[] } {
  const lines = ['# Manga Downloader library. Read by the app and by `manga-downloader library`.', 'defaults:'];
  // the file holds only the defaults the user set: no built-in value, and no folder nobody has named
  for (const field of defaults.own) {
    const line = lineOf(field as keyof Options, defaults.values[field as keyof Options], defaults.volumes, false);
    if (line !== null) lines.push(`  ${line}`);
  }
  if (unknown !== undefined) lines.push(`  ${unknown.key}: ${unknown.value}`);
  lines.push(entries.length === 0 ? 'series: []' : 'series:');
  const numbered = entries.map((e) => {
    const line = lines.length + 1;
    // a series with no options of its own is a bare URL, as the writer keeps it
    const options = [
      ...e.own.map((field) =>
        field === 'chapters'
          ? `chapters: ${scalar(e.chapterRange)}`
          : lineOf(field as keyof Options, e.values[field as keyof Options], e.volumes, true),
      ),
    ].filter((written): written is string => written !== null);
    // a series holds a map once it has been written to, even when its options are cleared: the writer keeps the map
    if (options.length === 0 && !(e as MockEntry).mapped) {
      lines.push(`  - ${scalar(e.url)}`);
    } else {
      lines.push(`  - url: ${scalar(e.url)}`, ...options.map((written) => `    ${written}`));
    }
    return { ...e, line };
  });
  return { text: lines.join('\n'), entries: numbered };
}

function libraryOf(opts: {
  exists: boolean;
  seeds: Seed[];
  named: boolean;
  baseline: Options;
  /** Defaults the file sets on top of the named ones */
  defaults?: Partial<Options>;
  unknown?: { key: string; value: string };
  notice?: LibraryNotice;
  tags?: Record<number, LibraryEntry['fileTag']>;
}): Library {
  const defaults = defaultsOf(opts.baseline, opts.named, opts.defaults);
  const defaultsOwn = [...(opts.named ? ['outputDir', 'language'] : []), ...Object.keys(opts.defaults ?? {})];
  const built = opts.seeds.map((seed, i) => entryOf(i + 1, seed, defaults));
  const entries = built.map((e) => ({ ...e, fileTag: opts.tags?.[e.id] ?? '' }));
  const { text, entries: numbered } = fileOf({ values: defaults, own: defaultsOwn, volumes: '' }, entries, opts.unknown);
  // the error names the line the bad setting is on, in the text the file holds
  const error =
    opts.unknown === undefined
      ? null
      : { line: text.split('\n').indexOf(`  ${opts.unknown.key}: ${opts.unknown.value}`) + 1, reason: `unknown option "${opts.unknown.key}"` };

  return {
    path: FILE,
    exists: opts.exists,
    rev: opts.exists ? 'mock' : '',
    error,
    notice: opts.notice ?? null,
    defaults: {
      values: defaults,
      volumes: '',
      own: defaultsOwn,
    },
    outputDir: defaults.outputDir,
    entries: numbered,
    text: opts.exists ? text : '',
  };
}

/** The library a mock scenario starts with; baseline is the library's defaults (mock.ts's LIBRARY_BASELINE) */
export function mockLibrary(scenario: LibraryScenario, baseline: Options): Library {
  switch (scenario) {
    case 'library-empty':
      return libraryOf({ exists: false, seeds: [], named: false, baseline });
    case 'library':
    case 'library-updating':
    case 'library-finished':
      return libraryOf({ exists: true, seeds: SIX, named: true, baseline });
    case 'library-invalid':
      return libraryOf({
        exists: true,
        named: true,
        baseline,
        seeds: [
          SERIES.op,
          {
            url: 'one piece',
            title: '',
            host: '',
            chapters: 0,
            invalid: { reason: NOT_URL.text, reasonMsg: NOT_URL, key: 'url', editable: true },
          },
          {
            url: 'https://mangadex.org/',
            title: '',
            host: 'mangadex.org',
            chapters: 0,
            invalid: {
              reason: "That's the site's home page. Paste the URL of one series.",
              key: 'home',
              editable: true,
            },
          },
          {
            url: 'https://example.org/comics/the-long-road',
            title: '',
            host: 'example.org',
            chapters: 0,
            own: { format: 'pdf' },
            invalid: { reason: "This site isn't supported.", key: 'site', editable: true },
          },
          { ...SERIES.nm, probing: true },
          SERIES.fr,
          // an unknown setting in the entry: the file can't say which, so the row is read-only and says to fix it there
          {
            url: 'https://example.net/manga/typo-series',
            title: '',
            host: 'example.net',
            chapters: 0,
            invalid: { reason: 'unknown option "formt"', key: 'entry', editable: false },
          },
        ],
      });
    case 'library-changed': {
      const changed: Seed[] = [...SIX];
      changed[3] = { ...SERIES.bc, own: { skipPages: '2,-1', format: 'pdf' } };
      changed.push({
        url: 'https://mangadex.org/title/a77742b1-befd-49a4-bff5-1ad4e6b0ef7b/chainsaw-man',
        title: 'Chainsaw Man',
        host: 'mangadex.org',
        chapters: 214,
      });
      return libraryOf({
        exists: true,
        seeds: changed,
        named: true,
        baseline,
        notice: { added: 1, changed: 1, removed: 0 },
        tags: { 4: 'changed', 7: 'added' },
      });
    }
    case 'library-broken':
      return libraryOf({
        exists: true,
        seeds: SIX,
        named: true,
        baseline,
        unknown: { key: 'formt', value: 'pdf' },
      });
    case 'library-options':
      // the defaults set a format and volumes, so the series' own values show as set here, and the rest as the default
      return libraryOf({
        exists: true,
        named: true,
        baseline,
        defaults: { format: 'pdf', packAs: 'volumes' },
        seeds: [
          SERIES.op,
          { ...SERIES.bk, volumes: '1-7/8-16' },
          SERIES.or,
          // a range from a chapter the cache hasn't listed yet: the row says so, and the field's hint too
          { ...SERIES.bc, chapterRange: '1000-' },
          { ...SERIES.nm, own: { packAs: 'chapters' } },
          SERIES.fr,
        ],
      });
  }
}

/**
 * The files a series' folder holds in the mock, newest first. A series with series folders off gets the
 * shared flag and no files; one never downloaded (no title yet) has no folder, so known is false.
 */
export function mockLibraryFiles(library: Library, id: number, now: number): LibraryFiles {
  const entry = library.entries.find((e) => e.id === id);
  if (entry === undefined) {
    return { files: [], more: 0, shared: false, known: false };
  }
  if (!entry.values.seriesFolder) {
    return { files: [], more: 0, shared: true, known: false };
  }
  if (entry.title === '') {
    return { files: [], more: 0, shared: false, known: false };
  }
  const at = (hours: number): string => new Date(now - hours * 3_600_000).toISOString();
  const files: LibraryFile[] = [
    { name: 'Chapter 012.cbz', size: 48_213_504, modTime: at(2), isDir: false },
    { name: 'Chapter 011.cbz', size: 51_002_880, modTime: at(26), isDir: false },
    { name: 'Chapter 010.cbz', size: 49_811_968, modTime: at(170), isDir: false },
    { name: 'cover', size: 0, modTime: at(170), isDir: true },
  ];

  return { files, more: 0, shared: false, known: true };
}

/** The settings a library file holds that have a control, as the backend names them: the flag, the field it shows as, its type */
const MOCK_KEYS: { name: string; field: string; type: string; defaultsOnly?: boolean; entryOnly?: boolean }[] = [
  { name: 'output-dir', field: 'outputDir', type: 'string' },
  { name: 'format', field: 'format', type: 'string' },
  { name: 'reading-direction', field: 'readingDirection', type: 'string' },
  { name: 'volumes', field: 'packAs', type: 'string' },
  { name: 'language', field: 'language', type: 'string' },
  { name: 'scanlator', field: 'scanlator', type: 'string' },
  { name: 'convert-images', field: 'convertImages', type: 'string' },
  { name: 'jpeg-quality', field: 'jpegQuality', type: 'int' },
  { name: 'concurrency', field: 'concurrency', type: 'int' },
  { name: 'concurrency-pages', field: 'concurrencyPages', type: 'int' },
  { name: 'retry', field: 'retry', type: 'int' },
  { name: 'compress', field: 'compress', type: 'bool' },
  { name: 'skip-pages', field: 'skipPages', type: 'string' },
  { name: 'series-folder', field: 'seriesFolder', type: 'bool' },
  { name: 'filename-template', field: 'filenameTemplate', type: 'string' },
  { name: 'browser-visible', field: 'browserVisible', type: 'bool', defaultsOnly: true },
  // a series' own range, which the file never holds in its defaults
  { name: 'chapters', field: 'chapters', type: 'string', entryOnly: true },
];

/** The keys a library file can hold, with the built-in value each one stands for (the mock's baseline) */
export function mockLibraryKeys(baseline: Options): LibraryKey[] {
  // chapters isn't a flag, so the CLI's key list (library.Keys) leaves it out too
  return MOCK_KEYS.filter((k) => !k.entryOnly).map((k) => ({
    name: k.name,
    field: k.field,
    type: k.type,
    default: k.name === 'volumes' ? '' : valueText(baseline[k.field as keyof Options]),
    defaultsOnly: k.defaultsOnly ?? false,
  }));
}

/** What a value of a setting is as its field holds it */
function fieldValue(field: keyof Options, value: string): Options[keyof Options] {
  switch (field) {
    case 'compress':
    case 'seriesFolder':
    case 'browserVisible':
      return value === 'true';
    case 'jpegQuality':
    case 'concurrency':
    case 'concurrencyPages':
    case 'retry':
      return Number(value);
    default:
      return value;
  }
}

/** Whether a chapter range is comma-separated numbers, each with an optional end ("1000-" is open) */
function chaptersOk(value: string): boolean {
  return value.split(',').every((part) => /^\s*\d+(\.\d+)?(-(\d+(\.\d+)?)?)?\s*$/.test(part));
}

/** Whether a value is a whole number from min to max */
function countOf(value: string, min: number, max: number): boolean {
  const n = Number(value);

  return value.trim() !== '' && Number.isInteger(n) && n >= min && n <= max;
}

/**
 * The reason the backend refuses a value it can't write, null when it's fine. Only the main checks:
 * skip-pages, convert-images, the JPEG quality, the counts and a template's braces.
 */
function refusalOf(key: string, value: string): string | null {
  switch (key) {
    case 'skip-pages': {
      const range = /^-?\d+(?:-(?:-?\d+))?$/;
      return value.split(',').every((part) => range.test(part.trim())) ? null : `invalid skip-pages "${value}"`;
    }
    case 'convert-images': {
      const tokens = value.split(',').map((token) => token.trim().toLowerCase());
      const bad = tokens.find((token) => token !== '' && !['avif', 'webp', 'svg', 'none'].includes(token));
      return bad === undefined ? null : `"${bad}" isn't a convert-images value: avif, webp, svg or none`;
    }
    case 'jpeg-quality':
      return jpegQualityOf(value) === null ? 'jpeg-quality must be a whole number from 1 to 100' : null;
    case 'concurrency':
      return countOf(value, 1, 5) ? null : 'concurrency must be a whole number from 1 to 5';
    case 'concurrency-pages':
      return countOf(value, 1, 10) ? null : 'concurrency-pages must be a whole number from 1 to 10';
    case 'retry':
      return countOf(value, 0, 3) ? null : 'retry must be a whole number from 0 to 3';
    case 'filename-template':
      return value.split('{{').length !== value.split('}}').length ? "filename-template isn't a valid template" : null;
    case 'chapters':
      return value.trim() === '' || chaptersOk(value) ? null : `invalid chapters "${value}": write them like 1-10,12 or 1000-`;
    default:
      return null;
  }
}

/**
 * The library with a default set (value) or removed (null), as the backend writes it: a built-in value
 * clears the key, except output-dir. The rows take the new defaults and keep their own options.
 */
function applyDefault(library: Library, key: string, value: string | null, baseline: Options): Library {
  const known = MOCK_KEYS.find((k) => k.name === key);
  if (!known) {
    throw new Error(`unknown setting ${key}`);
  }
  if (known.entryOnly) {
    throw new Error(`"${key}" can't be set in defaults: chapter numbers belong to one series, so set it on the series`);
  }
  if (value !== null && value !== '') {
    const refusal = refusalOf(key, value);
    if (refusal !== null) {
      throw new Error(refusal);
    }
  }
  const builtin = mockLibraryKeys(baseline).find((k) => k.name === key)?.default ?? '';
  const clear = value === null || (key !== 'output-dir' && value === builtin);
  const field = known.field as keyof Options;
  // a key set again keeps its place in the file; a cleared one leaves it
  const own = clear
    ? library.defaults.own.filter((name) => name !== field)
    : library.defaults.own.includes(field)
      ? [...library.defaults.own]
      : [...library.defaults.own, field];
  let volumes = library.defaults.volumes;
  let values: Options;
  if (clear) {
    values = { ...library.defaults.values, [field]: baseline[field] } as Options;
    if (key === 'volumes') {
      volumes = '';
    }
  } else if (key === 'volumes') {
    values = { ...library.defaults.values, packAs: packAsOfVolumes(value) };
    volumes = packAsOfVolumes(value) === 'volumes' && value !== 'auto' ? value : '';
  } else {
    values = { ...library.defaults.values, [field]: fieldValue(field, value) } as Options;
  }

  // a row keeps the options it sets itself, and takes every other one from the defaults
  const entries = library.entries.map((e) => resolveEntry(e, values, volumes));
  const { text, entries: numbered } = fileOf({ values, own, volumes }, entries);

  return {
    ...library,
    exists: true,
    rev: 'mock',
    defaults: { values, volumes, own },
    outputDir: values.outputDir,
    entries: numbered,
    text,
  };
}

/** The range text a series' volumes take: its own ranges, none when its own spec is auto, parts or no, else the defaults' */
function rangesOf(own: string[], volumes: string, defaultsVolumes: string): string {
  if (own.includes('volumes')) return volumes;

  return own.includes('packAs') ? '' : defaultsVolumes;
}

/** A series with its values taken from the defaults, except the options it sets itself, and its range text as rangesOf gives it */
function resolveEntry(entry: LibraryEntry, defaults: Options, defaultsVolumes: string): LibraryEntry {
  const own = entry.own.filter((name) => name in entry.values);
  const values = { ...defaults, ...Object.fromEntries(own.map((name) => [name, entry.values[name as keyof Options]])) };

  return { ...entry, values: values as Options, volumes: rangesOf(entry.own, entry.volumes, defaultsVolumes) };
}

/** Sets a default, as the backend's SetLibraryDefault does, against the mock's built-in values */
export function setDefaultOf(library: Library, key: string, value: string, baseline: Options): Library {
  return applyDefault(library, key, value, baseline);
}

/** Removes a default, as the backend's ClearLibraryDefault does */
export function clearDefaultOf(library: Library, key: string, baseline: Options): Library {
  return applyDefault(library, key, null, baseline);
}

/** A change the backend would refuse: the key of its message and the arguments it names */
export class Refusal extends Error {
  key: string;
  args?: Vars;

  constructor(key: string, args?: Vars) {
    super(key);
    this.key = key;
    this.args = args;
  }
}

/** The host of an http(s) URL, '' for anything else: the mock's guess at a series' site */
function hostOf(url: string): string {
  try {
    const parsed = new URL(url);
    return /^https?:$/.test(parsed.protocol) ? parsed.host : '';
  } catch {
    return '';
  }
}

/** A series the mock doesn't know: its URL's host, no title, and the not-a-URL note when it isn't one. A valid one is looked up, as the backend does. */
function entryFor(id: number, url: string, defaults: Options): LibraryEntry {
  const host = hostOf(url);

  return {
    id,
    url,
    host,
    line: 0,
    title: '',
    chapters: 0,
    chapterRange: '',
    updated: '',
    last: null,
    files: null,
    existing: 0,
    locked: 0,
    latest: 0,
    lastSaved: '',
    values: { ...defaults },
    volumes: '',
    own: [],
    invalid: host === '' ? NOT_URL_INVALID : null,
    probing: host !== '',
    probeError: '',
    fileTag: '',
  };
}

/** A series with a new URL: its own options stay, what the cache knew of the old URL goes, and a valid URL is looked up again */
function withURL(entry: LibraryEntry, url: string): LibraryEntry {
  const host = hostOf(url);

  return {
    ...entry,
    url,
    host,
    title: '',
    chapters: 0,
    updated: '',
    last: null,
    invalid: host === '' ? NOT_URL_INVALID : null,
    probing: host !== '',
    probeError: '',
    probeErrorMsg: undefined,
  };
}

/** The file's text and line numbers rebuilt for the entries, as a write leaves them */
function withEntries(library: Library, entries: LibraryEntry[]): Library {
  const { text, entries: numbered } = fileOf(
    { values: library.defaults.values, own: library.defaults.own, volumes: library.defaults.volumes },
    entries,
  );

  return { ...library, exists: true, rev: 'mock', entries: numbered, text };
}

/** The position of a series, or the refusal the backend gives for one that is gone */
function positionOf(library: Library, id: number): number {
  const at = library.entries.findIndex((e) => e.id === id);
  if (at === -1) {
    throw new Refusal('errors.libraryNoEntry');
  }

  return at;
}

/** The settings a series may clear or set empty: the ones whose built-in value is "" (as the backend's emptyByDefault) */
const EMPTY_OK = ['language', 'scanlator', 'skip-pages', 'volumes', 'output-dir', 'chapters'];

/** Whether a volumes value names chapter ranges, rather than the spellings for the whole series (auto, parts) or for one file per chapter (no) */
function isRanges(value: string): boolean {
  const v = value.trim().toLowerCase();

  return v !== '' && v !== 'auto' && v !== 'parts' && packAsOfVolumes(v) !== 'chapters';
}

/**
 * A series' option set to value, as SetLibraryOption does: checked as a default is, a defaults-only
 * setting refused, and volumes sets Pack as (and its ranges, when it names some).
 */
export function setOptionOf(library: Library, id: number, key: string, value: string, baseline: Options): Library {
  const at = positionOf(library, id);
  const known = MOCK_KEYS.find((k) => k.name === key);
  if (!known) {
    throw new Error(`unknown setting ${key}`);
  }
  if (known.defaultsOnly) {
    throw new Error(`"${key}" can't be set on a series: it applies to every series of the run, so set it in defaults or on the command line`);
  }
  if (value === '' && !EMPTY_OK.includes(key)) {
    throw new Error(`"${key}": no value`);
  }
  const refusal = refusalOf(key, value);
  if (refusal !== null) {
    throw new Error(refusal);
  }
  const entry = library.entries[at];
  // a range is the series' own chapters key, not one of its option values: an empty one clears it
  if (key === 'chapters') {
    if (value.trim() === '') {
      return clearOptionOf(library, id, key);
    }
    const own = entry.own.includes('chapters') ? [...entry.own] : [...entry.own, 'chapters'];
    const next: MockEntry = { ...entry, chapterRange: value.trim(), own, mapped: true };

    return withEntries(
      library,
      library.entries.map((e, i) => (i === at ? relookup(entry, next) : e)),
    );
  }
  const field = known.field as keyof Options;
  const values: Options = { ...entry.values };
  // an option already set keeps its place in the file, as the writer sets it in place
  const own = [...entry.own];
  const place = (name: string) => {
    if (!own.includes(name)) own.push(name);
  };
  let volumes = entry.volumes;
  if (field === 'packAs') {
    values.packAs = packAsOfVolumes(value);
    place('packAs');
    if (isRanges(value)) {
      place('volumes');
    } else {
      const at = own.indexOf('volumes');
      if (at >= 0) own.splice(at, 1);
    }
    volumes = isRanges(value) ? value.trim() : '';
  } else {
    Object.assign(values, { [field]: fieldValue(field, value) });
    place(field);
  }
  const next: MockEntry = { ...entry, values, own, volumes: rangesOf(own, volumes, library.defaults.volumes), mapped: true };

  return withEntries(
    library,
    library.entries.map((e, i) => (i === at ? relookup(entry, next) : e)),
  );
}

/** A series' option removed, so the library's default applies; for Pack as, its volumes key goes with it */
export function clearOptionOf(library: Library, id: number, key: string): Library {
  const at = positionOf(library, id);
  const known = MOCK_KEYS.find((k) => k.name === key);
  if (!known) {
    throw new Error(`unknown setting ${key}`);
  }
  const entry = library.entries[at];
  const own = entry.own.filter((name) => name !== known.field && !(known.field === 'packAs' && name === 'volumes'));
  // clearing what the series doesn't set changes nothing, so a bare URL stays bare
  const cleared = own.length !== entry.own.length;

  const next: MockEntry = {
    ...resolveEntry({ ...entry, own }, library.defaults.values, library.defaults.volumes),
    chapterRange: known.field === 'chapters' ? '' : entry.chapterRange,
    mapped: cleared || (entry as MockEntry).mapped,
  };

  return withEntries(
    library,
    library.entries.map((e, i) => (i === at ? relookup(entry, next) : e)),
  );
}

/**
 * A series whose language changed is looked up again under its new cache key, as the backend queues it.
 * Every other change leaves the lookup alone.
 */
function relookup(prev: LibraryEntry, next: MockEntry): MockEntry {
  if (next.invalid !== null || prev.values.language === next.values.language) return next;

  return { ...next, probing: true };
}

/** Every control's option of a series removed; output-dir stays in its entry */
export function clearOptionsOf(library: Library, id: number): Library {
  const at = positionOf(library, id);
  const entry = library.entries[at];
  // output-dir stays, as the backend keeps it: the panel has no folder control on a series
  const own = entry.own.filter((name) => name === 'outputDir');
  const cleared = own.length !== entry.own.length;

  const next: MockEntry = {
    ...resolveEntry({ ...entry, own }, library.defaults.values, library.defaults.volumes),
    chapterRange: '',
    mapped: cleared || (entry as MockEntry).mapped,
  };

  return withEntries(
    library,
    library.entries.map((e, i) => (i === at ? relookup(entry, next) : e)),
  );
}

/** Adds the URL as the last series; a URL the library has is refused */
export function addSeries(library: Library, url: string): Library {
  const typed = url.trim();
  if (typed === '') {
    throw new Refusal('errors.libraryNoURL');
  }
  // the backend refuses a URL the library has for the same language too; the mock has no language to compare
  if (library.entries.some((e) => e.url === typed)) {
    throw new Refusal('errors.libraryDuplicate', { url: typed });
  }
  const id = Math.max(0, ...library.entries.map((e) => e.id)) + 1;

  return withEntries(library, [...library.entries, entryFor(id, typed, library.defaults.values)]);
}

/** Sets a series' URL; an empty one removes the series, and a URL another series has is refused */
export function setSeriesURL(library: Library, id: number, url: string): Library {
  const at = positionOf(library, id);
  const typed = url.trim();
  if (typed === '') {
    return removeSeries(library, id);
  }
  if (library.entries[at].url === typed) {
    return library;
  }
  if (library.entries.some((e) => e.id !== id && e.url === typed)) {
    throw new Refusal('errors.libraryDuplicate', { url: typed });
  }

  return withEntries(
    library,
    library.entries.map((e, i) => (i === at ? withURL(e, typed) : e)),
  );
}

/** The language every chapter names, as the backend's listedLanguage gives it: that one, "all" for several, "" when one names none */
export function listedLanguageOf(languages: string[]): string {
  let lang = '';
  for (const l of languages) {
    if (l === '') return '';
    if (lang === '') lang = l;
    else if (lang !== l) lang = 'all';
  }

  return lang;
}

/** The scanlator an added series runs with: the filter, "all" when only the default has one, else "" (as the backend's ownScanlator) */
function ownScanlatorOf(loaded: string, def: string): string {
  if (loaded !== '') return loaded;

  return def !== '' ? 'all' : '';
}

/** What AddLoadedToLibrary takes from the Series screen: the listing's title and count, and the language and scanlator it runs with */
export interface LoadedSeries {
  title: string;
  chapters: number;
  language: string;
  scanlator: string;
}

/**
 * Adds the loaded series as AddLoadedToLibrary does: the listing's title and count, and its language and
 * scanlator as its own options where they differ from the defaults. The same URL and language is refused.
 */
export function addLoadedSeries(library: Library, url: string, loaded: LoadedSeries): Library {
  const typed = url.trim();
  const defaults = library.defaults.values;
  if (inLibrary(library.entries, typed, loaded.language)) {
    throw new Refusal('errors.libraryDuplicate', { url: typed });
  }
  const own: string[] = [];
  const values: Options = { ...defaults };
  if (loaded.language !== '' && loaded.language !== defaults.language) {
    own.push('language');
    values.language = loaded.language;
  }
  const scanlator = ownScanlatorOf(loaded.scanlator, defaults.scanlator);
  if (scanlator !== '' && scanlator !== defaults.scanlator) {
    own.push('scanlator');
    values.scanlator = scanlator;
  }
  const id = Math.max(0, ...library.entries.map((e) => e.id)) + 1;
  const entry: LibraryEntry = {
    ...entryFor(id, typed, defaults),
    probing: false,
    title: loaded.title,
    chapters: loaded.chapters,
    values,
    own,
    volumes: library.defaults.volumes,
  };

  return withEntries(library, [...library.entries, entry]);
}

/** The title a mock lookup finds: the URL's last path word in title case, or its host when the path has none */
function titleOf(url: string): string {
  const slug = new URL(url).pathname.split('/').filter((part) => part !== '').pop() ?? '';
  const words = slug.replace(/[-_]+/g, ' ').trim();

  return words === '' ? hostOf(url) : words.replace(/\b\w/g, (c) => c.toUpperCase());
}

/**
 * The end of an added series' lookup: a URL with "unknown" in it fails with its reason, any other finds the
 * title and count. A lookup whose entry or URL is gone by then is dropped.
 */
export function finishProbe(library: Library, id: number, url: string): Library {
  const at = library.entries.findIndex((e) => e.id === id && e.url === url && e.probing);
  if (at === -1) {
    return library;
  }
  const entry = library.entries[at];
  const next: LibraryEntry = url.includes('unknown')
    ? { ...entry, probing: false, probeError: NOT_RECOGNISED.text, probeErrorMsg: NOT_RECOGNISED }
    : { ...entry, probing: false, title: titleOf(url), chapters: 20 + (url.length % 97) };

  return withEntries(
    library,
    library.entries.map((e, i) => (i === at ? next : e)),
  );
}

/** The entry with id, given the title and count a lookup or a listing found for its URL; it's no longer being looked up */
export function withTitleOf(library: Library, id: number, found: { title: string; chapters: number }): Library {
  const at = library.entries.findIndex((e) => e.id === id);
  if (at === -1) {
    return library;
  }
  const next: LibraryEntry = { ...library.entries[at], probing: false, title: found.title, chapters: found.chapters };

  return withEntries(
    library,
    library.entries.map((e, i) => (i === at ? next : e)),
  );
}

export function removeSeries(library: Library, id: number): Library {
  const at = positionOf(library, id);

  return withEntries(
    library,
    library.entries.filter((_, i) => i !== at),
  );
}

/** Moves a series so that it ends at position to, clamped to the list as the backend clamps it */
export function moveSeries(library: Library, id: number, to: number): Library {
  return withEntries(library, moveTo(library.entries, positionOf(library, id), to));
}
