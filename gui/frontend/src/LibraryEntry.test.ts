import { createElement, type ReactElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { AddEntry, LibraryEntry, type AddProps, type EntryProps } from './LibraryEntry';
import { I18nProvider } from './i18n/react';
import { createMockApi } from './mock';
import type { LibraryEntry as Entry } from './types';

const noop = () => undefined;
const never = () => Promise.resolve('');

async function entries(scenario: 'library' | 'library-invalid'): Promise<Entry[]> {
  return (await createMockApi(scenario).library()).entries;
}

function wrap(element: ReactElement): string {
  return renderToStaticMarkup(
    createElement(I18nProvider, { pref: 'en', persist: async () => {}, systemLanguages: ['en-US'] }, element),
  );
}

function row(overrides: Partial<EntryProps> & { entry: Entry }): string {
  const props: EntryProps = {
    position: 1,
    count: 6,
    locked: false,
    busy: false,
    saving: false,
    dropTarget: false,
    onSetURL: never,
    onRemove: never,
    onGripDown: noop,
    onGripMove: noop,
    onGripUp: noop,
    onGripKey: noop,
    ...overrides,
  };

  return wrap(createElement(LibraryEntry, props));
}

function add(overrides: Partial<AddProps> = {}): string {
  const props: AddProps = {
    value: '',
    onChange: noop,
    big: false,
    locked: false,
    saving: false,
    error: '',
    onCommit: noop,
    onPaste: noop,
    inputRef: null,
    ...overrides,
  };

  return wrap(createElement(AddEntry, props));
}

describe('a series row', () => {
  it('has a handle, an editable URL box and a remove button, named after the series', async () => {
    const [onePiece] = await entries('library');
    const html = row({ entry: onePiece, position: 1, count: 6 });
    expect(html).toContain('data-entry="1"');
    expect(html).toContain('aria-label="Move One Piece, 1 of 6. Drag, or press Up or Down."');
    expect(html).toContain('<input class="url-input" spellCheck="false"');
    expect(html).toContain('value="https://mangaplus.shueisha.co.jp/titles/100020"');
    expect(html).toContain('aria-label="Remove One Piece from the library"');
    expect(html).not.toContain('readOnly');
    expect(html).not.toContain('disabled');
  });

  it('says in its placeholder that clearing the URL removes the series', async () => {
    const [onePiece] = await entries('library');
    expect(row({ entry: onePiece })).toContain('placeholder="Clear the URL to remove this series"');
  });

  it('shows that it is saving, and its refusal next to it', async () => {
    const [onePiece] = await entries('library');
    expect(row({ entry: onePiece, saving: true })).toContain('Saving…');
    expect(row({ entry: onePiece, saving: true })).toContain('aria-busy="true"');
  });

  it('marks the row as a drop target while a drag is over it', async () => {
    const [onePiece] = await entries('library');
    expect(row({ entry: onePiece, dropTarget: true })).toContain('class="entry drop-target"');
  });

  it('locks the handle, the remove button and the URL box while the library is locked', async () => {
    const [onePiece] = await entries('library');
    const html = row({ entry: onePiece, locked: true });
    expect(html).toContain('class="grip" disabled=""');
    expect(html).toContain('class="btn small ghost icon-only entry-del" disabled=""');
    expect(html).toContain('readOnly=""');
  });

  it('gives an invalid row that can be retyped an editable box with aria-invalid and its reason', async () => {
    const [, notURL] = await entries('library-invalid');
    const html = row({ entry: notURL });
    expect(html).toContain('class="entry invalid"');
    expect(html).toContain('aria-invalid="true"');
    expect(html).toContain('aria-describedby="library-why-2"');
    expect(html).toContain('id="library-why-2"');
    expect(html).not.toContain('readOnly');
    expect(html).not.toContain('Fix it in the file');
  });

  it('gives an invalid row that the file must fix a read-only box and says so', async () => {
    const [, notURL] = await entries('library-invalid');
    const html = row({ entry: { ...notURL, invalid: { ...notURL.invalid!, editable: false } } });
    expect(html).toContain('readOnly=""');
    expect(html).toContain('Fix it in the file');
    expect(html).toContain('aria-invalid="true"');
  });

  it('keeps the remove button and the handle on an invalid row', async () => {
    const [, notURL] = await entries('library-invalid');
    const html = row({ entry: notURL });
    // with no title or host, the URL names it
    expect(html).toContain('aria-label="Remove one piece from the library"');
    expect(html).toContain('class="grip"');
    expect(html).not.toContain('class="grip" disabled');
  });
});

describe('the add box', () => {
  it('is the last row of the list, with its name, its placeholder and no URL yet', () => {
    const html = add();
    expect(html).toContain('class="entry new"');
    expect(html).toContain('placeholder="Paste a series&#x27; URL to add it"');
    expect(html).toContain('aria-label="Add a series: its URL"');
    expect(html).toContain('value=""');
  });

  it('is the large box of an empty library, with the link icon', () => {
    const html = add({ big: true });
    expect(html).toContain('entry-url big');
    expect(html).not.toContain('class="entry new"');
  });

  it('shows the refusal of the last add beside it', () => {
    expect(add({ error: 'https://a.example/x is already in the library' })).toContain(
      'https://a.example/x is already in the library',
    );
  });

  it('is locked while the library is', () => {
    expect(add({ locked: true })).toContain('readOnly=""');
  });
});
