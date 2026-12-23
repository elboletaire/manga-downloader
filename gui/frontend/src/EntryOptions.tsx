// One series' own options, under its row. An option the series sets shows Set here
// with a reset to the default; one it doesn't set shows the library's default, dashed.
// Writes lock every Library form while they run; a refusal keeps the file's value.

import { useEffect, useRef, type ReactNode } from 'react';
import {
  avifEpubHint,
  avifSwitchOf,
  convertFlagsOf,
  convertPdfHint,
  convertValueOf,
  svgSwitchOf,
  webpSwitchOf,
} from './convertImages';
import { Check, Legend, Segmented, Switch, TextField } from './fields';
import { errorMessage } from './format';
import { T, useI18n } from './i18n/react';
import { RefreshIcon } from './icons';
import { lockedAttrs, seriesName, unlessLocked } from './library';
import { CountField, TEMPLATE_TOKENS } from './OptionsPanel';
import {
  chaptersFirst,
  entryTextWrite,
  entryVolumesValue,
  formatName,
  inForce,
  jpegQualityOf,
  keyOf,
  shouldRefocus,
  valueText,
  type LibraryPackAs,
} from './libraryOptions';
import { FilesOnDisk, type EntryFiles } from './FilesOnDisk';
import type { EntryWrites } from './useLibrary';
import type { Library, LibraryEntry, LibraryKey, Options } from './types';

interface Props {
  library: Library;
  entry: LibraryEntry;
  /** The keys a library file can hold: each option's flag name */
  keys: LibraryKey[];
  /** An update runs, so the options are locked */
  updating: boolean;
  /** A library write is pending, from any form: the panel locks until it settles */
  writing: boolean;
  writes: EntryWrites;
  /** The calls the Files on disk section makes */
  files: EntryFiles;
  /** The last write's refusal, translated; '' when the last one went through */
  onError: (text: string) => void;
}

/**
 * The options Reset all clears: mirrors panelKeys in gui/library.go (every control but output-dir,
 * which the panel has no folder control for). browserVisible has no control here, but Go clears it.
 */
const CLEARABLE: string[] = [
  'chapters',
  'language',
  'scanlator',
  'format',
  'readingDirection',
  'packAs',
  'skipPages',
  'convertImages',
  'compress',
  'jpegQuality',
  'concurrency',
  'concurrencyPages',
  'retry',
  'filenameTemplate',
  'seriesFolder',
  'browserVisible',
];

/** The class of an option's field: the series' own ones are marked, the wide ones take a row */
function ofieldClass(own: boolean, wide = false): string {
  return `ofield${own ? ' own' : ''}${wide ? ' wide' : ''}`;
}

export function EntryOptions({ library, entry, keys, updating, writing, writes, files, onError }: Props) {
  const { t } = useI18n();
  const busy = useRef(false);
  const panel = useRef<HTMLDivElement>(null);
  // the fields to focus once the write they came from settles: a reset takes its button away
  const refocus = useRef<{ fields: string[]; asked: Element | null } | null>(null);
  const frozen = updating || library.error !== null;
  const locked = frozen || writing || keys.length === 0;
  const defaults = library.defaults.values;

  const own = (field: keyof Options | 'volumes' | 'chapters'): boolean => entry.own.includes(field);
  const shown = <F extends keyof Options>(field: F) => inForce(entry, defaults, field);
  const format = shown('format');
  const packAs = shown('packAs') as LibraryPackAs;
  // the volumes in force: the series' own ranges, none when its own spec is auto, parts or no, else the defaults' ranges
  const ownRanges = own('volumes');
  const rangesInForce = ownRanges ? entry.volumes : own('packAs') ? '' : library.defaults.volumes;
  // a series that doesn't set its pack as shows the defaults' ranges as the box's placeholder
  const inheritedRanges = own('packAs') ? '' : library.defaults.volumes;
  const flags = convertFlagsOf(shown('convertImages'));
  const avif = avifSwitchOf(flags, format);
  const webp = webpSwitchOf(flags, format);
  const svg = svgSwitchOf(flags, format);

  const write = async (run: () => Promise<unknown>): Promise<void> => {
    if (busy.current) return;
    busy.current = true;
    try {
      await run();
      onError('');
    } finally {
      busy.current = false;
    }
  };

  /** Focuses the first of the fields that is still drawn; the field a reset removed is skipped */
  const focusFirst = (fields: string[]) => {
    const scope = panel.current;
    for (const field of fields) {
      const el =
        scope?.querySelector<HTMLInputElement>(`[data-field="${field}"] input:checked`) ??
        scope?.querySelector<HTMLInputElement>(`[data-field="${field}"] input`);
      if (el) {
        el.focus();
        return;
      }
    }
  };

  // runs after each render, so the focus moves once the write has settled and the field is drawn again
  useEffect(() => {
    if (writing || refocus.current === null) return;
    const { fields, asked } = refocus.current;
    refocus.current = null;
    // the focus may have moved on while the write ran: only a spot the request left it in gets it back
    const active = document.activeElement === document.body ? null : document.activeElement;
    if (shouldRefocus(asked, active)) {
      focusFirst(fields);
    }
  });

  /** Runs a control's write: a refusal goes to the banner, and the control shows the file's value again */
  const act = (run: () => Promise<unknown>, refocusOn?: string[]) => {
    const active = document.activeElement;
    refocus.current = refocusOn ? { fields: refocusOn, asked: active === document.body ? null : active } : null;
    write(run).catch((e: unknown) => onError(errorMessage(e, t)));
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

  /** The chapters box: an empty box clears the series' own range, so every chapter is downloaded */
  const putChapters = (text: string): Promise<void> => {
    const w = entryTextWrite(text);

    return write(() => (w.clear ? writes.clearOption(entry.id, 'chapters') : writes.setOption(entry.id, 'chapters', w.value)));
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

  /** The volumes a box's reset goes back to: the defaults' ranges when they pack volumes, else their pack as */
  const defaultVolumesText =
    defaults.packAs === 'volumes' ? library.defaults.volumes || t('library.own.volumesPlaceholder') : defaultText('packAs');

  /**
   * An option's tag and reset, on its label's line: Set here with a reset to the default when the series
   * sets it, else the default's tag. resetText names a reset whose default has no value, as the chapters' does.
   */
  const slotOf = (
    isOwn: boolean,
    label: string,
    value: string,
    tag: string,
    onReset: () => void,
    resetText?: { aria: string; title: string },
  ): ReactNode =>
    isOwn ? (
      <>
        <span className="own-tag">{t('library.own.setHere')}</span>
        <button
          type="button"
          className="btn ghost small icon-only reset"
          {...lockedAttrs(locked)}
          aria-label={resetText?.aria ?? t('library.own.reset', { name: label, value })}
          title={resetText?.title ?? t('library.own.resetTitle', { value })}
          onClick={unlessLocked(locked, onReset)}
        >
          <RefreshIcon size={13} />
        </button>
      </>
    ) : (
      <span className="inherit-tag">{tag}</span>
    );

  /** The reset of a field: its flag cleared, and the field refocused */
  const resetOf = (field: keyof Options) => () => act(() => request(field, null), [field]);
  const resetChapters = () => act(() => writes.clearOption(entry.id, 'chapters'), ['chapters']);

  // the range's lowest start against the cache's latest chapter: nothing listed yet from there
  const chaptersFrom = chaptersFirst(entry.chapterRange);
  const noneYet = chaptersFrom !== null && entry.latest > 0 && entry.latest < chaptersFrom;

  const advancedOwn = [
    'convertImages',
    'compress',
    'jpegQuality',
    'concurrency',
    'concurrencyPages',
    'retry',
    'filenameTemplate',
    'seriesFolder',
  ].filter((name) => own(name as keyof Options)).length;
  // what the panel can't set is listed as the file has it: output-dir, the one key with no control here
  const keptOutputDir = own('outputDir') ? `output-dir: ${entry.values.outputDir}` : '';
  const clearable = entry.own.some((name) => CLEARABLE.includes(name));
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
        <div className={ofieldClass(own('chapters'))} data-field="chapters">
          <TextField
            label={t('library.own.chaptersLabel')}
            value={own('chapters') ? entry.chapterRange : ''}
            placeholder={t('library.own.chaptersPlaceholder')}
            mono
            locked={locked}
            hint={
              <>
                <T k="library.own.chaptersHint" />
                {noneYet && <> {t('library.own.chaptersNoneYet', { from: chaptersFrom, latest: entry.latest })}</>}
              </>
            }
            note={slotOf(own('chapters'), t('library.own.chaptersLabel'), '', t('library.own.thisSeriesOnly'), resetChapters, {
              aria: t('library.own.chaptersReset'),
              title: t('library.own.chaptersResetTitle'),
            })}
            onCommit={putChapters}
            onError={onError}
          />
        </div>

        <div className={ofieldClass(own('skipPages'))} data-field="skipPages">
          <TextField
            label={t('options.skipPages.label')}
            value={own('skipPages') ? String(entry.values.skipPages) : ''}
            placeholder={defaults.skipPages || t('library.own.none')}
            mono
            locked={locked}
            hint={t('options.skipPages.hint', { first: '2', last: '-1' })}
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
            slot={slotOf(
              own('format'),
              t('options.format.label'),
              formatName(defaults.format, t),
              t('library.own.libraryDefault'),
              resetOf('format'),
            )}
            options={[
              { value: 'cbz', label: formatName('cbz', t) },
              { value: 'cbr', label: formatName('cbr', t) },
              { value: 'raw', label: formatName('raw', t) },
              { value: 'epub', label: formatName('epub', t) },
              { value: 'pdf', label: formatName('pdf', t) },
            ]}
            onChange={(next) => act(() => request('format', next))}
            onPick={(next) => act(() => request('format', next))}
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
              onPick={(next) => act(() => request('readingDirection', next))}
            />
          </div>
        )}

        <div className={ofieldClass(own('packAs'), true)} data-field="packAs">
          <Segmented<LibraryPackAs>
            label={t('options.packAs.label')}
            value={packAs}
            inherited={!own('packAs')}
            locked={locked}
            slot={slotOf(
              own('packAs'),
              t('options.packAs.label'),
              defaultText('packAs'),
              t('library.own.libraryDefault'),
              resetOf('packAs'),
            )}
            options={[
              { value: 'chapters', label: t('options.packAs.chapters') },
              { value: 'parts', label: t('options.packAs.parts') },
              { value: 'volumes', label: t('options.packAs.volumes') },
            ]}
            onChange={(next) => act(() => request('packAs', entryVolumesValue(next, rangesInForce)))}
            onPick={(next) => act(() => request('packAs', entryVolumesValue(next, rangesInForce)))}
          />
        </div>

        {packAs === 'volumes' && (
          <div className={ofieldClass(own('packAs') || ownRanges, true)} data-field="volumes">
            <TextField
              label={t('library.own.volumesLabel')}
              value={ownRanges ? entry.volumes : ''}
              placeholder={inheritedRanges || t('library.own.volumesPlaceholder')}
              mono
              locked={locked}
              hint={
                <>
                  <T k="library.own.volumesHint" />
                  {entry.chapterRange !== '' && <> {t('library.own.volumesRangeHint')}</>}
                </>
              }
              note={slotOf(
                ownRanges,
                t('library.own.volumesLabel'),
                defaultVolumesText,
                own('packAs') ? t('library.own.thisSeriesOnly') : t('library.own.libraryDefault'),
                () => act(() => request('packAs', null), ['volumes', 'packAs']),
              )}
              onCommit={putVolumes}
              onError={onError}
            />
          </div>
        )}
      </div>

      <details className="advanced own-adv" open={advancedOwn > 0 || undefined}>
        <summary>
          <h3>
            {advancedOwn > 0
              ? `${t('options.advanced.title')} · ${t('library.own.advancedSet', { count: advancedOwn })}`
              : t('options.advanced.title')}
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
                <Check
                  label={t('options.pages.svg')}
                  checked={svg.checked}
                  disabled={svg.disabled}
                  locked={locked}
                  onChange={(on) => act(() => request('convertImages', convertValueOf({ ...flags, svg: on })))}
                />
              </div>
              <p className="hint">{hintOf}</p>
            </fieldset>
          </div>

          <div className={ofieldClass(own('compress'))} data-field="compress">
            <Switch
              label={t('options.pages.compress.label')}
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

          <div className={ofieldClass(own('concurrency'))} data-field="concurrency">
            <CountField
              label={t('options.concurrency.chapters.label')}
              hint={t('options.concurrency.chapters.hint')}
              value={own('concurrency') ? String(entry.values.concurrency) : ''}
              min={1}
              max={5}
              placeholder={String(defaults.concurrency)}
              locked={locked}
              note={slotOf(
                own('concurrency'),
                t('options.concurrency.chapters.label'),
                String(defaults.concurrency),
                t('library.own.libraryDefault'),
                resetOf('concurrency'),
              )}
              onClear={() => putText('concurrency', '')}
              onCommit={(value) => putText('concurrency', String(value))}
              onError={onError}
            />
          </div>

          <div className={ofieldClass(own('concurrencyPages'))} data-field="concurrencyPages">
            <CountField
              label={t('options.concurrency.pages.label')}
              hint={t('options.concurrency.pages.hint')}
              value={own('concurrencyPages') ? String(entry.values.concurrencyPages) : ''}
              min={1}
              max={10}
              placeholder={String(defaults.concurrencyPages)}
              locked={locked}
              note={slotOf(
                own('concurrencyPages'),
                t('options.concurrency.pages.label'),
                String(defaults.concurrencyPages),
                t('library.own.libraryDefault'),
                resetOf('concurrencyPages'),
              )}
              onClear={() => putText('concurrencyPages', '')}
              onCommit={(value) => putText('concurrencyPages', String(value))}
              onError={onError}
            />
          </div>

          <div className={ofieldClass(own('retry'))} data-field="retry">
            <CountField
              label={t('options.retry.label')}
              hint={t('options.retry.hint')}
              value={own('retry') ? String(entry.values.retry) : ''}
              min={0}
              max={3}
              placeholder={String(defaults.retry)}
              locked={locked}
              note={slotOf(own('retry'), t('options.retry.label'), String(defaults.retry), t('library.own.libraryDefault'), resetOf('retry'))}
              onClear={() => putText('retry', '')}
              onCommit={(value) => putText('retry', String(value))}
              onError={onError}
            />
          </div>

          <div className={ofieldClass(own('jpegQuality'))} data-field="jpegQuality">
            <TextField
              label={t('options.pages.quality.label')}
              inputMode="numeric"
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

          <div className={ofieldClass(own('seriesFolder'))} data-field="seriesFolder" title={t('options.seriesFolder.hint')}>
            <Switch
              label={t('options.seriesFolder.label')}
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

      <FilesOnDisk entry={entry} updating={updating} files={files} onError={onError} />

      {own('browserVisible') && <p className="hint">{t('library.own.browserVisibleNote')}</p>}
      <div className="panel-foot">
        <p className="hint">
          {keptOutputDir !== '' && <span className="also-set">{t('library.own.alsoSet', { keys: keptOutputDir })}</span>}
        </p>
        <button
          type="button"
          className="btn small ghost"
          title={t('library.own.resetAllTitle')}
          {...lockedAttrs(locked || !clearable)}
          onClick={unlessLocked(locked || !clearable, () => act(() => writes.clearOptions(entry.id)))}
        >
          {t('library.own.resetAll')}
        </button>
      </div>
    </div>
  );
}
