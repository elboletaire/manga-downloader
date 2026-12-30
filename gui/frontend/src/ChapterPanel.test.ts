import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { createT } from './i18n';
import { AddFailure, AddToLibrary, ChapterBox, ChapterPanel, ChapterTitle, RangeForm, canApplyRange, focusesList, isJoinedTap, partsCount } from './ChapterPanel';
import { createMockApi } from './mock';
import type { Library, State } from './types';

const LOCKED_HINT = createT('en')('chapters.locked');

function title(locked: boolean): string {
  return renderToStaticMarkup(createElement(ChapterTitle, { title: 'Chapter 186', locked }));
}

describe('ChapterTitle', () => {
  it('marks a locked chapter with a lock that names why, in the title', () => {
    const html = title(true);
    expect(html).toContain(`class="lock" role="img" title="${LOCKED_HINT}" aria-label="${LOCKED_HINT}"`);
    expect(html).toContain('class="title"');
    expect(html.indexOf('class="lock"')).toBeLessThan(html.indexOf('Chapter 186'));
  });

  it('shows a free chapter with no lock at all', () => {
    const html = title(false);
    expect(html).not.toContain('lock');
    expect(html).toBe('<span class="title">Chapter 186</span>');
  });
});

describe('ChapterBox', () => {
  const box = (on: boolean, locked: boolean) => renderToStaticMarkup(createElement(ChapterBox, { on, locked }));

  it('greys out the box of a locked chapter', () => {
    expect(box(false, true)).toBe('<span class="box disabled" aria-hidden="true"></span>');
  });

  it('leaves a free chapter\'s box as it was', () => {
    expect(box(false, false)).toBe('<span class="box" aria-hidden="true"></span>');
    expect(box(true, false)).toBe('<span class="box on" aria-hidden="true"></span>');
  });
});


describe('RangeForm', () => {
  const form = (text: string) =>
    renderToStaticMarkup(createElement(RangeForm, { text, bad: false, onText: () => {}, onApply: () => {} }));
  const plus = '<div class="input-action"><button type="submit" class="btn ghost small icon-only" aria-label="Add range to selection" title="Add range to selection"';

  it('shows the + inside the field only once there is text', () => {
    expect(form('')).not.toContain('input-action');
    expect(form('   ')).not.toContain('input-action');
    expect(form('1-10')).toContain(plus);
    expect(form('1-10')).toMatch(/<div class="input-wrap">.*<\/button><\/div><\/div>/);
  });

  it('applies Enter only when the box has a range in it', () => {
    expect(canApplyRange('   ')).toBe(false);
    expect(canApplyRange('')).toBe(false);
    expect(canApplyRange('1-10')).toBe(true);
  });
});

describe('partsCount', () => {
  it('says whether a chapter goes whole, in part, or not at all', () => {
    const t = createT('en');
    expect(partsCount(0, 2, t)).toBe('none selected');
    expect(partsCount(2, 2, t)).toBe('whole chapter');
    expect(partsCount(1, 2, t)).toBe('1 of 2 parts');
  });

  it('translates the header of a chapter with its parts picked', () => {
    expect(partsCount(1, 2, createT('es'))).toBe('1 de 2 partes');
    expect(partsCount(2, 2, createT('ca'))).toBe('capítol sencer');
  });
});

describe('ChapterPanel of a parts run', () => {
  it('heads a merged chapter with its title and count, and shows each part by its part alone', async () => {
    const api = createMockApi({ scenario: 'parts', uiLanguage: 'ca' });
    const state = await api.state();
    const chapters = await api.chapters();
    const noop = async () => {};
    const markup = renderToStaticMarkup(
      createElement(ChapterPanel, {
        log: [], onReport: () => undefined, state,
        chapters,
        selected: [],
        disabled: false,
        onToggle: noop,
        onToggleMany: noop,
        onSetAll: noop,
        onRange: async () => 0,
        onVolumes: noop,
        library: null,
        onAddToLibrary: () => new Promise<never>(() => {}),
        onReload: () => {},
        onError: () => {},
      }),
    );
    const first = chapters.find((c) => c.number === 2 && c.part === 'Part 1');
    expect(first).toBeDefined();
    const title = first?.wholeTitle ?? '';
    expect(title).not.toBe('');
    expect(markup).toContain(`Chapter 2 · ${escapeHtml(title)} · 2 parts`);
    expect(markup).toMatch(/class="[^"]*\bpart-row\b/);
    expect(markup).toMatch(/>Part 1</);
    expect(markup).toMatch(/>Part 2</);
    // a part row never repeats the chapter's title
    expect(markup).not.toContain(escapeHtml(first?.title ?? ''));
  });
});

describe('ChapterPanel with a Volumes box of no', () => {
  it('keeps the box and shows the list plain, without the volume hint', async () => {
    const api = createMockApi({ scenario: 'volumes', uiLanguage: 'en' });
    const base = await api.state();
    const chapters = await api.chapters();
    const noop = async () => {};
    const render = (text: string) =>
      renderToStaticMarkup(
        createElement(ChapterPanel, {
          log: [], onReport: () => undefined, state: { ...base, options: { ...base.options, packAs: 'volumes' }, volumes: { ...base.volumes, text } },
          chapters,
          selected: [],
          disabled: false,
          onToggle: noop,
          onToggleMany: noop,
          onSetAll: noop,
          onRange: async () => 0,
          onVolumes: noop,
          library: null,
          onAddToLibrary: () => new Promise<never>(() => {}),
          onReload: () => {},
          onError: () => {},
        }),
      );
    const t = createT('en');
    // the hint's keys are markup, so its plain lead-in stands for it
    const hint = escapeHtml(t('chapters.hint.volume').split(' · ')[0]);
    const loose = escapeHtml(t('volumes.group.loose'));
    expect(render('')).toContain(hint);
    const no = render('No');
    expect(no).toContain('value="No"');
    expect(no).not.toContain(hint);
    expect(no).not.toContain(loose);
  });
});

function escapeHtml(text: string): string {
  return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#x27;');
}

describe('the Add to library button', () => {
  const addText = createT('en')('library.add.button');
  const alreadyText = createT('en')('library.add.already');
  const titleText = createT('en')('library.add.title');
  const noop = () => undefined;
  // the button's own opening tag, so its lock is read from the button and not from the list
  const buttonOf = (html: string) => html.match(new RegExp(`<button[^>]*title="${titleText}"[^>]*>`))?.[0] ?? '';

  function add(props: { inLibrary?: boolean; locked?: boolean; added?: boolean } = {}): string {
    return renderToStaticMarkup(
      createElement(AddToLibrary, {
        inLibrary: false,
        locked: false,
        added: false,
        onAdd: noop,
        ...props,
      }),
    );
  }

  async function panel(
    scenario: 'volumes' | 'empty',
    patch: Partial<State> = {},
    library: Library | null = null,
  ): Promise<string> {
    const api = createMockApi({ scenario, uiLanguage: 'en' });
    const state = { ...(await api.state()), ...patch };
    return renderToStaticMarkup(
      createElement(ChapterPanel, {
        log: [], onReport: () => undefined, state,
        chapters: await api.chapters(),
        selected: [],
        disabled: false,
        onToggle: async () => {},
        onToggleMany: async () => {},
        onSetAll: async () => {},
        onRange: async () => 0,
        onVolumes: async () => {},
        library,
        onAddToLibrary: () => new Promise<never>(() => {}),
        onReload: () => {},
        onError: () => {},
      }),
    );
  }

  it('is absent while no series is loaded', async () => {
    const html = await panel('empty');
    expect(html).not.toContain(addText);
    expect(html).not.toContain(titleText);
  });

  it('offers to add a loaded series, which is not locked', async () => {
    const html = await panel('volumes');
    expect(html).toContain(addText);
    expect(buttonOf(html)).not.toContain('aria-disabled');
  });

  it('is locked, not disabled, while a load, a download or the library update runs', async () => {
    for (const patch of [{ loading: true }, { running: true }, { library: { count: 1, running: true, failed: 0, finished: false } }]) {
      const html = await panel('volumes', patch as Partial<State>);
      expect(buttonOf(html)).toContain('aria-disabled="true"');
      expect(buttonOf(html)).not.toContain('disabled=""');
    }
  });

  it('reads already, and is locked, when the library has the loaded series under its language', async () => {
    const state = await createMockApi({ scenario: 'volumes', uiLanguage: 'en' }).state();
    const base = (await createMockApi('library').library());
    const library: Library = {
      ...base,
      entries: [{ ...base.entries[0], url: state.url, values: { ...base.entries[0].values, language: 'en' } }],
    };
    const html = await panel('volumes', { loadedLanguage: 'en' }, library);
    expect(buttonOf(html)).toContain('aria-disabled="true"');
    expect(html).toContain(alreadyText);
    expect(html).not.toContain(addText);
  });

  it('offers the add when the library has the URL under another language', async () => {
    const state = await createMockApi({ scenario: 'volumes', uiLanguage: 'en' }).state();
    const base = await createMockApi('library').library();
    const library: Library = {
      ...base,
      entries: [{ ...base.entries[0], url: state.url, values: { ...base.entries[0].values, language: 'es' } }],
    };
    const html = await panel('volumes', { loadedLanguage: 'en' }, library);
    expect(buttonOf(html)).not.toContain('aria-disabled');
    expect(html).toContain(addText);
  });

  it('announces the add in a live region once it went through', () => {
    const live = (html: string) => html.match(/<span class="sr-only" aria-live="polite">([^<]*)<\/span>/)?.[1];
    expect(live(add())).toBe('');
    expect(live(add({ inLibrary: true, added: true }))).toBe(createT('en')('library.add.added'));
  });
});

describe('the add refusal line', () => {
  it('is an alert with the refusal itself, not the download error prefix', () => {
    const html = renderToStaticMarkup(createElement(AddFailure, { text: 'library is busy' }));
    expect(html).toBe('<p class="error-text add-error" role="alert">library is busy</p>');
    expect(html).not.toContain("Can't download");
  });
});

describe('isJoinedTap', () => {
  it('ignores a click with detail 2 or more after a touch, so a joined tap never toggles the first row back', () => {
    expect(isJoinedTap('touch', 2)).toBe(true);
    expect(isJoinedTap('touch', 3)).toBe(true);
  });

  it('keeps a single tap, and a fast double click with a mouse or trackpad, toggling', () => {
    expect(isJoinedTap('touch', 1)).toBe(false);
    expect(isJoinedTap('mouse', 2)).toBe(false);
    expect(isJoinedTap('', 2)).toBe(false);
  });
});

describe('focusesList', () => {
  it('leaves the list unfocused after a touch, so no focus ring shows', () => {
    expect(focusesList('touch')).toBe(false);
  });

  it('focuses the list for anything else, a synthetic mousedown included', () => {
    expect(focusesList('mouse')).toBe(true);
    expect(focusesList('pen')).toBe(true);
    expect(focusesList('')).toBe(true);
  });
});

describe('ChapterPanel of a failed load', () => {
  const noop = async () => {};
  const failed = async (loadErrorMsg: { key: string; text: string } | undefined, url = 'https://example.com/naruto', text = 'unexpected status 403') => {
    const api = createMockApi({ scenario: 'empty', uiLanguage: 'en' });
    const base = await api.state();
    const state = { ...base, url, loading: false, loaded: false, loadError: text, loadErrorMsg } as State;
    return renderToStaticMarkup(
      createElement(ChapterPanel, {
        state,
        chapters: [],
        selected: [],
        disabled: false,
        onToggle: noop,
        onToggleMany: noop,
        onSetAll: noop,
        onRange: async () => 0,
        onVolumes: noop,
        library: null,
        onAddToLibrary: async () => ({}) as Library,
        onReload: () => undefined,
        onError: () => undefined,
        log: [],
        onReport: () => undefined,
      }),
    );
  };

  it('offers the report beside Try again, after it in the tab order', async () => {
    const html = await failed({ key: 'errors.loadChapters', text: 'unexpected status 403' });
    expect(html).toContain('class="failed-body" role="region" tabindex="0"');
    expect(html.indexOf('Try again')).toBeLessThan(html.indexOf('Report this problem'));
    expect(html.indexOf('class="failed-actions"')).toBeGreaterThan(html.indexOf('class="failed-body"'));
  });

  it('leaves the report out of a site that needs a desktop browser', async () => {
    const html = await failed({ key: 'errors.mobileBrowser', text: 'needs a desktop browser' }, 'https://example.com/naruto', 'needs a desktop browser');
    expect(html).toContain('Try again');
    expect(html).not.toContain('Report this problem');
  });

  it('shows the link under the message, unless the message already quotes it', async () => {
    const url = 'https://example.com/naruto';
    expect(await failed(undefined, url, 'timed out')).toContain(`class="muted mono small">${url}</p>`);
    expect(await failed(undefined, url, `timed out at ${url}`)).not.toContain(`class="muted mono small">${url}</p>`);
  });
});
