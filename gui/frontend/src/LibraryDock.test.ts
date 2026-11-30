import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { createT } from './i18n';
import { I18nProvider } from './i18n/react';
import {
  askStart,
  destinationText,
  endedWithoutRun,
  LibraryDock,
  libraryBlocker,
  pushedStart,
  refusedStart,
  retryBlocker,
  sentStart,
  startLocked,
  updatableCount,
  type UpdateStart,
} from './LibraryDock';
import { createMockApi } from './mock';
import type { Library, LibraryRun } from './types';

const en = createT('en');
const noop = () => undefined;

function dock(library: Library, running = false, seriesBusy = false, start: UpdateStart = 'idle', run: LibraryRun | null = null): string {
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref: 'en', persist: async () => {}, systemLanguages: ['en-US'] },
      createElement(LibraryDock, { library, running, run, start, seriesBusy, onUpdate: noop, onCancel: noop }),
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

describe('the update start', () => {
  it('asks once: a second click while asking or sent does not ask again', () => {
    expect(askStart('idle')).toBe('asking');
    expect(askStart('asking')).toBe('asking');
    expect(askStart('sent')).toBe('sent');
  });

  it('is sent once the call went through, and idle again when refused', () => {
    expect(sentStart('asking')).toBe('sent');
    expect(sentStart('idle')).toBe('idle');
    expect(refusedStart()).toBe('idle');
  });

  it('ends on a push that shows the run, or one that came after the call', () => {
    expect(pushedStart('asking', true)).toBe('idle');
    expect(pushedStart('sent', false)).toBe('idle');
    expect(pushedStart('asking', false)).toBe('asking');
  });

  it('locks the update while a run goes on or a start is in flight', () => {
    expect(startLocked('idle', false)).toBe(false);
    expect(startLocked('asking', false)).toBe(true);
    expect(startLocked('sent', false)).toBe(true);
    expect(startLocked('idle', true)).toBe(true);
  });
});

describe('the update button while a start is in flight', () => {
  it('is aria-disabled with no reason, so focus stays on it', async () => {
    const html = dock(await library('library'), false, false, 'asking');
    expect(html).toContain('aria-disabled="true"');
    expect(html).not.toContain('id="library-dock-why"');
  });
});

describe('the dock while an update runs', () => {
  it('shows the series done, with Cancel in place of Update', async () => {
    const api = createMockApi({ scenario: 'library-updating', freeze: true });
    const html = dock(await api.library(), true, false, 'idle', await api.libraryRun());
    expect(html).toContain(en('library.dock.progress', { done: 3, total: 6 }));
    expect(html).toContain(en('common.cancel'));
    expect(html).not.toContain(en('library.dock.update', { count: 6 }));
  });

  it('says what Cancel does: the chapters in flight finish and no new one starts', async () => {
    const api = createMockApi({ scenario: 'library-updating', freeze: true });
    const html = dock(await api.library(), true, false, 'idle', await api.libraryRun());
    expect(html).toContain(en('library.dock.cancelHint'));
  });

  it('locks Cancel, saying it is cancelling, once it has been asked', async () => {
    const api = createMockApi({ scenario: 'library-updating', freeze: true });
    const run = { ...(await api.libraryRun()), cancelling: true };
    const html = dock(await api.library(), true, false, 'idle', run);
    expect(html).toContain(en('download.cancelling'));
    expect(html).toContain('aria-disabled="true"');
  });
});

describe('a Retry beside the dock', () => {
  it('is refused for the same Series load or download as the update', () => {
    expect(retryBlocker(true, en)).toBe(en('library.dock.whyBusy'));
    expect(retryBlocker(false, en)).toBe('');
  });

  it('is over, without a run, when the start goes back to idle while nothing runs', () => {
    expect(endedWithoutRun('asking', 'idle', false)).toBe(true);
    expect(endedWithoutRun('sent', 'idle', false)).toBe(true);
    // the run showing is the start's normal end; a start still in flight, or none, is not over
    expect(endedWithoutRun('asking', 'idle', true)).toBe(false);
    expect(endedWithoutRun('asking', 'sent', false)).toBe(false);
    expect(endedWithoutRun('idle', 'idle', false)).toBe(false);
  });
});
