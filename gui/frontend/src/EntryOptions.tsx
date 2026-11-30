// One series' own options, under its row. Each option shows the value in force: an
// own one says Set here (with a reset to the default), else the library's default
// shows dashed. Writes go one at a time and lock the panel; a refusal keeps the
// file's value, since the controls are drawn from the library.

import { useRef, useState, type ReactNode } from 'react';
import {
  avifEpubHint,
  avifSwitchOf,
  convertFlagsOf,
  convertPdfHint,
  convertValueOf,
  webpSwitchOf,
} from './convertImages';
import { Check, Legend, Segmented, Switch, TextField } from './fields';
import { errorMessage } from './format';
import { T, useI18n } from './i18n/react';
import { RefreshIcon } from './icons';
import { lockedAttrs, seriesName, unlessLocked } from './library';
import { TEMPLATE_TOKENS } from './OptionsPanel';
import {
  entryTextWrite,
  entryVolumesValue,
  formatName,
  inForce,
  jpegQualityOf,
  keyOf,
  valueText,
  type LibraryPackAs,
} from './libraryOptions';
import type { EntryWrites } from './useLibrary';
import type { Library, LibraryEntry, LibraryKey, Options } from './types';

interface Props {
  library: Library;
  entry: LibraryEntry;
  /** The keys a library file can hold: each option's flag name */
  keys: LibraryKey[];
  /** An update runs, so the options are locked */
  updating: boolean;
  writes: EntryWrites;
  /** The last write's refusal, translated; '' when the last one went through */
  onError: (text: string) => void;
}

/** The class of an option's field: the series' own ones are marked, the wide ones take a row */
function ofieldClass(own: boolean, wide = false): string {
  return `ofield${own ? ' own' : ''}${wide ? ' wide' : ''}`;
}

export function EntryOptions({ library, entry, keys, updating, writes, onError }: Props) {
  const { t } = useI18n();
  // a write in flight locks the panel too, silently, as the defaults form does
  const [pending, setPending] = useState(false);
  const busy = useRef(false);
  const panel = useRef<HTMLDivElement>(null);
  const frozen = updating || library.error !== null;
  const locked = frozen || pending || keys.length === 0;
  const defaults = library.defaults.values;

  const own = (field: keyof Options | 'volumes'): boolean => entry.own.includes(field);
  const shown = <F extends keyof Options>(field: F) => inForce(entry, defaults, field);
  const format = shown('format');
  const packAs = shown('packAs') as LibraryPackAs;
  // the volumes box: the series' own ranges, else empty when its own spec is auto, parts or no, else the defaults' ranges
  const ownRanges = own('volumes');
  const ranges = ownRanges ? entry.volumes : own('packAs') ? '' : library.defaults.volumes;
  const flags = convertFlagsOf(shown('convertImages'));
  const avif = avifSwitchOf(flags, format);
  const webp = webpSwitchOf(flags, format);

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

  /** Moves the focus to a field's control: a reset takes its button away, so the focus would be lost */
  const focusField = (field: string) => {
    const scope = panel.current;
    const el =
      scope?.querySelector<HTMLInputElement>(`[data-field="${field}"] input:checked`) ??
      scope?.querySelector<HTMLInputElement>(`[data-field="${field}"] input`);
    el?.focus();
  };

  /** Runs a control's write: a refusal goes to the banner, and the control shows the file's value again */
  const act = (run: () => Promise<unknown>, refocus?: string) => {
    write(run).then(
      () => {
        if (refocus !== undefined) focusField(refocus);
      },
      (e: unknown) => onError(errorMessage(e, t)),
    );
  };

  /** Sets an option of this series to value, or clears it (null) so the library's default applies. A key the file has no name for does nothing */
  const request = (field: keyof Options, value: string | null): Promise<unknown> => {
    const key = keyOf(keys, field);
    if (key === undefined) return Promise.resolve();

    return value === null ? writes.clearOption(entry.id, key.name) : writes.setOption(entry.id, key.name, value);
  };

  /** A text box's write: an empty box clears the series' own value. The promise rejects on a refusal, so the box can show it */
  const putText = (field: keyof Options, text: string): Promise<void> => {
    const w = entryTextWrite(text);

    return write(() => request(field, w.clear ? null : w.value));
  };

  /** The volumes box: an empty box is the site's own volumes (auto), which keeps the series packing volumes */
  const putVolumes = (text: string): Promise<void> => {
    const ranges = text.trim();

    return write(() => request('packAs', ranges === '' ? 'auto' : ranges));
  };

  const packAsText = (value: LibraryPackAs): string => {
    switch (value) {
      case 'chapters':
        return t('options.packAs.chapters');
      case 'parts':
        return t('options.packAs.parts');
      case 'volumes':
        return t('options.packAs.volumes');
    }
  };

  /** The value a default stands for, as the reset button names it */
  const defaultText = (field: keyof Options): string => {
    const value = defaults[field];
    if (typeof value === 'boolean') return value ? t('library.own.on') : t('library.own.off');
    if (field === 'packAs') return packAsText(value as LibraryPackAs);

    return valueText(value) || t('library.own.none');
  };

  /**
   * An option's tag and reset, on its label's line: Set here with a reset to the default when the series
   * sets it, else the default's tag. A reset refocuses the field, as its button leaves with the tag.
   */
  const slotOf = (isOwn: boolean, label: string, value: string, tag: string, onReset: () => void): ReactNode =>
    isOwn ? (
      <>
        <span className="own-tag">{t('library.own.setHere')}</span>
        <button
          type="button"
          className="btn ghost small icon-only reset"
          {...lockedAttrs(locked)}
          aria-label={t('library.own.reset', { name: label, value })}
          title={t('library.own.resetTitle', { value })}
          onClick={unlessLocked(locked, onReset)}
        >
          <RefreshIcon size={13} />
        </button>
      </>
    ) : (
      <span className="inherit-tag">{tag}</span>
    );

  /** The reset of a field: its flag cleared, and the field refocused */
  const resetOf = (field: keyof Options) => () => act(() => request(field, null), field);

  const advancedOwn = ['convertImages', 'compress', 'jpegQuality', 'filenameTemplate', 'seriesFolder'].filter((name) =>
    own(name as keyof Options),
  ).length;
  const extras = entry.extra;
  const none = !entry.own.length;
  const hintOf = format === 'epub' ? avifEpubHint(t) : format === 'pdf' ? convertPdfHint(t) : t('options.pages.convertHint');

  return (
    <div
      className="entry-panel"
      id={`library-own-${entry.id}`}
      role="group"
      aria-label={t('library.entry.optionsTitle', { name: seriesName(entry) })}
      ref={panel}
    >
      <p className="hint">{t('library.own.hint')}</p>
      <div className="own-grid">
        <div className={ofieldClass(own('language'))} data-field="language">
          <TextField
            label={t('library.defaults.language')}
            value={own('language') ? String(entry.values.language) : ''}
            placeholder={defaults.language || t('library.own.siteDefault')}
            locked={locked}
            note={slotOf(
              own('language'),
              t('library.defaults.language'),
              defaults.language || t('library.own.siteDefault'),
              t('library.own.libraryDefault'),
              resetOf('language'),
            )}
            onCommit={(value) => putText('language', value)}
            onError={onError}
          />
        </div>

        <div className={ofieldClass(own('scanlator'))} data-field="scanlator">
          <TextField
            label={t('library.defaults.scanlator')}
            value={own('scanlator') ? String(entry.values.scanlator) : ''}
            placeholder={defaults.scanlator || t('library.own.all')}
            locked={locked}
            note={slotOf(
              own('scanlator'),
              t('library.defaults.scanlator'),
              defaults.scanlator || t('library.own.all'),
              t('library.own.libraryDefault'),
              resetOf('scanlator'),
            )}
            onCommit={(value) => putText('scanlator', value)}
            onError={onError}
          />
        </div>

        <div className={ofieldClass(own('format'), true)} data-field="format">
          <Segmented<Options['format']>
            label={t('options.format.label')}
            value={format}
            inherited={!own('format')}
            locked={locked}
            slot={slotOf(own('format'), t('options.format.label'), formatName(defaults.format, t), t('library.own.libraryDefault'), resetOf('format'))}
            options={[
              { value: 'cbz', label: formatName('cbz', t) },
              { value: 'cbr', label: formatName('cbr', t) },
              { value: 'raw', label: formatName('raw', t) },
              { value: 'epub', label: formatName('epub', t) },
              { value: 'pdf', label: formatName('pdf', t) },
            ]}
            onChange={(next) => act(() => request('format', next))}
          />
        </div>

        {(format === 'epub' || format === 'pdf') && (
          <div className={ofieldClass(own('readingDirection'), true)} data-field="readingDirection">
            <Segmented<Options['readingDirection']>
              label={t('options.readingDirection.label')}
              value={shown('readingDirection')}
              inherited={!own('readingDirection')}
              locked={locked}
              slot={slotOf(
                own('readingDirection'),
                t('options.readingDirection.label'),
                defaultText('readingDirection'),
                t('library.own.libraryDefault'),
                resetOf('readingDirection'),
              )}
              options={[
                { value: 'rtl', label: t('options.readingDirection.rtl') },
                { value: 'ltr', label: t('options.readingDirection.ltr') },
              ]}
              onChange={(next) => act(() => request('readingDirection', next))}
            />
          </div>
        )}

        <div className={ofieldClass(own('packAs'), true)} data-field="packAs">
          <Segmented<LibraryPackAs>
            label={t('options.packAs.label')}
            value={packAs}
            inherited={!own('packAs')}
            locked={locked}
            slot={slotOf(own('packAs'), t('options.packAs.label'), defaultText('packAs'), t('library.own.libraryDefault'), resetOf('packAs'))}
            options={[
              { value: 'chapters', label: t('options.packAs.chapters') },
              { value: 'parts', label: t('options.packAs.parts') },
              { value: 'volumes', label: t('options.packAs.volumes') },
            ]}
            onChange={(next) => act(() => request('packAs', entryVolumesValue(next, ranges)))}
          />
        </div>

        {packAs === 'volumes' && (
          <div className={ofieldClass(own('packAs') || ownRanges, true)} data-field="volumes">
            <TextField
              label={t('library.own.volumesLabel')}
              value={ranges}
              placeholder={t('library.own.volumesPlaceholder')}
              mono
              locked={locked}
              hint={<T k="library.own.volumesHint" />}
              note={slotOf(
                ownRanges,
                t('library.own.volumesLabel'),
                library.defaults.volumes || t('library.own.volumesPlaceholder'),
                own('packAs') ? t('library.own.thisSeriesOnly') : t('library.own.libraryDefault'),
                () => act(() => request('packAs', null), 'volumes'),
              )}
              onCommit={putVolumes}
              onError={onError}
            />
          </div>
        )}

        <div className={ofieldClass(own('skipPages'), true)} data-field="skipPages">
          <TextField
            label={t('options.skipPages.label')}
            value={own('skipPages') ? String(entry.values.skipPages) : ''}
            placeholder={defaults.skipPages || t('library.own.none')}
            mono
            locked={locked}
            note={slotOf(
              own('skipPages'),
              t('options.skipPages.label'),
              defaults.skipPages || t('library.own.none'),
              t('library.own.libraryDefault'),
              resetOf('skipPages'),
            )}
            onCommit={(value) => putText('skipPages', value)}
            onError={onError}
          />
        </div>
      </div>

      <details className="advanced own-adv" open={advancedOwn > 0 || undefined}>
        <summary>
          <h3>
            {t('options.advanced.title')}
            {advancedOwn > 0 && ` · ${t('library.own.advancedSet', { count: advancedOwn })}`}
          </h3>
        </summary>
        <div className="own-grid">
          <div className={ofieldClass(own('convertImages'), true)} data-field="convertImages">
            <fieldset className="field" aria-disabled={locked || undefined}>
              <Legend
                label={t('options.pages.convert')}
                slot={slotOf(
                  own('convertImages'),
                  t('options.pages.convert'),
                  defaultText('convertImages'),
                  t('library.own.libraryDefault'),
                  resetOf('convertImages'),
                )}
              />
              <div className="check-row">
                <Check
                  label={t('options.pages.avif')}
                  checked={avif.checked}
                  disabled={avif.disabled}
                  locked={locked}
                  onChange={(on) => act(() => request('convertImages', convertValueOf({ ...flags, avif: on })))}
                />
                <Check
                  label={t('options.pages.webp')}
                  checked={webp.checked}
                  disabled={webp.disabled}
                  locked={locked}
                  onChange={(on) => act(() => request('convertImages', convertValueOf({ ...flags, webp: on })))}
                />
              </div>
              <p className="hint">{hintOf}</p>
            </fieldset>
          </div>

          <div className={ofieldClass(own('compress'))} data-field="compress">
            <Switch
              label={t('options.pages.compress.label')}
              description={t('options.pages.compress.hint')}
              checked={shown('compress')}
              locked={locked}
              slot={slotOf(
                own('compress'),
                t('options.pages.compress.label'),
                defaultText('compress'),
                t('library.own.libraryDefault'),
                resetOf('compress'),
              )}
              onChange={(on) => act(() => request('compress', String(on)))}
            />
          </div>

          <div className={ofieldClass(own('jpegQuality'))} data-field="jpegQuality">
            <TextField
              label={t('options.pages.quality.label')}
              value={own('jpegQuality') ? String(entry.values.jpegQuality) : ''}
              placeholder={String(defaults.jpegQuality)}
              mono
              locked={locked}
              hint={t('options.pages.quality.hint')}
              note={slotOf(
                own('jpegQuality'),
                t('options.pages.quality.label'),
                String(defaults.jpegQuality),
                t('library.own.libraryDefault'),
                resetOf('jpegQuality'),
              )}
              onCommit={(text) => {
                const quality = jpegQualityOf(text);
                if (quality === null) {
                  return Promise.reject(new Error(t('options.pages.quality.invalid')));
                }

                return putText('jpegQuality', quality);
              }}
              onError={onError}
            />
          </div>

          <div className={ofieldClass(own('filenameTemplate'), true)} data-field="filenameTemplate">
            <TextField
              label={t('options.template.label')}
              value={own('filenameTemplate') ? String(entry.values.filenameTemplate) : ''}
              placeholder={defaults.filenameTemplate}
              mono
              locked={locked}
              hint={<T k="options.template.hint" values={TEMPLATE_TOKENS} />}
              note={slotOf(
                own('filenameTemplate'),
                t('options.template.label'),
                defaults.filenameTemplate,
                t('library.own.libraryDefault'),
                resetOf('filenameTemplate'),
              )}
              onCommit={(value) => putText('filenameTemplate', value)}
              onError={onError}
            />
          </div>

          <div className={ofieldClass(own('seriesFolder'), true)} data-field="seriesFolder">
            <Switch
              label={t('options.seriesFolder.label')}
              description={t('options.seriesFolder.hint')}
              checked={shown('seriesFolder')}
              locked={locked}
              slot={slotOf(
                own('seriesFolder'),
                t('options.seriesFolder.label'),
                defaultText('seriesFolder'),
                t('library.own.libraryDefault'),
                resetOf('seriesFolder'),
              )}
              onChange={(on) => act(() => request('seriesFolder', String(on)))}
            />
          </div>
        </div>
      </details>

      <div className="panel-foot">
        <p className="hint">
          {extras.length > 0 && (
            <span className="also-set">
              {t('library.own.alsoSet', { keys: extras.map((x) => `${x.key}: ${x.value}`).join(', ') })}
            </span>
          )}
        </p>
        <button
          type="button"
          className="btn small ghost"
          title={t('library.own.resetAllTitle')}
          {...lockedAttrs(locked || none)}
          onClick={unlessLocked(locked || none, () => act(() => writes.clearOptions(entry.id)))}
        >
          {t('library.own.resetAll')}
        </button>
      </div>
    </div>
  );
}
