// The platform the app runs on, from State.platform. A phone (Android, iOS) gets
// the touch layout and leaves out what it can't do: the Library, the folder
// picker, the browser window, the one-file pack. An unknown platform is the desktop.

import type { Options, PackAs, Platform } from './types';

/** The platform of the backend's string; an unknown one, a newer backend's say, is the desktop */
export function platformOf(s: { platform: string }): Platform {
  return s.platform === 'android' || s.platform === 'ios' ? s.platform : 'desktop';
}

export function isMobile(s: { platform: string }): boolean {
  return platformOf(s) !== 'desktop';
}

/** The Pack as a run uses: a phone has no one-file pack, so a saved one packs as chapters */
export function packAsOf(s: { platform: string; options: Pick<Options, 'packAs'> }): PackAs {
  return isMobile(s) && s.options.packAs === 'bundle' ? 'chapters' : s.options.packAs;
}
