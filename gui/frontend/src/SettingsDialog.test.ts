import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { LANGS, type LangPref } from './i18n';
import { I18nProvider } from './i18n/react';
import { KOFI_URL, LICENSE_URL } from './links';
import { privacyURL, SettingsDialog, websiteURL } from './SettingsDialog';
import type { Platform, State } from './types';

const persist = async () => undefined;

type Overrides = Partial<{
  releaseURL: string;
  platform: Platform;
  prefs: {
    uiLanguage: LangPref;
    checkUpdates: boolean;
    simpleStart: boolean;
    startOnLibrary: boolean;
  };
}>;

function state(overrides: Overrides = {}) {
  return {
    version: 'v1.18.0',
    releaseURL: 'https://github.com/elboletaire/manga-downloader/releases/tag/v1.18.0',
    prefs: { uiLanguage: '', checkUpdates: true, simpleStart: true, startOnLibrary: false },
    ...overrides,
  } as unknown as State;
}

function render(pref: LangPref, s: State, systemLanguages = ['fr-FR']) {
  return renderToStaticMarkup(
    createElement(
      I18nProvider,
      { pref, persist, systemLanguages },
      createElement(SettingsDialog, {
        log: [], library: false, onReport: () => undefined, state: s,
        onClose: () => undefined,
        onCheckUpdates: () => undefined,
        onSimpleStart: () => undefined,
        onStartOnLibrary: () => undefined,
        onOpenURL: () => undefined,
        onError: () => undefined,
      }),
    ),
  );
}

// the update switch is the last one; the simple view's comes before it
const updateSwitch = (html: string) => html.match(/<input[^>]*role="switch"[^>]*>/g)?.at(-1) ?? '';

describe('SettingsDialog', () => {
  it('names each language in itself as an option, whatever the UI language', () => {
    for (const lang of LANGS) {
      const html = render(lang, state());
      expect(html, lang).toContain('>English</option>');
      expect(html, lang).toContain('>Español</option>');
      expect(html, lang).toContain('>Català</option>');
    }
  });

  it('names the resolved system language in the System option', () => {
    expect(render('', state(), ['fr-FR'])).toContain('<option value="" selected="">System (English)</option>');
    expect(render('', state(), ['es-ES'])).toContain('<option value="" selected="">Sistema (Español)</option>');
    expect(render('', state(), ['ca-ES'])).toContain('<option value="" selected="">Sistema (Català)</option>');
  });

  it('selects the option matching the saved language', () => {
    for (const lang of LANGS) {
      const html = render(lang, state());
      expect(html, lang).toContain(`<option value="${lang}" selected="">`);
      expect(html.match(/selected=""/g), lang).toHaveLength(1);
    }
    expect(render('', state())).not.toContain('<option value="en" selected="">');
  });

  it('shows the simple view switch as the pref says', () => {
    const first = (html: string) => html.match(/<input[^>]*role="switch"[^>]*>/)?.[0] ?? '';
    const on = render('en', state());
    expect(on).toContain('Open with the simple view');
    expect(first(on)).toContain('checked=""');
    const off = render('en', state({ prefs: { uiLanguage: '', checkUpdates: true, simpleStart: false, startOnLibrary: false } }));
    expect(first(off)).not.toContain('checked=""');
  });

  it('shows the Library start switch off by default, after the simple view one', () => {
    const html = render('en', state());
    const switches = html.match(/<input[^>]*role="switch"[^>]*>/g) ?? [];
    expect(html).toContain('Open on the Library');
    expect(html).toContain('Opens on the Library view instead of Series.');
    expect(switches[1]).not.toContain('checked=""');
    expect(switches[1]).not.toContain('disabled=""');
  });

  it('unticks and disables the simple view switch while the Library is the start view', () => {
    const html = render('en', state({ prefs: { uiLanguage: '', checkUpdates: true, simpleStart: false, startOnLibrary: true } }));
    const simple = html.match(/<input[^>]*role="switch"[^>]*>/)?.[0] ?? '';
    const library = html.match(/<input[^>]*role="switch"[^>]*>/g)?.[1] ?? '';
    expect(simple).not.toContain('checked=""');
    expect(simple).toContain('disabled=""');
    expect(library).toContain('checked=""');
    expect(library).not.toContain('disabled=""');
  });

  it('shows the update switch off and disabled with the dev hint when there is no release URL', () => {
    const html = render('en', state({ releaseURL: '' }));
    const input = updateSwitch(html);
    expect(html).toContain('Development builds don&#x27;t check for updates.');
    expect(html).not.toContain('Asks GitHub for the latest release');
    expect(input).toContain('disabled=""');
    expect(input).not.toContain('checked=""');
  });

  it('shows the update switch on every platform, phones included', () => {
    for (const platform of ['ios', 'android', 'desktop'] as const) {
      expect(render('en', state({ platform })), platform).toContain('Check for new versions at startup');
    }
  });

  it('enables the update switch with its hint on a release build', () => {
    const html = render('en', state());
    const input = updateSwitch(html);
    expect(html).toContain('Checks for the latest release each time the app opens, and counts monthly users without keeping your IP.');
    expect(html).not.toContain('Development builds');
    expect(input).not.toContain('disabled=""');
    expect(input).toContain('checked=""');
  });

  it('has no Books section on iOS: adding to Books is a row button, not a setting', () => {
    expect(render('en', state({ platform: 'ios' }))).not.toContain('<h3>Books</h3>');
  });

  it('links the author alias and the license, untranslated, in each language', () => {
    const lines = { en: 'Made with love by', es: 'Hecho con amor por', ca: 'Fet amb amor per', ja: '作者:' };
    const author = '<a href="https://github.com/elboletaire">elboletaire</a>';
    const license = `<a href="${LICENSE_URL}">AGPL-3.0</a>`;
    for (const lang of LANGS) {
      const html = render(lang, state());
      expect(html, lang).toContain(`${lines[lang]} ${author} · © 2023–2026 · ${license}`);
    }
  });

  it('links the Ko-fi page with its cup, named in each language', () => {
    const names = {
      en: 'Support me on Ko-fi',
      es: 'Apóyame en Ko-fi',
      ca: 'Dona&#x27;m suport a Ko-fi',
      ja: 'Ko-fiで応援する',
    };
    for (const lang of LANGS) {
      const html = render(lang, state());
      expect(html, lang).toContain(`<a class="kofi" href="${KOFI_URL}"`);
      expect(html, lang).toContain(names[lang]);
    }
  });

  it('links the privacy policy in the app language, after the website link', () => {
    const names = { en: 'Privacy policy', es: 'Política de privacidad', ca: 'Política de privacitat', ja: 'プライバシーポリシー' };
    for (const lang of LANGS) {
      const html = render(lang, state());
      expect(html, lang).toContain(`<a href="${privacyURL(lang)}">${names[lang]}</a>`);
      expect(html.indexOf(names[lang]), lang).toBeGreaterThan(html.indexOf(websiteURL(lang)));
    }
  });

  it('links the version to the release only when there is one', () => {
    const release = 'https://github.com/elboletaire/manga-downloader/releases/tag/v1.18.0';
    expect(render('en', state())).toContain(`href="${release}"`);
    expect(render('en', state({ releaseURL: '' }))).not.toContain('/releases/tag/');
  });
});

describe('websiteURL', () => {
  it('points each language at its own page of the website', () => {
    expect(websiteURL('en')).toBe('https://mangadownloader.cat/');
    expect(websiteURL('es')).toBe('https://mangadownloader.cat/es/');
    expect(websiteURL('ca')).toBe('https://mangadownloader.cat/ca/');
    expect(websiteURL('ja')).toBe('https://mangadownloader.cat/ja/');
  });
});

describe('privacyURL', () => {
  it('points each language at its own privacy page, English under /en/ too', () => {
    expect(privacyURL('en')).toBe('https://mangadownloader.cat/en/privacy/');
    expect(privacyURL('es')).toBe('https://mangadownloader.cat/es/privacy/');
    expect(privacyURL('ca')).toBe('https://mangadownloader.cat/ca/privacy/');
    expect(privacyURL('ja')).toBe('https://mangadownloader.cat/ja/privacy/');
  });
});

describe('SettingsDialog About', () => {
  it('offers the report as a button in the footer, not a link to the issues list', () => {
    const html = render('en', state());
    expect(html).toMatch(/<button type="button" class="report-link" aria-describedby="[^"]+">Report a problem<\/button>/);
    expect(html).not.toContain('/issues');
    expect(html).not.toContain('Opens a public GitHub form');
  });
});
