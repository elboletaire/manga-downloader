// Open in Files and Share are the phone's stand-ins for Open folder: the Files app at the
// downloads folder, and the system's share sheet with the files the last run saved.
// Add to Books opens the share sheet with one row's EPUB or PDF, on an iPhone or iPad.
// Their state lives in App, so the summary and the dock agree.

import type { Api } from './api';
import { errorMessage } from './format';
import type { T } from './i18n';
import { isMobile } from './platform';
import type { Job } from './types';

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

/** The row Add to Books is working on or last failed for, with the status */
export interface BooksStatus extends ShareStatus {
  file: string;
}

export const BOOKS_IDLE: BooksStatus = { busy: false, error: '', file: '' };

/** What a row's Add to Books button needs: the status and the tap with the row's file */
export interface BooksControl extends BooksStatus {
  run: (file: string) => void;
}

/** Whether Share is offered: a phone or tablet whose last run saved files it can share */
export function canShare(s: { platform: string; canShare: boolean }): boolean {
  return isMobile(s) && s.canShare;
}

/** Whether a row offers Add to Books: iOS, and the backend says its file can go to Books */
export function canAddRowToBooks(s: { platform: string }, job: Pick<Job, 'file' | 'books'>): boolean {
  return s.platform === 'ios' && job.books === true && !!job.file;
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

/** Opens the share sheet with one row's file (saved or already in the folder), for Books;
 * the status carries the file so only its row shows a refusal */
export function addToBooks(
  api: Pick<Api, 'addToBooks'>,
  file: string,
  t: T,
  set: (status: BooksStatus) => void,
  lock: { current: boolean },
): Promise<void> {
  return runAction(() => api.addToBooks(file), t, (st) => set({ ...st, file }), lock);
}
