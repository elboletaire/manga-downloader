import { describe, expect, it } from 'vitest';
import { filesReducer, initialFiles, needsRead, type FilesState } from './filesState';
import type { LibraryFiles } from './types';

/** A folder listing with one file named name */
const listing = (name: string): LibraryFiles => ({
  files: [{ name, size: 1, modTime: '2026-11-30T10:00:00Z', isDir: false }],
  more: 0,
  shared: false,
  known: true,
});

/** What the section's effect does: when the folder is needed, it asks for it once and returns the read's number */
function askIfNeeded(s: FilesState): { state: FilesState; read: number | null } {
  if (!needsRead(s)) return { state: s, read: null };
  const read = s.asked + 1;

  return { state: filesReducer(s, { type: 'ask' }), read };
}

describe('the Files on disk section state', () => {
  it('reads the folder once when opened, and not again when it is closed and opened', () => {
    let s = filesReducer(initialFiles, { type: 'open', open: true });
    let asks = 0;
    let r = askIfNeeded(s);
    s = r.state;
    if (r.read !== null) asks++;
    s = filesReducer(s, { type: 'loaded', read: 1, view: listing('a.cbz') });
    s = filesReducer(s, { type: 'open', open: false });
    s = filesReducer(s, { type: 'open', open: true });
    r = askIfNeeded(s);
    if (r.read !== null) asks++;

    expect(asks).toBe(1);
    expect(s.view?.files[0].name).toBe('a.cbz');
  });

  it('reads the folder again when a run ends while it is open', () => {
    let s = filesReducer(initialFiles, { type: 'open', open: true });
    s = askIfNeeded(s).state;
    s = filesReducer(s, { type: 'loaded', read: 1, view: listing('old.cbz') });
    s = filesReducer(s, { type: 'updating', updating: true });
    s = filesReducer(s, { type: 'updating', updating: false });

    expect(s.view).toBeNull();
    const r = askIfNeeded(s);
    expect(r.read).toBe(2);
    s = filesReducer(r.state, { type: 'loaded', read: 2, view: listing('new.cbz') });
    expect(s.view?.files[0].name).toBe('new.cbz');
  });

  it('leaves a run that ended while the section is closed to the next opening', () => {
    let s = filesReducer(initialFiles, { type: 'open', open: true });
    s = askIfNeeded(s).state;
    s = filesReducer(s, { type: 'loaded', read: 1, view: listing('a.cbz') });
    s = filesReducer(s, { type: 'open', open: false });
    s = filesReducer(s, { type: 'updating', updating: true });
    s = filesReducer(s, { type: 'updating', updating: false });

    expect(askIfNeeded(s).read).toBeNull();
    s = filesReducer(s, { type: 'open', open: true });
    expect(askIfNeeded(s).read).toBe(2);
  });

  it('drops the answer to a read asked before a run ended', () => {
    let s = filesReducer(initialFiles, { type: 'open', open: true });
    s = askIfNeeded(s).state;
    s = filesReducer(s, { type: 'updating', updating: true });
    s = filesReducer(s, { type: 'updating', updating: false });
    s = askIfNeeded(s).state;

    const stale = filesReducer(s, { type: 'loaded', read: 1, view: listing('before.cbz') });
    expect(stale.view).toBeNull();
    const fresh = filesReducer(stale, { type: 'loaded', read: 2, view: listing('after.cbz') });
    expect(fresh.view?.files[0].name).toBe('after.cbz');
  });

  it('does not ask again after a failed read until the section is opened again', () => {
    let s = filesReducer(initialFiles, { type: 'open', open: true });
    s = askIfNeeded(s).state;
    s = filesReducer(s, { type: 'failed', read: 1, error: 'denied' });

    expect(s.failure).toBe('denied');
    expect(askIfNeeded(s).read).toBeNull();
    s = filesReducer(s, { type: 'open', open: false });
    s = filesReducer(s, { type: 'open', open: true });
    expect(s.failure).toBe('');
    expect(askIfNeeded(s).read).toBe(2);
  });
});
