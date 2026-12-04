// The tablet layout shows both phone panels and hides their tabs, so the panels aren't
// tabpanels there. The query is the tablet block at the end of styles.css.

import { useSyncExternalStore } from 'react';

export const TABLET_QUERY = '(min-width: 700px) and (min-height: 501px)';

function subscribe(onChange: () => void): () => void {
  const list = window.matchMedia?.(TABLET_QUERY);
  list?.addEventListener('change', onChange);
  return () => list?.removeEventListener('change', onChange);
}

/** Whether the window is in the tablet layout, following its size as the stylesheet does */
export function useTablet(): boolean {
  return useSyncExternalStore(
    subscribe,
    () => window.matchMedia?.(TABLET_QUERY).matches === true,
    () => false,
  );
}

/** A phone's panel is the tabpanel of its tab, unless the tabs are hidden (a tablet) */
export function phonePanelProps(tablet: boolean, tabId: string, hidden: boolean) {
  return tablet ? {} : { role: 'tabpanel' as const, 'aria-labelledby': tabId, hidden };
}
