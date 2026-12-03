// What a phone leaves out, rendered from the mock: the folder picker, the browser
// window, the one-file pack, the open-folder button, the start settings, and the
// touch rows. The same screens on the desktop keep all of it.

import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { ActivityPanel } from './ActivityPanel';
import { createT } from './i18n';
import { I18nProvider } from './i18n/react';
import { DownloadDock } from './DownloadDock';
import { ChapterPanel } from './ChapterPanel';
import { createMockApi, type MockSetup } from './mock';
import { OptionsPanel } from './OptionsPanel';
import { SettingsDialog } from './SettingsDialog';
import type { Chapter, Platform, State } from './types';

const en = createT('en');
const noop = () => undefined;
const noopAsync = () => Promise.resolve();

async function stateOf(setup: Partial<MockSetup>, platform: Platform): Promise<State> {
  return createMockApi({ ...setup, platform }).state();
}

function wrap(element: ReturnType<typeof createElement>) {
  return createElement(I18nProvider, { pref: 'en', persist: async () => {} }, element);
}

describe('the options on a phone', () => {
  it('leaves out the folder picker, the browser window and the one-file pack', async () => {
    const phone = await stateOf({ scenario: 'loaded', freeze: true }, 'android');
    const markup = renderToStaticMarkup(
      wrap(createElement(OptionsPanel, { state: phone, onOptions: noopAsync, onChooseFolder: noopAsync, onError: noop })),
    );
    expect(markup).not.toContain(en('options.save.browse'));
    expect(markup).not.toContain(en('options.browser.label'));
    // the one-file choice is an input with its value; its hint would match the label's words
    expect(markup).not.toContain('value="bundle"');
    // the destination is still shown, as text
    expect(markup).toContain(phone.options.outputDir);
  });

  it('keeps all three on the desktop', async () => {
    const desktop = await stateOf({ scenario: 'loaded', freeze: true }, 'desktop');
    const markup = renderToStaticMarkup(
      wrap(createElement(OptionsPanel, { state: desktop, onOptions: noopAsync, onChooseFolder: noopAsync, onError: noop })),
    );
    expect(markup).toContain(en('options.save.browse'));
    expect(markup).toContain(en('options.browser.label'));
    expect(markup).toContain('value="bundle"');
  });

  it('shows a saved one-file pack as chapters on a phone', async () => {
    const base = await stateOf({ scenario: 'loaded', freeze: true }, 'android');
    const phone: State = { ...base, options: { ...base.options, packAs: 'bundle' } };
    const markup = renderToStaticMarkup(
      wrap(createElement(OptionsPanel, { state: phone, onOptions: noopAsync, onChooseFolder: noopAsync, onError: noop })),
    );
    expect(markup).toContain(en('options.packHint.chapters'));
    expect(markup).not.toContain(en('options.packHint.bundle'));
  });
});

describe('the download dock on a phone', () => {
  const dock = (state: State, onOptions?: () => void) =>
    renderToStaticMarkup(
      wrap(
        createElement(DownloadDock, {
          state,
          error: '',
          chapters: [] as Chapter[],
          selected: [],
          onStart: noop,
          onCancel: noop,
          onOptions,
        }),
      ),
    );

  it('carries the Options button beside Download, and names the destination', async () => {
    const phone = await stateOf({ scenario: 'loaded', freeze: true }, 'android');
    const markup = dock(phone, noop);
    expect(markup).toContain(en('app.tabs.options'));
    expect(markup).toContain(phone.options.outputDir);
  });

  it('has no Options button on the desktop, where the side panel holds it', async () => {
    const desktop = await stateOf({ scenario: 'loaded', freeze: true }, 'desktop');
    expect(dock(desktop)).not.toContain('dock-options');
  });
});

describe('the chapter list on a phone', () => {
  it('draws 44 px touch rows and leaves out the add to library and the key hints', async () => {
    const phone = await stateOf({ scenario: 'loaded', freeze: true }, 'android');
    const markup = renderToStaticMarkup(
      wrap(
        createElement(ChapterPanel, {
          state: phone,
          chapters: await chaptersOf(phone),
          selected: [],
          disabled: false,
          onToggle: noopAsync,
          onToggleMany: noopAsync,
          onSetAll: noopAsync,
          onRange: () => Promise.resolve(0),
          onVolumes: noopAsync,
          library: null,
          onAddToLibrary: () => Promise.resolve({} as never),
          onReload: noop,
          onError: noop,
        }),
      ),
    );
    expect(markup).toContain('height:44px');
    expect(markup).not.toContain('height:34px');
    expect(markup).not.toContain(en('library.add.button'));
    expect(markup).not.toContain('<kbd');
  });

  it('keeps the 34 px rows on the desktop', async () => {
    const desktop = await stateOf({ scenario: 'loaded', freeze: true }, 'desktop');
    const markup = renderToStaticMarkup(
      wrap(
        createElement(ChapterPanel, {
          state: desktop,
          chapters: await chaptersOf(desktop),
          selected: [],
          disabled: false,
          onToggle: noopAsync,
          onToggleMany: noopAsync,
          onSetAll: noopAsync,
          onRange: () => Promise.resolve(0),
          onVolumes: noopAsync,
          library: null,
          onAddToLibrary: () => Promise.resolve({} as never),
          onReload: noop,
          onError: noop,
        }),
      ),
    );
    expect(markup).toContain('height:34px');
    expect(markup).toContain(en('library.add.button'));
  });
});

/** The loaded series' chapters, as the window would hold them */
async function chaptersOf(state: State): Promise<Chapter[]> {
  const api = await createMockApi({ scenario: 'loaded', freeze: true, platform: state.platform ?? 'desktop' });
  return api.chapters();
}

describe('the activity on a phone', () => {
  it('leaves out Open folder from the summary', async () => {
    const phone = await stateOf({ scenario: 'done', freeze: true }, 'android');
    const markup = renderToStaticMarkup(wrap(createElement(ActivityPanel, { state: phone, onOpenFolder: noop })));
    expect(markup).not.toContain(en('activity.openFolder'));
  });

  it('keeps Open folder on the desktop', async () => {
    const desktop = await stateOf({ scenario: 'done', freeze: true }, 'desktop');
    const markup = renderToStaticMarkup(wrap(createElement(ActivityPanel, { state: desktop, onOpenFolder: noop })));
    expect(markup).toContain(en('activity.openFolder'));
  });
});

describe('the settings on a phone', () => {
  it('leaves out the start settings, and is a full sheet', async () => {
    const phone = await stateOf({ scenario: 'empty', freeze: true }, 'android');
    const markup = renderToStaticMarkup(
      wrap(createElement(SettingsDialog, { state: phone, onClose: noop, onCheckUpdates: noop, onSimpleStart: noop, onStartOnLibrary: noop, onOpenURL: noop, onError: noop })),
    );
    expect(markup).not.toContain(en('settings.start.heading'));
    expect(markup).toContain('sheet');
  });

  it('keeps the start settings on the desktop', async () => {
    const desktop = await stateOf({ scenario: 'empty', freeze: true }, 'desktop');
    const markup = renderToStaticMarkup(
      wrap(createElement(SettingsDialog, { state: desktop, onClose: noop, onCheckUpdates: noop, onSimpleStart: noop, onStartOnLibrary: noop, onOpenURL: noop, onError: noop })),
    );
    expect(markup).toContain(en('settings.start.heading'));
    expect(markup).not.toContain('settings-dialog sheet');
  });
});
