// The prompt behind the status bar's "!". On desktop it installs a one-click
// update; on a phone it says how that install updates, since the app can't
// install there. It reuses the browser alert's look; the backend logs a failure
// too, and it is shown here so the user doesn't have to open the log.

import { useEffect, useRef, useState } from 'react';
import type { T } from './i18n';
import { errorMessage } from './format';
import { useI18n } from './i18n/react';
import { AlertIcon } from './icons';
import type { Update } from './types';

/** How a phone installs the update, the one kind of install the dialog names */
type PhoneInstall = Exclude<Update['install'], ''>;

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

export function UpdateDialog(props: Props) {
  const { latest, current, onReleaseNotes, onClose } = props;
  const { t } = useI18n();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  // the first action takes the focus: the primary, or Later when there is none
  const focus = useRef<HTMLButtonElement>(null);
  const phone = !!props.install;
  const download = props.install ? props.download : '';
  const primaryAction = hasPrimaryAction(props.install, download);
  const reporting = props.onReportAnyway !== undefined;

  useEffect(() => {
    focus.current?.focus();
  }, []);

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
    <div
      className="browser-alert-backdrop"
      onClick={(e) => {
        if (e.target === e.currentTarget) {
          close();
        }
      }}
    >
      <section
        className="browser-alert update-dialog"
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="update-dialog-title"
        aria-describedby={reporting ? 'update-dialog-reason update-dialog-text' : 'update-dialog-text'}
        onKeyDown={(e) => {
          // Escape is this dialog's alone, so a Settings dialog under it stays open
          if (e.key === 'Escape') {
            e.preventDefault();
            e.stopPropagation();
            close();
          }
        }}
      >
        <h2 id="update-dialog-title">
          <AlertIcon size={18} /> {t('update.title')}
        </h2>
        {reporting && <p id="update-dialog-reason" className="update-reason">{t('update.report.reason')}</p>}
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
    </div>
  );
}
