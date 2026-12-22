// How the chapters are saved. Every control commits on its own (see fields.tsx)
// as a patch; App applies each patch over the last options sent, so two
// controls can't overwrite each other's edits.

import type { ReactNode } from 'react';
import { browserSwitchOf } from './browserVisible';
import { isBusy } from './run';
import { isMobile, packAsOf } from './platform';
import { savePlace } from './savePlace';
import { countWriteOf } from './libraryOptions';
import { avifEpubHint, avifSwitchOf, convertFlagsOf, convertPdfHint, convertValueOf, svgSwitchOf, webpSwitchOf } from './convertImages';
import { Check, Segmented, Switch, TextField } from './fields';
import { errorMessage } from './format';
import type { T as Translator } from './i18n';
import { T, useI18n } from './i18n/react';
import { FolderIcon, RefreshIcon } from './icons';
import type { Options, PackAs, State } from './types';

export function packHints(t: Translator): Record<PackAs, string> {
  return {
    chapters: t('options.packHint.chapters'),
    parts: t('options.packHint.parts'),
    volumes: t('options.packHint.volumes'),
    bundle: t('options.packHint.bundle'),
  };
}

/** The template's tokens, passed as values so they stay as written */
export const TEMPLATE_TOKENS = {
  series: '{{.Series}}',
  number: '{{.Number}}',
  title: '{{.Title}}',
  siteTitle: '{{.SiteTitle}}',
  group: '{{.Group}}',
  volume: '{{.Volume}}',
  version: '{{.Version}}',
  padded: '{{pad .Number 4}}',
  volumeName: 'Series Vol. 01 (1-7)',
  volumeGroupName: 'Series Vol. 01 (1-7) [Group]',
};

interface Props {
  state: State;
  onOptions: (patch: Partial<Options>) => Promise<void>;
  onChooseFolder: () => Promise<void>;
  onError: (message: string) => void;
}

interface CountFieldProps {
  label: string;
  hint: string;
  value: string;
  min: number;
  max: number;
  disabled?: boolean;
  locked?: boolean;
  placeholder?: string;
  note?: ReactNode;
  /** Given, a blank box clears the value instead of being refused (the library's panels, where the built-in one applies) */
  onClear?: () => Promise<void>;
  onCommit: (value: number) => Promise<void>;
  onError: (message: string) => void;
}

/** A whole-number field with the CLI flag's limits, refusing anything outside them. The library's panels share it */
export function CountField({ label, hint, value, min, max, disabled, locked, placeholder, note, onClear, onCommit, onError }: CountFieldProps) {
  const { t } = useI18n();
  return (
    <TextField
      label={label}
      value={value}
      mono
      disabled={disabled}
      locked={locked}
      placeholder={placeholder}
      note={note}
      hint={hint}
      onCommit={(text) => {
        const write = countWriteOf(text, min, max, onClear !== undefined);
        if (write === null) {
          return Promise.reject(new Error(t('options.count.invalid', { min, max })));
        }
        if (write.clear) {
          return onClear ? onClear() : Promise.resolve();
        }
        return onCommit(write.value);
      }}
      onError={onError}
    />
  );
}

export function OptionsPanel({ state, onOptions, onChooseFolder, onError }: Props) {
  const { t } = useI18n();
  const o = state.options;
  const folder = savePlace(state.platform, o.outputDir, o.outputDir, t) ?? o.outputDir;
  const locked = isBusy(state);
  const flags = convertFlagsOf(o.convertImages);
  const avif = avifSwitchOf(flags, o.format);
  const webp = webpSwitchOf(flags, o.format);
  const svg = svgSwitchOf(flags, o.format);
  const browser = browserSwitchOf(state, t);
  const hints = packHints(t);
  // a phone has no folder picker, browser window or one-file pack (see platform.ts)
  const mobile = isMobile(state);
  const packAs = packAsOf(state);
  const set = (patch: Partial<Options>) => {
    onOptions(patch).catch(() => undefined);
  };

  return (
    <div className="options">
      {locked && (
        <p className="locked-note" role="status">
          {state.running
            ? t('options.locked.running')
            : state.loading
              ? t('options.locked.loading')
              : t('library.defaults.lockedUpdating')}
        </p>
      )}
      <section className="opt-group" aria-labelledby="opt-save">
        <h3 id="opt-save">{t('options.save.title')}</h3>
        <div className="field">
          <span className="label" id="folder-label">
            {t('options.save.folder')}
          </span>
          <div className="folder">
            <span className="folder-path mono" title={mobile ? undefined : o.outputDir} aria-labelledby="folder-label">
              <FolderIcon size={14} />
              {/* bdi + rtl keeps the end of a long path, the part that tells folders apart */}
              <span className="folder-text">
                <bdi>{folder || t('options.save.notSet')}</bdi>
              </span>
            </span>
            {!mobile && (
              <button
                type="button"
                className="btn small"
                disabled={locked}
                onClick={() => onChooseFolder().catch((e) => onError(errorMessage(e, t)))}
              >
                {t('options.save.browse')}
              </button>
            )}
          </div>
        </div>

        <Switch
          label={t('options.seriesFolder.label')}
          description={t('options.seriesFolder.hint')}
          checked={o.seriesFolder}
          disabled={locked}
          onChange={(seriesFolder) => set({ seriesFolder })}
        />

        <Switch
          label={t('options.skipExisting.label')}
          description={t('options.skipExisting.hint')}
          checked={o.skipExisting}
          disabled={locked}
          onChange={(skipExisting) => set({ skipExisting })}
        />

        <Segmented<Options['format']>
          label={t('options.format.label')}
          value={o.format}
          disabled={locked}
          options={[
            { value: 'cbz', label: t('options.format.cbz') },
            { value: 'cbr', label: t('options.format.cbr') },
            { value: 'raw', label: t('options.format.raw') },
            { value: 'epub', label: t('options.format.epub') },
            { value: 'pdf', label: t('options.format.pdf') },
          ]}
          onChange={(format) => set({ format })}
        />

        {(o.format === 'epub' || o.format === 'pdf') && (
          <div className="field-stack">
            <Segmented<Options['readingDirection']>
              label={t('options.readingDirection.label')}
              value={o.readingDirection}
              disabled={locked}
              options={[
                { value: 'rtl', label: t('options.readingDirection.rtl') },
                { value: 'ltr', label: t('options.readingDirection.ltr') },
              ]}
              onChange={(readingDirection) => set({ readingDirection })}
            />
            <p className="hint">{t('options.readingDirection.hint')}</p>
          </div>
        )}

        <div className="field-stack">
          <Segmented<PackAs>
            label={t('options.packAs.label')}
            value={packAs}
            disabled={locked}
            options={[
              { value: 'chapters', label: t('options.packAs.chapters') },
              { value: 'parts', label: t('options.packAs.parts') },
              { value: 'volumes', label: t('options.packAs.volumes') },
              ...(mobile ? [] : [{ value: 'bundle' as PackAs, label: t('options.packAs.bundle') }]),
            ]}
            onChange={(packAs) => set({ packAs })}
          />
          <p className="hint">
            {packAs === 'volumes' && !state.loaded ? t('options.packHint.volumesNotLoaded') : hints[packAs]}
          </p>
          {/* Books opens each file as a book, so a per-chapter pack fills the shelf.
              The mobile app has no One file, so volumes is the way to fewer. */}
          {state.platform === 'ios' && o.format === 'epub' && (packAs === 'chapters' || packAs === 'parts') && (
            <p className="hint">{t('options.packHint.booksPerChapter')}</p>
          )}
        </div>
      </section>

      <section className="opt-group" aria-labelledby="opt-pages">
        <h3 id="opt-pages">{t('options.pages.title')}</h3>
        <fieldset className="field" disabled={locked}>
          <legend>{t('options.pages.convert')}</legend>
          <div className="check-row">
            <Check
              label={t('options.pages.avif')}
              checked={avif.checked}
              disabled={avif.disabled}
              onChange={(checked) => set({ convertImages: convertValueOf({ ...flags, avif: checked }) })}
            />
            <Check
              label={t('options.pages.webp')}
              checked={webp.checked}
              disabled={webp.disabled}
              onChange={(checked) => set({ convertImages: convertValueOf({ ...flags, webp: checked }) })}
            />
            <Check
              label={t('options.pages.svg')}
              checked={svg.checked}
              disabled={svg.disabled}
              onChange={(checked) => set({ convertImages: convertValueOf({ ...flags, svg: checked }) })}
            />
          </div>
          <p className="hint">
            {o.format === 'epub' ? avifEpubHint(t) : o.format === 'pdf' ? convertPdfHint(t) : t('options.pages.convertHint')}
          </p>
        </fieldset>

        <Switch
          label={t('options.pages.compress.label')}
          description={t('options.pages.compress.hint')}
          checked={o.compress}
          disabled={locked}
          onChange={(compress) => set({ compress })}
        />

        <TextField
          label={t('options.skipPages.label')}
          value={o.skipPages}
          placeholder={t('options.skipPages.placeholder', { example: '2,-1' })}
          mono
          disabled={locked}
          hint={t('options.skipPages.hint', { first: '2', last: '-1' })}
          onCommit={(skipPages) => onOptions({ skipPages })}
          onError={onError}
        />
      </section>

      <details className="opt-group advanced">
        <summary>
          <h3>{t('options.advanced.title')}</h3>
        </summary>
        <div className="opt-group-body">
          <TextField
            label={t('options.template.label')}
            value={o.filenameTemplate}
            placeholder={state.filenameTemplateDefault}
            mono
            disabled={locked}
            hint={<T k="options.template.hint" values={TEMPLATE_TOKENS} />}
            action={
              o.filenameTemplate !== state.filenameTemplateDefault && (
                <button
                  type="button"
                  className="btn ghost small icon-only"
                  aria-label={t('options.template.reset')}
                  title={t('options.template.reset')}
                  disabled={locked}
                  onClick={() => set({ filenameTemplate: state.filenameTemplateDefault })}
                >
                  <RefreshIcon />
                </button>
              )
            }
            onCommit={(filenameTemplate) => onOptions({ filenameTemplate })}
            onError={onError}
          />
          {state.filenameTemplateWarning && (
            <p className="hint warn-text" role="status">
              {state.filenameTemplateWarning}
            </p>
          )}
          <TextField
            label={t('options.pages.quality.label')}
            inputMode="numeric"
            value={String(o.jpegQuality)}
            mono
            disabled={locked}
            hint={t('options.pages.quality.hint')}
            onCommit={(text) => {
              const quality = Number(text);
              if (!Number.isInteger(quality) || quality < 1 || quality > 100) {
                return Promise.reject(new Error(t('options.pages.quality.invalid')));
              }
              return onOptions({ jpegQuality: quality });
            }}
            onError={onError}
          />
          <CountField
            label={t('options.concurrency.chapters.label')}
            hint={t('options.concurrency.chapters.hint')}
            value={String(o.concurrency)}
            min={1}
            max={5}
            disabled={locked}
            onCommit={(concurrency) => onOptions({ concurrency })}
            onError={onError}
          />
          <CountField
            label={t('options.concurrency.pages.label')}
            hint={t('options.concurrency.pages.hint')}
            value={String(o.concurrencyPages)}
            min={1}
            max={10}
            disabled={locked}
            onCommit={(concurrencyPages) => onOptions({ concurrencyPages })}
            onError={onError}
          />
          <CountField
            label={t('options.retry.label')}
            hint={t('options.retry.hint')}
            value={String(o.retry)}
            min={0}
            max={3}
            disabled={locked}
            onCommit={(retry) => onOptions({ retry })}
            onError={onError}
          />
          {!mobile && (
            <Switch
              label={t('options.browser.label')}
              description={browser.hint}
              checked={browser.checked}
              disabled={browser.disabled}
              onChange={(browserVisible) => set({ browserVisible })}
            />
          )}
        </div>
      </details>
    </div>
  );
}
