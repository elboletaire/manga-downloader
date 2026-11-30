// The Library view's pure helpers: what a row's meta line names, the head's counts,
// the file's saved state and its path as the file box shows it. The wording goes
// through the translator the caller passes in.

import { say, type T } from './i18n';
import type { Library, LibraryEntry, LibraryInvalid, LibraryNotice, LibraryResult } from './types';

/** What a row's meta line names: the title, the host and the chapters, or the host alone until the cache has a title */
export interface EntryMeta {
  /** undefined until the cache has the series' title */
  title?: string;
  host: string;
  /** undefined when the count isn't known */
  chapters?: number;
}

export function metaOf(entry: LibraryEntry): EntryMeta {
  if (entry.title === '') {
    return { host: entry.host };
  }

  return {
    title: entry.title,
    host: entry.host,
    ...(entry.chapters > 0 && { chapters: entry.chapters }),
  };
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
 * What a URL box does when it's committed. remove only on Enter: leaving a box
 * never deletes a series. restore puts the saved URL back in a box left empty.
 * A window losing focus commits nothing, so the typed text stays in the box.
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
 * Joins two sentences with the full stop between them, without doubling one the first
 * already ends with (a reason can end in a period or a question mark). Japanese uses
 * 「。」 and no space.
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
