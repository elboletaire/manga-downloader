import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { UpdateDialog } from './UpdateDialog';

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
