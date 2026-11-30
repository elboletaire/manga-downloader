import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { I18nProvider } from './i18n/react';
import { ViewSwitch, type Section } from './ViewSwitch';
import type { LibraryState } from './types';

const idle: LibraryState = { count: 6, running: false, failed: 0, finished: false };

function render(section: Section, library: LibraryState = idle, pref: 'en' | 'es' = 'en'): string {
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref, persist: async () => {}, systemLanguages: ['en-US'] },
      createElement(ViewSwitch, { section, library, onSelect: () => undefined }),
    ),
  );
}

describe('ViewSwitch tabs', () => {
  it('shows the Series and Library tabs in one tablist', () => {
    const html = render('series');
    expect(html).toContain('role="tablist"');
    expect(html.match(/role="tab"/g)).toHaveLength(2);
    expect(html).toContain('>Series<');
    expect(html).toContain('>Library<');
  });

  it('selects the Series tab on the series view, and only that one is in the tab order', () => {
    const html = render('series');
    expect(html).toContain('data-view="series" aria-selected="true" tabindex="0"');
    expect(html).toContain('data-view="library" aria-selected="false" tabindex="-1"');
  });

  it('selects the Library tab on the library view', () => {
    const html = render('library');
    expect(html).toContain('data-view="library" aria-selected="true" tabindex="0"');
    expect(html).toContain('data-view="series" aria-selected="false" tabindex="-1"');
    expect(html).toContain('class="on"');
  });

  it('translates its labels', () => {
    const html = render('series', idle, 'es');
    expect(html).toContain('>Biblioteca<');
    expect(html).toContain('aria-label="Vista"');
  });
});

describe('ViewSwitch badge on the Library tab', () => {
  it('has no badge when the library is idle and nothing failed', () => {
    const html = render('series');
    expect(html).not.toContain('tab-badge');
  });

  it('shows a spinner while an update runs', () => {
    const html = render('series', { ...idle, running: true });
    expect(html).toContain('class="tab-badge live" aria-label="Updating the library"');
    expect(html).toContain('class="spinner"');
  });

  it('shows the failed count when the last update had failures, outside the Library view', () => {
    const html = render('series', { ...idle, failed: 2 });
    expect(html).toContain('class="tab-badge danger" aria-label="2 failed">2</span>');
  });

  it('drops the failed count while the Library view is open, where its summary lists them', () => {
    const html = render('library', { ...idle, failed: 2 });
    expect(html).not.toContain('tab-badge');
  });

  it('shows the spinner rather than the failures while an update runs', () => {
    const html = render('series', { ...idle, running: true, failed: 2 });
    expect(html).toContain('tab-badge live');
    expect(html).not.toContain('tab-badge danger');
  });
});
