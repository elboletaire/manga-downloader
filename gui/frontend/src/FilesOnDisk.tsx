// A series' folder as a collapsible section under its own options: the files the
// series has on disk, newest first. It's read when opened and again when a library
// update ends, so it never lists a folder nobody looked at (see filesReducer).

import { useEffect, useReducer, useRef } from 'react';
import type { Api } from './api';
import { filesReducer, initialFiles, needsRead } from './filesState';
import { errorMessage } from './format';
import { useI18n } from './i18n/react';
import { FolderIcon } from './icons';
import { fileSizeText, updatedAgo } from './library';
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
  if (!view.known) {
    return <p className="hint">{t('library.files.notDownloaded')}</p>;
  }

  return (
    <div className="files-body">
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
              <span className="file-name">
                {f.isDir && <FolderIcon size={13} />}
                {f.name}
              </span>
              <span className="file-size">{f.isDir ? '' : fileSizeText(f.size, lang)}</span>
              <time dateTime={f.modTime}>{updatedAgo(f.modTime, now, lang)}</time>
            </li>
          ))}
        </ul>
      )}
      {view.more > 0 && <p className="hint">{t('library.files.more', { count: view.more })}</p>}
    </div>
  );
}

export function FilesOnDisk({ entry, updating, files, onError }: Props) {
  const { t } = useI18n();
  const [state, dispatch] = useReducer(filesReducer, initialFiles);
  // the read last started: StrictMode runs an effect twice, and that must not ask twice
  const started = useRef(0);
  // set when this section's Open folder was refused, so only that refusal is cleared
  const refused = useRef(false);

  useEffect(() => {
    dispatch({ type: 'updating', updating });
  }, [updating]);

  useEffect(() => {
    if (!needsRead(state)) return;
    const read = state.asked + 1;
    if (started.current === read) return;
    started.current = read;
    dispatch({ type: 'ask' });
    files.libraryFiles(entry.id).then(
      (view) => dispatch({ type: 'loaded', read, view }),
      (e: unknown) => dispatch({ type: 'failed', read, error: errorMessage(e, t) }),
    );
  }, [state, files, entry.id, t]);

  const openFolder = () => {
    files.openLibrarySeriesFolder(entry.id).then(
      () => {
        if (refused.current) {
          refused.current = false;
          onError('');
        }
      },
      (e: unknown) => {
        refused.current = true;
        onError(errorMessage(e, t));
      },
    );
  };

  return (
    <details
      className="advanced own-adv files-on-disk"
      onToggle={(e) => dispatch({ type: 'open', open: e.currentTarget.open })}
    >
      <summary>
        <h3>{t('library.files.title')}</h3>
      </summary>
      <FilesList view={state.view} failure={state.failure} now={Date.now()} onOpenFolder={openFolder} />
    </details>
  );
}
