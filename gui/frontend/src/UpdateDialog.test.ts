import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { I18nProvider } from './i18n/react';
import { hasPrimaryAction, UpdatePrompt } from './UpdateDialog';

describe('UpdateDialog', () => {
  it('names both versions and offers the three choices', () => {
    const html = renderToStaticMarkup(
      createElement(UpdatePrompt, {
        latest: 'v1.13.0',
        current: 'v1.12.0',
        onUpdate: () => Promise.resolve(),
        onReleaseNotes: () => undefined,
        onClose: () => undefined,
      }),
    );
    expect(html).toContain('Update available');
    expect(html).toContain('is available (you have');
    expect(html).toContain('Update now');
    expect(html).toContain('Release notes');
    expect(html).toContain('Later');
  });

  it('tells a phone how its install updates, with no Update now', () => {
    const phone = (install: 'apk' | 'sideload' | 'pal', download = '') =>
      renderToStaticMarkup(
        createElement(UpdatePrompt, {
          latest: 'v31.0.0',
          current: 'v30.0.1',
          install,
          download,
          onDownload: () => undefined,
          onReleaseNotes: () => undefined,
          onClose: () => undefined,
        }),
      );
    const sideload = phone('sideload');
    expect(sideload).toContain('Update it in AltStore or SideStore, whichever you installed it with.');
    expect(sideload).not.toContain('Update now');
    expect(sideload).toContain('Release notes');
    expect(sideload).toContain('Later');
    expect(sideload).not.toContain('Download APK');
    expect(phone('pal')).toContain('Update it in AltStore PAL.');
    expect(phone('pal')).not.toContain('Update now');
    expect(phone('apk', 'https://example.com/a.apk')).toContain('Obtainium can do it for you.');
    expect(phone('apk', 'https://example.com/a.apk')).toContain('Download APK');
    expect(phone('apk')).not.toContain('Download APK');
  });
});

describe('hasPrimaryAction', () => {
  it('has a primary action for a desktop install and for an APK with a download', () => {
    expect(hasPrimaryAction(undefined, '')).toBe(true);
    expect(hasPrimaryAction('apk', 'https://example.com/a.apk')).toBe(true);
    expect(hasPrimaryAction('apk', '')).toBe(false);
    expect(hasPrimaryAction('sideload', '')).toBe(false);
    expect(hasPrimaryAction('pal', '')).toBe(false);
  });
});

describe('UpdateDialog phone layout', () => {
  const props = { latest: 'v31.0.0', current: 'v30.0.1', onReleaseNotes: () => undefined, onClose: () => undefined };

  it('reads a phone primary first, then Release notes, then Later', () => {
    const html = renderToStaticMarkup(
      createElement(UpdatePrompt, { ...props, install: 'apk', download: 'https://example.com/a.apk', onDownload: () => undefined }),
    );
    expect(html.indexOf('Download APK')).toBeLessThan(html.indexOf('Release notes'));
    expect(html.indexOf('Release notes')).toBeLessThan(html.indexOf('>Later<'));
  });

  it('keeps the desktop order: Later, Release notes, then Update now', () => {
    const html = renderToStaticMarkup(createElement(UpdatePrompt, { ...props, onUpdate: () => Promise.resolve() }));
    expect(html.indexOf('>Later<')).toBeLessThan(html.indexOf('Release notes'));
    expect(html.indexOf('Release notes')).toBeLessThan(html.indexOf('Update now'));
  });

  it('says where the APK is when the release has none, with no download button', () => {
    const html = renderToStaticMarkup(
      createElement(UpdatePrompt, { ...props, install: 'apk', download: '', onDownload: () => undefined }),
    );
    expect(html).toContain('The new version has no APK');
    expect(html).not.toContain('Download the APK');
    expect(html).not.toContain('Download APK');
  });

  it('words the sideload install in Spanish and Catalan', () => {
    const render = (pref: 'es' | 'ca') =>
      renderToStaticMarkup(
        createElement(
          I18nProvider,
          { pref, persist: async () => undefined, systemLanguages: ['en'] },
          createElement(UpdatePrompt, { ...props, install: 'sideload', download: '', onDownload: () => undefined }),
        ),
      );
    expect(render('es')).toContain('Actualízala desde AltStore o SideStore, la que usaste para instalarla.');
    expect(render('ca')).toContain('Actualitza-la des d&#x27;AltStore o SideStore, la que vas fer servir per instal·lar-la.');
  });
});

describe('UpdateDialog manual install', () => {
  const html = (extra: Record<string, unknown> = {}) =>
    renderToStaticMarkup(
      createElement(UpdatePrompt, {
        latest: 'v1.18.0',
        current: 'v1.17.0',
        install: '',
        onOpenRelease: () => undefined,
        onReleaseNotes: () => undefined,
        onClose: () => undefined,
        ...extra,
      } as Parameters<typeof UpdatePrompt>[0]),
    );

  it('says to download it from the release page, with Open release page as the primary', () => {
    const markup = html();
    expect(markup).toContain('Download it from the release page, or update it the way you installed it.');
    expect(markup).toContain('Open release page');
    expect(markup).not.toContain('Update now');
    expect(markup).not.toContain('Release notes');
    expect(markup.indexOf('>Later<')).toBeLessThan(markup.indexOf('Open release page'));
  });
});

describe('UpdateDialog report mode', () => {
  const props = { latest: 'v1.18.0', current: 'v1.17.0', onReleaseNotes: () => undefined, onClose: () => undefined };

  it('leads with the reason and ends with Report it anyway, after the actions', () => {
    const markup = renderToStaticMarkup(
      createElement(UpdatePrompt, { ...props, install: '', onOpenRelease: () => undefined, onReportAnyway: () => undefined }),
    );
    expect(markup).toContain('update-reason');
    expect(markup).toContain('may already fix this.');
    expect(markup).toContain('aria-describedby="update-dialog-reason update-dialog-text"');
    expect(markup.indexOf('id="update-dialog-reason"')).toBeLessThan(markup.indexOf('id="update-dialog-text"'));
    expect(markup.indexOf('>Later<')).toBeLessThan(markup.indexOf('Report it anyway'));
    expect(markup.indexOf('Open release page')).toBeLessThan(markup.indexOf('Report it anyway'));
  });

  it('is the plain dialog without onReportAnyway', () => {
    const markup = renderToStaticMarkup(createElement(UpdatePrompt, { ...props, onUpdate: () => Promise.resolve() }));
    expect(markup).not.toContain('update-reason');
    expect(markup).not.toContain('Report it anyway');
    expect(markup).toContain('aria-describedby="update-dialog-text"');
  });
});
