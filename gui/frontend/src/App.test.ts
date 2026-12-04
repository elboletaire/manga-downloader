import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import type { Api } from './api';
import { I18nProvider } from './i18n/react';
import { App } from './App';
import { createMockApi, mockSetupFrom } from './mock';

// Without a snapshot the window shows its boot screen, so the test needs no API calls.
const boot = (pref: '' | 'en' | 'es' | 'ca') =>
  renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref, persist: async () => {}, systemLanguages: ['fr-FR'] },
      createElement(App, { api: {} as Api }),
    ),
  );

describe('App boot screen', () => {
  it('says Starting in English by default', () => {
    expect(boot('en')).toContain('Starting…');
  });

  it('translates the boot screen', () => {
    expect(boot('es')).toContain('Iniciando…');
    expect(boot('ca')).toContain('Iniciant…');
  });
});

describe('App with the first snapshot', () => {
  it('renders the snapshot it is given, in the saved language, with no boot screen', async () => {
    const initial = await createMockApi({ uiLanguage: 'ca', simpleStart: false }).state();
    const html = renderToStaticMarkup(
      createElement(
        I18nProvider,
        { pref: 'ca', persist: async () => {}, systemLanguages: ['fr-FR'] },
        createElement(App, { api: {} as Api, initial }),
      ),
    );
    expect(html).toContain('Comença amb una sèrie');
    expect(html).not.toContain('Iniciant…');
  });
});

describe('App start view', () => {
  const render = (initial: Awaited<ReturnType<Api['state']>>) =>
    renderToStaticMarkup(
      createElement(
        I18nProvider,
        { pref: 'en', persist: async () => {}, systemLanguages: ['fr-FR'] },
        createElement(App, { api: {} as Api, initial }),
      ),
    );

  it('opens an empty window on the simple view: the URL box and settings, nothing else', async () => {
    const html = render(await createMockApi('empty').state());
    expect(html).toContain('class="app simple"');
    expect(html).toContain('class="url-input"');
    expect(html).toContain('<span>Settings</span>');
    expect(html).not.toContain('class="workspace"');
    expect(html).not.toContain('class="filter-row"');
    // the status bar stays, bare, for the log and the update badge
    expect(html).toContain('class="statusbar"');
  });

  it('opens on the full view with the pref off or a series loaded', async () => {
    for (const initial of [
      await createMockApi({ simpleStart: false }).state(),
      await createMockApi('loaded').state(),
    ]) {
      const html = render(initial);
      expect(html).toContain('class="app"');
      expect(html).toContain('class="workspace"');
    }
  });

  it('offers the Library beside Settings in the simple view, with the series count once there are some', async () => {
    const empty = render(await createMockApi('empty').state());
    expect(empty).toContain('class="simple-actions"');
    expect(empty).toContain('id="start-library"');
    expect(empty).toContain('<span>Library</span>');
    // the start view has the Library button, not the Series | Library tablist
    expect(empty).not.toContain('role="tablist"');
    const filled = render(await createMockApi('library').state());
    expect(filled).toContain('<span>Library · 6 series</span>');
  });

  it('opens on the Library screen when an update runs at boot, not the simple view', async () => {
    const state = await createMockApi({ scenario: 'library', freeze: true }).state();
    const booted = render({ ...state, library: { ...state.library, running: true } });
    expect(booted).toContain('class="app"');
    expect(booted).toContain('lib-file');
    // the Series screen is still mounted, hidden behind the Library one
    expect(booted).toContain('<div class="view" hidden="">');
  });

  it('opens on the Library screen on a fresh launch with the startOnLibrary pref, not Series', async () => {
    const state = await createMockApi({ scenario: 'library', startOnLibrary: true }).state();
    expect(state.prefs.simpleStart).toBe(false);
    const html = render(state);
    expect(html).toContain('class="app"');
    expect(html).toContain('<div class="view" hidden="">');
    expect(html).not.toContain('class="app simple"');
  });
});

describe('App shared link', () => {
  const SHARED = 'https://example.com/manga/one-piece';

  it('reports a shared link as pending until the window takes it, once', async () => {
    const api = createMockApi({ shared: SHARED });
    expect((await api.state()).sharedPending).toBe(true);
    expect(await api.takeSharedURL()).toBe(SHARED);
    expect((await api.state()).sharedPending).toBe(false);
    expect(await api.takeSharedURL()).toBe('');
  });

  it('reads the link from ?shared=', () => {
    expect(mockSetupFrom('?mock&platform=ios&shared=https%3A%2F%2Fexample.com%2Fmanga%2Fone-piece').shared).toBe(SHARED);
    expect(mockSetupFrom('?mock').shared).toBe('');
  });

  it('shows no pending link when none was shared', async () => {
    expect((await createMockApi('empty').state()).sharedPending).toBeFalsy();
  });
});
