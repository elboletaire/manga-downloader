import { createElement, type ReactElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { createT } from './i18n';
import { I18nProvider } from './i18n/react';
import { LibraryDefaults } from './LibraryDefaults';
import { createMockApi } from './mock';
import type { DefaultWrites } from './useLibrary';
import type { Library, LibraryKey } from './types';

const en = createT('en');
const noop = () => undefined;
const never = () => Promise.reject(new Error('the render takes no change'));
const writes: DefaultWrites = { setDefault: never, clearDefault: never, chooseFolder: never };

async function fixture(scenario: 'library' | 'library-broken' = 'library'): Promise<{ library: Library; keys: LibraryKey[] }> {
  const api = createMockApi(scenario);
  return { library: await api.library(), keys: await api.libraryKeys() };
}

function form(library: Library, keys: LibraryKey[], updating = false): string {
  const element: ReactElement = createElement(LibraryDefaults, { library, keys, updating, writes, onError: noop });
  return renderToStaticMarkup(
    createElement(I18nProvider, { pref: 'en', persist: async () => {}, systemLanguages: ['en-US'] }, element),
  );
}

/** Every switch's input, in the order the form draws them */
function switches(markup: string): string[] {
  return markup.match(/<input[^>]*class="switch"[^>]*>/g) ?? [];
}

describe('the Defaults form', () => {
  it('shows Skip existing files on and locked, as a library always skips', async () => {
    const { library, keys } = await fixture();
    const markup = form(library, keys);
    const skip = switches(markup)[1];
    expect(markup).toContain(en('options.skipExisting.label'));
    expect(markup).toContain('Always on in a library update');
    expect(skip).toContain('checked=""');
    expect(skip).toContain('disabled=""');
  });

  it('offers three Pack as choices, and no One file', async () => {
    const { library, keys } = await fixture();
    const markup = form(library, keys);
    const at = (label: string) => markup.indexOf(`<span>${label}</span>`);
    expect(at(en('options.packAs.chapters'))).toBeGreaterThan(-1);
    expect(at(en('options.packAs.parts'))).toBeGreaterThan(at(en('options.packAs.chapters')));
    expect(at(en('options.packAs.volumes'))).toBeGreaterThan(at(en('options.packAs.parts')));
    expect(markup).not.toContain(`<span>${en('options.packAs.bundle')}</span>`);
  });

  it('has a Filter group with Language and Scanlator', async () => {
    const { library, keys } = await fixture();
    const markup = form(library, keys);
    expect(markup).toContain(en('library.defaults.filterTitle'));
    expect(markup).toContain(en('library.defaults.language'));
    expect(markup).toContain(en('library.defaults.scanlator'));
  });

  it('shows the retries and the concurrency under Advanced, with the Options labels', async () => {
    const { library, keys } = await fixture();
    const markup = form(library, keys);
    const advanced = markup.indexOf(en('options.advanced.title'));
    for (const label of ['options.concurrency.chapters.label', 'options.concurrency.pages.label', 'options.retry.label']) {
      expect(markup).toContain(en(label));
      expect(markup.indexOf(en(label))).toBeGreaterThan(advanced);
    }
  });

  it('writes each count to the file key its control shows', async () => {
    const { keys } = await fixture();
    const field = Object.fromEntries(keys.map((k) => [k.name, k.field]));
    expect(field).toMatchObject({ concurrency: 'concurrency', 'concurrency-pages': 'concurrencyPages', retry: 'retry' });
  });

  it('says how many series set an option of their own', async () => {
    const { library, keys } = await fixture();
    expect(form(library, keys)).toContain(en('library.defaults.othersOwn', { count: 1 }));
  });

  it('locks every control with the update, and says why', async () => {
    const { library, keys } = await fixture();
    const markup = form(library, keys, true);
    expect(markup).toContain(en('library.defaults.lockedUpdating'));
    expect(markup).toContain('aria-disabled="true"');
    expect(markup).not.toContain(en('library.defaults.lockedUnreadable'));
  });

  it('locks every control while the file is unreadable, and says so', async () => {
    const { library, keys } = await fixture('library-broken');
    const markup = form(library, keys);
    expect(markup).toContain(en('library.defaults.lockedUnreadable'));
    expect(markup).toContain('aria-disabled="true"');
  });

  it('locks the controls silently until the keys have loaded', async () => {
    const { library } = await fixture();
    const markup = form(library, [], false);
    expect(markup).toContain('aria-disabled="true"');
    expect(markup).not.toContain('class="locked-note"');
  });

  it('shows no lock note while the file is readable and no update runs', async () => {
    const { library, keys } = await fixture();
    expect(form(library, keys)).not.toContain('class="locked-note"');
  });

  it('leaves the controls open when nothing locks them', async () => {
    const { library, keys } = await fixture();
    const markup = form(library, keys);
    expect(markup).not.toContain(en('library.defaults.lockedUpdating'));
    expect(markup).not.toContain('aria-disabled="true"');
  });
});
