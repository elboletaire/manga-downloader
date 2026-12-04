// The foot of the side panel, always in view: the one big action. Download
// when idle (with the reason it can't start, if any), the run's overall
// progress and Cancel while it runs.

import { useEffect, useMemo, useRef } from 'react';
import type { T as Translator } from './i18n';
import { T, useI18n } from './i18n/react';
import { DownloadIcon, SlidersIcon, Spinner, XIcon } from './icons';
import { isMobile, packAsOf } from './platform';
import { savePlace } from './savePlace';
import { downloadBlocker, downloadLabel, overallProgress } from './run';
import { canOpenFiles, type ShareControl } from './share';
import { FilesButton } from './FilesButton';
import type { Chapter, Options, PackAs, State } from './types';

interface Props {
  state: State;
  /** The backend's refusal of the last Download or Cancel */
  error: string;
  /** The loaded chapters and the selected indices, for the Download label's volumes */
  chapters: Chapter[];
  selected: number[];
  onStart: () => void;
  onCancel: () => void;
  /** Opens the Options sheet; given on a phone, where the dock carries the button */
  onOptions?: () => void;
  /** The phone's Open in Files, kept in the thumb's reach whichever tab shows; shown after a run, while none is going */
  files?: ShareControl;
}

export function DownloadDock({ state, error, chapters, selected, onStart, onCancel, onOptions, files }: Props) {
  const { t } = useI18n();
  // Download and Cancel are different buttons, so the focus moves to the other
  // one when the run starts or ends, rather than falling to the body
  const focused = useRef<'start' | 'cancel' | null>(null);
  const startButton = useRef<HTMLButtonElement>(null);
  const cancelButton = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (state.running && focused.current === 'start') {
      cancelButton.current?.focus();
    } else if (!state.running && focused.current === 'cancel') {
      if (startButton.current?.disabled) {
        // the run ended with nothing to download: focus the chapter list instead of the body
        document.querySelector<HTMLElement>('[role="listbox"]')?.focus();
      } else {
        startButton.current?.focus();
      }
    }
  }, [state.running]);

  // the label regroups the chapters, so it's kept across the progress ticks
  const packAs = packAsOf(state);
  const label = useMemo(
    () => downloadLabel({ ...state, options: { ...state.options, packAs } }, chapters, selected, t),
    [state.selectedCount, packAs, state.volumes.text, chapters, selected, t],
  );

  if (state.running) {
    const overall = overallProgress(state);
    const pct = Math.round(overall.fraction * 100);
    return (
      <div className="dock running">
        <div className="dock-progress">
          <div className="dock-line">
            <span className="dock-title">
              <Spinner />
              {state.cancelling
                ? t('download.progress.finishing')
                : state.run.bundle
                  ? t('download.progress.bundle')
                  : state.run.volumes
                    ? t('download.progress.files', { done: overall.finished, total: overall.total })
                    : t('download.progress.chapters', { done: overall.finished, total: overall.total })}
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
            <span style={{ transform: `scaleX(${overall.fraction})` }} />
          </div>
          {state.cancelling && <p className="hint">{t('download.progress.cancelHint')}</p>}
        </div>
        {/* aria-disabled, not disabled: a disabled button drops its focus, and Cancel's focus must survive to the run's end */}
        <button
          type="button"
          ref={cancelButton}
          className="btn danger-outline block"
          aria-disabled={state.cancelling || undefined}
          onFocus={() => (focused.current = 'cancel')}
          onBlur={() => (focused.current = null)}
          onClick={() => {
            if (!state.cancelling) {
              onCancel();
            }
          }}
        >
          <XIcon /> {state.cancelling ? t('download.cancelling') : t('common.cancel')}
        </button>
        {error !== '' && (
          <p className="error-text small" role="alert">
            {error}
          </p>
        )}
      </div>
    );
  }

  const blocker = downloadBlocker(state, t);
  const o = { ...state.options, packAs };
  const mobile = isMobile(state);
  const place = mobile ? savePlace(state.platform, o.outputDir, o.outputDir, t) : null;
  return (
    <div className="dock">
      <p className="dock-dest" title={mobile ? undefined : o.outputDir}>
        <T
          k="download.where"
          values={{ what: destination(o, t), dir: place ?? (o.outputDir || '…') }}
          components={{
            dir: (children) => (
              <span className="mono">
                <bdi>{children}</bdi>
              </span>
            ),
          }}
        />
      </p>
      <div className="dock-buttons">
        {onOptions && (
          <button type="button" className="btn big block dock-options" onClick={onOptions}>
            <SlidersIcon size={15} /> {t('app.tabs.options')}
          </button>
        )}
        {files && canOpenFiles(state) && <FilesButton files={files} className="big dock-files" compact />}
        <button
          type="button"
          ref={startButton}
          className="btn primary block big"
          disabled={blocker !== ''}
          aria-describedby={blocker !== '' && error === '' && !(files && files.error !== '') ? 'dock-blocker' : undefined}
          onFocus={() => (focused.current = 'start')}
          onBlur={() => (focused.current = null)}
          onClick={onStart}
        >
          <DownloadIcon /> {label}
        </button>
      </div>
      {error !== '' ? (
        <p className="error-text small" role="alert">
          {t('download.failed', { error })}
        </p>
      ) : files && files.error !== '' ? (
        <p className="error-text small" role="alert">
          {files.error}
        </p>
      ) : (
        blocker !== '' && (
          <p className="hint center dock-blocker" id="dock-blocker">
            {blocker}
          </p>
        )
      )}
    </div>
  );
}

/** What the run writes, by format and Pack as, as the dock's first words */
function destinations(t: Translator): Record<Options['format'], Record<PackAs, string>> {
  const cbz = t('download.dest.cbzFiles');
  const cbr = t('download.dest.cbrFiles');
  const epub = t('download.dest.epubFiles');
  const pdf = t('download.dest.pdfFiles');
  const raw = t('download.dest.rawFiles');
  return {
    cbz: { chapters: cbz, parts: cbz, volumes: t('download.dest.cbzPerVolume'), bundle: t('download.dest.cbzBundle') },
    cbr: { chapters: cbr, parts: cbr, volumes: t('download.dest.cbrPerVolume'), bundle: t('download.dest.cbrBundle') },
    epub: {
      chapters: epub,
      parts: epub,
      volumes: t('download.dest.epubPerVolume'),
      bundle: t('download.dest.epubBundle'),
    },
    pdf: {
      chapters: pdf,
      parts: pdf,
      volumes: t('download.dest.pdfPerVolume'),
      bundle: t('download.dest.pdfBundle'),
    },
    raw: {
      chapters: raw,
      parts: raw,
      volumes: t('download.dest.rawPerVolume'),
      bundle: t('download.dest.rawBundle'),
    },
  };
}

/** What the run writes, as the dock's first words */
function destination(o: Options, t: Translator): string {
  const byPack = destinations(t)[o.format];
  return byPack?.[o.packAs] ?? byPack?.chapters ?? t('download.dest.files');
}
