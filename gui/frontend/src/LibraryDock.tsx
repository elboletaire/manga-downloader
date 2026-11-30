// The foot of the Library's side panel: Update library, where the update writes,
// and why it can't run yet. While an update runs it shows the overall progress and
// Cancel, which stops the update from starting its next series.

import { useEffect, useRef } from 'react';
import type { T as Translator } from './i18n';
import { richText, useI18n } from './i18n/react';
import { RefreshIcon, Spinner, XIcon } from './icons';
import { lockedAttrs, unlessLocked } from './library';
import { formatName } from './libraryOptions';
import type { Library, LibraryEntry, LibraryRun, Options } from './types';

/**
 * An update's start, from the click: 'asking' while the call is in flight, 'sent'
 * once it went through and the library's push hasn't shown the run yet
 */
export type UpdateStart = 'idle' | 'asking' | 'sent';

/** The click asks for the update, unless one is already being asked for or sent */
export function askStart(start: UpdateStart): UpdateStart {
  return start === 'idle' ? 'asking' : start;
}

/** The call went through: the start is sent */
export function sentStart(start: UpdateStart): UpdateStart {
  return start === 'asking' ? 'sent' : start;
}

/** The call was refused: nothing started */
export function refusedStart(): UpdateStart {
  return 'idle';
}

/** A library push ends the start once it shows the run, or once one came after the call */
export function pushedStart(start: UpdateStart, running: boolean): UpdateStart {
  return running || start === 'sent' ? 'idle' : start;
}

/** The start went back to idle with no run showing: it was refused (or its run ended before any push saw it) */
export function endedWithoutRun(prev: UpdateStart, next: UpdateStart, running: boolean): boolean {
  return prev !== 'idle' && next === 'idle' && !running;
}

/** Whether the update button is locked: a run goes on, or a start is in flight */
export function startLocked(start: UpdateStart, running: boolean): boolean {
  return running || start !== 'idle';
}

interface Props {
  library: Library;
  /** An update runs: the dock shows its progress and Cancel */
  running: boolean;
  /** The update's run, for its progress; null until the window has read it */
  run: LibraryRun | null;
  /** An update is being started (see UpdateStart): the button stays locked until the run shows */
  start: UpdateStart;
  /** A Series download runs or loads: an update waits for it */
  seriesBusy: boolean;
  onUpdate: () => void;
  onCancel: () => void;
}

/** The entries an update runs: those whose line the file reads as a series */
export function updatableCount(entries: Pick<LibraryEntry, 'invalid'>[]): number {
  return entries.filter((e) => e.invalid === null).length;
}

/** Why the update can't start now, or '' when it can. The backend refuses the same cases. */
export function libraryBlocker(
  library: Pick<Library, 'error' | 'entries'>,
  running: boolean,
  seriesBusy: boolean,
  t: Translator,
): string {
  if (library.error !== null) {
    return t('library.dock.whyLocked');
  }
  if (running) {
    return t('library.dock.whyRunning');
  }
  if (library.entries.length === 0) {
    return t('library.dock.whyEmpty');
  }
  if (updatableCount(library.entries) === 0) {
    return t('library.dock.whyNone');
  }
  if (seriesBusy) {
    return t('library.dock.whyBusy');
  }

  return '';
}

/** Why a Retry can't start now, or '' when it can: it is refused for the same Series load or download as the dock's button */
export function retryBlocker(seriesBusy: boolean, t: Translator): string {
  return seriesBusy ? t('library.dock.whyBusy') : '';
}

/** Where the update writes, as the dock's first line: the format, and whether each series gets a folder */
export function destinationText(o: Pick<Options, 'format' | 'seriesFolder'>, dir: string, t: Translator): string {
  const folder = dir || '…';
  const raw = o.format === 'raw';
  const format = formatName(o.format, t);
  if (raw) {
    return o.seriesFolder
      ? t('library.dock.destRaw', { dir: folder })
      : t('library.dock.destRawFlat', { dir: folder });
  }

  return o.seriesFolder
    ? t('library.dock.destFiles', { format, dir: folder })
    : t('library.dock.destFlat', { format, dir: folder });
}

export function LibraryDock({ library, running, run, start, seriesBusy, onUpdate, onCancel }: Props) {
  const { t } = useI18n();
  // Update and Cancel are different buttons, so the focus moves to the other one when the run
  // starts or ends, rather than falling to the body (as DownloadDock does)
  const focused = useRef<'start' | 'cancel' | null>(null);
  const updateButton = useRef<HTMLButtonElement>(null);
  const cancelButton = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (running && focused.current === 'start') {
      cancelButton.current?.focus();
    } else if (!running && focused.current === 'cancel') {
      updateButton.current?.focus();
    }
  }, [running]);

  if (running) {
    const done = run?.done ?? 0;
    const total = run?.total ?? 0;
    const fraction = run?.fraction ?? 0;
    const cancelling = run?.cancelling ?? false;
    const pct = Math.round(fraction * 100);
    return (
      <div className="dock running">
        <div className="dock-progress">
          <div className="dock-line">
            <span className="dock-title">
              <Spinner />
              {t('library.dock.progress', { done, total })}
            </span>
            <span className="dock-pct">{pct}%</span>
          </div>
          <div
            className="bar big"
            role="progressbar"
            aria-label={t('download.progress.label')}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={pct}
          >
            <span style={{ transform: `scaleX(${fraction})` }} />
          </div>
          <p className="hint">{t('library.dock.cancelHint')}</p>
        </div>
        {/* aria-disabled, not disabled: a disabled button drops its focus, and Cancel's focus must survive to the run's end */}
        <button
          type="button"
          ref={cancelButton}
          className="btn danger-outline block"
          {...lockedAttrs(cancelling)}
          onFocus={() => (focused.current = 'cancel')}
          onBlur={() => (focused.current = null)}
          onClick={unlessLocked(cancelling, onCancel)}
        >
          <XIcon /> {cancelling ? t('download.cancelling') : t('common.cancel')}
        </button>
      </div>
    );
  }

  const blocker = libraryBlocker(library, running, seriesBusy, t);
  // a start in flight locks the button without a reason: the run shows the next state
  const count = updatableCount(library.entries);
  const leftOut = library.entries.length - count;
  const o = library.defaults.values;
  // the dock's words name the folder with its tag, which the rich text renders in mono
  const dest = destinationText(o, library.outputDir, t);
  // a problem a series has is said, and only it is left out: the update goes on without it
  const note = blocker !== '' ? blocker : leftOut > 0 ? t('library.dock.whyLeftOut', { count: leftOut }) : '';
  const locked = blocker !== '' || startLocked(start, running);

  return (
    <div className="dock">
      <p className="dock-dest" title={library.outputDir}>
        {richText(dest, { dir: (children) => <span className="mono"><bdi>{children}</bdi></span> })}
      </p>
      <button
        type="button"
        ref={updateButton}
        className="btn primary block big"
        {...lockedAttrs(locked)}
        aria-describedby={note !== '' ? 'library-dock-why' : undefined}
        onFocus={() => (focused.current = 'start')}
        onBlur={() => (focused.current = null)}
        onClick={unlessLocked(locked, onUpdate)}
      >
        <RefreshIcon size={17} />{' '}
        {count > 0 ? t('library.dock.update', { count }) : t('library.dock.updateEmpty')}
      </button>
      {note !== '' && (
        <p className="hint center" id="library-dock-why">
          {note}
        </p>
      )}
    </div>
  );
}
