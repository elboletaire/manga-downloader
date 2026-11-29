import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { createMockApi, templateWarning } from './mock';
import { avifEpubHint, convertPdfHint } from './convertImages';
import { createT } from './i18n';
import { I18nProvider } from './i18n/react';
import { OptionsPanel, packHints } from './OptionsPanel';
import type { State } from './types';

const en = createT('en');
const PACK_HINTS = packHints(en);
const VOLUMES_HINT_NOT_LOADED = en('options.packHint.volumesNotLoaded');

describe('GPU workers', () => {
  it('offers 4 and 8, keeps a custom count, and warns about memory exhaustion', async () => {
    const base = await createMockApi().state();
    const markup = options({ ...base, options: { ...base.options, gpuWorkers: 7 } });
    expect(markup).toContain('GPU workers');
    for (const n of [4, 8]) expect(markup).toContain(`value="${n}"`);
    for (const n of [12, 16]) expect(markup).not.toContain(`value="${n}"`);
    expect(markup).not.toContain('1–64');
    expect(markup).toContain('may crash the app or your system');
    expect(markup).toContain('Custom worker count');
    expect(markup).toContain('value="7"');
  });

  it('offers CPU and GPU and disables GPU worker fields in CPU mode', async () => {
    const base = await createMockApi().state();
    const markup = options({ ...base, options: { ...base.options, cpuOnly: true } });
    expect(markup).toContain('Processor');
    expect(markup).toMatch(/<input[^>]*checked=""[^>]*value="cpu"/);
    expect(markup).toContain('value="gpu"');
    expect(markup).toMatch(/<fieldset[^>]*disabled=""[^>]*><legend>GPU workers/);
    expect(markup).toContain('CPU processes images without GPU helpers.');
  });

  it('locks worker controls while downloading', async () => {
    const base = await createMockApi().state();
    const markup = options({ ...base, running: true });
    expect(markup).toMatch(/<fieldset[^>]*disabled=""[^>]*><legend>GPU workers/);
    expect(markup).toMatch(/<input[^>]*disabled=""[^>]*value="4"/);
  });
});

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

describe('Manhwa PDF section', () => {
  it('shows the phone-width option and the reader limitation', async () => {
    const base = await createMockApi().state();
    const markup = options({ ...base, options: { ...base.options, format: 'pdf', manhwa: true } });
    expect(markup).toContain('Manhwa / vertical scroll');
    expect(markup).toContain('Continuous-scroll PDF');
    expect(markup).toContain('enable Vertical Scrolling');
    expect(markup).toMatch(/role="switch"[^>]*checked=""/);
  });
});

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

  it('is checked and locked, with the EPUB hint, when the format is EPUB', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    const state: State = { ...base, options: { ...base.options, format: 'epub', convertImages: 'none' } };
    const markup = options(state);
    expect(avifInput(markup)).toMatch(/checked=""/);
    expect(avifInput(markup)).toMatch(/disabled=""/);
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
    expect(markup).toContain(convertPdfHint(en).replace("'", '&#x27;'));
  });

  it('follows the saved value for the other formats', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    const state: State = { ...base, options: { ...base.options, format: 'cbz', convertImages: 'none' } };
    const markup = options(state);
    expect(avifInput(markup)).not.toMatch(/checked=""/);
    expect(avifInput(markup)).not.toMatch(/disabled=""/);
    expect(markup).not.toContain(avifEpubHint(en).replace("'", '&#x27;'));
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

describe('translation', () => {
  // the panel inside a provider, as App renders it
  function optionsIn(lang: 'es' | 'ca', state: State): string {
    return renderToStaticMarkup(
      createElement(
        I18nProvider,
        { pref: lang, persist: () => Promise.resolve() },
        createElement(OptionsPanel, {
          state,
          onOptions: () => Promise.resolve(),
          onChooseFolder: () => Promise.resolve(),
          onError: () => undefined,
        }),
      ),
    );
  }

  it('renders the labels, hints and template tokens in Spanish', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    const state: State = { ...base, options: { ...base.options, packAs: 'volumes', filenameTemplate: '{{.Series}}' } };
    const markup = optionsIn('es', state);
    expect(markup).toContain('Empaquetar como');
    expect(markup).toContain('Un archivo por volumen');
    expect(markup).toContain('<code>{{.Series}}</code>');
    expect(markup).toContain('aria-label="Usar la plantilla por defecto"');
  });

  it('renders the labels and hints in Catalan', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    const markup = optionsIn('ca', { ...base, running: true });
    expect(markup).toContain('Les opcions estan bloquejades mentre hi ha una descàrrega.');
    expect(markup).toContain('Converteix a JPEG');
  });
});
