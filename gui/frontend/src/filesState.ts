// The state of a series' Files on disk section, apart from the window: when the
// folder is read, which answer is still wanted, and what a run ending does to it.

import type { LibraryFiles } from './types';

export interface FilesState {
  /** the section is open */
  opened: boolean;
  /** a library update runs */
  updating: boolean;
  /** the folder as last read, null while it isn't read (or was left stale by a run) */
  view: LibraryFiles | null;
  /** why the folder can't be read, '' when it can or hasn't been tried */
  failure: string;
  /** the read in flight, 0 for none */
  pending: number;
  /** reads asked for so far: a read's number is this plus one when it's asked */
  asked: number;
}

export const initialFiles: FilesState = {
  opened: false,
  updating: false,
  view: null,
  failure: '',
  pending: 0,
  asked: 0,
};

export type FilesAction =
  | { type: 'open'; open: boolean }
  | { type: 'updating'; updating: boolean }
  | { type: 'ask' }
  | { type: 'loaded'; read: number; view: LibraryFiles }
  | { type: 'failed'; read: number; error: string };

/**
 * The next state. A run ending clears the folder and any read in flight, so an answer
 * to a read asked before it is dropped. A failed read isn't asked again until the
 * section is opened again.
 */
export function filesReducer(s: FilesState, a: FilesAction): FilesState {
  switch (a.type) {
    case 'open':
      return { ...s, opened: a.open, failure: a.open ? '' : s.failure };
    case 'updating': {
      if (s.updating && !a.updating) {
        return { ...s, updating: false, view: null, pending: 0, failure: '' };
      }

      return { ...s, updating: a.updating };
    }
    case 'ask':
      return { ...s, asked: s.asked + 1, pending: s.asked + 1 };
    case 'loaded':
      return a.read === s.pending ? { ...s, view: a.view, failure: '', pending: 0 } : s;
    case 'failed':
      return a.read === s.pending ? { ...s, failure: a.error, pending: 0 } : s;
  }
}

/** Whether the folder should be read now: the section is open, it isn't read, and no read is in flight */
export function needsRead(s: FilesState): boolean {
  return s.opened && s.view === null && s.pending === 0 && s.failure === '';
}
