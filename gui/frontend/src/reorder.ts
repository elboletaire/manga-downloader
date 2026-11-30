// Moving the Library's rows: where a pointer drop lands, where a key on a handle
// moves a row, and what the live region says after a move. Pure: the list
// measures its rows and passes the extents in; nothing here touches the DOM.

import type { T } from './i18n';

/** A row's vertical extent, as getBoundingClientRect gives it */
export interface Extent {
  top: number;
  bottom: number;
}

/**
 * The row a pointer at y is over, as a position: the first row whose bottom is
 * below y, so uneven heights work. A pointer in the gap under a row lands on the
 * next one; above the first row is 0, below the last is the last.
 */
export function targetIndex(rows: readonly Extent[], y: number): number {
  const at = rows.findIndex((row) => y < row.bottom);

  return at === -1 ? Math.max(rows.length - 1, 0) : at;
}

/** The list with the item at from taken out and put back at to, clamped to the list */
export function moveTo<Item>(
  list: readonly Item[],
  from: number,
  to: number,
): Item[] {
  const next = [...list];
  if (from < 0 || from >= next.length) {
    return next;
  }
  const [item] = next.splice(from, 1);
  next.splice(Math.min(Math.max(to, 0), next.length), 0, item);

  return next;
}

/**
 * Where a key on a row's handle takes the row: one place up or down with the
 * arrows, the ends with Home and End. from when it stays where it is, undefined
 * for a key that doesn't move rows at all.
 */
export function keyTarget(key: string, from: number, count: number): number | undefined {
  switch (key) {
    case 'ArrowUp':
      return Math.max(from - 1, 0);
    case 'ArrowDown':
      return Math.min(from + 1, count - 1);
    case 'Home':
      return 0;
    case 'End':
      return Math.max(count - 1, 0);
    default:
      return undefined;
  }
}

/** What the live region says after a row moves: its name, where it is now, of how many */
export function movedText(t: T, name: string, position: number, count: number): string {
  return t('library.live.moved', { name, position, count });
}

/**
 * The edge of row index that a drop line is drawn on, for a row moving from from
 * to to: a row moving down lands after its target, so the line goes under it; a
 * row moving up lands before it, so the line goes over it. null for every other
 * row, and where the row stays.
 */
export function dropEdge(from: number, to: number, index: number): 'top' | 'bottom' | null {
  if (index !== to || to === from) {
    return null;
  }

  return to > from ? 'bottom' : 'top';
}

/** A rectangle, as getBoundingClientRect gives it */
export interface Box extends Extent {
  left: number;
  right: number;
}

/** Whether a point is inside a box, its edges included */
export function insideBox(box: Box, x: number, y: number): boolean {
  return x >= box.left && x <= box.right && y >= box.top && y <= box.bottom;
}
