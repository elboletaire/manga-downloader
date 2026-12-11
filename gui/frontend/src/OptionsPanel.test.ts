import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { createMockApi, templateWarning } from './mock';
import { avifEpubHint, convertPdfHint } from './convertImages';
import { createT } from './i18n';
import { OptionsPanel, packHints } from './OptionsPanel';
import type { Options, PackAs, Platform, State } from './types';

const en = createT('en');
const PACK_HINTS = packHints(en);
const VOLUMES_HINT_NOT_LOADED = en('options.packHint.volumesNotLoaded');

function options(state: State): string {
  return renderToStaticMarkup(
    createElement(OptionsPanel, {
      state,
      onOptions: () => Promise.resolve(),
      onChooseFolder: () => Promise.resolve(),
      onError: () => undefined,
    }),
  );
}

describe('Pack as volumes hint', () => {
  it('shows the not-loaded hint when volumes is selected before a series loads', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    expect(base.loaded).toBe(false);
    const state: State = { ...base, options: { ...base.options, packAs: 'volumes' } };
    const markup = options(state);
    expect(markup).toContain(VOLUMES_HINT_NOT_LOADED);
    expect(markup).toContain('(when loaded)');
  });

  it('shows the standard hint when volumes is selected and a series is loaded', async () => {
    const state = await createMockApi({ scenario: 'volumes', freeze: true }).state();
    expect(state.loaded).toBe(true);
    expect(state.options.packAs).toBe('volumes');
    const markup = options(state);
    expect(markup).toContain(PACK_HINTS.volumes);
    expect(markup).not.toContain('(when loaded)');
  });

  it('shows the chapters hint regardless of loaded state', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    const state: State = { ...base, options: { ...base.options, packAs: 'chapters' } };
    const markup = options(state);
    expect(markup).toContain(PACK_HINTS.chapters);
    expect(markup).not.toContain('(when loaded)');
  });

  it('offers merging parts between Chapters and Volumes, with its hint', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    const markup = options({ ...base, options: { ...base.options, packAs: 'parts' } });
    expect(markup).toContain(PACK_HINTS.parts);
    const at = (label: string) => markup.indexOf(`>${label}<`);
    expect(at('Chapters')).toBeLessThan(at('Merged'));
    expect(at('Merged')).toBeLessThan(at('Volumes'));
  });

  it('shows the bundle hint regardless of loaded state', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    const state: State = { ...base, options: { ...base.options, packAs: 'bundle' } };
    const markup = options(state);
    expect(markup).toContain(PACK_HINTS.bundle);
    expect(markup).not.toContain('(when loaded)');
  });
});

describe('Books hint', () => {
  const BOOKS_HINT = en('options.packHint.booksPerChapter');

  async function epubState(platform: Platform, packAs: PackAs, format: Options['format'] = 'epub'): Promise<State> {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    return { ...base, platform, options: { ...base.options, format, packAs } };
  }

  it('shows on iOS for EPUB packed per chapter, merged or a saved One file', async () => {
    expect(options(await epubState('ios', 'chapters'))).toContain(BOOKS_HINT);
    expect(options(await epubState('ios', 'parts'))).toContain(BOOKS_HINT);
    // a saved bundle packs as chapters on a phone, so it gets the hint too
    expect(options(await epubState('ios', 'bundle'))).toContain(BOOKS_HINT);
  });

  it('stays away from volumes, other formats, Android and the desktop', async () => {
    expect(options(await epubState('ios', 'volumes'))).not.toContain(BOOKS_HINT);
    expect(options(await epubState('ios', 'chapters', 'cbz'))).not.toContain(BOOKS_HINT);
    expect(options(await epubState('android', 'chapters'))).not.toContain(BOOKS_HINT);
    expect(options(await epubState('desktop', 'chapters'))).not.toContain(BOOKS_HINT);
  });
});

describe('Save folder', () => {
  it('shows the Files place of the folder on a phone', async () => {
    const phone = options({ ...(await createMockApi('loaded').state()), platform: 'android' });
    expect(phone).toContain('Download › Manga Downloader');
    expect(phone).not.toContain('/home/reader/Downloads');
  });

  it('keeps the path on the desktop', async () => {
    expect(options(await createMockApi('loaded').state())).toContain('/home/reader/Downloads');
  });
});

describe('Format', () => {
  it('offers CBR next to CBZ and PDF after EPUB', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    const markup = options(base);
    expect(markup.indexOf('>CBR<')).toBeGreaterThan(markup.indexOf('>CBZ<'));
    expect(markup.indexOf('>CBR<')).toBeLessThan(markup.indexOf('>EPUB<'));
    expect(markup.indexOf('>EPUB<')).toBeLessThan(markup.indexOf('>PDF<'));
  });

  it('shows Reading direction for PDF as well as EPUB', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    expect(options({ ...base, options: { ...base.options, format: 'pdf' } })).toContain('Reading direction');
    expect(options({ ...base, options: { ...base.options, format: 'cbz' } })).not.toContain('Reading direction');
  });
});

describe('AVIF under Convert to JPEG', () => {
  // the AVIF checkbox's input, as rendered
  function avifInput(markup: string): string {
    const match = markup.match(/<input[^>]*type="checkbox"[^>]*\/>\s*<span>AVIF<\/span>/);
    return match ? match[0] : '';
  }

  function webpInput(markup: string): string {
    const match = markup.match(/<input[^>]*type="checkbox"[^>]*\/>\s*<span>WebP<\/span>/);
    return match ? match[0] : '';
  }

  function svgInput(markup: string): string {
    const match = markup.match(/<input[^>]*type="checkbox"[^>]*\/>\s*<span>SVG<\/span>/);
    return match ? match[0] : '';
  }

  it('is checked and locked, with the EPUB hint, when the format is EPUB', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    const state: State = { ...base, options: { ...base.options, format: 'epub', convertImages: 'none' } };
    const markup = options(state);
    expect(avifInput(markup)).toMatch(/checked=""/);
    expect(avifInput(markup)).toMatch(/disabled=""/);
    expect(svgInput(markup)).toMatch(/checked=""/);
    expect(svgInput(markup)).toMatch(/disabled=""/);
    expect(markup).toContain(avifEpubHint(en).replace("'", '&#x27;'));
  });

  it('locks both AVIF and WebP on with the PDF hint when the format is PDF', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    const state: State = { ...base, options: { ...base.options, format: 'pdf', convertImages: 'none' } };
    const markup = options(state);
    expect(avifInput(markup)).toMatch(/checked=""/);
    expect(avifInput(markup)).toMatch(/disabled=""/);
    expect(webpInput(markup)).toMatch(/checked=""/);
    expect(webpInput(markup)).toMatch(/disabled=""/);
    expect(svgInput(markup)).toMatch(/checked=""/);
    expect(svgInput(markup)).toMatch(/disabled=""/);
    expect(markup).toContain(convertPdfHint(en).replace("'", '&#x27;'));
  });

  it('follows the saved value for the other formats', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    const state: State = { ...base, options: { ...base.options, format: 'cbz', convertImages: 'none' } };
    const markup = options(state);
    expect(avifInput(markup)).not.toMatch(/checked=""/);
    expect(avifInput(markup)).not.toMatch(/disabled=""/);
    expect(svgInput(markup)).not.toMatch(/checked=""/);
    expect(svgInput(markup)).not.toMatch(/disabled=""/);
    expect(markup).not.toContain(avifEpubHint(en).replace("'", '&#x27;'));
  });

  it('shows SVG checked for CBZ when the saved value includes it', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    const state: State = { ...base, options: { ...base.options, format: 'cbz', convertImages: 'avif,svg' } };
    const markup = options(state);
    expect(svgInput(markup)).toMatch(/checked=""/);
    expect(svgInput(markup)).not.toMatch(/disabled=""/);
  });
});

describe('Skip existing files', () => {
  // the switch's input, as rendered after its label
  function skipExistingInput(markup: string): string {
    const at = markup.indexOf('>Skip existing files<');
    return at < 0 ? '' : (markup.slice(at).match(/<input[^>]*>/) ?? [''])[0];
  }

  it('sits in the save group under the folder, off by default, with its hint', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    const markup = options(base);
    expect(markup).toContain(en('options.skipExisting.hint').replace("'", '&#x27;'));
    expect(markup.indexOf('>Skip existing files<')).toBeGreaterThan(markup.indexOf('id="opt-save"'));
    expect(markup.indexOf('>Skip existing files<')).toBeLessThan(markup.indexOf('>Format<'));
    expect(skipExistingInput(markup)).not.toMatch(/checked=""/);
  });

  it('is checked when the option is on, and locked while a run goes', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    const on: State = { ...base, options: { ...base.options, skipExisting: true } };
    expect(skipExistingInput(options(on))).toMatch(/checked=""/);
    expect(skipExistingInput(options({ ...on, running: true }))).toMatch(/disabled=""/);
  });
});

describe('Filename template', () => {
  it('offers the reset button only when the template differs from the default', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    expect(base.options.filenameTemplate).toBe(base.filenameTemplateDefault);
    expect(options(base)).not.toContain('Use default template');
    // the wrapper stays when the button is hidden, so the input isn't remounted
    expect(options(base)).toContain('class="input-wrap"');

    const custom: State = { ...base, options: { ...base.options, filenameTemplate: '{{.Series}} {{.Number}}' } };
    expect(options(custom)).toContain('aria-label="Use default template"');

    const blank: State = { ...base, options: { ...base.options, filenameTemplate: '' } };
    expect(options(blank)).toContain('aria-label="Use default template"');
  });

  it('draws the reset button inside the box and disables it while locked', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    const custom: State = { ...base, options: { ...base.options, filenameTemplate: '{{.Series}}' } };
    expect(options(custom)).toMatch(/<div class="input-wrap">.*<div class="input-action"><button[^>]*aria-label="Use default template"/);

    const locked: State = { ...custom, running: true };
    expect(options(locked)).toMatch(/<button[^>]*aria-label="Use default template"[^>]*disabled=""/);
  });

  it('shows the default as the placeholder of an empty box', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    const blank: State = { ...base, options: { ...base.options, filenameTemplate: '' } };
    expect(options(blank)).toContain(`placeholder="${base.filenameTemplateDefault.replace(/"/g, '&quot;')}"`);
  });

  it('warns when the template names no number or title', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    expect(options(base)).not.toContain('files only differ');

    const warned: State = { ...base, options: { ...base.options, filenameTemplate: '{{.Series}}' }, filenameTemplateWarning: 'files only differ by a version suffix.' };
    expect(options(warned)).toContain('files only differ');
  });

  it('puts the default back through the mock and clears the warning', async () => {
    const api = createMockApi({ scenario: 'empty', freeze: true });
    const base = await api.state();
    await api.setOptions({ ...base.options, filenameTemplate: 'fixed' });
    expect((await api.state()).filenameTemplateWarning).not.toBe('');
    await api.setOptions({ ...base.options, filenameTemplate: base.filenameTemplateDefault });
    expect((await api.state()).filenameTemplateWarning).toBe('');
  });
});

describe('templateWarning (mock)', () => {
  it('matches the Go cases', () => {
    for (const ok of ['', '  ', '{{ .Number }}', '{{- .Number}}', '{{printf "%03s" .Number}}', '{{pad .Number 4}}', '{{.Series}} {{.Volume}}']) {
      expect(templateWarning(ok), ok).toBe('');
    }
    expect(templateWarning('{{.Series}}')).not.toBe('');
  });
});

describe('Series folders', () => {
  // the switch's input, as rendered after its label
  function seriesFolderInput(markup: string): string {
    const at = markup.indexOf('>Series folders<');
    return at < 0 ? '' : (markup.slice(at).match(/<input[^>]*>/) ?? [''])[0];
  }

  it('sits in the save group above skip existing, off by default, with its hint', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    const markup = options(base);
    expect(markup).toContain(en('options.seriesFolder.hint').replace("'", '&#x27;'));
    expect(markup.indexOf('>Series folders<')).toBeGreaterThan(markup.indexOf('id="opt-save"'));
    expect(markup.indexOf('>Series folders<')).toBeLessThan(markup.indexOf('>Skip existing files<'));
    expect(seriesFolderInput(markup)).not.toMatch(/checked=""/);
  });

  it('is checked when the option is on, and locked while a run goes', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    const on: State = { ...base, options: { ...base.options, seriesFolder: true } };
    expect(seriesFolderInput(options(on))).toMatch(/checked=""/);
    expect(seriesFolderInput(options({ ...on, running: true }))).toMatch(/disabled=""/);
  });
});

describe('the filename hint and the locked note', () => {
  it('shows the template tokens in the filename hint', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    const markup = options(base);
    expect(markup).toContain('<code>{{.Series}}</code>');
    expect(markup).toContain('<code>{{pad .Number 4}}</code>');
  });

  it('says why the options are locked while a download runs or the series loads', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    expect(options({ ...base, running: true })).toContain('Options are locked while a download runs.');
    expect(options({ ...base, loading: true })).toContain('Options are locked while the series loads.');
  });
});
