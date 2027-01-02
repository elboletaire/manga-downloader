import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { I18nProvider } from './i18n/react';
import { ReportProblem, reportChoice, reportPress } from './ReportProblem';
import type { LogLine, Update } from './types';

const log: LogLine[] = [
  { level: 'info', text: 'Loaded Naruto: 2 chapters' },
  { level: 'error', text: 'site check: timed out' },
];

describe('reportPress', () => {
  it('copies the log before it opens the form, and says it landed', async () => {
    const calls: string[] = [];
    const copy = async (text: string) => {
      calls.push(`copy ${text}`);
      return true;
    };
    const onReport = (url: string, library: boolean) => calls.push(`report ${url} ${library}`);

    const notice = reportPress(log, 'https://example.com/naruto', false, copy, onReport);
    expect(calls).toEqual([
      'copy Loaded Naruto: 2 chapters\nERROR: site check: timed out',
      'report https://example.com/naruto false',
    ]);
    expect(await notice).toBe('copied');
  });

  it('says the copy was refused, and still opens the form', async () => {
    const reports: string[] = [];
    const notice = await reportPress(log, '', true, async () => false, (url, library) => reports.push(`${url}|${library}`));
    expect(notice).toBe('failed');
    expect(reports).toEqual(['|true']);
  });

  it('opens the form with nothing copied and claims no copy when the log is empty', async () => {
    const copied: string[] = [];
    const reports: string[] = [];
    const notice = await reportPress([], 'https://example.com/naruto', false, async (text) => (copied.push(text), true), (url) =>
      reports.push(url),
    );
    expect(notice).toBe('');
    expect(copied).toEqual([]);
    expect(reports).toEqual(['https://example.com/naruto']);
  });
});

function render(props: Partial<Parameters<typeof ReportProblem>[0]> = {}, lang: 'en' | 'es' = 'en') {
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref: lang, persist: async () => undefined, systemLanguages: ['en-US'] },
      createElement(ReportProblem, { log, url: 'https://example.com/naruto', onReport: () => undefined, ...props }),
    ),
  );
}

describe('ReportProblem', () => {
  it('is a button named for the report, with the note described by it and no notice yet', () => {
    const html = render();
    expect(html).toMatch(/<button type="button" class="btn ghost report-btn" aria-describedby="[^"]+">/);
    expect(html).toContain('Report this problem');
    expect(html).toMatch(/<p id="[^"]+" class="report-note" role="status">Opens a public GitHub form/);
  });

  it('is smaller in a summary', () => {
    expect(render({ small: true })).toContain('class="btn ghost small report-btn"');
  });

  it('is a text button with no note before the press in About', () => {
    const html = render({ about: true });
    expect(html).toMatch(/<button type="button" class="report-link" aria-describedby="[^"]+">Report a problem<\/button>/);
    expect(html).toMatch(/<p id="[^"]+" class="report-note" role="status"><\/p>/);
  });

  it('translates its button and note', () => {
    const html = render({}, 'es');
    expect(html).toContain('Informar de este problema');
    expect(html).toContain('No se publica nada hasta que lo envíes.');
  });

  it('asks for the site when the load says the site is not recognised', () => {
    expect(render({ siteUnknown: true })).toContain('Request this site');
    expect(render({ siteUnknown: true })).not.toContain('Report this problem');
  });
});

describe('reportChoice', () => {
  it('offers the update when a newer release is known, and the form otherwise', () => {
    expect(reportChoice(false, true)).toBe('update');
    expect(reportChoice(false, false)).toBe('form');
  });

  it('asks for the site even when a newer release is known', () => {
    expect(reportChoice(true, true)).toBe('site');
    expect(reportChoice(true, false)).toBe('site');
  });
});
