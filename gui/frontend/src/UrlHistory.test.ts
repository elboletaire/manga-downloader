import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { createMockApi } from './mock';
import {
  URL_HISTORY_ID,
  UrlHistoryList,
  filterHistory,
  historyDate,
  historyStep,
  inUrlBox,
  latestOnly,
  type UrlHistory,
} from './UrlHistory';
import type { HistoryItem } from './types';

const items: HistoryItem[] = [
  { title: 'One Piece', url: 'https://example.com/manga/one-piece', date: '2026-11-29T21:00:00Z' },
  { title: 'Vinland Saga', url: 'https://other.org/vinland', date: '2026-11-28T09:30:00Z' },
];

describe('filterHistory', () => {
  it('matches the title or the URL, ignoring case, and keeps everything for nothing typed', () => {
    expect(filterHistory(items, '')).toEqual(items);
    expect(filterHistory(items, 'vinLAND').map((i) => i.title)).toEqual(['Vinland Saga']);
    expect(filterHistory(items, 'example.com').map((i) => i.title)).toEqual(['One Piece']);
    expect(filterHistory(items, 'zzz')).toEqual([]);
  });
});

describe('historyStep', () => {
  it('opens on ↓ and leaves every other key to the field while closed', () => {
    expect(historyStep('ArrowDown', false, -1, 0)).toEqual({ do: 'open' });
    for (const key of ['ArrowUp', 'Enter', 'Escape', 'a']) {
      expect(historyStep(key, false, -1, 2)).toEqual({ do: 'none' });
    }
  });

  it('moves the highlight within the list, picks it on Enter and closes on Esc', () => {
    expect(historyStep('ArrowDown', true, -1, 2)).toEqual({ do: 'move', active: 0 });
    expect(historyStep('ArrowDown', true, 1, 2)).toEqual({ do: 'move', active: 1 });
    expect(historyStep('ArrowUp', true, 1, 2)).toEqual({ do: 'move', active: 0 });
    expect(historyStep('ArrowUp', true, 0, 2)).toEqual({ do: 'move', active: 0 });
    expect(historyStep('Enter', true, 1, 2)).toEqual({ do: 'pick', index: 1 });
    expect(historyStep('Escape', true, 1, 2)).toEqual({ do: 'close' });
  });

  it('lets Enter load the typed link when nothing is highlighted', () => {
    expect(historyStep('Enter', true, -1, 2)).toEqual({ do: 'none' });
  });
});

describe('historyDate', () => {
  it("writes the date in the window's language, and nothing for a date that doesn't parse", () => {
    expect(historyDate('2026-11-29T12:00:00Z', 'en')).toBe('Nov 29, 2026');
    expect(historyDate('2026-11-29T12:00:00Z', 'ja')).toBe('2026/11/29');
    expect(historyDate('not a date', 'en')).toBe('');
  });
});

describe('latestOnly', () => {
  it('drops a read that a close or a newer read overtook', () => {
    const reads = latestOnly();
    const first = reads.start();
    expect(first()).toBe(true);
    const second = reads.start();
    expect([first(), second()]).toEqual([false, true]);
    reads.cancel();
    expect(second()).toBe(false);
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
      empty: false,
      shown: items,
      active: -1,
      toggle: () => {},
      close: () => {},
      typed: () => {},
      onKeyDown: () => false,
      pick: () => {},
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

  it('shows the URL of an untitled entry once', () => {
    const url = 'https://example.com/manga/untitled';
    const html = render({ shown: [{ title: '', url, date: '2026-11-29T18:00:00Z' }] });
    expect(html.split(url)).toHaveLength(2);
  });
});

describe("the mock's history", () => {
  it('has enough entries to scroll, one untitled, and none with &nohistory', async () => {
    const all = await createMockApi().history();
    expect(all.length).toBeGreaterThanOrEqual(8);
    expect(all.filter((i) => i.title === '')).toHaveLength(1);
    expect(await createMockApi({ noHistory: true }).history()).toEqual([]);
  });
});
