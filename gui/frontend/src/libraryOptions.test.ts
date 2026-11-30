import { describe, expect, it } from 'vitest';
import {
  defaultWrite,
  formatName,
  jpegQualityOf,
  keyOf,
  othersOwn,
  packAsOfVolumes,
  packAsWrite,
  valueText,
  volumesValueOf,
} from './libraryOptions';
import { createT } from './i18n';
import type { LibraryKey } from './types';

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
