// The history drop-down of the URL box (history.json, newest first). Its keys
// and states are historyModel.ts's; this holds them and draws the list.

import { useEffect, useRef, useState, type KeyboardEvent, type RefObject } from 'react';
import {
  clickedClear,
  closedText,
  firstClick,
  highlight,
  historyRoom,
  historyStep,
  latestOnly,
  listView,
  openList,
  pointerOnClear,
  pointerOnRow,
  pressedClear,
  tapRemoves,
  typedInList,
  withoutEntry,
  isLinkText,
  TAP_PX,
  type ListModel,
  type Point,
} from './historyModel';
import { T, useI18n } from './i18n/react';
import { ChevronIcon } from './icons';
import { isMac } from './settingsShortcut';
import { useBackClosesSheet } from './sheetHistory';
import type { HistoryItem } from './types';

export const URL_HISTORY_ID = 'url-history';
export const CLEAR_ID = `${URL_HISTORY_ID}-clear`;
export const HINT_ID = `${URL_HISTORY_ID}-hint`;

/** Whether a press landed in the URL box, which holds the field, its buttons and the list */
export function inUrlBox(target: EventTarget | null): boolean {
  return (target as Partial<Element> | null)?.closest?.('.url-box') != null;
}

/** The backend's side of the history */
export interface HistoryStore {
  /** Rejects when the history can't be read */
  load: () => Promise<HistoryItem[]>;
  remove: (url: string) => Promise<void>;
  clear: () => Promise<void>;
}

export interface UrlHistory {
  open: boolean;
  /** A phone or a tablet: touch rows, no hint, no focus taken */
  mobile: boolean;
  /** No series is left, as opposed to none matching what was typed */
  empty: boolean;
  /** The history can't be read */
  broken: boolean;
  shown: HistoryItem[];
  /** The highlighted row, -1 for none */
  active: number;
  /** Whether Clear history shows, is highlighted, and was pressed once */
  clear: { shown: boolean; active: boolean; armed: boolean };
  /** What a screen reader is told after a removal or a clearing */
  said: string;
  /** The text Load and Reload answer for: a filter word leaves them as they were */
  answer: string;
  /** The highlighted option's id, for the field */
  activeId: string | undefined;
  scroll: boolean;
  toggle: () => void;
  /** Closes on leaving the box: a filter word goes, a link stays */
  leave: () => void;
  /** Closes without touching the box, for a load that takes its text */
  shut: () => void;
  /** The field's text changed while open */
  typed: (value: string) => void;
  /** The field's keys; true when the list took the key */
  onKeyDown: (e: KeyboardEvent<HTMLInputElement>) => boolean;
  pick: (item: HistoryItem) => void;
  /** at is where the pointer clicked, absent for the keys; tapped is when the × was, absent for the keys */
  remove: (item: HistoryItem, at?: Point, tapped?: number) => void;
  pressClear: () => void;
  /** first is false for a later click of a run (see firstClick) */
  clickClear: (at: Point, now: number, first: boolean) => void;
  /** The pointer is over the row at index */
  hover: (index: number, at: Point) => void;
  overClear: (at: Point) => void;
}

interface Box {
  /** What the box's state holds, null while it shows the backend's URL */
  held: string | null;
  text: string;
  set: (value: string | null) => void;
  input: RefObject<HTMLInputElement | null>;
  busy: boolean;
  mobile: boolean;
  onOpen: () => void;
  /** The list closed and left this text in the box */
  onDismiss: (text: string) => void;
  onPick: (url: string) => void;
}

export function useUrlHistory(store: HistoryStore, box: Box): UrlHistory {
  const { t } = useI18n();
  const [model, setModel] = useState<ListModel | null>(null);
  const [said, setSaid] = useState('');
  const [reads] = useState(latestOnly);
  const removedAt = useRef(-Infinity);
  // for the callbacks that outlive the render that made them
  const latest = useRef({ model, box });
  latest.current = { model, box };
  const view = model === null ? { shown: [], clearAt: -1 } : listView(model, box.text);

  const show = () => {
    const field = box.input.current;
    if (box.busy || field === null) return;
    box.onOpen();
    // a phone's arrow leaves the focus alone, so no keyboard covers the list
    if (!box.mobile) {
      // the field gets the focus, for the keys to work; a link is selected so
      // typing replaces it, a word keeps the caret after it
      field.focus();
      if (box.text.trim() !== '' && !isLinkText(box.text)) {
        const value = field.value;
        field.value = '';
        field.value = value;
      } else {
        field.select();
      }
    }
    const current = reads.start();
    const opened = (items: HistoryItem[] | null) => {
      const now = latest.current.box;
      if (!current() || now.busy) return;
      now.onOpen();
      setSaid('');
      setModel(openList(items, now.held, now.text));
    };
    store.load().then(opened, () => opened(null));
  };
  const shut = () => {
    reads.cancel();
    // at once, so a second dismissal before the render can't put the box back
    latest.current = { ...latest.current, model: null };
    setModel(null);
  };
  const dismiss = (by: 'escape' | 'leave') => {
    const { model: open, box: now } = latest.current;
    shut();
    if (open === null) return;
    const left = closedText(open, now.text, by);
    now.set(left);
    now.onDismiss(left ?? open.before);
  };
  const leave = () => dismiss('leave');
  // a load started another way (a paste, a filter, the library) leaves no list behind
  useEffect(() => {
    if (box.busy) leave();
  }, [box.busy]);
  const open = model !== null;
  useEffect(() => {
    if (!open) return;
    const press = (e: PointerEvent) => {
      if (!inUrlBox(e.target)) leave();
    };
    document.addEventListener('pointerdown', press, true);
    return () => document.removeEventListener('pointerdown', press, true);
  }, [open]);

  // Android's Back closes the list, as it does a sheet
  useBackClosesSheet(box.mobile && open, leave);

  // a disarmed Clear history forgets what it said, so arming again is read again
  const move = (next: ListModel) => {
    if (model?.armed && !next.armed) setSaid('');
    setModel(next);
  };

  // the backend keeps what it couldn't delete, so read it back
  const reread = () => {
    store
      .load()
      .then(
        (items) => setModel((m) => (m === null ? null : { ...m, items, broken: false, active: -1, armed: false })),
        () => setModel((m) => (m === null ? null : { ...m, items: [], broken: true, active: -1, armed: false })),
      );
  };
  const pick = (item: HistoryItem) => {
    shut();
    box.onPick(item.url);
  };
  const remove = (item: HistoryItem, at?: Point, tapped?: number) => {
    if (model === null) return;
    const touched = box.mobile && tapped !== undefined;
    if (touched) {
      if (!tapRemoves(removedAt.current, tapped)) return;
      removedAt.current = tapped;
    }
    const click = at && touched ? { ...at, reach: TAP_PX, since: tapped } : at;
    setModel(withoutEntry(model, box.text, item.url, click, touched));
    setSaid(t('source.history.removed', { name: item.title || item.url }));
    store.remove(item.url).catch(reread);
  };
  const clear = (press: (from: ListModel) => ReturnType<typeof pressedClear>) => {
    if (model === null) return;
    const next = press({ ...model, active: view.clearAt, scroll: false });
    if (next.model.armed === model.armed && !next.cleared) {
      // a locked tap changes nothing but the lock
      if (next.model.lock !== model.lock) setModel({ ...model, lock: next.model.lock });
      return;
    }
    setModel(next.model);
    setSaid(next.cleared ? t('source.history.cleared') : t('source.history.clearConfirm'));
    if (next.cleared) store.clear().catch(reread);
  };
  const pressClear = () => clear(pressedClear);

  const active = model?.active ?? -1;
  const onClear = view.clearAt >= 0 && active === view.clearAt;

  return {
    open,
    mobile: box.mobile,
    empty: model !== null && model.items.length === 0,
    broken: model?.broken ?? false,
    shown: view.shown,
    active,
    clear: { shown: view.clearAt >= 0, active: onClear, armed: model?.armed ?? false },
    said,
    answer: model !== null && !isLinkText(box.text) ? model.before : box.text,
    activeId: onClear ? CLEAR_ID : active >= 0 && active < view.shown.length ? `${URL_HISTORY_ID}-${active}` : undefined,
    scroll: model?.scroll ?? false,
    toggle: () => (model === null ? show() : leave()),
    leave,
    shut,
    typed: (value) => {
      if (model !== null) move(typedInList(model, value));
    },
    onKeyDown: (e) => {
      const composing = e.nativeEvent.isComposing || e.keyCode === 229;
      const press = { key: e.key, shiftKey: e.shiftKey, composing, repeat: e.repeat };
      const step = historyStep(model, box.text, press, box.busy);
      switch (step.do) {
        case 'open':
          show();
          return true;
        case 'move':
          if (model !== null) move(highlight(model, box.text, step.active, true));
          return true;
        case 'restore':
          dismiss('escape');
          return true;
        case 'pick':
          pick(view.shown[step.index]);
          return true;
        case 'remove':
          remove(view.shown[step.index]);
          return true;
        case 'clear':
          pressClear();
          return true;
        case 'swallow':
          return true;
        case 'none':
          return false;
      }
    },
    pick,
    remove,
    pressClear,
    clickClear: (at, now, first) => clear((from) => clickedClear(from, at, now, first)),
    hover: (index, at) => {
      if (model === null) return;
      const next = pointerOnRow(model, box.text, index, at);
      if (next !== model) move(next);
    },
    overClear: (at) => {
      if (model === null) return;
      const next = pointerOnClear(model, box.text, at);
      if (next !== model) move(next);
    },
  };
}

/** The arrow button inside the URL box */
export function UrlHistoryButton({ history }: { history: UrlHistory }) {
  const { t } = useI18n();
  return (
    <button
      type="button"
      className={`url-history-btn${history.open ? ' open' : ''}`}
      aria-label={t('source.history.dropdown')}
      title={t('source.history.dropdown')}
      aria-haspopup="listbox"
      aria-expanded={history.open}
      aria-controls={history.open ? URL_HISTORY_ID : undefined}
      // the field keeps the focus, so the keys keep working
      onMouseDown={(e) => e.preventDefault()}
      onClick={history.toggle}
    >
      <ChevronIcon size={14} />
    </button>
  );
}

/** When an entry was loaded, as a date in the window's language; '' for a date that doesn't parse */
export function historyDate(date: string, lang: string): string {
  const when = new Date(date);
  return Number.isNaN(when.getTime()) ? '' : when.toLocaleDateString(lang, { dateStyle: 'medium' });
}

/** The list under the URL box, while it's open */
export function UrlHistoryList({ history }: { history: UrlHistory }) {
  const { t, lang } = useI18n();
  const root = useRef<HTMLDivElement>(null);
  useHistoryRoom(root, history.mobile && history.open, `${history.shown.length} ${history.clear.shown}`);
  useEffect(() => {
    if (history.open && history.scroll && history.active >= 0) {
      document.getElementById(`${URL_HISTORY_ID}-${history.active}`)?.scrollIntoView({ block: 'nearest' });
    }
  }, [history.open, history.scroll, history.active, history.shown.length]);
  if (!history.open) return null;
  const { clear, mobile } = history;
  const hint = !mobile && history.shown.length > 0;
  const list = (
    // a press in the list keeps the focus in the field
    <div
      ref={root}
      id={URL_HISTORY_ID}
      className="url-history"
      role="listbox"
      aria-label={t('source.history.title')}
      onMouseDown={(e) => e.preventDefault()}
    >
      {history.shown.length === 0 ? (
        <p className="url-history-empty muted small" role="status">
          {history.broken ? t('source.history.unreadable') : history.empty ? t('source.history.empty') : t('source.history.noMatch')}
        </p>
      ) : (
          <ul role="presentation">
            {history.shown.map((item, i) => {
              const option = {
                id: `${URL_HISTORY_ID}-${i}`,
                role: 'option',
                'aria-selected': i === history.active,
              };
              const text = (
                <>
                  <span className="url-history-title">{item.title || item.url}</span>
                  <span className="url-history-date muted small">{historyDate(item.date, lang)}</span>
                  {item.title !== '' && <span className="url-history-url muted small">{item.url}</span>}
                </>
              );
              return (
                <li
                  key={item.url}
                  // a phone's screen reader has no Shift+Del, so there the × sits beside the option, not inside it
                  {...(mobile ? { role: 'presentation' } : option)}
                  className={`url-history-item${i === history.active ? ' active' : ''}`}
                  // not mouseenter: a list scrolling under a still pointer changes nothing.
                  // A finger only highlights by tapping, or scrolling the list would
                  onPointerMove={(e) => {
                    if (e.pointerType !== 'touch') history.hover(i, { x: e.clientX, y: e.clientY });
                  }}
                  // a double-click on the row above's × can land here once it moved up
                  onClick={(e) => {
                    if (firstClick(e)) history.pick(item);
                  }}
                >
                  {mobile ? (
                    <div {...option} className="url-history-text">
                      {text}
                    </div>
                  ) : (
                    text
                  )}
                  {/* hidden from desktop readers, which get Shift+Del: an option's buttons aren't exposed */}
                  <button
                    type="button"
                    tabIndex={-1}
                    aria-hidden={mobile ? undefined : true}
                    aria-label={mobile ? t('source.history.removeLabel', { name: item.title || item.url }) : undefined}
                    className="url-history-remove"
                    title={t('source.history.removeTitle')}
                    onClick={(e) => {
                      e.stopPropagation();
                      // a screen reader's click has no place (detail 0), so it locks nothing
                      // a finger's run of taps counts each one (remove drops a double tap by time)
                      if (!mobile && !firstClick(e)) return;
                      history.remove(item, e.detail === 0 ? undefined : { x: e.clientX, y: e.clientY }, e.timeStamp);
                    }}
                  >
                    ×
                  </button>
                </li>
              );
            })}
          </ul>
      )}
      {(hint || clear.shown) && (
          <div className={`url-history-foot${clear.armed ? ' armed' : ''}`} role="presentation">
            {hint && (
              <span id={HINT_ID} className="url-history-hint">
                {isMac() ? <T k="source.history.removeHintMac" /> : <T k="source.history.removeHint" />}
              </span>
            )}
            {clear.shown && (
              <div
                id={CLEAR_ID}
                role="option"
                aria-selected={clear.active}
                className={`url-history-clear${clear.active ? ' active' : ''}${clear.armed ? ' armed' : ''}`}
                onPointerMove={(e) => {
                  if (e.pointerType !== 'touch') history.overClear({ x: e.clientX, y: e.clientY });
                }}
                // a double-click must not be both presses; a screen reader's click has no place to lock out
                onClick={(e) => {
                  if (e.detail === 0) history.pressClear();
                  // a finger's later taps still hold the lock
                  else if (mobile || firstClick(e))
                    history.clickClear({ x: e.clientX, y: e.clientY }, e.timeStamp, firstClick(e));
                }}
              >
                {clear.armed ? t('source.history.clearConfirm') : t('source.history.clear')}
              </div>
            )}
          </div>
      )}
    </div>
  );
  if (!mobile) return list;
  return (
    <>
      {/* takes the tap outside, so it closes the list and presses nothing under it */}
      <div className="url-history-backdrop" aria-hidden="true" onClick={history.leave} />
      {list}
    </>
  );
}

/** Keeps --history-room to what's left between a phone's list and the keyboard or the Log bar */
function useHistoryRoom(root: RefObject<HTMLDivElement | null>, on: boolean, rows: string): void {
  useEffect(() => {
    const list = root.current;
    if (!on || list === null) return;
    const viewport = window.visualViewport;
    const bar = [...document.querySelectorAll<HTMLElement>('.statusbar')].find((el) => el.offsetHeight > 0);
    // over a keyboard the start view brings the box to the top, so what's typed stays in view.
    // iOS only, as App.tsx sets data-keyboard nowhere else
    const startBox = list.closest('.source.simple')?.querySelector('.url-box');
    // fitted as the keyboard comes up or grows: App.tsx pins the window on every viewport scroll, and
    // measuring the scrolled view again would shrink the rows
    let fitted = Infinity;
    const fit = () => {
      const typing = document.documentElement.hasAttribute('data-keyboard') ? startBox : null;
      const height = viewport?.height ?? 0;
      if (!typing) fitted = Infinity;
      else if (height >= fitted) return;
      else {
        fitted = height;
        // at its full height there's the most to scroll by
        list.style.removeProperty('--history-room');
        typing.scrollIntoView({ block: 'start' });
      }
      const bottom = viewport ? viewport.offsetTop + viewport.height : window.innerHeight;
      const limit = Math.min(bottom, bar ? bar.getBoundingClientRect().top : bottom);
      const foot = list.querySelector<HTMLElement>('.url-history-foot')?.offsetHeight ?? 0;
      list.style.setProperty('--history-room', `${historyRoom(limit, list.getBoundingClientRect().top, foot)}px`);
      if (!typing) list.scrollIntoView({ block: 'nearest' });
    };
    fit();
    // Android's keyboard only grows the bar's padding, which no viewport event tells
    const observer = bar === undefined ? undefined : new ResizeObserver(fit);
    if (bar !== undefined) observer?.observe(bar, { box: 'border-box' });
    viewport?.addEventListener('resize', fit);
    viewport?.addEventListener('scroll', fit);
    window.addEventListener('resize', fit);
    return () => {
      observer?.disconnect();
      viewport?.removeEventListener('resize', fit);
      viewport?.removeEventListener('scroll', fit);
      window.removeEventListener('resize', fit);
    };
  }, [on, rows]);
}
