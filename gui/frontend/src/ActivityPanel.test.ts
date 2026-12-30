import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { ActivityPanel } from './ActivityPanel';
import type { LangPref } from './i18n';
import { I18nProvider } from './i18n/react';
import type { BooksControl, ShareControl } from './share';
import type { Failure, Job, State, Summary } from './types';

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

function render(state: Partial<State>, pref: LangPref = '', share: ShareControl = control, books?: BooksControl) {
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref, persist: async () => {}, systemLanguages: ['en-US'] },
      createElement(ActivityPanel, { log: [], onReport: () => undefined, state: state as State, onOpenFolder: () => undefined, files: control, share, books }),
    ),
  );
}

describe('ActivityPanel', () => {
  it('shows the empty state in English by default', () => {
    const html = render({ running: false, summary: null, jobs: [] });
    expect(html).toContain('Nothing downloaded yet.');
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

  it('names the run and the progress of each chapter while it runs', () => {
    const html = render({ running: true, summary: null, jobs: [job], run: { chapters: 1, bundle: false, volumes: false, rows: 1 } });
    expect(html).toContain('This run');
    expect(html).toContain('aria-label="Progress of Ch 1"');
  });

  it('names the last run once nothing runs', () => {
    const html = render({ running: false, summary, jobs: [job], run: { chapters: 1, bundle: false, volumes: false, rows: 1 } });
    expect(html).toContain('Last run');
    expect(html).not.toContain('This run');
  });

  describe('summary buttons', () => {
    const ios = { platform: 'ios' as const, canShare: true, canOpenFiles: true, running: false, jobs: [], options: { outputDir: '' } as State['options'] };

    it('shows Open in Files first and Share second on iOS', () => {
      const html = render({ ...ios, summary });
      expect(html.indexOf('>Share<')).toBeGreaterThan(html.indexOf('Open in Files'));
      expect(html).not.toContain('books-btn');
      expect(html).not.toContain('Add to Books');
    });

    it('shows Open in Files first and Share second on Android', () => {
      const html = render({ ...ios, platform: 'android', summary });
      expect(html.indexOf('>Share<')).toBeGreaterThan(html.indexOf('Open in Files'));
      expect(html).not.toContain('books-btn');
    });
  });

  describe('report a failed run', () => {
    const failure: Failure = { label: 'Chapter 4', reason: 'page 5 returned 404' };
    const report = 'Report this problem';

    it('offers the report when chapters failed', () => {
      expect(render({ running: false, summary: { ...summary, failures: [failure] }, jobs: [] })).toContain(report);
    });

    it('offers the report when the run ended in an error', () => {
      expect(render({ running: false, summary: { ...summary, error: 'disk full' }, jobs: [] })).toContain(report);
    });

    it('leaves the report out of a cancelled run without failures', () => {
      expect(render({ running: false, summary: { ...summary, cancelled: true }, jobs: [] })).not.toContain(report);
    });

    it('leaves the report out while a failed load is shown, as its link would go with this run\'s log', () => {
      const html = render({ running: false, summary: { ...summary, failures: [failure] }, loadError: 'unexpected status 403', jobs: [] });
      expect(html).not.toContain(report);
    });

    it('leaves the report out of a clean run', () => {
      expect(render({ running: false, summary, jobs: [] })).not.toContain(report);
    });
  });

  describe('Add to Books rows', () => {
    const done: Job = { ...job, state: 'done', done: 24 };
    const skipped: Job = { ...job, state: 'skipped', reason: 'already there' };
    const rows = [
      { ...done, title: 'Ch 1', file: 'Ch 1.epub', books: true },
      { ...done, title: 'Ch 2', file: 'Ch 2.epub', books: true },
      { ...skipped, title: 'Ch 3', file: 'Ch 3.epub', books: true },
    ];
    const ios = { platform: 'ios' as const, running: false, summary: null, jobs: rows, run: { bundle: false, chapters: 3 } as State['run'] };
    const idle: BooksControl = { busy: false, error: '', file: '', run: () => undefined };

    it('gives a done row and a skipped row a labelled button', () => {
      const html = render(ios, '', control, idle);
      expect(html).toContain('with-books');
      expect(html).toContain('aria-label="Add Ch 1 to Books"');
      expect(html).toContain('aria-label="Add Ch 3 to Books"');
      expect(html.match(/<button[^>]*job-books/g)).toHaveLength(3);
      expect(html).not.toContain('in Books');
      expect(html).not.toContain('in-books');
    });

    it('shows no Books cell on Android, desktop or a list without books', () => {
      expect(render({ ...ios, platform: 'android' }, '', control, idle)).not.toContain('job-books');
      expect(render({ ...ios, platform: 'desktop' }, '', control, idle)).not.toContain('job-books');
      const plain = { ...ios, jobs: [{ ...done, title: 'Ch 1' }] };
      expect(render(plain, '', control, idle)).not.toContain('with-books');
    });

    it('marks the busy row and disables the others', () => {
      const html = render(ios, '', control, { ...idle, busy: true, file: 'Ch 1.epub' });
      expect(html).toMatch(/aria-label="Add Ch 1 to Books"[^>]*aria-busy="true"/);
      expect(html).toMatch(/aria-disabled="true"[^>]*aria-label="Add Ch 2 to Books"|aria-label="Add Ch 2 to Books"[^>]*aria-disabled="true"/);
      expect(html).not.toMatch(/aria-label="Add Ch 1 to Books"[^>]*aria-disabled/);
    });

    it('shows an error on its own row only', () => {
      const html = render(ios, '', control, { ...idle, error: 'No room', file: 'Ch 2.epub' });
      expect(html.match(/No room/g)).toHaveLength(1);
      const alert = html.indexOf('role="alert"');
      expect(alert).toBeGreaterThan(html.indexOf('>Ch 2<'));
      expect(alert).toBeLessThan(html.indexOf('>Ch 3<'));
      expect(html.match(/role="progressbar"/g)).toHaveLength(1);
      expect(render(ios, '', control, idle).match(/role="progressbar"/g)).toHaveLength(2);
    });

    it('shows a Books error instead of the reason of a skipped row', () => {
      const html = render(ios, '', control, { ...idle, error: 'No room', file: 'Ch 3.epub' });
      expect(html.match(/No room/g)).toHaveLength(1);
      expect(html).not.toContain('job-reason">already there');
      expect(html.indexOf('role="alert"')).toBeGreaterThan(html.indexOf('>Ch 3<'));
      expect(render(ios, '', control, idle)).toContain('job-reason">already there');
    });
  });
});
