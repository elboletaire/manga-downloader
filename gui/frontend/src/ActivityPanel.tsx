// What the run is doing and how the last one ended: the summary on top, then
// one row per chapter (or the single bundle job). Rows are windowed like the
// chapter list, since "select all" on a long series makes thousands of them.

import type { ReactNode } from 'react';
import { say } from './i18n';
import { useI18n } from './i18n/react';
import { jobFraction, jobShortStatus, jobStatus, summaryHeadline, summarySentence } from './format';
import { AlertIcon, BookIcon, CheckIcon, ErrorIcon, FolderIcon, PackageIcon, SkipIcon, Spinner, XIcon } from './icons';
import { isMobile } from './platform';
import { savePlace } from './savePlace';
import { canAddRowToBooks, canOpenFiles, canShare, type BooksControl, type ShareControl } from './share';
import { FilesButton } from './FilesButton';
import { ReportProblem } from './ReportProblem';
import { ShareButton } from './ShareButton';
import { overallProgress, summaryTone } from './run';
import type { Job, LogLine, State, Summary, Update } from './types';
import { useVirtualList } from './virtual';

const JOB_HEIGHT = 50;

interface Props {
  state: State;
  onOpenFolder: () => void;
  /** Open in Files on a phone or tablet, shown in Open folder's place after a run */
  files?: ShareControl;
  /** Share, beside it, once the last run saved files */
  share?: ShareControl;
  /** Add to Books on a row of an iPhone or iPad's list */
  books?: BooksControl;
  /** The Series' log, copied and filed with the bug report a failed run offers */
  log: LogLine[];
  onReport: (url: string, library: boolean) => void;
  /** A newer release, so a report offers the update first */
  update?: Update | null;
  version?: string;
  onUpdate?: () => Promise<void>;
  onOpenURL?: (url: string) => void;
}

export function ActivityPanel({
  state,
  onOpenFolder,
  files,
  share,
  books,
  log,
  onReport,
  update = null,
  version = '',
  onUpdate,
  onOpenURL,
}: Props) {
  const { t } = useI18n();
  const summary = state.running ? null : state.summary;
  const place = isMobile(state)
    ? (dir: string) => savePlace(state.platform, state.options.outputDir, dir, t) ?? dir
    : undefined;
  // a cancelled run without failures has nothing to report, and a failed load since then would send its own link with this run's log
  const failed = summary !== null && (summary.failures.length > 0 || summary.error !== '') && !state.loadError;
  const report = failed ? (
    <ReportProblem
      log={log}
      url={state.url}
      onReport={onReport}
      small
      update={update}
      version={version}
      onUpdate={onUpdate}
      onOpenURL={onOpenURL}
    />
  ) : undefined;

  if (state.jobs.length === 0 && summary === null) {
    return (
      <div className="activity empty-activity">
        <p className="muted">{t('activity.emptyTitle')}</p>
        <p className="muted small">{t('activity.emptyHint')}</p>
      </div>
    );
  }

  return (
    <div className="activity">
      {summary && (
        <SummaryCard
          summary={summary}
          onOpenFolder={isMobile(state) ? undefined : onOpenFolder}
          files={canOpenFiles(state) ? files : undefined}
          share={canShare(state) ? share : undefined}
          report={report}
          place={place}
        />
      )}
      {state.jobs.length > 0 &&
        (state.run.bundle ? (
          <BundleCard job={state.jobs[0]} chapters={state.run.chapters} />
        ) : (
          <JobList state={state} books={books} />
        ))}
    </div>
  );
}

/**
 * onOpenFolder is left out on a phone, which has no folder window to open: Open in Files and Share take
 * its place.
 */
function SummaryCard({
  summary,
  onOpenFolder,
  files,
  share,
  report,
  place,
}: {
  summary: Summary;
  onOpenFolder?: () => void;
  files?: ShareControl;
  share?: ShareControl;
  report?: ReactNode;
  place?: (dir: string) => string;
}) {
  const { t } = useI18n();
  const tone = summaryTone(summary);
  const ToneIcon =
    tone === 'success' ? CheckIcon : tone === 'neutral' ? XIcon : tone === 'warning' ? AlertIcon : ErrorIcon;

  return (
    <section className={`summary tone-${tone}`} aria-label={t('activity.lastDownload')}>
      <div className="summary-head">
        <span className="summary-icon">
          <ToneIcon size={16} />
        </span>
        <h3>{summaryHeadline(summary, t)}</h3>
      </div>
      <p className="summary-text">{summarySentence(summary, t, place)}</p>
      {summary.error !== '' && <p className="error-text small">{say(t, summary.errorMsg, summary.error)}</p>}
      {summary.skipped > 0 && (
        <p className="muted small">
          {t('activity.skippedNote', { count: summary.skipped })}
        </p>
      )}
      {summary.existing > 0 && (
        <p className="muted small">
          {t('activity.existingNote', { count: summary.existing })}
        </p>
      )}
      {summary.failures.length > 0 && (
        <ul className="failures" aria-label={t('activity.failedChapters')}>
          {summary.failures.map((f, i) => (
            <li key={i}>
              {f.label !== '' && <strong>{f.label}</strong>}
              <span>{say(t, f.reasonMsg, f.reason)}</span>
            </li>
          ))}
        </ul>
      )}
      {(onOpenFolder || files || share || report) && (
        <div className="summary-actions">
          {onOpenFolder && (
            <button type="button" className="btn small" onClick={onOpenFolder}>
              <FolderIcon size={14} /> {t('activity.openFolder')}
            </button>
          )}
          {files && <FilesButton files={files} />}
          {share && <ShareButton share={share} />}
          {report}
        </div>
      )}
      {[files, share].map(
        (c, i) =>
          c &&
          c.error !== '' && (
            <p key={i} className="error-text small" role="alert">
              {c.error}
            </p>
          ),
      )}
    </section>
  );
}

/** A bundle is one job; its phase text is the story, so it gets room to show it */
function BundleCard({ job, chapters }: { job: Job; chapters: number }) {
  const { t, lang } = useI18n();
  const fraction = jobFraction(job);
  const moving = job.state === 'downloading' || job.state === 'archiving';
  return (
    <section className={`bundle-card job-${job.state}`} aria-label={t('activity.bundle')}>
      <div className="job-line">
        <span className="job-title">{say(t, job.titleMsg, job.title)}</span>
        <span className="job-status">{t('count.chapter', { count: chapters })}</span>
      </div>
      <p className="bundle-phase">
        <JobIcon state={job.state} />
        <span>{moving ? jobShortStatus(job, t, lang) : jobStatus(job, t)}</span>
      </p>
      {moving && (
        <div
          className="bar"
          role="progressbar"
          aria-label={t('activity.progressBundle')}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.round(fraction * 100)}
        >
          <span style={{ transform: `scaleX(${fraction})` }} />
        </div>
      )}
    </section>
  );
}

function JobList({ state, books }: { state: State; books?: BooksControl }) {
  const { t } = useI18n();
  const overall = overallProgress(state);
  const queued = state.running ? overall.queued : 0;
  const rows = state.jobs.length + (queued > 0 ? 1 : 0);
  const list = useVirtualList(rows, JOB_HEIGHT, 4);
  const { first, last } = list.span;
  const withBooks = state.platform === 'ios' && state.jobs.some((j) => j.books);

  return (
    <section className="jobs-section" aria-label={t('activity.chaptersInRun')}>
      <h3 className="jobs-title">
        {state.running ? t('activity.thisRun') : t('activity.lastRun')}
        <span className="muted">
          {' '}
          {t('activity.progress', { finished: overall.finished, total: overall.total })}
        </span>
      </h3>
      <div className={withBooks ? 'jobs with-books' : 'jobs'} ref={list.ref} onScroll={list.onScroll} role="list">
        <div className="list-inner" style={{ height: rows * JOB_HEIGHT }}>
          {Array.from({ length: last - first }, (_, i) => {
            const pos = first + i;
            const style = { transform: `translateY(${pos * JOB_HEIGHT}px)`, height: JOB_HEIGHT };
            const job = state.jobs[pos];
            if (job === undefined) {
              return (
                <div key="queued" role="listitem" className="job job-queued" style={style}>
                  <span className="job-icon" aria-hidden="true" />
                  <span className="job-title muted">{t('activity.queued', { count: queued })}</span>
                  {withBooks && <span aria-hidden="true" />}
                </div>
              );
            }
            return <JobRow key={pos} job={job} style={style} state={state} books={withBooks ? (books ?? null) : undefined} />;
          })}
        </div>
      </div>
    </section>
  );
}

function JobRow({
  job,
  style,
  state,
  books,
}: {
  job: Job;
  style: React.CSSProperties;
  state: State;
  books?: BooksControl | null;
}) {
  const { t, lang } = useI18n();
  const fraction = jobFraction(job);
  const status = jobStatus(job, t);
  const title = say(t, job.titleMsg, job.title);

  return (
    <div role="listitem" className={`job job-${job.state}`} style={style} title={status}>
      <span className="job-icon" aria-hidden="true">
        <JobIcon state={job.state} />
      </span>
      <div className="job-body">
        <div className="job-line">
          <span className="job-title">{title}</span>
          {job.tags && <span className="job-tags">{job.tags}</span>}
          <span className="job-status">{jobShortStatus(job, t, lang)}</span>
        </div>
        {books?.error && job.file && books.file === job.file ? (
          <span className="job-reason error-text" role="alert">
            {books.error}
          </span>
        ) : job.state === 'failed' || job.state === 'skipped' ? (
          <span className="job-reason">{say(t, job.reasonMsg, job.reason)}</span>
        ) : (
          <div
            className="bar"
            role="progressbar"
            aria-label={t('activity.progressOf', { title, tags: job.tags })}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(fraction * 100)}
          >
            <span style={{ transform: `scaleX(${fraction})` }} />
          </div>
        )}
      </div>
      {books !== undefined && <BooksCell job={job} state={state} books={books} title={title} />}
    </div>
  );
}

/** Present on every row of a list that has one, so the bars line up. */
function BooksCell({ job, state, books, title }: { job: Job; state: State; books: BooksControl | null; title: string }) {
  const { t } = useI18n();
  if (books && canAddRowToBooks(state, job)) {
    const file = job.file ?? '';
    const mine = books.busy && books.file === file;
    return (
      <button
        type="button"
        className="job-books"
        aria-label={t('activity.addRowToBooks', { name: title })}
        aria-disabled={books.busy && !mine ? true : undefined}
        aria-busy={mine ? true : undefined}
        onClick={() => {
          if (!books.busy) books.run(file);
        }}
      >
        {mine ? <Spinner size={16} /> : <BookIcon size={18} />}
      </button>
    );
  }
  return <span aria-hidden="true" />;
}

function JobIcon({ state }: { state: Job['state'] }) {
  switch (state) {
    case 'fetching':
    case 'downloading':
      return <Spinner size={14} />;
    case 'archiving':
      return <PackageIcon size={15} />;
    case 'done':
      return <CheckIcon size={15} />;
    case 'failed':
      return <ErrorIcon size={15} />;
    case 'skipped':
      return <SkipIcon size={15} />;
  }
}
