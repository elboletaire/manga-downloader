// The platform the app runs on, from State.platform. A phone (Android, iOS) gets
// the touch layout and leaves out what it can't do: the Library, the folder
// picker, the browser window, the one-file pack. A State without the field is the desktop.

import type { Options, PackAs, Platform, State } from './types';

export function platformOf(s: Pick<State, 'platform'>): Platform {
  return s.platform ?? 'desktop';
}

export function isMobile(s: Pick<State, 'platform'>): boolean {
  return platformOf(s) !== 'desktop';
}

/** The Pack as a run uses: a phone has no one-file pack, so a saved one packs as chapters */
export function packAsOf(s: { platform?: Platform; options: Pick<Options, 'packAs'> }): PackAs {
  return isMobile(s) && s.options.packAs === 'bundle' ? 'chapters' : s.options.packAs;
}
