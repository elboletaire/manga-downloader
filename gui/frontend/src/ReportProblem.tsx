// The bug report's button: it copies the log to the clipboard, then opens the bug form prefilled with the
// link and the log's end. Nothing is posted until the person submits the form.

import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { useI18n } from './i18n/react';
import { CheckIcon, ReportIcon } from './icons';
import { logText } from './LogPanel';
import { useBackClosesSheet } from './sheetHistory';
import { UpdateDialog } from './UpdateDialog';
import { useCopy } from './useCopy';
import type { LogLine, Update } from './types';

/** A newer release is known: a report press opens the update prompt first, with the way past it to the form */
export interface UpdateOffer {
  update: Update;
  /** The running version */
  current: string;
  /** Installs the update on this copy (one-click) */
  onUpdate: () => Promise<void>;
  onOpenURL: (url: string) => void;
}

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
  /** Set when a newer release is known: the press opens the update prompt instead */
  offer?: UpdateOffer;
  /** The form is the site request for a site no grabber recognises: no log goes in it, so nothing is copied */
  site?: boolean;
}

export function ReportProblem({
  log,
  url,
  library = false,
  onReport,
  small = false,
  about = false,
  offer,
  site = false,
}: Props) {
  const { t } = useI18n();
  const { copy } = useCopy();
  const [notice, setNotice] = useState<ReportNotice>('');
  // the element the update prompt is rendered into, so it stays inside Settings' top layer; null when closed
  const [offering, setOffering] = useState<Element | null>(null);
  const button = useRef<HTMLButtonElement>(null);
  const noteId = useId();
  const statusRef = useRef<HTMLParagraphElement>(null);
  const press = () => {
    reportPress(site ? [] : log, url, library, copy, onReport).then(setNotice);
  };
  const open = () => {
    const el = button.current;
    setOffering(el?.closest('dialog') ?? el?.closest('.app') ?? document.body);
  };
  const close = () => {
    setOffering(null);
    button.current?.focus();
  };
  useBackClosesSheet(offering !== null && !!offer && offer.update.install !== '', close);
  // the notice can land below the fold: bring it into view, without a smooth scroll
  useEffect(() => {
    if (notice !== '') {
      statusRef.current?.scrollIntoView?.({ block: 'nearest', behavior: 'auto' });
    }
  }, [notice]);
  const done = notice !== '';
  // the status is mounted before the press, so a screen reader announces its text when it changes
  // a site request copies nothing, so its note doesn't promise a log either
  const status = (
    <p ref={statusRef} id={noteId} className={done ? 'report-note done' : 'report-note'} role="status">
      {notice === 'copied' && <CheckIcon size={14} />}
      {notice === 'copied' ? t('common.report.copied') : notice === 'failed' ? t('common.report.copyFailed') : about || site ? '' : t('common.report.note')}
    </p>
  );
  const onClick = () => (offer ? open() : press());

  const prompt =
    offering !== null && offer
      ? createPortal(<UpdateDialogFor offer={offer} reportAnyway={() => { press(); close(); }} close={close} />, offering)
      : null;

  if (about) {
    return (
      <>
        <button ref={button} type="button" className="report-link" aria-describedby={noteId} onClick={onClick}>
          {t('settings.about.issues')}
        </button>
        {status}
        {prompt}
      </>
    );
  }

  return (
    <>
      <button
        ref={button}
        type="button"
        className={small ? 'btn ghost small report-btn' : 'btn ghost report-btn'}
        aria-describedby={noteId}
        onClick={onClick}
      >
        <ReportIcon size={small ? 14 : 16} /> {t('common.report.button')}
      </button>
      {status}
      {prompt}
    </>
  );
}

/** The update prompt for an offer, in the form its install needs (see UpdateDialog) */
function UpdateDialogFor({
  offer,
  close,
  reportAnyway,
}: {
  offer: UpdateOffer;
  close: () => void;
  reportAnyway: () => void;
}) {
  const { update } = offer;
  const common = {
    latest: update.latest,
    current: offer.current,
    onReleaseNotes: () => offer.onOpenURL(update.url),
    onClose: close,
    onReportAnyway: reportAnyway,
  };
  if (update.oneClick) {
    return <UpdateDialog {...common} onUpdate={offer.onUpdate} />;
  }
  if (update.install === '') {
    return (
      <UpdateDialog
        {...common}
        install=""
        onOpenRelease={() => {
          offer.onOpenURL(update.url);
          close();
        }}
      />
    );
  }

  return (
    <UpdateDialog
      {...common}
      install={update.install}
      download={update.download}
      onDownload={() => {
        offer.onOpenURL(update.download);
        close();
      }}
    />
  );
}
