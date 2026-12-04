// Open in Files and Share are the phone's stand-ins for Open folder: the Files app at the
// downloads folder, and the system's share sheet with the files the last run saved.
// Add to Books is that same sheet, labelled for an iPhone or iPad's EPUB and PDF runs.
// Their state lives in App, so the summary and the dock agree.

import type { Api } from './api';
import { errorMessage } from './format';
import type { T } from './i18n';
import { isMobile } from './platform';

/** The action is opening (busy), or the backend's refusal of the last try */
export interface ShareStatus {
  busy: boolean;
  error: string;
}

/** What a Share or Open in Files button needs: its status and the tap */
export interface ShareControl extends ShareStatus {
  run: () => void;
}

export const SHARE_IDLE: ShareStatus = { busy: false, error: '' };

/** Whether Share is offered: a phone or tablet whose last run saved files it can share */
export function canShare(s: { platform: string; canShare: boolean }): boolean {
  return isMobile(s) && s.canShare;
}

/** Whether Add to Books leads the summary: an iOS run whose files Books reads (State.canAddToBooks) */
export function canAddToBooks(s: { platform: string; canShare: boolean; canAddToBooks: boolean }): boolean {
  return s.platform === 'ios' && s.canShare && s.canAddToBooks;
}

/** Whether Open in Files is offered: a phone or tablet after any run, raw output included */
export function canOpenFiles(s: { platform: string; canOpenFiles: boolean }): boolean {
  return isMobile(s) && s.canOpenFiles;
}

/**
 * Runs a backend action and reports the status through set. The lock drops a second tap
 * while it opens, which a state update alone would let through.
 */
export async function runAction(
  call: () => Promise<void>,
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
    await call();
    set(SHARE_IDLE);
  } catch (e) {
    set({ busy: false, error: errorMessage(e, t) });
  } finally {
    lock.current = false;
  }
}

/** Opens the share sheet with the last run's files */
export function shareLast(
  api: Pick<Api, 'shareLast'>,
  t: T,
  set: (status: ShareStatus) => void,
  lock: { current: boolean },
): Promise<void> {
  return runAction(() => api.shareLast(), t, set, lock);
}

/** Opens the Files app at the downloads folder */
export function openInFiles(
  api: Pick<Api, 'openInFiles'>,
  t: T,
  set: (status: ShareStatus) => void,
  lock: { current: boolean },
): Promise<void> {
  return runAction(() => api.openInFiles(), t, set, lock);
}
