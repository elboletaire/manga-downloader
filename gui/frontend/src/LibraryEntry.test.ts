import { createElement, type ReactElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AddEntry, LibraryEntry, type AddProps, type EntryProps } from './LibraryEntry';
import { I18nProvider } from './i18n/react';
import { createT } from './i18n';
import { createMockApi } from './mock';
import type { LibraryEntry as Entry } from './types';

const en = createT('en');
const noop = () => undefined;
const never = () => Promise.resolve('');

async function entries(scenario: 'library' | 'library-invalid' | 'library-finished' | 'library-updating'): Promise<Entry[]> {
  return (await createMockApi({ scenario, freeze: true }).library()).entries;
}

async function runRow(id: number, scenario: 'library-finished' | 'library-updating' = 'library-finished') {
  const row = (await createMockApi({ scenario, freeze: true }).libraryRun()).rows.find((r) => r.id === id);
  if (row === undefined) throw new Error(`no row ${id}`);
  return row;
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
    dropEdge: null,
    open: false,
    onToggle: noop,
    options: null,
    onSetURL: never,
    onRemove: never,
    onGripDown: noop,
    onGripMove: noop,
    onGripUp: noop,
    onGripCancel: noop,
    onGripLost: noop,
    onGripKey: noop,
    row: null,
    onRetry: noop,
    ...overrides,
  };

  return wrap(createElement(LibraryEntry, props));
}

it('words a series chapter range in its row, after the host, with the whole text in title', async () => {
  const library = await createMockApi('library-options').library();
  const blackClover = library.entries.find((e) => e.title === 'Black Clover')!;
  expect(row({ entry: blackClover })).toContain('<span class="rest chapters" title="from ch. 1000">· from ch. 1000</span>');

  const frieren = library.entries.find((e) => e.title.startsWith('Frieren'))!;
  const only = row({ entry: { ...frieren, chapterRange: '1-10,12' } });
  expect(only).toContain('<span class="rest chapters" title="ch. 1-10,12">· ch. 1-10,12</span>');
  // the host still comes before the range
  expect(only.indexOf('class="host"')).toBeLessThan(only.indexOf('class="rest chapters"'));
});

it('words the range after the host for a series with no title yet', async () => {
  const library = await createMockApi('library-options').library();
  const untitled = { ...library.entries.find((e) => e.title.startsWith('Frieren'))!, title: '', chapterRange: '1000-' };
  const markup = row({ entry: untitled });
  expect(markup).toContain('title="from ch. 1000"');
  expect(markup.indexOf('class="host"')).toBeLessThan(markup.indexOf('class="rest chapters"'));
});

it('shows no chapter range for a series that has none', async () => {
  const library = await createMockApi('library-options').library();
  const frieren = library.entries.find((e) => e.title.startsWith('Frieren'))!;
  expect(row({ entry: frieren })).not.toContain('rest chapters');
});

it('names the series and its own count in the toggle', async () => {
  const library = await createMockApi('library-options').library();
  const berserk = library.entries.find((e) => e.title === 'Berserk')!;
  expect(row({ entry: berserk })).toContain('aria-label="Own options of Berserk (3)"');
  expect(row({ entry: berserk })).toContain('aria-expanded="false"');
});

function add(overrides: Partial<AddProps> = {}): string {
  const props: AddProps = {
    value: '',
    onChange: noop,
    big: false,
    locked: false,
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

  it('draws the drop line on the edge the row lands on', async () => {
    const [onePiece] = await entries('library');
    expect(row({ entry: onePiece, dropEdge: 'bottom' })).toContain('class="entry drop-target drop-bottom"');
    expect(row({ entry: onePiece, dropEdge: 'top' })).toContain('class="entry drop-target drop-top"');
    expect(row({ entry: onePiece, dropEdge: null })).toContain('class="entry"');
  });

  it('locks every box, handle and button while any write is pending, and says which row is saving', async () => {
    const [onePiece, berserk] = await entries('library');
    const other = row({ entry: berserk, busy: true });
    expect(other).toContain('class="url-input" readOnly=""');
    expect(other).toMatch(/<button type="button" class="grip" aria-disabled="true"/);
    expect(other).toMatch(/class="btn small ghost icon-only entry-del" aria-disabled="true"/);
    expect(other).not.toContain('disabled=""');
    expect(other).not.toContain('Saving…');
    const saving = row({ entry: onePiece, busy: true, saving: true });
    expect(saving).toContain('Saving…');
    expect(saving).toContain('aria-busy="true"');
  });

  it('unlocks the row once nothing is pending', async () => {
    const [onePiece] = await entries('library');
    const html = row({ entry: onePiece, busy: false });
    expect(html).not.toContain('readOnly');
    expect(html).not.toContain('disabled');
  });

  it('locks the handle, the remove button and the URL box while the library is locked', async () => {
    const [onePiece] = await entries('library');
    const html = row({ entry: onePiece, locked: true });
    expect(html).toMatch(/class="grip" aria-disabled="true"/);
    expect(html).toMatch(/class="btn small ghost icon-only entry-del" aria-disabled="true"/);
    expect(html).not.toContain('disabled=""');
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
    expect(html).toContain('class="url-box entry-url invalid fixed"');
  });

  it('keeps the box of an editable row in the plain style', async () => {
    const [, notURL] = await entries('library-invalid');
    expect(row({ entry: notURL })).toContain('class="url-box entry-url invalid"');
  });

  it('keeps the remove button and the handle on an invalid row', async () => {
    const [, notURL] = await entries('library-invalid');
    const html = row({ entry: notURL });
    // with no title or host, the URL names it
    expect(html).toContain('aria-label="Remove one piece from the library"');
    expect(html).toContain('class="grip"');
    expect(html).not.toContain('aria-disabled');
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

  it('is locked while the library is, or a write is pending', () => {
    expect(add({ locked: true })).toContain('readOnly=""');
    expect(add({ locked: false })).not.toContain('readOnly');
  });
});

describe('a row of an update', () => {
  it('shows a failed series in the danger colour, with its reason and a Retry', async () => {
    const [omniscient] = (await entries('library-finished')).filter((e) => e.title === 'Omniscient Reader');
    const html = row({ entry: omniscient, row: await runRow(omniscient.id) });
    expect(html).toContain('st-row st-failed');
    expect(html).toContain('<span class="st-head">Failed</span>');
    expect(html).toContain(en('library.reason.needsPerson'));
    expect(html).toContain(`aria-label="${en('library.row.retryLabel', { name: 'Omniscient Reader' })}"`);
  });

  it('keeps the head and its icon in a block that never shrinks, apart from the reason', async () => {
    const [omniscient] = (await entries('library-finished')).filter((e) => e.title === 'Omniscient Reader');
    const html = row({ entry: omniscient, row: await runRow(omniscient.id) });
    expect(html).toMatch(/<span class="st-lead"><svg[^>]*>.*<\/svg><span class="st-head">Failed<\/span><\/span><span class="st-rest">/);
  });

  it('locks the Retry, with the reason, while a Series load or download runs', async () => {
    const [omniscient] = (await entries('library-finished')).filter((e) => e.title === 'Omniscient Reader');
    const failed = await runRow(omniscient.id);
    const busy = row({ entry: omniscient, row: failed, retryWhy: en('library.dock.whyBusy') });
    expect(busy).toMatch(/aria-disabled="true"[^>]*data-retry="\d+"[^>]*title="A download is running/);
    expect(row({ entry: omniscient, row: failed })).not.toMatch(/data-retry="\d+"[^>]*title=/);
    expect(row({ entry: omniscient, row: failed })).not.toMatch(/aria-disabled="true"[^>]*data-retry/);
  });

  it('shows a saved series by its count, and an up-to-date one as such', async () => {
    const all = await entries('library-finished');
    const onePiece = all.find((e) => e.title === 'One Piece')!;
    const berserk = all.find((e) => e.title === 'Berserk')!;
    expect(row({ entry: onePiece, row: await runRow(onePiece.id) })).toContain('Saved 1 chapter');
    expect(row({ entry: berserk, row: await runRow(berserk.id) })).toContain('Up to date');
  });

  it('shows a downloading series with its bar, at its fraction', async () => {
    const all = await entries('library-updating');
    const blackClover = all.find((e) => e.title === 'Black Clover')!;
    const html = row({ entry: blackClover, row: await runRow(blackClover.id, 'library-updating') });
    expect(html).toContain(en('library.row.downloadingOf', { count: 2, done: 1, total: 2 }));
    expect(html).not.toContain('saved');
    expect(html).toContain('role="progressbar"');
    expect(html).toContain('aria-valuenow="50"');
  });

  it('replaces the cached "failed last time" with the row, which says it', async () => {
    const all = await entries('library-finished');
    const omniscient = all.find((e) => e.title === 'Omniscient Reader')!;
    expect(row({ entry: omniscient })).toContain('Failed last time');
    expect(row({ entry: omniscient, row: await runRow(omniscient.id) })).not.toContain('Failed last time');
  });
});

describe('an entry with no update running', () => {
  afterEach(() => vi.useRealTimers());

  it('says when it was last updated, in words', async () => {
    const [entry] = await entries('library');
    // the mock's time is fixed, so the clock is pinned two days after it
    vi.useFakeTimers({ toFake: ['Date'], now: Date.parse(entry.updated) + 2 * 86_400_000 });
    expect(row({ entry })).toMatch(/updated \d+ (day|hour|minute)s? ago|updated (yesterday|today)|updated (just now|now)/);
  });

  it('says it is not updated yet when the cache has no time for it', async () => {
    const [entry] = await entries('library');
    expect(row({ entry: { ...entry, updated: '' } })).toContain(en('library.entry.notUpdatedYet'));
  });
});

describe('the update counts of an entry', () => {
  it('names the files and the latest chapter after an update', async () => {
    const entry = (await entries('library')).find((e) => e.title === 'Black Clover')!;
    const html = row({ entry });
    expect(html).toContain('373 files');
    expect(html).toContain('latest ch. 381');
  });

  it('shows neither for a series no update has opened for', async () => {
    const [entry] = await entries('library');
    const html = row({ entry });
    expect(html).not.toMatch(/\d files/);
    expect(html).not.toContain('latest ch.');
  });
});

describe('a series being looked up', () => {
  it('says it is checking, with a spinner, and has no title or count yet', async () => {
    const [, , , , nm] = await entries('library');
    const html = row({ entry: { ...nm, probing: true, title: '', chapters: 0 } });
    expect(html).toContain('class="st st-row st-checking"');
    expect(html).toContain(en('library.entry.checking'));
  });

  it('shows a failed lookup in the danger colour, translated, and never says the series is skipped', async () => {
    const [onePiece] = await entries('library');
    const msg = { key: 'library.reason.notRecognised', text: 'site not recognised' };
    const html = row({ entry: { ...onePiece, probeError: msg.text, probeErrorMsg: msg } });
    expect(html).toContain('class="st st-row st-failed"');
    expect(html).toContain(en('library.entry.lookupFailed'));
    expect(html).toContain(en('library.reason.notRecognised'));
    expect(html).not.toMatch(/skip/i);
  });

  it('shows the lookup error text when the backend sent no message', async () => {
    const [onePiece] = await entries('library');
    expect(row({ entry: { ...onePiece, probeError: 'boom' } })).toContain('· boom');
  });

  it('gives a run status the row, and no lookup status with it', async () => {
    const runs = (await createMockApi({ scenario: 'library-finished', freeze: true }).libraryRun()).rows;
    const run = runs[0];
    const entry = (await entries('library-finished')).find((e) => e.id === run.id)!;
    const html = row({ entry: { ...entry, probing: true, probeError: 'boom' }, row: run });
    expect(html).toContain('class="st st-row');
    expect(html).not.toContain(en('library.entry.checking'));
    expect(html).not.toContain(en('library.entry.lookupFailed'));
    expect(html).not.toContain('boom');
  });
});
