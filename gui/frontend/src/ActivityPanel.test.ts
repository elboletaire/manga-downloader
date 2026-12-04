import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { ActivityPanel } from './ActivityPanel';
import type { LangPref } from './i18n';
import { I18nProvider } from './i18n/react';
import type { ShareControl } from './share';
import type { Job, State, Summary } from './types';

const summary: Summary = {
  dir: '/out',
  cancelled: false,
  saved: 3,
  volumes: 0,
  parts: false,
  bundled: false,
  bundle: '',
  skipped: 0,
  existing: 0,
  booksRemoved: 0,
  failures: [],
  error: '',
};

const job: Job = {
  title: 'Ch 1',
  tags: '',
  number: 1,
  total: 24,
  done: 6,
  state: 'downloading',
  reason: '',
  status: '',
  volume: false,
};

const control: ShareControl = { busy: false, error: '', run: () => undefined };

function render(state: Partial<State>, pref: LangPref = '', share: ShareControl = control) {
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref, persist: async () => {}, systemLanguages: ['en-US'] },
      createElement(ActivityPanel, { state: state as State, onOpenFolder: () => undefined, files: control, share }),
    ),
  );
}

describe('ActivityPanel', () => {
  it('shows the empty state in English by default', () => {
    const html = render({ running: false, summary: null, jobs: [] });
    expect(html).toContain('Nothing downloaded yet.');
  });

  it('shows the empty state in Spanish', () => {
    const html = render({ running: false, summary: null, jobs: [] }, 'es');
    expect(html).toContain('Todavía no se ha descargado nada.');
    expect(html).not.toContain('Nothing downloaded');
  });

  it('labels and words the last summary in Catalan', () => {
    const html = render({ running: false, summary, jobs: [] }, 'ca');
    expect(html).toContain('aria-label="Última descàrrega"');
    expect(html).toContain('<h3>3 desats</h3>');
  });

  it('translates the last download\'s error in Spanish', () => {
    const html = render(
      {
        running: false,
        summary: {
          ...summary,
          bundled: true,
          error: 'no chapter could be downloaded',
          errorMsg: { key: 'errors.noChapterDownloaded', text: 'no chapter could be downloaded' },
        },
        jobs: [],
      },
      'es',
    );
    expect(html).toContain('no se pudo descargar ningún capítulo');
    expect(html).not.toContain('no chapter could be downloaded');
  });

  it('notes the chapters that were already in the folder', () => {
    const html = render({ running: false, summary: { ...summary, existing: 2 }, jobs: [] });
    expect(html).toContain('2 chapters were already in the folder, so they were left out.');
    expect(html).not.toContain('were skipped');
    expect(render({ running: false, summary, jobs: [] })).not.toContain('already in the folder');
  });

  it('shows a volume row and its reason in Spanish', () => {
    const volume: Job = {
      ...job,
      title: 'Vol. 01 · chapters 1–7',
      titleMsg: {
        key: 'job.title.volume',
        args: { volume: 'Vol. 01', first: '1', last: '7' },
        text: 'Vol. 01 · chapters 1–7',
      },
      state: 'failed',
      reason: 'download: x',
      reasonMsg: { key: 'job.reason.download', args: { reason: 'x' }, text: 'download: x' },
    };
    const html = render({ running: true, summary: null, jobs: [volume], run: { chapters: 7, bundle: false, volumes: true, rows: 1 } }, 'es');
    expect(html).toContain('Vol. 01 · capítulos 1–7');
    expect(html).toContain('descarga: x');
  });

  it('translates the window words of a failure line and keeps a core reason as it is', () => {
    const failures = [
      {
        label: 'Chapter 4',
        reason: 'packing: disk full',
        reasonMsg: { key: 'job.reason.packing', args: { reason: 'disk full' }, text: 'packing: disk full' },
      },
      { label: 'Chapter 5', reason: 'page 5 returned 404' },
      {
        label: '',
        reason: 'volumes: x',
        reasonMsg: { key: 'log.volumesFailed', args: { reason: 'x' }, text: 'volumes: x' },
      },
    ];
    const html = render({ running: false, summary: { ...summary, failures }, jobs: [] }, 'ca');
    expect(html).toContain('<strong>Chapter 4</strong><span>empaquetat: disk full</span>');
    expect(html).toContain('<strong>Chapter 5</strong><span>page 5 returned 404</span>');
    expect(html).toContain('<span>volums: x</span>');
  });

  it('titles the running chapters and their progress in Spanish', () => {
    const html = render(
      { running: true, summary: null, jobs: [job], run: { chapters: 1, bundle: false, volumes: false, rows: 1 } },
      'es',
    );
    expect(html).toContain('Esta descarga');
    expect(html).toContain('aria-label="Progreso de Ch 1"');
  });

  describe('summary buttons', () => {
    const ios = { platform: 'ios' as const, canShare: true, canOpenFiles: true, running: false, jobs: [], options: { outputDir: '' } as State['options'] };

    it('leads with a tinted Add to Books, then a plain Open in Files, on iOS with Books', () => {
      const html = render({ ...ios, canAddToBooks: true, summary });
      expect(html).toContain('books-btn');
      expect(html.indexOf('Open in Files')).toBeGreaterThan(html.indexOf('Add to Books'));
      expect(html).not.toContain('>Share<');
      expect(html).toContain('files-plain');
    });

    it('keeps Open in Files first and Share second on iOS without Books', () => {
      const html = render({ ...ios, canAddToBooks: false, summary });
      expect(html.indexOf('>Share<')).toBeGreaterThan(html.indexOf('Open in Files'));
      expect(html).not.toContain('books-btn');
      expect(html).not.toContain('files-plain');
    });

    it('never offers Add to Books on Android, whatever the state says', () => {
      const html = render({ ...ios, platform: 'android', canAddToBooks: true, summary });
      expect(html).not.toContain('books-btn');
      expect(html).not.toContain('Add to Books');
      expect(html).toContain('>Share<');
    });

    it('shows only a tinted Open in Files after Books took every file', () => {
      const html = render({ ...ios, canShare: false, canAddToBooks: false, summary: { ...summary, booksRemoved: 3 } });
      expect(html).toContain('files-btn');
      expect(html).not.toContain('files-plain');
      expect(html).not.toContain('books-btn');
      expect(html).not.toContain('share-btn');
    });

    it('notes the files Books took, singular and plural, and nothing at zero', () => {
      expect(render({ ...ios, summary: { ...summary, booksRemoved: 1 } })).toContain(
        '1 file went to Books and was removed from the app.',
      );
      expect(render({ ...ios, summary: { ...summary, booksRemoved: 3 } })).toContain(
        '3 files went to Books and were removed from the app.',
      );
      expect(render({ ...ios, summary })).not.toContain('went to Books');
    });
  });
});
