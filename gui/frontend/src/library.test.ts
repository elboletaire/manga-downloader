import { describe, expect, it, vi } from 'vitest';
import { createT } from './i18n';
import {
  addLanguageOf,
  capitalised,
  fileSizeText,
  checkedLanguage,
  inLibrary,
  seriesInLibrary,
  keepOpen,
  probeReason,
  joinSentences,
  rowClass,
  lockedAttrs,
  unlessLocked,
  addPasted,
  addedText,
  changesText,
  countsOf,
  failedLastLine,
  focusAfter,
  fileStateLabel,
  fileStateOf,
  headlineOf,
  invalidReason,
  keepProgress,
  libraryTone,
  metaOf,
  removedText,
  rowText,
  savedText,
  seriesName,
  sentenceOf,
  shortPath,
  splitPaste,
  updatedAgo,
  updatedLine,
  urlCommit,
} from './library';
import { createMockApi } from './mock';
import type { Library, LibraryEntry, LibraryRow, LibraryRun, LibrarySummary } from './types';

const en = createT('en');
const es = createT('es');

async function entries(scenario: 'library' | 'library-invalid' | 'library-changed'): Promise<LibraryEntry[]> {
  return (await createMockApi(scenario).library()).entries;
}

describe('metaOf', () => {
  it('names the title, the host and the chapters of a series the cache knows', async () => {
    const [onePiece] = await entries('library');
    expect(metaOf(onePiece)).toEqual({
      title: 'One Piece',
      host: 'mangaplus.shueisha.co.jp',
      chapters: 1134,
    });
  });

  it('gives the host alone until the cache has a title, with no chapter count', async () => {
    const [, untitled] = await entries('library-invalid');
    expect(metaOf({ ...untitled, title: '', chapters: 0 })).toEqual({ host: untitled.host });
  });

  it('leaves the chapter count out while it is unknown', async () => {
    const [onePiece] = await entries('library');
    expect(metaOf({ ...onePiece, chapters: 0 })).toEqual({
      title: 'One Piece',
      host: 'mangaplus.shueisha.co.jp',
    });
  });

  it('names the files and the latest chapter once an update has opened, in place of the count', async () => {
    const blackClover = (await entries('library')).find((e) => e.title === 'Black Clover')!;
    expect(metaOf(blackClover)).toEqual({
      title: 'Black Clover',
      host: 'tcbonepiecechapters.com',
      files: 373,
      latest: 381,
    });
  });

  it('leaves the latest chapter out when the last listing had none', async () => {
    const blackClover = (await entries('library')).find((e) => e.title === 'Black Clover')!;
    expect(metaOf({ ...blackClover, latest: 0 })).toEqual({
      title: 'Black Clover',
      host: 'tcbonepiecechapters.com',
      files: 373,
    });
  });

  it('keeps the listing count until an update has opened, whatever its result', async () => {
    const blackClover = (await entries('library')).find((e) => e.title === 'Black Clover')!;
    expect(metaOf({ ...blackClover, files: null })).toEqual({
      title: 'Black Clover',
      host: 'tcbonepiecechapters.com',
      chapters: 381,
    });
  });
});

describe('countsOf', () => {
  it('counts the series, those with own options, and those that can not be updated', async () => {
    const library = await createMockApi('library-invalid').library();
    expect(countsOf(library)).toEqual({ series: 7, own: 2, invalid: 4 });
  });

  it('counts nothing for an empty library', () => {
    expect(countsOf({ entries: [] })).toEqual({ series: 0, own: 0, invalid: 0 });
  });
});

describe('fileStateOf and its label', () => {
  it('is saved when the file exists and reads', () => {
    expect(fileStateOf({ error: null, exists: true })).toBe('saved');
    expect(fileStateLabel('saved', en)).toBe('Saved');
  });

  it('is not created when there is no file yet', () => {
    expect(fileStateOf({ error: null, exists: false })).toBe('new');
    expect(fileStateLabel('new', en)).toBe('Not created yet');
  });

  it("can't be read when the file has an error, whether or not it exists", () => {
    expect(fileStateOf({ error: { line: 9, reason: 'bad' }, exists: true })).toBe('bad');
    expect(fileStateLabel('bad', en)).toBe("Can't be read");
  });

  it('translates its labels', () => {
    expect(fileStateLabel('saved', es)).toBe('Guardado');
  });
});

describe('shortPath', () => {
  it('shows the home folder as ~ on macOS, Linux and Windows', () => {
    expect(shortPath('/Users/reader/Library/Application Support/manga-downloader/series.yaml')).toBe(
      '~/Library/Application Support/manga-downloader/series.yaml',
    );
    expect(shortPath('/home/reader/.config/series.yaml')).toBe('~/.config/series.yaml');
    expect(shortPath('C:\\Users\\reader\\AppData\\series.yaml')).toBe('~\\AppData\\series.yaml');
  });

  it('keeps the whole of a long path, so the end with the file name stays', () => {
    const deep = '/home/reader/manga/library/with/a/very/long/folder/structure/series.yaml';
    expect(shortPath(deep)).toBe('~/manga/library/with/a/very/long/folder/structure/series.yaml');
  });

  it('leaves other paths as they are', () => {
    expect(shortPath('/srv/manga/series.yaml')).toBe('/srv/manga/series.yaml');
    expect(shortPath('/home/reader')).toBe('~');
    expect(shortPath('/Users/readers-other/series.yaml')).toBe('~/series.yaml');
    expect(shortPath('')).toBe('');
  });
});

describe('invalidReason', () => {
  it('translates the message the backend sent', async () => {
    const [, notURL] = await entries('library-invalid');
    expect(notURL.invalid).not.toBeNull();
    expect(invalidReason(notURL.invalid!, en)).toBe('Not a URL: it must start with http:// or https://');
    expect(invalidReason(notURL.invalid!, es)).toBe('No es una URL: debe empezar por http:// o https://');
  });

  it('shows the resolver reason as it is when the backend sent no message', async () => {
    const [, , home] = await entries('library-invalid');
    expect(invalidReason(home.invalid!, es)).toBe("That's the site's home page. Paste the URL of one series.");
  });
});

describe('failedLastLine', () => {
  it('says nothing when the last update did not fail, or there is none', () => {
    expect(failedLastLine(null, en)).toBe('');
    expect(failedLastLine({ result: 'done', saved: 2, failed: 0, error: '' }, en)).toBe('');
  });

  it('names the error of a failed last update', () => {
    expect(failedLastLine({ result: 'failed', saved: 0, failed: 1, error: 'site asked for a check' }, en)).toBe(
      'Failed last time: site asked for a check',
    );
    expect(failedLastLine({ result: 'failed', saved: 0, failed: 1, error: 'site asked for a check' }, es)).toBe(
      'Falló la última vez: site asked for a check',
    );
  });

  it('says it failed when there is no error text', () => {
    expect(failedLastLine({ result: 'failed', saved: 0, failed: 1, error: '' }, en)).toBe('Failed last time');
  });
});

describe('changesText', () => {
  it('names each kind of change, in a list', () => {
    expect(changesText({ added: 1, changed: 1, removed: 0 }, en, 'en')).toBe('1 series added and 1 changed');
    expect(changesText({ added: 0, changed: 2, removed: 1 }, en, 'en')).toBe('2 changed and 1 removed');
  });

  it('is empty when nothing changed', () => {
    expect(changesText({ added: 0, changed: 0, removed: 0 }, en, 'en')).toBe('');
  });
});

describe('urlCommit', () => {
  const SAVED = 'https://a.example/x';
  const TYPED = 'https://a.example/y';

  // every trigger against unchanged, changed, empty and spaced-only text
  it.each([
    ['enter', SAVED, { do: 'none', restore: false }],
    ['enter', '  ', { do: 'remove' }],
    ['enter', TYPED, { do: 'set', url: TYPED }],
    ['blur', SAVED, { do: 'none', restore: false }],
    ['blur', '  ', { do: 'none', restore: true }],
    ['blur', TYPED, { do: 'set', url: TYPED }],
    ['window', SAVED, { do: 'none', restore: false }],
    ['window', '  ', { do: 'none', restore: false }],
    ['window', TYPED, { do: 'none', restore: false }],
  ] as const)('on %s with %j does the right thing', (trigger, typed, expected) => {
    expect(urlCommit(SAVED, typed, trigger)).toEqual(expected);
  });

  it('never removes a series on a blur: leaving an empty box puts the saved URL back', () => {
    expect(urlCommit(SAVED, '', 'blur')).toEqual({ do: 'none', restore: true });
  });

  it('commits nothing when the window lost focus, so the typed text stays in the box', () => {
    expect(urlCommit(SAVED, '', 'window')).toEqual({ do: 'none', restore: false });
    expect(urlCommit('', 'https://a.example/half', 'window')).toEqual({ do: 'none', restore: false });
  });

  it('adds a URL typed into the empty box on Enter or a blur, and nothing for an empty one', () => {
    expect(urlCommit('', 'https://a.example/x', 'enter')).toEqual({ do: 'set', url: 'https://a.example/x' });
    expect(urlCommit('', 'https://a.example/x', 'blur')).toEqual({ do: 'set', url: 'https://a.example/x' });
    expect(urlCommit('', '  ', 'enter')).toEqual({ do: 'none', restore: false });
  });
});

describe('splitPaste', () => {
  it('gives each non-blank line, trimmed, with its number in the paste', () => {
    expect(splitPaste('https://a.example/x\r\n\n  https://b.example/y  \nhttps://c.example/z')).toEqual([
      { line: 1, url: 'https://a.example/x' },
      { line: 3, url: 'https://b.example/y' },
      { line: 4, url: 'https://c.example/z' },
    ]);
  });

  it('gives nothing for a paste of blank lines', () => {
    expect(splitPaste('\n  \r\n')).toEqual([]);
  });
});

describe('addPasted', () => {
  const lines = splitPaste('https://a.example/1\n\nhttps://b.example/2\nhttps://dup.example/3\nhttps://c.example/4');

  /** A library with the given series, as the backend returns it after an add */
  const libraryWith = (count: number) =>
    ({
      entries: Array.from({ length: count }, (_, i) => ({ title: '', host: `h${i}.example`, url: `https://h${i}.example` })),
    }) as unknown as Library;

  it('adds every line in order when none is refused, counting the adds', async () => {
    const seen: string[] = [];
    const run = await addPasted(lines.slice(0, 2), async (url) => {
      seen.push(url);
      return libraryWith(seen.length);
    }, () => 'refused');
    expect(seen).toEqual(['https://a.example/1', 'https://b.example/2']);
    expect(run).toEqual({ added: 2, name: 'h1.example', refusal: null });
  });

  it('stops at the first refusal, names its line in the paste, and counts the lines after it', async () => {
    const run = await addPasted(lines, async (url) => {
      if (url.includes('dup')) throw new Error('is already in the library');
      return libraryWith(1);
    }, (e) => (e as Error).message);
    expect(run.added).toBe(2);
    expect(run.refusal).toEqual({
      line: 4,
      url: 'https://dup.example/3',
      reason: 'is already in the library',
      after: 1,
    });
  });

  it('calls no later line once one is refused', async () => {
    const add = vi.fn(async () => {
      throw new Error('no');
    });
    const run = await addPasted(lines, add, () => 'no');
    expect(add).toHaveBeenCalledTimes(1);
    expect(run.refusal?.after).toBe(lines.length - 1);
    expect(run.added).toBe(0);
  });
});

describe('focusAfter', () => {
  it('puts focus in the add box after an add or a removal', () => {
    expect(focusAfter({ kind: 'add' })).toBe('add');
    expect(focusAfter({ kind: 'remove' })).toBe('add');
  });

  it("puts focus on a moved row's handle, and leaves it where it is after an edit", () => {
    expect(focusAfter({ kind: 'move', id: 4 })).toBe(4);
    expect(focusAfter({ kind: 'url', id: 4 })).toBeNull();
  });
});

describe('seriesName', () => {
  it('names a series by its title, then its host, then its URL', () => {
    expect(seriesName({ title: 'One Piece', host: 'a.example', url: 'https://a.example/x' })).toBe('One Piece');
    expect(seriesName({ title: '', host: 'a.example', url: 'https://a.example/x' })).toBe('a.example');
    expect(seriesName({ title: '', host: '', url: 'one piece' })).toBe('one piece');
  });
});

describe('the live region texts', () => {
  it('say what was added and removed, and how many when several were added', () => {
    expect(addedText(createT('en'), 'One Piece', 1)).toBe('One Piece added');
    expect(addedText(createT('en'), 'One Piece', 2)).toBe('2 series added');
    expect(removedText(createT('en'), 'One Piece')).toBe('One Piece removed');
  });
});

describe('joinSentences', () => {
  it('puts a period and a space between two sentences', () => {
    expect(joinSentences('Line 2 was not added: it is already in the library', '2 lines after it were not added either.', 'en')).toBe(
      'Line 2 was not added: it is already in the library. 2 lines after it were not added either.',
    );
  });

  it('does not double a stop the first sentence already ends with', () => {
    expect(joinSentences('Line 2 was not added: no good.', 'Next.', 'es')).toBe('Line 2 was not added: no good. Next.');
    expect(joinSentences('Why?', 'Next.', 'ca')).toBe('Why? Next.');
    expect(joinSentences('理由。', '次。', 'ja')).toBe('理由。次。');
  });

  it('uses the Japanese full stop and no space', () => {
    expect(joinSentences('2 行目は追加されませんでした: 重複', '後の 1 行も追加されませんでした。', 'ja')).toBe(
      '2 行目は追加されませんでした: 重複。後の 1 行も追加されませんでした。',
    );
  });
});

describe('the lock on a control', () => {
  it('marks a locked control aria-disabled, and an unlocked one with nothing', () => {
    expect(lockedAttrs(true)).toEqual({ 'aria-disabled': true });
    expect(lockedAttrs(false)['aria-disabled']).toBeUndefined();
  });

  it('runs the handler only while unlocked', () => {
    const handler = vi.fn();
    unlessLocked(true, handler)('x');
    expect(handler).not.toHaveBeenCalled();
    unlessLocked(false, handler)('x');
    expect(handler).toHaveBeenCalledExactlyOnceWith('x');
  });
});

describe('the open own-options panels', () => {
  it('keeps the open ids the library still holds, in their order', () => {
    expect(keepOpen([3, 1], [{ id: 1 }, { id: 2 }, { id: 3 }])).toEqual([3, 1]);
  });

  it('drops an id the library no longer holds, so a reused id stays closed', () => {
    expect(keepOpen([2, 5], [{ id: 1 }, { id: 2 }])).toEqual([2]);
    expect(keepOpen([5], [{ id: 1 }])).toEqual([]);
  });
});

function row(over: Partial<LibraryRow>): LibraryRow {
  return {
    id: 1,
    title: 'Berserk',
    state: 'queued',
    saved: 0,
    failed: 0,
    existing: 0,
    locked: 0,
    fraction: 0,
    done: 0,
    total: 0,
    reason: '',
    needsPerson: false,
    ...over,
  };
}

describe('the row text of an update', () => {
  it('starts a reason that stands alone with a capital', () => {
    expect(capitalised('needs a person to pass a check')).toBe('Needs a person to pass a check');
    expect(capitalised('')).toBe('');
  });

  it('leaves a reason as written when its first word is a URL or a file name', () => {
    expect(capitalised("series.cache.json couldn't be saved")).toBe("series.cache.json couldn't be saved");
    expect(capitalised('https://example.com/series is not supported')).toBe('https://example.com/series is not supported');
    expect(capitalised('toonily.com asked for a check')).toBe('toonily.com asked for a check');
    expect(capitalised('a/b is not supported')).toBe('a/b is not supported');
  });

  it('passes Japanese, a leading quote and a leading digit through', () => {
    expect(capitalised('閉じる')).toBe('閉じる');
    expect(capitalised('"quoted" reason')).toBe('"quoted" reason');
    expect(capitalised('3 chapters failed')).toBe('3 chapters failed');
  });

  it('groups the digits of a count in the language', () => {
    expect(savedText(1134, 'chapters', en)).toBe('Saved 1,134 chapters');
    // Spanish leaves four digits ungrouped, so its grouping shows from five
    expect(savedText(12345, 'chapters', es)).toContain('12.345');
  });

  it('says a queued row waits, and a checking one checks', () => {
    expect(rowText(row({ state: 'queued' }), 'chapters', en)).toBe('Waiting');
    expect(rowText(row({ state: 'checking' }), 'chapters', en)).toBe('Checking…');
  });

  it('says a downloading row is downloading until the run has planned its chapters', () => {
    expect(rowText(row({ state: 'downloading', saved: 2 }), 'chapters', en)).toBe('Downloading…');
  });

  it('counts the chapters of a downloading row once planned, in the singular and the plural', () => {
    expect(rowText(row({ state: 'downloading', done: 12, total: 40 }), 'chapters', en)).toBe(
      'Downloading · 12 of 40 chapters',
    );
    expect(rowText(row({ state: 'downloading', done: 0, total: 1 }), 'chapters', en)).toBe(
      'Downloading · 0 of 1 chapter',
    );
  });

  it('says what a series saved before it failed or was cancelled, and why', () => {
    expect(rowText(row({ state: 'failed', saved: 3, reason: '1 chapter failed' }), 'chapters', en)).toBe(
      'Saved 3 chapters · 1 chapter failed',
    );
    expect(rowText(row({ state: 'cancelled', saved: 2 }), 'chapters', en)).toBe('Saved 2 chapters · Cancelled');
    expect(rowClass(row({ state: 'failed', saved: 3 }))).toBe('st-warning');
    expect(rowClass(row({ state: 'failed' }))).toBe('st-failed');
  });

  it('shows a state Go sends that the window does not know as Go named it', () => {
    expect(rowText(row({ state: 'partial' as LibraryRow['state'] }), 'chapters', en)).toBe('partial');
  });

  it('counts a saved row in chapters, volumes or files, as its series packs', () => {
    expect(rowText(row({ state: 'done', saved: 2 }), 'chapters', en)).toBe('Saved 2 chapters');
    expect(rowText(row({ state: 'done', saved: 1 }), 'volumes', en)).toBe('Saved 1 volume');
    expect(rowText(row({ state: 'done', saved: 3 }), 'bundle', en)).toBe('Saved 3 files');
    expect(savedText(1, 'parts', en)).toBe('Saved 1 chapter');
  });

  it('says a series that had nothing new is up to date, and a cancelled one cancelled', () => {
    expect(rowText(row({ state: 'uptodate' }), 'chapters', en)).toBe('Up to date');
    expect(rowText(row({ state: 'cancelled' }), 'chapters', en)).toBe('Cancelled');
  });

  it('gives a failed row its reason in English when Go sent no key for it', () => {
    expect(rowText(row({ state: 'failed', reason: '2 chapters failed' }), 'chapters', en)).toBe(
      'Failed · 2 chapters failed',
    );
    expect(rowText(row({ state: 'failed' }), 'chapters', en)).toBe('Failed');
  });

  it('translates a failed row by the reason key Go sent', () => {
    const reasonMsg = { key: 'library.reason.needsPerson', text: 'needs a person' };
    expect(rowText(row({ state: 'failed', reason: reasonMsg.text, reasonMsg }), 'chapters', en)).toBe(
      `Failed · ${en('library.reason.needsPerson')}`,
    );
  });
});

describe('the summary of an update', () => {
  const summary = (over: Partial<LibrarySummary>): LibrarySummary => ({
    cancelled: false,
    updated: 0,
    upToDate: 0,
    failed: 0,
    saved: 0,
    leftOut: 0,
    dir: '/Manga',
    failures: [],
    failedIDs: [],
    ...over,
  });

  it('groups the digits of each count in the headline', () => {
    expect(headlineOf(summary({ updated: 1134 }), en, 'en')).toBe('1,134 updated');
  });

  it('counts each outcome in the headline', () => {
    const s = summary({ updated: 3, upToDate: 2, failed: 1, saved: 6 });
    expect(headlineOf(s, en, 'en')).toBe('3 updated, 2 up to date, 1 failed');
  });

  it('adds the cancel to the headline, and leaves out the outcomes that did not happen', () => {
    expect(headlineOf(summary({ updated: 1, cancelled: true }), en, 'en')).toBe('1 updated, cancelled');
    expect(headlineOf(summary({ cancelled: true }), en, 'en')).toBe('Cancelled');
    expect(headlineOf(summary({ upToDate: 1, updated: 1, cancelled: true }), en, 'en')).toBe(
      '1 updated, 1 up to date, cancelled',
    );
  });

  it('warns when something failed beside what was updated, and is a danger when nothing was', () => {
    expect(libraryTone(summary({ updated: 3, failed: 1 }))).toBe('warning');
    expect(libraryTone(summary({ upToDate: 2, failed: 1 }))).toBe('danger');
    expect(libraryTone(summary({ updated: 2 }))).toBe('success');
    expect(libraryTone(summary({ cancelled: true }))).toBe('neutral');
  });

  it('says how many new files went where, and that none were new otherwise', () => {
    expect(sentenceOf(summary({ saved: 6 }), en, 'en')).toBe('Saved 6 new files to /Manga.');
    expect(sentenceOf(summary({ saved: 1 }), en, 'en')).toBe('Saved 1 new file to /Manga.');
    expect(sentenceOf(summary({}), en, 'en')).toBe('No new files were saved.');
  });

  it('says how many entries were left out, after the sentence', () => {
    expect(sentenceOf(summary({ saved: 6, leftOut: 2 }), en, 'en')).toBe(
      'Saved 6 new files to /Manga. 2 entries had a problem and were left out.',
    );
  });

  it('says the left-out entries in the past tense, not the dock\'s future clause, in any language', () => {
    for (const lang of ['en', 'es', 'ca', 'ja'] as const) {
      const t = createT(lang);
      const text = sentenceOf(summary({ saved: 1, leftOut: 2 }), t, lang);
      expect(text).toContain(t('library.summary.leftOut', { count: 2 }));
      expect(text).not.toContain(t('library.dock.whyLeftOut', { count: 2 }));
    }
    expect(createT('en')('library.summary.leftOut', { count: 1 })).toBe('1 entry had a problem and was left out.');
  });
});

describe('how long ago an entry was updated', () => {
  const now = Date.parse('2026-11-30T12:00:00Z');
  const DAY = 24 * 60 * 60 * 1000;

  it('says the days, in the language', () => {
    const threeDaysAgo = new Date(now - 3 * DAY).toISOString();
    expect(updatedAgo(threeDaysAgo, now, 'en')).toBe('3 days ago');
    expect(updatedAgo(new Date(now - DAY).toISOString(), now, 'en')).toBe('yesterday');
    expect(updatedAgo(new Date(now - 2 * 60 * 60 * 1000).toISOString(), now, 'en')).toBe('2 hours ago');
    expect(updatedAgo(new Date(now - 3 * DAY).toISOString(), now, 'es')).toBe('hace 3 días');
  });

  it('never reads as in the future: a time ahead of this clock is now', () => {
    expect(updatedAgo(new Date(now + 5 * 60 * 1000).toISOString(), now, 'en')).toBe('now');
  });

  it('is empty for a time that does not parse', () => {
    expect(updatedAgo('', now, 'en')).toBe('');
  });

  it('reads "updated …", or "not updated yet" before the cache has a time', () => {
    expect(updatedLine(new Date(now - 3 * DAY).toISOString(), now, en, 'en')).toBe('updated 3 days ago');
    expect(updatedLine('', now, en, 'en')).toBe('not updated yet');
  });
});

describe('the progress of an update', () => {
  const run = (over: Partial<LibraryRun>, rows: LibraryRow[]): LibraryRun => ({
    running: true,
    cancelling: false,
    attended: false,
    done: 0,
    total: rows.length,
    fraction: 0,
    rows,
    summary: null,
    ...over,
  });

  it('never goes back within a run', () => {
    const before = run({ fraction: 0.5 }, [row({ id: 1, state: 'downloading', fraction: 0.5 })]);
    const later = run({ fraction: 0.2 }, [row({ id: 1, state: 'downloading', fraction: 0.2 })]);
    const kept = keepProgress(before, later);
    expect(kept.rows[0].fraction).toBe(0.5);
    expect(kept.fraction).toBe(0.5);
  });

  it('takes the new numbers once it moves on', () => {
    const before = run({ fraction: 0.5 }, [row({ id: 1, state: 'downloading', fraction: 0.5 })]);
    const later = run({ fraction: 0.9 }, [row({ id: 1, state: 'done', fraction: 1 })]);
    expect(keepProgress(before, later).rows[0].fraction).toBe(1);
  });

  it('takes the numbers of a run that started again, or one that ended', () => {
    const ended = run({ running: false, done: 6, fraction: 1 }, [row({ id: 1, state: 'done', fraction: 1 })]);
    const next = run({ done: 0, fraction: 0 }, [row({ id: 1, state: 'queued', fraction: 0 })]);
    expect(keepProgress(ended, next).rows[0].fraction).toBe(0);
    expect(keepProgress(null, next)).toBe(next);
  });
});

describe('the update rows of the mock library', () => {
  it('shows a row for each series a finished update planned, and none before one', async () => {
    const api = createMockApi('library-finished');
    const finished = await api.libraryRun();
    expect(finished.rows).toHaveLength(6);
    expect(finished.running).toBe(false);
    const idle = await createMockApi('library').libraryRun();
    expect(idle.rows).toEqual([]);
  });
});

describe('addLanguageOf', () => {
  it('takes the loaded language', () => {
    expect(addLanguageOf('es', undefined, 'en')).toBe('es');
  });

  it('takes no language when none is loaded and the default has none', () => {
    expect(addLanguageOf('', undefined, '')).toBe('');
  });

  it("takes the listing's language under a default when none is loaded, or the default when the listing names none", () => {
    expect(addLanguageOf('', 'fr', 'en')).toBe('fr');
    expect(addLanguageOf('', '', 'en')).toBe('en');
  });

  it("is unknown when the listing's language is needed and the window doesn't have it", () => {
    expect(addLanguageOf('', undefined, 'en')).toBeUndefined();
  });
});

describe('inLibrary', () => {
  const entries = [
    { url: 'https://a.test/x', values: { language: 'en' } },
    { url: 'https://a.test/y', values: { language: '' } },
  ] as Parameters<typeof inLibrary>[0];

  it('finds a URL under the same language only', () => {
    expect(inLibrary(entries, 'https://a.test/x', 'en')).toBe(true);
    expect(inLibrary(entries, 'https://a.test/x', 'es')).toBe(false);
    expect(inLibrary(entries, 'https://a.test/z', 'en')).toBe(false);
    expect(inLibrary(entries, 'https://a.test/y', '')).toBe(true);
  });
});

describe('probeReason', () => {
  it('is empty when the lookup did not fail', () => {
    expect(probeReason({ probeError: '', probeErrorMsg: undefined }, createT('en'))).toBe('');
  });

  it('translates the message when the backend sent one', () => {
    const msg = { key: 'library.reason.notRecognised', text: 'site not recognised' };
    expect(probeReason({ probeError: msg.text, probeErrorMsg: msg }, createT('es'))).toBe(createT('es')(msg.key));
  });

  it('shows the text as it is when there is no message', () => {
    expect(probeReason({ probeError: 'boom', probeErrorMsg: undefined }, createT('en'))).toBe('boom');
  });
});

describe('checkedLanguage and seriesInLibrary', () => {
  const entries = [
    { url: 'https://a.test/x', values: { language: 'en' } },
  ] as Parameters<typeof seriesInLibrary>[0];

  it('checks under the language the window last added the series with, for that series only', () => {
    expect(checkedLanguage({ key: 'k', language: 'es' }, 'k', 'en')).toBe('es');
    expect(checkedLanguage({ key: 'other', language: 'es' }, 'k', 'en')).toBe('en');
    expect(checkedLanguage(null, 'k', undefined)).toBeUndefined();
  });

  it('decides from the library: under the language, or under the URL alone when the language is unknown', () => {
    expect(seriesInLibrary(entries, 'https://a.test/x', 'en')).toBe(true);
    expect(seriesInLibrary(entries, 'https://a.test/x', 'fr')).toBe(false);
    expect(seriesInLibrary(entries, 'https://a.test/x', undefined)).toBe(true);
    expect(seriesInLibrary([], 'https://a.test/x', undefined)).toBe(false);
  });
});

describe("a file's size", () => {
  it('is in the language units, one decimal at most', () => {
    expect(fileSizeText(48_213_504, 'en')).toBe('48.2 MB');
    expect(fileSizeText(2_000, 'en')).toBe('2 kB');
    expect(fileSizeText(1_500_000_000, 'en')).toBe('1.5 GB');
  });

  it('keeps bytes below a kilobyte in bytes', () => {
    expect(fileSizeText(0, 'en')).toBe('0 byte');
    expect(fileSizeText(999, 'en')).toBe('999 byte');
  });
});
