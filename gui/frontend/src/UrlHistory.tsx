// The history drop-down of the URL box (history.json, newest first). Its keys
// and states are historyModel.ts's; this holds them and draws the list.

import { useEffect, useRef, useState, type KeyboardEvent, type RefObject } from 'react';
import {
  clickedClear,
  closedText,
  firstClick,
  highlight,
  historyStep,
  latestOnly,
  listView,
  openList,
  pointerLeftClear,
  pointerOnClear,
  pressedClear,
  typedInList,
  withoutEntry,
  isLinkText,
  type ListModel,
  type Point,
} from './historyModel';
import { T, useI18n } from './i18n/react';
import { ChevronIcon } from './icons';
import { isMac } from './settingsShortcut';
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
  /** at is where the pointer clicked, absent for the keys */
  remove: (item: HistoryItem, at?: Point) => void;
  pressClear: () => void;
  clickClear: (at: Point) => void;
  /** The pointer is over the row at index */
  hover: (index: number) => void;
  overClear: (at: Point) => void;
  leftClear: (at: Point) => void;
}

interface Box {
  /** What the box's state holds, null while it shows the backend's URL */
  held: string | null;
  text: string;
  set: (value: string | null) => void;
  input: RefObject<HTMLInputElement | null>;
  busy: boolean;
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
  // for the callbacks that outlive the render that made them
  const latest = useRef({ model, box });
  latest.current = { model, box };
  const view = model === null ? { shown: [], clearAt: -1 } : listView(model, box.text);

  const show = () => {
    const field = box.input.current;
    if (box.busy || field === null) return;
    box.onOpen();
    const word = box.text.trim() !== '' && !isLinkText(box.text);
    // the arrow button gets the field the focus, for the keys to work; a link is
    // selected so typing replaces it, a word keeps the caret after it
    field.focus();
    if (word) {
      const value = field.value;
      field.value = '';
      field.value = value;
    } else {
      field.select();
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
  const remove = (item: HistoryItem, at?: Point) => {
    if (model === null) return;
    setModel(withoutEntry(model, box.text, item.url, at));
    setSaid(t('source.history.removed', { name: item.title || item.url }));
    store.remove(item.url).catch(reread);
  };
  const clear = (press: (from: ListModel) => ReturnType<typeof pressedClear>) => {
    if (model === null) return;
    const next = press({ ...model, active: view.clearAt, scroll: false });
    if (next.model.armed === model.armed && !next.cleared) return;
    setModel(next.model);
    setSaid(next.cleared ? t('source.history.cleared') : t('source.history.clearConfirm'));
    if (next.cleared) store.clear().catch(reread);
  };
  const pressClear = () => clear(pressedClear);

  const active = model?.active ?? -1;
  const onClear = view.clearAt >= 0 && active === view.clearAt;

  return {
    open,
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
    clickClear: (at) => clear((from) => clickedClear(from, at)),
    hover: (index) => {
      if (model !== null && index !== model.active) move(highlight(model, box.text, index, false));
    },
    overClear: (at) => {
      if (model === null) return;
      const next = pointerOnClear(model, box.text, at);
      if (next !== model) move(next);
    },
    leftClear: (at) => {
      if (model !== null) setModel(pointerLeftClear(model, at));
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
  useEffect(() => {
    if (history.open && history.scroll && history.active >= 0) {
      document.getElementById(`${URL_HISTORY_ID}-${history.active}`)?.scrollIntoView({ block: 'nearest' });
    }
  }, [history.open, history.scroll, history.active, history.shown.length]);
  if (!history.open) return null;
  const { clear } = history;
  return (
    // a press in the list keeps the focus in the field
    <div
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
            {history.shown.map((item, i) => (
              <li
                key={item.url}
                id={`${URL_HISTORY_ID}-${i}`}
                role="option"
                aria-selected={i === history.active}
                className={`url-history-item${i === history.active ? ' active' : ''}`}
                // not mouseenter: a list scrolling under a still pointer changes nothing
                onPointerMove={() => history.hover(i)}
                // a double-click on the row above's × can land here once it moved up
                onClick={(e) => {
                  if (firstClick(e)) history.pick(item);
                }}
              >
                <span className="url-history-title">{item.title || item.url}</span>
                <span className="url-history-date muted small">{historyDate(item.date, lang)}</span>
                {item.title !== '' && <span className="url-history-url muted small">{item.url}</span>}
                {/* hidden from readers, which get Shift+Del: an option's buttons aren't exposed */}
                <button
                  type="button"
                  tabIndex={-1}
                  aria-hidden="true"
                  className="url-history-remove"
                  title={t('source.history.removeTitle')}
                  onClick={(e) => {
                    e.stopPropagation();
                    if (firstClick(e)) history.remove(item, { x: e.clientX, y: e.clientY });
                  }}
                >
                  ×
                </button>
              </li>
            ))}
          </ul>
      )}
      {(history.shown.length > 0 || clear.shown) && (
          <div className={`url-history-foot${clear.armed ? ' armed' : ''}`} role="presentation">
            {history.shown.length > 0 && (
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
                onPointerMove={(e) => history.overClear({ x: e.clientX, y: e.clientY })}
                onPointerLeave={(e) => history.leftClear({ x: e.clientX, y: e.clientY })}
                // a double-click must not be both presses
                onClick={(e) => {
                  if (firstClick(e)) history.clickClear({ x: e.clientX, y: e.clientY });
                }}
              >
                {clear.armed ? t('source.history.clearConfirm') : t('source.history.clear')}
              </div>
            )}
          </div>
      )}
    </div>
  );
}
