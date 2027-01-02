// A stand-in for the Go App, for working on the UI in a plain browser
// (pnpm dev) and in tests. It keeps its own state, simulates a load and a
// download, and pushes the same events the Go side does.
//
// Add ?mock to the URL to use it inside the app too. ?scenario= starts it in
// a given state, so screenshots need no clicking: empty, loading, error,
// loaded, stale, running, bundle, cancelling, done, update, check, volumes
// (loaded, packing by volume, with three volumes and a half selected) or
// volumes-running (a run by volume in progress) or parts (loaded, packing each
// chapter with its parts merged, as &parts lists them). update is loaded too, as a
// release build (v1.17.0 with &shot, v1.12.0 without) with a newer release
// (v1.18.0 with &shot, v1.13.0 without): the status bar shows the yellow "!".
// check is loading a site that needs the browser window, with the alert asking
// the user to look at it; loading a URL with "check" in it does the same until
// the load ends. &freeze stops the simulated run from moving (stable
// screenshots), &dupes lists some numbers twice in two languages, &chapters=N
// shows the newest N chapters, &parts lists a series whose chapters come in
// two parts (a real listing, its later chapters locked), &novolumes lists no volumes (the series
// otherwise files its chapters by their real One Piece volume), &locked marks
// some chapters locked (see below), &fail makes
// the fourth chapter fail halfway and &skip makes the sixth one come out
// skipped, every page excluded by --skip-pages (both off by default; every run
// saves every chapter without them), &exists (with running or done) leaves the first two chapters
// out as already in the folder, at the top and counted apart in the summary, and
// &fetching has each chapter's row spend its
// first few ticks fetching its page list (frozen, the newest rows are still
// fetching), &format=cbz|cbr|raw|epub|pdf starts the output in that format
// (&epub is &format=epub), &prompt (with update) makes the update one-click
// and opens its prompt on load (a phone's update is never one-click: it says how
// the install updates, the release's APK on android, AltStore or SideStore on ios,
// AltStore PAL with &pal, and an Android release with no APK attached with &noapk), &outdated
// (any scenario) makes a newer release known, so a report press opens the update prompt first:
// the desktop form with no one-click, or one-click with &outdated=oneclick (phones as above), and
// error&unknown fails the load as a site no grabber recognises, so its report is a site request, &shot
// uses production release versions and a macOS output path (for screenshots),
// &nohistory empties the URL box's history, which otherwise lists ten past series,
// &brokenhistory makes it unreadable,
// &nosimple turns the simpleStart pref off (an empty window opens on the full view),
// &startlibrary turns the startOnLibrary pref on (a fresh launch opens on the Library),
// and VITE_MOCK=1 at build time includes the mock in production builds (e.g.
// for the screenshot build, which capture-all.sh makes). ?lang=en|es|ca|ja
// starts the window in that language, ?lang=system follows the browser's, and
// without it the window is English, so screenshots and dev stay English. Under
// multi the language filter shows that language and the list is in it, titled
// from OP_TITLES; every fifth chapter also appears once in another language. A list in ja
// (multi's ja, or the window's on a site without languages) is titled from OP_TITLES_JA where it has one.
//
// ?platform=android|ios is a phone (the touch layout, no Library or folder picker); other values are the
// desktop. An iPhone starts on EPUB unless &format or &epub says otherwise; addToBooks only logs, as the
// iOS share sheet's pick is never known.
// ?shared=<url> starts with a link a phone shared (State.sharedPending), handed over once, as the share extension does.
//
// &site= picks what the series lists for the two filters: multi (the default:
// languages ca, en, es with All, the window's language shown by default, no groups), plus
// (Manga Plus: languages without All, the URL edition shown by default),
// groups (groups with All, every group shown by default, each chapter listed
// once per group, no languages), or none (both fields disabled: a typed value shows cleared, as
// the site ignores it, and is kept for the sites that take it). A language or
// group the series doesn't list falls back on load, as the backend does: typed
// "xx" under multi loads "all", under plus the edition the URL points at.
// Typed values match ignoring case, and take the spelling the series lists.
// &locked lists every 50th chapter as locked: the list shows its lock
// and never selects it, as the backend does.
//
// The library-* scenarios (data in mock-library.ts) open on the series screen: the
// start view's Library button (#start-library), or the Library tab, shows them.
// library-changed and library-broken show the file's strips; &yaml (with a library
// scenario) opens the YAML drawer as soon as the Library tab is shown, and
// ?open=<id,…> opens the own options of those series (library-options has them).
// library-updating is an update part-way, which ticks unless &freeze holds it, and
// library-finished one that ended; both open on the Library view. &tab=activity
// opens its Activity tab. A series added by URL shows as checking for a moment (1.5 s),
// then gets its title and count; a URL with "unknown" in it fails its lookup with
// "site not recognised", and &freeze holds every lookup at checking. Add to library on a
// loaded series takes its title, count, and language and scanlator, and refuses one the
// library has in the same language. A language change on a series looks it up again, as
// the backend does. The update's log is pushed with each run push (library-* scenarios).

import type { Api, Unsubscribe } from './api';
import { createT, LANGS, resolveLanguage, type Lang, type LangPref, type Vars } from './i18n';
import type {
  Chapter,
  HistoryItem,
  FilterChoice,
  Job,
  Library,
  LibraryFiles,
  LibraryKey,
  LibraryRun,
  LibraryState,
  LogLine,
  Message,
  Options,
  Platform,
  Prefs,
  State,
  Summary,
  Update,
} from './types';
import { addLanguageOf } from './library';
import { groupChapters, groupParts, listedVolumes, parseVolumes, siteVolumes } from './volumes';
import { OP_TITLES, OP_TITLES_JA } from './mock-onepiece';
import {
  cancelRun,
  endedResult,
  isCancelled,
  logOf,
  midRun,
  planRun,
  runDTO,
  RUN_TICK_MS,
  tickRun,
  type MockRow,
  type MockRun,
} from './mock-library-run';
import {
  addLoadedSeries,
  addSeries,
  clearDefaultOf,
  clearOptionOf,
  clearOptionsOf,
  FILE,
  finishProbe,
  isLibraryScenario,
  withTitleOf,
  LIBRARY_SCENARIOS,
  listedLanguageOf,
  mockLibrary,
  mockLibraryFiles,
  mockLibraryKeys,
  moveSeries,
  Refusal,
  removeSeries,
  setDefaultOf,
  setOptionOf,
  setSeriesURL,
} from './mock-library';

const TEMPLATE_DEFAULT =
  '{{.Series}} {{.Number}} - {{.Title}}{{if .Group}} [{{.Group}}]{{end}}{{if gt .Version 1}} v{{.Version}}{{end}}';
const TEMPLATE_WARNING =
  'This template has no {{.Number}}, {{.Title}}, {{.SiteTitle}} or {{.Volume}}, so files only differ by a version suffix.';

/** Mirrors packer.TemplateWarning */
export function templateWarning(templ: string): string {
  const t = templ.trim();
  return t === '' || /\{\{-?\s*[^}]*\.(Number|Title|SiteTitle|Volume)\b/.test(t) ? '' : TEMPLATE_WARNING;
}

/** Total chapters in the One Piece feed (MangaDex, ch 598-1194) */
const CHAPTERS = OP_TITLES.ca.length; // 597
const PAGES = 12;
// a page's steps while downloading and while archiving, as core's
// DownloadWeight and ArchiveWeight: a bar fills 80% in the download
const DOWNLOAD_WEIGHT = 4;
const ARCHIVE_WEIGHT = 1;
const STEPS_PER_PAGE = DOWNLOAD_WEIGHT + ARCHIVE_WEIGHT;
const TICK_MS = 160;
// the rows (0-based, in run order) that &exists leaves out as already in the folder: the
// first two, so they show at the top of the activity panel
const EXISTS_AT = [0, 1];

const SCENARIOS = [
  'empty',
  'loading',
  'error',
  'loaded',
  'stale',
  'running',
  'bundle',
  'cancelling',
  'done',
  'update',
  'check',
  'volumes',
  'volumes-running',
  'parts',
  ...LIBRARY_SCENARIOS,
] as const;

export type Scenario = (typeof SCENARIOS)[number];

const SITES = ['multi', 'plus', 'groups', 'none'] as const;

export type MockSite = (typeof SITES)[number];

export interface MockSetup {
  scenario: Scenario;
  /** The simulated run doesn't advance */
  freeze: boolean;
  /** Some numbers are listed twice, in two languages */
  dupes: boolean;
  chapters: number;
  site: MockSite;
  /** The series lists no volumes */
  novolumes: boolean;
  /** The series splits its chapters in parts */
  parts: boolean;
  /** The fourth chapter fails halfway through download */
  fail: boolean;
  /** The sixth chapter comes out skipped (every page excluded by --skip-pages) */
  skip: boolean;
  /** With running or done, the first two chapters come out skipped because their files are already in the folder */
  exists: boolean;
  /** Every 50th chapter is listed as locked */
  locked: boolean;
  /** Use production release versions and a macOS output path (for screenshots) */
  shot: boolean;
  /** The URL box's history is empty */
  noHistory: boolean;
  /** The history can't be read until it's cleared */
  brokenHistory: boolean;
  /** Chapter rows start fetching their page list before they download */
  fetching: boolean;
  /** Start with EPUB as the output format (&epub; the same as format epub) */
  epub: boolean;
  /** The output format the mock starts with (&format=); null for the platform's default (EPUB on an iPhone) */
  format: Options['format'] | null;
  /** With the update scenario: one-click update, its prompt open on load */
  prompt: boolean;
  /** With the update scenario on an iPhone: the update comes from AltStore PAL (&pal) */
  pal: boolean;
  /** With the update scenario on Android: the release has no APK attached (&noapk) */
  noApk: boolean;
  /** A newer release is known whatever the scenario (&outdated); 'oneclick' makes the desktop one one-click */
  outdated: 'off' | 'on' | 'oneclick';
  /** With error, the load fails as a site no grabber recognises (&unknown) */
  unknownSite: boolean;
  /** The simpleStart pref: an empty window opens on the simple view (off with &nosimple) */
  simpleStart: boolean;
  /** The startOnLibrary pref: a fresh launch opens on the Library (on with &startlibrary) */
  startOnLibrary: boolean;
  /** The window's language preference the mock starts with */
  uiLanguage: LangPref;
  /** The platform the window reports (?platform=android|ios; the desktop otherwise) */
  platform: Platform;
  /** A link a phone shared, waiting for the window (?shared=); "" for none */
  shared: string;
}

/** What the mock series offers for each filter; null when the site lists none */
interface MockOffer {
  values: string[];
  all: boolean;
  /** The value shown when no filter is set, for the sites that show one */
  current: string;
}

interface MockOffers {
  language: MockOffer | null;
  scanlator: MockOffer | null;
}

const OFFERS: Record<MockSite, MockOffers> = {
  // multi's current language is the window's, see offersFor
  multi: { language: { values: ['ca', 'en', 'es', 'ja'], all: true, current: 'en' }, scanlator: null },
  plus: { language: { values: ['en', 'es'], all: false, current: 'en' }, scanlator: null },
  groups: { language: null, scanlator: { values: ['Alpha', 'Delta'], all: true, current: '' } },
  none: { language: null, scanlator: null },
};

/** A site's offers; multi shows the window's language, which its list is in */
function offersFor(site: MockSite, lang: Lang): MockOffers {
  const offers = OFFERS[site];
  if (site !== 'multi' || offers.language === null) {
    return offers;
  }
  const current = offers.language.values.includes(lang) ? lang : offers.language.current;
  return { ...offers, language: { ...offers.language, current } };
}

const en = createT('en');

/** A message as the Go side sends it: its key, its args, and the English text */
function msgOf(key: string, args?: Vars): Message {
  return args === undefined ? { key, text: en(key) } : { key, args, text: en(key, args) };
}

/** A rejection as the backend gives it: the message's JSON, which the window translates */
const reject = (key: string, args?: Vars): string => JSON.stringify(msgOf(key, args));

/** A job's phase: its status and its message, none when it has no phase */
const phaseOf = (m?: Message) => ({ status: m?.text ?? '', statusMsg: m });

/** A failed job's reason, with its message */
const failedWith = (m: Message) => ({ reason: m.text, reasonMsg: m });

/** The line for a filter that was reset, in English as the Go side writes it */
function fallbackLine(kind: 'language' | 'group', value: string, fallback: string): string {
  const subject = `${kind === 'group' ? 'scanlation group' : 'language'} "${value}" isn't in this series`;
  if (fallback === 'all') return `${subject}, loading all of them instead`;
  return fallback === '' ? `${subject}, loading no filter instead` : `${subject}, loading "${fallback}" instead`;
}

/** The chapter count in a log line, as the Go side words it */
const chaptersText = (n: number) => (n === 1 ? '1 chapter' : `${n} chapters`);

const MOCK_ALERT = msgOf('browser.alertNamed', { browser: 'Brave', host: 'check.example.com' });

// fixed, so screenshots don't change from day to day; one long title, one entry without
const MOCK_HISTORY: HistoryItem[] = [
  ['One Piece', 'one-piece'],
  ['Vinland Saga', 'vinland-saga'],
  [
    'That Time I Got Reincarnated as a Slime: The Ways of the Monster Nation, Official Side Story Collection',
    'slime-side-stories',
  ],
  ['', 'untitled-series-4821'],
  ['Frieren: Beyond Journey’s End', 'frieren'],
  ['Chainsaw Man', 'chainsaw-man'],
  ['Spy × Family', 'spy-family'],
  ['Dandadan', 'dandadan'],
  ['Blue Period', 'blue-period'],
  ['Witch Hat Atelier', 'witch-hat-atelier'],
].map(([title, slug], i) => ({
  title,
  url: `https://example.com/manga/${slug}`,
  date: new Date(Date.UTC(2026, 10, 29 - i * 2, 18)).toISOString(),
}));

const REPO = 'https://github.com/elboletaire/manga-downloader';
const RELEASE_VERSION_DEV = 'v1.12.0';
const RELEASE_VERSION_SHOT = 'v30.2.0';
const UPDATE_VERSION_DEV = 'v1.13.0';
const UPDATE_VERSION_SHOT = 'v30.2.1';

function siteFrom(search: string): MockSite {
  const value = new URLSearchParams(search).get('site');
  return (SITES as readonly string[]).includes(value ?? '') ? (value as MockSite) : 'multi';
}

function scenarioFrom(search: string): Scenario {
  const value = new URLSearchParams(search).get('scenario');
  return (SCENARIOS as readonly string[]).includes(value ?? '') ? (value as Scenario) : 'empty';
}

/** ?lang=system is the preference that follows the system; anything else but en, es, ca or ja is English */
function uiLanguageFrom(search: string): LangPref {
  const value = new URLSearchParams(search).get('lang');
  if (value === 'system') {
    return '';
  }
  return (LANGS as readonly string[]).includes(value ?? '') ? (value as LangPref) : 'en';
}

/** Marks the page in shot mode, where CSS hides every focus style (see styles.css) */
export function markShot(setup: Pick<MockSetup, 'shot'>, root: { dataset: DOMStringMap }): void {
  if (setup.shot) root.dataset.shot = '';
}

/** ?platform=android or ios is a phone; anything else is the desktop */
function platformFrom(search: string): Platform {
  const value = new URLSearchParams(search).get('platform');
  return value === 'android' || value === 'ios' ? value : 'desktop';
}

/** The mock's whole setup from the page's query string */
export function mockSetupFrom(search: string): MockSetup {
  const params = new URLSearchParams(search);
  const n = Number(params.get('chapters'));
  return {
    scenario: scenarioFrom(search),
    freeze: params.has('freeze'),
    dupes: params.has('dupes'),
    chapters: Number.isInteger(n) && n > 0 ? n : CHAPTERS,
    site: siteFrom(search),
    novolumes: params.has('novolumes'),
    parts: params.has('parts'),
    fail: params.has('fail'),
    skip: params.has('skip'),
    exists: params.has('exists'),
    locked: params.has('locked'),
    shot: params.has('shot'),
    noHistory: params.has('nohistory'),
    brokenHistory: params.has('brokenhistory'),
    fetching: params.has('fetching'),
    epub: params.has('epub'),
    format: formatFrom(search),
    prompt: params.has('prompt'),
    pal: params.has('pal'),
    noApk: params.has('noapk'),
    outdated: outdatedFrom(params),
    unknownSite: params.has('unknown'),
    simpleStart: !params.has('nosimple'),
    startOnLibrary: params.has('startlibrary'),
    uiLanguage: uiLanguageFrom(search),
    platform: platformFrom(search),
    shared: params.get('shared') ?? '',
  };
}

/** &outdated is a newer release known; &outdated=oneclick makes it a desktop one-click update */
function outdatedFrom(params: URLSearchParams): MockSetup['outdated'] {
  if (!params.has('outdated')) return 'off';
  return params.get('outdated') === 'oneclick' ? 'oneclick' : 'on';
}

const FORMATS: readonly Options['format'][] = ['cbz', 'cbr', 'raw', 'epub', 'pdf'];

/** ?format= names the output format the mock starts with; anything else leaves the platform's default */
function formatFrom(search: string): Options['format'] | null {
  const value = new URLSearchParams(search).get('format');
  return (FORMATS as readonly string[]).includes(value ?? '') ? (value as Options['format']) : null;
}

// the extension each format's output carries; raw writes a folder without one
const EXTENSIONS: Record<Options['format'], string> = { cbz: '.cbz', cbr: '.cbr', epub: '.epub', pdf: '.pdf', raw: '' };

function defaultOptions(shot: boolean, format: Options['format']): Options {
  return {
    outputDir: shot ? '/Users/reader/Downloads/Manga' : '/home/reader/Downloads',
    format,
    readingDirection: 'rtl',
    packAs: 'chapters',
    language: '',
    scanlator: '',
    convertImages: 'avif,svg',
    jpegQuality: 90,
    concurrency: 5,
    concurrencyPages: 10,
    retry: 3,
    compress: false,
    skipPages: '',
    seriesFolder: false,
    skipExisting: false,
    filenameTemplate: TEMPLATE_DEFAULT,
    browserVisible: false,
  };
}

/** The One Piece titles in a language; the dataset has no Japanese, so ja gets the English ones. */
function titlesIn(lang: Lang): (typeof OP_TITLES)['en'] {
  return Object.hasOwn(OP_TITLES, lang) ? OP_TITLES[lang as keyof typeof OP_TITLES] : OP_TITLES.en;
}

/** A chapter's title: its Japanese one under the ja window where OP_TITLES_JA has it, else as given */
function titleIn(number: number, title: string, japanese: boolean): string {
  return japanese ? (OP_TITLES_JA[number] ?? title) : title;
}

/**
 * The newest `count` chapters, titled in `lang`. With withLanguages they are tagged with it, and every
 * fifth also appears once in `other` (the two lists share their chapters, in order). Volume 0: not collected.
 */
function mockChapters(
  count: number,
  lang: Lang,
  withLanguages: boolean,
  other: Lang,
  withVolumes = true,
  withLocked = false,
  japanese = false,
): Chapter[] {
  const list: Chapter[] = [];
  const rows = titlesIn(lang);
  const otherRows = titlesIn(other);
  for (let i = Math.max(0, rows.length - count); i < rows.length; i++) {
    const [number, title, vol] = rows[i];
    const volume = withVolumes ? vol : 0;
    const locked = withLocked && isMockLocked(number);
    const shown = titleIn(number, title, japanese);
    list.push({
      index: list.length,
      number,
      title: shown,
      language: withLanguages ? lang : '',
      group: '',
      volume,
      locked,
    });
    if (withLanguages && number % 5 === 0) {
      list.push({
        index: list.length,
        number,
        title: titleIn(number, otherRows[i][1], japanese),
        language: other,
        group: '',
        volume,
        locked,
      });
    }
  }
  return list;
}

/**
 * A series published in parts: chapter 1 whole, then each chapter in two,
 * everything past chapter 4 locked but the second half of 19. The parts share
 * their chapter's One Piece title, plus their part, as the grabbers give them.
 */
function partsChapters(lang: Lang, japanese = false): Chapter[] {
  const list: Chapter[] = [];
  const withPart = (title: string, part: string) => (title === '' ? part : `${title} ${part}`);
  const add = (number: number, title: string, locked: boolean, part?: string) =>
    list.push({
      index: list.length,
      number,
      title,
      language: '',
      group: '',
      volume: 0,
      locked,
      ...(part ? { part, wholeTitle: titleOf(number) } : {}),
    });
  const newest = titlesIn(lang)
    .slice(-20)
    .map(([number, title]) => titleIn(number, title, japanese));
  const titleOf = (n: number) => newest[n - 1];
  add(1, titleOf(1), false);
  for (let n = 2; n <= 20; n++) {
    add(n, withPart(titleOf(n), 'Part 1'), n > 4, 'Part 1');
    add(n, withPart(titleOf(n), 'Part 2'), n > 4 && n !== 19, 'Part 2');
  }
  return list;
}

/** The error a locked chapter fails with, as core.ErrLocked says it */
const LOCKED_REASON = msgOf('job.reason.locked');

/** A chapter's job label: its title, or its number where the list has none */
const labelOf = (c: Chapter) => (c.title === '' ? `Chapter ${c.number}` : c.title);
// a release's group as the backend's row tags carry it, so two groups' files never share a name
const groupTag = (c: Chapter): string => (c.group === '' ? '' : ` [${c.group}]`);

/** Every 50th chapter is locked (a listing's coin lock), so a few show in dev. */
function isMockLocked(number: number): boolean {
  return number % 50 === 0;
}

/** Every chapter by Alpha, and every fifth again by Delta, so a number repeats in one language. */
function groupedChapters(list: Chapter[]): Chapter[] {
  const out: Chapter[] = [];
  for (const c of list) {
    out.push({ ...c, group: 'Alpha' });
    if (c.number % 5 === 0) {
      out.push({ ...c, group: 'Delta' });
    }
  }

  return out.map((c, index) => ({ ...c, index }));
}

type Listener<T> = (v: T) => void;

class Bus<T> {
  private listeners = new Set<Listener<T>>();
  subscribe(cb: Listener<T>): Unsubscribe {
    this.listeners.add(cb);
    return () => {
      this.listeners.delete(cb);
    };
  }
  emit(v: T): void {
    for (const cb of this.listeners) {
      cb(v);
    }
  }
}

export function createMockApi(setup: Scenario | Partial<MockSetup> = 'empty'): Api {
  const {
    scenario,
    freeze,
    dupes,
    chapters: chapterCount,
    site,
    novolumes,
    parts: withParts,
    fail,
    skip,
    exists,
    locked,
    shot,
    noHistory,
    brokenHistory,
    fetching,
    epub,
    format,
    prompt,
    pal,
    noApk,
    outdated,
    unknownSite,
    simpleStart,
    startOnLibrary,
    uiLanguage,
    platform,
    shared,
  } = {
    scenario: 'empty' as Scenario,
    freeze: false,
    dupes: false,
    chapters: CHAPTERS,
    site: 'multi' as MockSite,
    novolumes: false,
    parts: false,
    fail: false,
    skip: false,
    exists: false,
    locked: false,
    shot: false,
    noHistory: false,
    brokenHistory: false,
    fetching: false,
    epub: false,
    format: null,
    prompt: false,
    pal: false,
    noApk: false,
    outdated: 'off' as MockSetup['outdated'],
    unknownSite: false,
    simpleStart: true,
    startOnLibrary: false,
    uiLanguage: 'en' as LangPref,
    platform: 'desktop' as Platform,
    shared: '',
    ...(typeof setup === 'string' ? { scenario: setup } : setup),
  };
  let past = noHistory ? [] : [...MOCK_HISTORY];
  let unreadable = brokenHistory;
  // the window's language: the one a multi site shows and lists in
  const uiLang = resolveLanguage(uiLanguage, typeof navigator === 'undefined' ? [] : navigator.languages);
  const seriesURL = 'https://example.com/manga/one-piece';
  const offers = offersFor(site, uiLang);
  // an iPhone starts on EPUB, as the app does on a fresh install (defaultFormat in gui/app.go)
  const options = defaultOptions(shot, format ?? (epub || platform === 'ios' ? 'epub' : 'cbz'));
  // the app preferences, kept as the backend keeps them in gui.json
  const prefs: Prefs = {
    uiLanguage,
    checkUpdates: true,
    simpleStart: simpleStart && !startOnLibrary,
    startOnLibrary,
  };
  // the library's file: a library scenario starts with one, the others with a first run's none
  let lib: Library = isLibraryScenario(scenario) ? mockLibrary(scenario, LIBRARY_BASELINE) : emptyLibrary();
  const libraryBus = new Bus<Library>();
  // the library's update: planned by Update, ticked by a timer that &freeze holds
  let libRun: MockRun | null = null;
  let libTimer: ReturnType<typeof setInterval> | undefined;
  const libRunBus = new Bus<LibraryRun>();
  const libLogBus = new Bus<LogLine[]>();
  const setLibrary = (next: Library) => {
    lib = next;
    libraryBus.emit(structuredClone(next));
  };
  // the first add to a file that doesn't exist yet names the app's download folder, as the backend's addEntry does
  const nameFolder = (library: Library): Library =>
    !library.exists && options.outputDir !== ''
      ? setDefaultOf(library, 'output-dir', options.outputDir, LIBRARY_BASELINE)
      : library;
  // a series write: refused while the file can't be read, as the backend refuses it; the change is pushed at once
  const changeLibrary = (change: (library: Library) => Library): Library => {
    if (lib.error !== null) {
      throw reject('errors.libraryUnreadable');
    }
    try {
      setLibrary(change(lib));
    } catch (e) {
      if (e instanceof Refusal) {
        throw reject(e.key, e.args);
      }
      throw e;
    }
    push();

    return structuredClone(lib);
  };
  // a series added by URL is looked up in the background, as the backend does: it's checking until the lookup
  // ends, which &freeze holds
  const PROBE_MS = 1500;
  const probeLater = (id: number, probed: string) => {
    if (freeze) return;
    setTimeout(() => {
      if (lib.error !== null) return;
      setLibrary(finishProbe(lib, id, probed));
      const found = lib.entries.find((e) => e.id === id);
      if (found !== undefined && found.title !== '') titles.set(found.url, { title: found.title, chapters: found.chapters });
      push();
    }, PROBE_MS);
  };
  // the title and count a URL was found with, so adding it again needs no lookup (the backend keys its cache by URL and language)
  const titles = new Map<string, { title: string; chapters: number }>();
  // the library after a write, with the lookup of the series with id started when it's being looked up
  const probeIfChecking = (library: Library, id: number): Library => {
    const entry = library.entries.find((e) => e.id === id);
    if (entry?.probing) probeLater(entry.id, entry.url);
    return library;
  };
  let url = '';
  // a shared link waits until takeSharedURL takes it
  let sharedLink = shared;
  let sharedSeq = shared !== '' ? 1 : 0;
  let loading = false;
  let loadError: Message | undefined;
  // the last failed load was a site no grabber recognises (State.siteUnknown)
  let siteUnknown = false;
  let loaded = false;
  let title = '';
  let chapters: Chapter[] = [];
  let selected = new Set<number>();
  // the Volumes box and the site's volumes, as the backend keeps them per load
  let volumesText = '';
  let volumesSite = '';
  let volumesListed = 0;
  let applied = { language: '', scanlator: '' };
  // whether a load has been attempted, so the filters are the series' own choices
  let identified = false;
  let running = false;
  let cancelling = false;
  let runChapters = 0;
  // the bundle option as the run started with it, as the backend's RunInfo
  let runBundle = false;
  let runVolumes = false;
  let runParts = false;
  let runRows = 0;
  let jobs: Job[] = [];
  let summary: Summary | null = null;
  // the output format the last run packed, the files it saved and the ones it found already in the folder
  let runFormat: Options['format'] = options.format;
  let saved = new Set<string>();
  let existingNames = new Set<string>();
  // the chapters of the run that &exists left out as already in the folder
  let existing = 0;
  let log: LogLine[] = [];
  let timer: ReturnType<typeof setInterval> | undefined;
  // the loaded site needs the browser window, and the alert about it
  let browserAuto = false;
  let browserAlert: Message | undefined;

  const stateBus = new Bus<State>();
  const chaptersBus = new Bus<Chapter[]>();
  const selectionBus = new Bus<number[]>();
  const logBus = new Bus<LogLine[]>();

  const selectionOf = () => [...selected].sort((a, b) => a - b);
  const pushLog = (level: LogLine['level'], text: string) => {
    const entry: LogLine = { level, text };
    log = [...log, entry].slice(-500);
    logBus.emit(log);
  };
  // what a filter's selector shows: the value the list was loaded with, else
  // the site's default (its current value, else every value where it takes all)
  const filterOf = (kind: 'language' | 'scanlator'): FilterChoice | null => {
    const offer = offers[kind];
    if (!identified || offer === null) {
      return null;
    }
    const loadedWith = applied[kind];
    let selected = loadedWith;
    if (loadedWith === '') {
      selected = offer.current !== '' ? offer.current : offer.all ? 'all' : '';
    }
    return { values: [...offer.values], all: offer.all, selected };
  };
  // the filter's language, else the site's current one (the window's where the site has no languages)
  const listedLanguage = (): Lang => {
    const offer = offers.language;
    if (offer === null) return uiLang;
    return (offer.values.includes(options.language) ? options.language : offer.current) as Lang;
  };
  // the language a list's repeated chapters are in: the site's first other one
  const otherLanguage = (lang: Lang): Lang => {
    const values: readonly string[] = offers.language?.values ?? LANGS;
    return values.find((v) => v !== lang) as Lang;
  };
  // a typed value the series doesn't offer falls back as the backend does: to
  // "all" where the site takes it, else to the site's current value, else to no
  // filter. A value that matches one ignoring case takes the listed spelling.
  const fallbackFor = (kind: 'language' | 'scanlator', line: 'language' | 'group'): void => {
    const offer = offers[kind];
    const typed = options[kind];
    if (offer === null || typed === '' || typed === 'all') {
      return;
    }
    const listed = offer.values.find((v) => v.toLowerCase() === typed.toLowerCase());
    if (listed !== undefined) {
      options[kind] = listed;
      return;
    }
    const fallback = offer.all ? 'all' : offer.current;
    options[kind] = fallback;
    pushLog('info', fallbackLine(line, typed, fallback));
  };

  const releaseVersion = shot ? RELEASE_VERSION_SHOT : RELEASE_VERSION_DEV;
  // a phone says how its install updates (LogPanel's dialog); the APK is the release's, as the backend picks it
  const phoneInstall = (): Exclude<Update['install'], ''> =>
    platform === 'android' ? 'apk' : pal ? 'pal' : 'sideload';
  // update stands for a release build, and so does every scenario with &shot or &outdated,
  // which report a release version: the status bar links it to its release
  const offersUpdate = scenario === 'update' || outdated !== 'off';
  const reportsRelease = shot || offersUpdate;

  const snapshot = (): State => ({
    url,
    loading,
    loaded,
    loadError: loadError?.text ?? '',
    loadErrorMsg: loadError,
    siteUnknown,
    title,
    chapterCount: chapters.length,
    hasDuplicates: chapters.some((c) => c.language !== ''),
    hasGroupDuplicates: chapters.some(
      (c) => c.group !== '' && chapters.some((d) => d !== c && d.number === c.number && d.language === c.language),
    ),
    stale: loaded && !loading && (options.language !== applied.language || options.scanlator !== applied.scanlator),
    loadedLanguage: applied.language,
    loadedScanlator: applied.scanlator,
    languages: filterOf('language'),
    scanlators: filterOf('scanlator'),
    selectedCount: selected.size,
    running,
    cancelling,
    run: { chapters: runChapters, bundle: runBundle, volumes: runVolumes, rows: runRows },
    jobs: jobs.map(jobOf),
    summary: summary ? { ...summary, failures: [...summary.failures] } : null,
    options: { ...options },
    volumes: { text: volumesText, site: volumesSite, listed: volumesListed },
    platform,
    version: reportsRelease ? releaseVersion : 'v0.0.0-mock',
    releaseURL: reportsRelease ? `${REPO}/releases/tag/${releaseVersion}` : '',
    // off hides the update; on brings it back
    update:
      offersUpdate && prefs.checkUpdates
        ? {
            latest: shot ? UPDATE_VERSION_SHOT : UPDATE_VERSION_DEV,
            url: `${REPO}/releases/latest`,
            oneClick:
              platform === 'desktop' &&
              (scenario === 'update' ? !shot || prompt : outdated === 'oneclick'),
            install: platform === 'desktop' ? '' : phoneInstall(),
            download:
              platform === 'android' && !noApk
                ? `${REPO}/releases/download/${UPDATE_VERSION_DEV}/manga-downloader-android-${UPDATE_VERSION_DEV}-arm64.apk`
                : '',
            ...(prompt && { prompt: true }),
          }
        : null,
    browserVisibleAuto: browserAuto,
    browserAlert: browserAlert?.text ?? '',
    browserAlertMsg: browserAlert,
    filenameTemplateDefault: TEMPLATE_DEFAULT,
    filenameTemplateWarning:
      options.packAs === 'chapters' || options.packAs === 'parts' ? templateWarning(options.filenameTemplate) : '',
    canShare: sharable(),
    canOpenFiles: platform !== 'desktop' && summary !== null,
    sharedPending: sharedLink !== '',
    sharedSeq,
    library: libraryStateOf(),
    // the wire omits uiLanguage when it follows the system, as gui.json does
    prefs:
      prefs.uiLanguage === ''
        ? {
            checkUpdates: prefs.checkUpdates,
            simpleStart: prefs.simpleStart,
            startOnLibrary: prefs.startOnLibrary,
          }
        : { ...prefs },
  });
  const push = () => stateBus.emit(snapshot());
  // a phone can share the last run's files when it saved any
  function sharable(): boolean {
    return platform !== 'desktop' && summary !== null && saved.size > 0;
  }
  const booksFormat = () => runFormat === 'epub' || runFormat === 'pdf';
  // a done row's file: a bundle's, a volume's or a chapter's, as the run named it
  function fileOf(j: Job): string {
    if (runBundle) {
      return summary?.bundle ?? '';
    }
    return j.volume ? `${j.title}${EXTENSIONS[runFormat]}` : `${title} ${j.number} - ${j.title}${j.tags}${EXTENSIONS[runFormat]}`;
  }
  // the row as a phone shows it: its file, saved or already there, and whether iOS can offer it to Books
  function jobOf(j: Job): Job {
    const out = { ...j };
    if (summary !== null && platform !== 'desktop') {
      let file = '';
      if (j.state === 'done') {
        file = saved.has(fileOf(j)) ? fileOf(j) : '';
      } else if (j.reasonMsg?.key === 'job.reason.exists') {
        const name = String(j.reasonMsg.args?.name ?? '');
        file = existingNames.has(name) ? name : '';
      }
      if (file !== '') {
        out.file = file;
        if (platform === 'ios' && booksFormat()) {
          out.books = true;
        }
      }
    }
    return out;
  }

  // what the state's library part says of the update: whether one runs, and how the last one ended
  const libraryRunning = () => libRun !== null && libRun.running;
  const libraryStateOf = (): LibraryState => ({
    count: lib.entries.length,
    running: libraryRunning(),
    failed: libRun === null ? 0 : runDTO(libRun).rows.filter((row) => row.state === 'failed').length,
    finished: libRun !== null && !libRun.running,
  });
  // the Series screen and the options are refused while anything runs: the update's own refusal while it does
  const busy = () => loading || running || libraryRunning();
  const busyRefusal = () => reject(libraryRunning() ? 'errors.libraryUpdating' : 'errors.busy');

  // a series that ended: the cache keeps its result and the time, but not for a cancelled series
  const recordEnded = (row: MockRow) => {
    if (isCancelled(row)) return;
    const updated = new Date().toISOString();
    setLibrary({ ...lib, entries: lib.entries.map((e) => (e.id === row.id ? { ...e, updated, last: endedResult(row) } : e)) });
  };
  // the run's push, as the backend sends it: the run itself, then the state (its library part)
  const pushRun = () => {
    if (libRun !== null) {
      libRunBus.emit(runDTO(libRun));
      libLogBus.emit(logOf(libRun));
    }
    push();
  };
  function tickLibrary(): void {
    if (libRun === null) return;
    tickRun(libRun, recordEnded);
    if (!libRun.running) {
      clearInterval(libTimer);
      libTimer = undefined;
    }
    pushRun();
  }
  // a run ticks on its own; &freeze holds it where it is, for stable screenshots
  const startRunTimer = () => {
    if (!freeze) libTimer = setInterval(tickLibrary, RUN_TICK_MS);
  };
  // the scenes that open with an update: one part-way (library-updating), one ended (library-finished)
  if (scenario === 'library-updating') {
    libRun = midRun(lib.entries, lib.defaults.values.outputDir);
    if (libRun !== null) startRunTimer();
  } else if (scenario === 'library-finished') {
    const ended = planRun(lib.entries, [], false, lib.defaults.values.outputDir);
    if (ended !== null) {
      while (ended.running) tickRun(ended, recordEnded);
    }
    libRun = ended;
  }

  function finishLoad(): void {
    loading = false;
    loaded = true;
    identified = true;
    fallbackFor('language', 'language');
    fallbackFor('scanlator', 'group');
    const lang = listedLanguage();
    // a ja list is titled in Japanese where OP_TITLES_JA has it, and its series is named in Latin letters
    const japanese = lang === 'ja';
    title = japanese ? 'ONE PIECE' : 'One Piece';
    chapters = withParts || scenario === 'parts'
      ? partsChapters(lang, japanese)
      : mockChapters(
          chapterCount,
          lang,
          dupes || url.includes('dupes') || options.language === 'all',
          otherLanguage(lang),
          !novolumes,
          locked,
          japanese,
        );
    if (offers.scanlator !== null) {
      chapters = groupedChapters(chapters);
    }
    volumesSite = siteVolumes(chapters);
    volumesListed = listedVolumes(chapters);
    volumesText = '';
    applied = { language: options.language, scanlator: options.scanlator };
    selected = new Set<number>();
    jobs = [];
    summary = null;
    saved = new Set();
    existingNames = new Set();
    pushLog('info', `Loaded ${title}: ${chaptersText(chapters.length)}`);
    chaptersBus.emit(chapters);
    selectionBus.emit([]);
    push();
  }

  function failLoad(unknown = false): void {
    loading = false;
    loaded = false;
    identified = true;
    applied = { language: options.language, scanlator: options.scanlator };
    chapters = [];
    selected = new Set<number>();
    siteUnknown = unknown;
    loadError = unknown
      ? msgOf('errors.siteUnknown')
      : msgOf('errors.loadChapters', { reason: 'unexpected status 403 Forbidden' });
    pushLog('error', loadError.text);
    chaptersBus.emit([]);
    selectionBus.emit([]);
    push();
  }

  function finishRun(): void {
    clearInterval(timer);
    timer = undefined;
    running = false;
    // a volume's chapters count as saved with it, as the backend counts them
    const savedCount = jobs
      .filter((j) => j.state === 'done')
      .reduce((n, j) => n + (j.volume ? (volumeChapters.get(j.title) ?? 0) : 1), 0);
    const volumes = jobs.filter((j) => j.volume && j.state === 'done').length;
    const failures = jobs
      .filter((j) => j.state === 'failed')
      .map((j) => ({ label: j.title, reason: j.reason, reasonMsg: j.reasonMsg }));
    // as the backend, the chapters left out as already in the folder are not skipped
    const skipped = jobs.filter((j) => j.state === 'skipped' && j.reasonMsg?.key !== 'job.reason.exists').length;
    const bundled = runBundle;
    // each finished row is one file: a chapter, a volume or the bundle
    summary = {
      dir: options.outputDir,
      cancelled: cancelling,
      saved: bundled && failures.length === 0 && !cancelling ? runChapters : savedCount,
      volumes,
      parts: runParts,
      bundled,
      bundle: bundled && !cancelling ? `${title} 1-${runChapters}${EXTENSIONS[options.format]}` : '',
      skipped,
      existing,
      failures,
      error: '',
    };
    // as the backend, a raw run's output is a folder with nothing to hand over
    saved =
      runFormat === 'raw' ? new Set() : new Set(jobs.filter((j) => j.state === 'done').map(fileOf).filter((f) => f !== ''));
    existingNames =
      runFormat === 'raw'
        ? new Set()
        : new Set(
            jobs
              .filter((j) => j.reasonMsg?.key === 'job.reason.exists')
              .map((j) => String(j.reasonMsg?.args?.name ?? ''))
              .filter((f) => f !== ''),
          );
    pushLog('info', cancelling ? `Cancelled: ${savedCount} saved` : `Finished: ${savedCount} saved`);
    if (failures.length > 0) {
      pushLog('warn', `${failures.length} chapter(s) failed`);
    }
    push();
  }

  // the chapters of the run that haven't started; the backend only creates a
  // job when a chapter starts, so the mock does too
  let pending: Chapter[] = [];
  // how many chapters each volume row of the run holds, by title
  let volumeChapters = new Map<string, number>();
  // with &fetching, the ticks a chapter's row has left fetching its page list
  const fetchLeft = new Map<string, number>();
  const FETCH_TICKS = 4;

  /** A tick's steps: the pace it had when a page was two steps, scaled to STEPS_PER_PAGE. */
  function ticks(n: number): number {
    return Math.round((n * STEPS_PER_PAGE) / 2);
  }

  /** The step at which a bar of total steps switches from downloading to archiving. */
  function downloadEnd(total: number): number {
    return (total * DOWNLOAD_WEIGHT) / STEPS_PER_PAGE;
  }

  /** One step of the simulated run. Returns false once it's over. */
  function step(): boolean {
    if (runBundle) {
      const j = jobs[0];
      const done = Math.min(j.total, j.done + ticks(4));
      const fetched = done < downloadEnd(j.total);
      jobs = [
        {
          ...j,
          done,
          state: done >= j.total ? 'done' : fetched ? 'downloading' : 'archiving',
          ...phaseOf(
            done >= j.total
              ? undefined
              : fetched
                ? msgOf('job.phase.downloadingLabel', {
                    label: `Chapter ${Math.floor((done / downloadEnd(j.total)) * runChapters) + 1}`,
                  })
                : msgOf('job.phase.creatingBundle', { range: `1-${runChapters}` }),
          ),
        },
      ];
      return done < j.total;
    }

    // the volumes all have rows from the start; two move at a time, as the
    // backend downloads chapters in order
    let movingVolumes = 0;
    jobs = jobs.map((j) => {
      if (!j.volume || (j.state !== 'downloading' && j.state !== 'archiving') || movingVolumes >= 2) {
        return j;
      }
      movingVolumes++;
      const done = Math.min(j.total, j.done + ticks(5));
      if (done >= j.total) {
        return { ...j, done, state: 'done', ...phaseOf() };
      }
      const packing = done >= downloadEnd(j.total);
      return {
        ...j,
        done,
        state: packing ? 'archiving' : 'downloading',
        ...phaseOf(packing ? msgOf('job.phase.packing') : undefined),
      };
    });

    jobs = jobs.map((j) => {
      const left = fetchLeft.get(j.title);
      if (j.state !== 'fetching' || left === undefined) {
        return j;
      }
      if (left > 1) {
        fetchLeft.set(j.title, left - 1);
        return j;
      }
      fetchLeft.delete(j.title);
      return { ...j, state: 'downloading', total: PAGES * STEPS_PER_PAGE, ...phaseOf() };
    });

    jobs = jobs.map((j, idx) => {
      if (j.volume || (j.state !== 'downloading' && j.state !== 'archiving')) {
        return j;
      }
      if (fail && idx === 3 && j.done >= downloadEnd(j.total) / 2) {
        return { ...j, state: 'failed', ...failedWith(msgOf('job.reason.download', { reason: 'page 5 returned 404 Not Found' })) };
      }
      // uneven speeds, so the rows don't move in lockstep
      const done = Math.min(j.total, j.done + ticks(1 + ((j.number * 7) % 4)));
      const state = done >= j.total ? 'done' : done >= downloadEnd(j.total) ? 'archiving' : 'downloading';
      return { ...j, done, state };
    });

    const active = jobs.filter(
      (j) => !j.volume && (j.state === 'fetching' || j.state === 'downloading' || j.state === 'archiving'),
    ).length;
    if (!cancelling && active < 3 && pending.length > 0) {
      const c = pending.shift()!;
      if (c.locked) {
        // as the backend's FetchFailed: a listed lock fails before any fetch,
        // with a row unless the run is a bundle
        if (!runBundle) {
          jobs = [
            ...jobs,
            {
              title: labelOf(c),
              tags: groupTag(c),
              number: c.number,
              total: 0,
              done: 0,
              state: 'failed',
              reason: LOCKED_REASON.text,
              reasonMsg: LOCKED_REASON,
              status: '',
              volume: false,
            },
          ];
        }
        pushLog('error', `error fetching ${labelOf(c)}: ${LOCKED_REASON.text}`);
        return true;
      }
      if (skip && jobs.filter((j) => !j.volume).length === 5) {
        // as the backend's Skipped event: a row with nothing to download
        jobs = [
          ...jobs,
          {
            title: labelOf(c),
            tags: groupTag(c),
            number: c.number,
            total: 0,
            done: 0,
            state: 'skipped',
            reason: 'every page excluded by --skip-pages',
            reasonMsg: msgOf('job.reason.skipped'),
            status: '',
            volume: false,
          },
        ];
        pushLog('warn', `skipping ${labelOf(c)}: every page is excluded by --skip-pages`);
        return true;
      }
      if (fetching) {
        fetchLeft.set(labelOf(c), FETCH_TICKS);
      }
      jobs = [
        ...jobs,
        {
          title: labelOf(c),
          tags: groupTag(c),
          number: c.number,
          total: fetching ? 0 : PAGES * STEPS_PER_PAGE,
          done: 0,
          state: fetching ? 'fetching' : 'downloading',
          reason: '',
          ...phaseOf(fetching ? msgOf('job.status.fetching') : undefined),
          volume: false,
        },
      ];
    }

    return (
      jobs.some((j) => j.state === 'fetching' || j.state === 'downloading' || j.state === 'archiving') ||
      (!cancelling && pending.length > 0)
    );
  }

  /** &exists: the chapters at EXISTS_AT come out as already in the folder, as rows before any fetch */
  function leaveOutExisting(list: Chapter[]): void {
    for (const at of EXISTS_AT) {
      const c = list[at];
      if (c === undefined) {
        continue;
      }
      const name = `${title} ${c.number} - ${labelOf(c)}${groupTag(c)}${EXTENSIONS[options.format]}`;
      const reasonMsg = msgOf('job.reason.exists', { name });
      pending = pending.filter((p) => p !== c);
      jobs = [
        ...jobs,
        {
          title: labelOf(c),
          tags: groupTag(c),
          number: c.number,
          total: 0,
          done: 0,
          state: 'skipped',
          reason: reasonMsg.text,
          reasonMsg,
          ...phaseOf(),
          volume: false,
        },
      ];
      pushLog('info', `skipping ${name}: it's already in the folder`);
      existing++;
    }
  }

  function beginRun(list: Chapter[]): void {
    running = true;
    cancelling = false;
    runFormat = options.format;
    saved = new Set();
    existingNames = new Set();
    runChapters = list.length;
    runBundle = options.packAs === 'bundle';
    runVolumes = options.packAs === 'volumes' || options.packAs === 'parts';
    runParts = options.packAs === 'parts';
    summary = null;
    pending = [...list];
    existing = 0;
    volumeChapters = new Map();
    fetchLeft.clear();
    runRows = runBundle ? 1 : list.length;
    if (runParts) {
      // a chapter's parts make one row, as a volume's chapters do
      const groups = groupParts(list);
      pending = groups.filter((g) => g.chapters.length === 1).map((g) => g.chapters[0]);
      runRows = groups.length;
      jobs = groups
        .filter((g) => g.chapters.length > 1)
        .map((g) => {
          const titleMsg = msgOf('job.title.volumeParts', { volume: `Chapter ${g.number}`, count: g.chapters.length });
          const title = titleMsg.text;
          volumeChapters.set(title, g.chapters.length);
          return {
            title,
            titleMsg,
            tags: '',
            number: g.number,
            total: g.chapters.length * PAGES * STEPS_PER_PAGE,
            done: 0,
            state: 'downloading' as const,
            reason: '',
            ...phaseOf(msgOf('job.phase.waiting')),
            volume: true,
          };
        });
      return;
    }
    if (runVolumes) {
      // the backend makes a row per volume up front, and runs the chapters
      // outside them one by one
      const grouping = groupChapters(list, parseVolumes(volumesText));
      pending = grouping.loose;
      runRows = grouping.volumes.length + grouping.loose.length;
      jobs = grouping.volumes.map((v) => {
        const first = v.chapters[0].number;
        const last = v.chapters[v.chapters.length - 1].number;
        const vol = `Vol. ${String(v.number).padStart(2, '0')}`;
        const titleMsg =
          first === last
            ? msgOf('job.title.volumeChapter', { volume: vol, first })
            : msgOf('job.title.volume', { volume: vol, first, last });
        const title = titleMsg.text;
        volumeChapters.set(title, v.chapters.length);
        return {
          title,
          titleMsg,
          tags: '',
          number: first,
          total: v.chapters.length * PAGES * STEPS_PER_PAGE,
          done: 0,
          state: 'downloading' as const,
          reason: '',
          ...phaseOf(msgOf('job.phase.waiting')),
          volume: true,
        };
      });
      return;
    }
    const bundleTitle = msgOf('job.title.bundle', { range: `1-${list.length}` });
    jobs = runBundle
      ? [
          {
            title: bundleTitle.text,
            titleMsg: bundleTitle,
            tags: '',
            number: 0,
            total: list.length * PAGES * STEPS_PER_PAGE,
            done: 0,
            state: 'downloading',
            reason: '',
            ...phaseOf(msgOf('job.phase.gathering')),
            volume: false,
          },
        ]
      : [];
  }

  function tick(): void {
    if (!step()) {
      finishRun();
      return;
    }
    push();
  }

  function simulateRun(list: Chapter[]): void {
    beginRun(list);
    push();
    if (!freeze) {
      timer = setInterval(tick, TICK_MS);
    }
  }

  if (scenario === 'check') {
    url = 'https://check.example.com/manga/one-piece';
    loading = true;
    browserAuto = true;
    browserAlert = MOCK_ALERT;
    if (!freeze) {
      setTimeout(() => {
        browserAlert = undefined;
        finishLoad();
      }, 4000);
    }
  } else if (scenario === 'loading') {
    url = seriesURL;
    loading = true;
    if (!freeze) {
      setTimeout(finishLoad, 2500);
    }
  } else if (scenario === 'error') {
    url = 'https://unknown.example.org/manga/some-series';
    failLoad(unknownSite);
    log = [];
    pushLog('info', `Loading ${url}`);
    if (loadError !== undefined) pushLog('error', loadError.text);
  } else if (scenario !== 'empty' && !isLibraryScenario(scenario)) {
    url = seriesURL;
    finishLoad();
    for (const c of [...chapters.slice(0, 12), ...chapters.slice(40, 52)]) {
      if (!c.locked) {
        selected.add(c.index);
      }
    }
    selectionBus.emit(selectionOf());
  }
  if (scenario === 'stale') {
    options.language = 'es';
  }
  if (scenario === 'update') {
    // A realistic site-check failure: selector timeout including the full series URL.
    // The URL is long enough to overflow the status bar without the CSS fix.
    if (!shot) {
      const reason =
        'timed out waiting for "li.list-group-item, img.PB0mN" at https://example.com/manga/the-cartographer-of-lost-harbours-collected-edition';
      pushLog('warn', `site check: ${reason}`);
    }
  }
  if (scenario === 'volumes' || scenario === 'volumes-running') {
    options.packAs = 'volumes';
    // three volumes and a half: the first 32 chapters (598-629) span volumes 61-64
    selected = new Set(
      chapters
        .slice(0, Math.min(32, chapters.length))
        .filter((c) => !c.locked)
        .map((c) => c.index),
    );
    selectionBus.emit(selectionOf());
  }
  if (scenario === 'parts') {
    url = 'https://example.com/manga/one-piece';
    options.packAs = 'parts';
    // every part that isn't locked: chapters 1-4, and the one open part of 19
    selected = new Set(chapters.filter((c) => !c.locked).map((c) => c.index));
    selectionBus.emit(selectionOf());
  }
  if (scenario === 'volumes-running') {
    const picked = chapters.filter((c) => selected.has(c.index));
    pushLog('info', `Downloading ${chaptersText(picked.length)} of ${title}`);
    beginRun(picked);
    for (let i = 0; i < 12 && step(); i++) {
      // advancing
    }
    if (!freeze) {
      timer = setInterval(tick, TICK_MS);
    }
  }
  if (scenario === 'running' || scenario === 'cancelling' || scenario === 'bundle' || scenario === 'done') {
    options.packAs = scenario === 'bundle' ? 'bundle' : 'chapters';
    const picked = chapters.filter((c) => selected.has(c.index)).slice(0, 12);
    pushLog('info', `Downloading ${chaptersText(picked.length)} of ${title}`);
    beginRun(picked);
    if (exists && (scenario === 'running' || scenario === 'done')) {
      leaveOutExisting(picked);
    }
    // run the simulation forward to an interesting point
    const steps = scenario === 'done' ? Infinity : scenario === 'bundle' ? 8 : 14;
    for (let i = 0; i < steps && step(); i++) {
      // advancing
    }
    if (scenario === 'cancelling') {
      cancelling = true;
      pushLog('info', 'Cancelling: chapters already downloading will finish, no new ones start');
    }
    if (scenario === 'done') {
      // a conversion warning on a chapter of the run (the second, 599 by default), one that is saved
      const notExisting = picked.filter((_, i) => !exists || !EXISTS_AT.includes(i));
      const warned = notExisting[1] ?? notExisting[0];
      if (warned !== undefined) {
        pushLog('warn', `Chapter ${warned.number}: page 7 is AVIF but could not be converted; kept as is`);
      }
      finishRun();
    } else if (!freeze) {
      timer = setInterval(tick, TICK_MS);
    }
  }
  push();

  // a load of next's URL: the body of the load action, shared with setOptionsAndLoad
  async function startLoad(next: string): Promise<void> {
    const trimmed = next.trim();
    if (trimmed === '') {
      throw reject('errors.enterURL');
    }
    if (busy()) {
      throw busyRefusal();
    }
    url = trimmed;
    loadError = undefined;
    siteUnknown = false;
    loading = true;
    browserAuto = trimmed.includes('check');
    browserAlert = browserAuto ? MOCK_ALERT : undefined;
    push();
    await new Promise((resolve) => setTimeout(resolve, browserAuto ? 3000 : 400));
    browserAlert = undefined;
    if (trimmed.includes('unknown')) {
      failLoad(unknownSite);
      return;
    }
    finishLoad();
  }

  const api: Api = {
    async state() {
      return snapshot();
    },
    async chapters() {
      return chapters.map((c) => ({ ...c }));
    },
    async selection() {
      return selectionOf();
    },
    async log() {
      return log.slice();
    },
    async clearLog() {
      log = [];
      logBus.emit(log);
    },

    async load(next) {
      await startLoad(next);
    },
    async setOptionsAndLoad(next, target) {
      if (busy()) {
        throw busyRefusal();
      }
      Object.assign(options, next);
      await startLoad(target);
    },
    async clear() {
      if (busy()) {
        throw busyRefusal();
      }
      url = '';
      loaded = false;
      loadError = undefined;
      siteUnknown = false;
      identified = false;
      browserAuto = false;
      browserAlert = undefined;
      applied = { language: '', scanlator: '' };
      title = '';
      chapters = [];
      selected = new Set<number>();
      volumesText = '';
      volumesSite = '';
      volumesListed = 0;
      jobs = [];
      summary = null;
      saved = new Set();
      existingNames = new Set();
      chaptersBus.emit([]);
      selectionBus.emit([]);
      push();
    },
    async setSelected(index, on) {
      if (busy()) {
        throw busyRefusal();
      }
      if (index < 0 || index >= chapters.length) {
        return;
      }
      if (on && !chapters[index].locked) {
        selected.add(index);
      } else if (!on) {
        selected.delete(index);
      }
      selectionBus.emit(selectionOf());
      push();
    },
    async setSelectedMany(indices, on) {
      if (busy()) {
        throw busyRefusal();
      }
      if (indices.some((index) => index < 0 || index >= chapters.length)) {
        throw reject('errors.chapterMissing', { index: indices.find((index) => index < 0 || index >= chapters.length) as number });
      }
      for (const index of indices) {
        if (on) {
          if (!chapters[index].locked) {
            selected.add(index);
          }
        } else {
          selected.delete(index);
        }
      }
      selectionBus.emit(selectionOf());
      push();
    },
    async setAll(on) {
      if (busy()) {
        throw busyRefusal();
      }
      selected = new Set(on ? chapters.filter((c) => !c.locked).map((c) => c.index) : []);
      selectionBus.emit(selectionOf());
      push();
    },
    async selectRange(text) {
      if (busy()) {
        throw busyRefusal();
      }
      const matched: number[] = [];
      for (const part of text
        .split(',')
        .map((p) => p.trim())
        .filter(Boolean)) {
        const [lo, rest] = part.split('-');
        const a = Number(lo);
        if (Number.isNaN(a)) {
          throw `invalid range: ${part}`;
        }
        // an open end ("1000-") runs to the last chapter
        const hi = rest === undefined ? a : rest.trim() === '' ? Infinity : Number(rest);
        for (const c of chapters) {
          if (c.number >= a && c.number <= hi && !c.locked) {
            matched.push(c.index);
          }
        }
      }
      for (const i of matched) {
        selected.add(i);
      }
      selectionBus.emit(selectionOf());
      push();
      return matched.length;
    },
    async setOptions(next) {
      if (busy()) {
        throw busyRefusal();
      }
      Object.assign(options, next);
      push();
    },
    async setVolumes(text) {
      if (busy()) {
        throw busyRefusal();
      }
      try {
        parseVolumes(text);
      } catch (e) {
        throw (e as Error).message;
      }
      volumesText = text.trim();
      push();
    },
    async chooseFolder() {
      if (busy()) {
        throw busyRefusal();
      }
      const picked = window.prompt('Output folder (mock dialog)', options.outputDir) ?? '';
      if (picked !== '') {
        options.outputDir = picked;
        push();
      }
      return picked;
    },
    async openFolder() {
      pushLog('info', `would open ${options.outputDir} (mock)`);
    },
    async setKeepAliveText() {
      // the notification is the phone's; the mock has none
    },
    async shareLast() {
      if (platform === 'desktop') {
        throw reject('errors.shareDesktop');
      }
      if (summary === null || !sharable()) {
        throw reject('errors.nothingToShare');
      }
      pushLog('info', `would share the last run's files (mock)`);
    },
    async addToBooks(name) {
      if (platform !== 'ios') {
        throw reject('errors.booksUnavailable');
      }
      if (summary === null || (!saved.has(name) && !existingNames.has(name))) {
        throw reject('errors.nothingToShare');
      }
      if (!booksFormat()) {
        throw reject('errors.booksUnavailable');
      }
      pushLog('info', `would share ${name} for Books (mock)`);
    },
    async openInFiles() {
      if (platform === 'desktop') {
        throw reject('errors.filesDesktop');
      }
      pushLog('info', `would open ${summary?.dir ?? 'the downloads folder'} in Files (mock)`);
    },
    async takeSharedURL() {
      const link = sharedLink;
      sharedLink = '';
      push();

      return link;
    },
    openURL(url) {
      window.open(url, '_blank', 'noopener');
    },
    reportProblem() {
      window.open(
        'https://github.com/elboletaire/manga-downloader/issues/new?template=1-bug-report.yml',
        '_blank',
        'noopener',
      );
    },
    async readClipboard() {
      return 'https://example.com/manga/one-piece';
    },
    async start() {
      if (busy()) {
        throw busyRefusal();
      }
      if (!loaded) {
        throw reject('errors.loadFirst');
      }
      if (options.language !== applied.language || options.scanlator !== applied.scanlator) {
        throw reject('errors.filtersChanged');
      }
      const picked = chapters.filter((c) => selected.has(c.index));
      if (picked.length === 0) {
        throw reject('errors.selectOne');
      }
      if (
        options.packAs === 'volumes' &&
        groupChapters(picked, parseVolumes(volumesText)).volumes.length === 0 &&
        volumesListed === 0 &&
        volumesText === ''
      ) {
        throw reject('errors.noVolumes');
      }
      pushLog('info', `Downloading ${chaptersText(picked.length)} of ${title}`);
      simulateRun(picked);
    },
    async update() {
      pushLog('info', `Downloading the update ${UPDATE_VERSION_DEV}…`);
      await new Promise((resolve) => setTimeout(resolve, 1500));
      const reason = 'the mock has no installer';
      pushLog('error', msgOf('errors.updateDownload', { reason }).text);
      throw reject('errors.updateDownload', { reason });
    },
    async showBrowser() {
      pushLog('info', 'would bring the browser window to the front (mock)');
    },
    async dismissBrowserAlert() {
      browserAlert = undefined;
      push();
    },
    // like the backend's, never refused while a load or run is going on
    async setUILanguage(pref) {
      prefs.uiLanguage = pref;
      push();
    },
    // the backend's update check takes the system's locale; the mock makes no check
    async setSystemLocale() {},
    async setCheckUpdates(on) {
      prefs.checkUpdates = on;
      push();
    },
    // the mock makes no update check, so there is nothing to recheck
    async resumed() {},
    async setSimpleStart(on) {
      prefs.simpleStart = on && !prefs.startOnLibrary;
      push();
    },
    async setStartOnLibrary(on) {
      prefs.startOnLibrary = on;
      if (on) prefs.simpleStart = false;
      push();
    },
    async library(): Promise<Library> {
      return structuredClone(lib);
    },
    async libraryRun(): Promise<LibraryRun> {
      if (libRun === null) {
        return { running: false, cancelling: false, attended: false, done: 0, total: 0, fraction: 0, rows: [], summary: null };
      }
      return runDTO(libRun);
    },
    // like the backend's: refused while anything runs, and an update with no series to run is refused
    async updateLibrary(ids: number[], attended: boolean) {
      if (busy()) throw busyRefusal();
      if (lib.error !== null) throw reject('errors.libraryUnreadable');
      let run: MockRun | null;
      try {
        run = planRun(lib.entries, ids, attended, lib.defaults.values.outputDir);
      } catch (e) {
        if (e instanceof Refusal) throw reject(e.key, e.args);
        throw e;
      }
      if (run === null) throw reject('errors.libraryNothing');
      libRun = run;
      startRunTimer();
      pushRun();
    },
    // the series in progress ends, and no series after it starts
    async cancelLibrary() {
      if (libRun === null || !libRun.running || libRun.cancelling) return;
      cancelRun(libRun);
      pushRun();
    },
    async libraryLog(): Promise<LogLine[]> {
      return libRun === null ? [] : logOf(libRun);
    },
    async libraryKeys(): Promise<LibraryKey[]> {
      return mockLibraryKeys(LIBRARY_BASELINE);
    },
    // a read sets the file's baseline again: the notice and the tags go
    async reloadLibrary() {
      // a reload forgets the lookups that failed, as the backend does; it doesn't look the series up again
      setLibrary({
        ...lib,
        notice: null,
        entries: lib.entries.map((e) => ({ ...e, fileTag: '', probeError: '', probeErrorMsg: undefined })),
      });
      return structuredClone(lib);
    },
    async checkLibrary() {
      return structuredClone(lib);
    },
    async dismissLibraryNotice() {
      setLibrary({ ...lib, notice: null, entries: lib.entries.map((e) => ({ ...e, fileTag: '' })) });
    },
    async openLibraryFile() {},
    async openLibraryFolder() {},
    async libraryFiles(id: number): Promise<LibraryFiles> {
      return mockLibraryFiles(lib, id, Date.now());
    },
    async openLibrarySeriesFolder() {},
    // the series writes change the mock's library, with the backend's refusals
    async addLibraryEntry(url) {
      const cached = titles.get(url.trim());
      const library = changeLibrary((library) => {
        const next = addSeries(nameFolder(library), url);
        const id = next.entries[next.entries.length - 1].id;
        return cached === undefined ? next : withTitleOf(next, id, cached);
      });
      return cached === undefined ? probeIfChecking(library, library.entries[library.entries.length - 1].id) : library;
    },
    async setLibraryEntryURL(id, url) {
      const before = lib.entries.find((e) => e.id === id)?.url;
      const library = changeLibrary((library) => setSeriesURL(library, id, url));
      return library.entries.some((e) => e.id === id && e.url !== before) ? probeIfChecking(library, id) : library;
    },
    // the Series screen's add: the loaded series, with the listing's title and count, as the backend keeps them
    async addLoadedToLibrary() {
      if (!loaded || loading) throw reject('errors.loadFirst');
      const listed = listedLanguageOf(chapters.map((c) => c.language));
      const language = addLanguageOf(applied.language, listed, lib.defaults.values.language) ?? '';
      const found = { title, chapters: chapters.length };
      titles.set(url.trim(), found);
      return changeLibrary((library) =>
        addLoadedSeries(nameFolder(library), url, { ...found, language, scanlator: applied.scanlator }),
      );
    },
    async removeLibraryEntry(id) {
      return changeLibrary((library) => removeSeries(library, id));
    },
    async moveLibraryEntry(id, to) {
      return changeLibrary((library) => moveSeries(library, id, to));
    },
    async setLibraryDefault(key, value) {
      return changeLibrary((library) => setDefaultOf(library, key, value, LIBRARY_BASELINE));
    },
    async clearLibraryDefault(key) {
      return changeLibrary((library) => clearDefaultOf(library, key, LIBRARY_BASELINE));
    },
    // a series' own options, as the backend writes them against the built-in values
    async setLibraryOption(id, key, value) {
      return probeIfChecking(changeLibrary((library) => setOptionOf(library, id, key, value, LIBRARY_BASELINE)), id);
    },
    async clearLibraryOption(id, key) {
      return probeIfChecking(changeLibrary((library) => clearOptionOf(library, id, key)), id);
    },
    async clearLibraryOptions(id) {
      return probeIfChecking(changeLibrary((library) => clearOptionsOf(library, id)), id);
    },
    // the mock's picker always answers with another folder, so the write is visible
    async chooseLibraryFolder() {
      return changeLibrary((library) => setDefaultOf(library, 'output-dir', '/Users/reader/Comics', LIBRARY_BASELINE));
    },
    async history() {
      if (unreadable) throw new Error('history.json is corrupt');
      return structuredClone(past);
    },
    async removeHistory(url) {
      past = past.filter((i) => i.url !== url);
    },
    async clearHistory() {
      past = [];
      unreadable = false;
    },
    async cancel() {
      if (!running || cancelling) {
        return;
      }
      cancelling = true;
      pushLog('info', 'Cancelling: chapters already downloading will finish, no new ones start');
      push();
    },

    onState: (cb) => stateBus.subscribe(cb),
    onChapters: (cb) => chaptersBus.subscribe(cb),
    onSelection: (cb) => selectionBus.subscribe(cb),
    onLog: (cb) => logBus.subscribe(cb),
    onLibrary: (cb) => libraryBus.subscribe(cb),
    onLibraryRun: (cb) => libRunBus.subscribe(cb),
    onLibraryLog: (cb) => libLogBus.subscribe(cb),
  };

  return api;
}

/**
 * The settings a library file with no defaults runs with. It mirrors baselineDefaults in
 * gui/library.go (the library's baseline, series folders on, and the flags' defaults), with
 * the output folder empty until the file names one, and it's not the app's options.
 */
const LIBRARY_BASELINE: Options = {
  outputDir: '',
  format: 'cbz',
  readingDirection: 'rtl',
  packAs: 'chapters',
  language: '',
  scanlator: '',
  convertImages: 'avif,svg',
  jpegQuality: 90,
  concurrency: 5,
  concurrencyPages: 10,
  retry: 1,
  compress: false,
  skipPages: '',
  seriesFolder: true,
  skipExisting: true,
  filenameTemplate: TEMPLATE_DEFAULT,
  browserVisible: false,
};

/** The library a first run has: no file, no entries, the baseline's defaults */
function emptyLibrary(): Library {
  return {
    path: FILE,
    exists: false,
    rev: '',
    error: null,
    notice: null,
    defaults: { values: { ...LIBRARY_BASELINE }, volumes: '', own: [] },
    outputDir: '',
    entries: [],
    text: '',
  };
}

export { scenarioFrom };
