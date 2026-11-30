// The mock's library scenarios: a series.yaml as the backend reads it, in the
// states the Library view shows. Its text names options as the window does, not
// as the file's flags are spelled.

import { createT, type Vars } from './i18n';
import { moveTo } from './reorder';
import type { Library, LibraryEntry, LibraryInvalid, LibraryNotice, LibraryResult, Options } from './types';

export const LIBRARY_SCENARIOS = [
  'library-empty',
  'library',
  'library-invalid',
  'library-changed',
  'library-broken',
] as const;

export type LibraryScenario = (typeof LIBRARY_SCENARIOS)[number];

export function isLibraryScenario(name: string): name is LibraryScenario {
  return (LIBRARY_SCENARIOS as readonly string[]).includes(name);
}

const FILE = '/Users/reader/Library/Application Support/manga-downloader/series.yaml';
const UPDATED = '2026-11-29T08:30:00Z';

const en = createT('en');
const NOT_URL = { key: 'library.invalid.notURL', text: en('library.invalid.notURL') };
const NOT_URL_INVALID: LibraryInvalid = { reason: NOT_URL.text, reasonMsg: NOT_URL, key: 'url', editable: true };

/** A series as the file names it: its URL, what the cache knows, its own options and the extra keys */
interface Seed {
  url: string;
  title: string;
  host: string;
  chapters: number;
  own?: Partial<Options>;
  extra?: Record<string, string>;
  last?: LibraryResult;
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
    extra: { retry: '3' },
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
function defaultsOf(baseline: Options, named: boolean): Options {
  return named ? { ...baseline, outputDir: '/Users/reader/Manga', language: 'en' } : { ...baseline };
}

/** An entry as the backend gives it: its values are the defaults with its own options set */
function entryOf(id: number, seed: Seed, defaults: Options): LibraryEntry {
  const own = seed.own ?? {};
  return {
    id,
    url: seed.url,
    host: seed.host,
    line: 0,
    title: seed.title,
    chapters: seed.chapters,
    updated: seed.title === '' ? '' : UPDATED,
    last: seed.last ?? null,
    values: { ...defaults, ...own },
    volumes: '',
    own: Object.keys(own),
    extra: Object.entries(seed.extra ?? {}).map(([key, value]) => ({ key, value, line: 0 })),
    invalid: seed.invalid ?? null,
    probing: seed.probing ?? false,
    probeError: '',
    fileTag: '',
  };
}

/** The file's text, and each entry's line in it, as the backend would number them */
function fileOf(defaults: Options, entries: LibraryEntry[]): { text: string; entries: LibraryEntry[] } {
  const lines = ['# Manga Downloader library. Read by the app and by `manga-downloader library`.', 'defaults:'];
  // a folder nobody has named yet is not written
  for (const [key, value] of Object.entries(defaults)) {
    if (key !== 'outputDir' || value !== '') lines.push(`  ${key}: ${value}`);
  }
  lines.push(entries.length === 0 ? 'series: []' : 'series:');
  const numbered = entries.map((e) => {
    const line = lines.length + 1;
    lines.push(`  - url: ${e.url}`);
    for (const key of e.own) lines.push(`    ${key}: ${String(e.values[key as keyof Options])}`);
    for (const extra of e.extra) lines.push(`    ${extra.key}: ${extra.value}`);
    return { ...e, line };
  });
  return { text: lines.join('\n'), entries: numbered };
}

function libraryOf(opts: {
  exists: boolean;
  seeds: Seed[];
  named: boolean;
  baseline: Options;
  error?: Library['error'];
  notice?: LibraryNotice;
  tags?: Record<number, LibraryEntry['fileTag']>;
}): Library {
  const defaults = defaultsOf(opts.baseline, opts.named);
  const built = opts.seeds.map((seed, i) => entryOf(i + 1, seed, defaults));
  const entries = built.map((e) => ({ ...e, fileTag: opts.tags?.[e.id] ?? '' }));
  const { text, entries: numbered } = fileOf(defaults, entries);

  return {
    path: FILE,
    exists: opts.exists,
    rev: opts.exists ? 'mock' : '',
    error: opts.error ?? null,
    notice: opts.notice ?? null,
    defaults: {
      values: defaults,
      volumes: '',
      own: opts.named ? ['outputDir', 'language'] : [],
      extra: [],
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
        error: { line: 9, reason: 'unknown option "formt" (did you mean "format"?)' },
      });
  }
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

/** A series the mock doesn't know: its URL's host, no title, and the not-a-URL note when it isn't one */
function entryFor(id: number, url: string, defaults: Options): LibraryEntry {
  const host = hostOf(url);

  return {
    id,
    url,
    host,
    line: 0,
    title: '',
    chapters: 0,
    updated: '',
    last: null,
    values: { ...defaults },
    volumes: '',
    own: [],
    extra: [],
    invalid: host === '' ? NOT_URL_INVALID : null,
    probing: false,
    probeError: '',
    fileTag: '',
  };
}

/** A series with a new URL: its own options stay, what the cache knew of the old URL goes */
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
    probing: false,
  };
}

/** The file's text and line numbers rebuilt for the entries, as a write leaves them */
function withEntries(library: Library, entries: LibraryEntry[]): Library {
  const { text, entries: numbered } = fileOf(library.defaults.values, entries);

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
