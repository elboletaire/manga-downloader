import { describe, expect, it } from 'vitest';
import { createT } from './i18n';
import { dropEdge, insideBox, keyTarget, movedText, moveTo, targetIndex } from './reorder';

// three rows of uneven height: 0-40, 40-100, 100-120
const rows = [
  { top: 0, bottom: 40 },
  { top: 40, bottom: 100 },
  { top: 100, bottom: 120 },
];

describe('targetIndex', () => {
  it('is the first row when the pointer is above the list', () => {
    expect(targetIndex(rows, -50)).toBe(0);
  });

  it('is the row the pointer is over, however tall it is', () => {
    expect(targetIndex(rows, 10)).toBe(0);
    expect(targetIndex(rows, 39)).toBe(0);
    expect(targetIndex(rows, 41)).toBe(1);
    expect(targetIndex(rows, 99)).toBe(1);
    expect(targetIndex(rows, 110)).toBe(2);
  });

  it('is the next row for a pointer in the gap under a row', () => {
    const gapped = [
      { top: 0, bottom: 40 },
      { top: 50, bottom: 90 },
    ];
    expect(targetIndex(gapped, 45)).toBe(1);
  });

  it('is the last row when the pointer is below the list', () => {
    expect(targetIndex(rows, 500)).toBe(2);
  });

  it('is 0 for an empty list', () => {
    expect(targetIndex([], 10)).toBe(0);
  });
});

describe('moveTo', () => {
  it('moves an item down and up, leaving the others in order', () => {
    expect(moveTo(['a', 'b', 'c', 'd'], 0, 2)).toEqual(['b', 'c', 'a', 'd']);
    expect(moveTo(['a', 'b', 'c', 'd'], 3, 1)).toEqual(['a', 'd', 'b', 'c']);
  });

  it('gives the list back unchanged when the item stays put', () => {
    const list = ['a', 'b'];
    const moved = moveTo(list, 1, 1);
    expect(moved).toEqual(['a', 'b']);
    expect(moved).not.toBe(list);
  });

  it('clamps the target to the ends of the list', () => {
    expect(moveTo(['a', 'b', 'c'], 0, 9)).toEqual(['b', 'c', 'a']);
    expect(moveTo(['a', 'b', 'c'], 2, -4)).toEqual(['c', 'a', 'b']);
  });

  it('leaves the list alone for a position it does not have', () => {
    expect(moveTo(['a', 'b'], 5, 0)).toEqual(['a', 'b']);
  });

  it('does not change the list it was given', () => {
    const list = ['a', 'b', 'c'];
    moveTo(list, 0, 2);
    expect(list).toEqual(['a', 'b', 'c']);
  });
});

describe('keyTarget', () => {
  it('moves one place with the arrows and stops at the ends', () => {
    expect(keyTarget('ArrowUp', 2, 4)).toBe(1);
    expect(keyTarget('ArrowDown', 2, 4)).toBe(3);
    expect(keyTarget('ArrowUp', 0, 4)).toBe(0);
    expect(keyTarget('ArrowDown', 3, 4)).toBe(3);
  });

  it('moves to the first and last place with Home and End', () => {
    expect(keyTarget('Home', 2, 4)).toBe(0);
    expect(keyTarget('End', 1, 4)).toBe(3);
  });

  it('is undefined for keys that do not move a row', () => {
    expect(keyTarget('Enter', 1, 4)).toBeUndefined();
    expect(keyTarget('a', 1, 4)).toBeUndefined();
  });
});

describe('movedText', () => {
  it('says the name, its new place and the count, in English', () => {
    expect(movedText(createT('en'), 'One Piece', 3, 6)).toBe('One Piece moved to 3 of 6');
  });

  it('is translated', () => {
    expect(movedText(createT('es'), 'One Piece', 3, 6)).toBe('One Piece movida a la posición 3 de 6');
  });
});

describe('dropEdge', () => {
  it('draws the line under the target when a row moves down, since it lands after it', () => {
    // from row 0 down over rows 1, 2 and 3: the target is row to, the line goes under it
    expect(dropEdge(0, 1, 1)).toBe('bottom');
    expect(dropEdge(0, 3, 3)).toBe('bottom');
  });

  it('draws the line over the target when a row moves up, since it lands before it', () => {
    expect(dropEdge(3, 2, 2)).toBe('top');
    expect(dropEdge(3, 0, 0)).toBe('top');
  });

  it('draws nothing on any other row, nor where the row stays', () => {
    expect(dropEdge(0, 3, 2)).toBeNull();
    expect(dropEdge(2, 2, 2)).toBeNull();
  });
});

describe('insideBox', () => {
  const box = { top: 100, bottom: 300, left: 16, right: 540 };

  it('is inside its edges, and outside beyond them', () => {
    expect(insideBox(box, 16, 100)).toBe(true);
    expect(insideBox(box, 540, 300)).toBe(true);
    expect(insideBox(box, 300, 200)).toBe(true);
    expect(insideBox(box, 15, 200)).toBe(false);
    expect(insideBox(box, 300, 301)).toBe(false);
    expect(insideBox(box, 300, 99)).toBe(false);
  });
});
