// Share is the phone's stand-in for Open folder: the system's share sheet with the
// files the last run saved. The state lives in App, so the summary and the dock agree.

import type { Api } from './api';
import { errorMessage } from './format';
import type { T } from './i18n';
import { isMobile } from './platform';

/** The sheet is opening (busy), or the backend's refusal of the last try */
export interface ShareStatus {
  busy: boolean;
  error: string;
}

/** What a Share button needs: its status and the tap */
export interface ShareControl extends ShareStatus {
  run: () => void;
}

export const SHARE_IDLE: ShareStatus = { busy: false, error: '' };

/** Whether Share is offered: a phone or tablet whose last run saved files it can share */
export function canShare(s: { platform: string; canShare: boolean }): boolean {
  return isMobile(s) && s.canShare;
}

/**
 * Opens the share sheet and reports the status through set. The lock drops a second tap
 * while the sheet opens, which a state update alone would let through.
 */
export async function shareLast(
  api: Pick<Api, 'shareLast'>,
  t: T,
  set: (status: ShareStatus) => void,
  lock: { current: boolean },
): Promise<void> {
  if (lock.current) {
    return;
  }
  lock.current = true;
  set({ busy: true, error: '' });
  try {
    await api.shareLast();
    set(SHARE_IDLE);
  } catch (e) {
    set({ busy: false, error: errorMessage(e, t) });
  } finally {
    lock.current = false;
  }
}
