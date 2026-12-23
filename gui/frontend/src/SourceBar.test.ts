import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AUTO_LOAD_DELAY_MS } from './autoLoad';
import { createMockApi } from './mock';
import { nextShared, pasteValue, SourceBar } from './SourceBar';
import { isMac, shortcutLabel } from './settingsShortcut';
import type { State } from './types';
import { autoLoader, clearText, enterText } from './urlBox';

async function noneSite(language: string): Promise<State> {
  const base = await createMockApi({ scenario: 'loaded', site: 'none', freeze: true }).state();

  return { ...base, options: { ...base.options, language }, loadedLanguage: language };
}

function render(state: State): string {
  return renderToStaticMarkup(
    createElement(SourceBar, {
      state,
      onLoad: () => undefined,
      readClipboard: () => Promise.resolve(''),
      onClear: () => undefined,
      onOptions: () => Promise.resolve(),
      onPick: () => Promise.resolve(),
      onError: () => undefined,
      loadRefusal: '',
      optionError: '',
      onOpenSettings: () => undefined,
      settingsOpen: false,
    }),
  );
}

describe('SourceBar filters for a site that lists no languages', () => {
  it('shows the language field disabled and cleared, with the hint', async () => {
    const markup = render(await noneSite('ca'));

    expect(markup).toContain('This site has no language choice');
    expect(markup).not.toContain('value="ca"');
    expect(markup).toMatch(/<input[^>]*disabled[^>]*\/>/);
  });
});

describe('SourceBar free-text filters', () => {
  it('shows a stored "all" as the empty field with the "any" placeholder', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    const state: State = { ...base, loaded: false, loadError: '', options: { ...base.options, language: 'all', scanlator: 'All' } };
    const markup = render(state);

    expect(markup).not.toMatch(/value="[Aa]ll"/);
    expect(markup.match(/placeholder="any"/g)?.length).toBe(2);
  });

  it('keeps a typed value as text', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();
    const markup = render({ ...base, loaded: false, loadError: '', options: { ...base.options, language: 'es' } });

    expect(markup).toContain('value="es"');
  });
});

describe('pasteValue', () => {
  it('trims the clipboard text', () => {
    expect(pasteValue('  https://example.com/manga/one-piece\n')).toBe('https://example.com/manga/one-piece');
  });

  it('gives nothing for an empty or blank clipboard', () => {
    expect(pasteValue('')).toBe('');
    expect(pasteValue(' \t\n')).toBe('');
  });

  it('passes text that is not a URL through, as typing would', () => {
    expect(pasteValue(' one piece ')).toBe('one piece');
  });
});

describe('SourceBar paste button', () => {
  it('shows in an empty box', async () => {
    const markup = render(await createMockApi({ scenario: 'empty', freeze: true }).state());

    expect(markup).toContain('aria-label="Paste link from clipboard"');
    expect(markup).not.toContain('class="url-clear"');
  });

  it('is replaced by the clear button once the box has text', async () => {
    const markup = render(await createMockApi({ scenario: 'loaded', freeze: true }).state());

    expect(markup).not.toContain('aria-label="Paste link from clipboard"');
    expect(markup).toContain('class="url-clear"');
  });
});

describe('SourceBar filter notes', () => {
  it('says a pick applies at once once the series is loaded', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();

    expect(render({ ...base, stale: false })).toContain('Picking one applies it at once');
    expect(render({ ...base, stale: false })).not.toContain('Not applied yet');
  });

  it('shows the not-applied note when the loaded list is stale', async () => {
    const base = await createMockApi({ scenario: 'loaded', freeze: true }).state();

    expect(render({ ...base, stale: true })).toContain('Not applied yet');
  });
});

describe('SourceBar settings button', () => {
  it('shows the gear with the shortcut in its label, and the dialog state', async () => {
    const base = await createMockApi({ scenario: 'empty', freeze: true }).state();
    const markup = renderToStaticMarkup(
      createElement(SourceBar, {
        state: base,
        onLoad: () => undefined,
        readClipboard: () => Promise.resolve(''),
        onClear: () => undefined,
        onOptions: () => Promise.resolve(),
        onPick: () => Promise.resolve(),
        onError: () => undefined,
        loadRefusal: '',
        optionError: '',
        onOpenSettings: () => undefined,
        settingsOpen: true,
      }),
    );
    const label = `Settings (${shortcutLabel(isMac())})`;

    expect(markup).toContain('settings-btn');
    expect(markup).toContain('aria-haspopup="dialog"');
    expect(markup).toContain('aria-expanded="true"');
    expect(markup).toContain(`aria-label="${label}"`);
  });
});

describe('SourceBar load button', () => {
  it('offers Load for a series not loaded yet', async () => {
    const html = render(await createMockApi({ scenario: 'empty', freeze: true }).state());
    expect(html).toContain('>Load</button>');
    expect(html).not.toContain('Reload');
  });

  it('offers Reload for the series already loaded', async () => {
    const html = render(await createMockApi({ scenario: 'loaded', freeze: true }).state());
    expect(html).toContain(' Reload</button>');
    expect(html).not.toContain('>Load<');
  });
});

describe('the URL box with the history list', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  const LINK = 'https://example.com/manga/one';

  function box(open: boolean) {
    const load = vi.fn();
    const auto = autoLoader(load, () => ({ url: '', busy: false }));
    const list = { open, typed: vi.fn(), shut: vi.fn() };
    const set = vi.fn();
    const wait = () => vi.advanceTimersByTime(AUTO_LOAD_DELAY_MS * 3);
    return { auto, list, set, load, wait };
  }

  it('starts no timer while typing in the open list', () => {
    const b = box(true);
    enterText(b, LINK, false);
    b.wait();
    expect(b.load).not.toHaveBeenCalled();
    expect(b.list.typed).toHaveBeenCalledWith(LINK);
    expect(b.list.shut).not.toHaveBeenCalled();
  });

  it('loads a link pasted into the open list once', () => {
    const b = box(true);
    enterText(b, LINK, true);
    b.wait();
    expect(b.list.shut).toHaveBeenCalledOnce();
    expect(b.load).toHaveBeenCalledExactlyOnceWith(LINK);
  });

  it('keeps the list open on ×, and forgets no series', () => {
    const b = box(true);
    const [focus, forget] = [vi.fn(), vi.fn()];
    clearText(b, focus, forget);
    expect(b.set).toHaveBeenCalledWith('');
    expect(b.list.typed).toHaveBeenCalledWith('');
    expect(b.list.shut).not.toHaveBeenCalled();
    expect(focus).toHaveBeenCalled();
    expect(forget).not.toHaveBeenCalled();
  });

  it('takes up a held load once the box is back to its link, and not for another', () => {
    const b = box(false);
    enterText(b, LINK, false);
    b.auto.hold();
    b.wait();
    b.auto.resume('https://example.com/manga/other');
    b.wait();
    expect(b.load).not.toHaveBeenCalled();
    b.auto.resume(LINK);
    b.wait();
    expect(b.load).toHaveBeenCalledExactlyOnceWith(LINK);
  });
});

describe('nextShared', () => {
  const SHARED = 'https://mangadex.org/title/abc-123/one-piece';

  it('takes a shared link as the first hand-over', () => {
    expect(nextShared(undefined, SHARED)).toEqual({ url: SHARED, n: 1 });
  });

  it('counts the same link again as a new hand-over', () => {
    expect(nextShared({ url: SHARED, n: 1 }, SHARED)).toEqual({ url: SHARED, n: 2 });
  });

  it('leaves the hand-over as it was for an empty take', () => {
    expect(nextShared(undefined, '')).toBeUndefined();
    expect(nextShared({ url: SHARED, n: 3 }, '')).toEqual({ url: SHARED, n: 3 });
  });
});
