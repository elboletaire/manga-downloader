import { describe, expect, it, vi } from 'vitest';
import { createT } from './i18n';
import { createMockApi } from './mock';
import { canShare, shareLast, type ShareStatus } from './share';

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
