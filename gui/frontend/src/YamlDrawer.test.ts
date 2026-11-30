import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { I18nProvider } from './i18n/react';
import { YamlDrawer } from './YamlDrawer';

const noop = () => undefined;

function render(text: string): string {
  const path = '/Users/reader/Library/Application Support/manga-downloader/series.yaml';
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref: 'en', persist: async () => {}, systemLanguages: ['en-US'] },
      createElement(YamlDrawer, { path, text, onClose: noop, onOpenFile: noop }),
    ),
  );
}

describe('YamlDrawer', () => {
  it('shows the title, copy, open file and close', () => {
    const html = render('defaults:\n  format: cbz');
    expect(html).toContain('class="log-drawer yaml-drawer"');
    expect(html).toContain('<strong>series.yaml</strong> · what&#x27;s in the file now, read-only here');
    expect(html).not.toContain('~/Library');
    expect(html).toContain('Copy');
    expect(html).toContain('Open file');
    expect(html).toContain('aria-label="Close"');
  });

  it('colours the file through spans: keys, strings, numbers and comments', () => {
    const html = render('# library\n  - url: https://example.org/a\n    jpeg-quality: 90 # kept');
    expect(html).toContain('<span class="y-c"># library</span>');
    expect(html).toContain('<span class="y-k">url</span>');
    expect(html).toContain('<span class="y-s">https://example.org/a</span>');
    expect(html).toContain('<span class="y-n">90</span>');
    expect(html).toContain('<span class="y-c"># kept</span>');
  });

  it('shows a value that holds markup as escaped text, never as an element', () => {
    const html = render('  note: <script>alert(1)</script>\n<img src=x onerror=alert(1)>');
    expect(html).not.toContain('<script>');
    expect(html).not.toContain('<img');
    expect(html).toContain('&lt;script&gt;alert(1)&lt;/script&gt;');
    expect(html).toContain('&lt;img src=x onerror=alert(1)&gt;');
  });
});
