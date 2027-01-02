import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { I18nProvider } from './i18n/react';
import { hasPrimaryAction, UpdateDialog } from './UpdateDialog';

describe('UpdateDialog', () => {
  it('names both versions and offers the three choices', () => {
    const html = renderToStaticMarkup(
      createElement(UpdateDialog, {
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
        createElement(UpdateDialog, {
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
      createElement(UpdateDialog, { ...props, install: 'apk', download: 'https://example.com/a.apk', onDownload: () => undefined }),
    );
    expect(html.indexOf('Download APK')).toBeLessThan(html.indexOf('Release notes'));
    expect(html.indexOf('Release notes')).toBeLessThan(html.indexOf('>Later<'));
  });

  it('keeps the desktop order: Later, Release notes, then Update now', () => {
    const html = renderToStaticMarkup(createElement(UpdateDialog, { ...props, onUpdate: () => Promise.resolve() }));
    expect(html.indexOf('>Later<')).toBeLessThan(html.indexOf('Release notes'));
    expect(html.indexOf('Release notes')).toBeLessThan(html.indexOf('Update now'));
  });

  it('tells a zip or Homebrew copy to use the release, with no Update now', () => {
    const html = renderToStaticMarkup(
      createElement(UpdateDialog, {
        ...props,
        install: 'link',
        fromReport: true,
        onReportAnyway: () => undefined,
      }),
    );
    expect(html).toContain('This copy updates from the release');
    expect(html).toContain('may already be fixed there');
    expect(html).toContain('Report it anyway');
    expect(html).not.toContain('Update now');
    expect(html).toContain('Release notes');
  });

  it('says where the APK is when the release has none, with no download button', () => {
    const html = renderToStaticMarkup(
      createElement(UpdateDialog, { ...props, install: 'apk', download: '', onDownload: () => undefined }),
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
          createElement(UpdateDialog, { ...props, install: 'sideload', download: '', onDownload: () => undefined }),
        ),
      );
    expect(render('es')).toContain('Actualízala desde AltStore o SideStore, la que usaste para instalarla.');
    expect(render('ca')).toContain('Actualitza-la des d&#x27;AltStore o SideStore, la que vas fer servir per instal·lar-la.');
  });
});
