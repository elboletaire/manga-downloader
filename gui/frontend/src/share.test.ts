import { describe, expect, it, vi } from 'vitest';
import { createT } from './i18n';
import { createMockApi } from './mock';
import {
  addToBooks,
  canAddRowToBooks,
  canOpenFiles,
  canShare,
  openInFiles,
  runAction,
  shareLast,
  type BooksStatus,
  type ShareStatus,
} from './share';

const en = createT('en');

/** A tap on Share as App wires it: the statuses it reports, in order */
async function tap(api: { shareLast: () => Promise<void> }, lock = { current: false }): Promise<ShareStatus[]> {
  const seen: ShareStatus[] = [];
  await shareLast(api, en, (s) => seen.push(s), lock);
  return seen;
}

describe('canShare', () => {
  it('needs a phone or tablet and a run that saved files', () => {
    expect(canShare({ platform: 'android', canShare: true })).toBe(true);
    expect(canShare({ platform: 'ios', canShare: true })).toBe(true);
    expect(canShare({ platform: 'android', canShare: false })).toBe(false);
    expect(canShare({ platform: 'desktop', canShare: true })).toBe(false);
  });

  it('follows the mock: a finished run on a phone, never the desktop or an empty window', async () => {
    expect(canShare(await createMockApi({ scenario: 'done', platform: 'ios' }).state())).toBe(true);
    expect(canShare(await createMockApi('done').state())).toBe(false);
    expect(canShare(await createMockApi({ scenario: 'empty', platform: 'android' }).state())).toBe(false);
  });
});

describe('canAddRowToBooks', () => {
  const ios = { platform: 'ios' };
  const ready = { file: 'Ch 1.epub', books: 'ready' as const };

  it('needs iOS and a row the backend marks ready, with its file', () => {
    expect(canAddRowToBooks(ios, ready)).toBe(true);
    expect(canAddRowToBooks(ios, { ...ready, books: 'added' })).toBe(false);
    expect(canAddRowToBooks(ios, { books: 'ready' })).toBe(false);
    expect(canAddRowToBooks(ios, {})).toBe(false);
    expect(canAddRowToBooks({ platform: 'android' }, ready)).toBe(false);
    expect(canAddRowToBooks({ platform: 'desktop' }, ready)).toBe(false);
  });
});

describe('addToBooks', () => {
  it('is busy while the sheet opens, then idle, always naming the file', async () => {
    const api = { addToBooks: vi.fn(async () => {}) };
    const seen: BooksStatus[] = [];
    await addToBooks(api, 'Ch 1.epub', en, (s) => seen.push(s), { current: false });
    expect(seen).toEqual([
      { busy: true, error: '', file: 'Ch 1.epub' },
      { busy: false, error: '', file: 'Ch 1.epub' },
    ]);
    expect(api.addToBooks).toHaveBeenCalledWith('Ch 1.epub');
  });

  it('keeps the refusal with its file', async () => {
    const api = { addToBooks: vi.fn(() => Promise.reject(new Error('boom'))) };
    const seen: BooksStatus[] = [];
    await addToBooks(api, 'Ch 1.epub', en, (s) => seen.push(s), { current: false });
    expect(seen[1]).toMatchObject({ busy: false, file: 'Ch 1.epub' });
    expect(seen[1].error).not.toBe('');
  });
});

describe('shareLast', () => {
  it('calls the API once per tap, busy while the sheet opens', async () => {
    const api = createMockApi({ scenario: 'done', platform: 'android' });
    const spy = vi.spyOn(api, 'shareLast');
    expect(await tap(api)).toEqual([
      { busy: true, error: '' },
      { busy: false, error: '' },
    ]);
    expect(spy).toHaveBeenCalledOnce();
  });

  it('drops a second tap while the first is opening the sheet', async () => {
    let opened = () => {};
    const api = { shareLast: vi.fn(() => new Promise<void>((resolve) => (opened = resolve))) };
    const lock = { current: false };
    const first = tap(api, lock);
    expect(await tap(api, lock)).toEqual([]);
    opened();
    await first;
    expect(api.shareLast).toHaveBeenCalledOnce();
    expect(lock.current).toBe(false);
  });

  it('reports a refusal translated, and lets the next tap through', async () => {
    const api = createMockApi({ scenario: 'empty', platform: 'android' });
    const lock = { current: false };
    expect(await tap(api, lock)).toEqual([
      { busy: true, error: '' },
      { busy: false, error: en('errors.nothingToShare') },
    ]);
    expect(lock.current).toBe(false);
  });
});

describe('canOpenFiles', () => {
  it('needs a phone or tablet and a finished run', async () => {
    expect(canOpenFiles({ platform: 'ios', canOpenFiles: true })).toBe(true);
    expect(canOpenFiles({ platform: 'ios', canOpenFiles: false })).toBe(false);
    expect(canOpenFiles({ platform: 'desktop', canOpenFiles: true })).toBe(false);
    expect(canOpenFiles(await createMockApi({ scenario: 'done', platform: 'android' }).state())).toBe(true);
  });
});

describe('openInFiles', () => {
  it('calls the API once per tap, busy while Files opens', async () => {
    const api = createMockApi({ scenario: 'done', platform: 'ios' });
    const spy = vi.spyOn(api, 'openInFiles');
    const seen: ShareStatus[] = [];
    await openInFiles(api, en, (s) => seen.push(s), { current: false });
    expect(seen).toEqual([
      { busy: true, error: '' },
      { busy: false, error: '' },
    ]);
    expect(spy).toHaveBeenCalledOnce();
  });

  it('reports the desktop refusal translated', async () => {
    const api = createMockApi('done');
    const seen: ShareStatus[] = [];
    await openInFiles(api, en, (s) => seen.push(s), { current: false });
    expect(seen[1]).toEqual({ busy: false, error: en('errors.filesDesktop') });
  });
});

describe('runAction', () => {
  it('drops a second tap while the first runs, whichever action it is', async () => {
    let done = () => {};
    const call = vi.fn(() => new Promise<void>((resolve) => (done = resolve)));
    const lock = { current: false };
    const first = runAction(call, en, () => {}, lock);
    await runAction(call, en, () => {}, lock);
    done();
    await first;
    expect(call).toHaveBeenCalledOnce();
    expect(lock.current).toBe(false);
  });
});
