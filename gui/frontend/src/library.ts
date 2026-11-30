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

/** What committing a URL box does: nothing, remove the series, or save this URL (trimmed) */
export type UrlCommit = { do: 'none' } | { do: 'remove' } | { do: 'set'; url: string };

/** A box's text against the URL it was saved as: unchanged does nothing, empty removes, anything else is saved */
export function urlCommit(saved: string, typed: string): UrlCommit {
  const url = typed.trim();
  if (url === saved.trim()) {
    return { do: 'none' };
  }

  return url === '' ? { do: 'remove' } : { do: 'set', url };
}

/** The non-empty lines of a paste, trimmed, in order */
export function splitPaste(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line !== '');
}

/** A series' name for the words around it: its title, else its host, else its URL */
export function seriesName(entry: Pick<LibraryEntry, 'title' | 'host' | 'url'>): string {
  return entry.title || entry.host || entry.url;
}

/** What the live region says after a series is added */
export function addedText(t: T, name: string): string {
  return t('library.live.added', { name });
}

/** What the live region says after a series is removed */
export function removedText(t: T, name: string): string {
  return t('library.live.removed', { name });
}
