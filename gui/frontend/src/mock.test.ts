import { afterEach, describe, expect, it, vi } from 'vitest';
import { createT, say, type Vars } from './i18n';
import { createMockApi, markShot, mockSetupFrom, scenarioFrom } from './mock';
import { RUN_TICK_MS } from './mock-library-run';
import type { LibraryRun, LogLine, State } from './types';

const en = createT('en');

/** A rejection as the mock gives it: the message's JSON, the way the window's backend sends it */
const rejected = (key: string, args?: Vars) =>
  JSON.stringify(args === undefined ? { key, text: en(key) } : { key, args, text: en(key, args) });

describe('markShot', () => {
  it('marks the page with shot, and leaves it unmarked without', () => {
    const shot = { dataset: {} as DOMStringMap };
    markShot(mockSetupFrom('?mock&shot'), shot);
    expect(shot.dataset).toEqual({ shot: '' });

    const plain = { dataset: {} as DOMStringMap };
    markShot(mockSetupFrom('?mock'), plain);
    expect(plain.dataset).toEqual({});
  });
});

describe('scenarioFrom', () => {
  it('reads the scenario from the query, defaulting to empty', () => {
    expect(scenarioFrom('?mock&scenario=running')).toBe('running');
    expect(scenarioFrom('?scenario=bogus')).toBe('empty');
    expect(scenarioFrom('')).toBe('empty');
  });
});

describe('createMockApi', () => {
  it('starts empty and refuses a download without a series', async () => {
    const api = createMockApi('empty');
    expect((await api.state()).loaded).toBe(false);
    await expect(api.start()).rejects.toBe(rejected('errors.loadFirst'));
  });

  it('loads a series, selects a range and reports the match count', async () => {
    // chapters: 30 loads the newest 30 chapters (1165-1194)
    const api = createMockApi({ chapters: 30 });
    await api.load('https://example.com/series/a');
    const state = await api.state();
    expect(state.loaded).toBe(true);
    expect(state.chapterCount).toBe(30);

    expect(await api.selectRange('1165-1167,1169')).toBe(4);
    expect(await api.selection()).toEqual([0, 1, 2, 4]);
    expect(await api.selectRange('1164')).toBe(0); // ch 1164 is not in the newest 30
  });

  it('reads an open end ("1165-") as every chapter from it on', async () => {
    const api = createMockApi({ chapters: 30 });
    await api.load('https://example.com/series/a');

    expect(await api.selectRange('1165-')).toBe(30);
    expect(await api.selectRange('1190-')).toBe(5);
  });

  it('rejects an empty selection and an empty URL', async () => {
    const api = createMockApi('loaded');
    await api.setAll(false);
    await expect(api.start()).rejects.toBe(rejected('errors.selectOne'));
    await expect(api.load('  ')).rejects.toBe(rejected('errors.enterURL'));
  });

  it('marks the list stale when the language changes until it is reloaded', async () => {
    const api = createMockApi('loaded');
    await api.setOptions({ ...(await api.state()).options, language: 'es' });
    expect((await api.state()).stale).toBe(true);
    await api.load((await api.state()).url);
    expect((await api.state()).stale).toBe(false);
  });

  it('selects a set of indices in one call, or none when one is out of range', async () => {
    const api = createMockApi({ chapters: 10 });
    await api.load('https://example.com/series/a');
    await api.setSelectedMany([2, 3, 4], true);
    expect(await api.selection()).toEqual([2, 3, 4]);

    await expect(api.setSelectedMany([0, 99], true)).rejects.toBe(rejected('errors.chapterMissing', { index: 99 }));
    expect(await api.selection()).toEqual([2, 3, 4]);

    await api.setSelectedMany([3], false);
    expect(await api.selection()).toEqual([2, 4]);
  });

  it('refuses to change the selection, pick a folder or start while a download runs', async () => {
    const api = createMockApi({ scenario: 'running', freeze: true });
    const busy = rejected('errors.busy');
    await expect(api.setSelected(0, false)).rejects.toBe(busy);
    await expect(api.setSelectedMany([0], false)).rejects.toBe(busy);
    await expect(api.setAll(false)).rejects.toBe(busy);
    await expect(api.selectRange('1')).rejects.toBe(busy);
    await expect(api.chooseFolder('Choose the output folder')).rejects.toBe(busy);
    await expect(api.start()).rejects.toBe(busy);
  });

  it('refuses to start while a series loads', async () => {
    const api = createMockApi({ scenario: 'loading', freeze: true });
    await expect(api.start()).rejects.toBe(rejected('errors.busy'));
  });

  it('keeps the bundle flag a run started with', async () => {
    const api = createMockApi('done');
    expect((await api.state()).run.bundle).toBe(false);
    await api.setOptions({ ...(await api.state()).options, packAs: 'bundle' });
    expect((await api.state()).run.bundle).toBe(false);
  });

  it('reports the loaded language and scanlator, apart from the options', async () => {
    const api = createMockApi('loaded');
    await api.setOptions({ ...(await api.state()).options, language: 'es' });
    const state = await api.state();
    expect(state.loadedLanguage).toBe('');
    expect(state.options.language).toBe('es');
    expect(state.loadedScanlator).toBe(state.options.scanlator);
  });

  it('starts finished with a summary for the done scenario, no failures without &fail', async () => {
    const api = createMockApi('done');
    const state = await api.state();
    expect(state.summary).not.toBeNull();
    expect(state.summary!.failures).toHaveLength(0);
    expect(state.summary!.skipped).toBe(0);
    expect(state.running).toBe(false);
  });

  it('starts mid-run with mixed job states including a failure when fail is set', async () => {
    const api = createMockApi({ scenario: 'running', freeze: true, fail: true });
    const state = await api.state();
    expect(state.running).toBe(true);
    const states = new Set(state.jobs.map((j) => j.state));
    expect(states.has('done')).toBe(true);
    expect(states.has('failed')).toBe(true);
    // jobs only exist for started chapters, as in the backend
    expect(state.jobs.length).toBeLessThan(state.run.chapters);
  });

  it('has no failures mid-run without the fail flag', async () => {
    const api = createMockApi({ scenario: 'running', freeze: true, fail: false });
    const state = await api.state();
    expect(state.running).toBe(true);
    expect(state.jobs.every((j) => j.state !== 'failed')).toBe(true);
  });

  it('skips the sixth chapter with skip, and counts it in the summary', async () => {
    const state = await createMockApi({ scenario: 'done', skip: true }).state();
    expect(state.summary!.skipped).toBe(1);
    expect(state.summary!.failures).toHaveLength(0);
    const skipped = state.jobs.filter((j) => j.state === 'skipped');
    expect(skipped).toHaveLength(1);
    expect(skipped[0].number).toBe(603); // the sixth chapter run, 598 being the first
    expect(skipped[0].reason).not.toBe('');
    // the chapter that came out skipped is not saved
    expect(state.summary!.saved).toBe(state.run.chapters - 1);
  });

  it('leaves two chapters out as already in the folder with exists, counted apart from skipped', async () => {
    const state = await createMockApi({ scenario: 'done', exists: true }).state();
    const existing = state.jobs.filter((j) => j.reasonMsg?.key === 'job.reason.exists');
    expect(existing).toHaveLength(2);
    expect(existing.every((j) => j.state === 'skipped')).toBe(true);
    expect(existing[0].reason).toMatch(/\.cbz already exists$/);
    expect(state.summary!.existing).toBe(2);
    expect(state.summary!.skipped).toBe(0);
    // the chapters left out are not saved, the rest are
    expect(state.summary!.saved).toBe(state.run.chapters - 2);
  });

  it('starts a running download with the first two chapters already in the folder, the rest in progress', async () => {
    const state = await createMockApi({ scenario: 'running', freeze: true, exists: true }).state();
    const existing = state.jobs.filter((j) => j.reasonMsg?.key === 'job.reason.exists');
    expect(existing).toHaveLength(2);
    expect(state.jobs.slice(0, 2).every((j) => j.state === 'skipped')).toBe(true);
    // the skipped rows are the top two, and nothing after them is left out
    expect(state.jobs.slice(2).some((j) => j.state === 'skipped')).toBe(false);
    expect(state.jobs.slice(2).some((j) => j.state === 'downloading')).toBe(true);
    expect(state.running).toBe(true);
  });

  it('has no chapter already in the folder without the exists flag', async () => {
    const state = await createMockApi({ scenario: 'done' }).state();
    expect(state.summary!.existing).toBe(0);
    expect(state.jobs.some((j) => j.reasonMsg?.key === 'job.reason.exists')).toBe(false);
  });

  it('has no skipped chapter without the skip flag', async () => {
    const state = await createMockApi('done').state();
    expect(state.jobs.some((j) => j.state === 'skipped')).toBe(false);
  });

  it('names a real chapter of the run in the done warning', async () => {
    const log = await createMockApi('done').log();
    expect(log.map((l) => l.text)).toContain('Chapter 599: page 7 is AVIF but could not be converted; kept as is');
  });

  it('runs a bundle as a single job', async () => {
    const state = await createMockApi({ scenario: 'bundle', freeze: true }).state();
    expect(state.run.bundle).toBe(true);
    expect(state.jobs).toHaveLength(1);
    expect(state.jobs[0].status).not.toBe('');
  });

  it('names the bundle after the format it packs as', async () => {
    const cases = [
      ['cbz', 'One Piece 1-3.cbz'],
      ['cbr', 'One Piece 1-3.cbr'],
      ['epub', 'One Piece 1-3.epub'],
      ['pdf', 'One Piece 1-3.pdf'],
      ['raw', 'One Piece 1-3'],
    ] as const;
    for (const [format, name] of cases) {
      const api = createMockApi({ chapters: 40 });
      await api.load('https://example.com/series/a');
      await api.selectRange('1165-1167');
      await api.setOptions({ ...(await api.state()).options, format, packAs: 'bundle' });
      vi.useFakeTimers();
      try {
        await api.start();
        await vi.advanceTimersByTimeAsync(60_000);
        expect((await api.state()).summary?.bundle).toBe(name);
      } finally {
        vi.useRealTimers();
      }
    }
  });

  it('forgets the loaded series on clear, keeping the options and the log', async () => {
    const api = createMockApi({ chapters: 30 });
    await api.load('https://example.com/series/a');
    await api.selectRange('1165-1167');
    await api.setOptions({ ...(await api.state()).options, format: 'raw' });
    const log = await api.log();

    await api.clear();
    const state = await api.state();
    expect(state).toMatchObject({ url: '', loaded: false, title: '', chapterCount: 0, selectedCount: 0, loadError: '' });
    expect(state.languages).toBeNull();
    expect(await api.chapters()).toEqual([]);
    expect(await api.selection()).toEqual([]);
    expect(state.options.format).toBe('raw');
    expect(await api.log()).toEqual(log);
  });

  it("drops the last run's results on clear", async () => {
    const api = createMockApi('done');
    expect((await api.state()).summary).not.toBeNull();

    await api.clear();
    const state = await api.state();
    expect(state.summary).toBeNull();
    expect(state.jobs).toEqual([]);
  });

  it('refuses to clear while a series loads', async () => {
    const api = createMockApi({ chapters: 30 });
    const loading = api.load('https://example.com/series/a');
    await expect(api.clear()).rejects.toBe(rejected('errors.busy'));
    await loading;
    expect((await api.state()).loaded).toBe(true);
  });

  it('has a load error and nothing listed for the error scenario', async () => {
    const state = await createMockApi('error').state();
    expect(state.loaded).toBe(false);
    expect(state.loadError).not.toBe('');
  });

  it('is stale for the stale scenario', async () => {
    const state = await createMockApi('stale').state();
    expect(state.stale).toBe(true);
    expect(state.selectedCount).toBeGreaterThan(0);
  });

  it('lists a site with groups once per group, and tags the copies', async () => {
    const api = createMockApi({ scenario: 'loaded', site: 'groups', chapters: 15 });
    const state = await api.state();
    expect(state.hasGroupDuplicates).toBe(true);
    expect(state.hasDuplicates).toBe(false);

    const chapters = await api.chapters();
    const first = chapters.find((c) => chapters.filter((d) => d.number === c.number).length > 1);
    expect(first).toBeDefined();
    const copies = chapters.filter((c) => c.number === first!.number);
    expect(copies.map((c) => c.group)).toEqual(['Alpha', 'Delta']);
    expect(copies.every((c) => c.language === '')).toBe(true);
    // a release listed once is Alpha's alone, with no copy to tell it apart from
    const single = chapters.filter((c) => chapters.filter((d) => d.number === c.number).length === 1);
    expect(single.length).toBeGreaterThan(0);
    expect(single.every((c) => c.group === 'Alpha')).toBe(true);
  });

  it('does not flag group copies on a site that lists no groups', async () => {
    const api = createMockApi({ scenario: 'loaded', site: 'multi', chapters: 15 });
    const state = await api.state();
    expect(state.hasGroupDuplicates).toBe(false);
    expect((await api.chapters()).every((c) => c.group === '')).toBe(true);
  });

  it('lists some numbers once per language with dupes', async () => {
    const api = createMockApi({ scenario: 'loaded', dupes: true, chapters: 15 });
    const state = await api.state();
    expect(state.hasDuplicates).toBe(true);
    const chapters = await api.chapters();
    // Find chapter numbers listed in both en and ca (multiples of 5 in newest 15)
    const chaptersByNumber = new Map<number, typeof chapters>();
    for (const c of chapters) {
      if (!chaptersByNumber.has(c.number)) {
        chaptersByNumber.set(c.number, []);
      }
      chaptersByNumber.get(c.number)!.push(c);
    }
    const duplicatedChapters = Array.from(chaptersByNumber.values()).filter((cs) => cs.length > 1);
    expect(duplicatedChapters.length).toBeGreaterThan(0);
    // Primary language is English, the window's; duplicates are in Catalan, the site's first other
    const languages = duplicatedChapters[0]!.map((c) => c.language).sort();
    expect(languages).toEqual(['ca', 'en']);
  });

  it('shows version v1.12.0 for update scenario and v0.0.0-mock otherwise', async () => {
    expect((await createMockApi('update').state()).version).toBe('v1.12.0');
    expect((await createMockApi('loaded').state()).version).toBe('v0.0.0-mock');
    expect((await createMockApi('done').state()).version).toBe('v0.0.0-mock');
  });

  it('shows v27.0.0 for all scenarios with shot, v27.0.1 as the update', async () => {
    const update = await createMockApi({ scenario: 'update', shot: true }).state();
    expect(update.version).toBe('v27.0.0');
    expect(update.update?.latest).toBe('v27.0.1');

    const loaded = await createMockApi({ scenario: 'loaded', shot: true }).state();
    expect(loaded.version).toBe('v27.0.0');
    expect(loaded.update).toBeNull();
  });

  it('links the version to its release whenever it reports a release', async () => {
    const tag = (v: string) => `https://github.com/elboletaire/manga-downloader/releases/tag/${v}`;
    expect((await createMockApi({ scenario: 'loaded', shot: true }).state()).releaseURL).toBe(tag('v27.0.0'));
    expect((await createMockApi({ scenario: 'update', shot: true }).state()).releaseURL).toBe(tag('v27.0.0'));
    expect((await createMockApi('update').state()).releaseURL).toBe(tag('v1.12.0'));
    expect((await createMockApi('loaded').state()).releaseURL).toBe('');
  });

  it('keeps the update not one-click with shot, and opens its prompt with prompt', async () => {
    const shot = (await createMockApi({ scenario: 'update', shot: true }).state()).update;
    expect(shot?.oneClick).toBe(false);
    expect(shot?.prompt).toBeUndefined();

    const prompt = (await createMockApi({ scenario: 'update', shot: true, prompt: true }).state()).update;
    expect(prompt).toMatchObject({ latest: 'v27.0.1', oneClick: true, prompt: true });
    expect((await createMockApi({ scenario: 'loaded', prompt: true }).state()).update).toBeNull();
  });

  it('uses the macOS output path with shot and the Linux path without', async () => {
    const withShot = await createMockApi({ shot: true }).state();
    expect(withShot.options.outputDir).toBe('/Users/reader/Downloads/Manga');

    const withoutShot = await createMockApi({ shot: false }).state();
    expect(withoutShot.options.outputDir).toBe('/home/reader/Downloads');
  });

  it('includes the overflow log in update without shot, skips it with shot', async () => {
    const withoutShot = await createMockApi('update');
    const logWithout = await withoutShot.log();
    expect(logWithout.some((l) => l.text.includes('timed out waiting for'))).toBe(true);

    const withShot = await createMockApi({ scenario: 'update', shot: true });
    const logWith = await withShot.log();
    expect(logWith.some((l) => l.text.includes('timed out waiting for'))).toBe(false);
  });

  it('uses real One Piece chapter numbers and English titles by default', async () => {
    const api = createMockApi({ chapters: 5 });
    await api.load('https://example.com/series/a');
    const chapters = await api.chapters();
    expect(chapters).toHaveLength(5);
    // newest 5 chapters: 1190-1194
    expect(chapters[0].number).toBe(1190);
    expect(chapters[0].title).toBe('Those Whose Death Brings Celebration');
    expect(chapters[4].number).toBe(1194);
    expect(chapters[4].title).toBe('All Things Are In Flux');
    // newest chapters have no volume yet
    expect(chapters[0].volume).toBe(0);
  });

  it('titles the chapters in Japanese under the ja window, English where the set has none', async () => {
    const api = createMockApi({ uiLanguage: 'ja' });
    await api.load('https://example.com/series/a');
    const chapters = await api.chapters();
    const titleOf = (n: number) => chapters.find((c) => c.number === n)!.title;
    expect(titleOf(598)).toBe('２年後');
    expect(titleOf(1194)).toBe('万物は変わりゆく');
    // 633 is not in the Japanese set, so it keeps its English title
    expect(titleOf(633)).toBe('Friend or Foe');
    expect((await api.state()).title).toBe('ONE PIECE');
  });

  it('assigns real volume numbers from the dataset', async () => {
    const api = createMockApi({ chapters: 30 });
    await api.load('https://example.com/series/a');
    const chapters = await api.chapters();
    // newest 30 chapters: 1165-1194; 1165-1166 are vol 114, 1167-1179 are vol 115
    const ch1165 = chapters.find((c) => c.number === 1165);
    expect(ch1165).toBeDefined();
    expect(ch1165!.volume).toBe(114);
    const ch1167 = chapters.find((c) => c.number === 1167);
    expect(ch1167).toBeDefined();
    expect(ch1167!.volume).toBe(115);
    // 1180+ have no volume
    const ch1180 = chapters.find((c) => c.number === 1180);
    expect(ch1180).toBeDefined();
    expect(ch1180!.volume).toBe(0);
  });

  it('does not log the gui.json line in any scenario', async () => {
    for (const scenario of ['loaded', 'running', 'done', 'update', 'volumes'] as const) {
      const api = createMockApi(scenario);
      const log = await api.log();
      expect(log.some((l) => l.text.includes('gui.json'))).toBe(false);
    }
  });
});

describe('mock volumes', () => {
  it("starts the Volumes box empty, and offers the site's volumes", async () => {
    const api = createMockApi({ chapters: 30 });
    await api.load('https://example.com/series/a');
    const { volumes } = await api.state();
    // One Piece chapters are grouped by their real volumes
    expect(volumes.text).toBe('');
    expect(volumes.site).toBeTruthy();
    expect(volumes.listed).toBeGreaterThan(0);
    // newest 30 chapters include vol 114; first in list (ch 1165) has vol 114
    expect((await api.chapters())[0].volume).toBe(114);
  });

  it('takes a Volumes box that parses, and refuses one that does not', async () => {
    const api = createMockApi({ scenario: 'loaded', chapters: 30 });
    await api.setVolumes(' 1-5/6-10 ');
    expect((await api.state()).volumes.text).toBe('1-5/6-10');
    await expect(api.setVolumes('1-5/5-9')).rejects.toBe('volumes 1 and 2 overlap (1-5 and 5-9)');
    expect((await api.state()).volumes.text).toBe('1-5/6-10');
  });

  it('has no site volumes with novolumes, and refuses to start without any', async () => {
    const api = createMockApi({ scenario: 'loaded', novolumes: true });
    expect((await api.state()).volumes).toEqual({ text: '', site: '', listed: 0 });
    await api.setOptions({ ...(await api.state()).options, packAs: 'volumes' });
    await expect(api.start()).rejects.toMatch(/give the volumes as chapter ranges/);
    await api.setVolumes('1-5');
    await api.start();
    expect((await api.state()).run.volumes).toBe(true);
  });

  it('runs one row per volume, plus the chapters outside them', async () => {
    const state = await createMockApi({ scenario: 'volumes-running', freeze: true }).state();
    expect(state.options.packAs).toBe('volumes');
    // First 32 chapters (ch 598–629) span volumes 61 (6), 62 (11), 63 (12) and 64 (3)
    expect(state.run).toMatchObject({ volumes: true, chapters: 32, rows: 4 });
    expect(state.jobs.every((j) => j.volume)).toBe(true);
    expect(state.jobs.map((j) => j.title)).toEqual([
      'Vol. 61 · chapters 598–603',
      'Vol. 62 · chapters 604–614',
      'Vol. 63 · chapters 615–626',
      'Vol. 64 · chapters 627–629',
    ]);
  });

  it('runs one row per chapter with parts, and says the files merge parts', async () => {
    vi.useFakeTimers();
    try {
      const api = createMockApi({ scenario: 'parts' });
      const state = await api.state();
      expect(state.options.packAs).toBe('parts');
      expect(state.title).toBe('One Piece');
      // the parts share their chapter's title, plus their part
      const chapters = await api.chapters();
      expect(chapters[0]).toMatchObject({ number: 1, title: 'Niddhoggr' });
      expect(chapters[1]).toMatchObject({ number: 2, title: 'With Pride Part 1' });
      expect(chapters[2]).toMatchObject({ number: 2, title: 'With Pride Part 2' });
      // chapter 1, both parts of 2-4 and the open part of 19
      expect(state.selectedCount).toBe(8);
      await api.start();
      const running = await api.state();
      expect(running.run).toMatchObject({ volumes: true, chapters: 8, rows: 5 });
      expect(running.jobs.map((j) => j.title)).toEqual([
        'Chapter 2 · 2 parts',
        'Chapter 3 · 2 parts',
        'Chapter 4 · 2 parts',
      ]);
      await vi.advanceTimersByTimeAsync(60_000);
      expect((await api.state()).summary).toMatchObject({ volumes: 3, saved: 8, parts: true });
    } finally {
      vi.useRealTimers();
    }
  });

  it('counts the chapters of saved volumes when the run ends', async () => {
    vi.useFakeTimers();
    try {
      const api = createMockApi({ scenario: 'volumes', chapters: 40 });
      const state = await api.state();
      // Select chapters manually since they are indexed, not numbered
      const allChapters = await api.chapters();
      const indicesToSelect = allChapters.slice(0, 15).map((c) => c.index);
      await api.setAll(false);
      await api.setSelectedMany(indicesToSelect, true);
      await api.start();
      await vi.advanceTimersByTimeAsync(60_000);
      const { summary, running } = await api.state();
      expect(running).toBe(false);
      expect(summary).not.toBeNull();
      // Volumes 113 (1 ch: 1155), 114 (11 ch: 1156–1166), 115 (3 ch: 1167–1169); 0 loose
      expect(summary).toMatchObject({ volumes: 3, saved: 15 });
    } finally {
      vi.useRealTimers();
    }
  });

  it('sends a failed chapter as a labelled failure, with its reason as a message', async () => {
    const api = createMockApi({ chapters: 40, fail: true });
    await api.load('https://example.com/series/a');
    await api.setAll(true);
    vi.useFakeTimers();
    try {
      await api.start();
      await vi.advanceTimersByTimeAsync(60_000);
      const { summary } = await api.state();
      expect(summary!.failures).toHaveLength(1);
      expect(summary!.failures[0]).toMatchObject({
        label: expect.stringMatching(/\S/),
        reason: 'download: page 5 returned 404 Not Found',
        reasonMsg: { key: 'job.reason.download', args: { reason: 'page 5 returned 404 Not Found' } },
      });
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('the mock shared link', () => {
  const SHARED = 'https://example.com/manga/one-piece';

  it('reports a shared link as pending until the window takes it, once', async () => {
    const api = createMockApi({ shared: SHARED });
    expect((await api.state()).sharedPending).toBe(true);
    expect(await api.takeSharedURL()).toBe(SHARED);
    expect((await api.state()).sharedPending).toBe(false);
    expect(await api.takeSharedURL()).toBe('');
  });

  it('counts the shared links, which a take leaves alone', async () => {
    const api = createMockApi({ shared: SHARED });
    expect((await api.state()).sharedSeq).toBe(1);
    await api.takeSharedURL();
    expect((await api.state()).sharedSeq).toBe(1);
    expect((await createMockApi('empty').state()).sharedSeq).toBe(0);
  });

  it('reads the link from ?shared=', () => {
    expect(mockSetupFrom('?mock&platform=ios&shared=https%3A%2F%2Fexample.com%2Fmanga%2Fone-piece').shared).toBe(SHARED);
    expect(mockSetupFrom('?mock').shared).toBe('');
  });

  it('shows no pending link when none was shared', async () => {
    expect((await createMockApi('empty').state()).sharedPending).toBeFalsy();
  });
});

describe('mockSetupFrom', () => {
  it('reads the flags and the chapter count', () => {
    expect(mockSetupFrom('?scenario=bundle&freeze&dupes&chapters=50')).toEqual({
      scenario: 'bundle',
      freeze: true,
      dupes: true,
      chapters: 50,
      site: 'multi',
      novolumes: false,
      parts: false,
      fail: false,
      skip: false,
      exists: false,
      locked: false,
      shot: false,
      fetching: false,
      epub: false,
      format: null,
      books: false,
      prompt: false,
      simpleStart: true,
      startOnLibrary: false,
      uiLanguage: 'en',
      platform: 'desktop',
      shared: '',
    });
    expect(mockSetupFrom('?nosimple').simpleStart).toBe(false);
    expect(mockSetupFrom('?startlibrary').startOnLibrary).toBe(true);
    expect(mockSetupFrom('?novolumes').novolumes).toBe(true);
    expect(mockSetupFrom('?parts').parts).toBe(true);
    expect(mockSetupFrom('?chapters=nope').chapters).toBeGreaterThan(100);
    expect(mockSetupFrom('?fail').fail).toBe(true);
    expect(mockSetupFrom('?skip').skip).toBe(true);
    expect(mockSetupFrom('?exists').exists).toBe(true);
    expect(mockSetupFrom('?locked').locked).toBe(true);
    expect(mockSetupFrom('?shot').shot).toBe(true);
    expect(mockSetupFrom('?prompt').prompt).toBe(true);
    expect(mockSetupFrom('?epub').epub).toBe(true);
  });

  it('shares a finished run on a phone, and refuses on desktop or with nothing saved', async () => {
    const phone = createMockApi({ scenario: 'done', platform: 'android' });
    expect((await phone.state()).canShare).toBe(true);
    await expect(phone.shareLast()).resolves.toBeUndefined();

    const desktop = createMockApi('done');
    expect((await desktop.state()).canShare).toBe(false);
    expect(JSON.parse(String(await desktop.shareLast().catch((e: string) => e))).key).toBe('errors.shareDesktop');

    const none = createMockApi({ scenario: 'empty', platform: 'ios' });
    expect((await none.state()).canShare).toBe(false);
    expect(JSON.parse(String(await none.shareLast().catch((e: string) => e))).key).toBe('errors.nothingToShare');
  });

  it('opens a finished run in Files on a phone, and refuses on desktop', async () => {
    const phone = createMockApi({ scenario: 'done', platform: 'ios' });
    expect((await phone.state()).canOpenFiles).toBe(true);
    await expect(phone.openInFiles()).resolves.toBeUndefined();

    const desktop = createMockApi('done');
    expect((await desktop.state()).canOpenFiles).toBe(false);
    expect(JSON.parse(String(await desktop.openInFiles().catch((e: string) => e))).key).toBe('errors.filesDesktop');

    expect((await createMockApi({ scenario: 'empty', platform: 'ios' }).state()).canOpenFiles).toBe(false);
  });

  it('reports a phone platform for ?platform=android or ios, and the desktop otherwise', () => {
    expect(mockSetupFrom('?platform=android').platform).toBe('android');
    expect(mockSetupFrom('?mock&platform=ios').platform).toBe('ios');
    expect(mockSetupFrom('?platform=windows').platform).toBe('desktop');
    expect(mockSetupFrom('').platform).toBe('desktop');
  });

  it('states the platform it was set up with', async () => {
    expect((await createMockApi({ scenario: 'empty', platform: 'android' }).state()).platform).toBe('android');
    expect((await createMockApi('empty').state()).platform).toBe('desktop');
  });

  it('starts with EPUB as the format when epub is set', async () => {
    expect((await createMockApi({ scenario: 'loaded', epub: true }).state()).options.format).toBe('epub');
    expect((await createMockApi('loaded').state()).options.format).toBe('cbz');
  });

  it('reads the output format from ?format=, and leaves it to the platform otherwise', () => {
    expect(mockSetupFrom('?format=pdf').format).toBe('pdf');
    expect(mockSetupFrom('?format=cbr').format).toBe('cbr');
    expect(mockSetupFrom('?format=bogus').format).toBeNull();
    expect(mockSetupFrom('?mock').format).toBeNull();
  });

  it('starts an iPhone on EPUB, unless the format says otherwise', async () => {
    expect((await createMockApi({ scenario: 'loaded', platform: 'ios' }).state()).options.format).toBe('epub');
    expect((await createMockApi({ scenario: 'loaded', platform: 'ios', format: 'cbz' }).state()).options.format).toBe('cbz');
    expect((await createMockApi({ scenario: 'loaded', platform: 'android' }).state()).options.format).toBe('cbz');
    expect((await createMockApi({ scenario: 'loaded', platform: 'ios', epub: false, format: 'pdf' }).state()).options.format).toBe('pdf');
  });

  const rejectKey = async (p: Promise<unknown>) => JSON.parse(String(await p.catch((e: string) => e))).key;

  it('gives each done row its file on a phone, and a Books state on an iPhone with EPUB or PDF', async () => {
    const epub = await createMockApi({ scenario: 'done', platform: 'ios' }).state();
    const done = epub.jobs.filter((j) => j.state === 'done');
    expect(done.length).toBeGreaterThan(1);
    expect(done.every((j) => !!j.file && j.books === 'ready')).toBe(true);
    expect(new Set(done.map((j) => j.file)).size).toBe(done.length);
    expect(epub.canShare).toBe(true);

    const pdf = await createMockApi({ scenario: 'done', platform: 'ios', format: 'pdf' }).state();
    expect(pdf.jobs.filter((j) => j.state === 'done').every((j) => j.books === 'ready')).toBe(true);

    const cbz = await createMockApi({ scenario: 'done', platform: 'ios', format: 'cbz' }).state();
    expect(cbz.jobs.some((j) => !!j.file)).toBe(true);
    expect(cbz.jobs.some((j) => j.books !== undefined)).toBe(false);

    const android = await createMockApi({ scenario: 'done', platform: 'android' }).state();
    expect(android.jobs.some((j) => !!j.file)).toBe(true);
    expect(android.jobs.some((j) => j.books !== undefined)).toBe(false);

    const desktop = await createMockApi('done').state();
    expect(desktop.jobs.some((j) => !!j.file || j.books !== undefined)).toBe(false);
  });

  it('adds one row to Books with &books, and removes only its file', async () => {
    const api = createMockApi({ scenario: 'done', platform: 'ios', books: true });
    const [first, second] = (await api.state()).jobs.filter((j) => j.state === 'done');
    await api.addToBooks(first.file!);
    let state = await api.state();
    expect(state.summary!.booksRemoved).toBe(1);
    const row = state.jobs.find((j) => j.title === first.title && j.number === first.number)!;
    expect(row.books).toBe('added');
    expect(row.file).toBeUndefined();
    expect(state.canShare).toBe(true);
    expect((await api.log()).some((l) => l.text.startsWith(`Added ${first.file} to Books`))).toBe(true);

    await api.addToBooks(second.file!);
    state = await api.state();
    expect(state.summary!.booksRemoved).toBe(2);
    expect(state.jobs.find((j) => j.number === second.number)!.books).toBe('added');
  });

  it('empties canShare once Books has every file', async () => {
    const api = createMockApi({ scenario: 'done', platform: 'ios', books: true });
    for (const j of (await api.state()).jobs.filter((j) => j.state === 'done')) {
      await api.addToBooks(j.file!);
    }
    const state = await api.state();
    expect(state.canShare).toBe(false);
    expect(state.canOpenFiles).toBe(true);
  });

  it('keeps the file when the setting is off, and still marks the row as in Books', async () => {
    const api = createMockApi({ scenario: 'done', platform: 'ios', books: true });
    await api.setRemoveAfterBooks(false);
    const first = (await api.state()).jobs.find((j) => j.state === 'done')!;
    await api.addToBooks(first.file!);
    const state = await api.state();
    expect(state.summary!.booksRemoved).toBe(0);
    expect(state.canShare).toBe(true);
    const row = state.jobs.find((j) => j.number === first.number && j.title === first.title)!;
    expect(row.books).toBe('added');
    expect(row.file).toBe(first.file);
  });

  it('keeps two groups\' releases of one chapter apart when adding one to Books', async () => {
    const api = createMockApi({ scenario: 'done', platform: 'ios', site: 'groups', books: true });
    const done = (await api.state()).jobs.filter((j) => j.state === 'done');
    const first = done.find((j) => j.number === 600 && j.tags === ' [Alpha]')!;
    const twin = done.find((j) => j.number === 600 && j.tags === ' [Delta]')!;
    expect(twin.file).not.toBe(first.file);
    await api.addToBooks(first.file!);
    const jobs = (await api.state()).jobs;
    const other = jobs.find((j) => j.number === twin.number && j.tags === twin.tags)!;
    expect(other.books).toBe('ready');
    expect(other.file).toBe(twin.file);
  });

  it('keeps no file of a raw run', async () => {
    const state = await createMockApi({ scenario: 'done', platform: 'android', format: 'raw' }).state();
    expect(state.canShare).toBe(false);
    expect(state.jobs.some((j) => !!j.file)).toBe(false);
  });

  it('only logs addToBooks without &books', async () => {
    const api = createMockApi({ scenario: 'done', platform: 'ios' });
    const before = await api.state();
    const name = before.jobs.find((j) => j.state === 'done')!.file!;
    await api.addToBooks(name);
    const after = await api.state();
    expect(after.jobs).toEqual(before.jobs);
    expect(after.summary!.booksRemoved).toBe(0);
    expect((await api.log()).map((l) => l.text)).toContain(`would offer ${name} to Books (mock)`);
  });

  it('refuses addToBooks for an unknown file, another platform or a format Books cannot take', async () => {
    const ios = createMockApi({ scenario: 'done', platform: 'ios', books: true });
    expect(await rejectKey(ios.addToBooks('other.epub'))).toBe('errors.nothingToShare');
    const android = createMockApi({ scenario: 'done', platform: 'android', books: true });
    const name = (await android.state()).jobs.find((j) => j.state === 'done')!.file!;
    expect(await rejectKey(android.addToBooks(name))).toBe('errors.booksUnavailable');
    const cbz = createMockApi({ scenario: 'done', platform: 'ios', format: 'cbz', books: true });
    const cbzName = (await cbz.state()).jobs.find((j) => j.state === 'done')!.file!;
    expect(await rejectKey(cbz.addToBooks(cbzName))).toBe('errors.booksUnavailable');
  });

  it('shares an iPhone run normally, whatever its format', async () => {
    const api = createMockApi({ scenario: 'done', platform: 'ios', books: true });
    await api.shareLast();
    const state = await api.state();
    expect(state.summary!.booksRemoved).toBe(0);
    expect(state.canShare).toBe(true);
    expect((await api.log()).map((l) => l.text)).toContain("would share the last run's files (mock)");
  });

  it('turns the Books setting on by default, and saves it', async () => {
    const api = createMockApi({ scenario: 'empty', platform: 'ios' });
    expect((await api.state()).prefs.removeAfterBooks).toBe(true);
    await api.setRemoveAfterBooks(false);
    expect((await api.state()).prefs.removeAfterBooks).toBe(false);
    await api.setRemoveAfterBooks(true);
    expect((await api.state()).prefs.removeAfterBooks).toBe(true);
  });

  it('reads the site, defaulting to multi', () => {
    expect(mockSetupFrom('?site=plus').site).toBe('plus');
    expect(mockSetupFrom('?site=bogus').site).toBe('multi');
  });
});

describe('mock filters', () => {
  it('lists chapters in Japanese UI, titled on every site', async () => {
    for (const site of ['multi', 'plus', 'groups', 'none'] as const) {
      const api = createMockApi({ scenario: 'loaded', site, uiLanguage: 'ja' });
      const titles = (await api.chapters()).map((c) => c.title);
      expect(titles.length, site).toBeGreaterThan(0);
      expect(titles.every((t) => t !== ''), site).toBe(true);
    }
    const ja = createMockApi({ scenario: 'loaded', site: 'multi', uiLanguage: 'ja' });
    expect((await ja.state()).languages?.selected).toBe('ja');
  });

  it('titles the list in the filter language: ja under an English window, English under a Japanese one', async () => {
    const english = createMockApi({ uiLanguage: 'en', chapters: 597 });
    await english.load('https://example.com/series/a');
    await english.setOptions({ ...(await english.state()).options, language: 'ja' });
    await english.load((await english.state()).url);
    const jaTitles = await english.chapters();
    expect(jaTitles.find((c) => c.number === 598)!.title).toBe('２年後');
    // 633 has no Japanese title in the set, so it keeps its English one
    expect(jaTitles.find((c) => c.number === 633)!.title).toBe('Friend or Foe');
    expect((await english.state()).title).toBe('ONE PIECE');

    const japanese = createMockApi({ uiLanguage: 'ja', chapters: 5 });
    await japanese.load('https://example.com/series/a');
    await japanese.setOptions({ ...(await japanese.state()).options, language: 'en' });
    await japanese.load((await japanese.state()).url);
    expect((await japanese.state()).languages).toMatchObject({ selected: 'en' });
    expect((await japanese.chapters())[0]).toMatchObject({ number: 1190, title: 'Those Whose Death Brings Celebration' });
    expect((await japanese.state()).title).toBe('One Piece');
  });

  it('offers the languages of the site, and none for a site without them', async () => {
    const multi = createMockApi({ scenario: 'loaded', site: 'multi' });
    // multi site: ca, en, es with All; the window's language (English by default) is shown
    expect((await multi.state()).languages).toEqual({ values: ['ca', 'en', 'es', 'ja'], all: true, selected: 'en' });
    expect((await multi.state()).scanlators).toBeNull();

    const none = createMockApi({ scenario: 'loaded', site: 'none' });
    expect((await none.state()).languages).toBeNull();
    expect((await none.state()).scanlators).toBeNull();
  });

  it('shows the default edition of a site with no All, and every group of a site that lists groups', async () => {
    const plus = createMockApi({ scenario: 'loaded', site: 'plus' });
    expect((await plus.state()).languages).toEqual({ values: ['en', 'es'], all: false, selected: 'en' });

    const groups = createMockApi({ scenario: 'loaded', site: 'groups' });
    expect((await groups.state()).scanlators).toEqual({ values: ['Alpha', 'Delta'], all: true, selected: 'all' });
  });

  it('lists no filters before a load', async () => {
    const api = createMockApi({ scenario: 'empty', site: 'multi' });
    expect((await api.state()).languages).toBeNull();
  });

  it('falls back to all on a language the series lacks, and logs it', async () => {
    const api = createMockApi({ scenario: 'loaded', site: 'multi' });
    await api.setOptions({ ...(await api.state()).options, language: 'xx' });
    await api.load((await api.state()).url);

    const state = await api.state();
    expect(state.options.language).toBe('all');
    expect(state.loadedLanguage).toBe('all');
    expect(state.stale).toBe(false);
    expect((await api.log()).map((l) => l.text)).toContain(
      "language \"xx\" isn't in this series, loading all of them instead",
    );
  });

  it('falls back to the edition the URL points at where the site has no all, and names it', async () => {
    const api = createMockApi({ scenario: 'loaded', site: 'plus' });
    await api.setOptions({ ...(await api.state()).options, language: 'xx' });
    await api.load((await api.state()).url);

    expect((await api.state()).options.language).toBe('en');
    expect((await api.state()).languages?.selected).toBe('en');
    expect((await api.log()).map((l) => l.text)).toContain('language "xx" isn\'t in this series, loading "en" instead');
  });

  it('matches a typed language ignoring case, and takes the listed spelling', async () => {
    const api = createMockApi({ scenario: 'loaded', site: 'multi' });
    await api.setOptions({ ...(await api.state()).options, language: 'ES' });
    await api.load((await api.state()).url);

    expect((await api.state()).options.language).toBe('es');
    expect((await api.state()).loadedLanguage).toBe('es');
    expect((await api.log()).map((l) => l.text)).not.toContain(
      'language "ES" isn\'t in this series, loading all of them instead',
    );
  });

  it('is not stale while a reload started by a filter change runs', async () => {
    const api = createMockApi({ scenario: 'loaded', site: 'multi' });
    await api.setOptions({ ...(await api.state()).options, language: 'es' });
    expect((await api.state()).stale).toBe(true);

    const reload = api.load((await api.state()).url);
    expect((await api.state()).loading).toBe(true);
    expect((await api.state()).stale).toBe(false);
    await reload;
    expect((await api.state()).stale).toBe(false);
  });
});

describe('mock locked chapters', () => {
  it('lists none by default, and every 50th chapter with &locked', async () => {
    const plain = await createMockApi({ scenario: 'loaded' }).chapters();
    expect(plain.some((c) => c.locked)).toBe(false);

    const locked = (await createMockApi({ scenario: 'loaded', locked: true }).chapters()).filter((c) => c.locked);
    expect(locked.length).toBeGreaterThan(0);
    expect(locked.every((c) => c.number % 50 === 0)).toBe(true);
  });

  it('never selects a locked chapter, by click, span, All or range', async () => {
    const api = createMockApi({ scenario: 'empty', locked: true });
    await api.load('https://example.com/manga/one-piece');
    const list = await api.chapters();
    const lockedIdx = list.filter((c) => c.locked).map((c) => c.index);
    expect(lockedIdx.length).toBeGreaterThan(0);

    await api.setSelected(lockedIdx[0], true);
    await api.setSelectedMany(lockedIdx, true);
    expect(await api.selection()).toEqual([]);

    await api.setAll(true);
    expect((await api.selection()).length).toBe(list.length - lockedIdx.length);
    expect((await api.selection()).some((i) => lockedIdx.includes(i))).toBe(false);

    await api.setAll(false);
    const first = list[0].number;
    const n = await api.selectRange(`${first}-${list[list.length - 1].number}`);
    expect(n).toBe(list.length - lockedIdx.length);
  });
});

describe('one-click update', () => {
  it('is offered in the update scenario, but not in the screenshot', async () => {
    expect((await createMockApi('update').state()).update?.oneClick).toBe(true);
    expect((await createMockApi({ scenario: 'update', shot: true }).state()).update?.oneClick).toBe(false);
  });
});

describe('mock fetching rows', () => {
  it('starts each chapter fetching its pages, then downloading them', async () => {
    const api = createMockApi({ scenario: 'running', fetching: true, freeze: true });
    const rows = (await api.state()).jobs;
    expect(rows.some((j) => j.state === 'fetching' && j.total === 0 && j.status !== '')).toBe(true);
    expect(rows.some((j) => j.state === 'downloading')).toBe(true);
  });

  it('keeps the other running scenarios free of fetching rows', async () => {
    const rows = (await createMockApi({ scenario: 'running', freeze: true }).state()).jobs;
    expect(rows.some((j) => j.state === 'fetching')).toBe(false);
  });
});

describe('mock languages', () => {
  // the newest five chapters' titles, which the lists have for 1190 (the first)
  const first = {
    en: 'Those Whose Death Brings Celebration',
    es: 'Su muerte es motivo de alegría',
    ca: 'Algú de qui se celebra la mort',
    ja: '死んで喜ばれる者',
  };

  it.each(['en', 'es', 'ca', 'ja'] as const)('shows %s as the selected filter and lists its titles', async (lang) => {
    const api = createMockApi({ scenario: 'loaded', uiLanguage: lang, chapters: 5 });
    expect((await api.state()).languages).toMatchObject({ selected: lang });
    await api.load('https://example.com/series/a');
    expect((await api.state()).languages).toMatchObject({ selected: lang, values: ['ca', 'en', 'es', 'ja'] });
    expect((await api.chapters())[0]).toMatchObject({ number: 1190, title: first[lang] });
  });

  it('lists the chapters of the language the filter is set to on reload', async () => {
    const api = createMockApi({ uiLanguage: 'en', chapters: 5 });
    await api.load('https://example.com/series/a');
    await api.setOptions({ ...(await api.state()).options, language: 'es' });
    await api.load((await api.state()).url);
    expect((await api.state()).languages).toMatchObject({ selected: 'es' });
    expect((await api.chapters())[0].title).toBe(first.es);
  });

  it('repeats every fifth chapter in the site\'s other language with dupes', async () => {
    const api = createMockApi({ uiLanguage: 'es', dupes: true, chapters: 5 });
    await api.load('https://example.com/series/a');
    const copies = (await api.chapters()).filter((c) => c.number === 1190);
    expect(copies.map((c) => [c.language, c.title])).toEqual([
      ['es', first.es],
      ['ca', first.ca],
    ]);
  });
});

describe('mockSetupFrom language', () => {
  it('starts in English unless ?lang picks a language, and ?lang=system follows the browser', () => {
    expect(mockSetupFrom('?mock').uiLanguage).toBe('en');
    expect(mockSetupFrom('?mock&lang=es').uiLanguage).toBe('es');
    expect(mockSetupFrom('?lang=ca').uiLanguage).toBe('ca');
    expect(mockSetupFrom('?lang=ja').uiLanguage).toBe('ja');
    expect(mockSetupFrom('?lang=system').uiLanguage).toBe('');
    expect(mockSetupFrom('?lang=fr').uiLanguage).toBe('en');
  });
});

describe('mock app preferences', () => {
  it('starts with the language it was set up with', async () => {
    expect((await createMockApi('empty').state()).prefs).toEqual({
      uiLanguage: 'en',
      checkUpdates: true,
      simpleStart: true,
      startOnLibrary: false,
      removeAfterBooks: true,
    });
    expect((await createMockApi({ uiLanguage: 'es' }).state()).prefs.uiLanguage).toBe('es');
  });

  it('keeps the language and pushes it', async () => {
    const api = createMockApi('empty');
    const pushed: State[] = [];
    const stop = api.onState((s) => pushed.push(s));
    await api.setUILanguage('ca');
    expect(pushed.at(-1)?.prefs.uiLanguage).toBe('ca');
    expect((await api.state()).prefs.uiLanguage).toBe('ca');
    await api.setUILanguage('');
    expect((await api.state()).prefs.uiLanguage).toBeUndefined();
    stop();
  });

  it('turning updates off clears the update and pushes that, and on brings the check back', async () => {
    const api = createMockApi('update');
    expect((await api.state()).update).not.toBeNull();
    const pushed: State[] = [];
    const stop = api.onState((s) => pushed.push(s));
    await api.setCheckUpdates(false);
    expect(pushed.at(-1)?.prefs.checkUpdates).toBe(false);
    expect(pushed.at(-1)?.update).toBeNull();
    await api.setCheckUpdates(true);
    expect((await api.state()).update).not.toBeNull();
    stop();
  });
});

describe('mock messages', () => {
  it('sends the browser alert as a message the window translates', async () => {
    const state = await createMockApi({ scenario: 'check', freeze: true }).state();
    expect(state.browserAlertMsg).toEqual({
      key: 'browser.alertNamed',
      args: { browser: 'Brave', host: 'check.example.com' },
      text: state.browserAlert,
    });
    expect(say(createT('es'), state.browserAlertMsg, state.browserAlert)).toContain(
      'Brave ha abierto una ventana para superar una comprobación en check.example.com.',
    );
  });

  it('sends a failed load as a message, with the text it had', async () => {
    const state = await createMockApi('error').state();
    expect(state.loadErrorMsg).toEqual({
      key: 'errors.loadChapters',
      args: { reason: 'unexpected status 403 Forbidden' },
      text: "Couldn't fetch the chapter list: unexpected status 403 Forbidden",
    });
    expect(state.loadError).toBe(state.loadErrorMsg?.text);
  });

  it('sends the rows of a running volume download with their title and phase as messages', async () => {
    const api = createMockApi({ scenario: 'volumes-running', freeze: true });
    const state = await api.state();
    const row = state.jobs[0];
    expect(row.volume).toBe(true);
    expect(row.titleMsg?.key).toBe('job.title.volume');
    expect(row.titleMsg?.text).toBe(row.title);
    expect(row.statusMsg?.text ?? '').toBe(row.status);
    const log = await api.log();
    expect(log.some((l) => /^Downloading \d+ chapters? of /.test(l.text))).toBe(true);
  });

  it('sends the bundle row and its phase as messages', async () => {
    const state = await createMockApi({ scenario: 'bundle', freeze: true }).state();
    const bundle = state.jobs[0];
    expect(bundle.titleMsg).toEqual({ key: 'job.title.bundle', args: { range: `1-${state.run.chapters}` }, text: bundle.title });
    expect(bundle.statusMsg?.text).toBe(bundle.status);
  });
});

describe('the mock library', () => {
  const ENTRY_KEYS = [
    'chapterRange', 'chapters', 'existing', 'fileTag', 'files', 'host', 'id', 'invalid', 'last', 'lastSaved', 'latest',
    'line', 'locked', 'own', 'probeError', 'probing', 'title', 'updated', 'url', 'values', 'volumes',
  ];
  const OPTION_KEYS = [
    'browserVisible', 'compress', 'concurrency', 'concurrencyPages', 'convertImages', 'filenameTemplate', 'format', 'jpegQuality',
    'language', 'outputDir', 'packAs', 'readingDirection', 'retry', 'scanlator', 'seriesFolder', 'skipExisting', 'skipPages',
  ];
  const LIBRARY_KEYS = ['defaults', 'entries', 'error', 'exists', 'notice', 'outputDir', 'path', 'rev', 'text'];
  const FILE_TAGS = ['', 'added', 'changed'];

  /** Each field of a library has the shape the Go side sends, every list an array */
  function expectLibraryShape(library: Record<string, unknown>) {
    expect(Object.keys(library).sort()).toEqual(LIBRARY_KEYS);
    expect(typeof library.path).toBe('string');
    expect(typeof library.exists).toBe('boolean');
    expect(typeof library.rev).toBe('string');
    expect(typeof library.outputDir).toBe('string');
    expect(typeof library.text).toBe('string');
    const defaults = library.defaults as Record<string, unknown>;
    expect(Object.keys(defaults).sort()).toEqual(['own', 'values', 'volumes']);
    expect(Object.keys(defaults.values as object).sort()).toEqual(OPTION_KEYS);
    expect(Array.isArray(defaults.own)).toBe(true);
    expect(Array.isArray(library.entries)).toBe(true);
    for (const entry of library.entries as Record<string, unknown>[]) {
      expect(Object.keys(entry).sort()).toEqual(ENTRY_KEYS);
      expect(Array.isArray(entry.own)).toBe(true);
      expect(Object.keys(entry.values as object).sort()).toEqual(OPTION_KEYS);
      expect(FILE_TAGS).toContain(entry.fileTag);
      expect(typeof entry.probing).toBe('boolean');
    }
  }

  const scenarios = ['library-empty', 'library', 'library-invalid', 'library-changed', 'library-broken'] as const;

  for (const scenario of scenarios) {
    it(`gives ${scenario} a library of the exact shape`, async () => {
      const library = await createMockApi(scenario).library();
      expectLibraryShape(library as unknown as Record<string, unknown>);
    });
  }

  it('starts a library scenario with its file, and the other scenarios with none', async () => {
    expect((await createMockApi('library').library()).entries).toHaveLength(6);
    expect((await createMockApi('library-empty').library()).exists).toBe(false);
    expect((await createMockApi('empty').library()).entries).toEqual([]);
    expect((await createMockApi('library').state()).library.count).toBe(6);
  });

  it('lists invalid entries, a file changed on disk, and an unreadable file in their scenarios', async () => {
    const invalid = await createMockApi('library-invalid').library();
    expect(invalid.entries.filter((e) => e.invalid !== null)).toHaveLength(4);
    const changed = await createMockApi('library-changed').library();
    expect(changed.notice).toEqual({ added: 1, changed: 1, removed: 0 });
    expect(changed.entries.map((e) => e.fileTag)).toContain('added');
    const broken = await createMockApi('library-broken').library();
    // the line is the bad setting's own, in the text the file holds
    const formt = broken.text.split('\n').indexOf('  formt: pdf') + 1;
    expect(formt).toBeGreaterThan(0);
    expect(broken.error).toEqual({ line: formt, reason: 'unknown option "formt"' });
  });

  it('clears the notice and the file tags when dismissed, and emits the library', async () => {
    const api = createMockApi('library-changed');
    const pushed = vi.fn();
    api.onLibrary(pushed);
    await api.dismissLibraryNotice();
    const library = await api.library();
    expect(library.notice).toBeNull();
    expect(library.entries.every((e) => e.fileTag === '')).toBe(true);
    expect(pushed).toHaveBeenCalledTimes(1);
  });

  it('reads the file again on reload, clearing the notice', async () => {
    const api = createMockApi('library-changed');
    const library = await api.reloadLibrary();
    expect(library.notice).toBeNull();
    expect((await api.checkLibrary()).entries).toHaveLength(7);
  });
});

describe('the mock library writes', () => {
  /** A refusal reaches the window as the backend's message, JSON, with its key */
  async function refusalOf(promise: Promise<unknown>): Promise<string> {
    const error = await promise.then(
      () => {
        throw new Error('expected a refusal');
      },
      (e: unknown) => e,
    );
    return JSON.parse(error as string).key as string;
  }

  it('adds a URL as the last series, with its host and no title, and pushes the library', async () => {
    const api = createMockApi('library');
    const pushed = vi.fn();
    api.onLibrary(pushed);
    const library = await api.addLibraryEntry('https://mangadex.org/title/abc/new-series');
    expect(library.entries).toHaveLength(7);
    const added = library.entries[6];
    expect(added.url).toBe('https://mangadex.org/title/abc/new-series');
    expect(added.host).toBe('mangadex.org');
    expect(added.title).toBe('');
    expect(added.invalid).toBeNull();
    expect(library.text).toContain('  - https://mangadex.org/title/abc/new-series');
    expect(pushed).toHaveBeenCalledTimes(1);
    expect((await api.state()).library.count).toBe(7);
  });

  it('adds the first series to an empty library and creates its file', async () => {
    const library = await createMockApi('library-empty').addLibraryEntry('https://mangadex.org/title/abc');
    expect(library.entries).toHaveLength(1);
    expect(library.exists).toBe(true);
  });

  it('saves a URL that is not http(s) as typed, and marks it invalid with the reason', async () => {
    const library = await createMockApi('library').addLibraryEntry('one piece');
    const added = library.entries[6];
    expect(added.url).toBe('one piece');
    expect(added.host).toBe('');
    expect(added.invalid).toEqual({
      reason: expect.any(String),
      reasonMsg: { key: 'library.invalid.notURL', text: expect.any(String) },
      key: 'url',
      editable: true,
    });
  });

  it('sets, clears and refuses a series chapter range, and clearing all clears it too', async () => {
    const api = createMockApi('library-options');
    const entries = (await api.library()).entries;
    const frieren = entries.find((e) => e.title.startsWith('Frieren'))!;
    const blackClover = entries.find((e) => e.title === 'Black Clover')!;
    expect(blackClover.chapterRange).toBe('1000-');

    const set = await api.setLibraryOption(frieren.id, 'chapters', '1-10,12');
    const framed = set.entries.find((e) => e.id === frieren.id)!;
    expect(framed.chapterRange).toBe('1-10,12');
    expect(framed.own).toContain('chapters');
    expect(set.text).toContain('chapters: 1-10,12');

    await expect(api.setLibraryOption(frieren.id, 'chapters', 'abc')).rejects.toThrow(
      'invalid chapters "abc": write them like 1-10,12 or 1000-',
    );

    const cleared = await api.clearLibraryOption(frieren.id, 'chapters');
    const back = cleared.entries.find((e) => e.id === frieren.id)!;
    expect(back.chapterRange).toBe('');
    expect(back.own).not.toContain('chapters');

    const all = await api.clearLibraryOptions(blackClover.id);
    expect(all.entries.find((e) => e.id === blackClover.id)!.chapterRange).toBe('');
  });

  it('refuses a chapter range with a space around its dash, as the backend does', async () => {
    const api = createMockApi('library-options');
    const frieren = (await api.library()).entries.find((e) => e.title.startsWith('Frieren'))!;
    await expect(api.setLibraryOption(frieren.id, 'chapters', '1 - 10')).rejects.toThrow('invalid chapters "1 - 10"');
    await expect(api.setLibraryOption(frieren.id, 'chapters', '1-10, 12')).resolves.toBeDefined();
  });

  it('refuses to set a chapter range in the defaults', async () => {
    const api = createMockApi('library-options');
    await expect(api.setLibraryDefault('chapters', '1-10')).rejects.toThrow("can't be set in defaults");
  });

  it('refuses a URL the library already has', async () => {
    const api = createMockApi('library');
    const existing = (await api.library()).entries[0].url;
    expect(await refusalOf(api.addLibraryEntry(existing))).toBe('errors.libraryDuplicate');
    expect((await api.library()).entries).toHaveLength(6);
  });

  it('sets a series URL, keeping its own options and dropping what the cache knew of the old one', async () => {
    const api = createMockApi('library');
    const bk = (await api.library()).entries.find((e) => e.title === 'Berserk');
    expect(bk).toBeDefined();
    const library = await api.setLibraryEntryURL(bk!.id, '  https://mangadex.org/title/other  ');
    const changed = library.entries.find((e) => e.id === bk!.id);
    expect(changed?.url).toBe('https://mangadex.org/title/other');
    expect(changed?.title).toBe('');
    expect(changed?.own).toEqual(bk!.own);
    expect(changed?.values.format).toBe('epub');
  });

  it('removes a series when its URL is set empty', async () => {
    const api = createMockApi('library');
    const first = (await api.library()).entries[0];
    const library = await api.setLibraryEntryURL(first.id, '');
    expect(library.entries).toHaveLength(5);
    expect(library.entries.some((e) => e.id === first.id)).toBe(false);
  });

  it('refuses a URL another series has, and a series that is gone', async () => {
    const api = createMockApi('library');
    const [first, second] = (await api.library()).entries;
    expect(await refusalOf(api.setLibraryEntryURL(second.id, first.url))).toBe('errors.libraryDuplicate');
    expect(await refusalOf(api.setLibraryEntryURL(99, 'https://mangadex.org/x'))).toBe('errors.libraryNoEntry');
    expect(await refusalOf(api.removeLibraryEntry(99))).toBe('errors.libraryNoEntry');
    expect(await refusalOf(api.moveLibraryEntry(99, 0))).toBe('errors.libraryNoEntry');
  });

  it('removes a series with the button, and pushes the change', async () => {
    const api = createMockApi('library');
    const pushed = vi.fn();
    api.onLibrary(pushed);
    const last = (await api.library()).entries[5];
    const library = await api.removeLibraryEntry(last.id);
    expect(library.entries).toHaveLength(5);
    expect(pushed).toHaveBeenCalledTimes(1);
  });

  it('moves a series to a position, clamped to the list', async () => {
    const api = createMockApi('library');
    const [first, , , , , last] = (await api.library()).entries;
    const moved = await api.moveLibraryEntry(first.id, 2);
    expect(moved.entries.map((e) => e.id)).toEqual([2, 3, 1, 4, 5, 6]);
    expect(moved.text.indexOf(first.url)).toBeGreaterThan(moved.text.indexOf('series:'));
    const end = await api.moveLibraryEntry(last.id, 99);
    expect(end.entries[5].id).toBe(last.id);
    const top = await api.moveLibraryEntry(last.id, -3);
    expect(top.entries[0].id).toBe(last.id);
  });

  it('refuses every write while the file has an error, as the backend does', async () => {
    const api = createMockApi('library-broken');
    const [first] = (await api.library()).entries;
    expect(await refusalOf(api.addLibraryEntry('https://mangadex.org/title/abc'))).toBe('errors.libraryUnreadable');
    expect(await refusalOf(api.setLibraryEntryURL(first.id, 'https://mangadex.org/x'))).toBe('errors.libraryUnreadable');
    expect(await refusalOf(api.removeLibraryEntry(first.id))).toBe('errors.libraryUnreadable');
    expect(await refusalOf(api.moveLibraryEntry(first.id, 1))).toBe('errors.libraryUnreadable');
    expect((await api.library()).entries).toHaveLength(6);
  });
  it('applies a default to the rows and the YAML text, and a built-in value clears its line', async () => {
    const api = createMockApi('library');
    const pushed = vi.fn();
    api.onLibrary(pushed);
    const first = await api.library();
    // "Berserk" sets its own format, so the default leaves its row alone
    const berserk = first.entries.find((e) => e.title === 'Berserk');
    expect(berserk?.values.format).toBe('epub');
    const epub = await api.setLibraryDefault('format', 'pdf');
    expect(epub.defaults.values.format).toBe('pdf');
    expect(epub.text).toContain('  format: pdf');
    expect(epub.entries.find((e) => e.title === 'One Piece')?.values.format).toBe('pdf');
    expect(epub.entries.find((e) => e.title === 'Berserk')?.values.format).toBe('epub');
    expect(epub.defaults.own).toContain('format');
    expect(pushed).toHaveBeenCalledTimes(1);
    // the built-in value clears the key again, so the file names no format at all
    const cbz = await api.clearLibraryDefault('format');
    expect(cbz.defaults.values.format).toBe('cbz');
    expect(cbz.defaults.own).not.toContain('format');
    // the defaults' lines are indented two spaces; an entry's own option is four
    expect(cbz.text).not.toContain('\n  format:');
  });

  it('writes Pack as as the volumes setting, and clears it for chapters', async () => {
    const api = createMockApi('library');
    const merged = await api.setLibraryDefault('volumes', 'parts');
    expect(merged.defaults.values.packAs).toBe('parts');
    expect(merged.text).toContain('  volumes: parts');
    const chapters = await api.setLibraryDefault('volumes', '');
    expect(chapters.defaults.values.packAs).toBe('chapters');
    expect(chapters.defaults.own).not.toContain('packAs');
  });

  it('keeps the folder the file names, and writes the folder the picker gives', async () => {
    const library = await createMockApi('library').chooseLibraryFolder('Choose');
    expect(library.outputDir).toBe('/Users/reader/Comics');
    expect(library.text).toContain('  output-dir: /Users/reader/Comics');
  });

  it('prints the flag names and value spellings a series.yaml holds, for the defaults and each series', async () => {
    const api = createMockApi('library');
    const epub = await api.setLibraryDefault('format', 'epub');
    expect(epub.text).toContain('  format: epub');
    expect(epub.text).not.toContain('outputDir');
    // Berserk sets its own format and packs volumes: its volumes key is auto, as the file spells it
    expect(epub.text).toContain('    format: epub');
    expect(epub.text).toContain('    volumes: auto');
    const quoted = await api.setLibraryDefault('filename-template', '{{.Series}} {{.Number}}');
    expect(quoted.text).toContain("  filename-template: '{{.Series}} {{.Number}}'");
  });

  it('prints a series with no options as a bare URL, and quotes each value as the writer does', async () => {
    const bare = await createMockApi('library').addLibraryEntry('https://mangadex.org/title/abc');
    expect(bare.text.split('\n').at(-1)).toBe('  - https://mangadex.org/title/abc');
    const language = await createMockApi('library').setLibraryDefault('language', 'no');
    expect(language.text).toContain('  language: "no"');
    const template = await createMockApi('library').setLibraryDefault('filename-template', "'q' {{.Title}}");
    expect(template.text).toContain("  filename-template: '''q'' {{.Title}}'");
  });

  it('gives the library keys of the defaults form, with the built-in values', async () => {
    const keys = await createMockApi('library').libraryKeys();
    const format = keys.find((k) => k.name === 'format');
    expect(format).toMatchObject({ field: 'format', default: 'cbz' });
    expect(keys.find((k) => k.name === 'browser-visible')?.defaultsOnly).toBe(true);
    // chapters is the series' own range, not a flag, so the CLI's key list leaves it out
    expect(keys.find((k) => k.name === 'chapters')).toBeUndefined();
  });
  it('refuses the values the backend refuses, and keeps the file as it was', async () => {
    const api = createMockApi('library');
    const before = await api.library();
    const refused = async (key: string, value: string) => {
      await expect(api.setLibraryDefault(key, value)).rejects.toThrow();
    };
    await refused('skip-pages', '2,x');
    await refused('convert-images', 'png');
    await refused('jpeg-quality', '0');
    await refused('jpeg-quality', '101');
    await refused('filename-template', '{{.Series} x');
    expect((await api.library()).text).toBe(before.text);
  });

  it('accepts the skip-pages ranges the CLI does, and an empty box clears the quality', async () => {
    const api = createMockApi('library');
    expect((await api.setLibraryDefault('skip-pages', '2,-1')).defaults.values.skipPages).toBe('2,-1');
    expect((await api.setLibraryDefault('skip-pages', '3--1')).defaults.values.skipPages).toBe('3--1');
    const quality = await api.setLibraryDefault('jpeg-quality', '80');
    expect(quality.text).toContain('  jpeg-quality: 80');
    // the form clears a blank box with clearLibraryDefault, as the backend does
    const cleared = await api.clearLibraryDefault('jpeg-quality');
    expect(cleared.defaults.own).not.toContain('jpegQuality');
    expect(cleared.text).not.toContain('jpeg-quality:');
  });

  it('keeps a volumes range when another default changes, and resets it only when volumes is cleared', async () => {
    const api = createMockApi('library');
    await api.setLibraryDefault('volumes', '1-7/8-16');
    const formatted = await api.setLibraryDefault('format', 'epub');
    expect(formatted.defaults.volumes).toBe('1-7/8-16');
    const cleared = await api.setLibraryDefault('volumes', '');
    expect(cleared.defaults.volumes).toBe('');
  });

  it('keeps the place of a default set again in the file', async () => {
    const api = createMockApi('library');
    const first = await api.setLibraryDefault('format', 'epub');
    const placed = first.defaults.own.indexOf('format');
    await api.setLibraryDefault('language', 'fr');
    const again = await api.setLibraryDefault('format', 'pdf');
    expect(again.defaults.own.indexOf('format')).toBe(placed);
  });
});

describe("the mock library's own options", () => {
  /** A refusal reaches the window as an error: the backend's message, or the mock's plain text */
  async function refused(promise: Promise<unknown>): Promise<string> {
    const error = await promise.then(
      () => {
        throw new Error('expected a refusal');
      },
      (e: unknown) => e,
    );
    return error instanceof Error ? error.message : (JSON.parse(error as string).key as string);
  }

  it('sets an option on one series, keeps the others on the defaults, and pushes the library', async () => {
    const api = createMockApi('library-options');
    const pushed = vi.fn();
    api.onLibrary(pushed);
    const op = (await api.library()).entries.find((e) => e.title === 'One Piece')!;
    const library = await api.setLibraryOption(op.id, 'compress', 'true');
    const changed = library.entries.find((e) => e.id === op.id)!;
    expect(changed.own).toEqual(expect.arrayContaining(['language', 'compress']));
    expect(changed.values.compress).toBe(true);
    expect(library.text).toContain('    compress: true');
    expect(library.entries.find((e) => e.title === 'Frieren: Beyond Journey\'s End')?.own).toEqual([]);
    expect(pushed).toHaveBeenCalledTimes(1);
  });

  it('prints chapters on a series as volumes: "no", a quoted word YAML would read as a boolean', async () => {
    const api = createMockApi('library-options');
    const nm = (await api.library()).entries.find((e) => e.title === 'Nano Machine')!;
    const library = await api.setLibraryOption(nm.id, 'volumes', 'no');
    const changed = library.entries.find((e) => e.id === nm.id)!;
    expect(changed.values.packAs).toBe('chapters');
    expect(changed.own).toContain('packAs');
    expect(library.text).toContain('    volumes: "no"');
  });

  it('writes the ranges of volumes on a series, and drops them when it packs auto', async () => {
    const api = createMockApi('library-options');
    const op = (await api.library()).entries.find((e) => e.title === 'One Piece')!;
    const ranged = await api.setLibraryOption(op.id, 'volumes', '1-7/8-16');
    const onRanges = ranged.entries.find((e) => e.id === op.id)!;
    expect(onRanges.volumes).toBe('1-7/8-16');
    expect(onRanges.own).toEqual(expect.arrayContaining(['packAs', 'volumes']));
    expect(ranged.text).toContain('    volumes: 1-7/8-16');
    const auto = await api.setLibraryOption(op.id, 'volumes', 'auto');
    const onAuto = auto.entries.find((e) => e.id === op.id)!;
    expect(onAuto.volumes).toBe('');
    expect(onAuto.own).not.toContain('volumes');
    expect(auto.text).toContain('    volumes: auto');
  });

  it('clears one option, and clears Pack as with its volumes key', async () => {
    const api = createMockApi('library-options');
    const bk = (await api.library()).entries.find((e) => e.title === 'Berserk')!;
    const format = await api.clearLibraryOption(bk.id, 'format');
    const cleared = format.entries.find((e) => e.id === bk.id)!;
    expect(cleared.own).not.toContain('format');
    expect(cleared.values.format).toBe('pdf');
    expect(format.text).not.toContain('    format: epub');

    const packAs = await api.clearLibraryOption(bk.id, 'volumes');
    const unpacked = packAs.entries.find((e) => e.id === bk.id)!;
    expect(unpacked.own).not.toEqual(expect.arrayContaining(['packAs', 'volumes']));
    expect(unpacked.volumes).toBe('');
    expect(unpacked.values.packAs).toBe('volumes');
    expect(packAs.text).not.toContain('1-7/8-16');
  });

  it('clears every option a series has a control for, retries and concurrency included', async () => {
    const api = createMockApi('library-options');
    const or = (await api.library()).entries.find((e) => e.title === 'Omniscient Reader')!;
    await api.setLibraryOption(or.id, 'language', 'es');
    await api.setLibraryOption(or.id, 'concurrency', '2');
    const cleared = await api.clearLibraryOptions(or.id);
    const series = cleared.entries.find((e) => e.id === or.id)!;
    expect(series.own).toEqual([]);
    expect(cleared.text).not.toContain('retry');
    expect(cleared.text).not.toContain('concurrency');
  });

  it('refuses a count outside its limits, as the backend does, and keeps the file as it was', async () => {
    const api = createMockApi('library-options');
    const before = await api.library();
    const or = before.entries.find((e) => e.title === 'Omniscient Reader')!;
    await expect(api.setLibraryOption(or.id, 'concurrency', '6')).rejects.toThrow();
    await expect(api.setLibraryOption(or.id, 'retry', '4')).rejects.toThrow();
    await expect(api.setLibraryDefault('concurrency-pages', '11')).rejects.toThrow();
    expect((await api.library()).text).toBe(before.text);
  });

  it('refuses a value the setting refuses, and a defaults-only setting, and keeps the file as it was', async () => {
    const api = createMockApi('library-options');
    const before = await api.library();
    const bc = before.entries.find((e) => e.title === 'Black Clover')!;
    expect(await refused(api.setLibraryOption(bc.id, 'skip-pages', 'x'))).toBe('invalid skip-pages "x"');
    expect(await refused(api.setLibraryOption(bc.id, 'browser-visible', 'true'))).toContain("can't be set on a series");
    expect(await refused(api.setLibraryOption(bc.id, 'format', ''))).toContain('no value');
    expect((await api.library()).text).toBe(before.text);
  });

  it('refuses a series that is gone, and every write while the file is unreadable', async () => {
    const api = createMockApi('library-options');
    expect(await refused(api.setLibraryOption(99, 'format', 'pdf'))).toBe('errors.libraryNoEntry');
    expect(await refused(api.clearLibraryOption(99, 'format'))).toBe('errors.libraryNoEntry');
    expect(await refused(api.clearLibraryOptions(99))).toBe('errors.libraryNoEntry');
    const broken = createMockApi('library-broken');
    const [first] = (await broken.library()).entries;
    expect(await refused(broken.setLibraryOption(first.id, 'format', 'pdf'))).toBe('errors.libraryUnreadable');
  });

  it('sets an option already in the file in its place, as the writer does', async () => {
    const api = createMockApi('library-options');
    const bk = (await api.library()).entries.find((e) => e.title === 'Berserk')!;
    const library = await api.setLibraryOption(bk.id, 'format', 'pdf');
    expect(library.text.indexOf('    format: pdf')).toBeLessThan(library.text.indexOf('    volumes: 1-7/8-16'));
  });

  it('keeps a series a map once its last option is cleared, as the writer does', async () => {
    const api = createMockApi('library-options');
    const op = (await api.library()).entries.find((e) => e.title === 'One Piece')!;
    const cleared = await api.clearLibraryOption(op.id, 'language');
    expect(cleared.text).toContain('  - url: https://mangaplus.shueisha.co.jp/titles/100020');
    expect(cleared.text).not.toContain('  - https://mangaplus.shueisha.co.jp/titles/100020');
  });

  it('keeps a bare URL bare when clearing an option it does not set', async () => {
    const api = createMockApi('library-options');
    const fr = (await api.library()).entries.find((e) => e.title.startsWith('Frieren'))!;
    const library = await api.clearLibraryOption(fr.id, 'format');
    expect(library.text).toContain('  - https://weebcentral.com/series/');
  });

  it('double-quotes the numbers YAML reads, in hex, exponent and underscore spellings too', async () => {
    const api = createMockApi('library');
    expect((await api.setLibraryDefault('language', '0x1F')).text).toContain('  language: "0x1F"');
    expect((await api.setLibraryDefault('language', '1e3')).text).toContain('  language: "1e3"');
    expect((await api.setLibraryDefault('language', '1_000')).text).toContain('  language: "1_000"');
    expect((await api.setLibraryDefault('language', 'es-419')).text).toContain('  language: es-419');
  });

  it('keeps output-dir when Reset all clears a series, as the backend does', async () => {
    const api = createMockApi('library-options');
    const or = (await api.library()).entries.find((e) => e.title === 'Omniscient Reader')!;
    await api.setLibraryOption(or.id, 'output-dir', '/Users/reader/Comics');
    const cleared = await api.clearLibraryOptions(or.id);
    const series = cleared.entries.find((e) => e.id === or.id)!;
    expect(series.own).toEqual(['outputDir']);
    expect(cleared.text).toContain('    output-dir: /Users/reader/Comics');
  });
});

describe('the mock library update', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('runs the series in file order, each to its end, and ends with a summary', async () => {
    vi.useFakeTimers();
    const api = createMockApi('library');
    await api.updateLibrary([], false);
    expect((await api.state()).library).toMatchObject({ running: true, finished: false });
    // three ticks: the first series is in its first chapter, the rest wait
    vi.advanceTimersByTime(RUN_TICK_MS * 3);
    const during = await api.libraryRun();
    expect(during.rows[0].state).toBe('downloading');
    expect(during.rows.slice(1).every((r) => r.state === 'queued')).toBe(true);

    vi.advanceTimersByTime(RUN_TICK_MS * 200);
    const run = await api.libraryRun();
    expect(run.running).toBe(false);
    expect(run.done).toBe(6);
    expect(run.summary).toMatchObject({ cancelled: false, updated: 3, upToDate: 2, failed: 1, saved: 6 });
    expect((await api.state()).library).toMatchObject({ running: false, finished: true, failed: 1 });
  });

  it('records each ended series in the library, with its result and the time', async () => {
    vi.useFakeTimers();
    const api = createMockApi('library');
    await api.updateLibrary([], false);
    vi.advanceTimersByTime(RUN_TICK_MS * 200);
    const library = await api.library();
    const omniscient = library.entries.find((e) => e.title === 'Omniscient Reader')!;
    expect(omniscient.last).toMatchObject({ result: 'failed', failed: 1 });
    expect(omniscient.updated).not.toBe('');
  });

  it('pushes the run as it moves, the rows never going back', async () => {
    vi.useFakeTimers();
    const api = createMockApi('library');
    const pushed: LibraryRun[] = [];
    api.onLibraryRun((r) => pushed.push(r));
    await api.updateLibrary([], false);
    vi.advanceTimersByTime(RUN_TICK_MS * 200);
    expect(pushed.length).toBeGreaterThan(10);
    for (let i = 1; i < pushed.length; i++) {
      pushed[i].rows.forEach((row, j) => {
        expect(row.fraction).toBeGreaterThanOrEqual(pushed[i - 1].rows[j].fraction);
      });
    }
  });

  it('lets the series in progress end on a cancel, and starts no other', async () => {
    vi.useFakeTimers();
    const api = createMockApi('library');
    await api.updateLibrary([], false);
    vi.advanceTimersByTime(RUN_TICK_MS * 3);
    await api.cancelLibrary();
    expect((await api.libraryRun()).cancelling).toBe(true);
    vi.advanceTimersByTime(RUN_TICK_MS * 200);
    const run = await api.libraryRun();
    expect(run.running).toBe(false);
    expect(run.summary?.cancelled).toBe(true);
    // the series in progress ends cancelled, with the chapter it had in flight saved
    expect(run.rows[0]).toMatchObject({ state: 'cancelled', saved: 1 });
    expect(run.rows.slice(1).every((r) => r.state === 'cancelled')).toBe(true);
  });

  it('holds where it is under freeze, as the screenshots need', async () => {
    vi.useFakeTimers();
    const api = createMockApi({ scenario: 'library', freeze: true });
    await api.updateLibrary([], false);
    vi.advanceTimersByTime(RUN_TICK_MS * 100);
    const run = await api.libraryRun();
    expect(run.running).toBe(true);
    expect(run.rows.every((r) => r.state === 'queued')).toBe(true);
  });

  it('starts part-way with library-updating, and finished with library-finished', async () => {
    const updating = await createMockApi({ scenario: 'library-updating', freeze: true }).libraryRun();
    expect(updating.running).toBe(true);
    expect(updating.rows.map((r) => r.state)).toEqual([
      'done',
      'uptodate',
      'failed',
      'downloading',
      'queued',
      'queued',
    ]);
    const finished = await createMockApi('library-finished').libraryRun();
    expect(finished.running).toBe(false);
    expect(finished.summary).toMatchObject({ updated: 3, upToDate: 2, failed: 1 });
  });

  it('counts the chapters of the series in progress, and none before it is planned', async () => {
    const rows = (await createMockApi({ scenario: 'library-updating', freeze: true }).libraryRun()).rows;
    const [clover] = rows.filter((r) => r.state === 'downloading');
    expect(clover).toMatchObject({ done: 1, total: 2 });
    expect(rows.filter((r) => r.state === 'queued').every((r) => r.done === 0 && r.total === 0)).toBe(true);
  });

  it('refuses a load or an update while the library updates, saying the library is the reason', async () => {
    const api = createMockApi({ scenario: 'library', freeze: true });
    await api.updateLibrary([], false);
    const load = await api.load('https://example.com/series').catch((e: unknown) => e);
    expect(JSON.parse(load as string).key).toBe('errors.libraryUpdating');
    const again = await api.updateLibrary([], false).catch((e: unknown) => e);
    expect(JSON.parse(again as string).key).toBe('errors.libraryUpdating');
  });

  it('refuses an update with no series to run', async () => {
    const api = createMockApi('library-empty');
    const refused = await api.updateLibrary([], false).catch((e: unknown) => e);
    expect(JSON.parse(refused as string).key).toBe('errors.libraryNothing');
  });
});

describe('the mock library: lookups and the Series screen add', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  // the refusal's message key, as the window translates it
  async function keyOf(promise: Promise<unknown>): Promise<string> {
    const error = await promise.then(
      () => {
        throw new Error('expected a refusal');
      },
      (e: unknown) => e,
    );
    return JSON.parse(error as string).key as string;
  }

  it('shows a series added by URL as checking, then gives it its title and count', async () => {
    vi.useFakeTimers();
    const api = createMockApi('library');
    const added = await api.addLibraryEntry('https://mangadex.org/title/abc/new-series');
    const url = 'https://mangadex.org/title/abc/new-series';
    expect(added.entries.find((e) => e.url === url)?.probing).toBe(true);
    vi.advanceTimersByTime(2000);
    const after = (await api.library()).entries.find((e) => e.url === url)!;
    expect(after.probing).toBe(false);
    expect(after.title).toBe('New Series');
    expect(after.chapters).toBeGreaterThan(0);
    expect(after.probeError).toBe('');
  });

  it('holds a lookup at checking under freeze', async () => {
    vi.useFakeTimers();
    const api = createMockApi({ scenario: 'library', freeze: true });
    const url = 'https://mangadex.org/title/abc/held';
    await api.addLibraryEntry(url);
    vi.advanceTimersByTime(10000);
    const held = (await api.library()).entries.find((e) => e.url === url)!;
    expect(held.probing).toBe(true);
    expect(held.title).toBe('');
  });

  it('fails the lookup of an unknown site with its reason, and keeps no title', async () => {
    vi.useFakeTimers();
    const api = createMockApi('library');
    const url = 'https://unknown.example.net/manga/far-away';
    await api.addLibraryEntry(url);
    vi.advanceTimersByTime(2000);
    const failed = (await api.library()).entries.find((e) => e.url === url)!;
    expect(failed.probing).toBe(false);
    expect(failed.title).toBe('');
    expect(failed.probeErrorMsg?.key).toBe('library.reason.notRecognised');
    expect(failed.probeError).toBe(failed.probeErrorMsg?.text);
  });

  it('adds the loaded series with its title and count, and refuses the same one again', async () => {
    const api = createMockApi('loaded');
    const { url } = await api.state();
    const count = (await api.chapters()).length;
    const library = await api.addLoadedToLibrary();
    const added = library.entries[library.entries.length - 1];
    expect(added.url).toBe(url);
    expect(added.title).toBe('One Piece');
    expect(added.chapters).toBe(count);
    expect(added.probing).toBe(false);
    expect(await keyOf(api.addLoadedToLibrary())).toBe('errors.libraryDuplicate');
  });

  it('refuses the add while no series is loaded', async () => {
    expect(await keyOf(createMockApi('library').addLoadedToLibrary())).toBe('errors.loadFirst');
    expect(await keyOf(createMockApi('empty').addLoadedToLibrary())).toBe('errors.loadFirst');
  });

  it('refuses the add while a load runs, as the backend does', async () => {
    const api = createMockApi('loaded');
    void api.load('https://example.com/manga/another');
    expect(await keyOf(api.addLoadedToLibrary())).toBe('errors.loadFirst');
  });
});

describe('the mock library: a title it already found', () => {
  it('gives a URL added again its title and count at once, without a lookup', async () => {
    vi.useFakeTimers();
    try {
      const api = createMockApi('loaded');
      const { url } = await api.state();
      const loaded = await api.addLoadedToLibrary();
      const id = loaded.entries[loaded.entries.length - 1].id;
      await api.removeLibraryEntry(id);
      const again = await api.addLibraryEntry(url);
      const row = again.entries[again.entries.length - 1];
      expect(row.probing).toBe(false);
      expect(row.title).toBe('One Piece');
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('the mock library update log', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('is empty before an update, and logs each series as it starts, with the totals at the end', async () => {
    vi.useFakeTimers();
    const api = createMockApi('library');
    expect(await api.libraryLog()).toEqual([]);
    await api.updateLibrary([], false);
    vi.advanceTimersByTime(RUN_TICK_MS * 200);
    const texts = (await api.libraryLog()).map((l) => l.text);
    expect(texts[0]).toBe('[1/6] https://mangaplus.shueisha.co.jp/titles/100020');
    expect(texts).toContain('Downloading 2 chapters of Black Clover');
    expect(texts[texts.length - 1]).toBe('library: 3 updated, 2 up to date, 1 failed, 6 new files, 0 left out');
  });

  it('gives a warning, and the failing series its chapter error with the reason', async () => {
    vi.useFakeTimers();
    const api = createMockApi('library');
    await api.updateLibrary([], false);
    vi.advanceTimersByTime(RUN_TICK_MS * 200);
    const log = await api.libraryLog();
    expect(log).toContainEqual({ level: 'warn', text: 'skipping 2 locked chapters: 380-381' });
    expect(log).toContainEqual({
      level: 'error',
      text: 'error fetching Chapter 268: needs a person to pass a check in the browser window',
    });
  });

  it('pushes the lines as the run moves, each push holding the lines before it', async () => {
    vi.useFakeTimers();
    const api = createMockApi('library');
    const pushed: LogLine[][] = [];
    api.onLibraryLog((lines) => pushed.push(lines));
    await api.updateLibrary([], false);
    vi.advanceTimersByTime(RUN_TICK_MS * 200);
    expect(pushed.length).toBeGreaterThan(5);
    for (let i = 1; i < pushed.length; i++) {
      expect(pushed[i].length).toBeGreaterThanOrEqual(pushed[i - 1].length);
    }
    expect(pushed[pushed.length - 1].at(-1)?.text).toMatch(/^library: /);
  });

  it('shows the lines a scene opens on, so a status bar has its latest line at once', async () => {
    const log = await createMockApi({ scenario: 'library-updating', freeze: true }).libraryLog();
    expect(log[log.length - 1].text).toBe('Downloading 2 chapters of Black Clover');
    expect(log.map((l) => l.text)).toContain('[3/6] https://toonily.com/serie/omniscient-reader/');
  });

  it('refuses an update when the defaults name no folder and no series has its own', async () => {
    const api = createMockApi('library');
    await api.clearLibraryDefault('output-dir');
    const refused = await api.updateLibrary([], false).catch((e: unknown) => e);
    expect(JSON.parse(refused as string).key).toBe('errors.libraryNoFolder');
  });

  it('lets an attended retry pass the check a series failed unattended', async () => {
    vi.useFakeTimers();
    const api = createMockApi('library');
    await api.updateLibrary([], false);
    vi.advanceTimersByTime(RUN_TICK_MS * 200);
    const failed = (await api.libraryRun()).rows.find((r) => r.state === 'failed')!;
    await api.updateLibrary([failed.id], true);
    vi.advanceTimersByTime(RUN_TICK_MS * 200);
    expect((await api.libraryRun()).summary).toMatchObject({ updated: 1, failed: 0, saved: 1 });
  });
});

describe('the mock library writes, folder and lookups', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('names the app folder as the output-dir when the first add creates the file', async () => {
    const library = await createMockApi('library-empty').addLibraryEntry('https://mangadex.org/title/801513ba/berserk');
    expect(library.exists).toBe(true);
    expect(library.defaults.values.outputDir).toBe('/home/reader/Downloads');
    expect(library.outputDir).toBe('/home/reader/Downloads');
  });

  it('gives the scenarios with no file a path all the same', async () => {
    expect((await createMockApi('empty').library()).path).toMatch(/series\.yaml$/);
    expect((await createMockApi('library-empty').library()).path).toMatch(/series\.yaml$/);
  });

  it('looks a series up again when its language changes, and not for any other option', async () => {
    vi.useFakeTimers();
    const api = createMockApi('library');
    await api.setLibraryOption(1, 'language', 'en');
    expect((await api.library()).entries[0].probing).toBe(true);
    vi.advanceTimersByTime(2000);
    expect((await api.library()).entries[0].probing).toBe(false);
    await api.setLibraryOption(1, 'format', 'pdf');
    expect((await api.library()).entries[0].probing).toBe(false);
  });
});

describe('the first add of a library file names the app folder', () => {
  it('lets an update run after the first add from the Series screen, as the backend does', async () => {
    const api = createMockApi('loaded');
    await api.addLoadedToLibrary();
    expect((await api.library()).defaults.values.outputDir).toBe('/home/reader/Downloads');
    await expect(api.updateLibrary([], false)).resolves.toBeUndefined();
  });

  it('lets an update run after the first add from the library, as the backend does', async () => {
    const api = createMockApi('library-empty');
    await api.addLibraryEntry('https://mangadex.org/title/801513ba-a712-498c-8f57-cae55b38cc92/berserk');
    await expect(api.updateLibrary([], false)).resolves.toBeUndefined();
  });

  it('leaves the folder of a file that already exists as it is', async () => {
    const api = createMockApi('library');
    await api.addLibraryEntry('https://example.com/series/new');
    expect((await api.library()).defaults.values.outputDir).toBe('/Users/reader/Manga');
  });

  it('turns the simple view off with the Library start, and gives it back when the Library start goes off', async () => {
    const api = createMockApi('empty');
    await api.setStartOnLibrary(true);
    expect(await api.state()).toMatchObject({ prefs: { simpleStart: false, startOnLibrary: true } });
    // the simple view's switch is locked while the Library start is on, so a set to on stays off
    await api.setSimpleStart(true);
    expect((await api.state()).prefs.simpleStart).toBe(false);
    await api.setStartOnLibrary(false);
    expect(await api.state()).toMatchObject({ prefs: { simpleStart: false, startOnLibrary: false } });
    await api.setSimpleStart(true);
    expect((await api.state()).prefs.simpleStart).toBe(true);
  });

  it('starts with the Library start on when asked to', async () => {
    expect(await createMockApi('empty').state()).toMatchObject({ prefs: { startOnLibrary: false } });
    expect(await createMockApi({ startOnLibrary: true }).state()).toMatchObject({
      prefs: { simpleStart: false, startOnLibrary: true },
    });
  });
});
