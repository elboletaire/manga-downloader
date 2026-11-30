import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { I18nProvider } from './i18n/react';
import { LibraryList } from './LibraryList';
import { createMockApi } from './mock';
import type { EntryWrites, LibraryWrites } from './useLibrary';

const noop = () => undefined;
const refuse = () => Promise.reject(new Error('the render takes no change'));
const writes: LibraryWrites & EntryWrites = {
  addEntry: refuse,
  setEntryURL: refuse,
  removeEntry: refuse,
  moveEntry: refuse,
  setOption: refuse,
  clearOption: refuse,
  clearOptions: refuse,
};

const files = createMockApi('library');

function render(library: Awaited<ReturnType<ReturnType<typeof createMockApi>['library']>>): string {
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref: 'en', persist: async () => {}, systemLanguages: ['en-US'] },
      createElement(LibraryList, {
        library,
        keys: [],
        running: false,
        writing: false,
        run: null,
        writes,
        files,
        open: [],
        onToggle: noop,
        onReload: noop,
        onDismiss: noop,
        onOpenFile: noop,
        onError: noop,
        onAnnounce: noop,
        onRetry: noop,
      }),
    ),
  );
}

describe('the empty library', () => {
  it('shows the mascot, the title and the one box that adds the first series, with no list yet', async () => {
    const html = render(await createMockApi('library-empty').library());
    expect(html).toContain('class="empty-lib"');
    expect(html).toContain('Your library is empty');
    expect(html).toContain('Add the series you follow, one URL at a time.');
    expect(html).toContain('entry-url big');
    expect(html).toContain('aria-label="Add a series: its URL"');
    expect(html).not.toContain('class="lib-list');
    expect(html).not.toContain('class="list-foot"');
  });
});

describe('the list', () => {
  it('ends with the add box, after the rows, and keeps its footer', async () => {
    const html = render(await createMockApi('library').library());
    expect(html).toContain('class="lib-list"');
    expect(html.indexOf('data-entry="6"')).toBeLessThan(html.indexOf('class="entry new"'));
    expect(html).toContain('class="list-foot"');
  });

  it('locks the rows of a library that can not be read', async () => {
    const html = render(await createMockApi('library-broken').library());
    expect(html).toContain('lib-list locked');
    expect(html).toContain('class="grip" aria-disabled="true"');
    expect(html).not.toContain('disabled=""');
  });
});
