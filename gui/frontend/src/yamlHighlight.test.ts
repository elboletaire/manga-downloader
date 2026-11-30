import { describe, expect, it } from 'vitest';
import { highlight, type YamlLine } from './yamlHighlight';

/** The one line of a text, its spans as [class, text] pairs for a short comparison */
function spansOf(line: string): [string, string][] {
  const [only] = highlight(line);
  return only.map((s) => [s.cls, s.text]);
}

/** The text the spans of every line come back to: it must be the input exactly */
function joined(lines: YamlLine[]): string {
  return lines.map((line) => line.map((s) => s.text).join('')).join('\n');
}

describe('highlight', () => {
  it('colours a whole comment line', () => {
    expect(spansOf('  # the file is read by the app')).toEqual([['y-c', '  # the file is read by the app']]);
  });

  it('colours the key of a sequence item and a string value', () => {
    expect(spansOf('  - url: https://mangadex.org/title/801513ba')).toEqual([
      ['', '  - '],
      ['y-k', 'url'],
      ['', ':'],
      ['', ' '],
      ['y-s', 'https://mangadex.org/title/801513ba'],
    ]);
  });

  it('colours a bool and a number as numbers, a quoted one as a string', () => {
    expect(spansOf('    browser-visible: true')).toContainEqual(['y-n', 'true']);
    expect(spansOf('    jpeg-quality: 90')).toContainEqual(['y-n', '90']);
    expect(spansOf('    language: "90"')).toContainEqual(['y-s', '"90"']);
    expect(spansOf('    language: "no"')).toContainEqual(['y-s', '"no"']);
  });

  it('keeps a # and a : inside a quoted string as its text', () => {
    const spans = spansOf('    filename-template: "{{.Series}} #1: {{.Title}}"');
    expect(spans).toContainEqual(['y-s', '"{{.Series}} #1: {{.Title}}"']);
    expect(spans.some(([cls]) => cls === 'y-c')).toBe(false);
  });

  it('colours a trailing comment after the value', () => {
    expect(spansOf('    series-folder: true # kept by hand')).toEqual([
      ['', '    '],
      ['y-k', 'series-folder'],
      ['', ':'],
      ['', ' '],
      ['y-n', 'true'],
      ['', ' '],
      ['y-c', '# kept by hand'],
    ]);
  });

  it('keeps a URL value whole: its :// and its #fragment are neither a key nor a comment', () => {
    const spans = spansOf('  - url: https://example.org/series/a#chapter-3');
    expect(spans).toContainEqual(['y-s', 'https://example.org/series/a#chapter-3']);
    expect(spans.filter(([cls]) => cls === 'y-k')).toEqual([['y-k', 'url']]);
    expect(spans.some(([cls]) => cls === 'y-c')).toBe(false);
  });

  it('keeps a CRLF line\'s \\r as plain text, so a bool is still a bool and a comment still a comment', () => {
    expect(spansOf('  bundle: true\r')).toContainEqual(['y-n', 'true']);
    expect(spansOf('  bundle: true\r').at(-1)).toEqual(['', '\r']);
    expect(spansOf('# note\r')).toEqual([
      ['y-c', '# note'],
      ['', '\r'],
    ]);
  });

  it('joins a CRLF text back to its input exactly', () => {
    const text = 'defaults:\r\n  format: cbz\r\n  bundle: true\r\n\r\nseries: []\r\n';
    expect(joined(highlight(text))).toBe(text);
  });

  it('gives an empty line no spans', () => {
    expect(highlight('')).toEqual([[]]);
  });

  it('colours a flow value [] or {} as plain text', () => {
    expect(spansOf('series: []')).toContainEqual(['', '[]']);
  });

  it('joins back to the input exactly, line by line', () => {
    const text = [
      '# Manga Downloader library.',
      'defaults:',
      '  output-dir: "/Users/reader/Manga"',
      '  language: en # the site default is the URL edition',
      '  title: "it\'s # fine"',
      "  note: 'a '' quote'",
      'series:',
      '  - url: https://example.org/a#b',
      '',
      '    format: pdf   ',
      '  bare text',
      '  broken: "unclosed # not a comment',
      '  tail: "closed"junk # the comment',
      '  hash: #only a comment',
      '  - ',
    ].join('\n');

    expect(joined(highlight(text))).toBe(text);
  });
});
