import { describe, expect, it } from 'vitest';
import {
  avifEpubHint,
  avifSwitchOf,
  convertFlagsOf,
  convertPdfHint,
  convertValueOf,
  svgSwitchOf,
  webpSwitchOf,
} from './convertImages';
import { createT } from './i18n';

describe('convertFlagsOf and convertValueOf', () => {
  it('maps every combination of the three formats to the setting and back', () => {
    const cases: Array<[string, { avif: boolean; webp: boolean; svg: boolean }]> = [
      ['none', { avif: false, webp: false, svg: false }],
      ['avif', { avif: true, webp: false, svg: false }],
      ['webp', { avif: false, webp: true, svg: false }],
      ['svg', { avif: false, webp: false, svg: true }],
      ['avif,webp', { avif: true, webp: true, svg: false }],
      ['avif,svg', { avif: true, webp: false, svg: true }],
      ['webp,svg', { avif: false, webp: true, svg: true }],
      ['avif,webp,svg', { avif: true, webp: true, svg: true }],
    ];
    for (const [value, flags] of cases) {
      expect(convertFlagsOf(value)).toEqual(flags);
      expect(convertValueOf(flags)).toBe(value);
    }
  });

  it('loads saved values that differ in order, case or spacing', () => {
    expect(convertFlagsOf('svg, AVIF')).toEqual({ avif: true, webp: false, svg: true });
    expect(convertValueOf(convertFlagsOf('svg, AVIF'))).toBe('avif,svg');
  });

  it('keeps svg when AVIF or WebP is toggled', () => {
    const flags = convertFlagsOf('avif,svg');
    expect(convertValueOf({ ...flags, avif: false })).toBe('svg');
    expect(convertValueOf({ ...flags, webp: true })).toBe('avif,webp,svg');
  });

  it('treats an empty or unknown value as nothing to convert', () => {
    expect(convertFlagsOf('')).toEqual({ avif: false, webp: false, svg: false });
    expect(convertFlagsOf('jpeg')).toEqual({ avif: false, webp: false, svg: false });
    expect(convertValueOf({ avif: false, webp: false, svg: false })).toBe('none');
  });
});

describe('avifSwitchOf', () => {
  it('follows the saved value for the other formats', () => {
    expect(avifSwitchOf({ avif: true, webp: false, svg: false }, 'cbz')).toEqual({ checked: true, disabled: false });
    expect(avifSwitchOf({ avif: false, webp: true, svg: false }, 'raw')).toEqual({ checked: false, disabled: false });
  });

  it('shows AVIF checked and locked for EPUB and PDF, whatever the saved value', () => {
    expect(avifSwitchOf({ avif: false, webp: false, svg: false }, 'epub')).toEqual({ checked: true, disabled: true });
    expect(avifSwitchOf({ avif: false, webp: true, svg: false }, 'epub')).toEqual({ checked: true, disabled: true });
    expect(avifSwitchOf({ avif: false, webp: false, svg: false }, 'pdf')).toEqual({ checked: true, disabled: true });
  });
});

describe('webpSwitchOf', () => {
  it('follows the saved value for non-PDF formats and locks on for PDF', () => {
    expect(webpSwitchOf({ avif: true, webp: false, svg: false }, 'cbz')).toEqual({ checked: false, disabled: false });
    expect(webpSwitchOf({ avif: false, webp: true, svg: false }, 'epub')).toEqual({ checked: true, disabled: false });
    expect(webpSwitchOf({ avif: false, webp: false, svg: false }, 'pdf')).toEqual({ checked: true, disabled: true });
  });
});

describe('svgSwitchOf', () => {
  it('follows the saved value for the other formats', () => {
    expect(svgSwitchOf({ avif: false, webp: false, svg: true }, 'cbz')).toEqual({ checked: true, disabled: false });
    expect(svgSwitchOf({ avif: true, webp: false, svg: false }, 'raw')).toEqual({ checked: false, disabled: false });
  });

  it('shows SVG checked and locked for EPUB and PDF, whatever the saved value', () => {
    expect(svgSwitchOf({ avif: false, webp: false, svg: false }, 'epub')).toEqual({ checked: true, disabled: true });
    expect(svgSwitchOf({ avif: false, webp: false, svg: false }, 'pdf')).toEqual({ checked: true, disabled: true });
  });
});

describe('avifEpubHint and convertPdfHint', () => {
  it('translates the EPUB and PDF notes', () => {
    expect(avifEpubHint(createT('en'))).toBe("Always on for EPUB: readers can't show AVIF or SVG pages.");
    expect(avifEpubHint(createT('ca'))).toBe('Sempre activat per a EPUB: els lectors no mostren AVIF ni pàgines SVG.');
    expect(convertPdfHint(createT('en'))).toBe("Always on for PDF: PDFs can't embed AVIF, WebP or SVG.");
    expect(convertPdfHint(createT('ca'))).toBe('Sempre activat per a PDF: els PDF no admeten AVIF, WebP ni SVG.');
  });
});
