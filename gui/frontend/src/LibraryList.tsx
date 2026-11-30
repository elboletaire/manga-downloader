// The library's list: the head with its counts, the strips about the file, the
// rows with the add box under them, and the footer; or, for a library with no
// series yet, the empty state with the happy mascot and the one box that adds
// the first. The list owns the writes: one at a time, each refusal in the banner
// and by the row, moves by drag or by key, and where focus goes after a write.

import { useLayoutEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode } from 'react';
import { AddEntry, LibraryEntry } from './LibraryEntry';
import { Mascot } from './Mascot';
import { T, useI18n } from './i18n/react';
import { errorMessage } from './format';
import { ErrorIcon, FileIcon, RefreshIcon } from './icons';
import { addedText, changesText, countsOf, removedText, seriesName, urlCommit } from './library';
import { keyTarget, movedText, moveTo, targetIndex, type Extent } from './reorder';
import type { LibraryWrites } from './useLibrary';
import type { Library, LibraryEntry as Entry } from './types';

interface Props {
  library: Library;
  running: boolean;
  writes: LibraryWrites;
  onReload: () => void;
  onDismiss: () => void;
  onOpenFile: () => void;
  /** The last write's refusal, '' when the last one went through */
  onError: (text: string) => void;
  /** What the live region says, after a move, an add or a removal */
  onAnnounce: (text: string) => void;
}

/** What is being written: a row's id, the add box, or a move */
type Writing = number | 'add' | 'move' | null;

interface Drag {
  id: number;
  from: number;
  /** the rows' extents when the drag began; the list doesn't move while it runs */
  rows: Extent[];
}

export function LibraryList({ library, running, writes, onReload, onDismiss, onOpenFile, onError, onAnnounce }: Props) {
  const { t, lang } = useI18n();
  const counts = countsOf(library);
  const { error, notice, entries } = library;
  const changes = notice === null ? '' : changesText(notice, t, lang);
  // a library that can't be read, or an update running, takes no change
  const locked = error !== null || running;

  const [writing, setWriting] = useState<Writing>(null);
  const busy = useRef(false);
  const [draft, setDraft] = useState('');
  const [addError, setAddError] = useState('');
  const [target, setTarget] = useState<{ id: number; to: number } | null>(null);
  const list = useRef<HTMLOListElement>(null);
  const addInput = useRef<HTMLInputElement>(null);
  const drag = useRef<Drag | null>(null);
  // where focus goes once the next library arrives: a row's handle, or the add box
  const refocus = useRef<number | 'add' | null>(null);

  // a write moves or removes the element that had focus, so focus is put back on the new one
  useLayoutEffect(() => {
    const next = refocus.current;
    if (next === null) return;
    refocus.current = null;
    const el =
      next === 'add'
        ? addInput.current
        : list.current?.querySelector<HTMLButtonElement>(`li[data-entry="${next}"] .grip`);
    el?.focus();
  }, [library]);

  /** One write at a time: its refusal goes to the banner and comes back for the row to show */
  const write = async (who: Writing, op: () => Promise<unknown>): Promise<string> => {
    busy.current = true;
    setWriting(who);
    try {
      await op();
      onError('');
      return '';
    } catch (e) {
      const text = errorMessage(e, t);
      onError(text);
      return text;
    } finally {
      busy.current = false;
      setWriting(null);
    }
  };

  const setURL = (entry: Entry, url: string): Promise<string> => write(entry.id, () => writes.setEntryURL(entry.id, url));

  const removeRow = async (entry: Entry): Promise<string> => {
    if (locked || busy.current) return '';
    // a removed row's focus would be lost; the add box takes it when the focus was in the row
    const focused = list.current?.querySelector(`li[data-entry="${entry.id}"]`)?.contains(document.activeElement);
    if (focused) refocus.current = 'add';
    const failure = await write(entry.id, () => writes.removeEntry(entry.id));
    if (failure !== '') {
      refocus.current = null;
    } else {
      onAnnounce(removedText(t, seriesName(entry)));
    }

    return failure;
  };

  const moveRow = async (entry: Entry, to: number) => {
    if (locked || busy.current || to === entries.findIndex((e) => e.id === entry.id)) return;
    refocus.current = entry.id;
    const failure = await write('move', () => writes.moveEntry(entry.id, to));
    if (failure !== '') {
      refocus.current = null;
    } else {
      onAnnounce(movedText(t, seriesName(entry), to + 1, entries.length));
    }
  };

  /** Adds each URL in order, stopping at the first refusal; a paste of several lines says which one */
  const addLines = async (urls: string[], fromDraft: boolean) => {
    if (locked || busy.current) return;
    refocus.current = 'add';
    busy.current = true;
    setWriting('add');
    let added = '';
    let refusal = '';
    for (let i = 0; i < urls.length; i++) {
      try {
        const next = await writes.addEntry(urls[i]);
        added = seriesName(next.entries[next.entries.length - 1]);
      } catch (e) {
        const reason = errorMessage(e, t);
        refusal = urls.length > 1 ? t('library.add.refusedLine', { line: i + 1, error: reason }) : reason;
        break;
      }
    }
    // nothing was added, so no library arrives to take the focus
    if (added === '') refocus.current = null;
    busy.current = false;
    setWriting(null);
    setAddError(refusal);
    onError(refusal);
    if (added !== '') onAnnounce(addedText(t, added));
    if (refusal === '' && fromDraft) setDraft('');
  };

  const commitDraft = () => {
    const change = urlCommit('', draft);
    if (change.do === 'set') void addLines([change.url], true);
  };

  const grab = (entry: Entry, index: number, e: PointerEvent<HTMLButtonElement>) => {
    if (e.button !== 0 || locked || busy.current) return;
    const rows = list.current ? [...list.current.querySelectorAll<HTMLElement>(':scope > li[data-entry]')] : [];
    e.currentTarget.setPointerCapture(e.pointerId);
    drag.current = { id: entry.id, from: index, rows: rows.map((row) => row.getBoundingClientRect()) };
    setTarget({ id: entry.id, to: index });
  };

  const drop = (e: PointerEvent<HTMLButtonElement>, release: boolean) => {
    const d = drag.current;
    if (d === null) return;
    drag.current = null;
    setTarget(null);
    if (!release) return;
    const to = targetIndex(d.rows, e.clientY);
    const entry = entries.find((x) => x.id === d.id);
    if (entry !== undefined && to !== d.from) void moveRow(entry, to);
  };

  const dragOver = (e: PointerEvent<HTMLButtonElement>) => {
    const d = drag.current;
    if (d === null) return;
    setTarget({ id: d.id, to: targetIndex(d.rows, e.clientY) });
  };

  const gripKey = (entry: Entry, index: number, e: KeyboardEvent<HTMLButtonElement>) => {
    const to = keyTarget(e.key, index, entries.length);
    if (to === undefined) return;
    e.preventDefault();
    if (to !== index) void moveRow(entry, to);
  };

  // the one add box: under the mascot while the library is empty, else the list's last row; moving between them remounts it, so focus follows (refocus)
  const addBox = (big: boolean) => (
    <AddEntry
      value={draft}
      onChange={setDraft}
      big={big}
      locked={locked}
      saving={writing === 'add'}
      error={addError}
      onCommit={commitDraft}
      onPaste={(lines) => {
        if (lines.length > 0) void addLines(lines, false);
      }}
      inputRef={addInput}
    />
  );

  return (
    <section className="panel" aria-label={t('library.list.title')}>
      {entries.length > 0 && (
        <div className="series-head">
          <div className="series-id">
            <h2 className="series-title">{t('library.list.title')}</h2>
            <p className="series-meta">
              <span className="host">{t('library.list.series', { count: counts.series })}</span>
              {counts.own > 0 && (
                <>
                  <span>·</span>
                  <span>{t('library.list.withOwn', { count: counts.own })}</span>
                </>
              )}
              {counts.invalid > 0 && (
                <>
                  <span>·</span>
                  <span className="error-text">{t('library.list.cantUpdate', { count: counts.invalid })}</span>
                </>
              )}
            </p>
          </div>
        </div>
      )}

      {notice !== null && (
        <div className="strip info" role="status">
          <FileIcon size={14} />
          <p>
            {changes === '' ? <T k="library.changed.textNone" /> : <T k="library.changed.text" values={{ changes }} />}
          </p>
          <div className="strip-actions">
            <button type="button" className="btn small ghost" onClick={onDismiss}>
              {t('library.changed.dismiss')}
            </button>
          </div>
        </div>
      )}
      {error !== null && (
        <div className="strip bad" role="alert">
          <ErrorIcon size={14} />
          <p>
            <T k="library.broken.text" />
            <br />
            <span className="mono">
              {error.line > 0 ? t('library.broken.line', { line: error.line, reason: error.reason }) : error.reason}
            </span>
          </p>
          <div className="strip-actions">
            <button type="button" className="btn small" onClick={onOpenFile}>
              {t('library.broken.openFile')}
            </button>
            <button type="button" className="btn small" onClick={onReload} disabled={running}>
              <RefreshIcon size={13} /> {t('source.load.reload')}
            </button>
          </div>
        </div>
      )}

      {entries.length === 0 ? (
        <div className="empty-lib">
          <Mascot expression="happy" size={72} />
          <h2>{t('library.empty.title')}</h2>
          <p>{t('library.empty.text')}</p>
          {addBox(true)}
          <p className="empty-note">
            <T k="library.empty.note" />
          </p>
        </div>
      ) : (
        <>
          <div className="list">
            <ol className={`lib-list${locked ? ' locked' : ''}`} aria-label={t('library.list.label')} ref={list}>
              {entries.map((entry, index) => (
                <LibraryEntry
                  key={entry.id}
                  entry={entry}
                  position={index + 1}
                  count={entries.length}
                  locked={locked}
                  busy={writing !== null}
                  saving={writing === entry.id}
                  dropTarget={target !== null && target.id !== entry.id && target.to === index}
                  onSetURL={(url) => setURL(entry, url)}
                  onRemove={() => removeRow(entry)}
                  onGripDown={(e) => grab(entry, index, e)}
                  onGripMove={dragOver}
                  onGripUp={(e) => drop(e, e.type === 'pointerup')}
                  onGripKey={(e) => gripKey(entry, index, e)}
                />
              ))}
              {addBox(false)}
            </ol>
          </div>
          <div className="list-foot">
            <T k="library.list.foot" />
          </div>
        </>
      )}
    </section>
  );
}
