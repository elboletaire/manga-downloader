import { describe, expect, it, vi } from 'vitest';
import { createSheetHistory, type SheetWindow } from './sheetHistory';

// a window whose history goes back only when the test says so: a back is a popstate the test delivers
function fakeWindow() {
  const listeners = new Set<(e: Event) => void>();
  const history = { pushState: vi.fn(), back: vi.fn() };
  const win: SheetWindow = {
    history,
    addEventListener: (_type, listener) => listeners.add(listener),
    removeEventListener: (_type, listener) => listeners.delete(listener),
  };
  // every listener gets the same event, as the browser delivers it
  const popstate = () => {
    const e = new Event('popstate');
    for (const l of [...listeners]) l(e);
  };
  return { win, history, popstate };
}

describe('createSheetHistory', () => {
  it('closes the sheet when the history goes back past its entry', () => {
    const { win, history, popstate } = fakeWindow();
    const onBack = vi.fn();
    const close = createSheetHistory(() => win)(onBack);
    expect(history.pushState).toHaveBeenCalledOnce();
    popstate();
    expect(onBack).toHaveBeenCalledOnce();
    close();
    expect(history.back).not.toHaveBeenCalled();
  });

  it('lets the next real Back close a sheet after one was closed by its own button, with no sheet open', () => {
    const { win, popstate } = fakeWindow();
    const open = createSheetHistory(() => win);
    open(vi.fn())();
    popstate();
    const onBack = vi.fn();
    open(onBack);
    popstate();
    expect(onBack).toHaveBeenCalledOnce();
  });

  it('goes back itself when the sheet closes by its own button, and that back closes nothing', () => {
    const { win, history, popstate } = fakeWindow();
    const onBack = vi.fn();
    const close = createSheetHistory(() => win)(onBack);
    close();
    expect(history.back).toHaveBeenCalledOnce();
    popstate();
    expect(onBack).not.toHaveBeenCalled();
  });

  it('keeps a sheet opened before the back from its own close lands open', () => {
    const { win, popstate } = fakeWindow();
    const open = createSheetHistory(() => win);
    const closeFirst = open(vi.fn());
    closeFirst();
    const onBack = vi.fn();
    open(onBack);
    popstate();
    expect(onBack).not.toHaveBeenCalled();
    popstate();
    expect(onBack).toHaveBeenCalledOnce();
  });

  it('closes only the top sheet per Back, then the one below it', () => {
    const { win, popstate } = fakeWindow();
    const open = createSheetHistory(() => win);
    const first = vi.fn();
    const second = vi.fn();
    open(first);
    open(second);
    popstate();
    expect(second).toHaveBeenCalledOnce();
    expect(first).not.toHaveBeenCalled();
    popstate();
    expect(first).toHaveBeenCalledOnce();
    expect(second).toHaveBeenCalledOnce();
  });
});
