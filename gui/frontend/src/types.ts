// Types of the data the Go App sends to the window. They mirror the JSON of
// the DTOs in gui/app.go and gui/store.go; keep the two in step.

import type { LangPref } from './i18n';

export type JobState = 'fetching' | 'downloading' | 'archiving' | 'done' | 'failed' | 'skipped';

export type LogLevel = 'info' | 'warn' | 'error';

/** The platform the app runs on: the desktop, or a phone (see platform.ts) */
export type Platform = 'desktop' | 'android' | 'ios';

/** How the chapters are packed: one file each, one per chapter with its parts merged, one per volume, or one for everything */
export type PackAs = 'chapters' | 'parts' | 'volumes' | 'bundle';

export interface Options {
  outputDir: string;
  format: 'cbz' | 'cbr' | 'raw' | 'epub' | 'pdf';
  /** The way an EPUB's or PDF's pages turn: manga reads right to left. Only EPUB and PDF outputs read it */
  readingDirection: 'rtl' | 'ltr';
  packAs: PackAs;
  language: string;
  scanlator: string;
  /** Comma-separated: a list of "avif", "webp" and "svg", or "none". See convertImages.ts. */
  convertImages: string;
  /** The quality (1-100) pages re-encoded to JPEG are written at, by convertImages and compress */
  jpegQuality: number;
  /** Chapters downloaded at once, 1-5 (the CLI's --concurrency) */
  concurrency: number;
  /** Pages of a chapter downloaded at once, 1-10 (the CLI's --concurrency-pages) */
  concurrencyPages: number;
  /** Retries for a failed page download, 0-3 (the CLI's --retry; 0 disables retrying) */
  retry: number;
  /** Re-encodes PNG pages to JPEG when that's smaller */
  compress: boolean;
  skipPages: string;
  /** Saves each series into a folder named after it inside the output folder */
  seriesFolder: boolean;
  /** Leaves out the chapters, volumes and bundles whose file is already in the folder */
  skipExisting: boolean;
  filenameTemplate: string;
  browserVisible: boolean;
}

export interface Run {
  chapters: number;
  bundle: boolean;
  /** The run packs one file per volume */
  volumes: boolean;
  /** How many progress rows the run ends up with: chapters, volumes plus the chapters outside them, or 1 bundle */
  rows: number;
}

/** A text the Go side sent with its key and args: translated by say() (see i18n), its text in English */
export interface Message {
  key: string;
  args?: Record<string, unknown>;
  text: string;
}

export interface Job {
  title: string;
  /** The title as a message, when the GUI wrote it (a bundle's or a volume's) */
  titleMsg?: Message;
  /** The release's language and group (" [en] [Alpha]"), shown apart from the title; empty when none */
  tags: string;
  number: number;
  /** Each page's download and archive steps are counted (core's DownloadWeight and ArchiveWeight, 4 + 1); a volume's row is a fixed scale instead */
  total: number;
  done: number;
  state: JobState;
  reason: string;
  reasonMsg?: Message;
  /** The bundle's or volume's current phase; empty for single chapters */
  status: string;
  statusMsg?: Message;
  /** The row of a volume rather than a chapter */
  volume: boolean;
  /** The row's file in summary.dir, saved or already there, once the run ended (phones) */
  file?: string;
  /** iOS: an EPUB or PDF the row's button can offer to Books */
  books?: boolean;
}

/** A line of the run's failures: what failed, and why */
export interface Failure {
  /** The release or volume the line is about; "" when it names none */
  label: string;
  /** The reason in English, shown when the window has no message for it */
  reason: string;
  /** The reason as the window words it, when it has window words of its own */
  reasonMsg?: Message;
}

export interface Summary {
  dir: string;
  cancelled: boolean;
  saved: number;
  /** Volume files written */
  volumes: number;
  /** Those files are chapters with their parts merged */
  parts: boolean;
  bundled: boolean;
  bundle: string;
  skipped: number;
  /** Chapters left out because their file was already in the folder */
  existing: number;
  failures: Failure[];
  /** Set when a bundle couldn't be written */
  error: string;
  /** error as a message, when the window translates it */
  errorMsg?: Message;
}

/**
 * What a language or scanlator selector offers, for a series the site lists
 * them for. Values are what --language and --scanlator take.
 */
export interface FilterChoice {
  values: string[];
  /** The site also takes "all": every value, mixed */
  all: boolean;
  /** The value the loaded list shows; "" when the site shows no single one */
  selected: string;
}

/** The window's state, without the chapter list, selection and log */
export interface State {
  url: string;
  loading: boolean;
  loaded: boolean;
  loadError: string;
  /** loadError as a message, when the GUI wrote it */
  loadErrorMsg?: Message;
  /** The load failed because no grabber recognises the site: a report of it is a site request */
  siteUnknown: boolean;
  title: string;
  chapterCount: number;
  hasDuplicates: boolean;
  /** One number is listed more than once in a language, and the groups tell the copies apart */
  hasGroupDuplicates: boolean;
  /** The language or scanlator changed since the list was fetched */
  stale: boolean;
  /** The language the list was fetched with (what the filter applies to) */
  loadedLanguage: string;
  /** The scanlator the list was fetched with */
  loadedScanlator: string;
  selectedCount: number;
  running: boolean;
  cancelling: boolean;
  run: Run;
  jobs: Job[];
  summary: Summary | null;
  options: Options;
  volumes: Volumes;
  /** null when the site doesn't list languages (or nothing is identified yet) */
  languages: FilterChoice | null;
  /** null when the site doesn't list scanlation groups */
  scanlators: FilterChoice | null;
  /** The platform the app runs on */
  platform: Platform;
  version: string;
  /** The GitHub release of this build; "" for a dev build, which has none */
  releaseURL: string;
  /** null when there's no newer release (or the check hasn't found one) */
  update: Update | null;
  /** The loaded site opens the browser window by itself, whatever options.browserVisible says */
  browserVisibleAuto: boolean;
  /** What to tell the user while the browser window waits for them; "" when it isn't */
  browserAlert: string;
  /** browserAlert as a message */
  browserAlertMsg?: Message;
  /** The filename template a blank option stands for */
  filenameTemplateDefault: string;
  /** What is wrong with options.filenameTemplate; "" when nothing */
  filenameTemplateWarning: string;
  /** A phone whose last run saved files: shareLast can share them */
  canShare: boolean;
  /** A phone after any run, raw output included: openInFiles can open the downloads folder */
  canOpenFiles: boolean;
  /** A link a phone shared waits for the window (takeSharedURL) */
  sharedPending?: boolean;
  /** Counts the links shared so far: the window takes one each time it moves */
  sharedSeq?: number;
  prefs: Prefs;
  library: LibraryState;
}

/** App-only preferences: what the CLI has no flag for, so they aren't Options */
export interface Prefs {
  /** The window's language; '' follows the system. Go omits it when empty, so it can be absent */
  uiLanguage?: LangPref;
  /** Check GitHub for a newer release at startup */
  checkUpdates: boolean;
  /** Open on the simple view (logo and URL box) until a load starts */
  simpleStart: boolean;
  /** Open on the Library view on a fresh launch; on, the simple view is off */
  startOnLibrary: boolean;
}

/** The Volumes box, used when the options pack as volumes */
export interface Volumes {
  /** The volumes a run packs, as chapter ranges per volume ("1-7/8-16"); "" for the site's own */
  text: string;
  /** The site's volumes in the same syntax; "" when the site doesn't list them or chapter ranges can't group them as it does */
  site: string;
  /** How many volumes the site files chapters under, 0 when none does */
  listed: number;
}

/** A release newer than the running build, from the update check */
export interface Update {
  /** The newest release's tag, as GitHub names it */
  latest: string;
  /** The page the update is linked to: the latest release */
  url: string;
  /** Update() can install it: an installed copy, and its package and checksums on the release */
  oneClick: boolean;
  /** How a phone installs it: 'apk' (Android), 'sideload' (iOS, AltStore or SideStore) or 'pal' (iOS, AltStore PAL); '' on desktop */
  install: '' | 'apk' | 'sideload' | 'pal';
  /** The APK an Android phone opens to install it; '' when the release has none */
  download: string;
  /** Open the update prompt on load; only the mock sets it (the 12-update-prompt screenshot) */
  prompt?: boolean;
}

export interface Chapter {
  index: number;
  number: number;
  title: string;
  /** Only set when hasDuplicates: the copies of one number differ by language */
  language: string;
  /** Only set when hasGroupDuplicates: the scanlation group that made the release */
  group: string;
  /** The volume the site files it under; 0 when the site doesn't say */
  volume: number;
  /** The listing marks it locked: it can't be selected, so no run takes it */
  locked: boolean;
  /** The part as its label writes it ("Part 2", "前編"); unset without one */
  part?: string;
  /** With a part: the title without it, '' when the site gives none */
  wholeTitle?: string;
  /** The site lists it without a number: a parts run packs it alone */
  unnumbered?: boolean;
  /** The chapter or volume the loaded link names: it starts selected, and the list opens on it */
  linked?: boolean;
}

export interface LogLine {
  level: LogLevel;
  /** The line, in English in every language (what the Log shows and copies) */
  text: string;
}

/** The library's part of State: its entry count and the update's state */
export interface LibraryState {
  count: number;
  running: boolean;
  failed: number;
  finished: boolean;
}

/** A set of settings: the file's defaults, which every entry takes, or an entry's own */
export interface LibraryValues {
  /** The options the settings give; values.outputDir is "" when the file names no folder */
  values: Options;
  /** The range text of a volume spec ("" for none, auto or parts) */
  volumes: string;
  /** The options the file sets (their names in Options; "volumes" for a range spec) */
  own: string[];
}

/** Why the library file can't be read or resolved; line is 0 when it has none */
export interface LibraryFileError {
  line: number;
  reason: string;
}

/** What changed in the file since the notice's baseline (the last dismissal, or the first read) */
export interface LibraryNotice {
  added: number;
  changed: number;
  removed: number;
}

/** The outcome of an entry's last update, from the cache */
export interface LibraryResult {
  result: string;
  saved: number;
  failed: number;
  error: string;
}

/** Why an entry can't run; editable is false for an entry the file can't parse */
export interface LibraryInvalid {
  reason: string;
  reasonMsg?: Message;
  key: string;
  editable: boolean;
}

export interface LibraryEntry {
  /** The window's ID, kept across reloads */
  id: number;
  url: string;
  host: string;
  line: number;
  title: string;
  chapters: number;
  /** The series' own chapter range (its chapters key), "" for every chapter */
  chapterRange: string;
  /** RFC 3339, "" when the cache has none */
  updated: string;
  /** The cache is read under values.language */
  last: LibraryResult | null;
  /** The files the last checked update found or saved among the chapters it checked, null before one */
  files: number | null;
  existing: number;
  locked: number;
  /** The highest chapter number listed, 0 for none */
  latest: number;
  /** The newest file the last update saved, "" when it saved none */
  lastSaved: string;
  values: Options;
  /** The range text of the entry's volumes, "" for auto, parts or none */
  volumes: string;
  own: string[];
  invalid: LibraryInvalid | null;
  probing: boolean;
  probeError: string;
  /** probeError as a message the window translates, when it has one */
  probeErrorMsg?: Message;
  /** "added" or "changed" since the notice's baseline, "" otherwise */
  fileTag: '' | 'added' | 'changed';
}

/** The library as the window shows it: the file, its entries and what the cache knows of them */
export interface Library {
  path: string;
  exists: boolean;
  /** The file's sha256 as it was read */
  rev: string;
  /** Set when the file can't be read or resolved. Then the whole library is locked: there is no separate locked flag. */
  error: LibraryFileError | null;
  notice: LibraryNotice | null;
  defaults: LibraryValues;
  /** The folder the file's defaults write to; "" when the file names no output-dir yet */
  outputDir: string;
  entries: LibraryEntry[];
  /** The file as it is on disk */
  text: string;
}

/** A setting a library file can hold */
export interface LibraryKey {
  name: string;
  /** The option it is shown as ("" for none) */
  field: string;
  type: string;
  default: string;
  defaultsOnly: boolean;
}

/** A file or folder in a series' folder; a folder's size is 0 and isn't shown */
export interface LibraryFile {
  name: string;
  size: number;
  /** RFC 3339 */
  modTime: string;
  isDir: boolean;
}

/** What a series' folder holds, newest first; shared when series folders are off, so none are listed */
export interface LibraryFiles {
  files: LibraryFile[];
  /** The files past the cap that aren't listed */
  more: number;
  shared: boolean;
  /** The series has a folder of its own: false for one never downloaded, which has no folder to open */
  known: boolean;
}

/** A library update row's state, as the backend names it */
export type LibraryRowState = 'queued' | 'checking' | 'downloading' | 'done' | 'uptodate' | 'failed' | 'cancelled';

export interface LibraryRow {
  id: number;
  title: string;
  state: LibraryRowState;
  saved: number;
  failed: number;
  existing: number;
  locked: number;
  fraction: number;
  /** the series' chapters ended and left to download, 0 until the run has planned them */
  done: number;
  total: number;
  reason: string;
  reasonMsg?: Message;
  needsPerson: boolean;
}

export interface LibrarySummary {
  cancelled: boolean;
  updated: number;
  upToDate: number;
  failed: number;
  saved: number;
  leftOut: number;
  dir: string;
  failures: Failure[];
  failedIDs: number[];
}

/** The library update in progress, or the last one */
export interface LibraryRun {
  running: boolean;
  cancelling: boolean;
  attended: boolean;
  done: number;
  total: number;
  fraction: number;
  rows: LibraryRow[];
  summary: LibrarySummary | null;
}

/** A series of the URL box's history (history.json), newest first */
export interface HistoryItem {
  title: string;
  url: string;
  /** When it was loaded last, as an RFC 3339 time */
  date: string;
}
