// The Defaults tab: the options every series takes unless its own settings say
// otherwise, written to the file's defaults block at once. Skip existing is locked
// on, Pack as has no "One file", and each field counts the series that set it.

import { useRef, useState, type ReactNode } from 'react';
import {
  avifEpubHint,
  avifSwitchOf,
  convertFlagsOf,
  convertPdfHint,
  convertValueOf,
  svgSwitchOf,
  webpSwitchOf,
} from './convertImages';
import { Check, Segmented, Switch, TextField } from './fields';
import { errorMessage } from './format';
import type { T as Translator } from './i18n';
import { T, useI18n } from './i18n/react';
import { FolderIcon } from './icons';
import { lockedAttrs, unlessLocked } from './library';
import { CountField, TEMPLATE_TOKENS } from './OptionsPanel';
import {
  defaultWrite,
  formatName,
  jpegQualityOf,
  keyOf,
  othersOwn,
  packAsWrite,
  type DefaultWrite,
  type LibraryPackAs,
} from './libraryOptions';
import type { DefaultWrites } from './useLibrary';
import type { Library, LibraryKey, Options } from './types';

interface Props {
  library: Library;
  /** The keys a library file can hold: each option's flag and its built-in value */
  keys: LibraryKey[];
  /** An update runs, so the options are locked */
  updating: boolean;
  /** A library write is pending, from any form: the form locks until it settles */
  writing?: boolean;
  writes: DefaultWrites;
  /** The last write's refusal, translated; '' when the last one went through */
  onError: (text: string) => void;
}

/** What each Pack as choice says, for the defaults: the volumes setting it writes */
function packHintsOf(t: Translator): Record<LibraryPackAs, string> {
  return {
    chapters: t('options.packHint.chapters'),
    parts: t('options.packHint.parts'),
    volumes: t('library.defaults.packHintVolumes'),
  };
}

export function LibraryDefaults({ library, keys, updating, writing = false, writes, onError }: Props) {
  const { t } = useI18n();
  const o = library.defaults.values;
  // the file or an update locks the form, and says so; a write in flight, or keys not read yet, locks it too but silently
  const [pending, setPending] = useState(false);
  const frozen = updating || library.error !== null;
  const locked = frozen || writing || pending || keys.length === 0;
  const busy = useRef(false);
  const hints = packHintsOf(t);
  const flags = convertFlagsOf(o.convertImages);
  const avif = avifSwitchOf(flags, o.format);
  const webp = webpSwitchOf(flags, o.format);
  const svg = svgSwitchOf(flags, o.format);

  /** Runs a write, one at a time; a refusal rejects, so the control it came from can show it */
  const write = async (run: () => Promise<unknown>): Promise<void> => {
    if (busy.current) return;
    busy.current = true;
    setPending(true);
    try {
      await run();
      onError('');
    } finally {
      busy.current = false;
      setPending(false);
    }
  };

  /** Applies a write made from a key: an empty value clears it, so the built-in one applies */
  const apply = (w: DefaultWrite) =>
    write(() => (w.clear ? writes.clearDefault(w.key) : writes.setDefault(w.key, w.value)));

  /** The value of an option as the file writes it. A key the file lists nowhere can't be written */
  const put = (field: keyof Options, value: string): Promise<void> => {
    const key = keyOf(keys, field);
    if (key === undefined) return Promise.resolve();

    return apply(value === '' ? { clear: true, key: key.name } : defaultWrite(key.name, value, key.default));
  };

  /** A control that doesn't wait on its write: a refusal goes to the banner */
  const change = (field: keyof Options, value: string) => {
    put(field, value).catch((e: unknown) => onError(errorMessage(e, t)));
  };

  const builtin = (field: keyof Options): string => keyOf(keys, field)?.default ?? '';
  /** How many series set the option themselves, as a note on the field (under the choices, for a choice); undefined when none does */
  const note = (field: keyof Options): ReactNode => {
    const count = othersOwn(library.entries, field);

    return count > 0 ? <span className="others-own">{t('library.defaults.othersOwn', { count })}</span> : undefined;
  };

  const chooseFolder = () => {
    write(() => writes.chooseFolder(t('library.defaults.folderDialogTitle'))).catch((e: unknown) =>
      onError(errorMessage(e, t)),
    );
  };

  const convertNote = note('convertImages');

  const choosePackAs = (packAs: LibraryPackAs) => {
    apply(packAsWrite(packAs)).catch((e: unknown) => onError(errorMessage(e, t)));
  };

  return (
    <div className="options">
      {frozen && (
        <p className="locked-note" role="status">
          {library.error !== null ? t('library.defaults.lockedUnreadable') : t('library.defaults.lockedUpdating')}
        </p>
      )}

      <section className="opt-group" aria-labelledby="ld-save">
        <h3 id="ld-save">{t('library.defaults.saveTitle')}</h3>
        <div className="field">
          <span className="label" id="ld-folder-label">
            {t('options.save.folder')}
          </span>
          <div className="folder">
            <span className="folder-path mono" title={o.outputDir} aria-labelledby="ld-folder-label">
              <FolderIcon size={14} />
              <span className="folder-text">
                <bdi>{o.outputDir || t('options.save.notSet')}</bdi>
              </span>
            </span>
            <button
              type="button"
              className="btn small"
              {...lockedAttrs(locked)}
              onClick={unlessLocked(locked, chooseFolder)}
            >
              {t('options.save.browse')}
            </button>
          </div>
        </div>

        <Switch
          label={t('options.seriesFolder.label')}
          description={t('options.seriesFolder.hint')}
          checked={o.seriesFolder}
          locked={locked}
          onChange={(on) => change('seriesFolder', String(on))}
        />

        <Switch
          label={t('options.skipExisting.label')}
          description={t('library.defaults.skipExistingHint')}
          checked
          disabled
          onChange={() => undefined}
        />

        <Segmented<Options['format']>
          label={t('options.format.label')}
          value={o.format}
          locked={locked}
          note={note('format')}
          options={[
            { value: 'cbz', label: formatName('cbz', t) },
            { value: 'cbr', label: formatName('cbr', t) },
            { value: 'raw', label: formatName('raw', t) },
            { value: 'epub', label: formatName('epub', t) },
            { value: 'pdf', label: formatName('pdf', t) },
          ]}
          onChange={(format) => change('format', format)}
        />

        {(o.format === 'epub' || o.format === 'pdf') && (
          <div className="field-stack">
            <Segmented<Options['readingDirection']>
              label={t('options.readingDirection.label')}
              value={o.readingDirection}
              locked={locked}
              note={note('readingDirection')}
              options={[
                { value: 'rtl', label: t('options.readingDirection.rtl') },
                { value: 'ltr', label: t('options.readingDirection.ltr') },
              ]}
              onChange={(direction) => change('readingDirection', direction)}
            />
            <p className="hint">{t('options.readingDirection.hint')}</p>
          </div>
        )}

        <div className="field-stack">
          <Segmented<LibraryPackAs>
            label={t('options.packAs.label')}
            value={o.packAs as LibraryPackAs}
            locked={locked}
            note={note('packAs')}
            options={[
              { value: 'chapters', label: t('options.packAs.chapters') },
              { value: 'parts', label: t('options.packAs.parts') },
              { value: 'volumes', label: t('options.packAs.volumes') },
            ]}
            onChange={choosePackAs}
          />
          <p className="hint">{hints[o.packAs as LibraryPackAs] ?? ''}</p>
        </div>
      </section>

      <section className="opt-group" aria-labelledby="ld-filter">
        <h3 id="ld-filter">{t('library.defaults.filterTitle')}</h3>
        <TextField
          label={t('library.defaults.language')}
          value={o.language}
          placeholder={t('library.defaults.siteDefault')}
          locked={locked}
          note={note('language')}
          onCommit={(value) => put('language', value)}
          onError={onError}
        />
        <TextField
          label={t('library.defaults.scanlator')}
          value={o.scanlator}
          placeholder={t('filters.allGroups')}
          locked={locked}
          note={note('scanlator')}
          onCommit={(value) => put('scanlator', value)}
          onError={onError}
        />
      </section>

      <section className="opt-group" aria-labelledby="ld-pages">
        <h3 id="ld-pages">{t('options.pages.title')}</h3>
        <fieldset className="field" aria-disabled={locked || undefined}>
          <legend>{t('options.pages.convert')}</legend>
          <div className="check-row">
            <Check
              label={t('options.pages.avif')}
              checked={avif.checked}
              disabled={avif.disabled}
              locked={locked}
              onChange={(on) => change('convertImages', convertValueOf({ ...flags, avif: on }))}
            />
            <Check
              label={t('options.pages.webp')}
              checked={webp.checked}
              disabled={webp.disabled}
              locked={locked}
              onChange={(on) => change('convertImages', convertValueOf({ ...flags, webp: on }))}
            />
            <Check
              label={t('options.pages.svg')}
              checked={svg.checked}
              disabled={svg.disabled}
              locked={locked}
              onChange={(on) => change('convertImages', convertValueOf({ ...flags, svg: on }))}
            />
          </div>
          <p className="hint">
            {o.format === 'epub'
              ? avifEpubHint(t)
              : o.format === 'pdf'
                ? convertPdfHint(t)
                : t('options.pages.convertHint')}
          </p>
          {convertNote !== undefined && <p className="hint">{convertNote}</p>}
        </fieldset>

        <Switch
          label={t('options.pages.compress.label')}
          description={t('options.pages.compress.hint')}
          checked={o.compress}
          locked={locked}
          onChange={(on) => change('compress', String(on))}
        />

        <TextField
          label={t('options.skipPages.label')}
          value={o.skipPages}
          placeholder={t('options.skipPages.placeholder', { example: '2,-1' })}
          mono
          locked={locked}
          note={note('skipPages')}
          hint={t('options.skipPages.hint', { first: '2', last: '-1' })}
          onCommit={(value) => put('skipPages', value)}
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
            placeholder={builtin('filenameTemplate')}
            mono
            locked={locked}
            note={note('filenameTemplate')}
            hint={<T k="options.template.hint" values={TEMPLATE_TOKENS} />}
            onCommit={(value) => put('filenameTemplate', value)}
            onError={onError}
          />
          <TextField
            label={t('options.pages.quality.label')}
            inputMode="numeric"
            value={String(o.jpegQuality)}
            mono
            locked={locked}
            note={note('jpegQuality')}
            hint={t('options.pages.quality.hint')}
            onCommit={(text) => {
              const quality = jpegQualityOf(text);
              if (quality === null) {
                return Promise.reject(new Error(t('options.pages.quality.invalid')));
              }
              return put('jpegQuality', quality);
            }}
            onError={onError}
          />
          <CountField
            label={t('options.concurrency.chapters.label')}
            hint={t('options.concurrency.chapters.hint')}
            value={String(o.concurrency)}
            min={1}
            max={5}
            locked={locked}
            note={note('concurrency')}
            onClear={() => put('concurrency', '')}
            onCommit={(value) => put('concurrency', String(value))}
            onError={onError}
          />
          <CountField
            label={t('options.concurrency.pages.label')}
            hint={t('options.concurrency.pages.hint')}
            value={String(o.concurrencyPages)}
            min={1}
            max={10}
            locked={locked}
            note={note('concurrencyPages')}
            onClear={() => put('concurrencyPages', '')}
            onCommit={(value) => put('concurrencyPages', String(value))}
            onError={onError}
          />
          <CountField
            label={t('options.retry.label')}
            hint={t('options.retry.hint')}
            value={String(o.retry)}
            min={0}
            max={3}
            locked={locked}
            note={note('retry')}
            onClear={() => put('retry', '')}
            onCommit={(value) => put('retry', String(value))}
            onError={onError}
          />
          <Switch
            label={t('options.browser.label')}
            description={t('options.browser.hint')}
            checked={o.browserVisible}
            locked={locked}
            onChange={(on) => change('browserVisible', String(on))}
          />
        </div>
      </details>
    </div>
  );
}
