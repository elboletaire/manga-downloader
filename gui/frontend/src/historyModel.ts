// The URL box's history list as pure steps, so its keys and states are tested
// without a DOM. While it's open the box is a search box: only a link is a link.

import { isSeriesUrl } from './autoLoad';
import type { HistoryItem } from './types';

/** Whether the box's text is a link being typed; anything else is a word that filters */
export function isLinkText(text: string): boolean {
  return /^https?:/i.test(text.trim());
}

/** Whether a paste into the open list is a link to load rather than a filter */
export function isPastedLink(text: string): boolean {
  return isSeriesUrl(text.trim(), { pasted: true });
}

/** The entries whose title or URL holds query, ignoring case; all of them for "" */
export function filterHistory(items: HistoryItem[], query: string): HistoryItem[] {
  const q = query.trim().toLowerCase();
  if (q === '') return items;
  return items.filter((i) => i.title.toLowerCase().includes(q) || i.url.toLowerCase().includes(q));
}

export interface Point {
  x: number;
  y: number;
  /** How far from it counts as moved on purpose, UNLOCK_PX when absent */
  reach?: number;
  /** A finger's lock only: when it was last tapped, as it also wears off (QUIET_MS) */
  since?: number;
}

/** How far from the removal's click the pointer counts as moved on purpose, beyond a shaky hand's reach */
export const UNLOCK_PX = 12;

/** The same for a finger, which rarely lands twice on one spot: half a 44 px target and a little */
export const TAP_PX = 24;

/** How long the spot must go untapped for Clear history to take a finger on it */
export const QUIET_MS = 1000;

/** A × tapped this soon after a removal is a double tap, which must not take the next row too */
export const DOUBLE_TAP_MS = 300;

/** Whether a × tapped at now removes, with the last removal at last */
export function tapRemoves(last: number, now: number): boolean {
  return now - last >= DOUBLE_TAP_MS;
}

const distance = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y);

/** Whether Clear history takes the pointer at point */
export function clearFree(lock: Point | null, point: Point): boolean {
  return lock === null || distance(lock, point) >= (lock.reach ?? UNLOCK_PX);
}

/** The open list; a closed one is null */
export interface ListModel {
  items: HistoryItem[];
  /** What the box's state held at opening (null: the backend's URL), to put back */
  held: string | null;
  /** The text the box showed at opening */
  before: string;
  /** Whether the box's text filters the list */
  filtering: boolean;
  /** The highlighted row, the list's length for Clear history, -1 for none */
  active: number;
  /** Clear history was pressed once */
  armed: boolean;
  /** Set by a removal with the pointer, as Clear history may slide under it: its clicks wait for real travel */
  lock: Point | null;
  /** The history can't be read: there is nothing to list, only to clear */
  broken: boolean;
  /** The highlight moved by other than the pointer, so it scrolls into view */
  scroll: boolean;
}

/** The rows for the box's text, and the slot Clear history takes after them, -1 when it doesn't show */
export function listView(model: ListModel, text: string): { shown: HistoryItem[]; clearAt: number } {
  const query = model.filtering ? text.trim() : '';
  const shown = filterHistory(model.items, query);
  const clearable = model.items.length > 0 || model.broken;
  return { shown, clearAt: clearable && query === '' ? shown.length : -1 };
}

/** The list opened over a box showing text: a word already there filters. A null history can't be read */
export function openList(history: HistoryItem[] | null, held: string | null, text: string): ListModel {
  const items = history ?? [];
  const filtering = text.trim() !== '' && !isLinkText(text);
  const found = filtering && filterHistory(items, text).length > 0;
  const broken = history === null;
  return { items, held, before: text, filtering, active: found ? 0 : -1, armed: false, lock: null, broken, scroll: true };
}

/** The list after the box's text changed to text: a word highlights its first match */
export function typedInList(model: ListModel, text: string): ListModel {
  const word = text.trim() !== '' && !isLinkText(text);
  const found = word && filterHistory(model.items, text).length > 0;
  return { ...model, filtering: true, active: found ? 0 : -1, armed: false, scroll: true };
}

export function highlight(model: ListModel, text: string, index: number, scroll: boolean): ListModel {
  const armed = model.armed && index === listView(model, text).clearAt;
  return { ...model, active: index, armed, scroll };
}

/** The pointer moved over Clear history, which highlights it once it's free */
export function pointerOnClear(model: ListModel, text: string, point: Point): ListModel {
  const { clearAt } = listView(model, text);
  if (clearAt < 0 || !clearFree(model.lock, point)) return model;
  if (model.lock === null && model.active === clearAt) return model;
  return { ...highlight(model, text, clearAt, false), lock: null };
}

/** The pointer moved over a row, which highlights it and frees Clear history once it's far enough */
export function pointerOnRow(model: ListModel, text: string, index: number, point: Point): ListModel {
  const lock = clearFree(model.lock, point) ? null : model.lock;
  if (index === model.active && lock === model.lock) return model;
  return { ...highlight(model, text, index, false), lock };
}

/** The list without url's entry; the highlight keeps its place, on the row that moved up.
 *  click is where the pointer removed it, absent for the keys; a finger leaves no row looking selected */
export function withoutEntry(model: ListModel, text: string, url: string, click?: Point, finger = false): ListModel {
  const at = listView(model, text).shown.findIndex((i) => i.url === url);
  const lock = click ?? model.lock;
  const next = { ...model, items: model.items.filter((i) => i.url !== url), armed: false, lock, scroll: true };
  const left = listView(next, text).shown.length;
  return { ...next, active: finger || at < 0 ? -1 : Math.min(at, left - 1) };
}

/** A press of Clear history: the first arms it, the second empties the list */
export function pressedClear(model: ListModel): { model: ListModel; cleared: boolean } {
  if (!model.armed) return { model: { ...model, armed: true }, cleared: false };
  return { model: { ...model, items: [], armed: false, broken: false, active: -1 }, cleared: true };
}

/** Whether a click is a first one: the second of a double-click must not count again */
export function firstClick({ detail }: { detail: number }): boolean {
  return detail <= 1;
}

/** A click of Clear history at point (a tap has no move before it), which does nothing while it's locked.
 *  A tap on a finger's lock restarts its quiet period while it lasts, whether or not it's a first one */
export function clickedClear(model: ListModel, point: Point, now = 0, first = true): { model: ListModel; cleared: boolean } {
  const { lock } = model;
  if (lock !== null && !clearFree(lock, point)) {
    if (lock.since === undefined) return { model, cleared: false };
    if (now - lock.since < QUIET_MS) return { model: { ...model, lock: { ...lock, since: now } }, cleared: false };
  }
  return first ? pressedClear({ ...model, lock: null }) : { model, cleared: false };
}

/** What the box's state holds after a dismissal: Esc always restores, any other keeps a link */
export function closedText(model: ListModel, text: string, by: 'escape' | 'leave'): string | null {
  return by === 'leave' && isLinkText(text) ? text : model.held;
}

/** What a key in the box does; none leaves it to the field, swallow takes it and does nothing */
export type HistoryStep =
  | { do: 'open' }
  | { do: 'move'; active: number }
  | { do: 'restore' }
  | { do: 'pick'; index: number }
  | { do: 'remove'; index: number }
  | { do: 'clear' }
  | { do: 'swallow' }
  | { do: 'none' };

export function historyStep(
  model: ListModel | null,
  text: string,
  { key, shiftKey, composing, repeat }: { key: string; shiftKey: boolean; composing: boolean; repeat: boolean },
  busy: boolean,
): HistoryStep {
  // an input method's Enter confirms its own text
  if (busy || composing) return { do: 'none' };
  if (model === null) return key === 'ArrowDown' ? { do: 'open' } : { do: 'none' };
  const { shown, clearAt } = listView(model, text);
  const last = clearAt >= 0 ? clearAt : shown.length - 1;
  const onRow = model.active >= 0 && model.active < shown.length;
  switch (key) {
    case 'ArrowDown':
      return { do: 'move', active: Math.min(model.active + 1, last) };
    case 'ArrowUp':
      return { do: 'move', active: Math.min(Math.max(model.active - 1, 0), last) };
    case 'Escape':
      return { do: 'restore' };
    case 'Delete':
      return shiftKey && onRow ? { do: 'remove', index: model.active } : { do: 'none' };
    case 'Enter':
      // a held key must not arm and then clear, or go on to submit
      if (repeat) return { do: 'swallow' };
      if (onRow) return { do: 'pick', index: model.active };
      if (clearAt >= 0 && model.active === clearAt) return { do: 'clear' };
      // a word never submits the form, which would reject it as a link
      return isLinkText(text) ? { do: 'none' } : { do: 'swallow' };
    default:
      return { do: 'none' };
  }
}

/** The least height of the phone's rows, one: a landscape keyboard leaves no more */
export const MIN_ROOM_PX = 56;

/** How tall the phone's rows may be between the list's top and limit, leaving the foot and a gap under it */
export function historyRoom(limit: number, top: number, foot: number): number {
  return Math.max(MIN_ROOM_PX, Math.floor(limit - top - foot - 12));
}

/** A read of the history that a close, or a newer read, leaves stale: start() tells whether it still counts */
export function latestOnly() {
  let last = 0;
  return {
    start: () => {
      const mine = ++last;
      return () => mine === last;
    },
    cancel: () => {
      last++;
    },
  };
}
