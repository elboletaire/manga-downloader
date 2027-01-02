// The one module the UI talks to the backend through. createWailsApi wraps the
// Wails 3 bindings and runtime; createMockApi (mock.ts) stands in for them in a
// plain browser, so the UI can be worked on without the Go app.

import { Clipboard, Events } from '@wailsio/runtime';
import * as app from '../bindings/github.com/elboletaire/manga-downloader/gui/app';
import type { LangPref } from './i18n';
import type { Chapter, HistoryItem, Library, LibraryFiles, LibraryKey, LibraryRun, LogLine, Options, State } from './types';

export type Unsubscribe = () => void;

export interface Api {
  // Snapshots, for the first render. The events below keep them current.
  state(): Promise<State>;
  chapters(): Promise<Chapter[]>;
  selection(): Promise<number[]>;
  log(): Promise<LogLine[]>;

  // Actions. A rejected promise carries the reason as a string (or Error).
  /** Empties the log the window shows; a running download goes on logging after it */
  clearLog(): Promise<void>;
  load(url: string): Promise<void>;
  /** Forgets the loaded series (URL, chapters, selection, load error); refused while one loads or a download runs */
  clear(): Promise<void>;
  setSelected(index: number, on: boolean): Promise<void>;
  /** Selects or deselects every index at once; rejects, changing nothing, if one is out of range */
  setSelectedMany(indices: number[], on: boolean): Promise<void>;
  setAll(on: boolean): Promise<void>;
  /** Selects the chapters in the range text; resolves with how many matched */
  selectRange(text: string): Promise<number>;
  setOptions(options: Options): Promise<void>;
  /** setOptions and then load(url), in one step: the options a selector picked are never seen unapplied */
  setOptionsAndLoad(options: Options, url: string): Promise<void>;
  /** Sets the Volumes box ("1-7/8-16", "" for the site's own); rejects a value that doesn't parse */
  setVolumes(text: string): Promise<void>;
  /** Asks for the output folder with the picker titled title; "" when cancelled */
  chooseFolder(title: string): Promise<string>;
  openFolder(): Promise<void>;
  /** Opens the share sheet with the last run's saved files; a phone only. Rejects when none is still on disk */
  shareLast(): Promise<void>;
  /** Opens the share sheet with one row's file (Job.file), for Books among the targets; iOS only */
  addToBooks(name: string): Promise<void>;
  /** Opens the Files app at the downloads folder (the series folder with Series folders on); a phone only */
  openInFiles(): Promise<void>;
  /** Takes the link a phone shared and clears it; "" when none waits, so the window loads it once */
  takeSharedURL(): Promise<string>;
  /** The phone's keep-alive notification text: running with no count, progress with {{done}} and {{total}} */
  setKeepAliveText(running: string, progress: string): Promise<void>;
  /** Opens the URL in the system's browser, never in the window */
  openURL(url: string): void;
  /** Opens the bug form prefilled with the link and the log's end; library picks the library update's log */
  reportProblem(link: string, library: boolean): void;
  /** Opens the New site request form with the series link filled in */
  reportSite(link: string): void;
  /** The clipboard's text, for the Paste button; rejects when the runtime isn't there */
  readClipboard(): Promise<string>;
  start(): Promise<void>;
  cancel(): Promise<void>;
  /** Downloads and runs the installer, then quits; rejects with the reason (also logged) when it can't */
  update(): Promise<void>;
  /** Brings the browser window to the front again */
  showBrowser(): Promise<void>;
  /** Hides browserAlert; the window and the load waiting for it go on */
  dismissBrowserAlert(): Promise<void>;
  /** Saves the window's language; '' follows the system. Takes effect at once in the window. */
  setUILanguage(pref: LangPref): Promise<void>;
  /** Gives the backend the system's raw locale for the update check; the first report starts it */
  setSystemLocale(locale: string): Promise<void>;
  setCheckUpdates(on: boolean): Promise<void>;
  /** The window came back to the front; a phone whose last update check is a day old checks again */
  resumed(): Promise<void>;
  /** Saves whether the window shows the simple view while nothing is loaded; a load started keeps the full one */
  setSimpleStart(on: boolean): Promise<void>;
  /** The series loaded before, newest first (history.json), for the URL box's drop-down */
  history(): Promise<HistoryItem[]>;
  removeHistory(url: string): Promise<void>;
  /** Deletes history.json */
  clearHistory(): Promise<void>;
  /** Saves whether a fresh launch opens on the Library; on, it turns the simple view off */
  setStartOnLibrary(on: boolean): Promise<void>;

  // The library, read side: the file and its entries, as the backend reads them
  library(): Promise<Library>;
  libraryRun(): Promise<LibraryRun>;
  libraryKeys(): Promise<LibraryKey[]>;
  /** Reads the file and the cache again, whether or not the file changed */
  reloadLibrary(): Promise<Library>;
  /** Looks at the file and the cache, reading the file again only when it changed on disk */
  checkLibrary(): Promise<Library>;
  dismissLibraryNotice(): Promise<void>;
  /** Opens series.yaml in the system's handler for it */
  openLibraryFile(): Promise<void>;
  /** Opens the folder the file's defaults write to */
  openLibraryFolder(): Promise<void>;
  /** The files in the series' folder, newest first; a folder that isn't there yet lists none. Allowed during an update */
  libraryFiles(id: number): Promise<LibraryFiles>;
  /** Opens the series' folder; refused when it has none (series folders off, or never downloaded) */
  openLibrarySeriesFolder(id: number): Promise<void>;
  /** Updates the series whose id is in ids (every one when empty), one after another, in the background. attended is for a retry: a person can then pass a check in the browser window */
  updateLibrary(ids: number[], attended: boolean): Promise<void>;
  /** Stops the update from starting its next series; the chapters already downloading finish */
  cancelLibrary(): Promise<void>;
  /** The log of the last update, apart from the window's */
  libraryLog(): Promise<LogLine[]>;

  // The library, write side: each change is saved at once and returns the library as it now stands
  /** Adds url as the last series. A URL the library already has for the same language is refused. */
  addLibraryEntry(url: string): Promise<Library>;
  /** Adds the series the Series screen has loaded, with its filters, without a probe */
  addLoadedToLibrary(): Promise<Library>;
  /** Sets the URL of a series; an empty URL removes it */
  setLibraryEntryURL(id: number, url: string): Promise<Library>;
  removeLibraryEntry(id: number): Promise<Library>;
  /** Moves a series so that it ends at position to, a 0-based index */
  moveLibraryEntry(id: number, to: number): Promise<Library>;
  /** Sets a default; a value that is the setting's built-in default clears it, except output-dir */
  setLibraryDefault(key: string, value: string): Promise<Library>;
  clearLibraryDefault(key: string): Promise<Library>;
  setLibraryOption(id: number, key: string, value: string): Promise<Library>;
  clearLibraryOption(id: number, key: string): Promise<Library>;
  /** Clears the series' own settings the window has a control for; the settings it has none for stay */
  clearLibraryOptions(id: number): Promise<Library>;
  /** Picks the defaults' output folder with the native picker; a cancelled picker changes nothing */
  chooseLibraryFolder(title: string): Promise<Library>;

  // Pushes. Each returns a function that stops the callback.
  onState(cb: (s: State) => void): Unsubscribe;
  onChapters(cb: (c: Chapter[]) => void): Unsubscribe;
  onSelection(cb: (indices: number[]) => void): Unsubscribe;
  onLog(cb: (lines: LogLine[]) => void): Unsubscribe;
  onLibrary(cb: (l: Library) => void): Unsubscribe;
  onLibraryRun(cb: (r: LibraryRun) => void): Unsubscribe;
  onLibraryLog(cb: (lines: LogLine[]) => void): Unsubscribe;
}

/** Events are registered once each; callbacks are fanned out from a set */
function fanOut<T>(event: string): { subscribe(cb: (v: T) => void): Unsubscribe } {
  const callbacks = new Set<(v: T) => void>();
  let registered = false;

  return {
    subscribe(cb) {
      callbacks.add(cb);
      if (!registered) {
        registered = true;
        Events.On(event, (ev) => {
          for (const fn of callbacks) {
            fn(ev.data as T);
          }
        });
      }

      return () => {
        callbacks.delete(cb);
      };
    },
  };
}

function isMessage(v: unknown): v is { key: string; text: string } {
  return (
    typeof v === 'object' &&
    v !== null &&
    typeof (v as { key?: unknown }).key === 'string' &&
    typeof (v as { text?: unknown }).text === 'string'
  );
}

/**
 * The reason a bound call rejects with: the Message's JSON when Go sent one
 * (format.ts parses it), else the plain message.
 */
export function rejectionOf(err: unknown): string {
  const cause = typeof err === 'object' && err !== null ? (err as { cause?: unknown }).cause : undefined;
  if (isMessage(cause)) {
    return JSON.stringify(cause);
  }
  if (typeof err === 'object' && err !== null && 'message' in err) {
    return String(err.message);
  }

  return String(err);
}

/** Runs a bound call and rejects with rejectionOf's reason instead of an Error */
export async function call<T>(pending: PromiseLike<T>): Promise<T> {
  try {
    return await pending;
  } catch (err) {
    throw rejectionOf(err);
  }
}

export function createWailsApi(): Api {
  const state = fanOut<State>('state');
  const chapters = fanOut<Chapter[]>('chapters');
  const selection = fanOut<number[]>('selection');
  const log = fanOut<LogLine[]>('log');
  const library = fanOut<Library>('library');
  const libraryRun = fanOut<LibraryRun>('libraryRun');
  const libraryLogs = fanOut<LogLine[]>('libraryLog');

  return {
    // The bindings' types are structurally the same as ours; the cast only
    // narrows the string-typed enums the Go side fills in.
    state: () => call(app.State() as unknown as Promise<State>),
    chapters: () => call(app.Chapters() as unknown as Promise<Chapter[]>),
    // a nil Go slice arrives as null; the window expects an array
    selection: async () => (await call(app.Selection())) ?? [],
    log: () => call(app.Log() as unknown as Promise<LogLine[]>),

    clearLog: () => call(app.ClearLog()),
    load: (url) => call(app.Load(url)),
    clear: () => call(app.Clear()),
    setSelected: (index, on) => call(app.SetSelected(index, on)),
    setSelectedMany: (indices, on) => call(app.SetSelectedMany(indices, on)),
    setAll: (on) => call(app.SetAll(on)),
    selectRange: (text) => call(app.SelectRange(text)),
    setOptions: (options) =>
      call(app.SetOptions(options as unknown as Parameters<typeof app.SetOptions>[0])),
    setOptionsAndLoad: (options, url) =>
      call(app.SetOptionsAndLoad(options as unknown as Parameters<typeof app.SetOptionsAndLoad>[0], url)),
    setVolumes: (text) => call(app.SetVolumes(text)),
    chooseFolder: (title) => call(app.ChooseFolder(title)),
    openFolder: () => call(app.OpenFolder()),
    shareLast: () => call(app.ShareLast()),
    addToBooks: (name) => call(app.AddToBooks(name)),
    openInFiles: () => call(app.OpenInFiles()),
    takeSharedURL: () => call(app.TakeSharedURL()),
    setKeepAliveText: (running, progress) => call(app.SetKeepAliveText(running, progress)),
    // the backend opens it: the JS runtime's browser call can't reach a phone's opener
    openURL: (url) => {
      // every caller passes a fixed link, so a refusal here is a bug to log, not to show
      call(app.OpenURL(url)).catch((err: unknown) => console.error('could not open the URL:', err));
    },
    // the backend builds the form's link from its own log, which the window never sends back
    reportProblem: (link, library) => {
      call(app.ReportProblem(link, library)).catch((err: unknown) =>
        console.error('could not open the bug report:', err),
      );
    },
    reportSite: (link) => {
      call(app.ReportSite(link)).catch((err: unknown) =>
        console.error('could not open the site request:', err),
      );
    },
    // async, so a missing runtime rejects rather than throwing into the click
    readClipboard: async () => Clipboard.Text(),
    start: () => call(app.Start()),
    cancel: () => call(app.Cancel()),
    update: () => call(app.Update()),
    showBrowser: () => call(app.ShowBrowser()),
    dismissBrowserAlert: () => call(app.DismissBrowserAlert()),
    setUILanguage: (pref) => call(app.SetUILanguage(pref)),
    history: () => call(app.History() as unknown as Promise<HistoryItem[]>),
    removeHistory: (url) => call(app.RemoveHistory(url)),
    clearHistory: () => call(app.ClearHistory()),
    setSystemLocale: (locale) => call(app.SetSystemLocale(locale)),
    setCheckUpdates: (on) => call(app.SetCheckUpdates(on)),
    resumed: () => call(app.Resumed()),
    setSimpleStart: (on) => call(app.SetSimpleStart(on)),
    setStartOnLibrary: (on) => call(app.SetStartOnLibrary(on)),

    library: () => call(app.Library() as unknown as Promise<Library>),
    libraryRun: () => call(app.LibraryRun() as unknown as Promise<LibraryRun>),
    libraryKeys: () => call(app.LibraryKeys() as unknown as Promise<LibraryKey[]>),
    reloadLibrary: () => call(app.ReloadLibrary() as unknown as Promise<Library>),
    checkLibrary: () => call(app.CheckLibrary() as unknown as Promise<Library>),
    dismissLibraryNotice: () => call(app.DismissLibraryNotice()),
    openLibraryFile: () => call(app.OpenLibraryFile()),
    openLibraryFolder: () => call(app.OpenLibraryFolder()),
    libraryFiles: (id) => call(app.LibraryFiles(id) as unknown as Promise<LibraryFiles>),
    openLibrarySeriesFolder: (id) => call(app.OpenLibrarySeriesFolder(id)),
    updateLibrary: (ids, attended) => call(app.UpdateLibrary(ids, attended)),
    cancelLibrary: () => call(app.CancelLibrary()),
    libraryLog: () => call(app.LibraryLog() as unknown as Promise<LogLine[]>),

    addLibraryEntry: (url) => call(app.AddLibraryEntry(url) as unknown as Promise<Library>),
    addLoadedToLibrary: () => call(app.AddLoadedToLibrary() as unknown as Promise<Library>),
    setLibraryEntryURL: (id, url) => call(app.SetLibraryEntryURL(id, url) as unknown as Promise<Library>),
    removeLibraryEntry: (id) => call(app.RemoveLibraryEntry(id) as unknown as Promise<Library>),
    moveLibraryEntry: (id, to) => call(app.MoveLibraryEntry(id, to) as unknown as Promise<Library>),
    setLibraryDefault: (key, value) => call(app.SetLibraryDefault(key, value) as unknown as Promise<Library>),
    clearLibraryDefault: (key) => call(app.ClearLibraryDefault(key) as unknown as Promise<Library>),
    setLibraryOption: (id, key, value) => call(app.SetLibraryOption(id, key, value) as unknown as Promise<Library>),
    clearLibraryOption: (id, key) => call(app.ClearLibraryOption(id, key) as unknown as Promise<Library>),
    clearLibraryOptions: (id) => call(app.ClearLibraryOptions(id) as unknown as Promise<Library>),
    chooseLibraryFolder: (title) => call(app.ChooseLibraryFolder(title) as unknown as Promise<Library>),

    onState: (cb) => state.subscribe(cb),
    onChapters: (cb) => chapters.subscribe(cb),
    onSelection: (cb) => selection.subscribe(cb),
    onLog: (cb) => log.subscribe(cb),
    onLibrary: (cb) => library.subscribe(cb),
    onLibraryRun: (cb) => libraryRun.subscribe(cb),
    onLibraryLog: (cb) => libraryLogs.subscribe(cb),
  };
}
