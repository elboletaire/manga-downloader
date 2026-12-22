import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { createMockApi } from './mock';
import { CLEAR_ID, HINT_ID, URL_HISTORY_ID, UrlHistoryList, historyDate, inUrlBox, type UrlHistory } from './UrlHistory';
import type { HistoryItem } from './types';

const items: HistoryItem[] = [
  { title: 'One Piece', url: 'https://example.com/manga/one-piece', date: '2026-11-29T21:00:00Z' },
  { title: 'Vinland Saga', url: 'https://other.org/vinland', date: '2026-11-28T09:30:00Z' },
];

describe('historyDate', () => {
  it("writes the date in the window's language, and nothing for a date that doesn't parse", () => {
    expect(historyDate('2026-11-29T12:00:00Z', 'en')).toBe('Nov 29, 2026');
    expect(historyDate('2026-11-29T12:00:00Z', 'ja')).toBe('2026/11/29');
    expect(historyDate('not a date', 'en')).toBe('');
  });
});

describe('inUrlBox', () => {
  it('tells a press in the URL box from one outside it', () => {
    const closest = vi.fn((selector: string) => (selector === '.url-box' ? {} : null));
    expect(inUrlBox({ closest } as unknown as EventTarget)).toBe(true);
    expect(inUrlBox({ closest: () => null } as unknown as EventTarget)).toBe(false);
    expect(inUrlBox(null)).toBe(false);
  });
});

describe('UrlHistoryList', () => {
  const render = (patch: Partial<UrlHistory>) => {
    const history: UrlHistory = {
      open: true,
      mobile: false,
      empty: false,
      broken: false,
      shown: items,
      active: -1,
      clear: { shown: true, active: false, armed: false },
      said: '',
      answer: '',
      activeId: undefined,
      scroll: false,
      toggle: () => {},
      leave: () => {},
      shut: () => {},
      typed: () => {},
      onKeyDown: () => false,
      pick: () => {},
      remove: () => {},
      pressClear: () => {},
      clickClear: () => {},
      hover: () => {},
      overClear: () => {},
      ...patch,
    };
    return renderToStaticMarkup(createElement(UrlHistoryList, { history }));
  };

  it('keeps the id the field points at, with entries or without', () => {
    for (const patch of [{}, { shown: [] }]) {
      expect(render(patch)).toContain(`id="${URL_HISTORY_ID}"`);
    }
  });

  it('tells an empty history from a filter that matches nothing', () => {
    expect(render({ shown: [], empty: true })).toContain('No past series yet.');
    expect(render({ shown: [] })).toContain('No past series match.');
  });

  it('is one listbox, with Clear history as its last option', () => {
    const html = render({ clear: { shown: true, active: true, armed: false } });
    expect(html.match(/role="listbox"/g)).toHaveLength(1);
    expect(html).toContain(`id="${CLEAR_ID}" role="option" aria-selected="true"`);
    expect(html).toContain(`id="${HINT_ID}"`);
    expect(render({ clear: { shown: true, active: true, armed: true } })).toContain('Press again to clear everything');
    expect(render({ clear: { shown: false, active: false, armed: false } })).not.toContain(CLEAR_ID);
  });

  it('has no foot with nothing to remove or clear', () => {
    const none = { shown: false, active: false, armed: false };
    expect(render({ shown: [], clear: none })).not.toContain('url-history-foot');
  });

  it('offers to clear a history that cannot be read', () => {
    const html = render({ shown: [], empty: true, broken: true });
    expect(html).toContain('t be read.');
    expect(html).toContain(CLEAR_ID);
    expect(html).not.toContain(HINT_ID);
  });

  it('shows the URL of an untitled entry once', () => {
    const url = 'https://example.com/manga/untitled';
    const html = render({ shown: [{ title: '', url, date: '2026-11-29T18:00:00Z' }] });
    expect(html.split(url)).toHaveLength(2);
  });
});

describe("the mock's history", () => {
  it('has enough entries to scroll, one untitled, and none with &nohistory', async () => {
    const all = await createMockApi().history();
    expect(all).toHaveLength(10);
    expect(all.filter((i) => i.title === '')).toHaveLength(1);
    expect(await createMockApi({ noHistory: true }).history()).toEqual([]);
  });

  it('forgets one entry, then all of them, without touching the next mock', async () => {
    const api = createMockApi();
    const [first] = await api.history();
    await api.removeHistory(first.url);
    expect((await api.history()).map((i) => i.url)).not.toContain(first.url);
    await api.clearHistory();
    expect(await api.history()).toEqual([]);
    expect(await createMockApi().history()).toHaveLength(10);
  });
});

describe('UrlHistoryList on a phone', () => {
  const render = (patch: Partial<UrlHistory>) =>
    renderToStaticMarkup(
      createElement(UrlHistoryList, {
        history: {
          open: true,
          mobile: true,
          shown: items,
          active: -1,
          clear: { shown: true, active: false, armed: false },
          ...patch,
        } as UrlHistory,
      }),
    );

  it('names a × on every row for a screen reader, beside the option', () => {
    const markup = render({});
    expect(markup).toContain('aria-label="Remove One Piece"');
    expect(markup).not.toContain('aria-hidden="true" class="url-history-remove"');
    expect(markup).toContain(`id="${URL_HISTORY_ID}-0" role="option" aria-selected="false" class="url-history-text"`);
  });

  it('takes the taps outside on a backdrop', () => {
    expect(render({})).toContain('class="url-history-backdrop"');
  });

  it('has no key hint, and no foot with nothing to clear', () => {
    expect(render({})).not.toContain(HINT_ID);
    expect(render({ clear: { shown: false, active: false, armed: false } })).not.toContain('url-history-foot');
  });
});
