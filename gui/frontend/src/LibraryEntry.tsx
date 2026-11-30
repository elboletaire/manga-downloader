// One series of the Library list: its grip, its URL box (editable), its remove
// button, and the meta line under them. Also the add box, the empty last row
// that turns a typed URL into a new series. The list owns the writes; a row
// only decides what its text means and shows the outcome.

import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode, type Ref } from 'react';
import { useI18n } from './i18n/react';
import { chaptersSummary } from './libraryOptions';
import {
  CheckIcon,
  ChevronIcon,
  ErrorIcon,
  GripIcon,
  LinkIcon,
  PlusIcon,
  RefreshIcon,
  SkipIcon,
  SlidersIcon,
  Spinner,
  TrashIcon,
} from './icons';
import {
  failedLastLine,
  invalidReason,
  isEditable,
  lockedAttrs,
  metaOf,
  probeReason,
  rowClass,
  rowStatus,
  rowText,
  seriesName,
  unlessLocked,
  updatedLine,
  urlCommit,
  type CommitTrigger,
} from './library';
import type { LibraryEntry as Entry, LibraryRow, LibraryRowState } from './types';

export interface EntryProps {
  entry: Entry;
  /** 1-based position and the list's length, for the handle's name */
  position: number;
  count: number;
  /** The library can't be changed: its file has an error, or an update runs */
  locked: boolean;
  /** A write is pending somewhere in the list: nothing can change until it settles */
  busy: boolean;
  /** This row's own write is pending */
  saving: boolean;
  /** Which edge the drop line is drawn on, when a drag would drop this row's place */
  dropEdge: 'top' | 'bottom' | null;
  /** Saves the URL (trimmed); resolves with the refusal, '' when saved */
  onSetURL: (url: string) => Promise<string>;
  /** Removes the series; resolves with the refusal, '' when removed */
  onRemove: () => Promise<string>;
  onGripDown: (e: PointerEvent<HTMLButtonElement>) => void;
  onGripMove: (e: PointerEvent<HTMLButtonElement>) => void;
  onGripUp: (e: PointerEvent<HTMLButtonElement>) => void;
  onGripCancel: (e: PointerEvent<HTMLButtonElement>) => void;
  onGripLost: (e: PointerEvent<HTMLButtonElement>) => void;
  onGripKey: (e: KeyboardEvent<HTMLButtonElement>) => void;
  /** Whether the own options panel is open, and what opens or closes it */
  open: boolean;
  onToggle: () => void;
  /** The own options panel, given only while it's open (the list renders it, as it has the library) */
  options: ReactNode;
  /** The series' row in the last update, null when the update didn't plan it */
  row: LibraryRow | null;
  /** Retries the series in an attended update (its failed row's Retry) */
  onRetry: () => void;
  /** Why a Retry can't start now (a Series load or download runs), '' when it can */
  retryWhy?: string;
}

/** A row's state as an icon, beside its words; none while it waits or after a cancel */
export function RowIcon({ state }: { state: LibraryRowState }) {
  switch (state) {
    case 'checking':
    case 'downloading':
      return <Spinner size={14} />;
    case 'done':
      return <CheckIcon size={14} />;
    case 'uptodate':
      return <SkipIcon size={14} />;
    case 'failed':
      return <ErrorIcon size={14} />;
    default:
      return null;
  }
}

/** One series: its URL box, the handle and remove beside it, and under them what the cache knows, or why it can't run. */
export function LibraryEntry({
  entry,
  position,
  count,
  locked,
  busy,
  saving,
  dropEdge,
  onSetURL,
  onRemove,
  onGripDown,
  onGripMove,
  onGripUp,
  onGripCancel,
  onGripLost,
  onGripKey,
  open,
  onToggle,
  options,
  row,
  onRetry,
  retryWhy = '',
}: EntryProps) {
  const { t, lang } = useI18n();
  const now = Date.now();
  const name = seriesName(entry);
  const [text, setText] = useState(entry.url);
  const [failure, setFailure] = useState('');
  // a same-tick second commit (Enter, then the blur it causes) finds this set
  const inFlight = useRef(false);
  useEffect(() => {
    setText(entry.url);
  }, [entry.url]);

  const editable = isEditable(entry);
  const inputLocked = locked || busy || !editable;
  const refuse = (error: string) => {
    setText(entry.url);
    setFailure(error);
  };

  /** Commits the box as the trigger leaves it: Enter may remove, leaving the box never does */
  const commit = async (trigger: CommitTrigger) => {
    if (inputLocked || inFlight.current) return;
    const change = urlCommit(entry.url, text, trigger);
    if (change.do === 'none') {
      if (change.restore) setText(entry.url);
      return;
    }
    inFlight.current = true;
    setFailure('');
    const error = change.do === 'remove' ? await onRemove() : await onSetURL(change.url);
    inFlight.current = false;
    if (error !== '') refuse(error);
  };

  const removeNow = async () => {
    if (locked || busy || inFlight.current) return;
    inFlight.current = true;
    setFailure('');
    const error = await onRemove();
    inFlight.current = false;
    if (error !== '') refuse(error);
  };

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      void commit('enter');
    } else if (e.key === 'Escape') {
      setText(entry.url);
      setFailure('');
    }
  };

  // a run's row says what the update did; without one, the cache's last result says it
  const failed = row === null ? failedLastLine(entry.last, t) : '';
  // a lookup's failure is shown only while no update has the row: the run's status wins
  const lookupFailed = row === null ? probeReason(entry, t) : '';
  const invalid = entry.invalid !== null;
  // the series' own chapter range, worded as the row shows it; its whole text goes in title
  const range = entry.chapterRange === '' ? null : chaptersSummary(entry.chapterRange);
  const rangeText =
    range === null ? '' : range.kind === 'from' ? t('library.entry.chaptersFrom', { number: range.number }) : t('library.entry.chaptersOnly', { range: range.range });
  const rangeSpan = rangeText === '' ? null : <span className="rest chapters" title={rangeText}>· {rangeText}</span>;
  // inside the title line, so it shrinks first and the title and host keep their room
  const failedSpan =
    failed === '' ? null : (
      <span className="st st-failed" title={failed}>
        <ErrorIcon size={14} />
        <span>{failed}</span>
      </span>
    );

  let what: ReactNode;
  if (entry.invalid !== null) {
    what = (
      <>
        <span className="st st-invalid">
          <ErrorIcon size={14} />
        </span>
        <span className="entry-what">
          <span id={`library-why-${entry.id}`}>{invalidReason(entry.invalid, t)}</span>
          {failedSpan}
        </span>
      </>
    );
  } else if (row !== null) {
    const status = rowStatus(row, entry.values.packAs, t);
    what = (
      <span className="entry-what">
        {entry.title !== '' ? <span className="entry-title">{entry.title}</span> : <span className="host">{entry.host}</span>}
        {/* the head (the state, or what was saved) never shrinks; the reason after it does, with the whole text in title */}
        <span className={`st st-row ${rowClass(row)}`} title={rowText(row, entry.values.packAs, t)}>
          <span className="st-lead">
            <RowIcon state={row.state} />
            <span className="st-head">{status.head}</span>
          </span>
          {status.rest !== '' && <span className="st-rest">· {status.rest}</span>}
        </span>
      </span>
    );
  } else if (entry.probing) {
    // the host gives way first, as the title does: the spinner and the word never shrink
    what = (
      <span className="entry-what">
        <span className="host">{entry.host}</span>
        <span className="st st-row st-checking">
          <span className="st-lead">
            <Spinner size={13} />
            <span className="st-head">{t('library.entry.checking')}</span>
          </span>
        </span>
      </span>
    );
  } else if (lookupFailed !== '') {
    // the series still updates at its turn, so the head doesn't say it's skipped
    const head = t('library.entry.lookupFailed');
    what = (
      <span className="entry-what">
        {entry.title !== '' ? <span className="entry-title">{entry.title}</span> : <span className="host">{entry.host}</span>}
        <span className="st st-row st-failed" title={t('library.row.joined', { head, rest: lookupFailed })}>
          <span className="st-lead">
            <ErrorIcon size={14} />
            <span className="st-head">{head}</span>
          </span>
          <span className="st-rest" title={lookupFailed}>
            · {lookupFailed}
          </span>
        </span>
      </span>
    );
  } else {
    const meta = metaOf(entry);
    what = (
      <span className="entry-what">
        {meta.title === undefined ? (
          <>
            <span className="host">{meta.host}</span>
            {rangeSpan}
          </>
        ) : (
          <>
            <span className="entry-title">{meta.title}</span>
            <span className="host">{meta.host}</span>
            {rangeSpan}
            {meta.chapters !== undefined && (
              <span className="rest count">· {t('count.chapter', { count: meta.chapters })}</span>
            )}
            {meta.files !== undefined && (
              <span className="rest count">· {t('library.entry.files', { count: meta.files })}</span>
            )}
            {meta.latest !== undefined && (
              <span className="rest">· {t('library.entry.latest', { number: meta.latest })}</span>
            )}
          </>
        )}
        <span className="rest">· {updatedLine(entry.updated, now, t, lang)}</span>
        {failedSpan}
      </span>
    );
  }

  const own = entry.own.length;
  const optsText =
    own > 0 ? (
      <>
        <span className="own-count" aria-hidden="true">
          {own}
        </span>
        <span>{t('library.entry.ownOptions', { count: own })}</span>
        <span className="sr-only">({own})</span>
      </>
    ) : (
      <span>{t('library.entry.usesDefaults')}</span>
    );
  // locked controls stay focusable (aria-disabled, not disabled): a write that starts as focus
  // leaves a box must not drop focus to the page, so each handler ignores the event instead
  const off = locked || busy;
  const lock = lockedAttrs(off);
  // a Retry is also refused while a Series load or download runs: it stays, locked, with the reason
  const retryOff = off || retryWhy !== '';

  return (
    <li
      className={`entry${invalid ? ' invalid' : ''}${dropEdge !== null ? ` drop-target drop-${dropEdge}` : ''}`}
      data-entry={entry.id}
    >
      <div className="entry-main">
        <button
          type="button"
          className="grip"
          {...lock}
          aria-label={t('library.entry.gripLabel', { name, position, count })}
          title={t('library.entry.gripTitle')}
          onPointerDown={unlessLocked(off, onGripDown)}
          onPointerMove={onGripMove}
          onPointerUp={onGripUp}
          onPointerCancel={onGripCancel}
          onLostPointerCapture={onGripLost}
          onKeyDown={unlessLocked(off, onGripKey)}
        >
          <GripIcon size={14} />
        </button>
        <div className={`url-box entry-url${invalid ? ' invalid' : ''}${editable ? '' : ' fixed'}`}>
          <LinkIcon size={14} className="url-icon" />
          <input
            className="url-input"
            value={text}
            readOnly={inputLocked}
            spellCheck={false}
            autoComplete="off"
            placeholder={t('library.entry.clearHint')}
            aria-busy={saving || undefined}
            aria-invalid={invalid ? true : undefined}
            aria-describedby={invalid ? `library-why-${entry.id}` : undefined}
            aria-label={t('library.entry.urlLabel', { name })}
            onChange={(e) => {
              setText(e.target.value);
              setFailure('');
            }}
            onKeyDown={onKeyDown}
            onBlur={() => void commit(document.hasFocus() ? 'blur' : 'window')}
          />
        </div>
        <button
          type="button"
          className="btn small ghost icon-only entry-del"
          {...lock}
          onClick={unlessLocked(off, () => void removeNow())}
          aria-label={t('library.entry.remove', { name })}
          title={t('library.entry.removeTitle')}
        >
          <TrashIcon size={14} />
        </button>
        <div className="entry-meta">
          {what}
          {entry.invalid !== null && !entry.invalid.editable && (
            <span className="entry-fix">{t('library.entry.fixInFile')}</span>
          )}
          {entry.fileTag !== '' && (
            <span className="file-tag">
              {entry.fileTag === 'added' ? t('library.entry.tagAdded') : t('library.entry.tagChanged')}
            </span>
          )}
          {saving && (
            <span className="entry-saving">
              <Spinner size={13} /> {t('library.entry.saving')}
            </span>
          )}
          {failure !== '' && <span className="error-text">{failure}</span>}
          {/* a Retry is for a series that failed in the last run, and only once that run is over */}
          {row !== null && row.state === 'failed' && !locked && entry.invalid === null && (
            <button
              type="button"
              className="btn small entry-opts"
              {...lockedAttrs(retryOff)}
              data-retry={entry.id}
              title={retryWhy !== '' ? retryWhy : undefined}
              onClick={unlessLocked(retryOff, onRetry)}
              aria-label={t('library.row.retryLabel', { name })}
            >
              <RefreshIcon size={13} />
              {t('library.row.retry')}
            </button>
          )}
          {editable ? (
            <button
              type="button"
              // with a run's status beside it, the options button keeps its icon and count, so the status has the room
              className={`btn small ghost entry-opts${own > 0 ? ' own' : ''}${row !== null ? ' compact' : ''}`}
              aria-expanded={open}
              aria-controls={`library-own-${entry.id}`}
              title={t('library.entry.optionsTitle', { name })}
              aria-label={t('library.entry.optionsLabel', { name, count: own })}
              onClick={onToggle}
            >
              <SlidersIcon size={13} />
              {optsText}
              <ChevronIcon size={13} className="chev" />
            </button>
          ) : (
            <span className={`entry-opts${own > 0 ? ' own' : ''}`}>
              <SlidersIcon size={13} />
              {optsText}
            </span>
          )}
        </div>
        {row !== null && row.state === 'downloading' ? (
          <div
            className="bar entry-bar"
            role="progressbar"
            aria-label={t('library.row.progress', { name })}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(row.fraction * 100)}
          >
            <span style={{ transform: `scaleX(${row.fraction})` }} />
          </div>
        ) : (
          // a series in an update keeps the bar's room, so the list doesn't jump as downloads start and end
          row !== null && <div className="bar entry-bar bar-idle" aria-hidden="true" />
        )}
      </div>
      {options}
    </li>
  );
}

export interface AddProps {
  value: string;
  onChange: (text: string) => void;
  /** The one box of an empty library: larger, centred under the mascot */
  big: boolean;
  /** The library can't be changed, or a write is pending */
  locked: boolean;
  /** The refusal of the last add, '' when none */
  error: string;
  /** Adds the box's text, on Enter or when the box is left inside the window */
  onCommit: (trigger: CommitTrigger) => void;
  /** Takes the paste's text when it has a line break, which adds each of its lines */
  onPaste: (text: string) => void;
  inputRef: Ref<HTMLInputElement>;
}

/** The empty last row: a URL box that adds the series it holds, and keeps the focus for the next one */
export function AddEntry({ value, onChange, big, locked, error, onCommit, onPaste, inputRef }: AddProps) {
  const { t } = useI18n();
  const box = (
    <div className={`url-box entry-url${big ? ' big' : ''}`}>
      {big ? <LinkIcon size={14} className="url-icon" /> : <PlusIcon size={14} className="url-icon" />}
      <input
        ref={inputRef}
        className="url-input"
        value={value}
        readOnly={locked}
        spellCheck={false}
        autoComplete="off"
        placeholder={t('library.entry.addPlaceholder')}
        aria-invalid={error !== '' ? true : undefined}
        aria-label={t('library.entry.addLabel')}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            onCommit('enter');
          }
        }}
        onBlur={() => onCommit(document.hasFocus() ? 'blur' : 'window')}
        onPaste={(e) => {
          const text = e.clipboardData.getData('text');
          // one line pastes into the box as usual; a line break adds each line
          if (!/[\r\n]/.test(text)) return;
          e.preventDefault();
          onPaste(text);
        }}
      />
    </div>
  );

  if (big) {
    return (
      <>
        {box}
        {error !== '' && <p className="error-text add-error">{error}</p>}
      </>
    );
  }

  return (
    <li className="entry new">
      <div className="entry-main">
        <span />
        {box}
        <span />
      </div>
      {error !== '' && (
        <div className="entry-meta">
          <span className="error-text">{error}</span>
        </div>
      )}
    </li>
  );
}
