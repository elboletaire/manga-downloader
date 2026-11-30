// The mock's library update, as the backend runs it: the series in file order, each
// checked, downloaded and ended before the next starts. A tick is one step of that,
// so the window sees the rows and summary the backend sends; mock.ts drives the ticks.

import { createT, type Vars } from './i18n';
import { Refusal } from './mock-library';
import type { LibraryEntry, LibraryRow, LibraryRowState, LibraryRun, LibrarySummary, LogLine, Message } from './types';

/** One tick of the simulated run, in ms */
export const RUN_TICK_MS = 200;
// a series is checked for CHECK_TICKS, then each of its new chapters takes CHAPTER_TICKS
const CHECK_TICKS = 2;
const CHAPTER_TICKS = 4;

/** How a mock series' update comes out: its new chapters, how it ends, and the warning its download logs */
export interface RunScript {
  chapters: number;
  outcome: 'saved' | 'uptodate' | 'failed';
  warning?: string;
}

/** The outcomes of the mock's series by title; a series the table doesn't name saves one chapter */
const SCRIPTS: Record<string, RunScript> = {
  'One Piece': { chapters: 1, outcome: 'saved' },
  Berserk: { chapters: 0, outcome: 'uptodate' },
  'Omniscient Reader': { chapters: 0, outcome: 'failed' },
  'Black Clover': { chapters: 2, outcome: 'saved', warning: 'skipping 2 locked chapters: 380-381' },
  'Nano Machine': { chapters: 3, outcome: 'saved' },
  "Frieren: Beyond Journey's End": { chapters: 0, outcome: 'uptodate' },
};

// how far each series of the library-updating scene has got: One Piece is done, Berserk and
// Omniscient Reader are ended, and Black Clover has saved its first of two chapters
const MID_TICKS: Record<string, number> = {
  'One Piece': CHECK_TICKS + CHAPTER_TICKS,
  Berserk: CHECK_TICKS,
  'Omniscient Reader': CHECK_TICKS,
  'Black Clover': CHECK_TICKS + CHAPTER_TICKS,
};

const en = createT('en');
// the reason an unattended update gives for a series that wants a person (the mock's failure)
const NEEDS_PERSON: Message = { key: 'library.reason.needsPerson', text: en('library.reason.needsPerson') };

/** One series of a run: the script it follows, and how far it has got */
export interface MockRow {
  id: number;
  title: string;
  url: string;
  /** The series' chapter count, the newest one is the chapter that fails */
  chapters: number;
  script: RunScript;
  /** Ticks since the series started */
  ticks: number;
  started: boolean;
  /** Not started when the run was cancelled */
  cancelled: boolean;
  /** Set by a cancel: the tick at which the series in progress stops, after its chapter in flight */
  cutAt?: number;
}

/** A run as the mock keeps it: its rows in order, and its summary once it has ended */
export interface MockRun {
  running: boolean;
  cancelling: boolean;
  attended: boolean;
  rows: MockRow[];
  dir: string;
  leftOut: number;
  summary: LibrarySummary | null;
}

function scriptOf(title: string, retry: boolean): RunScript {
  const script = SCRIPTS[title] ?? { chapters: 1, outcome: 'saved' };
  // a retry is attended, so the person passes the check that failed the series unattended
  return retry && script.outcome === 'failed' ? { chapters: 1, outcome: 'saved' } : script;
}

/**
 * Plans a run over the entries whose id is in ids (all when empty), as the backend does: invalid entries are
 * left out and counted, and a series with no folder of its own refuses the run when the defaults name none.
 */
export function planRun(entries: LibraryEntry[], ids: number[], attended: boolean, defaultDir: string): MockRun | null {
  const rows: MockRow[] = [];
  let leftOut = 0;
  let dir = defaultDir;
  // a retry names the series it retries, so only then can it be attended
  const retry = attended && ids.length > 0;
  for (const entry of entries) {
    if (ids.length > 0 && !ids.includes(entry.id)) continue;
    if (entry.invalid !== null) {
      leftOut++;
      continue;
    }
    if (defaultDir === '' && !entry.own.includes('outputDir')) throw new Refusal('errors.libraryNoFolder');
    if (rows.length === 0) dir = entry.values.outputDir || defaultDir;
    rows.push({
      id: entry.id,
      title: entry.title,
      url: entry.url,
      chapters: entry.chapters,
      script: scriptOf(entry.title, retry),
      ticks: 0,
      started: false,
      cancelled: false,
    });
  }
  if (rows.length === 0) return null;

  return { running: true, cancelling: false, attended, rows, dir, leftOut, summary: null };
}

/** The run the library-updating scene opens on: a run part-way, with the rest waiting */
export function midRun(entries: LibraryEntry[], defaultDir: string): MockRun | null {
  const run = planRun(entries, [], true, defaultDir);
  if (run === null) return null;
  for (const row of run.rows) {
    if (row.title in MID_TICKS) {
      row.started = true;
      row.ticks = MID_TICKS[row.title];
    }
  }

  return run;
}

/** Whether a series ended cancelled: the backend leaves the cache as it was for it */
export function isCancelled(row: MockRow): boolean {
  return stateOf(row) === 'cancelled';
}

function isEnded(row: MockRow): boolean {
  const state = stateOf(row);

  return state === 'done' || state === 'uptodate' || state === 'failed' || state === 'cancelled';
}

function stateOf(row: MockRow): LibraryRowState {
  if (row.cancelled) return 'cancelled';
  if (!row.started) return 'queued';
  const { chapters, outcome } = row.script;
  if (row.cutAt !== undefined && row.ticks >= row.cutAt) return 'cancelled';
  if (row.ticks < CHECK_TICKS) return 'checking';
  if (outcome === 'uptodate') return 'uptodate';
  if (outcome === 'failed') return 'failed';

  return row.ticks < CHECK_TICKS + chapters * CHAPTER_TICKS ? 'downloading' : 'done';
}

/** The files a series has saved: the backend counts them only once the series ends */
function savedOf(row: MockRow): number {
  const state = stateOf(row);
  if (row.script.outcome !== 'saved' || (state !== 'done' && state !== 'cancelled')) return 0;
  const ticks = Math.min(row.ticks, row.cutAt ?? row.ticks);

  return Math.max(0, Math.min(row.script.chapters, Math.floor((ticks - CHECK_TICKS) / CHAPTER_TICKS)));
}

function fractionOf(row: MockRow): number {
  const state = stateOf(row);
  if (state === 'queued' || state === 'checking') return 0;
  if (state === 'downloading') {
    return Math.min(1, (row.ticks - CHECK_TICKS) / (row.script.chapters * CHAPTER_TICKS));
  }

  return 1;
}

/** The chapters a series has ended and has left to download, as the backend counts them from its first fetch on */
function chaptersOf(row: MockRow): { done: number; total: number } {
  if (!row.started || row.ticks < CHECK_TICKS) return { done: 0, total: 0 };
  const ticks = Math.min(row.ticks, row.cutAt ?? row.ticks);
  const done = Math.max(0, Math.min(row.script.chapters, Math.floor((ticks - CHECK_TICKS) / CHAPTER_TICKS)));

  return { done, total: row.script.chapters };
}

/** A row as the window reads it: the backend's LibraryRowDTO */
function rowOf(row: MockRow): LibraryRow {
  const state = stateOf(row);
  const failed = state === 'failed';
  const { done, total } = chaptersOf(row);

  return {
    id: row.id,
    title: row.title,
    state,
    saved: savedOf(row),
    failed: 0,
    existing: 0,
    locked: 0,
    fraction: fractionOf(row),
    done,
    total,
    reason: failed ? NEEDS_PERSON.text : '',
    ...(failed && { reasonMsg: NEEDS_PERSON }),
    needsPerson: failed,
  };
}

/** A log line the window translates: its message, and the English text it shows where there's no translation */
function lineOf(level: LogLine['level'], key: string, args: Vars): LogLine {
  const text = en(key, args);

  return { level, text, msg: { key, args, text } };
}

/**
 * The update's log as the backend writes it: each series' line as it starts, its warning and its chapter
 * error, then the totals once the run has ended. Derived from the rows, so a tick or a rebuilt mid-run agrees.
 */
export function logOf(run: MockRun): LogLine[] {
  const lines: LogLine[] = [];
  run.rows.forEach((row, i) => {
    if (!row.started) return;
    lines.push(lineOf('info', 'log.librarySeries', { index: i + 1, count: run.rows.length, url: row.url }));
    if (row.script.outcome === 'saved' && row.ticks >= CHECK_TICKS) {
      if (row.script.warning !== undefined) lines.push({ level: 'warn', text: row.script.warning });
      lines.push(lineOf('info', 'log.downloading', { count: row.script.chapters, title: row.title }));
    }
    if (stateOf(row) === 'failed') {
      lines.push(lineOf('error', 'log.errorFetching', { label: `Chapter ${row.chapters}`, reason: NEEDS_PERSON.text }));
    }
  });
  if (run.summary !== null) {
    const s = run.summary;
    lines.push(
      lineOf('info', 'log.libraryDone', { updated: s.updated, upToDate: s.upToDate, failed: s.failed, saved: s.saved, leftOut: s.leftOut }),
    );
  }

  return lines;
}

/** The run as the window reads it: the backend's LibraryRunDTO */
export function runDTO(run: MockRun): LibraryRun {
  const rows = run.rows.map(rowOf);
  const total = rows.length;
  const fraction = total === 0 ? 0 : rows.reduce((sum, row) => sum + row.fraction, 0) / total;

  return {
    running: run.running,
    cancelling: run.running && run.cancelling,
    attended: run.attended,
    done: rows.filter((row) => row.state !== 'queued' && row.state !== 'checking' && row.state !== 'downloading').length,
    total,
    fraction,
    rows,
    summary: run.summary,
  };
}

function summaryOf(run: MockRun): LibrarySummary {
  const summary: LibrarySummary = {
    cancelled: run.cancelling,
    updated: 0,
    upToDate: 0,
    failed: 0,
    saved: 0,
    leftOut: run.leftOut,
    dir: run.dir,
    failures: [],
    failedIDs: [],
  };
  for (const row of run.rows.map(rowOf)) {
    summary.saved += row.saved;
    switch (row.state) {
      case 'done':
        summary.updated++;
        break;
      case 'uptodate':
        summary.upToDate++;
        break;
      case 'failed':
        summary.failed++;
        summary.failedIDs.push(row.id);
        summary.failures.push({ label: row.title, reason: row.reason, reasonMsg: row.reasonMsg });
        break;
    }
  }

  return summary;
}

/**
 * A cancel: the series in progress stops after the chapter it has in flight, as the
 * backend's does, and no series after it starts. A series that has no chapter left
 * to save ends as it would have.
 */
export function cancelRun(run: MockRun): void {
  run.cancelling = true;
  const active = run.rows.find((row) => row.started && !isEnded(row));
  if (active === undefined || active.script.outcome !== 'saved') return;
  const end = CHECK_TICKS + active.script.chapters * CHAPTER_TICKS;
  const next =
    active.ticks < CHECK_TICKS
      ? CHECK_TICKS
      : CHECK_TICKS + (Math.floor((active.ticks - CHECK_TICKS) / CHAPTER_TICKS) + 1) * CHAPTER_TICKS;
  active.cutAt = Math.min(next, end);
}

/**
 * One tick: the series in progress moves on, or the next one starts. onEnd is
 * called with each series as it ends. A cancel lets the series in progress end,
 * then ends the run, its series not yet started cancelled, as the backend does.
 */
export function tickRun(run: MockRun, onEnd: (row: MockRow) => void): void {
  if (!run.running) return;
  const active = run.rows.find((row) => row.started && !isEnded(row));
  if (active !== undefined) {
    active.ticks++;
    if (isEnded(active)) onEnd(active);
    return;
  }
  const next = run.rows.find((row) => !row.started && !row.cancelled);
  if (next !== undefined && !run.cancelling) {
    next.started = true;
    return;
  }
  for (const row of run.rows) {
    if (!row.started) row.cancelled = true;
  }
  run.running = false;
  run.summary = summaryOf(run);
}

/** What the cache records of a series that has ended: its result, counts and error, as the backend writes them */
export function endedResult(row: MockRow): { result: 'ok' | 'failed'; saved: number; failed: number; error: string } {
  const r = rowOf(row);
  const failed = r.state === 'failed';

  return { result: failed ? 'failed' : 'ok', saved: r.saved, failed: failed ? 1 : 0, error: r.reason };
}
