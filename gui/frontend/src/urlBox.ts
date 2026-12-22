// What the URL box does with its text: when a link loads by itself, and what
// typing, pasting and × mean while the history list is open. Apart from
// SourceBar so it's tested without a DOM.

import { AUTO_LOAD_DELAY_MS, shouldAutoLoad } from './autoLoad';
import { isPastedLink } from './historyModel';

/** The timer behind a link that loads once the typing pauses */
export function autoLoader(load: (url: string) => void, latest: () => { url: string; busy: boolean }) {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let pending: { value: string; pasted: boolean } | null = null;
  const hold = () => clearTimeout(timer);
  const type = (value: string, pasted: boolean) => {
    hold();
    pending = { value, pasted };
    timer = setTimeout(() => {
      pending = null;
      if (shouldAutoLoad(value, latest(), { pasted })) load(value.trim());
    }, AUTO_LOAD_DELAY_MS);
  };
  return {
    type,
    /** Stops the wait, remembering what it was for (the list opened) */
    hold,
    /** Takes a held wait up again when the box is back to its text */
    resume: (text: string) => {
      if (pending !== null && pending.value === text) type(pending.value, pending.pasted);
    },
    cancel: () => {
      hold();
      pending = null;
    },
  };
}

export interface BoxText {
  auto: ReturnType<typeof autoLoader>;
  list: { open: boolean; typed: (value: string) => void; shut: () => void };
  set: (value: string) => void;
}

/** Text put in the box: an open list filters by it, except a pasted link, which loads */
export function enterText({ auto, list, set }: BoxText, value: string, pasted: boolean): void {
  if (list.open && !(pasted && isPastedLink(value))) {
    auto.hold();
    set(value);
    list.typed(value);
    return;
  }
  list.shut();
  set(value);
  auto.type(value, pasted);
}

/** The box's ×: with the list open it only empties the filter, else it forgets the series */
export function clearText({ auto, list, set }: BoxText, focus: () => void, forget: () => void): void {
  if (list.open) {
    auto.hold();
    set('');
    list.typed('');
    focus();
    return;
  }
  auto.cancel();
  set('');
  forget();
}
