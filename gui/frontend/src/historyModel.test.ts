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
  pointerOnClear,
  pointerOnRow,
  pressedClear,
  typedInList,
  withoutEntry,
  tapRemoves,
  DOUBLE_TAP_MS,
  UNLOCK_PX,
  TAP_PX,
  QUIET_MS,
  historyRoom,
  MIN_ROOM_PX,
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

describe("a finger's ×", () => {
  it('drops a tap too soon after a removal', () => {
    expect(tapRemoves(-Infinity, 0)).toBe(true);
    expect(tapRemoves(1000, 1000 + DOUBLE_TAP_MS - 1)).toBe(false);
    expect(tapRemoves(1000, 1000 + DOUBLE_TAP_MS)).toBe(true);
  });

  it('leaves no row active, with or without a place', () => {
    const filtered = typedInList(opened(), 'e');
    expect(filtered.active).toBe(0);
    for (const click of [{ x: 1, y: 1, since: 0 }, undefined]) {
      expect(withoutEntry(filtered, 'e', items[0].url, click, true).active).toBe(-1);
    }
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

describe('Clear history after a removal with the pointer', () => {
  const at = { x: 100, y: 100 };
  const near = (dx: number, dy = 0) => ({ x: at.x + dx, y: at.y + dy });
  const removed = withoutEntry({ ...opened(), active: 2 }, LOADED, items[2].url, at);

  it('ignores clicks and takes no highlight under a still pointer', () => {
    expect(clickedClear(removed, at)).toEqual({ model: removed, cleared: false });
    expect(pointerOnClear(removed, LOADED, at)).toBe(removed);
  });

  it('stays locked through a jitter over several clicks', () => {
    let model = removed;
    for (const [dx, dy] of [[1, 0], [0, -1], [3, 3], [-3, -3], [1, 1]]) {
      model = pointerOnClear(model, LOADED, near(dx, dy));
      // across the button's edge, onto the row above, and back
      model = pointerOnRow(model, LOADED, removed.active, near(dx, dy));
      const clicked = clickedClear(model, near(dx, dy));
      expect([clicked.cleared, clicked.model.armed, clicked.model.active]).toEqual([false, false, removed.active]);
      model = clicked.model;
    }
  });

  it('unlocks after real travel', () => {
    expect(pointerOnClear(removed, LOADED, near(UNLOCK_PX - 1))).toBe(removed);
    const freed = pointerOnClear(removed, LOADED, near(-UNLOCK_PX));
    expect([freed.active, freed.lock]).toEqual([2, null]);
    // the lock is gone, wherever the pointer goes back to
    expect(clickedClear(freed, at).model.armed).toBe(true);
  });

  it('unlocks once the pointer went away over the rows and came back', () => {
    expect(pointerOnRow(removed, LOADED, removed.active, near(0, 1 - UNLOCK_PX)).lock).toEqual(at);
    const left = pointerOnRow(removed, LOADED, removed.active, near(0, -UNLOCK_PX));
    expect(clickedClear(left, near(0, 2)).model.armed).toBe(true);
    expect(pointerOnClear(left, LOADED, near(0, 2)).active).toBe(2);
  });

  it('takes a tap far enough away with no move before it', () => {
    const first = clickedClear(removed, near(-60));
    expect(first.model.armed).toBe(true);
    expect(clickedClear(first.model, near(-60)).cleared).toBe(true);
  });

  it('locks again on a new removal', () => {
    const freed = pointerOnClear(removed, LOADED, near(40));
    const again = withoutEntry(freed, LOADED, items[1].url, near(40));
    expect(clickedClear(again, near(41)).model.armed).toBe(false);
  });

  it('leaves the keys unlocked', () => {
    expect(pressedClear(removed).model.armed).toBe(true);
    expect(highlight(removed, LOADED, 2, true).active).toBe(2);
    const byKeys = withoutEntry({ ...opened(), active: 2 }, LOADED, items[2].url);
    expect(clickedClear(byKeys, at).model.armed).toBe(true);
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

describe('Clear history under a finger', () => {
  const list = openList(
    [
      { title: 'A', url: 'https://example.com/a', date: '' },
      { title: 'B', url: 'https://example.com/b', date: '' },
    ],
    null,
    '',
  );
  const tap = { x: 300, y: 200, reach: TAP_PX };
  const removed = withoutEntry(list, '', 'https://example.com/b', tap);

  it('ignores a tap on the spot of the removal, as far off as a finger lands', () => {
    expect(clickedClear(removed, { x: 300, y: 200 }).model).toBe(removed);
    expect(clickedClear(removed, { x: 300 - (TAP_PX - 1), y: 200 }).model).toBe(removed);
  });

  it('takes a tap TAP_PX away inside the quiet wait', () => {
    const waiting = withoutEntry(list, '', 'https://example.com/b', { ...tap, since: 0 });
    expect(clickedClear(waiting, { x: 300 - TAP_PX, y: 200 }, QUIET_MS - 1).model.armed).toBe(true);
  });

  it('takes a tap away from it, then the next one clears', () => {
    const armed = clickedClear(removed, { x: 180, y: 200 });
    expect(armed.model.armed).toBe(true);
    expect(clickedClear(armed.model, { x: 180, y: 200 }).cleared).toBe(true);
  });
});

describe('historyRoom', () => {
  it('leaves out the foot and a gap under it', () => {
    expect(historyRoom(800, 200, 44)).toBe(544);
  });

  it('never goes under two and a half rows', () => {
    expect(historyRoom(300, 200, 44)).toBe(MIN_ROOM_PX);
  });
});

describe("a finger's run of × taps going on over Clear history", () => {
  const items = [1, 2, 3, 4, 5].map((n) => ({ title: `${n}`, url: `https://example.com/${n}`, date: '' }));
  const spot = { x: 300, y: 200 };

  /** The bottom × tapped every 650 ms: it removes while a row is there, then lands on Clear */
  const run = (taps: number) => {
    let model = openList(items, null, '');
    let now = 0;
    for (let i = 0; i < taps; i++) {
      now = i * 650;
      if (i < 4) model = withoutEntry(model, '', model.items.at(-1)!.url, { ...spot, reach: TAP_PX, since: now });
      else model = clickedClear(model, spot, now).model;
      expect(model.armed).toBe(false);
    }
    return { model, now };
  };

  it('never arms it', () => {
    expect(run(20).model.items).toHaveLength(1);
  });

  it('arms it with a tap after a pause, and clears with the next', () => {
    const { model, now } = run(8);
    expect(clickedClear(model, spot, now + QUIET_MS - 1).model.armed).toBe(false);
    const armed = clickedClear(model, spot, now + QUIET_MS);
    expect(armed.model.armed).toBe(true);
    expect(clickedClear(armed.model, spot, now + QUIET_MS + 600).cleared).toBe(true);
  });

  it("restarts the quiet period with a run's later clicks, which press nothing", () => {
    const { model, now } = run(5);
    const later = clickedClear(model, spot, now + 200, false).model;
    expect(later.lock?.since).toBe(now + 200);
    expect(clickedClear(later, spot, now + QUIET_MS).model.armed).toBe(false);
    expect(clickedClear(model, { x: 100, y: 200 }, now + 200, false).model.armed).toBe(false);
  });
});
