import { describe, expect, it } from 'vitest';
import {
  clickedClear,
  closedText,
  filterHistory,
  firstClick,
  highlight,
  historyStep,
  isLinkText,
  isPastedLink,
  latestOnly,
  listView,
  openList,
  pressedClear,
  typedInList,
  withoutEntry,
  type ListModel,
} from './historyModel';
import type { HistoryItem } from './types';

const entry = (title: string, slug: string): HistoryItem => ({
  title,
  url: `https://example.com/manga/${slug}`,
  date: '2026-11-29T21:00:00Z',
});
const items = [entry('One Piece', 'one-piece'), entry('Vinland Saga', 'vinland'), entry('Blue Period', 'blue')];
const LOADED = items[0].url;
const opened = (text = LOADED) => openList(items, null, text);
const press = (model: ListModel | null, text: string, key: string, shiftKey = false) =>
  historyStep(model, text, { key, shiftKey, composing: false, repeat: false }, false);

describe('isLinkText', () => {
  it('takes what starts as http: or https: for a link, anything else for a word', () => {
    for (const text of ['https://x.y/a', ' HTTP:', 'https:']) expect(isLinkText(text)).toBe(true);
    for (const text of ['', 'one', 'http', 'mangadex.org']) expect(isLinkText(text)).toBe(false);
  });
});

describe('filterHistory', () => {
  it('matches the title or the URL, ignoring case', () => {
    expect(filterHistory(items, '')).toEqual(items);
    expect(filterHistory(items, 'vinLAND').map((i) => i.title)).toEqual(['Vinland Saga']);
    expect(filterHistory(items, 'manga/blue').map((i) => i.title)).toEqual(['Blue Period']);
    expect(filterHistory(items, 'zzz')).toEqual([]);
  });
});

describe('opening', () => {
  it('lists everything over a link or an empty box, with nothing highlighted', () => {
    for (const text of ['', LOADED]) {
      const model = opened(text);
      expect(listView(model, text)).toEqual({ shown: items, clearAt: 3 });
      expect(model.active).toBe(-1);
    }
  });

  it('filters by a word already in the box, highlighting the first match', () => {
    const model = opened('vin');
    expect(listView(model, 'vin').shown).toEqual([items[1]]);
    expect(model.active).toBe(0);
  });
});

describe('typing in the open list', () => {
  it('filters by a word and highlights its first match', () => {
    const model = typedInList(opened(), 'blue');
    expect(listView(model, 'blue')).toEqual({ shown: [items[2]], clearAt: -1 });
    expect(model.active).toBe(0);
    expect(typedInList(model, 'zzz').active).toBe(-1);
  });

  it('filters by a link too, highlighting nothing', () => {
    const link = 'https://example.com/manga/v';
    const model = typedInList(opened(), link);
    expect(listView(model, link).shown).toEqual([items[1]]);
    expect(model.active).toBe(-1);
  });

  it('is unfiltered again when emptied', () => {
    const model = typedInList(typedInList(opened(), 'blue'), '');
    expect(listView(model, '')).toEqual({ shown: items, clearAt: 3 });
    expect(model.active).toBe(-1);
  });
});

describe('historyStep', () => {
  it('opens on ↓ and leaves every other key to the field while closed', () => {
    expect(press(null, '', 'ArrowDown')).toEqual({ do: 'open' });
    for (const key of ['ArrowUp', 'Enter', 'Escape', 'Delete']) expect(press(null, '', key)).toEqual({ do: 'none' });
  });

  it('does nothing while busy or composing', () => {
    for (const key of ['ArrowDown', 'ArrowUp', 'Enter', 'Escape', 'Delete']) {
      for (const model of [null, { ...opened(), active: 0 }]) {
        expect(historyStep(model, LOADED, { key, shiftKey: true, composing: false, repeat: false }, true)).toEqual({ do: 'none' });
        expect(historyStep(model, LOADED, { key, shiftKey: true, composing: true, repeat: false }, false)).toEqual({ do: 'none' });
      }
    }
  });

  it('moves over the rows then Clear history, without wrapping', () => {
    expect(press(opened(), LOADED, 'ArrowDown')).toEqual({ do: 'move', active: 0 });
    expect(press({ ...opened(), active: 2 }, LOADED, 'ArrowDown')).toEqual({ do: 'move', active: 3 });
    expect(press({ ...opened(), active: 3 }, LOADED, 'ArrowDown')).toEqual({ do: 'move', active: 3 });
    expect(press({ ...opened(), active: 0 }, LOADED, 'ArrowUp')).toEqual({ do: 'move', active: 0 });
    expect(press(openList([], null, ''), '', 'ArrowDown')).toEqual({ do: 'move', active: -1 });
    expect(press(openList([], null, ''), '', 'ArrowUp')).toEqual({ do: 'move', active: -1 });
  });

  it('loads the highlighted row on Enter and restores on Esc', () => {
    expect(press({ ...opened(), active: 1 }, LOADED, 'Enter')).toEqual({ do: 'pick', index: 1 });
    expect(press({ ...opened(), active: 3 }, LOADED, 'Enter')).toEqual({ do: 'clear' });
    expect(press(opened(), LOADED, 'Escape')).toEqual({ do: 'restore' });
  });

  it('swallows Enter on a word that matches nothing, and lets a link submit', () => {
    expect(press(typedInList(opened(), 'zzz'), 'zzz', 'Enter')).toEqual({ do: 'swallow' });
    expect(press(typedInList(opened(), 'https://a.b/c'), 'https://a.b/c', 'Enter')).toEqual({ do: 'none' });
  });

  it('removes on Shift+Del only, with a row highlighted', () => {
    const on = { ...opened(), active: 1 };
    expect(press(on, LOADED, 'Delete', true)).toEqual({ do: 'remove', index: 1 });
    expect(press(on, LOADED, 'Delete')).toEqual({ do: 'none' });
    expect(press(on, LOADED, 'Backspace', true)).toEqual({ do: 'none' });
    expect(press(opened(), LOADED, 'Delete', true)).toEqual({ do: 'none' });
    expect(press({ ...on, active: 3 }, LOADED, 'Delete', true)).toEqual({ do: 'none' });
  });
});

describe('a held Enter', () => {
  it('neither arms Clear history, nor clears, nor submits the form', () => {
    for (const model of [{ ...opened(), active: 3 }, { ...opened(), active: 3, armed: true }, opened()]) {
      const held = { key: 'Enter', shiftKey: false, composing: false, repeat: true };
      expect(historyStep(model, LOADED, held, false)).toEqual({ do: 'swallow' });
    }
  });
});

describe('a history that cannot be read', () => {
  it('offers Clear history alone', () => {
    const model = openList(null, null, LOADED);
    expect(listView(model, LOADED)).toEqual({ shown: [], clearAt: 0 });
    expect(press(model, LOADED, 'ArrowDown')).toEqual({ do: 'move', active: 0 });
    expect(press({ ...model, active: 0 }, LOADED, 'Enter')).toEqual({ do: 'clear' });
    const cleared = pressedClear(pressedClear(model).model).model;
    expect([cleared.broken, listView(cleared, LOADED).clearAt]).toEqual([false, -1]);
  });
});

describe('closedText', () => {
  it('puts the box back on Esc, whatever it holds', () => {
    const model = openList(items, 'typed', 'typed');
    expect(closedText(model, 'blue', 'escape')).toBe('typed');
    expect(closedText(model, 'https://a.b/c', 'escape')).toBe('typed');
  });

  it('keeps a link and drops a word on leaving', () => {
    expect(closedText(opened(), 'https://a.b/c', 'leave')).toBe('https://a.b/c');
    expect(closedText(opened(), 'blue', 'leave')).toBeNull();
    expect(closedText(opened(), '', 'leave')).toBeNull();
  });
});

describe('isPastedLink', () => {
  it('takes a whole link, not a word or half of one', () => {
    expect(isPastedLink(' https://example.com/a ')).toBe(true);
    for (const text of ['one', 'https:', 'https://exam']) expect(isPastedLink(text)).toBe(false);
  });
});

describe('removing', () => {
  const without = (active: number, url: string, text = LOADED, model = opened()) =>
    withoutEntry({ ...model, active }, text, url);

  it('keeps the highlight in place, on the row that moved up', () => {
    expect(without(0, items[0].url).active).toBe(0);
    expect(without(1, items[1].url).active).toBe(1);
    expect(without(2, items[2].url).active).toBe(1);
  });

  it('highlights nothing once no row is left, never Clear history', () => {
    const filtered = typedInList(opened(), 'blue');
    const after = without(0, items[2].url, 'blue', filtered);
    expect(listView(after, 'blue')).toEqual({ shown: [], clearAt: -1 });
    expect(after.active).toBe(-1);
    expect(without(0, LOADED, LOADED, openList([items[0]], null, LOADED)).active).toBe(-1);
  });
});

describe('Clear history', () => {
  it('takes two presses', () => {
    const first = pressedClear({ ...opened(), active: 3 });
    expect([first.cleared, first.model.armed, first.model.items.length]).toEqual([false, true, 3]);
    const second = pressedClear(first.model);
    expect([second.cleared, second.model.armed, second.model.items.length, second.model.active]).toEqual([
      true,
      false,
      0,
      -1,
    ]);
  });

  it('is disarmed by moving off it or typing', () => {
    const armed = pressedClear({ ...opened(), active: 3 }).model;
    expect(highlight(armed, LOADED, 3, false).armed).toBe(true);
    expect(highlight(armed, LOADED, 2, true).armed).toBe(false);
    expect(typedInList(armed, '').armed).toBe(false);
  });
});

describe('Clear history after a removal', () => {
  const removed = withoutEntry({ ...opened(), active: 2 }, LOADED, items[2].url);

  it('ignores clicks until the pointer moves over it', () => {
    expect(clickedClear(removed)).toEqual({ model: removed, cleared: false });
    const byKeys = highlight(removed, LOADED, 2, true);
    expect(clickedClear(byKeys).model.armed).toBe(false);
    expect(clickedClear(highlight(removed, LOADED, 0, false)).model.armed).toBe(false);
    expect(clickedClear(highlight(removed, LOADED, 2, false)).model.armed).toBe(true);
  });

  it('still takes the keys', () => {
    expect(pressedClear(removed).model.armed).toBe(true);
  });
});

describe('firstClick', () => {
  it('refuses the second click of a double-click', () => {
    expect([0, 1, 2, 3].map((detail) => firstClick({ detail }))).toEqual([true, true, false, false]);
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
