// The window. Three bands, top to bottom, following the job's own order:
//
//   source bar  what to fetch (URL, language and scanlator filters)
//   workspace   the chapter list | a side panel with Options and Activity,
//               and the Download action pinned under both tabs
//   status bar  the latest log line (the full log opens as a drawer), version

import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { ActivityPanel } from './ActivityPanel';
import type { Api } from './api';
import { BrowserAlert } from './BrowserAlert';
import { ChapterPanel } from './ChapterPanel';
import { DownloadDock } from './DownloadDock';
import { glideMs, measure, play, prefersReducedMotion, stop, type Box, type FlipMode } from './flip';
import { errorMessage } from './format';
import { say } from './i18n';
import { ActivityIcon, AlertIcon, LibraryIcon, SlidersIcon, Spinner } from './icons';
import { useI18n } from './i18n/react';
import { Mascot } from './Mascot';
import { logShown, LogDrawer, StatusBar } from './LogPanel';
import { LibraryView } from './LibraryView';
import { askStart, pushedStart, refusedStart, sentStart, type UpdateStart } from './LibraryDock';
import { YamlDrawer } from './YamlDrawer';
import { createOptionsWriter } from './optionsWriter';
import { OptionsPanel } from './OptionsPanel';
import { isMobile, platformOf } from './platform';
import {
  addToBooks,
  BOOKS_IDLE,
  openInFiles,
  SHARE_IDLE,
  shareLast,
  type BooksControl,
  type ShareControl,
} from './share';
import { SettingsDialog } from './SettingsDialog';
import { Sheet } from './Sheet';
import { useBackClosesSheet } from './sheetHistory';
import { nextShared, SourceBar, type SharedLink } from './SourceBar';
import { phonePanelProps, useTablet } from './tablet';
import { isMac, shouldToggleSettings } from './settingsShortcut';
import { bootView, hasWork, nextView, type View } from './startView';
import { isBusy, tally } from './run';
import type { Options, State } from './types';
import { useLibrary } from './useLibrary';
import { useWindow } from './useWindow';
import { focusView, ViewSwitch, type Section } from './ViewSwitch';

type Tab = 'options' | 'activity';

// how each shared element glides from the simple view (see flip.ts)
const FLIP_MODES: Record<string, FlipMode> = { mascot: 'scale', wordmark: 'scale', form: 'width', settings: 'move' };

export function App({ api, initial }: { api: Api; initial?: State }) {
  const { t } = useI18n();
  const { state, chapters, selected, log, failure } = useWindow(api, initial);
  // a phone has no Library and no side panel: Options opens as a sheet, and Activity takes the chapters' place
  const mobile = state !== null && isMobile(state);
  const tablet = useTablet();
  const [tab, setTab] = useState<Tab>('options');
  const [logOpen, setLogOpen] = useState(false);
  const [optionsOpen, setOptionsOpen] = useState(false);
  // the library file's YAML drawer. ?yaml opens it at start in dev and VITE_MOCK builds (the screenshots need no click);
  // it's read here, not in the mock's setup, because the mock's setup never reaches the window
  const [yamlOpen, setYamlOpen] = useState(
    () =>
      (import.meta.env.DEV || import.meta.env.VITE_MOCK === '1') &&
      typeof window !== 'undefined' &&
      new URLSearchParams(window.location.search).has('yaml'),
  );
  const yamlButton = useRef<HTMLButtonElement>(null);
  const [loadRefusal, setLoadRefusal] = useState('');
  const [actionError, setActionError] = useState('');
  const [shareStatus, setShareStatus] = useState(SHARE_IDLE);
  const sharing = useRef(false);
  const [filesStatus, setFilesStatus] = useState(SHARE_IDLE);
  const opening = useRef(false);
  // Held here, not in the rows: the virtual list unmounts them on scroll
  const [booksStatus, setBooksStatus] = useState(BOOKS_IDLE);
  const addingToBooks = useRef(false);
  const [optionError, setOptionError] = useState('');
  const [settingsOpen, setSettingsOpen] = useState(false);
  // each view has its own gear; the dialog hands focus back to the one showing
  const gear = useRef<HTMLButtonElement>(null);
  const libraryGear = useRef<HTMLButtonElement>(null);
  const wasSettingsOpen = useRef(false);
  // null until the first State, which picks the view the window opens on
  const [view, setView] = useState<View | null>(null);
  // the Series or the Library screen; session only, the Library opens while an update runs
  const [section, setSection] = useState<Section>('series');
  // Library mounts on its first opening and stays mounted after it
  const [libraryOpened, setLibraryOpened] = useState(false);
  const libraryMounted = libraryOpened || section === 'library';
  // bumped by each switch the user makes, so the new view's tab takes the focus
  const [focusRequest, setFocusRequest] = useState(0);
  const [libraryError, setLibraryError] = useState('');
  const [libraryErrorCount, setLibraryErrorCount] = useState(0);
  // an update's start, from its click until the library's push shows the run (see LibraryDock's UpdateStart)
  const [updateStart, setUpdateStart] = useState<UpdateStart>('idle');
  // set while a start's call is in flight, so a second click returns before the lock has rendered
  const starting = useRef(false);
  // a link a phone shared: the window takes it once, and the source bar loads it
  const [incoming, setIncoming] = useState<SharedLink>();
  // keyed on the share count, not on sharedPending: a second share can arrive before a push shows the first as taken
  const sharedPending = state?.sharedPending ?? false;
  const sharedSeq = state?.sharedSeq ?? 0;
  useEffect(() => {
    if (!sharedPending) return;
    // no cleanup: the take is once-only, so a second run (StrictMode, a repeat push) gets "" and changes nothing
    api.takeSharedURL().then(
      (url) => {
        if (url === '') return;
        setIncoming((prev) => nextShared(prev, url));
        setOptionsOpen(false);
        setSettingsOpen(false);
        setLogOpen(false);
        setSection('series');
        setTab('options');
      },
      () => undefined,
    );
  }, [sharedSeq, api]);
  // a phone that comes back to the front checks for an update again once its last check is a day old (Resumed)
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === 'visible') api.resumed().catch(() => undefined);
    };
    document.addEventListener('visibilitychange', onVisible);
    return () => document.removeEventListener('visibilitychange', onVisible);
  }, [api]);
  // iOS scrolls the document and slides the page under the status bar when the keyboard opens:
  // the page is sized to the visible viewport instead, and the scroll is pinned at the top
  const ios = state !== null && platformOf(state) === 'ios';
  useEffect(() => {
    const vv = window.visualViewport;
    if (!ios || !vv) return;
    const reset = () => {
      document.documentElement.style.height = '';
      document.documentElement.removeAttribute('data-keyboard');
    };
    const fit = () => {
      // a pinch-zoomed page has to stay pannable
      if (Math.abs(vv.scale - 1) > 0.01) {
        reset();
        return;
      }
      document.documentElement.style.height = `${vv.height}px`;
      document.documentElement.toggleAttribute('data-keyboard', window.innerHeight - vv.height > 150);
      window.scrollTo(0, 0);
    };
    fit();
    vv.addEventListener('resize', fit);
    // revealing the focused field can scroll after the resize
    vv.addEventListener('scroll', fit);
    return () => {
      vv.removeEventListener('resize', fit);
      vv.removeEventListener('scroll', fit);
      reset();
    };
  }, [ios]);
  // a push may show the run, which keeps the button locked on its own (see startLocked)
  useEffect(() => {
    if (state !== null) setUpdateStart((start) => pushedStart(start, state.library.running));
  }, [state]);

  if (view === null && state !== null) {
    setView(bootView(state));
    // a run that is going on, or has ended in this session, opens the Library: its progress or its summary;
    // the startOnLibrary pref opens it on a fresh launch
    const onLibrary = !mobile && (state.library.running || state.library.finished || state.prefs.startOnLibrary);
    setSection(onLibrary ? 'library' : 'series');
    setLibraryOpened(onLibrary);
  }
  const switchTo = (next: Section) => {
    if (next === 'library') setLibraryOpened(true);
    else setYamlOpen(false);
    setSection(next);
    setFocusRequest((n) => n + 1);
  };
  useLayoutEffect(() => {
    if (focusRequest > 0) focusView(section);
  }, [focusRequest]);
  // the library is read while its view is open
  const library = useLibrary(api, section === 'library');
  // the rest of the window fades in while the shared elements glide (styles.css)
  const [revealing, setRevealing] = useState(false);
  const frame = useRef<HTMLDivElement>(null);
  const flipFrom = useRef<Map<string, Box> | null>(null);
  // options are written one at a time, each patch over the last set sent
  const [optionsWriter] = useState(() =>
    createOptionsWriter((options, load) =>
      load === undefined ? api.setOptions(options) : api.setOptionsAndLoad(options, load),
    ),
  );

  useEffect(() => {
    if (state !== null) {
      optionsWriter.pushed(state.options);
    }
  }, [state, optionsWriter]);

  // the shortcut toggles the settings; the browser alert and the update dialog share a backdrop class
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // holding the keys repeats the keydown; only the first one toggles
      if (e.repeat) return;
      if (!shouldToggleSettings(e, isMac(), document.querySelector('.browser-alert-backdrop') !== null)) {
        return;
      }
      e.preventDefault();
      setSettingsOpen((open) => !open);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  // on a phone each sheet takes a history entry, so Android's Back closes it (sheetHistory.ts)
  useBackClosesSheet(mobile && optionsOpen, () => setOptionsOpen(false));
  useBackClosesSheet(mobile && settingsOpen, () => setSettingsOpen(false));
  useBackClosesSheet(mobile && logOpen, () => setLogOpen(false));

  // the browser alert must not sit under the dialog's top layer, so it closes the dialog
  const browserAlert = state?.browserAlert ?? '';
  useEffect(() => {
    if (browserAlert !== '') setSettingsOpen(false);
  }, [browserAlert]);

  // the gear takes the focus back once the dialog has gone, unless the browser alert took it
  useEffect(() => {
    if (wasSettingsOpen.current && !settingsOpen && browserAlert === '') {
      (section === 'library' ? libraryGear : gear).current?.focus();
    }
    wasSettingsOpen.current = settingsOpen;
  }, [settingsOpen, browserAlert]);

  // a run that starts brings its progress into view, as does opening the
  // window on a run (or its outcome); the tab stays the user's to change
  const running = state?.running ?? false;
  const wasRunning = useRef<boolean | null>(null);
  useEffect(() => {
    if (state === null) {
      return;
    }
    const first = wasRunning.current === null;
    if ((running && !wasRunning.current) || (first && state.summary !== null)) {
      setTab('activity');
    }
    wasRunning.current = running;
  }, [running, state === null]);

  // the view follows the pref until a load starts; a switch to the full view glides, the
  // boxes are taken while it's still on screen, and back to the simple one is instant
  const started = useRef(false);
  useEffect(() => {
    if (state === null || view === null) return;
    if (hasWork(state)) started.current = true;
    const next = nextView(view, state, started.current);
    if (next === view) return;
    if (next === 'full') {
      const animate = frame.current !== null && !prefersReducedMotion();
      flipFrom.current = animate ? measure(frame.current!) : null;
      setRevealing(animate);
    } else {
      // a glide still running stops where it is, so the next one measures the simple view as it is
      flipFrom.current = null;
      setRevealing(false);
      if (frame.current !== null) stop(frame.current);
    }
    setView(next);
  }, [state, view]);

  // the full view is laid out but not painted yet: put the shared elements back, then let them glide
  useLayoutEffect(() => {
    const first = flipFrom.current;
    if (view !== 'full' || first === null || frame.current === null) return;
    flipFrom.current = null;
    play(frame.current, first, FLIP_MODES);
  }, [view]);
  useEffect(() => {
    if (!revealing) return;
    const done = setTimeout(() => setRevealing(false), glideMs() + 300);
    return () => clearTimeout(done);
  }, [revealing]);

  if (state === null || view === null) {
    return (
      <main className="boot">
        <Mascot expression="soft" size={48} />
        {failure !== null ? (
          <p className="error-text" role="alert">
            {t('app.readFailed', { error: errorMessage(failure, t) })}
          </p>
        ) : (
          <p className="muted">
            <Spinner /> {t('app.starting')}
          </p>
        )}
      </main>
    );
  }

  const busy = isBusy(state);

  const load = (target: string) => {
    setLoadRefusal('');
    setActionError('');
    setShareStatus(SHARE_IDLE);
    setFilesStatus(SHARE_IDLE);
    setBooksStatus(BOOKS_IDLE);
    api.load(target).catch((e) => setLoadRefusal(errorMessage(e, t)));
  };
  const clear = () => {
    setLoadRefusal('');
    setShareStatus(SHARE_IDLE);
    setFilesStatus(SHARE_IDLE);
    setBooksStatus(BOOKS_IDLE);
    api.clear().catch((e) => setLoadRefusal(errorMessage(e, t)));
  };
  const setOptions = (patch: Partial<Options>) => {
    setOptionError('');
    return optionsWriter.patch(patch).catch((e: unknown) => {
      setOptionError(errorMessage(e, t));
      throw e;
    });
  };
  // a filter picked from a selector applies at once: it's written with the
  // reload of the loaded series, so it's never shown as not applied
  const pickFilter = (patch: Partial<Options>) => {
    setOptionError('');
    return optionsWriter.patch(patch, state.url).catch((e: unknown) => {
      setOptionError(errorMessage(e, t));
    });
  };
  const counts = tally(state.jobs);
  const failed = state.summary && !state.running ? state.summary.failures.length : counts.failed;

  const simple = section === 'series' && view === 'simple';
  // the status bar and the drawer show the update's log in the Library view, the Series' log otherwise
  const shownLog = logShown(section, log, library.log);
  const nav = mobile ? undefined : <ViewSwitch section={section} library={state.library} onSelect={switchTo} />;
  // a library action's failure stays until the next one succeeds
  const libraryFailed = (text: string) => {
    setLibraryError(text);
    if (text !== '') setLibraryErrorCount((n) => n + 1);
  };
  const runLibrary = (action: () => Promise<unknown>) => {
    action().then(
      () => libraryFailed(''),
      (e: unknown) => libraryFailed(errorMessage(e, t)),
    );
  };
  // a click asks for the update once; the call's outcome and the library's pushes move it on (see UpdateStart).
  // A retry (ids, attended) starts the same way, so the dock's lock covers it too
  // resolves whether the run was started: a refused start says so here, not through the lock's state
  const startUpdate = (ids: number[] = [], attended = false): Promise<boolean> => {
    if (starting.current) return Promise.resolve(false);
    starting.current = true;
    setUpdateStart(askStart);
    return api.updateLibrary(ids, attended).then(
      () => {
        starting.current = false;
        setUpdateStart(sentStart);
        libraryFailed('');
        // the run is on the backend already: one read ends the lock, without waiting for a push
        api.state().then(
          (s) => setUpdateStart((start) => pushedStart(start, s.library.running)),
          () => undefined,
        );
        return true;
      },
      (e: unknown) => {
        starting.current = false;
        setUpdateStart(refusedStart);
        libraryFailed(errorMessage(e, t));
        return false;
      },
    );
  };

  const openFolder = () => {
    api.openFolder().catch((e) => setActionError(errorMessage(e, t)));
  };
  const share: ShareControl = { ...shareStatus, run: () => void shareLast(api, t, setShareStatus, sharing) };
  const books: BooksControl = {
    ...booksStatus,
    run: (file) => void addToBooks(api, file, t, setBooksStatus, addingToBooks),
  };
  const files: ShareControl = { ...filesStatus, run: () => void openInFiles(api, t, setFilesStatus, opening) };
  // a phone's dock is in view under both tabs, so it carries Open in Files and its refusal;
  // a tablet shows the summary beside the list, whose buttons are enough
  const dockFiles = mobile && !tablet;
  const chooseFolder = async () => {
    setOptionError('');
    await api.chooseFolder(t('options.folder.dialogTitle'));
  };
  const chapterPanel = (
    <ChapterPanel
      state={state}
      chapters={chapters}
      selected={selected}
      disabled={busy}
      onToggle={(index, on) => api.setSelected(index, on)}
      onToggleMany={(indices, on) => api.setSelectedMany(indices, on)}
      onSetAll={(on) => api.setAll(on)}
      onRange={(text) => api.selectRange(text)}
      onVolumes={(text) => api.setVolumes(text)}
      library={library.library}
      onAddToLibrary={() => library.addLoaded()}
      onReload={() => load(state.url)}
      onError={setActionError}
      log={log}
      onReport={(url, library) => api.reportProblem(url, library)}
      update={state.update}
      version={state.version}
      onUpdate={() => api.update()}
      onOpenURL={(url) => api.openURL(url)}
      siteUnknown={state.loadErrorMsg?.key === 'errors.siteUnknown'}
      onReportSite={(url) => api.reportSite(url)}
    />
  );
  const dock = (
    <DownloadDock
      state={state}
      error={actionError}
      chapters={chapters}
      selected={selected}
      onStart={() => {
        setActionError('');
        setShareStatus(SHARE_IDLE);
        setFilesStatus(SHARE_IDLE);
        setBooksStatus(BOOKS_IDLE);
        api.start().catch((e) => setActionError(errorMessage(e, t)));
      }}
      onCancel={() => {
        api.cancel().catch((e) => setActionError(errorMessage(e, t)));
      }}
      onOptions={mobile ? () => setOptionsOpen(true) : undefined}
      files={dockFiles ? files : undefined}
    />
  );
  // the activity tab's badge: a spinner while running, else the failures or the outcome
  const activityBadge = state.running ? (
    <span className="tab-badge live" aria-label={t('app.running')}>
      <Spinner size={11} />
    </span>
  ) : failed > 0 ? (
    <span className="tab-badge danger" aria-label={t('count.failed', { count: failed })}>
      {failed}
    </span>
  ) : state.summary ? (
    <span className="tab-badge success" aria-label={t('app.finished')} />
  ) : null;

  // the two views stay mounted, the hidden one with its state: the Series screen
  // keeps its typed URL, range and scroll; Library mounts on its first opening
  return (
    <div
      ref={frame}
      className={`app${simple ? ' simple' : ''}${revealing ? ' revealing' : ''}${mobile ? ' mobile' : ''}`}
    >
      <div className="view" hidden={section !== 'series'}>
      <SourceBar
        state={state}
        incoming={incoming}
        onLoad={load}
        readClipboard={() => api.readClipboard()}
        onClear={clear}
        onOptions={setOptions}
        onPick={pickFilter}
        onError={setOptionError}
        loadRefusal={loadRefusal}
        optionError={mobile && optionsOpen ? '' : optionError}
        onOpenSettings={() => setSettingsOpen(true)}
        settingsOpen={settingsOpen}
        loadHistory={() => api.history()}
        removeHistory={(url) => api.removeHistory(url)}
        clearHistory={() => api.clearHistory()}
        settingsRef={gear}
        simple={view === 'simple'}
        nav={nav}
        simpleActions={
          mobile ? undefined : (
            <button type="button" id="start-library" className="btn ghost" onClick={() => switchTo('library')}>
              <LibraryIcon size={15} />
              <span>
                {state.library.count > 0
                  ? t('app.startLibraryCount', { count: state.library.count })
                  : t('app.startLibrary')}
              </span>
            </button>
          )
        }
      />

      {view === 'full' && (
        <main className={`workspace${mobile ? ' mobile' : ''}`}>
          {mobile ? (
            <>
              {/* a phone has no side panel, so the 'options' tab stands for the chapters here (Options is a sheet) */}
              <div className="tabs" role="tablist" aria-label={t('app.tabs.label')}>
                <button
                  type="button"
                  role="tab"
                  id="tab-chapters"
                  aria-controls="panel-chapters"
                  aria-selected={tab === 'options'}
                  className={`tab${tab === 'options' ? ' on' : ''}`}
                  onClick={() => setTab('options')}
                >
                  {t('app.tabs.chapters')}
                </button>
                <TabButton id="activity" tab={tab} onSelect={setTab}>
                  <ActivityIcon size={15} /> {t('app.tabs.activity')}
                  {activityBadge}
                </TabButton>
              </div>
              {/* both stay mounted, so the list keeps its scroll and folds while Activity shows */}
              <div
                className="mobile-panel"
                id="panel-chapters"
                {...phonePanelProps(tablet, 'tab-chapters', tab !== 'options')}
                tabIndex={0}
              >
                {chapterPanel}
              </div>
              <section
                className="mobile-panel"
                id="panel-activity"
                {...phonePanelProps(tablet, 'tab-activity', tab !== 'activity')}
                tabIndex={0}
              >
                <ActivityPanel
                  state={state}
                  onOpenFolder={openFolder}
                  files={dockFiles ? { ...files, error: '' } : files}
                  share={share}
                  books={books}
                  log={log}
                  onReport={(url, library) => api.reportProblem(url, library)}
                  update={state.update}
                  version={state.version}
                  onUpdate={() => api.update()}
                  onOpenURL={(url) => api.openURL(url)}
                />
              </section>
              {dock}
            </>
          ) : (
            <>
              {chapterPanel}

              <aside className="side" aria-label={t('app.download')}>
                <div className="tabs" role="tablist" aria-label={t('app.tabs.label')}>
                  <TabButton id="options" tab={tab} onSelect={setTab}>
                    <SlidersIcon size={15} /> {t('app.tabs.options')}
                  </TabButton>
                  <TabButton id="activity" tab={tab} onSelect={setTab}>
                    <ActivityIcon size={15} /> {t('app.tabs.activity')}
                    {activityBadge}
                  </TabButton>
                </div>

                {/* both panels stay mounted, so each tab's aria-controls has a target */}
                <div
                  className="side-body"
                  role="tabpanel"
                  id="panel-options"
                  aria-labelledby="tab-options"
                  tabIndex={0}
                  hidden={tab !== 'options'}
                >
                  <OptionsPanel
                    state={state}
                    onOptions={setOptions}
                    onChooseFolder={chooseFolder}
                    onError={setOptionError}
                  />
                </div>
                <div
                  className="side-body"
                  role="tabpanel"
                  id="panel-activity"
                  aria-labelledby="tab-activity"
                  tabIndex={0}
                  hidden={tab !== 'activity'}
                >
                  <ActivityPanel
                    state={state}
                    onOpenFolder={openFolder}
                    log={log}
                    onReport={(url, library) => api.reportProblem(url, library)}
                    update={state.update}
                    version={state.version}
                    onUpdate={() => api.update()}
                    onOpenURL={(url) => api.openURL(url)}
                  />
                </div>

                {dock}
              </aside>
            </>
          )}
        </main>
      )}
      </div>

      {mobile && optionsOpen && (
        <Sheet
          title={t('app.tabs.options')}
          onClose={() => setOptionsOpen(false)}
          // the source bar's banner is under this sheet, so a refused write shows here
          banner={
            optionError !== '' && (
              <div className="banner danger" role="alert">
                <AlertIcon />
                <span>{optionError}</span>
              </div>
            )
          }
        >
          <OptionsPanel state={state} onOptions={setOptions} onChooseFolder={chooseFolder} onError={setOptionError} />
        </Sheet>
      )}

      {libraryMounted && (
        <div className="view" hidden={section !== 'library'}>
          <LibraryView
            library={library.library}
            failure={library.failure}
            state={state.library}
            error={libraryError}
            errorCount={libraryErrorCount}
            nav={nav}
            settingsOpen={settingsOpen}
            settingsRef={libraryGear}
            onOpenSettings={() => setSettingsOpen(true)}
            onReload={() => runLibrary(library.reload)}
            onDismiss={() => runLibrary(library.dismissNotice)}
            onOpenFile={() => runLibrary(() => api.openLibraryFile())}
            writes={library}
            files={api}
            writing={library.writing}
            keys={library.keys}
            seriesBusy={state.running || state.loading}
            run={library.run}
            onUpdate={() => startUpdate()}
            onCancel={() => runLibrary(() => api.cancelLibrary())}
            onRetry={(ids) => startUpdate(ids, true)}
            onOpenFolder={() => runLibrary(() => api.openLibraryFolder())}
            updateStart={updateStart}
            onError={libraryFailed}
            yamlOpen={yamlOpen}
            onToggleYaml={() => {
              setLogOpen(false);
              setYamlOpen((o) => !o);
            }}
            yamlRef={yamlButton}
          />
        </div>
      )}

      {settingsOpen && (
        <SettingsDialog
          state={state}
          onClose={() => setSettingsOpen(false)}
          onCheckUpdates={(on) => {
            api.setCheckUpdates(on).catch((e: unknown) => setOptionError(errorMessage(e, t)));
          }}
          onSimpleStart={(on) => {
            api.setSimpleStart(on).catch((e: unknown) => setOptionError(errorMessage(e, t)));
          }}
          onStartOnLibrary={(on) => {
            api.setStartOnLibrary(on).catch((e: unknown) => setOptionError(errorMessage(e, t)));
          }}
          onOpenURL={(url) => api.openURL(url)}
          onError={setOptionError}
          log={shownLog}
          library={section === 'library'}
          onReport={(url, library) => api.reportProblem(url, library)}
          update={state.update}
          onUpdate={() => api.update()}
        />
      )}
      {logOpen && (
        <LogDrawer
          key={section}
          log={shownLog}
          sheet={mobile}
          onClose={() => setLogOpen(false)}
          onClear={
            section === 'series'
              ? () => {
                  api.clearLog().catch(() => undefined);
                }
              : undefined
          }
        />
      )}
      {yamlOpen && section === 'library' && library.library !== null && (
        <YamlDrawer
          path={library.library.path}
          text={library.library.text}
          onClose={() => {
            setYamlOpen(false);
            yamlButton.current?.focus();
          }}
          onOpenFile={() => runLibrary(() => api.openLibraryFile())}
        />
      )}
      {state.browserAlert !== '' && !mobile && (
        <BrowserAlert
          message={say(t, state.browserAlertMsg, state.browserAlert)}
          onShow={() => {
            api.showBrowser().catch(() => undefined);
          }}
          onDismiss={() => {
            api.dismissBrowserAlert().catch(() => undefined);
          }}
        />
      )}
      <StatusBar
        log={shownLog}
        version={state.version}
        releaseURL={state.releaseURL}
        update={state.update}
        open={logOpen}
        onToggle={() => {
          setLogOpen((o) => !o);
          setYamlOpen(false);
        }}
        onOpenURL={(url) => api.openURL(url)}
        onUpdate={() => api.update()}
      />
    </div>
  );
}

function TabButton({
  id,
  tab,
  onSelect,
  children,
}: {
  id: Tab;
  tab: Tab;
  onSelect: (t: Tab) => void;
  children: React.ReactNode;
}) {
  const on = id === tab;
  return (
    <button
      type="button"
      role="tab"
      id={`tab-${id}`}
      aria-selected={on}
      aria-controls={`panel-${id}`}
      tabIndex={on ? 0 : -1}
      className={`tab${on ? ' on' : ''}`}
      onClick={() => onSelect(id)}
      onKeyDown={(e) => {
        if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
          e.preventDefault();
          const next: Tab = id === 'options' ? 'activity' : 'options';
          onSelect(next);
          document.getElementById(`tab-${next}`)?.focus();
        }
      }}
    >
      {children}
    </button>
  );
}
