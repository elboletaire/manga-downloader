// What a phone leaves out, rendered from the mock: the folder picker, the browser
// window, the one-file pack, the open-folder button (Open in Files and Share take its place), the
// start settings, and the touch rows. The same screens on the desktop keep all of it.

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
import type { ShareControl } from './share';
import type { Chapter, Platform, State } from './types';

const en = createT('en');
const noop = () => undefined;
const noopAsync = () => Promise.resolve();
const share: ShareControl = { busy: false, error: '', run: noop };
const files: ShareControl = { busy: false, error: '', run: noop };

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
    // the destination is still shown, as the phone's Files place
    expect(markup).toContain(en('download.place.android'));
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
    expect(markup).toContain(en('download.place.android'));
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
  const activity = (state: State, controls: { files?: ShareControl; share?: ShareControl } = { files, share }) =>
    renderToStaticMarkup(wrap(createElement(ActivityPanel, { state, onOpenFolder: noop, ...controls })));

  it('shows Open in Files then Share in the summary instead of Open folder, on Android and for iOS CBZ', async () => {
    for (const [platform, format] of [
      ['android', undefined],
      ['ios', 'cbz'],
    ] as const) {
      const markup = activity(await stateOf({ scenario: 'done', freeze: true, format }, platform));
      expect(markup).not.toContain(en('activity.openFolder'));
      expect(markup).toContain('summary-actions');
      expect(markup.indexOf('files-btn')).toBeGreaterThan(-1);
      expect(markup.indexOf('files-btn')).toBeLessThan(markup.indexOf('share-btn'));
      expect(markup).toContain(en('activity.openInFiles'));
      expect(markup).toContain(en('activity.share'));
    }
  });

  it('leads with Add to Books, then Open in Files, on an iOS EPUB run', async () => {
    const markup = activity(await stateOf({ scenario: 'done', freeze: true }, 'ios'));
    expect(markup).not.toContain(en('activity.openFolder'));
    expect(markup.indexOf('books-btn')).toBeGreaterThan(-1);
    expect(markup.indexOf('books-btn')).toBeLessThan(markup.indexOf('files-btn'));
    expect(markup).toContain(en('activity.addToBooks'));
    expect(markup).not.toContain(en('activity.share'));
  });

  it('keeps only Open in Files after a run that left nothing to share, raw output say', async () => {
    const phone = await stateOf({ scenario: 'done', freeze: true }, 'android');
    const markup = activity({ ...phone, canShare: false });
    expect(markup).not.toContain(en('activity.openFolder'));
    expect(markup).toContain('files-btn');
    expect(markup).not.toContain('share-btn');
  });

  it('has neither button before any run', async () => {
    const phone = await stateOf({ scenario: 'done', freeze: true }, 'android');
    const markup = activity({ ...phone, canShare: false, canOpenFiles: false });
    expect(markup).not.toContain('files-btn');
    expect(markup).not.toContain('share-btn');
  });

  it('keeps Open folder on the desktop, and never shows the phone buttons there', async () => {
    const desktop = await stateOf({ scenario: 'done', freeze: true }, 'desktop');
    // both forced on: the platform alone must keep them off the desktop
    for (const state of [desktop, { ...desktop, canShare: true, canOpenFiles: true }]) {
      const markup = activity(state);
      expect(markup).toContain(en('activity.openFolder'));
      expect(markup).not.toContain('share-btn');
      expect(markup).not.toContain('files-btn');
    }
  });

  it('marks a button busy while it opens, and shows each refusal under the row', async () => {
    const phone = await stateOf({ scenario: 'done', freeze: true }, 'ios');
    const busy = activity(phone, { files: { ...files, busy: true }, share });
    expect(busy).toContain('aria-disabled="true"');
    expect(busy).toContain('aria-busy="true"');
    const refused = activity(phone, {
      files: { ...files, error: en('errors.filesDesktop') },
      share: { ...share, error: en('errors.nothingToShare') },
    });
    expect(refused).toContain(`role="alert">${en('errors.filesDesktop')}`);
    expect(refused).toContain(`role="alert">${en('errors.nothingToShare')}`);
  });
});

describe('Open in Files in the dock', () => {
  const dock = (state: State, control?: ShareControl) =>
    renderToStaticMarkup(
      wrap(
        createElement(DownloadDock, {
          state,
          error: '',
          chapters: [] as Chapter[],
          selected: [],
          onStart: noop,
          onCancel: noop,
          files: control,
        }),
      ),
    );

  it('is a compact button named for a screen reader, after any run, and never carries Share', async () => {
    const phone = await stateOf({ scenario: 'done', freeze: true }, 'android');
    const markup = dock(phone, files);
    expect(markup).toContain('dock-files');
    expect(markup).toContain(`aria-label="${en('activity.openInFilesLast')}"`);
    expect(markup).not.toContain('share-btn');
    expect(dock({ ...phone, canShare: false }, files)).toContain('dock-files');
    expect(dock({ ...phone, canOpenFiles: false }, files)).not.toContain('dock-files');
    expect(dock({ ...phone, running: true }, files)).not.toContain('dock-files');
  });

  it('is never on the desktop', async () => {
    const desktop = await stateOf({ scenario: 'done', freeze: true }, 'desktop');
    expect(dock({ ...desktop, canOpenFiles: true }, files)).not.toContain('dock-files');
  });

  it('shows a refusal as it is, without the download wording', async () => {
    const phone = await stateOf({ scenario: 'done', freeze: true }, 'android');
    const markup = dock(phone, { ...files, error: en('errors.filesDesktop') });
    expect(markup).toContain(`role="alert">${en('errors.filesDesktop')}`);
  });
});

describe('the settings on a phone', () => {
  it('leaves out the start settings, and is a full sheet', async () => {
    const phone = await stateOf({ scenario: 'empty', freeze: true }, 'android');
    const markup = renderToStaticMarkup(
      wrap(createElement(SettingsDialog, { state: phone, onClose: noop, onCheckUpdates: noop, onSimpleStart: noop, onStartOnLibrary: noop, onRemoveAfterBooks: noop, onOpenURL: noop, onError: noop })),
    );
    expect(markup).not.toContain(en('settings.start.heading'));
    expect(markup).toContain('sheet');
  });

  it('keeps the start settings on the desktop', async () => {
    const desktop = await stateOf({ scenario: 'empty', freeze: true }, 'desktop');
    const markup = renderToStaticMarkup(
      wrap(createElement(SettingsDialog, { state: desktop, onClose: noop, onCheckUpdates: noop, onSimpleStart: noop, onStartOnLibrary: noop, onRemoveAfterBooks: noop, onOpenURL: noop, onError: noop })),
    );
    expect(markup).toContain(en('settings.start.heading'));
    expect(markup).not.toContain('settings-dialog sheet');
  });
});
