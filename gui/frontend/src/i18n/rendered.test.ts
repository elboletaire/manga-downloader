import { createElement, type ReactElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import type { Api } from '../api';
import { ActivityPanel } from '../ActivityPanel';
import { FilesButton } from '../FilesButton';
import { ReportProblem } from '../ReportProblem';
import { ShareButton } from '../ShareButton';
import { App } from '../App';
import { BrowserAlert } from '../BrowserAlert';
import { ChapterPanel } from '../ChapterPanel';
import { DownloadDock } from '../DownloadDock';
import { EntryOptions } from '../EntryOptions';
import { FilesOnDisk } from '../FilesOnDisk';
import { Check, SelectField, Segmented, Switch, TextField } from '../fields';
import { LibraryActivity } from '../LibraryActivity';
import { LibraryBar } from '../LibraryBar';
import { LibraryDefaults } from '../LibraryDefaults';
import { LibraryDock } from '../LibraryDock';
import { LibraryEntry } from '../LibraryEntry';
import { LibraryList } from '../LibraryList';
import { LibraryView } from '../LibraryView';
import { YamlDrawer } from '../YamlDrawer';
import { LogDrawer, StatusBar } from '../LogPanel';
import { createMockApi, type MockSetup } from '../mock';
import { OptionsPanel } from '../OptionsPanel';
import { SettingsDialog } from '../SettingsDialog';
import { Sheet } from '../Sheet';
import { SourceBar } from '../SourceBar';
import type { Chapter, Library, LibraryKey, LibraryRun, LogLine, State } from '../types';
import { UpdateDialog } from '../UpdateDialog';
import type { DefaultWrites, EntryWrites, LibraryWrites } from '../useLibrary';
import { ViewSwitch } from '../ViewSwitch';
import { UrlHistoryButton, UrlHistoryList, type UrlHistory } from '../UrlHistory';
import { CATALOG, createT, LANG_INFO, say, type Catalog } from './index';
import { I18nProvider } from './react';

// The English catalog with every value wrapped in ⟦ ⟧: whatever shows
// unwrapped in a render is English that never went through t(). Placeholders
// and tags stay as they are.
const pseudo: Catalog = {
  en: Object.fromEntries(Object.entries(CATALOG.en ?? {}).map(([key, value]) => [key, `⟦${value}⟧`])),
};
const t = createT('en', pseudo);

// The English values a window shows: placeholders and tags stripped, 8 characters or more.
const plain = (value: string) =>
  value
    .replace(/\{\{[^}]*\}\}/g, ' ')
    .replace(/<\/?[a-z][a-z0-9]*>/gi, ' ')
    .replace(/\s+/g, ' ')
    .trim();
const escapeRegExp = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
const englishLeaks = Object.values(CATALOG.en ?? {})
  .map(plain)
  .filter((text) => text.length >= 8);

// The text the reader sees: tags dropped, except the attributes a reader hears
// or reads as text (labels, titles, placeholders, alt), with what came through
// t() removed. The brand is never translated, so it isn't English that skipped t().
const BRAND = 'Manga Downloader';
const untranslated = (html: string) => {
  const attributes = [...html.matchAll(/\s(?:aria-label|title|placeholder|alt)="([^"]*)"/g)].map((m) => m[1]);
  // the YAML drawer shows the library file as it is, keys included, so its text is not window copy
  const copy = html.replace(/<pre class="[^"]*yaml-lines"[\s\S]*?<\/pre>/g, ' ');
  let text = [copy.replace(/<[^>]*>/g, ' '), ...attributes]
    .join(' ')
    .replace(/&amp;/g, '&')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/&#x27;/g, "'")
    .replaceAll(BRAND, ' ');
  // a value may hold other translated values, so the innermost wrappers go first
  for (let next = text.replace(/⟦[^⟧⟦]*⟧/g, ' '); next !== text; next = text.replace(/⟦[^⟧⟦]*⟧/g, ' ')) {
    text = next;
  }
  return text.replace(/\s+/g, ' ');
};

const SCREENS: Array<[string, Partial<MockSetup>]> = [
  ['empty', { scenario: 'empty' }],
  ['loading', { scenario: 'loading' }],
  ['error', { scenario: 'error' }],
  ['loaded', { scenario: 'loaded' }],
  ['volumes', { scenario: 'volumes' }],
  ['parts', { scenario: 'parts' }],
  ['running', { scenario: 'running' }],
  ['done with a failure', { scenario: 'done', fail: true }],
  ['update', { scenario: 'update' }],
  ['check', { scenario: 'check' }],
  ['bundle', { scenario: 'bundle' }],
  ['cancelling', { scenario: 'cancelling' }],
  ['stale', { scenario: 'stale' }],
  ['volumes running', { scenario: 'volumes-running' }],
  ['a site with no language or group choice', { scenario: 'loaded', site: 'none' }],
  ['a site with groups, and duplicates', { scenario: 'loaded', site: 'groups', dupes: true }],
  ['a site with its own languages', { scenario: 'loaded', site: 'plus' }],
  ['locked chapters, and no volumes', { scenario: 'loaded', locked: true, novolumes: true }],
  ['a finished EPUB run that failed', { scenario: 'done', fail: true, epub: true }],
  ['library: no file yet', { scenario: 'library-empty' }],
  ['library: its series', { scenario: 'library' }],
  ['library: entries that are invalid', { scenario: 'library-invalid' }],
  ['library: the file changed on disk', { scenario: 'library-changed' }],
  ["library: the file can't be read", { scenario: 'library-broken' }],
  ['library: own options', { scenario: 'library-options' }],
  ['library: an update part-way', { scenario: 'library-updating', freeze: true }],
  ['library: an update that ended', { scenario: 'library-finished' }],
];

interface Snapshot {
  state: State;
  chapters: Chapter[];
  selected: number[];
  log: LogLine[];
  library: Library;
  keys: LibraryKey[];
  run: LibraryRun;
}

async function snapshot(setup: Partial<MockSetup>): Promise<Snapshot> {
  const api = createMockApi(setup);
  const [state, chapters, selected, log, library, keys, run] = await Promise.all([
    api.state(),
    api.chapters(),
    api.selection(),
    api.log(),
    api.library(),
    api.libraryKeys(),
    api.libraryRun(),
  ]);
  return { state, chapters, selected, log, library, keys, run };
}

const noop = () => undefined;
// the renders take no change: a write would be a test bug
const refuse = () => Promise.reject(new Error('the render takes no change'));
// the Files on disk section's calls, never reached by a render
const files = createMockApi('library');
const writes: LibraryWrites & DefaultWrites & EntryWrites = {
  addEntry: refuse,
  setEntryURL: refuse,
  removeEntry: refuse,
  moveEntry: refuse,
  setDefault: refuse,
  clearDefault: refuse,
  chooseFolder: refuse,
  setOption: refuse,
  clearOption: refuse,
  clearOptions: refuse,
};
const later = async () => undefined;

/** A rendered component, with the source file that defines it. */
interface Screen {
  file: string;
  name: string;
  element: ReactElement;
}

/** Each component the window renders, with the props App gives it. */
function components({ state, chapters, selected, log, library, keys, run }: Snapshot): Screen[] {
  const nav = createElement(ViewSwitch, { section: 'library', library: state.library, onSelect: noop });
  const list: Screen[] = [
    { file: 'App.tsx', name: 'App', element: createElement(App, { api: {} as Api, initial: state }) },
    {
      file: 'ViewSwitch.tsx',
      name: 'ViewSwitch',
      element: createElement(ViewSwitch, { section: 'series', library: state.library, onSelect: noop }),
    },
    {
      file: 'Sheet.tsx',
      name: 'Sheet',
      element: createElement(Sheet, { title: t('app.tabs.options'), onClose: noop, children: null }),
    },
    {
      file: 'LibraryBar.tsx',
      name: 'LibraryBar',
      element: createElement(LibraryBar, {
        library,
        reading: false,
        running: state.library.running,
        error: '',
        nav,
        onReload: noop,
        settingsOpen: false,
        onOpenSettings: noop,
        yamlOpen: false,
        onToggleYaml: noop,
      }),
    },
    {
      file: 'LibraryView.tsx',
      name: 'LibraryView',
      element: createElement(LibraryView, {
        library,
        failure: null,
        state: state.library,
        error: '',
        nav,
        settingsOpen: false,
        onOpenSettings: noop,
        onReload: noop,
        onDismiss: noop,
        onOpenFile: noop,
        writes,
        files,
        writing: false,
        keys,
        seriesBusy: false,
        run,
        onUpdate: noop,
        onCancel: noop,
        onRetry: () => Promise.resolve(false),
        onOpenFolder: noop,
        updateStart: 'idle',
        onError: noop,
        yamlOpen: false,
        onToggleYaml: noop,
      }),
    },
    {
      file: 'LibraryDefaults.tsx',
      name: 'LibraryDefaults',
      element: createElement(LibraryDefaults, { library, keys, updating: false, writes, onError: noop }),
    },
    {
      file: 'LibraryDock.tsx',
      name: 'LibraryDock',
      element: createElement(LibraryDock, {
        library,
        running: false,
        run,
        start: 'idle',
        seriesBusy: false,
        onUpdate: noop,
        onCancel: noop,
      }),
    },
    // a row needs a series to show: the empty states have none
    ...library.entries.slice(0, 1).map((entry) => ({
      file: 'LibraryEntry.tsx',
      name: 'LibraryEntry',
      element: createElement(LibraryEntry, {
        entry,
        position: 1,
        count: library.entries.length,
        locked: false,
        busy: false,
        saving: false,
        dropEdge: null,
        onSetURL: refuse,
        onRemove: refuse,
        onGripDown: noop,
        onGripMove: noop,
        onGripUp: noop,
        onGripCancel: noop,
        onGripLost: noop,
        onGripKey: noop,
        open: false,
        onToggle: noop,
        options: null,
        row: run.rows.find((r) => r.id === entry.id) ?? null,
        onRetry: noop,
      }),
    })),
    // an entry that sets its own options shows them open, as the list does
    ...library.entries.slice(1, 2).map((entry) => ({
      file: 'EntryOptions.tsx',
      name: 'EntryOptions',
      element: createElement(EntryOptions, { library, entry, keys, updating: false, writing: false, writes, files, onError: noop }),
    })),
    ...library.entries.slice(1, 2).map((entry) => ({
      file: 'FilesOnDisk.tsx',
      name: 'FilesOnDisk',
      element: createElement(FilesOnDisk, { entry, updating: false, files, onError: noop }),
    })),
    {
      file: 'LibraryActivity.tsx',
      name: 'LibraryActivity',
      element: createElement(LibraryActivity, {
        run,
        entries: library.entries,
        start: 'idle',
        onOpenFolder: noop,
        onRetry: noop,
      }),
    },
    {
      file: 'LibraryList.tsx',
      name: 'LibraryList',
      element: createElement(LibraryList, {
        library,
        keys,
        running: state.library.running,
        writing: false,
        run,
        writes,
        files,
        open: [],
        onToggle: noop,
        onReload: noop,
        onDismiss: noop,
        onOpenFile: noop,
        onError: noop,
        onAnnounce: noop,
        onRetry: noop,
      }),
    },
    {
      file: 'SourceBar.tsx',
      name: 'SourceBar',
      element: createElement(SourceBar, {
        state,
        onLoad: noop,
        readClipboard: () => Promise.resolve(''),
        onClear: noop,
        onOptions: later,
        onPick: later,
        onError: noop,
        loadRefusal: '',
        optionError: '',
        onOpenSettings: noop,
        settingsOpen: false,
      }),
    },
    {
      file: 'ChapterPanel.tsx',
      name: 'ChapterPanel',
      element: createElement(ChapterPanel, {
        log: [], onReport: () => undefined, state,
        chapters,
        selected,
        disabled: state.loading || state.running,
        onToggle: later,
        onToggleMany: later,
        onSetAll: later,
        onRange: () => Promise.resolve(0),
        onVolumes: later,
        library: null,
        onAddToLibrary: () => new Promise<never>(() => {}),
        onReload: noop,
        onError: noop,
      }),
    },
    {
      file: 'OptionsPanel.tsx',
      name: 'OptionsPanel',
      element: createElement(OptionsPanel, { state, onOptions: later, onChooseFolder: later, onError: noop }),
    },
    {
      file: 'ActivityPanel.tsx',
      name: 'ActivityPanel',
      element: createElement(ActivityPanel, { log: [], onReport: () => undefined, state, onOpenFolder: noop }),
    },
    {
      file: 'ReportProblem.tsx',
      name: 'ReportProblem',
      element: createElement(ReportProblem, { log, url: state.url, onReport: noop }),
    },
    {
      file: 'ShareButton.tsx',
      name: 'ShareButton',
      element: createElement(ShareButton, { share: { busy: false, error: '', run: noop }, className: 'block' }),
    },
    {
      file: 'FilesButton.tsx',
      name: 'FilesButton',
      element: createElement(FilesButton, { files: { busy: false, error: '', run: noop }, className: 'block' }),
    },
    {
      file: 'DownloadDock.tsx',
      name: 'DownloadDock',
      element: createElement(DownloadDock, { state, error: '', chapters, selected, onStart: noop, onCancel: noop }),
    },
    {
      file: 'LogPanel.tsx',
      name: 'StatusBar',
      element: createElement(StatusBar, {
        log,
        version: state.version,
        releaseURL: state.releaseURL,
        update: state.update,
        open: false,
        onToggle: noop,
        onOpenURL: noop,
        onUpdate: later,
      }),
    },
    { file: 'LogPanel.tsx', name: 'LogDrawer', element: createElement(LogDrawer, { log, onClose: noop, onClear: noop }) },
    {
      file: 'YamlDrawer.tsx',
      name: 'YamlDrawer',
      element: createElement(YamlDrawer, { path: library.path, text: library.text, onClose: noop, onOpenFile: noop }),
    },
    {
      file: 'SettingsDialog.tsx',
      name: 'SettingsDialog',
      element: createElement(SettingsDialog, {
        log: [], library: false, onReport: () => undefined, state,
        update: state.update,
        onUpdate: later,
        onClose: noop,
        onCheckUpdates: noop,
        onSimpleStart: noop,
        onStartOnLibrary: noop,
        onOpenURL: noop,
        onError: noop,
      }),
    },
    {
      file: 'SettingsDialog.tsx',
      name: 'SettingsDialog without updates',
      element: createElement(SettingsDialog, {
        log: [], library: false, onReport: () => undefined, state: { ...state, releaseURL: '' },
        update: null,
        onUpdate: later,
        onClose: noop,
        onCheckUpdates: noop,
        onSimpleStart: noop,
        onStartOnLibrary: noop,
        onOpenURL: noop,
        onError: noop,
      }),
    },
    {
      file: 'fields.tsx',
      name: 'TextField',
      element: createElement(TextField, {
        label: t('source.url.label'),
        value: '',
        placeholder: t('source.url.placeholder'),
        hint: t('source.filter.noLanguage'),
        onCommit: later,
        onError: noop,
      }),
    },
    {
      file: 'fields.tsx',
      name: 'SelectField',
      element: createElement(SelectField, {
        label: t('source.filter.language'),
        value: '',
        options: [{ value: '', label: t('source.filter.any') }],
        onChange: noop,
      }),
    },
    {
      file: 'fields.tsx',
      name: 'Switch',
      element: createElement(Switch, {
        label: t('settings.updates.check'),
        description: t('settings.updates.hint'),
        checked: true,
        onChange: noop,
      }),
    },
    {
      file: 'fields.tsx',
      name: 'Segmented',
      element: createElement(Segmented, {
        label: t('settings.language.heading'),
        value: 'system',
        options: [
          { value: 'system', label: t('settings.language.systemOption', { language: LANG_INFO.en.name }) },
          { value: 'en', label: LANG_INFO.en.name },
        ],
        onChange: noop,
      }),
    },
    {
      file: 'fields.tsx',
      name: 'Check',
      element: createElement(Check, { label: t('common.all'), checked: false, onChange: noop }),
    },
    {
      file: 'UrlHistory.tsx',
      name: 'UrlHistory',
      element: createElement(
        'div',
        null,
        createElement(UrlHistoryButton, { history: openHistory }),
        createElement(UrlHistoryList, { history: openHistory }),
        createElement(UrlHistoryList, { history: { ...openHistory, clear: { shown: true, active: true, armed: true } } }),
        createElement(UrlHistoryList, { history: { ...openHistory, shown: [] } }),
        createElement(UrlHistoryList, { history: { ...openHistory, shown: [], empty: true, broken: true } }),
        createElement(UrlHistoryList, { history: { ...openHistory, shown: [], empty: true } }),
      ),
    },
  ];
  if (state.update?.oneClick) {
    list.push({
      file: 'UpdateDialog.tsx',
      name: 'UpdateDialog',
      element: createElement(UpdateDialog, {
        latest: state.update.latest,
        current: state.version,
        onUpdate: later,
        onReleaseNotes: noop,
        onClose: noop,
      }),
    });
  }
  if (state.browserAlert !== '') {
    list.push({
      file: 'BrowserAlert.tsx',
      name: 'BrowserAlert',
      element: createElement(BrowserAlert, {
        message: say(t, state.browserAlertMsg, state.browserAlert),
        onShow: noop,
        onDismiss: noop,
      }),
    });
  }
  return list;
}

/** The URL box's drop-down, open on two past series */
const openHistory: UrlHistory = {
  open: true,
  mobile: false,
  empty: false,
  broken: false,
  shown: [
    { title: 'One Piece', url: 'https://example.com/op', date: '2026-11-29T18:00:00Z' },
    { title: 'Vinland Saga', url: 'https://example.com/vs', date: '2026-11-27T09:30:00Z' },
  ],
  active: 0,
  clear: { shown: true, active: false, armed: false },
  said: '',
  answer: '',
  activeId: undefined,
  scroll: false,
  toggle: noop,
  leave: noop,
  shut: noop,
  typed: noop,
  onKeyDown: () => false,
  pick: noop,
  remove: noop,
  pressClear: noop,
  clickClear: noop,
  hover: noop,
  overClear: noop,
};

function render(element: ReactElement): string {
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref: 'en', persist: async () => {}, catalog: pseudo, systemLanguages: ['en-US'] },
      element,
    ),
  );
}

// Every component file in src that reads its strings through useI18n; each must be rendered above.
const callers = Object.entries(
  import.meta.glob('../*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>,
)
  .filter(([, text]) => text.includes('useI18n()'))
  .map(([path]) => path.replace(/^.*\//, ''));

describe('the Library view in each mock scenario', () => {
  // the Library screen as App renders it, from the scenario's own library, in English
  const libraryHtml = async (setup: Partial<MockSetup>) => {
    const { state, library, keys } = await snapshot(setup);
    return renderToStaticMarkup(
      createElement(
        I18nProvider,
        { pref: 'en', persist: async () => {}, systemLanguages: ['en-US'] },
        createElement(LibraryView, {
          library,
          failure: null,
          state: state.library,
          error: '',
          nav: createElement(ViewSwitch, { section: 'library', library: state.library, onSelect: noop }),
          settingsOpen: false,
          onOpenSettings: noop,
          onReload: noop,
          onDismiss: noop,
          onOpenFile: noop,
          writes,
          files,
          writing: false,
          keys,
          seriesBusy: false,
          run: null,
          onUpdate: noop,
          onCancel: noop,
          onRetry: () => Promise.resolve(false),
          onOpenFolder: noop,
          updateStart: 'idle',
          onError: noop,
          yamlOpen: false,
          onToggleYaml: noop,
        }),
      ),
    );
  };

  it('shows the empty state, with no list, for a library with no file', async () => {
    const html = await libraryHtml({ scenario: 'library-empty' });
    expect(html).toContain('class="empty-lib"');
    expect(html).toContain('Not created yet');
    expect(html).not.toContain('class="lib-list');
  });

  it('shows the six series, each with its meta line and its defaults or own options', async () => {
    const html = await libraryHtml({ scenario: 'library' });
    expect(html.match(/data-entry=/g)).toHaveLength(6);
    expect(html).toContain('One Piece');
    expect(html).toContain('Uses the defaults');
    expect(html).toContain('own options');
    expect(html).toContain('Failed last time');
    expect(html).toContain('Saved');
  });

  it('marks the invalid entries and says why, and the one being checked', async () => {
    const html = await libraryHtml({ scenario: 'library-invalid' });
    expect(html).toContain('entry invalid');
    expect(html).toContain('Not a URL: it must start with http:// or https://');
    expect(html).toContain("That&#x27;s the site&#x27;s home page.");
    expect(html).toContain('Checking the URL');
    expect(html).toContain("can&#x27;t be updated");
  });

  it('says what changed on disk, with a dismiss button, and tags the rows', async () => {
    const html = await libraryHtml({ scenario: 'library-changed' });
    expect(html).toContain('class="strip info"');
    expect(html).toContain('1 series added and 1 changed');
    expect(html).toContain('Dismiss');
    expect(html).toContain('Changed in the file');
    expect(html).toContain('Added in the file');
  });

  it('locks the rows and names the line of an unreadable file, with Open file beside Reload', async () => {
    const html = await libraryHtml({ scenario: 'library-broken' });
    expect(html).toContain('class="strip bad"');
    expect(html).toMatch(/line \d+: unknown option/);
    expect(html).not.toContain('did you mean');
    expect(html).toContain('lib-list locked');
    expect(html).toContain('>Open file</button>');
    expect(html).toContain(' Reload</button>');
  });

  it('keeps the title and the chapters of a row whose last update failed', async () => {
    const html = await libraryHtml({ scenario: 'library' });
    expect(html).toContain('<span class="entry-title">Omniscient Reader</span>');
    expect(html).toContain('<span class="host">toonily.com</span>');
    expect(html).toContain('class="st st-failed" title="Failed last time: toonily.com');
  });

  it('gives each URL box an editable input named after its series, and the add box last', async () => {
    const html = await libraryHtml({ scenario: 'library' });
    expect(html).toContain('<input class="url-input" spellCheck="false"');
    expect(html).not.toContain('readOnly=""');
    expect(html).toContain('aria-label="URL of Omniscient Reader"');
    expect(html).toContain('aria-label="Add a series: its URL"');
  });

  it('announces the own options count to screen readers', async () => {
    const html = await libraryHtml({ scenario: 'library' });
    expect(html).toContain('<span class="sr-only">(2)</span>');
  });
});

describe('the Series view with the view switch', () => {
  it('shows the Series and Library tabs, with Series selected', async () => {
    const { state } = await snapshot({ scenario: 'loaded' });
    const html = renderToStaticMarkup(
      createElement(
        I18nProvider,
        { pref: 'en', persist: async () => {}, catalog: pseudo, systemLanguages: ['en-US'] },
        createElement(App, { api: {} as Api, initial: state }),
      ),
    );
    expect(html).toContain('class="view-switch"');
    expect(html).toContain('data-view="series" aria-selected="true"');
    expect(html).toContain('data-view="library" aria-selected="false"');
  });
});

describe('the pseudo catalog', () => {
  it('wraps every English value and keeps its placeholders and tags', () => {
    const values = Object.entries(CATALOG.en ?? {});
    expect(values.length).toBeGreaterThan(200);
    for (const [key, value] of values) {
      expect(pseudo.en?.[key], key).toBe(`⟦${value}⟧`);
    }
  });
});

describe('the rendered window in the pseudo catalog', () => {
  it('renders every component file that calls useI18n', async () => {
    expect(callers.length).toBeGreaterThan(5);
    const covered = new Set<string>();
    for (const [, setup] of SCREENS) {
      for (const { file } of components(await snapshot(setup))) covered.add(file);
    }
    expect(callers.filter((file) => !covered.has(file))).toEqual([]);
  });

  for (const [name, setup] of SCREENS) {
    it(`shows no English that skips t() in the ${name} state`, async () => {
      const screen = await snapshot(setup);
      for (const { file, name: component, element } of components(screen)) {
        const html = render(element);
        expect(html, component).toContain('⟦');
        // the log's lines are English by design (see the gui skill), so they aren't a leak where
        // the log renders; elsewhere the same text (an Activity failure) still counts
        const showsLog = file === 'LogPanel.tsx';
        const text = showsLog
          ? screen.log.reduce((rest, line) => rest.split(line.text).join(' '), untranslated(html))
          : untranslated(html);
        const leaked = englishLeaks.filter((english) => new RegExp(`\\b${escapeRegExp(english)}\\b`).test(text));
        expect(leaked, `${component} in ${name}`).toEqual([]);
      }
    });
  }
});
