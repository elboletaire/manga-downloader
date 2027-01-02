// The bug report's button: it copies the log to the clipboard, then opens the bug form prefilled with the
// link and the log's end. Nothing is posted until the person submits the form.

import { useEffect, useId, useRef, useState } from 'react';
import { useI18n } from './i18n/react';
import { CheckIcon, ReportIcon } from './icons';
import { logText } from './LogPanel';
import { UpdateDialog } from './UpdateDialog';
import { useCopy } from './useCopy';
import type { LogLine, Update } from './types';

/** What the note says after a press: the log landed, or the copy was refused; '' before one, or with no log to copy */
export type ReportNotice = 'copied' | 'failed' | '';

/** Where a press goes: the site form, the update prompt, or the bug form as today */
export type ReportChoice = 'site' | 'update' | 'form';

/**
 * An unrecognised site is a site request even when a newer release is known. Otherwise a known release
 * offers the update first. No release (up to date, the check off, or the check failed) opens the form.
 */
export function reportChoice(siteUnknown: boolean, updateKnown: boolean): ReportChoice {
  if (siteUnknown) return 'site';
  if (updateKnown) return 'update';

  return 'form';
}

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
  /**
   * A newer release the app already knows about. The button opens the update prompt first, since the
   * problem may already be fixed there; "Report it anyway" still opens the form. Unset, or a check that
   * failed or is off, goes straight to the form.
   */
  update?: Update | null;
  /** This build's version, named in the prompt */
  version?: string;
  /** Installs a one-click update; the prompt only offers it when update.oneClick */
  onUpdate?: () => Promise<void>;
  /** Opens the release, or an Android phone's APK */
  onOpenURL?: (url: string) => void;
  /** The load failed because the site isn't recognised: the button opens the New site request form */
  siteUnknown?: boolean;
  onReportSite?: (url: string) => void;
}

export function ReportProblem({
  log,
  url,
  library = false,
  onReport,
  small = false,
  about = false,
  update = null,
  version = '',
  onUpdate,
  onOpenURL,
  siteUnknown = false,
  onReportSite,
}: Props) {
  const { t } = useI18n();
  const { copy } = useCopy();
  const [notice, setNotice] = useState<ReportNotice>('');
  const [prompt, setPrompt] = useState(false);
  const noteId = useId();
  const statusRef = useRef<HTMLParagraphElement>(null);
  const openForm = () => {
    reportPress(log, url, library, copy, onReport).then(setNotice);
  };
  // an unrecognised site is a site request, not a bug, whatever the version
  const press = () => {
    const next = reportChoice(siteUnknown && !!onReportSite, update != null);
    if (next === 'site' && onReportSite) {
      onReportSite(url);
      return;
    }
    if (next === 'update') {
      setPrompt(true);
      return;
    }
    openForm();
  };
  // the notice can land below the fold: bring it into view, without a smooth scroll
  useEffect(() => {
    if (notice !== '') {
      statusRef.current?.scrollIntoView?.({ block: 'nearest', behavior: 'auto' });
    }
  }, [notice]);
  const done = notice !== '';
  const dialog = prompt && update && onUpdate && onOpenURL && (
    <UpdateDialog
      latest={update.latest}
      current={version}
      fromReport
      onReportAnyway={() => {
        setPrompt(false);
        openForm();
      }}
      onReleaseNotes={() => onOpenURL(update.url)}
      onClose={() => setPrompt(false)}
      {...(update.install !== ''
        ? {
            install: update.install,
            download: update.download,
            onDownload: () => {
              onOpenURL(update.download);
              setPrompt(false);
            },
          }
        : update.oneClick
          ? { onUpdate }
          : { install: 'link' as const })}
    />
  );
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
        {dialog}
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
        <ReportIcon size={small ? 14 : 16} /> {siteUnknown ? t('common.report.site') : t('common.report.button')}
      </button>
      {status}
      {dialog}
    </>
  );
}
