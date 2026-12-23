// Android's Back button goes back in the webview's history (MainActivity calls
// webView.goBack()). On a phone each open sheet takes a history entry, so Back
// closes the sheet; a sheet closed any other way drops its entry again.

import { useEffect, useRef } from 'react';

/** The parts of the window a sheet uses, so the logic runs without one */
export interface SheetWindow {
  history: { pushState(state: unknown, title: string): void; back(): void };
  addEventListener(type: 'popstate', listener: (e: Event) => void): void;
  removeEventListener(type: 'popstate', listener: (e: Event) => void): void;
}

/**
 * The sheets' history entries of one window, innermost last. One popstate listener
 * serves them all: a Back closes the top sheet only. A sheet closed by its own button
 * goes back too, and that popstate comes later: it's spent here, so it closes nothing.
 */
export function createSheetHistory(win: () => SheetWindow) {
  let ownBacks = 0;
  let listening = false;
  const sheets: Array<{ onBack: () => void }> = [];

  const onPop = () => {
    if (ownBacks > 0) {
      ownBacks--;
      return;
    }
    sheets.pop()?.onBack();
  };

  /** Opens a sheet's entry; onBack runs when the history goes back past it. Returns the close. */
  return function open(onBack: () => void): () => void {
    const target = win();
    if (!listening) {
      target.addEventListener('popstate', onPop);
      listening = true;
    }
    const sheet = { onBack };
    sheets.push(sheet);
    target.history.pushState({ sheet: true }, '');
    return () => {
      // not in the stack any more: a Back closed it, and that Back already moved the history
      const i = sheets.indexOf(sheet);
      if (i < 0) return;
      sheets.splice(i, 1);
      ownBacks++;
      target.history.back();
    };
  };
}

const openSheet = createSheetHistory(() => window);

/**
 * Closes a sheet when the history goes back past its entry. The effect runs on
 * open only, so a re-render doesn't push another entry.
 */
export function useBackClosesSheet(open: boolean, onClose: () => void): void {
  const close = useRef(onClose);
  useEffect(() => {
    close.current = onClose;
  });

  useEffect(() => {
    if (!open) return;
    return openSheet(() => close.current());
  }, [open]);
}
