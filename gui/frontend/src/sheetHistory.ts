// Android's Back button goes back in the webview's history (MainActivity calls
// webView.goBack()). On a phone each open sheet takes a history entry, so Back
// closes the sheet; a sheet closed any other way drops its entry again.

import { useEffect, useRef } from 'react';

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
    let popped = false;
    const onPop = () => {
      popped = true;
      close.current();
    };
    history.pushState({ sheet: true }, '');
    window.addEventListener('popstate', onPop);
    return () => {
      window.removeEventListener('popstate', onPop);
      if (!popped) history.back();
    };
  }, [open]);
}
