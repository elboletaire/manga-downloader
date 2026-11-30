// A series' folder as a collapsible section under its own options: the files the
// series has on disk, newest first. It's read when opened and again when a library
// update ends, so it never lists a folder nobody looked at.

import { useCallback, useEffect, useRef, useState } from 'react';
import { errorMessage } from './format';
import { useI18n } from './i18n/react';
import { fileSizeText, updatedAgo } from './library';
import type { Api } from './api';
import type { LibraryEntry, LibraryFiles } from './types';

/** The two calls the section makes */
export type EntryFiles = Pick<Api, 'libraryFiles' | 'openLibrarySeriesFolder'>;

interface Props {
  entry: LibraryEntry;
  /** An update runs: the list is read again once it ends */
  updating: boolean;
  files: EntryFiles;
  /** A refused open, translated; '' once one goes through */
  onError: (text: string) => void;
}

/** The section's body: the folder's files, or why there are none to list */
export function FilesList({
  view,
  failure,
  now,
  onOpenFolder,
}: {
  /** null while the folder is read */
  view: LibraryFiles | null;
  /** why the folder can't be read, '' when it can */
  failure: string;
  /** the clock the dates are counted from */
  now: number;
  onOpenFolder: () => void;
}) {
  const { t, lang } = useI18n();
  if (failure !== '') {
    return <p className="hint">{t('library.files.loadFailed', { error: failure })}</p>;
  }
  if (view === null) {
    return <p className="hint">{t('library.files.loading')}</p>;
  }
  if (view.shared) {
    return <p className="hint">{t('library.files.shared')}</p>;
  }

  return (
    <>
      <div className="files-head">
        <button type="button" className="btn small ghost" onClick={onOpenFolder}>
          {t('library.files.openFolder')}
        </button>
      </div>
      {view.files.length === 0 ? (
        <p className="hint">{t('library.files.empty')}</p>
      ) : (
        <ul className="files-list">
          {view.files.map((f) => (
            <li key={f.name}>
              <span className="file-name">{f.name}</span>
              <span className="file-size">{f.isDir || f.size === undefined ? '' : fileSizeText(f.size, lang)}</span>
              <time dateTime={f.modTime}>{updatedAgo(f.modTime, now, lang)}</time>
            </li>
          ))}
        </ul>
      )}
      {view.more > 0 && <p className="hint">{t('library.files.more', { count: view.more })}</p>}
    </>
  );
}

export function FilesOnDisk({ entry, updating, files, onError }: Props) {
  const { t } = useI18n();
  const [view, setView] = useState<LibraryFiles | null>(null);
  const [failure, setFailure] = useState('');
  const [opened, setOpened] = useState(false);
  // each read gets a number, so an answer to an older one is dropped
  const reads = useRef(0);
  const wasUpdating = useRef(updating);

  const load = useCallback(() => {
    const read = ++reads.current;
    files.libraryFiles(entry.id).then(
      (next) => {
        if (read !== reads.current) return;
        setView(next);
        setFailure('');
      },
      (e: unknown) => {
        if (read === reads.current) setFailure(errorMessage(e, t));
      },
    );
  }, [files, entry.id, t]);

  // a run that ended leaves the list stale: it's read again now when open, else on the next opening
  useEffect(() => {
    if (wasUpdating.current && !updating) {
      setView(null);
      if (opened) load();
    }
    wasUpdating.current = updating;
  }, [updating, opened, load]);

  const openFolder = () => {
    files.openLibrarySeriesFolder(entry.id).then(
      () => onError(''),
      (e: unknown) => onError(errorMessage(e, t)),
    );
  };

  return (
    <details
      className="advanced own-adv files-on-disk"
      onToggle={(e) => {
        const isOpen = e.currentTarget.open;
        setOpened(isOpen);
        if (isOpen && view === null) load();
      }}
    >
      <summary>
        <h3>{t('library.files.title')}</h3>
      </summary>
      <FilesList view={view} failure={failure} now={Date.now()} onOpenFolder={openFolder} />
    </details>
  );
}
