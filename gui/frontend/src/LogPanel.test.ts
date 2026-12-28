import { createElement, type MouseEvent } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { I18nProvider } from './i18n/react';
import { logShown, LogDrawer, logText, phoneDialogOpen, StatusBar, updateClick } from './LogPanel';
import { KOFI_URL } from './links';
import type { LogLine, Update } from './types';

const RELEASE = 'https://github.com/elboletaire/manga-downloader/releases/tag/v1.12.0';

function bar(overrides: { releaseURL?: string; update?: Update | null; log?: LogLine[]; open?: boolean } = {}): string {
  return renderToStaticMarkup(
    createElement(StatusBar, {
      log: [],
      version: 'v1.12.0',
      releaseURL: RELEASE,
      update: null,
      open: false,
      onToggle: () => undefined,
      onOpenURL: () => undefined,
      onUpdate: () => Promise.resolve(),
      ...overrides,
    }),
  );
}

describe('StatusBar version', () => {
  it('links a release build to its release, with no update badge when up to date', () => {
    const html = bar();
    expect(html).toContain(`href="${RELEASE}"`);
    expect(html).toContain('class="version"');
    expect(html).not.toContain('update-badge');
  });

  it('shows a dev build as plain text, without a link', () => {
    const html = bar({ releaseURL: '' });
    expect(html).not.toContain('<a class="version"');
    expect(html).toContain('<span class="version" title="Version">v1.12.0</span>');
  });

  it('flags a newer release in yellow, before the version', () => {
    const html = bar({
      update: { latest: 'v1.13.0', url: 'https://github.com/elboletaire/manga-downloader/releases/latest', oneClick: false, install: '', download: '' },
    });
    expect(html).toContain('class="update-badge warning"');
    expect(html).toContain('aria-label="Update available: v1.13.0"');
    expect(html).toContain('href="https://github.com/elboletaire/manga-downloader/releases/latest"');
    expect(html.indexOf('update-badge')).toBeLessThan(html.indexOf('class="version"'));
  });

  it('counts the errors and warnings of the log on its toggle', () => {
    const html = bar({
      log: [
        { level: 'error', text: 'a' },
        { level: 'warn', text: 'b' },
        { level: 'warn', text: 'c' },
      ],
    });
    expect(html).toContain('aria-label="1 error"');
    expect(html).toContain('aria-label="2 warnings"');
  });

  it('shows no count on the toggle while the log is clean', () => {
    expect(bar()).not.toContain('count-badge');
  });

  it('titles the toggle with what a click does', () => {
    expect(bar({ open: false })).toContain('title="Show the log"');
    expect(bar({ open: true })).toContain('title="Hide the log"');
  });
});

describe('StatusBar version with an update', () => {
  const LATEST = 'https://github.com/elboletaire/manga-downloader/releases/latest';

  it('titles the version like the update badge and links it to the update', () => {
    const html = bar({ update: { latest: 'v1.13.0', url: LATEST, oneClick: false, install: '', download: '' } });
    expect(html).toContain(`<a class="version" href="${LATEST}" title="Update available: v1.13.0">v1.12.0</a>`);
  });

  it('keeps the release link of a build with no update', () => {
    const html = bar({ update: null });
    expect(html).toContain(`<a class="version" href="${RELEASE}" title="This version&#x27;s release">v1.12.0</a>`);
  });

  it('makes a dev build clickable when an update is pending', () => {
    const html = bar({ releaseURL: '', update: { latest: 'v1.13.0', url: LATEST, oneClick: false, install: '', download: '' } });
    expect(html).toContain(`<a class="version" href="${LATEST}"`);
  });
});

describe('updateClick', () => {
  const event = { preventDefault: () => undefined } as unknown as MouseEvent<HTMLAnchorElement>;

  it('opens the update dialog for a one-click update, not the page', () => {
    const dialog: string[] = [];
    const opened: string[] = [];
    const update: Update = { latest: 'v1.18.0', url: 'https://example.com/latest', oneClick: true, install: '', download: '' };
    updateClick(update, () => dialog.push('dialog'), (url) => opened.push(url))(event);
    expect(dialog).toEqual(['dialog']);
    expect(opened).toEqual([]);
  });

  it('opens the dialog for a phone install, which is never one-click', () => {
    for (const install of ['apk', 'sideload', 'pal'] as const) {
      const dialog: string[] = [];
      const opened: string[] = [];
      const update: Update = { latest: 'v31.0.0', url: 'https://example.com/latest', oneClick: false, install, download: '' };
      updateClick(update, () => dialog.push('dialog'), (url) => opened.push(url))(event);
      expect(dialog, install).toEqual(['dialog']);
      expect(opened, install).toEqual([]);
    }
  });

  it('opens update.url when the update is not one-click', () => {
    const dialog: string[] = [];
    const opened: string[] = [];
    const update: Update = { latest: 'v1.13.0', url: 'https://example.com/latest', oneClick: false, install: '', download: '' };
    updateClick(update, () => dialog.push('dialog'), (url) => opened.push(url))(event);
    expect(dialog).toEqual([]);
    expect(opened).toEqual(['https://example.com/latest']);
  });
});

describe('StatusBar Ko-fi link', () => {
  it('shows the cup after the version, titled and labelled', () => {
    const html = bar();
    expect(html).toContain(`href="${KOFI_URL}"`);
    expect(html).toContain('aria-label="Buy me a coffee on Ko-fi"');
    expect(html.indexOf(`href="${KOFI_URL}"`)).toBeGreaterThan(html.indexOf('class="version"'));
  });
});

describe('StatusBar last-line title', () => {
  it('sets a title attribute on the log preview so the full text is visible on hover', () => {
    const text =
      'site check: timed out waiting for selector at https://example.com/manga/the-cartographer-of-lost-harbours';
    const html = bar({ log: [{ level: 'warn', text }] });
    expect(html).toContain(`title="${text}"`);
  });

  it('omits the title attribute when no log line has been emitted yet', () => {
    const html = bar({ log: [] });
    // the "Ready" placeholder has no tooltip — there is nothing to expand
    expect(html).toContain('aria-live="polite">Ready</span>');
  });
});

describe('StatusBar update prompt', () => {
  const update: Update = { latest: 'v1.18.0', url: 'https://example.com/latest', oneClick: true, install: '', download: '' };

  it('opens the dialog on load only when the update asks for it', () => {
    expect(bar({ update })).not.toContain('update-dialog-title');
    const html = bar({ update: { ...update, prompt: true } });
    expect(html).toContain('update-dialog-title');
    expect(html).toContain('v1.18.0');
  });

  it('opens the phone dialog on load, without Update now', () => {
    const html = bar({ update: { ...update, oneClick: false, install: 'sideload', prompt: true } });
    expect(html).toContain('update-dialog-title');
    expect(html).toContain('Update it in AltStore or SideStore, whichever you installed it with.');
    expect(html).not.toContain('Update now');
  });
});

describe('LogDrawer messages', () => {
  const log: LogLine[] = [
    { level: 'info', text: 'Loaded Naruto: 2 chapters' },
    { level: 'warn', text: 'site check: timed out' },
  ];

  const drawer = () =>
    renderToStaticMarkup(
      createElement(
        I18nProvider,
        { pref: 'es', persist: async () => undefined, systemLanguages: ['en'] },
        createElement(LogDrawer, { log, onClose: () => undefined, onClear: () => undefined }),
      ),
    );

  it('shows the log in English in a Spanish window, while its labels are translated', () => {
    const html = drawer();
    expect(html).toContain('Loaded Naruto: 2 chapters');
    expect(html).toContain('site check: timed out');
    expect(html).toContain('<h2>Registro</h2>');
  });

  it('copies the English lines, a warning marked with its level', () => {
    expect(logText(log)).toBe('Loaded Naruto: 2 chapters\nWARN: site check: timed out');
  });
});

describe('LogDrawer clear button', () => {
  const drawer = (log: LogLine[]) =>
    renderToStaticMarkup(
      createElement(
        I18nProvider,
        { pref: 'en', persist: async () => undefined, systemLanguages: ['en'] },
        createElement(LogDrawer, { log, onClose: () => undefined, onClear: () => undefined }),
      ),
    );

  it('offers Clear, enabled, once the log has lines', () => {
    const html = drawer([{ level: 'info', text: 'Loaded Naruto' }]);
    expect(html).toContain('title="Clear the log"');
    expect(html).not.toContain('disabled');
  });

  it('disables Clear when the log is empty', () => {
    const html = drawer([]);
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*title="Clear the log"/);
  });
});

describe('the log the window shows', () => {
  const SERIES: LogLine[] = [{ level: 'info', text: 'Loaded One Piece' }];
  const LIBRARY: LogLine[] = [
    { level: 'warn', text: 'skipping 2 locked chapters: 380-381' },
    { level: 'info', text: 'Downloading 2 chapters of Black Clover' },
  ];
  const drawer = (log: LogLine[], onClear?: () => void) =>
    renderToStaticMarkup(
      createElement(
        I18nProvider,
        { pref: 'en', persist: async () => undefined, systemLanguages: ['en'] },
        createElement(LogDrawer, { log, onClose: () => undefined, onClear }),
      ),
    );

  it('is the Library log in the status bar and the drawer while the Library view is shown', () => {
    const log = logShown('library', SERIES, LIBRARY);
    const html = bar({ log });
    expect(html).toContain('Downloading 2 chapters of Black Clover');
    expect(html).not.toContain('Loaded One Piece');
    expect(drawer(log)).toContain('skipping 2 locked chapters: 380-381');
    expect(drawer(log)).not.toContain('Loaded One Piece');
  });

  it('is the Series log in the status bar and the drawer while the Series view is shown', () => {
    const log = logShown('series', SERIES, LIBRARY);
    expect(bar({ log })).toContain('Loaded One Piece');
    expect(drawer(log, () => undefined)).toContain('Loaded One Piece');
    expect(drawer(log)).not.toContain('Downloading 2 chapters of Black Clover');
  });

  it('leaves Clear out of the Library log, which has nothing to empty it', () => {
    expect(drawer(LIBRARY)).not.toContain('title="Clear the log"');
    expect(drawer(SERIES, () => undefined)).toContain('title="Clear the log"');
  });
});

describe('phoneDialogOpen', () => {
  const phone: Update = { latest: 'v31.0.0', url: 'https://example.com/latest', oneClick: false, install: 'sideload', download: '' };
  const desktop: Update = { ...phone, oneClick: true, install: '' };

  it('is open only for a phone install whose dialog is open', () => {
    expect(phoneDialogOpen(phone, true)).toBe(true);
    expect(phoneDialogOpen(phone, false)).toBe(false);
    expect(phoneDialogOpen(desktop, true)).toBe(false);
    expect(phoneDialogOpen(null, true)).toBe(false);
  });
});
