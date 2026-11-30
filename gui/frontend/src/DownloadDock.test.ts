import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { I18nProvider } from './i18n/react';
import { DownloadDock } from './DownloadDock';
import { createMockApi } from './mock';
import type { Chapter, State } from './types';

async function render(lang: 'en' | 'es' | 'ca', over: Partial<State> = {}, error = ''): Promise<string> {
  const state = { ...(await createMockApi('loaded').state()), ...over };
  const chapters: Chapter[] = [];
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref: lang, persist: async () => {} },
      createElement(DownloadDock, { state, error, chapters, selected: [], onStart: () => {}, onCancel: () => {} }),
    ),
  );
}

describe('DownloadDock', () => {
  it('updates the same counters through downloading, preparation, and writing', async () => {
    const first = { downloaded: 1, chapters: 24, prepared: 0, written: 0, images: 0, files: 0, fileTotal: 1 };
    const one = await render('en', { running: true, progress: first });
    const two = await render('en', { running: true, progress: { ...first, downloaded: 2 } });
    expect(one).toContain('Downloaded chapters: 1/24');
    expect(two).toContain('Downloaded chapters: 2/24');
    expect(two).not.toContain('Downloaded chapters: 1/24');
    const preparing = await render('en', { running: true, progress: { ...first, downloaded: 24, prepared: 17, images: 200 } });
    expect(preparing).toContain('Prepared images: 17/200');
    expect(preparing).toContain('Creating output: 0/200 images');
    const writing = await render('en', { running: true, progress: { ...first, downloaded: 24, prepared: 200, written: 81, images: 200 } });
    expect(writing).toContain('Creating output: 81/200 images');
    expect(writing).toContain('Saved files: 0/1');
    expect((writing.match(/class="progress-counts"/g) ?? []).length).toBe(1);
  });

  it('shows the idle dock in the chosen language', async () => {
    const es = await render('es');
    expect(es).toContain('Descargar ');
    expect(es).toContain('Archivos CBZ en');
    const ca = await render('ca');
    expect(ca).toContain('Descarrega ');
    expect(ca).toContain('Fitxers CBZ a');
  });

  it('translates the running progress and the cancelling state', async () => {
    const running = { running: true, run: { chapters: 4, bundle: false, volumes: false, rows: 0 }, jobs: [] };
    const es = await render('es', { ...running, cancelling: true });
    expect(es).toContain('Terminando los capítulos en curso');
    expect(es).toContain('Cancelando…');
    const ca = await render('ca', running);
    expect(ca).toContain('0 de 4 capítols acabats');
    expect(ca).toContain('Cancel·la');
  });

  it('translates the refused download', async () => {
    expect(await render('es', {}, 'disco lleno')).toContain('No se puede descargar: disco lleno');
  });
});
