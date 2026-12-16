// The window shows "convert images" as three checkboxes, but the setting is one
// comma-separated string (see grabber.ParseConvertFormats in Go). These map
// between the two, so a saved value of any of the valid strings loads.

import type { T } from './i18n';

export interface ConvertFlags {
  avif: boolean;
  webp: boolean;
  svg: boolean;
}

/** The checkboxes for a setting value. Unknown tokens are ignored. */
export function convertFlagsOf(value: string): ConvertFlags {
  const tokens = value
    .split(',')
    .map((t) => t.trim().toLowerCase())
    .filter((t) => t !== '');

  return {
    avif: tokens.includes('avif'),
    webp: tokens.includes('webp'),
    svg: tokens.includes('svg'),
  };
}

/** The setting value for the checkboxes, in a fixed order; none checked is "none". */
export function convertValueOf(flags: ConvertFlags): string {
  const formats: string[] = [];
  if (flags.avif) formats.push('avif');
  if (flags.webp) formats.push('webp');
  if (flags.svg) formats.push('svg');

  return formats.length > 0 ? formats.join(',') : 'none';
}

/** Shown under the conversion boxes while the format is EPUB, which always converts AVIF and SVG */
export function avifEpubHint(t: T): string {
  return t('options.pages.avifEpub');
}

/** Shown under the conversion boxes while the format is PDF, which always converts AVIF, WebP and SVG */
export function convertPdfHint(t: T): string {
  return t('options.pages.convertPdf');
}

export interface ConvertSwitch {
  checked: boolean;
  disabled: boolean;
}

/**
 * The AVIF box for a format. EPUB and PDF always convert AVIF whatever the
 * saved setting says, so the box shows checked and locked then; the saved
 * value itself is left alone.
 */
export function avifSwitchOf(flags: ConvertFlags, format: string): ConvertSwitch {
  if (format === 'epub' || format === 'pdf') {
    return { checked: true, disabled: true };
  }
  return { checked: flags.avif, disabled: false };
}

/**
 * The WebP box for a format. PDF always converts WebP whatever the saved
 * setting says, so the box shows checked and locked then; the saved value
 * itself is left alone.
 */
export function webpSwitchOf(flags: ConvertFlags, format: string): ConvertSwitch {
  if (format === 'pdf') {
    return { checked: true, disabled: true };
  }
  return { checked: flags.webp, disabled: false };
}

/**
 * The SVG box for a format. EPUB and PDF always convert SVG whatever the saved
 * setting says, so the box shows checked and locked then; the saved value
 * itself is left alone.
 */
export function svgSwitchOf(flags: ConvertFlags, format: string): ConvertSwitch {
  if (format === 'epub' || format === 'pdf') {
    return { checked: true, disabled: true };
  }
  return { checked: flags.svg, disabled: false };
}
