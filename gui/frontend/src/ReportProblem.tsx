// The bug report's button. A press copies the log to the clipboard, then opens the bug form prefilled with the
// link and the log's end; a site no grabber recognises gets the site request form, with nothing copied. When a
// newer release is known, the press opens the update prompt first, and its Report it anyway does the press.
// Nothing is posted until the person submits the form.

import { useEffect, useId, useRef, useState } from 'react';
import { useI18n } from './i18n/react';
import { CheckIcon, ReportIcon } from './icons';
import { logText } from './LogPanel';
import { useBackClosesSheet } from './sheetHistory';
import { UpdateDialog } from './UpdateDialog';
import { useCopy } from './useCopy';
import type { LogLine, Update } from './types';
import type { PhoneInstall } from './UpdateDialog';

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

/** What a press does: whether it copies the log, or opens the update prompt instead of doing either */
export interface Press {
  prompt: boolean;
  copies: boolean;
}

/** A press with an update known opens the prompt, which copies and reports nothing until Report it anyway */
export function buttonPress(offered: boolean, site: boolean): Press {
  return offered ? { prompt: true, copies: false } : directPress(site);
}

/** The press itself: a site request copies nothing, as no log goes in its form */
export function directPress(site: boolean): Press {
  return { prompt: false, copies: !site };
}

/** The form the update prompt opens with for an update: one-click, the manual download, or a phone's install */
export type PromptForm = { form: 'oneClick' } | { form: 'manual' } | { form: 'phone'; install: PhoneInstall };

export function promptForm(update: Update): PromptForm {
  if (update.oneClick) return { form: 'oneClick' };
  if (update.install === '') return { form: 'manual' };

  return { form: 'phone', install: update.install };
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
  const [offering, setOffering] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const noteId = useId();
  const statusRef = useRef<HTMLParagraphElement>(null);
  const runPress = (press: Press) => {
    reportPress(press.copies ? log : [], url, library, copy, onReport).then(setNotice);
  };
  const close = () => {
    setOffering(false);
    button.current?.focus();
  };
  useBackClosesSheet(offering && offer !== undefined && offer.update.install !== '', close);
  // the notice can land below the fold: bring it into view, without a smooth scroll
  useEffect(() => {
    if (notice !== '') {
      statusRef.current?.scrollIntoView?.({ block: 'nearest', behavior: 'auto' });
    }
  }, [notice]);
  const done = notice !== '';
  // the status is mounted before the press, so a screen reader announces its text when it changes;
  // a site request's note doesn't promise a log either, as nothing is copied into its form
  const status = (
    <p ref={statusRef} id={noteId} className={done ? 'report-note done' : 'report-note'} role="status">
      {notice === 'copied' && <CheckIcon size={14} />}
      {notice === 'copied'
        ? t('common.report.copied')
        : notice === 'failed'
          ? t('common.report.copyFailed')
          : about || site
            ? ''
            : t('common.report.note')}
    </p>
  );
  const onClick = () => {
    const press = buttonPress(offer !== undefined, site);
    if (press.prompt) {
      setOffering(true);
    } else {
      runPress(press);
    }
  };
  const prompt =
    offering && offer ? (
      <UpdateDialogFor
        offer={offer}
        close={close}
        reportAnyway={() => {
          runPress(directPress(site));
          close();
        }}
      />
    ) : null;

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
  const form = promptForm(update);
  switch (form.form) {
    case 'oneClick':
      return <UpdateDialog {...common} onUpdate={offer.onUpdate} />;
    case 'manual':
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
    case 'phone':
      return (
        <UpdateDialog
          {...common}
          install={form.install}
          download={update.download}
          onDownload={() => {
            offer.onOpenURL(update.download);
            close();
          }}
        />
      );
  }
}
