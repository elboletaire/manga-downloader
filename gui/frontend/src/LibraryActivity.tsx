// The Library's Activity tab: during an update, one line per series it has started;
// after it, the summary above the same lines, with Open folder and Retry for the failed.
// Nothing shows before the first update, since the summary isn't kept across a restart.

import type { CSSProperties } from 'react';
import { say } from './i18n';
import { useI18n } from './i18n/react';
import { AlertIcon, CheckIcon, ErrorIcon, FolderIcon, RefreshIcon, XIcon } from './icons';
import { startLocked, type UpdateStart } from './LibraryDock';
import { RowIcon } from './LibraryEntry';
import { capitalised, headlineOf, libraryTone, lockedAttrs, rowStatus, seriesName, sentenceOf, unlessLocked } from './library';
import type { LibraryEntry as Entry, LibraryRow, LibraryRowState, LibraryRun, LibrarySummary, PackAs } from './types';

interface Props {
  /** The last update, or the one running; null or without rows before the first */
  run: LibraryRun | null;
  /** The library's entries, for each series' Pack as (what its saved count is counted in) */
  entries: Entry[];
  /** An update is being started (see UpdateStart): the Retry buttons stay locked until its run shows */
  start: UpdateStart;
  onOpenFolder: () => void;
  /** Retries the series whose ids are given, attended */
  onRetry: (ids: number[]) => void;
  /** Why a Retry can't start now (a Series load or download runs), '' when it can */
  retryWhy?: string;
}

/** A job line's height: the rows are placed at fixed offsets, as the Series' job list places them */
const JOB_HEIGHT = 50;

/** A row's job line class: the Series' job rows, by state; a state Go adds later reads as a neutral line */
const JOB_CLASS: Partial<Record<LibraryRowState, string>> = {
  queued: 'job-queued',
  checking: 'job-fetching',
  downloading: 'job-downloading',
  done: 'job-done',
  uptodate: 'job-skipped',
  failed: 'job-failed',
  cancelled: 'job-skipped',
};

export function LibraryActivity({ run, entries, start, onOpenFolder, onRetry, retryWhy = '' }: Props) {
  const { t } = useI18n();
  if (run === null || run.rows.length === 0) {
    return (
      <div className="activity empty-activity">
        <p className="muted">{t('library.activity.empty')}</p>
        <p className="muted small">{t('library.activity.emptyHint')}</p>
      </div>
    );
  }

  const byId = new Map(entries.map((e) => [e.id, e]));
  const started = run.rows.filter((row) => row.state !== 'queued');
  const waiting = run.rows.length - started.length;
  const lines = started.length + (waiting > 0 ? 1 : 0);
  const summary = run.running ? null : run.summary;
  // a Retry waits for the start in flight, as the dock's button does, and for the run it asks for
  const locked = startLocked(start, run.running);

  return (
    <div className="activity">
      {summary !== null && (
        <SummaryCard
          summary={summary}
          locked={locked}
          retryWhy={retryWhy}
          onOpenFolder={onOpenFolder}
          onRetry={onRetry}
        />
      )}
      <section className="jobs-section" aria-label={t('library.activity.label')}>
        <h3 className="jobs-title">
          {run.running ? t('library.activity.thisUpdate') : t('library.activity.lastUpdate')}
          <span className="muted"> {t('library.activity.finished', { done: run.done, total: run.total })}</span>
        </h3>
        <div className="jobs" role="list">
          <div className="list-inner" style={{ height: lines * JOB_HEIGHT }}>
            {started.map((row, i) => (
              <JobRow
                key={row.id}
                row={row}
                packAs={byId.get(row.id)?.values.packAs ?? 'chapters'}
                title={titleOf(row, byId.get(row.id))}
                style={{ transform: `translateY(${i * JOB_HEIGHT}px)`, height: JOB_HEIGHT }}
              />
            ))}
            {waiting > 0 && (
              <div
                role="listitem"
                className="job job-queued"
                style={{ transform: `translateY(${started.length * JOB_HEIGHT}px)`, height: JOB_HEIGHT }}
              >
                <span className="job-icon" aria-hidden="true" />
                <div className="job-body">
                  <span className="job-reason">{t('library.activity.waiting', { count: waiting })}</span>
                </div>
              </div>
            )}
          </div>
        </div>
      </section>
    </div>
  );
}

/** A series' name in the update: its title as the run has it, else its entry's name */
function titleOf(row: LibraryRow, entry: Entry | undefined): string {
  if (row.title !== '') return row.title;

  return entry === undefined ? '' : seriesName(entry);
}

function SummaryCard({
  summary,
  locked,
  retryWhy,
  onOpenFolder,
  onRetry,
}: {
  summary: LibrarySummary;
  locked: boolean;
  retryWhy: string;
  onOpenFolder: () => void;
  onRetry: (ids: number[]) => void;
}) {
  const { t, lang } = useI18n();
  const tone = libraryTone(summary);
  const ToneIcon = tone === 'success' ? CheckIcon : tone === 'neutral' ? XIcon : tone === 'warning' ? AlertIcon : ErrorIcon;

  return (
    <section className={`summary tone-${tone}`} aria-label={t('library.activity.lastUpdate')}>
      <div className="summary-head">
        <span className="summary-icon">
          <ToneIcon size={16} />
        </span>
        <h3>{headlineOf(summary, t, lang)}</h3>
      </div>
      <p className="summary-text">{sentenceOf(summary, t, lang)}</p>
      {summary.failures.length > 0 && (
        <ul className="failures" aria-label={t('library.summary.failuresLabel')}>
          {summary.failures.map((f, i) => (
            <li key={i}>
              {f.label !== '' && <strong>{f.label}</strong>}
              <span>{capitalised(say(t, f.reasonMsg, f.reason))}</span>
            </li>
          ))}
        </ul>
      )}
      <div className="dock-actions">
        <button type="button" className="btn small" onClick={onOpenFolder}>
          <FolderIcon size={14} /> {t('library.summary.openFolder')}
        </button>
        {summary.failedIDs.length > 0 && (
          <button
            type="button"
            className="btn small"
            {...lockedAttrs(locked || retryWhy !== '')}
            data-retry={summary.failedIDs.join(',')}
            title={retryWhy !== '' ? retryWhy : undefined}
            onClick={unlessLocked(locked || retryWhy !== '', () => onRetry(summary.failedIDs))}
          >
            <RefreshIcon size={13} /> {t('library.summary.retryFailed', { count: summary.failedIDs.length })}
          </button>
        )}
      </div>
    </section>
  );
}

function JobRow({ row, packAs, title, style }: { row: LibraryRow; packAs: PackAs; title: string; style: CSSProperties }) {
  const { t } = useI18n();
  const { head, rest } = rowStatus(row, packAs, t);

  return (
    <div role="listitem" className={`job ${JOB_CLASS[row.state] ?? 'job-skipped'}`} style={style}>
      <span className="job-icon" aria-hidden="true">
        <RowIcon state={row.state} />
      </span>
      <div className="job-body">
        <div className="job-line">
          <span className="job-title">{title}</span>
          <span className="job-status">{head}</span>
        </div>
        {rest !== '' && <span className="job-reason">{capitalised(rest)}</span>}
        {row.state === 'downloading' ? (
          <div
            className="bar"
            role="progressbar"
            aria-label={t('library.row.progress', { name: title })}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(row.fraction * 100)}
          >
            <span style={{ transform: `scaleX(${row.fraction})` }} />
          </div>
        ) : (
          // keeps the bar's room, so the line doesn't jump when a download starts or ends
          rest === '' && <div className="bar bar-idle" aria-hidden="true" />
        )}
      </div>
    </div>
  );
}
