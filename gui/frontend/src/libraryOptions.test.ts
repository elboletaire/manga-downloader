import { describe, expect, it } from 'vitest';
import {
  chaptersFirst,
  chaptersSummary,
  countWriteOf,
  defaultWrite,
  entryTextWrite,
  entryVolumesValue,
  formatName,
  inForce,
  jpegQualityOf,
  keyOf,
  othersOwn,
  packAsOfVolumes,
  packAsWrite,
  shouldRefocus,
  valueText,
  volumesValueOf,
} from './libraryOptions';
import { createT } from './i18n';
import type { LibraryKey, Options } from './types';

const en = createT('en');

describe('Pack as in the defaults', () => {
  it('writes each choice to the volumes setting', () => {
    expect(volumesValueOf('chapters')).toBeNull();
    expect(volumesValueOf('parts')).toBe('parts');
    expect(volumesValueOf('volumes')).toBe('auto');
  });

  it('clears volumes for chapters, the built-in choice', () => {
    expect(packAsWrite('chapters')).toEqual({ clear: true, key: 'volumes' });
  });

  it('sets volumes to parts or auto for the other two', () => {
    expect(packAsWrite('parts')).toEqual({ clear: false, key: 'volumes', value: 'parts' });
    expect(packAsWrite('volumes')).toEqual({ clear: false, key: 'volumes', value: 'auto' });
  });

  it('reads a file value back as the choice it writes', () => {
    expect(packAsOfVolumes('')).toBe('chapters');
    expect(packAsOfVolumes('no')).toBe('chapters');
    expect(packAsOfVolumes('None')).toBe('chapters');
    expect(packAsOfVolumes('parts')).toBe('parts');
    expect(packAsOfVolumes('auto')).toBe('volumes');
    expect(packAsOfVolumes('1-7/8-16')).toBe('volumes');
  });

  it('round-trips every choice through the file', () => {
    for (const choice of ['chapters', 'parts', 'volumes'] as const) {
      const write = packAsWrite(choice);
      const stored = write.clear ? '' : write.value;
      expect(packAsOfVolumes(stored)).toBe(choice);
    }
  });
});

describe('default writes', () => {
  it('clears the key when the value is the built-in one', () => {
    expect(defaultWrite('format', 'cbz', 'cbz')).toEqual({ clear: true, key: 'format' });
  });

  it('sets the key to a value that differs from the built-in one', () => {
    expect(defaultWrite('format', 'epub', 'cbz')).toEqual({ clear: false, key: 'format', value: 'epub' });
  });

  it('always writes output-dir, even at its built-in value', () => {
    expect(defaultWrite('output-dir', './', './')).toEqual({ clear: false, key: 'output-dir', value: './' });
  });
});

describe('series that set an option themselves', () => {
  const entries = [{ own: ['format'] }, { own: ['packAs', 'skipPages'] }, { own: ['volumes'] }, { own: [] }];

  it('counts the entries that name the option', () => {
    expect(othersOwn(entries, 'format')).toBe(1);
    expect(othersOwn(entries, 'skipPages')).toBe(1);
    expect(othersOwn(entries, 'language')).toBe(0);
  });

  it('counts Pack as by its packAs or volumes name', () => {
    expect(othersOwn(entries, 'packAs')).toBe(2);
  });
});

describe('the flag of an option', () => {
  const keys: LibraryKey[] = [
    { name: 'volumes', field: 'packAs', type: 'string', default: '', defaultsOnly: false },
    { name: 'format', field: 'format', type: 'string', default: 'cbz', defaultsOnly: false },
  ];

  it('finds the key whose field is the option', () => {
    expect(keyOf(keys, 'packAs')?.name).toBe('volumes');
    expect(keyOf(keys, 'language')).toBeUndefined();
  });

  it('writes the values as the file does, and names each format', () => {
    expect(valueText(true)).toBe('true');
    expect(valueText(90)).toBe('90');
    expect(valueText('epub')).toBe('epub');
    expect(formatName('pdf', en)).toBe('PDF');
  });
});

describe('the JPEG quality box', () => {
  it('reads a whole number from 1 to 100, trimmed', () => {
    expect(jpegQualityOf('85')).toBe('85');
    expect(jpegQualityOf(' 1 ')).toBe('1');
    expect(jpegQualityOf('100')).toBe('100');
  });

  it('clears the key for an empty box, so the built-in quality applies', () => {
    expect(jpegQualityOf('')).toBe('');
    expect(jpegQualityOf('   ')).toBe('');
  });

  it('refuses anything else', () => {
    for (const text of ['0', '101', '1.5', 'abc', '-3']) {
      expect(jpegQualityOf(text)).toBeNull();
    }
  });
});

describe('Pack as on a series', () => {
  it('writes chapters as volumes: no, so a default that packs volumes is overridden', () => {
    expect(entryVolumesValue('chapters', '')).toBe('no');
    expect(entryVolumesValue('parts', '')).toBe('parts');
  });

  it('writes the volumes box ranges for volumes, or auto when the box is empty', () => {
    expect(entryVolumesValue('volumes', ' 1-7/8-16 ')).toBe('1-7/8-16');
    expect(entryVolumesValue('volumes', '  ')).toBe('auto');
  });

  it('reads each value it writes back as the choice it came from', () => {
    for (const choice of ['chapters', 'parts', 'volumes'] as const) {
      expect(packAsOfVolumes(entryVolumesValue(choice, '1-7'))).toBe(choice);
    }
  });
});

describe('the value in force', () => {
  /** Options with only the given values set: the rest is for the test to ignore */
  const opts = (values: Partial<Options>): Options => values as Options;

  it('is the series own value when it sets one', () => {
    const entry = { own: ['format'], values: opts({ format: 'epub' }) };
    expect(inForce(entry, opts({ format: 'cbz' }), 'format')).toBe('epub');
  });

  it('is the library default when the series does not set it', () => {
    const entry = { own: ['format'], values: opts({ format: 'epub', language: 'en' }) };
    expect(inForce(entry, opts({ format: 'cbz', language: 'es' }), 'language')).toBe('es');
    expect(inForce({ own: [], values: opts({ format: 'cbz' }) }, opts({ format: 'pdf' }), 'format')).toBe('pdf');
  });
});

describe('a text box on a series', () => {
  it('clears the own value when the box is empty or blank', () => {
    expect(entryTextWrite('')).toEqual({ clear: true });
    expect(entryTextWrite('   ')).toEqual({ clear: true });
  });

  it('sets the trimmed value otherwise', () => {
    expect(entryTextWrite(' es ')).toEqual({ clear: false, value: 'es' });
  });
});

describe('shouldRefocus', () => {
  const asked = {};
  const other = {};

  it('refocuses while the focus is where the request left it', () => {
    expect(shouldRefocus(asked, asked)).toBe(true);
  });

  it('refocuses when nothing or the page body has the focus', () => {
    expect(shouldRefocus(asked, null)).toBe(true);
    expect(shouldRefocus(null, null)).toBe(true);
  });

  it('drops the request when the user tabbed to another field, even of the same panel', () => {
    expect(shouldRefocus(asked, other)).toBe(false);
    expect(shouldRefocus(null, other)).toBe(false);
  });
});

describe('a count box', () => {
  it('writes a whole number inside its limits', () => {
    expect(countWriteOf('3', 0, 3, false)).toEqual({ clear: false, value: 3 });
    expect(countWriteOf(' 1 ', 1, 5, true)).toEqual({ clear: false, value: 1 });
  });

  it('clears on a blank box only where a blank clears, the library\'s panels', () => {
    expect(countWriteOf('', 1, 5, true)).toEqual({ clear: true });
    expect(countWriteOf('   ', 1, 5, true)).toEqual({ clear: true });
    // the Options tab stays strict: a blank box is refused, as a number outside the limits is
    expect(countWriteOf('', 1, 5, false)).toBeNull();
  });

  it('refuses what is not a whole number inside its limits', () => {
    expect(countWriteOf('6', 1, 5, true)).toBeNull();
    expect(countWriteOf('0', 1, 5, true)).toBeNull();
    expect(countWriteOf('2.5', 1, 5, true)).toBeNull();
    expect(countWriteOf('x', 1, 5, true)).toBeNull();
    expect(countWriteOf('4', 0, 3, true)).toBeNull();
  });
});

describe('a series chapter range', () => {
  it('starts at its lowest begin, over its parts', () => {
    expect(chaptersFirst('1000-')).toBe(1000);
    expect(chaptersFirst('1-10,12')).toBe(1);
    expect(chaptersFirst('12,1-10')).toBe(1);
    expect(chaptersFirst('1.5-3')).toBe(1.5);
  });

  it('has no start when it is empty or a part has none', () => {
    expect(chaptersFirst('')).toBeNull();
    expect(chaptersFirst('  ')).toBeNull();
    expect(chaptersFirst('-5')).toBeNull();
    expect(chaptersFirst('1-10,abc')).toBeNull();
  });

  it('words an open range as from its chapter, and any other as the range', () => {
    expect(chaptersSummary('1000-')).toEqual({ kind: 'from', number: '1000' });
    expect(chaptersSummary(' 12.5-  ')).toEqual({ kind: 'from', number: '12.5' });
    expect(chaptersSummary('1-10,12')).toEqual({ kind: 'only', range: '1-10,12' });
    expect(chaptersSummary(' 1-10 ')).toEqual({ kind: 'only', range: '1-10' });
  });
});
