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
  /**
   * Opened from a report button while a newer release is known: the problem may already be fixed there.
   * A discreet "Report it anyway" still opens the form.
   */
  fromReport?: boolean;
  onReportAnyway?: () => void;
}

interface OneClick extends Common {
  install?: undefined;
  /** Installs the update on this copy */
  onUpdate: () => Promise<void>;
}

interface Phone extends Common {
  install: PhoneInstall;
  /** The APK an Android phone opens to install the update; '' when the release has none */
  download: string;
  onDownload: () => void;
}

/** A desktop copy with no one-click update (a zip, or the Homebrew cask): the release's link, as the status bar shows it */
interface ReleaseLink extends Common {
  install: 'link';
}

type Props = OneClick | Phone | ReleaseLink;

/** Whether the dialog has a primary button: a desktop install, or an APK to download */
export function hasPrimaryAction(install: Update['install'] | 'link' | undefined, download: string): boolean {
  return install === undefined || (install === 'apk' && download !== '');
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
  const { latest, current, onReleaseNotes, onClose, fromReport = false, onReportAnyway } = props;
  const { t } = useI18n();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  // the first action takes the focus: the primary, or Later when there is none
  const focus = useRef<HTMLButtonElement>(null);
  const phone = props.install !== undefined && props.install !== 'link';
  const download = props.install === undefined || props.install === 'link' ? '' : props.download;
  const primaryAction = hasPrimaryAction(props.install, download);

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
  const notesButton = (
    <button type="button" className={primaryAction ? 'btn ghost' : 'btn'} onClick={onReleaseNotes} disabled={busy}>
      {t('update.releaseNotes')}
    </button>
  );
  const primaryButton =
    !primaryAction ? null : props.install === undefined ? (
      <button type="button" className="btn primary" ref={focus} onClick={run} disabled={busy}>
        {busy ? t('update.downloading') : t('update.now')}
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
        aria-describedby="update-dialog-text"
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            close();
          }
        }}
      >
        <h2 id="update-dialog-title">
          <AlertIcon size={18} /> {t('update.title')}
        </h2>
        <p id="update-dialog-text">
          {fromReport
            ? t('update.report.body', { brand: 'Manga Downloader', latest, current })
            : t('update.body', { brand: 'Manga Downloader', latest, current })}
        </p>
        {props.install === 'link' && <p>{t('update.how.link')}</p>}
        {props.install !== undefined && props.install !== 'link' && <p>{howText(props.install, props.download, t)}</p>}
        {error !== '' && (
          <p className="update-error" role="alert">
            {error}
          </p>
        )}
        {fromReport && onReportAnyway && (
          <p className="update-report-anyway">
            <button type="button" className="report-link" onClick={onReportAnyway} disabled={busy}>
              {t('update.report.anyway')}
            </button>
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
      </section>
    </div>
  );
}
