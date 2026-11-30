import { describe, expect, it } from 'vitest';
import { createT } from './i18n';
import {
  addedText,
  changesText,
  countsOf,
  failedLastLine,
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
import type { LibraryEntry } from './types';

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
    expect(countsOf(library)).toEqual({ series: 6, own: 2, invalid: 3 });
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
  it('does nothing when the text is the URL it was saved as, spaces aside', () => {
    expect(urlCommit('https://a.example/x', 'https://a.example/x')).toEqual({ do: 'none' });
    expect(urlCommit('https://a.example/x', '  https://a.example/x ')).toEqual({ do: 'none' });
  });

  it('removes the series when the text is cleared', () => {
    expect(urlCommit('https://a.example/x', '')).toEqual({ do: 'remove' });
    expect(urlCommit('https://a.example/x', '   ')).toEqual({ do: 'remove' });
  });

  it('saves a changed URL, trimmed', () => {
    expect(urlCommit('https://a.example/x', ' https://a.example/y ')).toEqual({
      do: 'set',
      url: 'https://a.example/y',
    });
  });

  it('adds a URL typed into the empty box, and nothing for an empty one', () => {
    expect(urlCommit('', 'https://a.example/x')).toEqual({ do: 'set', url: 'https://a.example/x' });
    expect(urlCommit('', '  ')).toEqual({ do: 'none' });
  });
});

describe('splitPaste', () => {
  it('gives each non-empty line, trimmed and in order', () => {
    expect(splitPaste('https://a.example/x\r\n\n  https://b.example/y  \nhttps://c.example/z')).toEqual([
      'https://a.example/x',
      'https://b.example/y',
      'https://c.example/z',
    ]);
  });

  it('gives nothing for a paste of blank lines', () => {
    expect(splitPaste('\n  \r\n')).toEqual([]);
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
  it('say what was added and removed', () => {
    expect(addedText(createT('en'), 'One Piece')).toBe('One Piece added');
    expect(removedText(createT('en'), 'One Piece')).toBe('One Piece removed');
  });
});
