// The prompt behind the status bar's "!" and the report button's offer: a native modal at the app's root, so it sits
// over Settings and inherits nothing from the opener. On desktop it installs a one-click update or links the release
// page; on a phone it says how that install updates. The backend logs a failure too, and it is shown here.

import { type KeyboardEvent, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { T } from './i18n';
import { errorMessage } from './format';
import { useI18n } from './i18n/react';
import { AlertIcon } from './icons';
import type { Update } from './types';

/** How a phone installs the update, the one kind of install the dialog names */
export type PhoneInstall = Exclude<Update['install'], ''>;

interface Common {
  latest: string;
  current: string;
  onReleaseNotes: () => void;
  onClose: () => void;
  /** Set when a report press opened the dialog: the way past the update to the form */
  onReportAnyway?: () => void;
}

interface OneClick extends Common {
  install?: undefined;
  /** Installs the update on this copy */
  onUpdate: () => Promise<void>;
}

/** A desktop copy that can't install the update itself: the release page is the only way */
interface Manual extends Common {
  install: '';
  onOpenRelease: () => void;
}

interface Phone extends Common {
  install: PhoneInstall;
  /** The APK an Android phone opens to install the update; '' when the release has none */
  download: string;
  onDownload: () => void;
}

type Props = OneClick | Manual | Phone;

/** Whether the dialog has a primary button: a desktop install, or an APK to download */
export function hasPrimaryAction(install: Update['install'] | undefined, download: string): boolean {
  return install === undefined || install === '' || (install === 'apk' && download !== '');
}

// the keys are written out, as the key check reads each t() call's literal
function howText(install: PhoneInstall, download: string, t: T): string {
  switch (install) {
    case 'apk':
      return download === '' ? t('update.how.apkless') : t('update.how.apk');
    case 'sideload':
      return t('update.how.sideload');
    case 'pal':
      return t('update.how.pal');
  }
}

/** Keeps Tab inside the dialog's enabled buttons, as a modal's focus would go to the page after the last one */
function keepTabInside(e: KeyboardEvent<HTMLElement>) {
  const items = [...e.currentTarget.querySelectorAll<HTMLButtonElement>('button:not(:disabled)')];
  if (items.length === 0) {
    e.preventDefault();
    return;
  }
  const at = items.indexOf(document.activeElement as HTMLButtonElement);
  if (e.shiftKey && at <= 0) {
    e.preventDefault();
    items[items.length - 1].focus();
  } else if (!e.shiftKey && at === items.length - 1) {
    e.preventDefault();
    items[0].focus();
  }
}

/** The prompt, portalled into the app's root (see UpdatePrompt) */
export function UpdateDialog(props: Props) {
  // Static renders have no document to portal into; they get the markup in place.
  const [host] = useState(() => (typeof document === 'undefined' ? null : (document.querySelector('.app') ?? document.body)));
  if (host === null) return <UpdatePrompt {...props} />;
  return createPortal(<UpdatePrompt {...props} />, host);
}

/** The prompt's markup, rendered in place; UpdateDialog portals it */
export function UpdatePrompt(props: Props) {
  const { latest, current, onReleaseNotes, onClose } = props;
  const { t } = useI18n();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const dialog = useRef<HTMLDialogElement>(null);
  const section = useRef<HTMLElement>(null);
  // the first action takes the focus: the primary, or Later when there is none
  const focus = useRef<HTMLButtonElement>(null);
  const phone = !!props.install;
  const download = props.install ? props.download : '';
  const primaryAction = hasPrimaryAction(props.install, download);
  const reporting = props.onReportAnyway !== undefined;

  // a native modal, as Settings is: the top layer sits over it and the rest of the page is inert
  useEffect(() => {
    const el = dialog.current;
    const opener = document.activeElement;
    if (el && !el.open) el.showModal();
    focus.current?.focus();
    // closing on unmount hands focus back to the element that opened the dialog, which the browser
    // may not do once the dialog is gone
    return () => {
      if (el?.open) el.close();
      if (opener instanceof HTMLElement) opener.focus();
    };
  }, []);

  // the buttons go disabled while an update runs, which would drop the focus to the page: the card keeps it
  // then, and the primary takes it back when the update ends
  useEffect(() => {
    if (busy) section.current?.focus();
    else focus.current?.focus();
  }, [busy]);

  const close = () => {
    if (!busy) {
      onClose();
    }
  };
  const run = () => {
    if (props.install !== undefined) return;
    setBusy(true);
    setError('');
    props.onUpdate().catch((e: unknown) => {
      setError(errorMessage(e, t));
      setBusy(false);
    });
  };

  const laterButton = (
    <button
      type="button"
      className="btn ghost"
      onClick={close}
      disabled={busy}
      ref={primaryAction ? undefined : focus}
    >
      {error !== '' ? t('common.close') : t('update.later')}
    </button>
  );
  // a manual install's primary already opens the release page, which Release notes would repeat
  const notesButton =
    props.install === '' ? null : (
      <button type="button" className={primaryAction ? 'btn ghost' : 'btn'} onClick={onReleaseNotes} disabled={busy}>
        {t('update.releaseNotes')}
      </button>
    );
  const primaryButton = !primaryAction ? null : props.install === undefined ? (
    <button type="button" className="btn primary" ref={focus} onClick={run} disabled={busy}>
      {busy ? t('update.downloading') : t('update.now')}
    </button>
  ) : props.install === '' ? (
    <button type="button" className="btn primary" ref={focus} onClick={props.onOpenRelease}>
      {t('update.release')}
    </button>
  ) : (
    <button type="button" className="btn primary" ref={focus} onClick={props.onDownload}>
      {t('update.download')}
    </button>
  );

  return (
    <dialog
      ref={dialog}
      className="update-modal"
      role="alertdialog"
      aria-labelledby="update-dialog-title"
      aria-describedby={reporting ? 'update-dialog-reason update-dialog-text' : 'update-dialog-text'}
      // Escape, and anything else that asks to close, comes here; a nested dialog's own events don't
      onCancel={(e) => {
        if (e.target !== e.currentTarget) return;
        e.preventDefault();
        close();
      }}
      onClose={(e) => {
        // a close queued before a remount that reopened the dialog (StrictMode) is stale
        if (e.target !== e.currentTarget || e.currentTarget.open) return;
        // a close the browser forces during an update reopens it, so its outcome is seen
        if (busy && dialog.current) {
          dialog.current.showModal();
          return;
        }
        onClose();
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) {
          close();
        }
      }}
      onKeyDown={(e) => {
        if (e.key === 'Tab') keepTabInside(e);
      }}
    >
      <section className="browser-alert update-dialog" ref={section} tabIndex={busy ? -1 : undefined}>
        <h2 id="update-dialog-title">
          <AlertIcon size={18} /> {t('update.title')}
        </h2>
        {reporting && (
          <p id="update-dialog-reason" className="update-reason">
            {t('update.report.reason')}
          </p>
        )}
        <p id="update-dialog-text">{t('update.body', { brand: 'Manga Downloader', latest, current })}</p>
        {props.install !== undefined && (
          <p>{props.install === '' ? t('update.how.manual') : howText(props.install, download, t)}</p>
        )}
        {error !== '' && (
          <p className="update-error" role="alert">
            {error}
          </p>
        )}
        <div className="browser-alert-actions update-dialog-actions">
          {/* a phone lays its buttons out top to bottom when narrow, so the reading order is primary first */}
          {phone ? (
            <>
              {primaryButton}
              {notesButton}
              {laterButton}
            </>
          ) : (
            <>
              {laterButton}
              {notesButton}
              {primaryButton}
            </>
          )}
        </div>
        {props.onReportAnyway && (
          <div className="update-report">
            <button type="button" className="report-link" onClick={props.onReportAnyway} disabled={busy}>
              {t('update.report.anyway')}
            </button>
          </div>
        )}
      </section>
    </dialog>
  );
}
