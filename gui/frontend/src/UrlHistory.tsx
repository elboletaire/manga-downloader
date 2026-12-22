// The history drop-down of the URL box: the series loaded before
// (history.json, newest first) under the field, each with its title, URL and
// date. The arrow button or ↓ in the field opens it; once open, typing filters
// it by title or URL, ↑/↓ move, Enter picks, and Esc or a press outside closes.
// Picking fills the field and loads the series, as a paste does.

import { useEffect, useRef, useState, type KeyboardEvent, type RefObject } from 'react';
import { useI18n } from './i18n/react';
import { ChevronIcon } from './icons';
import type { HistoryItem } from './types';

export const URL_HISTORY_ID = 'url-history';

/** The entries whose title or URL holds query, ignoring case; all of them for "" */
export function filterHistory(items: HistoryItem[], query: string): HistoryItem[] {
  const q = query.trim().toLowerCase();
  if (q === '') return items;
  return items.filter((i) => i.title.toLowerCase().includes(q) || i.url.toLowerCase().includes(q));
}

/** What a key in the field does to the list: open it, move the highlight, close it, pick the highlighted entry, or nothing (the field keeps the key) */
export type HistoryStep =
  | { do: 'open' }
  | { do: 'move'; active: number }
  | { do: 'close' }
  | { do: 'pick'; index: number }
  | { do: 'none' };

/** The step for key, with the list open or not, active highlighted among count entries */
export function historyStep(key: string, open: boolean, active: number, count: number): HistoryStep {
  if (key === 'ArrowDown') {
    return open ? { do: 'move', active: Math.min(active + 1, count - 1) } : { do: 'open' };
  }
  if (!open) return { do: 'none' };
  if (key === 'ArrowUp') return { do: 'move', active: Math.max(active - 1, 0) };
  if (key === 'Escape') return { do: 'close' };
  if (key === 'Enter' && active >= 0 && active < count) return { do: 'pick', index: active };
  return { do: 'none' };
}

/** A read of the history that a close, or a newer read, leaves stale: start() tells whether it still counts */
export function latestOnly() {
  let last = 0;
  return {
    start: () => {
      const mine = ++last;
      return () => mine === last;
    },
    cancel: () => {
      last++;
    },
  };
}

/** Whether a press landed in the URL box, which holds the field, its buttons and the list */
export function inUrlBox(target: EventTarget | null): boolean {
  return (target as Partial<Element> | null)?.closest?.('.url-box') != null;
}

export interface UrlHistory {
  open: boolean;
  /** No series was ever loaded, as opposed to none matching what was typed */
  empty: boolean;
  /** The entries shown: the history filtered by what was typed since it opened */
  shown: HistoryItem[];
  /** The highlighted entry of shown, -1 for none */
  active: number;
  toggle: () => void;
  close: () => void;
  /** The field's text changed: an open list filters by it */
  typed: (value: string) => void;
  /** The field's keys; true when the list took the key */
  onKeyDown: (e: KeyboardEvent<HTMLInputElement>) => boolean;
  pick: (item: HistoryItem) => void;
}

export function useUrlHistory(
  load: () => Promise<HistoryItem[]>,
  onPick: (url: string) => void,
  { input, busy }: { input: RefObject<HTMLInputElement | null>; busy: boolean },
): UrlHistory {
  const [open, setOpen] = useState(false);
  const [items, setItems] = useState<HistoryItem[]>([]);
  const [query, setQuery] = useState('');
  const [active, setActive] = useState(-1);
  const [reads] = useState(latestOnly);
  const shown = filterHistory(items, query);

  const show = () => {
    // selected, so the first key replaces the URL and filters; the arrow button
    // gets the field the focus, for the keys to work
    input.current?.focus();
    input.current?.select();
    const current = reads.start();
    load()
      .then((list) => {
        if (!current()) return;
        setItems(list);
        setQuery('');
        setActive(-1);
        setOpen(true);
      })
      .catch(() => undefined);
  };
  const close = () => {
    reads.cancel();
    setOpen(false);
    setActive(-1);
  };
  // a load started another way (a paste, Enter, a filter) leaves no list behind
  useEffect(() => {
    if (busy) close();
  }, [busy]);
  useEffect(() => {
    if (!open) return;
    const press = (e: PointerEvent) => {
      if (!inUrlBox(e.target)) close();
    };
    document.addEventListener('pointerdown', press, true);
    return () => document.removeEventListener('pointerdown', press, true);
  }, [open]);
  const pick = (item: HistoryItem) => {
    close();
    onPick(item.url);
  };

  return {
    open,
    empty: items.length === 0,
    shown,
    active,
    toggle: () => (open ? close() : show()),
    close,
    typed: (value) => {
      if (open) {
        setQuery(value);
        setActive(-1);
      }
    },
    onKeyDown: (e) => {
      const step = historyStep(e.key, open, active, shown.length);
      switch (step.do) {
        case 'open':
          show();
          return true;
        case 'move':
          setActive(step.active);
          return true;
        case 'close':
          close();
          return true;
        case 'pick':
          pick(shown[step.index]);
          return true;
        case 'none':
          return false;
      }
    },
    pick,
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
    if (history.open && history.active >= 0) {
      document.getElementById(`${URL_HISTORY_ID}-${history.active}`)?.scrollIntoView({ block: 'nearest' });
    }
  }, [history.open, history.active]);
  if (!history.open) return null;
  return (
    // a press in the list keeps the focus in the field
    <div id={URL_HISTORY_ID} className="url-history" onMouseDown={(e) => e.preventDefault()}>
      {history.shown.length === 0 ? (
        <p className="url-history-empty muted small" role="status">
          {history.empty ? t('source.history.empty') : t('source.history.noMatch')}
        </p>
      ) : (
        <ul role="listbox" aria-label={t('source.history.title')}>
          {history.shown.map((item, i) => (
            <li
              key={item.url}
              id={`${URL_HISTORY_ID}-${i}`}
              role="option"
              aria-selected={i === history.active}
              className={`url-history-item${i === history.active ? ' active' : ''}`}
              onClick={() => history.pick(item)}
            >
              <span className="url-history-title">{item.title || item.url}</span>
              <span className="url-history-date muted small">{historyDate(item.date, lang)}</span>
              {item.title !== '' && <span className="url-history-url muted small">{item.url}</span>}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
