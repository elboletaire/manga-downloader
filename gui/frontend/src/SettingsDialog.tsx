// The settings dialog: the app-only preferences (language, start view, update check) and
// the About footer. Controls apply at once, so there is no Save or Cancel.

import { useEffect, useRef, type MouseEvent } from 'react';
import { errorMessage } from './format';
import { LANG_INFO, LANGS, type Lang, type LangPref } from './i18n';
import { T, useI18n } from './i18n/react';
import { SelectField, Switch } from './fields';
import { KofiIcon, XIcon } from './icons';
import { KOFI_URL, LICENSE_URL, linkClick } from './links';
import { isMobile } from './platform';
import { ReportProblem, type UpdateOffer } from './ReportProblem';
import type { LogLine, State } from './types';

interface Props {
  state: State;
  onClose: () => void;
  onCheckUpdates: (on: boolean) => void;
  onSimpleStart: (on: boolean) => void;
  onStartOnLibrary: (on: boolean) => void;
  onOpenURL: (url: string) => void;
  onError: (msg: string) => void;
  /** The log the status bar shows, and whether it's the Library's: its report goes with that log */
  log: LogLine[];
  library: boolean;
  onReport: (url: string, library: boolean) => void;
  /** Set when a newer release is known: the report opens the update prompt first */
  offer?: UpdateOffer;
}

const LICENSE = 'AGPL-3.0';
const AUTHOR = 'elboletaire';
const AUTHOR_URL = 'https://github.com/elboletaire';
// the years of the source files' copyright headers
const YEARS = '2023–2026';

const WEBSITE_PATHS: Record<Lang, string> = { en: '', es: 'es/', ca: 'ca/', ja: 'ja/' };

/** The project's website in a language: English at the root, the others under their own path */
export function websiteURL(lang: Lang): string {
  return `https://mangadownloader.cat/${WEBSITE_PATHS[lang]}`;
}

/** The privacy policy in a language: the website has one page per language, English included */
export function privacyURL(lang: Lang): string {
  return `https://mangadownloader.cat/${lang}/privacy/`;
}

export function SettingsDialog({
  state,
  onClose,
  onCheckUpdates,
  onSimpleStart,
  onStartOnLibrary,
  onOpenURL,
  onError,
  log,
  library,
  onReport,
  offer,
}: Props) {
  const { t, pref, systemLang, lang, setLanguage } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const devBuild = state.releaseURL === '';
  // a phone has no start view to choose: the simple view and the Library are left out
  const mobile = isMobile(state);

  useEffect(() => {
    const el = dialog.current;
    if (el && !el.open) el.showModal();
    // closing on unmount hands focus back to the element that opened the dialog
    return () => {
      if (el?.open) el.close();
    };
  }, []);

  const pick = (next: LangPref) => {
    setLanguage(next).catch((e: unknown) => onError(errorMessage(e, t)));
  };

  // A click on the dialog itself is a backdrop click, but only when the press started there too.
  const pressedBackdrop = useRef(false);
  const onBackdropDown = (e: MouseEvent<HTMLDialogElement>) => {
    pressedBackdrop.current = e.target === e.currentTarget;
  };
  const onBackdrop = (e: MouseEvent<HTMLDialogElement>) => {
    if (pressedBackdrop.current && e.target === e.currentTarget) onClose();
  };

  const link = (url: string) => linkClick(url, onOpenURL);

  // the endonyms stay untranslated; System names the language it resolves to
  const languageOptions = [
    { value: '', label: t('settings.language.systemOption', { language: LANG_INFO[systemLang].name }) },
    ...LANGS.map((l) => ({ value: l, label: LANG_INFO[l].name })),
  ];

  return (
    <dialog
      ref={dialog}
      className={`settings-dialog${mobile ? ' sheet' : ''}`}
      aria-labelledby="settings-title"
      onCancel={(e) => {
        // a nested dialog's own close request (the update prompt) isn't this one's
        if (e.target !== e.currentTarget) return;
        e.preventDefault();
        onClose();
      }}
      onClose={(e) => {
        // a close the browser forced reaches the state, so the gear can open it again; one queued before
        // a remount that reopened the dialog (StrictMode) is stale
        if (e.target === e.currentTarget && !e.currentTarget.open) onClose();
      }}
      onMouseDown={onBackdropDown}
      onClick={onBackdrop}
    >
      <div className="settings-content">
        <header className="settings-head">
          <h2 id="settings-title">{t('settings.title')}</h2>
          <button type="button" className="btn ghost icon-only" aria-label={t('settings.close')} onClick={onClose}>
            <XIcon size={16} />
          </button>
        </header>

        <div className="settings-body">
          <section className="opt-group">
            <h3>{t('settings.language.heading')}</h3>
            <SelectField
              label={t('settings.language.heading')}
              value={pref}
              options={languageOptions}
              onChange={(value) => pick(value as LangPref)}
            />
          </section>

          {!mobile && (
            <section className="opt-group">
              <h3>{t('settings.start.heading')}</h3>
              <Switch
                label={t('settings.start.simple')}
                description={t('settings.start.hint')}
                checked={state.prefs.simpleStart}
                // the simple view hides the Series | Library switch, so it can't open with the Library
                disabled={state.prefs.startOnLibrary}
                onChange={onSimpleStart}
              />
              <Switch
                label={t('settings.start.library')}
                description={t('settings.start.libraryHint')}
                checked={state.prefs.startOnLibrary}
                onChange={onStartOnLibrary}
              />
            </section>
          )}

          <section className="opt-group">
            <h3>{t('settings.updates.heading')}</h3>
            <Switch
              label={t('settings.updates.check')}
              description={devBuild ? t('settings.updates.devHint') : t('settings.updates.hint')}
              checked={!devBuild && state.prefs.checkUpdates}
              disabled={devBuild}
              onChange={onCheckUpdates}
            />
          </section>

        </div>

        <footer className="settings-about">
          {state.releaseURL !== '' ? (
            <a href={state.releaseURL} onClick={link(state.releaseURL)}>
              {t('settings.about.version', { version: state.version })}
            </a>
          ) : (
            <span>{t('settings.about.version', { version: state.version })}</span>
          )}
          <a href={websiteURL(lang)} onClick={link(websiteURL(lang))}>
            {t('settings.about.website')}
          </a>
          <a href={privacyURL(lang)} onClick={link(privacyURL(lang))}>
            {t('settings.about.privacy')}
          </a>
          {/* the Library's report has no link: the form is for the update's log, not one series */}
          <ReportProblem
            log={log}
            url={library ? '' : state.url}
            library={library}
            onReport={onReport}
            offer={offer}
            site={state.siteUnknown && !library}
            about
          />
          <a className="kofi" href={KOFI_URL} onClick={link(KOFI_URL)}>
            <KofiIcon size={16} />
            {t('settings.about.kofi')}
          </a>
          <p className="settings-author">
            <T
              k="settings.about.madeBy"
              values={{ author: AUTHOR, years: YEARS, license: LICENSE }}
              components={{
                author: (children) => (
                  <a href={AUTHOR_URL} onClick={link(AUTHOR_URL)}>
                    {children}
                  </a>
                ),
                license: (children) => (
                  <a href={LICENSE_URL} onClick={link(LICENSE_URL)}>
                    {children}
                  </a>
                ),
              }}
            />
          </p>
        </footer>
      </div>
    </dialog>
  );
}
