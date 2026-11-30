import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { createT } from './i18n';
import { I18nProvider } from './i18n/react';
import type { UpdateStart } from './LibraryDock';
import { LibraryActivity } from './LibraryActivity';
import { createMockApi } from './mock';
import type { LibraryEntry, LibraryRun } from './types';

const en = createT('en');
const noop = () => undefined;

/** An update's run and its library's entries, as the Library view has them */
async function scene(setup: Parameters<typeof createMockApi>[0]): Promise<{ run: LibraryRun; entries: LibraryEntry[] }> {
  const api = createMockApi(setup);
  return { run: await api.libraryRun(), entries: (await api.library()).entries };
}

function render(run: LibraryRun | null, entries: LibraryEntry[], start: UpdateStart = 'idle', retryWhy = ''): string {
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref: 'en', persist: async () => {}, systemLanguages: ['en-US'] },
      createElement(LibraryActivity, { run, entries, start, onOpenFolder: noop, onRetry: noop, retryWhy }),
    ),
  );
}

describe('the Activity tab before any update', () => {
  it('says there is no update yet, and how to start one', () => {
    const html = render(null, []);
    expect(html).toContain(en('library.activity.empty'));
    // the apostrophe in the hint is escaped in the markup
    expect(html).toContain(en('library.activity.emptyHint').replace("'", '&#x27;'));
    expect(html).not.toContain('class="summary');
  });

  it('shows the same empty state for a run with no series', async () => {
    const html = render((await scene('library-empty')).run, []);
    expect(html).toContain(en('library.activity.empty'));
  });
});

describe('the Activity tab during an update', () => {
  it('lists each series it has started, with its state, and counts the ones still waiting', async () => {
    const { run, entries } = await scene({ scenario: 'library-updating', freeze: true });
    const html = render(run, entries);
    expect(html).toContain(en('library.activity.thisUpdate'));
    expect(html).toContain(en('library.activity.finished', { done: 3, total: 6 }));
    expect(html).toContain('Saved 1 chapter');
    expect(html).toContain('Up to date');
    expect(html).toContain(en('library.row.downloadingOf', { count: 2, done: 1, total: 2 }));
    expect(html).toContain(en('library.activity.waiting', { count: 2 }));
  });

  it('has no summary until the update ends', async () => {
    const { run, entries } = await scene({ scenario: 'library-updating', freeze: true });
    expect(render(run, entries)).not.toContain('class="summary');
  });
});

describe('the Activity tab after an update', () => {
  it('counts the outcomes in the headline, and says how many new files were saved', async () => {
    const { run, entries } = await scene('library-finished');
    const html = render(run, entries);
    expect(html).toContain('class="summary tone-warning"');
    expect(html).toContain('3 updated, 2 up to date, 1 failed');
    expect(html).toContain('Saved 6 new files to /Users/reader/Manga.');
    expect(html).toContain(en('library.activity.lastUpdate'));
  });

  it('names each failure with its reason, and offers to open the folder and retry the failed ones', async () => {
    const { run, entries } = await scene('library-finished');
    const html = render(run, entries);
    expect(html).toContain('class="failures"');
    expect(html).toContain('Omniscient Reader');
    // a reason standing alone starts with a capital, though the message reads mid-sentence in lowercase
    expect(html).toContain('Needs a person to pass a check in the browser window');
    expect(html).toContain(en('library.summary.openFolder'));
    expect(html).toContain(en('library.summary.retryFailed', { count: 1 }));
  });

  it('locks Retry N failed, with the reason, while a Series load or download runs', async () => {
    const { run, entries } = await scene('library-finished');
    const why = en('library.dock.whyBusy');
    const html = render(run, entries, 'idle', why);
    expect(html).toMatch(/aria-disabled="true"[^>]*data-retry="[\d,]+"[^>]*title="A download is running/);
    expect(render(run, entries)).not.toMatch(/aria-disabled="true"[^>]*data-retry/);
  });

  it('offers no retry when nothing failed', async () => {
    const { run, entries } = await scene('library-finished');
    const clean = { ...run, summary: { ...run.summary!, failed: 0, failedIDs: [], failures: [] } };
    expect(render(clean, entries)).not.toContain(en('library.summary.retryFailed', { count: 1 }));
  });
});
