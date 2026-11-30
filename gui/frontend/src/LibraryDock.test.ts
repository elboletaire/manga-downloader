import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { createT } from './i18n';
import { I18nProvider } from './i18n/react';
import { destinationText, LibraryDock, libraryBlocker, updatableCount } from './LibraryDock';
import { createMockApi } from './mock';
import type { Library } from './types';

const en = createT('en');
const noop = () => undefined;

function dock(library: Library, running = false, seriesBusy = false): string {
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref: 'en', persist: async () => {}, systemLanguages: ['en-US'] },
      createElement(LibraryDock, { library, running, seriesBusy, onUpdate: noop }),
    ),
  );
}

async function library(scenario: 'library' | 'library-empty' | 'library-invalid' | 'library-broken'): Promise<Library> {
  return createMockApi(scenario).library();
}

describe('the dock blockers', () => {
  it('says the file must be fixed when it can not be read', async () => {
    const l = await library('library-broken');
    expect(libraryBlocker(l, false, false, en)).toBe(en('library.dock.whyLocked'));
  });

  it('says the update is running while one runs', async () => {
    const l = await library('library');
    expect(libraryBlocker(l, true, false, en)).toBe(en('library.dock.whyRunning'));
  });

  it('asks for a series when the library is empty', async () => {
    const l = await library('library-empty');
    expect(libraryBlocker(l, false, false, en)).toBe(en('library.dock.whyEmpty'));
  });

  it('says none can be updated when every entry is invalid', async () => {
    const l = await library('library-invalid');
    const onlyInvalid = { ...l, entries: l.entries.filter((e) => e.invalid !== null) };
    expect(libraryBlocker(onlyInvalid, false, false, en)).toBe(en('library.dock.whyNone'));
  });

  it('waits for a Series download', async () => {
    const l = await library('library');
    expect(libraryBlocker(l, false, true, en)).toBe(en('library.dock.whyBusy'));
  });

  it('has no blocker for a usable library', async () => {
    const l = await library('library');
    expect(libraryBlocker(l, false, false, en)).toBe('');
  });

  it('counts only the entries that can run', async () => {
    const l = await library('library-invalid');
    expect(updatableCount(l.entries)).toBe(l.entries.filter((e) => e.invalid === null).length);
  });
});

describe('the dock markup', () => {
  it('counts the series in the button', async () => {
    const html = dock(await library('library'));
    expect(html).toContain(en('library.dock.update', { count: 6 }));
    expect(html).not.toContain('aria-disabled="true"');
  });

  it('keeps the button locked, with its reason, while a blocker stands', async () => {
    const html = dock(await library('library-empty'));
    expect(html).toContain(en('library.dock.updateEmpty'));
    expect(html).toContain('aria-disabled="true"');
    expect(html).toContain(en('library.dock.whyEmpty'));
  });

  it('leaves the button open and names the entries left out', async () => {
    const l = await library('library-invalid');
    const html = dock(l);
    expect(html).not.toContain('aria-disabled="true"');
    const count = l.entries.filter((e) => e.invalid !== null).length;
    expect(html).toContain(en('library.dock.whyLeftOut', { count }));
  });

  it('shows where the update writes', () => {
    expect(destinationText({ format: 'epub', seriesFolder: true }, '/Manga', en)).toBe(
      'EPUB files in <dir>/Manga</dir>, a folder per series',
    );
    expect(destinationText({ format: 'raw', seriesFolder: false }, '', en)).toBe('Image folders in <dir>…</dir>');
  });
});
