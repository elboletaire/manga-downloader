import { createElement, type ReactElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { EntryOptions } from './EntryOptions';
import { createT } from './i18n';
import { I18nProvider } from './i18n/react';
import { createMockApi } from './mock';
import type { EntryWrites } from './useLibrary';
import type { Library, LibraryEntry, LibraryKey } from './types';

const en = createT('en');
const noop = () => undefined;
const never = () => Promise.reject(new Error('the render takes no change'));
const writes: EntryWrites = { setOption: never, clearOption: never, clearOptions: never };

async function fixture(): Promise<{ library: Library; keys: LibraryKey[] }> {
  const api = createMockApi('library-options');
  return { library: await api.library(), keys: await api.libraryKeys() };
}

function titled(library: Library, title: string): LibraryEntry {
  const entry = library.entries.find((e) => e.title === title);
  if (entry === undefined) throw new Error(`no series titled ${title}`);

  return entry;
}

function panel(library: Library, keys: LibraryKey[], entry: LibraryEntry, updating = false, writing = false): string {
  const element: ReactElement = createElement(EntryOptions, { library, entry, keys, updating, writing, writes, onError: noop });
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

  it('lists the keys with no control as also set in the file, and offers no reset for them', async () => {
    const { library, keys } = await fixture();
    const markup = panel(library, keys, titled(library, 'Omniscient Reader'));
    expect(markup).toContain(en('library.own.alsoSet', { count: 1, keys: 'retry: 3' }));
    expect(count(markup, 'btn ghost small icon-only reset')).toBe(0);
  });

  it('offers no browser switch: the library refuses it on a series', async () => {
    const { library, keys } = await fixture();
    const markup = panel(library, keys, titled(library, 'Berserk'));
    expect(markup).not.toContain('browser-visible');
    expect(markup).not.toContain(en('options.browser.label'));
  });

  it('turns Reset all off while the series sets nothing, and keeps its focus', async () => {
    const { library, keys } = await fixture();
    const none = panel(library, keys, titled(library, 'Omniscient Reader'));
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
    expect(markup).toContain(en('library.own.advancedSet', { count: 1 }));
  });

  it('reads the Advanced heading as one line: its name, then the count', async () => {
    const api = createMockApi('library-options');
    const { keys } = await fixture();
    const library = await api.setLibraryOption(titled(await api.library(), 'Omniscient Reader').id, 'compress', 'true');
    const markup = panel(library, keys, titled(library, 'Omniscient Reader'));
    expect(markup).toContain(`<h3>${en('options.advanced.title')} · ${en('library.own.advancedSet', { count: 1 })}</h3>`);
  });

  it('names the library default pack as in the Volumes reset when it packs chapters', async () => {
    const api = createMockApi('library-options');
    const { keys } = await fixture();
    const library = await api.setLibraryDefault('volumes', '');
    const markup = panel(library, keys, titled(library, 'Berserk'));
    expect(markup).toContain(en('library.own.reset', { name: en('library.own.volumesLabel'), value: en('options.packAs.chapters') }));
  });

  it('lists output-dir with the keys that have no control, and clears nothing for Reset all', async () => {
    const api = createMockApi('library-options');
    const { keys } = await fixture();
    const library = await api.setLibraryOption(titled(await api.library(), 'Omniscient Reader').id, 'output-dir', '/Users/reader/Comics');
    const markup = panel(library, keys, titled(library, 'Omniscient Reader'));
    expect(markup).toContain(en('library.own.alsoSet', { count: 2, keys: 'retry: 3, output-dir: /Users/reader/Comics' }));
    expect(markup).toMatch(new RegExp(`aria-disabled="true"[^>]*>${en('library.own.resetAll')}<`));
  });

  it('gives an own browser-visible a line of its own, and lets Reset all clear it, as the backend does', async () => {
    const { library, keys } = await fixture();
    const base = titled(library, 'Omniscient Reader');
    const entry: LibraryEntry = { ...base, own: ['browserVisible'], values: { ...base.values, browserVisible: true } };
    const markup = panel(library, keys, entry);
    // React writes the apostrophe as an entity
    expect(markup).toContain(`<p class="hint">${en('library.own.browserVisibleNote').replace(/'/g, '&#x27;')}</p>`);
    expect(markup).toContain(en('library.own.alsoSet', { count: 1, keys: 'retry: 3' }));
    expect(markup).not.toContain('browser-visible: true');
    expect(markup).not.toMatch(new RegExp(`aria-disabled="true"[^>]*>${en('library.own.resetAll')}<`));
  });

  it('shows no browser-visible line when the entry does not set it', async () => {
    const { library, keys } = await fixture();
    expect(panel(library, keys, titled(library, 'Omniscient Reader'))).not.toContain(en('library.own.browserVisibleNote'));
  });

  it('words also-set for one key and for several', () => {
    expect(en('library.own.alsoSet', { count: 1, keys: 'retry: 3' })).toContain('for it');
    expect(en('library.own.alsoSet', { count: 2, keys: 'retry: 3, x: 1' })).toContain('for them');
  });
});
