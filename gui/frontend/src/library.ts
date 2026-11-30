// The Library view's pure helpers: what a row's meta line names, the head's counts,
// the file's saved state and its path as the file box shows it. The wording goes
// through the translator the caller passes in.

import { say, type T } from './i18n';
import type { Tone } from './run';
import type {
  Library,
  LibraryEntry,
  LibraryInvalid,
  LibraryNotice,
  LibraryResult,
  LibraryRow,
  LibraryRun,
  LibrarySummary,
  PackAs,
} from './types';

/** What a row's meta line names: the title, the host and the chapters, or the host alone until the cache has a title */
export interface EntryMeta {
  /** undefined until the cache has the series' title */
  title?: string;
  host: string;
  /** undefined when the count isn't known */
  chapters?: number;
  /** the files the last checked update found or saved, undefined before one */
  files?: number;
  /** the highest chapter listed, undefined before an update or when the listing had none */
  latest?: number;
}

export function metaOf(entry: LibraryEntry): EntryMeta {
  if (entry.title === '') {
    return { host: entry.host };
  }

  const meta: EntryMeta = { title: entry.title, host: entry.host };
  if (entry.files !== null) {
    // a series an update has checked names its files and latest chapter, in place of the listing's count
    meta.files = entry.files;
    if (entry.latest > 0) {
      meta.latest = entry.latest;
    }
  } else if (entry.chapters > 0) {
    meta.chapters = entry.chapters;
  }

  return meta;
}

/** The head's counts: the series, those with options of their own, and those the update can't run */
export interface LibraryCounts {
  series: number;
  own: number;
  invalid: number;
}

export function countsOf(library: Pick<Library, 'entries'>): LibraryCounts {
  const { entries } = library;

  return {
    series: entries.length,
    own: entries.filter((e) => e.own.length > 0).length,
    invalid: entries.filter((e) => e.invalid !== null).length,
  };
}

/** The file box's state: unreadable beats not created, which beats saved */
export type FileState = 'saved' | 'new' | 'bad';

export function fileStateOf(library: Pick<Library, 'error' | 'exists'>): FileState {
  if (library.error !== null) {
    return 'bad';
  }

  return library.exists ? 'saved' : 'new';
}

export function fileStateLabel(state: FileState, t: T): string {
  if (state === 'bad') {
    return t('library.file.unreadable');
  }

  return state === 'new' ? t('library.file.notCreated') : t('library.file.saved');
}

/** The path with its home folder shown as ~ (/home/<user>, /Users/<user>, C:\Users\<user>) */
export function shortPath(path: string): string {
  return path.replace(/^(?:\/home\/[^/]+|\/Users\/[^/]+|[A-Za-z]:\\Users\\[^\\]+)(?=[\\/]|$)/, '~');
}

/** The open panels that still name a series: an id the library no longer holds is dropped, so a reused id can't open a panel */
export function keepOpen(open: number[], entries: Pick<LibraryEntry, 'id'>[]): number[] {
  return open.filter((id) => entries.some((e) => e.id === id));
}

/** Whether a row can be edited: an entry the file can't parse is read-only, the rest can take a URL and options */
export function isEditable(entry: Pick<LibraryEntry, 'invalid'>): boolean {
  return entry.invalid === null || entry.invalid.editable;
}

/** Why an entry can't run: the backend's message translated when it sent one */
export function invalidReason(invalid: LibraryInvalid, t: T): string {
  return say(t, invalid.reasonMsg, invalid.reason);
}

/** The cached failure of an entry's last update, '' when that update didn't fail */
export function failedLastLine(last: LibraryResult | null, t: T): string {
  if (last === null || last.result !== 'failed') {
    return '';
  }

  return last.error === ''
    ? t('library.entry.failedLastPlain')
    : t('library.entry.failedLast', { error: last.error });
}

/** What changed in the file on disk, as "1 series added and 1 changed"; '' when nothing did */
export function changesText(notice: LibraryNotice, t: T, lang: string): string {
  const parts: string[] = [];
  if (notice.added > 0) {
    parts.push(t('library.changed.added', { count: notice.added }));
  }
  if (notice.changed > 0) {
    parts.push(t('library.changed.changed', { count: notice.changed }));
  }
  if (notice.removed > 0) {
    parts.push(t('library.changed.removed', { count: notice.removed }));
  }

  return new Intl.ListFormat(lang, { style: 'long', type: 'conjunction' }).format(parts);
}

/** What made a box commit: Enter, leaving the box inside the window, or the window losing focus */
export type CommitTrigger = 'enter' | 'blur' | 'window';

/**
 * What a URL box does when committed. Only Enter removes a series, so leaving a box never deletes one;
 * restore puts the saved URL back in an emptied box. A window losing focus commits nothing.
 */
export type UrlCommit = { do: 'none'; restore: boolean } | { do: 'remove' } | { do: 'set'; url: string };

export function urlCommit(saved: string, typed: string, trigger: CommitTrigger): UrlCommit {
  const url = typed.trim();
  if (trigger === 'window' || url === saved.trim()) {
    return { do: 'none', restore: false };
  }
  if (url !== '') {
    return { do: 'set', url };
  }
  if (trigger === 'enter') {
    return { do: 'remove' };
  }

  return { do: 'none', restore: trigger === 'blur' };
}

/** A line of a paste with its number in the paste, counting the blank lines too */
export interface PastedLine {
  line: number;
  url: string;
}

/** The non-blank lines of a paste, trimmed, each with its line number in the paste */
export function splitPaste(text: string): PastedLine[] {
  return text.split(/\r?\n/).flatMap((raw, i) => {
    const url = raw.trim();

    return url === '' ? [] : [{ line: i + 1, url }];
  });
}

/** Where a refused line stopped a paste: the line, its URL, the reason, and how many lines came after it */
export interface AddRefusal {
  line: number;
  url: string;
  reason: string;
  after: number;
}

export interface AddRun {
  added: number;
  /** the name of the last series added, '' when none was */
  name: string;
  refusal: AddRefusal | null;
}

/** Adds the lines in order, stopping at the first refusal, which keeps what comes after it unadded */
export async function addPasted(
  lines: PastedLine[],
  add: (url: string) => Promise<Library>,
  describe: (e: unknown) => string,
): Promise<AddRun> {
  let added = 0;
  let name = '';
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    try {
      const next = await add(line.url);
      added++;
      name = seriesName(next.entries[next.entries.length - 1]);
    } catch (e) {
      return { added, name, refusal: { line: line.line, url: line.url, reason: describe(e), after: lines.length - i - 1 } };
    }
  }

  return { added, name, refusal: null };
}

/** A series' name for the words around it: its title, else its host, else its URL */
export function seriesName(entry: Pick<LibraryEntry, 'title' | 'host' | 'url'>): string {
  return entry.title || entry.host || entry.url;
}

/** A write the list makes, for where focus goes once it settles */
export type WriteKind = { kind: 'add' } | { kind: 'remove' } | { kind: 'move'; id: number } | { kind: 'url'; id: number };

/** Where focus goes after a write went through: the add box after an add or a removal, the handle after a move, nowhere after an edit */
export function focusAfter(write: WriteKind): 'add' | number | null {
  switch (write.kind) {
    case 'add':
    case 'remove':
      return 'add';
    case 'move':
      return write.id;
    case 'url':
      return null;
  }
}

/** What the live region says after a series is added, or several */
export function addedText(t: T, name: string, count: number): string {
  return count === 1 ? t('library.live.added', { name }) : t('library.live.addedCount', { count });
}

/** What the live region says after a series is removed */
export function removedText(t: T, name: string): string {
  return t('library.live.removed', { name });
}

/**
 * Joins two sentences with a full stop, unless the first ends with one already (a reason can end in a
 * question mark). Japanese uses 「。」 and no space.
 */
export function joinSentences(first: string, second: string, lang: string): string {
  const ja = lang.startsWith('ja');
  const head = first.trimEnd();
  const stop = /[.。!?！？…]$/.test(head) ? '' : ja ? '。' : '.';

  return `${head}${stop}${ja ? '' : ' '}${second}`;
}

/** The attributes of a control the lock turns off: it stays focusable, so a pending write never drops the keyboard's place */
export function lockedAttrs(off: boolean): { 'aria-disabled': true | undefined } {
  return { 'aria-disabled': off ? true : undefined };
}

/** Runs the handler unless the control is locked; a locked one does nothing, not even a default */
export function unlessLocked<A extends unknown[]>(off: boolean, handler: (...args: A) => void): (...args: A) => void {
  return (...args) => {
    if (!off) handler(...args);
  };
}

/** A row's saved files, counted in what the series packs: chapters, volumes, or the bundle's one file */
export function savedText(count: number, packAs: PackAs, t: T): string {
  switch (packAs) {
    case 'volumes':
      return t('library.row.savedVolumes', { count });
    case 'bundle':
      return t('library.row.savedFiles', { count });
    default:
      return t('library.row.saved', { count });
  }
}

/** A reason on its own line starts with a capital, as messages are written mid-sentence; a URL or file name leads as written */
export function capitalised(text: string): string {
  const first = text.split(/\s/, 1)[0];
  if (/[:/.]/.test(first)) return text;

  return text.charAt(0).toUpperCase() + text.slice(1);
}

/** A row's status: what it saved or is doing, and the reason or the end that follows it ('' when none) */
export interface RowStatus {
  head: string;
  rest: string;
}

/** What a row says of its run: its status in words, with a reason or an end after it */
export function rowStatus(row: LibraryRow, packAs: PackAs, t: T): RowStatus {
  switch (row.state) {
    case 'queued':
      return { head: t('library.row.waiting'), rest: '' };
    case 'checking':
      return { head: t('library.row.checking'), rest: '' };
    case 'downloading':
      // the count is known once the run has planned the series; until then it reads as before
      return row.total > 0
        ? { head: t('library.row.downloadingOf', { count: row.total, done: row.done, total: row.total }), rest: '' }
        : { head: t('library.row.downloading'), rest: '' };
    case 'done':
      return { head: savedText(row.saved, packAs, t), rest: '' };
    case 'uptodate':
      return { head: t('library.row.upToDate'), rest: '' };
    case 'failed': {
      const reason = row.reasonMsg !== undefined || row.reason !== '' ? say(t, row.reasonMsg, row.reason) : '';
      // a series that saved files before it failed says both
      return row.saved > 0
        ? { head: savedText(row.saved, packAs, t), rest: reason }
        : { head: t('library.row.failed'), rest: reason };
    }
    case 'cancelled':
      return row.saved > 0
        ? { head: savedText(row.saved, packAs, t), rest: t('library.row.cancelled') }
        : { head: t('library.row.cancelled'), rest: '' };
    default:
      // a state this window doesn't know is shown as Go named it
      return { head: row.state, rest: '' };
  }
}

/** A row's status in one line: the head, then the rest after a dot */
export function rowText(row: LibraryRow, packAs: PackAs, t: T): string {
  const { head, rest } = rowStatus(row, packAs, t);

  return rest === '' ? head : t('library.row.joined', { head, rest });
}

/** The class that colours a row's status: a failure that saved files is a warning, not a danger */
export function rowClass(row: LibraryRow): string {
  return row.state === 'failed' && row.saved > 0 ? 'st-warning' : `st-${row.state}`;
}

/** The summary's headline: each outcome that happened, counted, and the cancel when there was one */
export function headlineOf(s: LibrarySummary, t: T, lang: string): string {
  const counted = [
    s.updated > 0 ? t('library.summary.updated', { count: s.updated }) : '',
    s.upToDate > 0 ? t('library.summary.upToDate', { count: s.upToDate }) : '',
    s.failed > 0 ? t('library.summary.failed', { count: s.failed }) : '',
  ].filter((part) => part !== '');
  // the cancel is capitalised only when it leads the list
  const cancel = counted.length === 0 ? t('library.summary.cancelled') : t('library.summary.cancelledInList');
  const parts = s.cancelled ? [...counted, cancel] : counted;

  return new Intl.ListFormat(lang, { style: 'short', type: 'unit' }).format(parts);
}

/** The summary's tone: failures are a warning when something else was updated, else a danger */
export function libraryTone(s: LibrarySummary): Tone {
  if (s.failed > 0) {
    return s.updated > 0 ? 'warning' : 'danger';
  }
  if (s.cancelled) {
    return 'neutral';
  }

  return s.updated > 0 ? 'success' : 'neutral';
}

/** The summary's sentence: the new files and the folder they went to, or that none were new, then the entries left out */
export function sentenceOf(s: LibrarySummary, t: T, lang: string): string {
  const saved =
    s.saved > 0
      ? t('library.summary.sentence', { count: s.saved, dir: s.dir || '…' })
      : t('library.summary.sentenceNone');
  if (s.leftOut === 0) {
    return saved;
  }

  return joinSentences(saved, t('library.summary.leftOut', { count: s.leftOut }), lang);
}

const MINUTE = 60;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
const AGO_UNITS: Array<[Intl.RelativeTimeFormatUnit, number]> = [
  ['year', 365 * DAY],
  ['month', 30 * DAY],
  ['week', 7 * DAY],
  ['day', DAY],
  ['hour', HOUR],
  ['minute', MINUTE],
];

/** How long ago an RFC 3339 time was, as the language words it ("3 days ago"); "" when it doesn't parse */
export function updatedAgo(updated: string, now: number, lang: string): string {
  const then = Date.parse(updated);
  if (Number.isNaN(then)) {
    return '';
  }
  // a time ahead of this clock (a skewed one, or a file from elsewhere) reads as now, never as the future
  const seconds = Math.min(0, Math.trunc((then - now) / 1000));
  const format = new Intl.RelativeTimeFormat(lang, { numeric: 'auto' });
  for (const [unit, size] of AGO_UNITS) {
    if (Math.abs(seconds) >= size) {
      return format.format(Math.trunc(seconds / size), unit);
    }
  }

  return format.format(0, 'second');
}

/** A file's size in the language's own units ("48.2 MB"); bytes below a kilobyte stay bytes */
export function fileSizeText(bytes: number, lang: string): string {
  const units = [
    ['gigabyte', 1e9],
    ['megabyte', 1e6],
    ['kilobyte', 1e3],
  ] as const;
  for (const [unit, size] of units) {
    if (bytes >= size) {
      return new Intl.NumberFormat(lang, { style: 'unit', unit, unitDisplay: 'short', maximumFractionDigits: 1 }).format(
        bytes / size,
      );
    }
  }

  return new Intl.NumberFormat(lang, { style: 'unit', unit: 'byte', unitDisplay: 'short' }).format(bytes);
}

/** The "updated 3 days ago" of an entry's meta line, or "not updated yet" before the cache has a time */
export function updatedLine(updated: string, now: number, t: T, lang: string): string {
  const when = updatedAgo(updated, now, lang);

  return when === '' ? t('library.entry.notUpdatedYet') : t('library.entry.updated', { when });
}

/**
 * A push's run with each bar kept from the push before, when both are the same run (running, no fewer
 * series done), so a bar never goes back. A run that started again, or a finished one, takes its own numbers.
 */
export function keepProgress(prev: LibraryRun | null, next: LibraryRun): LibraryRun {
  if (prev === null || !prev.running || !next.running || next.done < prev.done) {
    return next;
  }
  const before = new Map(prev.rows.map((row) => [row.id, row.fraction]));

  return {
    ...next,
    fraction: Math.max(prev.fraction, next.fraction),
    rows: next.rows.map((row) => ({ ...row, fraction: Math.max(before.get(row.id) ?? 0, row.fraction) })),
  };
}

/**
 * The language a series added from the Series screen runs with: the loaded one, else the listing's, else
 * the library default. The window doesn't send the listing's language, so it's undefined here.
 */
export function addLanguageOf(loaded: string, listed: string | undefined, defaults: string): string | undefined {
  if (loaded !== '') return loaded;
  if (defaults === '') return '';
  if (listed === undefined) return undefined;

  return listed !== '' ? listed : defaults;
}

/** Whether the library has a series at url in language: the backend refuses a second one, and the window says so before the click */
export function inLibrary(entries: Pick<LibraryEntry, 'url' | 'values'>[], url: string, language: string): boolean {
  return entries.some((e) => e.url === url && e.values.language === language);
}

/** Why an entry's lookup failed, translated when the backend sent its message; '' when it didn't fail */
export function probeReason(entry: Pick<LibraryEntry, 'probeError' | 'probeErrorMsg'>, t: T): string {
  if (entry.probeError === '' && entry.probeErrorMsg === undefined) {
    return '';
  }

  return say(t, entry.probeErrorMsg, entry.probeError);
}

/**
 * The language the Series screen's add is checked under: the one the window's own add ended with for this
 * series, else addLanguageOf's. undefined when the window can't tell, and the URL alone decides.
 */
export function checkedLanguage(
  remembered: { key: string; language: string } | null,
  key: string,
  computed: string | undefined,
): string | undefined {
  return remembered !== null && remembered.key === key ? remembered.language : computed;
}

/** Whether the library holds the series at url, under language; without a language, under the URL alone */
export function seriesInLibrary(
  entries: Pick<LibraryEntry, 'url' | 'values'>[],
  url: string,
  language: string | undefined,
): boolean {
  if (language === undefined) {
    return entries.some((e) => e.url === url);
  }

  return inLibrary(entries, url, language);
}
