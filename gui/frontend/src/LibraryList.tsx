// The library's list: the head with its counts, the strips about the file, the
// rows with the add box under them, and the footer; or, for a library with no
// series yet, the empty state with the happy mascot and the one box that adds
// the first. The list owns the writes: one at a time, locked while one is
// pending, each refusal in the banner and by the row, moves by drag or by key,
// and where focus goes once a write settles.

import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
} from 'react';
import { AddEntry, LibraryEntry } from './LibraryEntry';
import { EntryOptions } from './EntryOptions';
import type { EntryFiles } from './FilesOnDisk';
import { Mascot } from './Mascot';
import { T, useI18n } from './i18n/react';
import { errorMessage } from './format';
import { ErrorIcon, FileIcon, RefreshIcon } from './icons';
import {
  addPasted,
  addedText,
  changesText,
  countsOf,
  focusAfter,
  isEditable,
  joinSentences,
  removedText,
  seriesName,
  splitPaste,
  urlCommit,
  type AddRefusal,
  type CommitTrigger,
  type PastedLine,
} from './library';
import { dropEdge, insideBox, keyTarget, movedText, targetIndex } from './reorder';
import type { EntryWrites, LibraryWrites } from './useLibrary';
import type { Library, LibraryEntry as Entry, LibraryKey, LibraryRun } from './types';

interface Props {
  library: Library;
  /** The keys a library file can hold, for the own options panels */
  keys: LibraryKey[];
  running: boolean;
  /** The last update's run: each series' row in it, when it planned the series */
  run: LibraryRun | null;
  writes: LibraryWrites & EntryWrites;
  /** The calls an own options panel makes for its files on disk */
  files: EntryFiles;
  /** The series whose own options panel is open, by entry id */
  open: number[];
  onToggle: (id: number) => void;
  onReload: () => void;
  onDismiss: () => void;
  onOpenFile: () => void;
  /** The last write's refusal, '' when the last one went through */
  onError: (text: string) => void;
  /** What the live region says, after a move, an add or a removal */
  onAnnounce: (text: string) => void;
  /** A library write is pending in another form: the rows and the add box lock until it settles */
  writing: boolean;
  /** Retries the series whose ids are given, attended */
  onRetry: (ids: number[]) => void;
  /** Why a Retry can't start now (a Series load or download runs), '' when it can */
  retryWhy?: string;
}

/** What is being written: a row's id, the add box, or a move */
type Writing = number | 'add' | 'move' | null;

/** A drag in progress: the row, where it started and where the pointer is over now */
interface Target {
  id: number;
  from: number;
  to: number;
}

/** A drag's state outside React: the grip holding the pointer, and the frame loop that follows it */
interface Drag {
  id: number;
  from: number;
  grip: HTMLButtonElement;
  pointer: number;
  y: number;
  frame: number;
  onKey: (e: KeyboardEvent) => void;
}

/** How far from the list's top or bottom edge a drag scrolls it */
const SCROLL_EDGE = 40;

export function LibraryList({
  library,
  keys,
  running,
  run,
  writes,
  files,
  open,
  onToggle,
  onReload,
  onDismiss,
  onOpenFile,
  onError,
  onAnnounce,
  writing: sharedWriting,
  onRetry,
  retryWhy,
}: Props) {
  const { t, lang } = useI18n();
  const counts = countsOf(library);
  const rows = new Map((run?.rows ?? []).map((row) => [row.id, row]));
  const { error, notice, entries } = library;
  const changes = notice === null ? '' : changesText(notice, t, lang);
  // a library that can't be read, or an update running, takes no change
  const locked = error !== null || running;

  const [writing, setWriting] = useState<Writing>(null);
  const busy = useRef(false);
  const [draft, setDraft] = useState('');
  const [addError, setAddError] = useState('');
  const [target, setTarget] = useState<Target | null>(null);
  const list = useRef<HTMLOListElement>(null);
  const addInput = useRef<HTMLInputElement>(null);
  const drag = useRef<Drag | null>(null);
  // where focus goes once the pending write settles: a row's handle, or the add box
  const refocus = useRef<number | 'add' | null>(null);

  // a write moves or removes the element that had focus, so focus goes back once the write has settled,
  // when the buttons are enabled again (the controls stay focusable meanwhile, but a remounted row needs it again)
  useLayoutEffect(() => {
    if (writing !== null) return;
    const next = refocus.current;
    if (next === null) return;
    refocus.current = null;
    const el =
      next === 'add'
        ? addInput.current
        : list.current?.querySelector<HTMLButtonElement>(`li[data-entry="${next}"] .grip`);
    el?.focus();
  }, [library, writing]);

  // a drag in progress must not outlive the list: its frame loop and window listener would keep running
  useEffect(
    () => () => {
      const d = drag.current;
      if (d === null) return;
      drag.current = null;
      cancelAnimationFrame(d.frame);
      window.removeEventListener('keydown', d.onKey, true);
    },
    [],
  );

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
    refocus.current = focusAfter({ kind: 'remove' });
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
    // kept on a refusal too: the row stays where it was, and its grip is where focus belongs
    refocus.current = focusAfter({ kind: 'move', id: entry.id });
    const failure = await write('move', () => writes.moveEntry(entry.id, to));
    if (failure === '') {
      onAnnounce(movedText(t, seriesName(entry), to + 1, entries.length));
    }
  };

  /** The line the banner and the add box show for a refused add: a paste names its line and what came after it */
  const refusalText = (refusal: AddRefusal, pasted: boolean): string => {
    if (!pasted) return refusal.reason;
    const head = t('library.add.refusedLine', { line: refusal.line, error: refusal.reason });

    return refusal.after > 0 ? joinSentences(head, t('library.add.later', { count: refusal.after }), lang) : head;
  };

  /** Adds the lines in order. A refusal keeps its URL in the box, and the lines after it are not added. */
  const addLines = async (lines: PastedLine[], fromDraft: boolean) => {
    if (locked || busy.current || lines.length === 0) return;
    busy.current = true;
    setWriting('add');
    refocus.current = focusAfter({ kind: 'add' });
    const run = await addPasted(lines, (url) => writes.addEntry(url), (e) => errorMessage(e, t));
    busy.current = false;
    setWriting(null);
    if (run.added === 0) refocus.current = null;

    const message = run.refusal === null ? '' : refusalText(run.refusal, !fromDraft);
    setAddError(message);
    onError(message);
    if (run.added > 0) onAnnounce(addedText(t, run.name, run.added));
    if (run.refusal !== null) setDraft(run.refusal.url);
    else if (fromDraft) setDraft('');
  };

  const commitDraft = (trigger: CommitTrigger) => {
    const change = urlCommit('', draft, trigger);
    if (change.do === 'set') void addLines([{ line: 1, url: change.url }], true);
  };

  /** The rows' extents as they are now: scrolling, and the drag's own moves, can change them */
  const rowRects = (): DOMRect[] =>
    list.current
      ? [...list.current.querySelectorAll<HTMLElement>(':scope > li[data-entry]')].map((row) => row.getBoundingClientRect())
      : [];

  /** Ends the drag: a drop moves the row where the pointer is, anything else leaves every row where it was */
  const finish = (drop: boolean) => {
    const d = drag.current;
    if (d === null) return;
    drag.current = null;
    cancelAnimationFrame(d.frame);
    window.removeEventListener('keydown', d.onKey, true);
    if (d.grip.hasPointerCapture(d.pointer)) d.grip.releasePointerCapture(d.pointer);
    setTarget(null);
    const entry = drop ? library.entries.find((x) => x.id === d.id) : undefined;
    if (entry === undefined) {
      d.grip.focus();
      return;
    }
    const to = targetIndex(rowRects(), d.y);
    if (to === d.from) {
      d.grip.focus();
    } else {
      void moveRow(entry, to);
    }
  };

  /** Follows the pointer while the drag runs: scrolls the list when the pointer is near its edge, and re-finds the row under the pointer, so scrolling by wheel counts too */
  const followDrag = () => {
    const d = drag.current;
    if (d === null) return;
    const scroller = list.current?.parentElement;
    if (scroller) {
      const box = scroller.getBoundingClientRect();
      const up = box.top + SCROLL_EDGE - d.y;
      const down = d.y - (box.bottom - SCROLL_EDGE);
      if (up > 0) scroller.scrollTop -= Math.ceil(up / 4);
      else if (down > 0) scroller.scrollTop += Math.ceil(down / 4);
    }
    const to = targetIndex(rowRects(), d.y);
    setTarget((prev) => (prev !== null && prev.id === d.id && prev.to === to ? prev : { id: d.id, from: d.from, to }));
    d.frame = requestAnimationFrame(followDrag);
  };

  const grab = (entry: Entry, index: number, e: ReactPointerEvent<HTMLButtonElement>) => {
    if (e.button !== 0 || locked || busy.current || drag.current !== null) return;
    const grip = e.currentTarget;
    grip.setPointerCapture(e.pointerId);
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key !== 'Escape') return;
      ev.preventDefault();
      finish(false);
    };
    window.addEventListener('keydown', onKey, true);
    drag.current = { id: entry.id, from: index, grip, pointer: e.pointerId, y: e.clientY, frame: 0, onKey };
    setTarget({ id: entry.id, from: index, to: index });
    drag.current.frame = requestAnimationFrame(followDrag);
  };

  const moveDrag = (e: ReactPointerEvent<HTMLButtonElement>) => {
    const d = drag.current;
    if (d !== null) d.y = e.clientY;
  };

  /** Releasing inside the list drops the row; releasing outside it cancels the drag */
  const release = (e: ReactPointerEvent<HTMLButtonElement>) => {
    const d = drag.current;
    if (d === null) return;
    d.y = e.clientY;
    const box = list.current?.parentElement?.getBoundingClientRect();
    finish(box !== undefined && insideBox(box, e.clientX, e.clientY));
  };

  const gripKey = (entry: Entry, index: number, e: ReactKeyboardEvent<HTMLButtonElement>) => {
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
      locked={locked || writing !== null || sharedWriting}
      error={addError}
      onCommit={commitDraft}
      onPaste={(text) => void addLines(splitPaste(text), false)}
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
                  busy={writing !== null || sharedWriting}
                  saving={writing === entry.id}
                  dropEdge={target !== null ? dropEdge(target.from, target.to, index) : null}
                  onSetURL={(url) => setURL(entry, url)}
                  onRemove={() => removeRow(entry)}
                  onGripDown={(e) => grab(entry, index, e)}
                  onGripMove={moveDrag}
                  onGripUp={release}
                  onGripCancel={() => finish(false)}
                  onGripLost={() => finish(false)}
                  onGripKey={(e) => gripKey(entry, index, e)}
                  open={open.includes(entry.id)}
                  onToggle={() => onToggle(entry.id)}
                  row={rows.get(entry.id) ?? null}
                  onRetry={() => onRetry([entry.id])}
                  retryWhy={retryWhy}
                  options={
                    open.includes(entry.id) && isEditable(entry) ? (
                      <EntryOptions
                        library={library}
                        entry={entry}
                        keys={keys}
                        updating={running}
                        writing={writing !== null || sharedWriting}
                        writes={writes}
                        files={files}
                        onError={onError}
                      />
                    ) : null
                  }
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
