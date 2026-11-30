// The foot of the Library's side panel: Update library, where the update writes,
// and why it can't run yet. Progress and Cancel come with the update's own view.

import type { T as Translator } from './i18n';
import { richText, useI18n } from './i18n/react';
import { RefreshIcon } from './icons';
import { lockedAttrs, unlessLocked } from './library';
import { formatName } from './libraryOptions';
import type { Library, LibraryEntry, Options } from './types';

interface Props {
  library: Library;
  /** An update runs: the dock shows the idle state in the meantime, which can't start one */
  running: boolean;
  /** A Series download runs or loads: an update waits for it */
  seriesBusy: boolean;
  onUpdate: () => void;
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

export function LibraryDock({ library, running, seriesBusy, onUpdate }: Props) {
  const { t } = useI18n();
  const blocker = libraryBlocker(library, running, seriesBusy, t);
  const count = updatableCount(library.entries);
  const leftOut = library.entries.length - count;
  const o = library.defaults.values;
  // the dock's words name the folder with its tag, which the rich text renders in mono
  const dest = destinationText(o, library.outputDir, t);
  // a problem a series has is said, and only it is left out: the update goes on without it
  const note = blocker !== '' ? blocker : leftOut > 0 ? t('library.dock.whyLeftOut', { count: leftOut }) : '';

  return (
    <div className="dock">
      <p className="dock-dest" title={library.outputDir}>
        {richText(dest, { dir: (children) => <span className="mono"><bdi>{children}</bdi></span> })}
      </p>
      <button
        type="button"
        className="btn primary block big"
        {...lockedAttrs(blocker !== '')}
        aria-describedby={note !== '' ? 'library-dock-why' : undefined}
        onClick={unlessLocked(blocker !== '', onUpdate)}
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
