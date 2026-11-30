// The Library view: its header (LibraryBar), then the list of series on the left
// and the side panel on the right, with the Defaults and Activity tabs and the dock
// under them.

import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode, type Ref } from 'react';
import { LibraryActivity } from './LibraryActivity';
import { LibraryBar } from './LibraryBar';
import { LibraryDefaults } from './LibraryDefaults';
import { LibraryDock, retryBlocker, startLocked, type UpdateStart } from './LibraryDock';
import { LibraryList } from './LibraryList';
import { useI18n } from './i18n/react';
import { ActivityIcon, SlidersIcon, Spinner } from './icons';
import { keepOpen } from './library';
import type { EntryFiles } from './FilesOnDisk';
import type { DefaultWrites, EntryWrites, LibraryWrites } from './useLibrary';
import type { Library, LibraryKey, LibraryRun, LibraryState } from './types';
import { LibraryBadge } from './ViewSwitch';

type SideTab = 'defaults' | 'activity';
const SIDE_TABS: SideTab[] = ['defaults', 'activity'];

/** The side tab at start: ?tab=activity in dev and mock builds (the screenshots need no click) */
function initialTab(): SideTab {
  if (!(import.meta.env.DEV || import.meta.env.VITE_MOCK === '1') || typeof window === 'undefined') return 'defaults';

  return new URLSearchParams(window.location.search).get('tab') === 'activity' ? 'activity' : 'defaults';
}

/** The series whose own options are open at start: ?open=<id,…> in dev and mock builds (the screenshots need no click) */
function initialOpen(): number[] {
  if (!(import.meta.env.DEV || import.meta.env.VITE_MOCK === '1') || typeof window === 'undefined') return [];

  return (new URLSearchParams(window.location.search).get('open') ?? '')
    .split(',')
    .filter((id) => id !== '')
    .map(Number)
    .filter(Number.isInteger);
}

interface Props {
  /** null until the file has been read */
  library: Library | null;
  /** The first read's failure text, when no library has come */
  failure: string | null;
  /** The State's library part: whether an update runs, and its failures */
  state: LibraryState;
  /** The last action's failure, translated; '' when none */
  error: string;
  /** Counts the failures, so a repeated text is announced again */
  errorCount?: number;
  nav: ReactNode;
  settingsOpen: boolean;
  settingsRef?: Ref<HTMLButtonElement>;
  onOpenSettings: () => void;
  onReload: () => void;
  onDismiss: () => void;
  onOpenFile: () => void;
  /** A library write is pending, from any form: every form locks until it settles */
  writing: boolean;
  /** The series writes, as the list calls them, the defaults' writes and the writes to a series' own options */
  writes: LibraryWrites & DefaultWrites & EntryWrites;
  /** The calls an own options panel makes for its files on disk */
  files: EntryFiles;
  /** The keys a library file can hold, for the defaults' flags */
  keys: LibraryKey[];
  /** A Series download runs or loads: an update waits for it */
  seriesBusy: boolean;
  /** The last update's run, or the one running; null until the window has read it */
  run: LibraryRun | null;
  /** Runs an update of every series, unattended */
  onUpdate: () => void;
  /** Stops the update from starting its next series */
  onCancel: () => void;
  /** Retries the series whose ids are given, attended */
  /** Starts an attended retry; resolves false when the start was refused */
  onRetry: (ids: number[]) => Promise<boolean>;
  /** Opens the folder the defaults write to */
  onOpenFolder: () => void;
  /** An update is being started (see UpdateStart): the dock's button stays locked until its run shows */
  updateStart: UpdateStart;
  /** Sets the banner's failure, translated; '' clears it */
  onError: (text: string) => void;
  /** Whether the YAML drawer is open (App shows it), and what Show does */
  yamlOpen: boolean;
  onToggleYaml: () => void;
  yamlRef?: Ref<HTMLButtonElement>;
}

export function LibraryView({
  library,
  failure,
  state,
  error,
  errorCount = 0,
  nav,
  settingsOpen,
  settingsRef,
  onOpenSettings,
  onReload,
  onDismiss,
  onOpenFile,
  writes,
  files,
  writing,
  keys,
  seriesBusy,
  run,
  onUpdate,
  onCancel,
  onRetry,
  onOpenFolder,
  updateStart,
  onError,
  yamlOpen,
  onToggleYaml,
  yamlRef,
}: Props) {
  const { t } = useI18n();
  const [tab, setTab] = useState<SideTab>(initialTab);
  // a run that starts shows its Activity, where its progress is listed (and its summary after it)
  const wasRunning = useRef(false);
  // a Retry that starts a run takes its focus with it (the summary or the row unmounts): the dock's Cancel gets it
  // once the run shows (the Retry's data-retry key, as the Retry pressed carries it; null when none is waiting)
  const retrying = useRef<string | null>(null);
  // a refused Retry puts the focus back on the Retry that was pressed, once it's drawn again
  const [refused, setRefused] = useState<string | null>(null);
  useEffect(() => {
    if (state.running && !wasRunning.current) setTab('activity');
    wasRunning.current = state.running;
    if (state.running && retrying.current !== null) {
      retrying.current = null;
      document.querySelector<HTMLButtonElement>('.dock.running .danger-outline')?.focus();
    }
  }, [state.running]);
  useEffect(() => {
    if (refused === null) return;
    setRefused(null);
    document.querySelector<HTMLButtonElement>(`[data-retry="${refused}"]`)?.focus();
  }, [refused]);
  const retry = (ids: number[]) => {
    const key = ids.join(',');
    retrying.current = key;
    void onRetry(ids).then((started) => {
      if (started) return;
      retrying.current = null;
      setRefused(key);
    });
  };
  const retryWhy = retryBlocker(seriesBusy, t);
  const [open, setOpen] = useState<number[]>(initialOpen);
  const toggleOwn = (id: number) => setOpen((o) => (o.includes(id) ? o.filter((x) => x !== id) : [...o, id]));
  // an id the library no longer holds is dropped, so a series added later under the same id stays closed
  useEffect(() => {
    if (library === null) return;
    setOpen((o) => {
      const kept = keepOpen(o, library.entries);

      return kept.length === o.length ? o : kept;
    });
  }, [library]);
  const shownOpen = library === null ? open : keepOpen(open, library.entries);
  // one polite region for the list's moves, adds and removals; a repeated text is
  // a change to the region only when it differs, so every announcement alternates a no-break space
  const [announcement, setAnnouncement] = useState({ text: '', n: 0 });
  const announce = (text: string) => setAnnouncement((a) => ({ text, n: a.n + 1 }));
  // a strip going away takes its focused button with it: focus goes to the file bar's Reload
  const reload = useRef<HTMLButtonElement>(null);
  const strip = library !== null && (library.notice !== null || library.error !== null);
  const hadStrip = useRef(false);
  useEffect(() => {
    if (hadStrip.current && !strip && (document.activeElement === document.body || document.activeElement === null)) {
      reload.current?.focus();
    }
    hadStrip.current = strip;
  }, [strip]);

  return (
    <>
      <LibraryBar
        library={library}
        reading={library === null && failure === null}
        running={state.running}
        error={error}
        errorCount={errorCount}
        nav={nav}
        onReload={onReload}
        settingsOpen={settingsOpen}
        settingsRef={settingsRef}
        reloadRef={reload}
        onOpenSettings={onOpenSettings}
        yamlOpen={yamlOpen}
        onToggleYaml={onToggleYaml}
        yamlRef={yamlRef}
      />

      <main className="workspace">
        <div className="sr-only" aria-live="polite">
          {announcement.n % 2 === 1 ? `${announcement.text}\u00a0` : announcement.text}
        </div>
        {library !== null ? (
          <LibraryList
            library={library}
            keys={keys}
            running={startLocked(updateStart, state.running)}
            run={run}
            writes={writes}
            files={files}
            open={shownOpen}
            onToggle={toggleOwn}
            writing={writing}
            onReload={onReload}
            onDismiss={onDismiss}
            onOpenFile={onOpenFile}
            onError={onError}
            onAnnounce={announce}
            onRetry={retry}
            retryWhy={retryWhy}
          />
        ) : (
          <section className="panel empty-state">
            {failure !== null ? (
              <p className="error-text" role="alert">
                {t('app.readFailed', { error: failure })}
              </p>
            ) : (
              <p className="muted">
                <Spinner /> {t('app.starting')}
              </p>
            )}
          </section>
        )}

        <aside className="side" aria-label={t('library.side.label')}>
          <div className="tabs" role="tablist" aria-label={t('app.tabs.label')}>
            <SideTabButton
              id="defaults"
              tab={tab}
              onSelect={setTab}
              icon={<SlidersIcon size={15} />}
              label={t('library.side.defaults')}
            />
            <SideTabButton
              id="activity"
              tab={tab}
              onSelect={setTab}
              icon={<ActivityIcon size={15} />}
              label={t('app.tabs.activity')}
              badge={<LibraryBadge library={state} />}
            />
          </div>
          {SIDE_TABS.map((id) => (
            <div
              key={id}
              className="side-body"
              role="tabpanel"
              id={`library-panel-${id}`}
              aria-labelledby={`library-tab-${id}`}
              tabIndex={0}
              hidden={tab !== id}
            >
              {id === 'activity' ? (
                <LibraryActivity
                  run={run}
                  entries={library?.entries ?? []}
                  start={updateStart}
                  onOpenFolder={onOpenFolder}
                  onRetry={retry}
                  retryWhy={retryWhy}
                />
              ) : (
                library !== null && (
                  <LibraryDefaults
                    library={library}
                    keys={keys}
                    updating={state.running}
                    writing={writing}
                    writes={writes}
                    onError={onError}
                  />
                )
              )}
            </div>
          ))}
          {library !== null && (
            <LibraryDock
              library={library}
              running={state.running}
              run={run}
              start={updateStart}
              seriesBusy={seriesBusy}
              onUpdate={onUpdate}
              onCancel={onCancel}
            />
          )}
        </aside>
      </main>
    </>
  );
}

interface SideTabProps {
  id: SideTab;
  tab: SideTab;
  onSelect: (tab: SideTab) => void;
  icon: ReactNode;
  label: string;
  badge?: ReactNode;
}

function SideTabButton({ id, tab, onSelect, icon, label, badge }: SideTabProps) {
  const on = id === tab;
  const onKeyDown = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    e.preventDefault();
    const next = SIDE_TABS.find((s) => s !== id)!;
    onSelect(next);
    document.getElementById(`library-tab-${next}`)?.focus();
  };

  return (
    <button
      type="button"
      role="tab"
      id={`library-tab-${id}`}
      aria-selected={on}
      aria-controls={`library-panel-${id}`}
      tabIndex={on ? 0 : -1}
      className={`tab${on ? ' on' : ''}`}
      onClick={() => onSelect(id)}
      onKeyDown={onKeyDown}
    >
      {icon}
      {label}
      {badge}
    </button>
  );
}
