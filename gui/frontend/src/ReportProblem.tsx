// The bug report's button: it copies the log to the clipboard, then opens the bug form prefilled with the
// link and the log's end. Nothing is posted until the person submits the form.

import { useEffect, useId, useRef, useState } from 'react';
import { useI18n } from './i18n/react';
import { CheckIcon, ReportIcon } from './icons';
import { logText } from './LogPanel';
import { useCopy } from './useCopy';
import type { LogLine } from './types';

/** What the note says after a press: the log landed, or the copy was refused; '' before one, or with no log to copy */
export type ReportNotice = 'copied' | 'failed' | '';

/**
 * The press, in order: the log goes to the clipboard before the form opens, so the copy stays inside the click.
 * Resolves what to say about the copy; an empty log is never claimed as copied.
 */
export async function reportPress(
  log: LogLine[],
  url: string,
  library: boolean,
  copy: (text: string) => Promise<boolean>,
  onReport: (url: string, library: boolean) => void,
): Promise<ReportNotice> {
  const landed = log.length > 0 ? copy(logText(log)) : undefined;
  onReport(url, library);
  if (landed === undefined) {
    return '';
  }

  return (await landed) ? 'copied' : 'failed';
}

interface Props {
  log: LogLine[];
  /** The link the form is prefilled with; "" in the Library view */
  url: string;
  /** The library update's log, rather than the Series' */
  library?: boolean;
  onReport: (url: string, library: boolean) => void;
  /** The summary's size */
  small?: boolean;
  /** Settings' About: a text button in the footer's links, with no note until it's pressed */
  about?: boolean;
}

export function ReportProblem({ log, url, library = false, onReport, small = false, about = false }: Props) {
  const { t } = useI18n();
  const { copy } = useCopy();
  const [notice, setNotice] = useState<ReportNotice>('');
  const noteId = useId();
  const statusRef = useRef<HTMLParagraphElement>(null);
  const press = () => {
    reportPress(log, url, library, copy, onReport).then(setNotice);
  };
  // the notice can land below the fold: bring it into view, without a smooth scroll
  useEffect(() => {
    if (notice !== '') {
      statusRef.current?.scrollIntoView?.({ block: 'nearest', behavior: 'auto' });
    }
  }, [notice]);
  const done = notice !== '';
  // the status is mounted before the press, so a screen reader announces its text when it changes
  const status = (
    <p ref={statusRef} id={noteId} className={done ? 'report-note done' : 'report-note'} role="status">
      {notice === 'copied' && <CheckIcon size={14} />}
      {notice === 'copied' ? t('common.report.copied') : notice === 'failed' ? t('common.report.copyFailed') : about ? '' : t('common.report.note')}
    </p>
  );

  if (about) {
    return (
      <>
        <button type="button" className="report-link" aria-describedby={noteId} onClick={press}>
          {t('settings.about.issues')}
        </button>
        {status}
      </>
    );
  }

  return (
    <>
      <button
        type="button"
        className={small ? 'btn ghost small report-btn' : 'btn ghost report-btn'}
        aria-describedby={noteId}
        onClick={press}
      >
        <ReportIcon size={small ? 14 : 16} /> {t('common.report.button')}
      </button>
      {status}
    </>
  );
}
