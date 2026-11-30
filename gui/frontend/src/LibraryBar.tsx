// The Library view's header, in the same bands as the Series one: the library
// file sits where the URL box is, with its saved state and Reload. The view
// switch and the settings gear are the same as the Series header's.

import type { ReactNode, Ref } from 'react';
import { useI18n, T } from './i18n/react';
import { AlertIcon, CheckIcon, ErrorIcon, FileIcon, RefreshIcon } from './icons';
import { fileStateLabel, fileStateOf, lockedAttrs, shortPath, unlessLocked } from './library';
import { Brand, SettingsButton } from './SourceBar';
import type { Library } from './types';

interface Props {
  /** null until the file has been read */
  library: Library | null;
  /** Reload waits while the first read runs; a failed read can be retried */
  reading: boolean;
  running: boolean;
  /** The last action's failure, translated; '' when none */
  error: string;
  /** Counts the failures, so one repeating the last text is announced again */
  errorCount?: number;
  nav: ReactNode;
  onReload: () => void;
  settingsOpen: boolean;
  settingsRef?: Ref<HTMLButtonElement>;
  /** Reload's button, where focus lands when a strip it was in goes away */
  reloadRef?: Ref<HTMLButtonElement>;
  onOpenSettings: () => void;
  /** Whether the YAML drawer is open, and what Show does */
  yamlOpen: boolean;
  onToggleYaml: () => void;
  /** Show's button, where focus goes back when the drawer closes */
  yamlRef?: Ref<HTMLButtonElement>;
}

export function LibraryBar({
  library,
  reading,
  running,
  error,
  errorCount = 0,
  nav,
  onReload,
  settingsOpen,
  settingsRef,
  reloadRef,
  onOpenSettings,
  yamlOpen,
  onToggleYaml,
  yamlRef,
}: Props) {
  const { t } = useI18n();
  const path = library?.path ?? '';
  const state = library === null ? null : fileStateOf(library);
  const noFile = library === null || !library.exists;

  return (
    <header className="source">
      <div className="source-row">
        <Brand expression="soft" />
        {nav}
        <div className="url-form">
          <div className="url-box lib-file" title={path} role="group" aria-label={t('library.file.label')}>
            <FileIcon className="url-icon" />
            <span className="folder-text mono">
              <bdi>{shortPath(path)}</bdi>
            </span>
            {state !== null && (
              <span className={`file-state${state === 'new' ? ' new' : state === 'bad' ? ' bad' : ''}`}>
                {state === 'saved' && <CheckIcon size={13} />}
                {state === 'bad' && <ErrorIcon size={13} />}
                <span>{fileStateLabel(state, t)}</span>
              </span>
            )}
            {/* there is no file to show until the first series creates it */}
            <button
              ref={yamlRef}
              type="button"
              className="btn small ghost lib-show"
              onClick={unlessLocked(noFile, onToggleYaml)}
              {...lockedAttrs(noFile)}
              title={noFile ? t('library.yaml.notCreated') : undefined}
              aria-expanded={yamlOpen}
              aria-controls="yaml-drawer"
            >
              {t('library.yaml.show')}
            </button>
          </div>
          <button
            ref={reloadRef}
            type="button"
            className="btn load-btn"
            onClick={onReload}
            disabled={running || reading}
            title={t('library.file.reloadTitle')}
          >
            <RefreshIcon /> {t('source.load.reload')}
          </button>
        </div>
        <SettingsButton open={settingsOpen} buttonRef={settingsRef} onOpen={onOpenSettings} />
      </div>
      <div className="filter-row">
        <span className="filter-label">{t('library.file.label')}</span>
        <span className="filter-hint">
          <T k="library.file.hint" />
        </span>
      </div>
      {error !== '' && (
        <div key={errorCount} className="banner danger" role="alert">
          <AlertIcon />
          <span>{error}</span>
        </div>
      )}
    </header>
  );
}
