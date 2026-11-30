import { describe, expect, it, vi } from 'vitest';
import { createT } from './i18n';
import {
  keepOpen,
  joinSentences,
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
  invalidReason,
  metaOf,
  removedText,
  seriesName,
  shortPath,
  splitPaste,
  urlCommit,
} from './library';
import { createMockApi } from './mock';
import type { Library, LibraryEntry } from './types';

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
