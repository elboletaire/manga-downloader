import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { I18nProvider } from './i18n/react';
import { buttonPress, directPress, promptForm, ReportProblem, reportPress } from './ReportProblem';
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
});

describe('ReportProblem with a site no grabber recognises', () => {
  it('is labelled for the site request, with a note that promises no log', () => {
    const html = render({ site: true });
    expect(html).toContain('Request this site');
    expect(html).not.toContain('Report this problem');
    expect(html).toMatch(/<p id="[^"]+" class="report-note" role="status">Opens a public GitHub form in your browser with the link\. Nothing is posted until you submit it\.<\/p>/);
    expect(html).not.toContain('and the log');
  });

  it('keeps the About link labelled as it is, with no note before a press', () => {
    const html = render({ site: true, about: true });
    expect(html).toContain('Report a problem');
    expect(html).not.toContain('Request this site');
    expect(html).toMatch(/<p id="[^"]+" class="report-note" role="status"><\/p>/);
  });
});

describe('the press on a report button', () => {
  it('opens the update prompt with an offer, and copies and reports nothing then', () => {
    expect(buttonPress(true, false)).toEqual({ prompt: true, copies: false });
    expect(buttonPress(true, true)).toEqual({ prompt: true, copies: false });
  });

  it('copies and reports with no offer', () => {
    expect(buttonPress(false, false)).toEqual({ prompt: false, copies: true });
  });

  it('copies nothing for a site request, as no log goes in its form', () => {
    expect(buttonPress(false, true)).toEqual({ prompt: false, copies: false });
    expect(directPress(true).copies).toBe(false);
  });

  it("report it anyway is the direct press: it copies and reports once, whatever the offer", async () => {
    const calls: string[] = [];
    const notice = await reportPress(
      directPress(false).copies ? log : [],
      'https://example.com/naruto',
      false,
      async () => (calls.push('copy'), true),
      () => calls.push('report'),
    );
    expect(calls).toEqual(['copy', 'report']);
    expect(notice).toBe('copied');
  });
});

describe('promptForm', () => {
  const base: Update = { latest: 'v1.13.0', url: 'https://example.com/r', oneClick: false, install: '', download: '' };

  it('picks the one-click form, the manual download, or a phone install', () => {
    expect(promptForm({ ...base, oneClick: true })).toEqual({ form: 'oneClick' });
    expect(promptForm(base)).toEqual({ form: 'manual' });
    expect(promptForm({ ...base, install: 'apk', download: 'https://example.com/a.apk' })).toEqual({
      form: 'phone',
      install: 'apk',
    });
    expect(promptForm({ ...base, install: 'pal' })).toEqual({ form: 'phone', install: 'pal' });
  });
});
