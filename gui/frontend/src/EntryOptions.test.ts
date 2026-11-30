import { createElement, type ReactElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { EntryOptions } from './EntryOptions';
import { FilesList, type EntryFiles } from './FilesOnDisk';
import { createT } from './i18n';
import { I18nProvider } from './i18n/react';
import { createMockApi } from './mock';
import type { EntryWrites } from './useLibrary';
import type { Library, LibraryEntry, LibraryFiles, LibraryKey } from './types';

const en = createT('en');
const noop = () => undefined;
const never = () => Promise.reject(new Error('the render takes no change'));
const writes: EntryWrites = { setOption: never, clearOption: never, clearOptions: never };
// the Files on disk section's calls: the render takes no part in them (it reads them on opening)
const files = createMockApi('library-options');

async function fixture(): Promise<{ library: Library; keys: LibraryKey[] }> {
  const api = createMockApi('library-options');
  return { library: await api.library(), keys: await api.libraryKeys() };
}

function titled(library: Library, title: string): LibraryEntry {
  const entry = library.entries.find((e) => e.title === title);
  if (entry === undefined) throw new Error(`no series titled ${title}`);

  return entry;
}

function panel(
  library: Library,
  keys: LibraryKey[],
  entry: LibraryEntry,
  updating = false,
  writing = false,
  api: EntryFiles = files,
): string {
  const element: ReactElement = createElement(EntryOptions, { library, entry, keys, updating, writing, writes, files: api, onError: noop });
  return renderToStaticMarkup(
    createElement(I18nProvider, { pref: 'en', persist: async () => {}, systemLanguages: ['en-US'] }, element),
  );
}

/** The count of a class in the markup */
function count(markup: string, className: string): number {
  return markup.split(`class="${className}"`).length - 1;
}

describe('the own options panel', () => {
  it('tags what the series sets, and shows the library default for the rest', async () => {
    const { library, keys } = await fixture();
    const markup = panel(library, keys, titled(library, 'Berserk'));
    // Berserk sets format, pack as and its ranges
    expect(count(markup, 'own-tag')).toBe(3);
    expect(markup).toContain(en('library.own.setHere'));
    expect(markup).toContain(en('library.own.libraryDefault'));
  });

  it('gives each option its own reset, named with what it goes back to', async () => {
    const { library, keys } = await fixture();
    const markup = panel(library, keys, titled(library, 'Berserk'));
    expect(count(markup, 'btn ghost small icon-only reset')).toBe(3);
    expect(markup).toContain(en('library.own.reset', { name: en('options.format.label'), value: 'PDF' }));
  });

  it('offers no browser switch: the library refuses it on a series', async () => {
    const { library, keys } = await fixture();
    const markup = panel(library, keys, titled(library, 'Berserk'));
    expect(markup).not.toContain('browser-visible');
    expect(markup).not.toContain(en('options.browser.label'));
  });

  it('shows the retries as the series\' own, with a reset that names the default', async () => {
    const { library, keys } = await fixture();
    const markup = panel(library, keys, titled(library, 'Omniscient Reader'));
    expect(markup).toContain('data-field="retry"');
    expect(count(markup, 'btn ghost small icon-only reset')).toBe(1);
    expect(markup).toContain(en('library.own.reset', { name: en('options.retry.label'), value: '1' }));
    expect(markup).not.toContain('also-set');
  });

  it('shows the retries and the concurrency with the Options limits, and no reset while the series sets none', async () => {
    const { library, keys } = await fixture();
    const markup = panel(library, keys, titled(library, 'Berserk'));
    expect(markup).toContain('data-field="concurrency"');
    expect(markup).toContain('data-field="concurrencyPages"');
    expect(markup).toContain(`placeholder="5"`);
    expect(markup).toContain(`placeholder="10"`);
    expect(markup).toContain(`placeholder="1"`);
  });

  it('turns Reset all off while the series sets nothing, and keeps its focus', async () => {
    const api = createMockApi('library-options');
    const { library, keys } = await fixture();
    const cleared = await api.clearLibraryOptions(titled(library, 'Omniscient Reader').id);
    const none = panel(cleared, keys, titled(cleared, 'Omniscient Reader'));
    expect(none).toMatch(new RegExp(`aria-disabled="true"[^>]*>${en('library.own.resetAll')}<`));
    const some = panel(library, keys, titled(library, 'Berserk'));
    expect(some).not.toMatch(new RegExp(`aria-disabled="true"[^>]*>${en('library.own.resetAll')}<`));
  });

  it('locks the panel while the library updates, with aria-disabled and never disabled on a text box', async () => {
    const { library, keys } = await fixture();
    const markup = panel(library, keys, titled(library, 'Berserk'), true);
    expect(markup).toContain('aria-disabled="true"');
    expect(markup).not.toMatch(/<input class="input[^"]*"[^>]*\sdisabled/);
  });

  it('locks the panel silently until the keys have loaded', async () => {
    const { library } = await fixture();
    const markup = panel(library, [], titled(library, 'Berserk'));
    expect(markup).toContain('aria-disabled="true"');
    expect(markup).not.toContain('class="locked-note"');
  });

  it('shows the Volumes box only while the series packs volumes', async () => {
    const { library, keys } = await fixture();
    expect(panel(library, keys, titled(library, 'Berserk'))).toContain('data-field="volumes"');
    // Nano Machine sets its pack as to chapters, which hides the box
    expect(panel(library, keys, titled(library, 'Nano Machine'))).not.toContain('data-field="volumes"');
  });

  it('tags the Volumes box as this series only when the series packs its own spec', async () => {
    const api = createMockApi('library-options');
    const { keys } = await fixture();
    const library = await api.setLibraryOption(titled(await api.library(), 'One Piece').id, 'volumes', 'auto');
    const markup = panel(library, keys, titled(library, 'One Piece'));
    expect(markup).toContain(en('library.own.thisSeriesOnly'));
    expect(markup).toContain('<code>1-7/8-16</code>');
  });

  it("shows the library's ranges as the Volumes box placeholder when the series inherits them", async () => {
    const api = createMockApi('library-options');
    const { keys } = await fixture();
    const library = await api.setLibraryDefault('volumes', '1-7/8-16');
    const omniscient = titled(library, 'Omniscient Reader');
    const markup = panel(library, keys, omniscient);
    // inherited ranges are the placeholder, as every inherited text field shows its default
    expect(markup).toContain('placeholder="1-7/8-16"');
    expect(markup).not.toContain('value="1-7/8-16"');
    expect(markup).toContain(en('library.own.libraryDefault'));
  });

  it('shows the library default as the placeholder of a text option', async () => {
    const { library, keys } = await fixture();
    expect(panel(library, keys, titled(library, 'One Piece'))).toContain('placeholder="en"');
  });

  it('opens the Advanced part with a count when the series sets one of its options', async () => {
    const api = createMockApi('library-options');
    const { keys } = await fixture();
    const library = await api.setLibraryOption(titled(await api.library(), 'Omniscient Reader').id, 'compress', 'true');
    const markup = panel(library, keys, titled(library, 'Omniscient Reader'));
    expect(markup).toContain(`<details class="advanced own-adv" open=""`);
    expect(markup).toContain(en('library.own.advancedSet', { count: 2 }));
  });

  it('reads the Advanced heading as one line: its name, then the count', async () => {
    const api = createMockApi('library-options');
    const { keys } = await fixture();
    const library = await api.setLibraryOption(titled(await api.library(), 'Omniscient Reader').id, 'compress', 'true');
    const markup = panel(library, keys, titled(library, 'Omniscient Reader'));
    expect(markup).toContain(`<h3>${en('options.advanced.title')} · ${en('library.own.advancedSet', { count: 2 })}</h3>`);
  });

  it('names the library default pack as in the Volumes reset when it packs chapters', async () => {
    const api = createMockApi('library-options');
    const { keys } = await fixture();
    const library = await api.setLibraryDefault('volumes', '');
    const markup = panel(library, keys, titled(library, 'Berserk'));
    expect(markup).toContain(en('library.own.reset', { name: en('library.own.volumesLabel'), value: en('options.packAs.chapters') }));
  });

  it('lists output-dir as also set in the file, the one key the panel has no control for', async () => {
    const api = createMockApi('library-options');
    const { keys } = await fixture();
    const library = await api.setLibraryOption(titled(await api.library(), 'Omniscient Reader').id, 'output-dir', '/Users/reader/Comics');
    const markup = panel(library, keys, titled(library, 'Omniscient Reader'));
    expect(markup).toContain(en('library.own.alsoSet', { keys: 'output-dir: /Users/reader/Comics' }));
    expect(markup).not.toMatch(new RegExp(`aria-disabled="true"[^>]*>${en('library.own.resetAll')}<`));
  });

  it('gives an own browser-visible a line of its own, and lets Reset all clear it, as the backend does', async () => {
    const { library, keys } = await fixture();
    const base = titled(library, 'Omniscient Reader');
    const entry: LibraryEntry = { ...base, own: ['browserVisible'], values: { ...base.values, browserVisible: true } };
    const markup = panel(library, keys, entry);
    // React writes the apostrophe as an entity
    expect(markup).toContain(`<p class="hint">${en('library.own.browserVisibleNote').replace(/'/g, '&#x27;')}</p>`);
    expect(markup).not.toContain('also-set');
    expect(markup).not.toContain('browser-visible: true');
    expect(markup).not.toMatch(new RegExp(`aria-disabled="true"[^>]*>${en('library.own.resetAll')}<`));
  });

  it('shows no browser-visible line when the entry does not set it', async () => {
    const { library, keys } = await fixture();
    expect(panel(library, keys, titled(library, 'Omniscient Reader'))).not.toContain(en('library.own.browserVisibleNote'));
  });

  it('words also-set for the one key the panel has no control for, output-dir', () => {
    expect(en('library.own.alsoSet', { keys: 'output-dir: /x' })).toContain('for it');
  });
});

describe('the Files on disk section', () => {
  const now = Date.parse('2026-11-30T12:00:00Z');
  const file = (name: string, size: number, isDir = false) => ({ name, size, modTime: '2026-11-30T10:00:00Z', isDir });
  const list = (view: LibraryFiles | null, failure = ''): string =>
    renderToStaticMarkup(
      createElement(
        I18nProvider,
        { pref: 'en', persist: async () => {}, systemLanguages: ['en-US'] },
        createElement(FilesList, { view, failure, now, onOpenFolder: noop }),
      ),
    );

  it('reads nothing when the panel renders: the folder is listed when opened', async () => {
    const { library, keys } = await fixture();
    let reads = 0;
    const counting: EntryFiles = {
      ...files,
      libraryFiles: (id) => {
        reads++;
        return files.libraryFiles(id);
      },
    };
    const markup = panel(library, keys, titled(library, 'Berserk'), false, false, counting);
    expect(markup).toContain(en('library.files.title'));
    expect(markup).toContain('files-on-disk');
    expect(reads).toBe(0);
  });

  it('lists the files newest first, a folder with a marker and no size, and the cap line', () => {
    const markup = list({
      files: [file('Chapter 012.cbz', 48_213_504), file('cover', 0, true), file('Chapter 011.cbz', 51_002_880)],
      more: 3,
      shared: false,
      known: true,
    });
    expect(markup.indexOf('Chapter 012.cbz')).toBeLessThan(markup.indexOf('cover'));
    expect(markup).toContain('48.2 MB');
    expect(markup).toContain('<svg');
    expect(markup).toContain(en('library.files.more', { count: 3 }));
    expect(markup).toContain(en('library.files.openFolder'));
  });

  it('shows a zero-byte file as 0 bytes, not as a missing size', () => {
    expect(list({ files: [file('empty.cbz', 0)], more: 0, shared: false, known: true })).toContain('0 byte');
  });

  it('says there are no files yet when the folder lists none', () => {
    const markup = list({ files: [], more: 0, shared: false, known: true });
    expect(markup).toContain(en('library.files.empty'));
    expect(markup).not.toContain('files-list');
  });

  it('shows the Series folders hint instead of a list, and no open button, when they are off', () => {
    const markup = list({ files: [], more: 0, shared: true, known: false });
    // the markup escapes the apostrophe
    expect(markup).toContain(en('library.files.shared').replace("'", '&#x27;'));
    expect(markup).not.toContain('files-list');
    expect(markup).not.toContain(en('library.files.openFolder'));
  });

  it('says a series never downloaded has no folder yet, with no open button', () => {
    const markup = list({ files: [], more: 0, shared: false, known: false });
    expect(markup).toContain(en('library.files.notDownloaded'));
    expect(markup).not.toContain(en('library.files.openFolder'));
  });

  it('offers the open button beside the list, and says it is reading while the folder is read', () => {
    expect(list({ files: [file('a.cbz', 1)], more: 0, shared: false, known: true })).toMatch(
      new RegExp(`<button[^>]*>${en('library.files.openFolder')}</button>`),
    );
    const loading = list(null);
    expect(loading).toContain(en('library.files.loading'));
    expect(loading).not.toContain(en('library.files.openFolder'));
  });

  it('names a folder that can not be read', () => {
    expect(list(null, 'denied')).toContain('denied');
    expect(list(null, 'denied')).not.toContain(en('library.files.loading'));
  });
});
