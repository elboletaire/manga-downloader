import { useEffect, useRef, useState } from 'react';
import type { Api } from './api';
import { errorText } from './format';
import { focusGate, writeClock } from './focusGate';
import { keepProgress } from './library';
import type { Library, LibraryKey, LibraryRun, LogLine } from './types';

/** A burst of focus events within this many ms makes one check */
const FOCUS_CHECK_MS = 1000;

export interface LibraryData {
  /** null until the file has been read */
  library: Library | null;
  /** The first read's failure text, when no library has come */
  failure: string | null;
  /** The update's run: its snapshot, then each push */
  run: LibraryRun | null;
  /** The update's log: its snapshot, then each push */
  log: LogLine[];
  keys: LibraryKey[];
  /** A library write is pending: every Library form locks until it settles, so two can't write at once */
  writing: boolean;
  /** Reads the file and the cache again, whether or not the file changed */
  reload: () => Promise<void>;
  /** Hides the notice of what changed on disk and clears the entries' file tags */
  dismissNotice: () => Promise<void>;
  /** The series writes: each applies the library the backend returns at once, and a refusal rejects with the reason */
  addEntry: (url: string) => Promise<Library>;
  /** Adds the loaded series, the Series screen's add; a refusal rejects, and the file is read again so the window agrees with it */
  addLoaded: () => Promise<Library>;
  setEntryURL: (id: number, url: string) => Promise<Library>;
  removeEntry: (id: number) => Promise<Library>;
  moveEntry: (id: number, to: number) => Promise<Library>;
  /** Sets a default, by its flag name; the backend clears it instead when the value is the built-in one */
  setDefault: (key: string, value: string) => Promise<Library>;
  clearDefault: (key: string) => Promise<Library>;
  /** Sets an option of one series, by its flag name, and clears one or all of them (the keys with no control stay) */
  setOption: (id: number, key: string, value: string) => Promise<Library>;
  clearOption: (id: number, key: string) => Promise<Library>;
  clearOptions: (id: number) => Promise<Library>;
  /** Picks the defaults' folder with the picker titled title; a cancelled picker changes nothing */
  chooseFolder: (title: string) => Promise<Library>;
}

/** The series writes, for the list to call */
export type LibraryWrites = Pick<LibraryData, 'addEntry' | 'setEntryURL' | 'removeEntry' | 'moveEntry'>;

/** The defaults' writes, for the Defaults form to call */
export type DefaultWrites = Pick<LibraryData, 'setDefault' | 'clearDefault' | 'chooseFolder'>;

/** The writes to one series' own options, for its options panel to call */
export type EntryWrites = Pick<LibraryData, 'setOption' | 'clearOption' | 'clearOptions'>;

/**
 * The library while the Library view is open: read on the first opening, checked
 * on each later opening, focus and return to the page, never during a write (a
 * check that overlaps one is dropped). Pushes are subscribed while it's open.
 */
export function useLibrary(api: Api, open: boolean): LibraryData {
  const [library, setLibrary] = useState<Library | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [run, setRun] = useState<LibraryRun | null>(null);
  const [log, setLog] = useState<LogLine[]>([]);
  const [keys, setKeys] = useState<LibraryKey[]>([]);
  const [writesInFlight, setWritesInFlight] = useState(0);
  // set by the first successful read, so a failed one is read again on the next opening
  const read = useRef(false);
  // writes in flight: no check runs during one
  const pending = useRef(0);
  const [gate] = useState(() => focusGate(FOCUS_CHECK_MS));
  const [writes] = useState(() => writeClock());
  // a check held by a pending write, to run when the last one settles
  const held = useRef(false);
  const afterWrites = useRef<(() => void) | null>(null);

  useEffect(() => {
    if (!open) return;
    let alive = true;
    // a push that arrives before the read is newer than it
    let pushed = false;
    let runPushed = false;
    let logPushed = false;
    const off = api.onLibrary((l) => {
      pushed = true;
      setLibrary(l);
    });
    // a bar keeps its progress from the push before, within one run (keepProgress)
    const offRun = api.onLibraryRun((r) => {
      runPushed = true;
      setRun((prev) => keepProgress(prev, r));
    });
    const offLog = api.onLibraryLog((lines) => {
      logPushed = true;
      setLog(lines);
    });
    // a check the gate or a write holds is run once afterwards: by the timer at the end of the wait, or when the last write settles
    let timer: ReturnType<typeof setTimeout> | undefined;
    const check = () => {
      if (!alive) return;
      if (pending.current > 0) {
        held.current = true;
        return;
      }
      const wait = gate.take();
      if (wait > 0) {
        if (timer === undefined) {
          timer = setTimeout(() => {
            timer = undefined;
            check();
          }, wait);
        }
        return;
      }
      const fresh = writes.since();
      api.checkLibrary().then(
        (l) => {
          if (alive && fresh()) setLibrary(l);
        },
        () => undefined,
      );
    };
    afterWrites.current = check;
    const onVisible = () => {
      if (document.visibilityState === 'visible') check();
    };

    if (read.current) {
      check();
      // the run and its log go stale while the view is closed, so each opening takes them again
      Promise.all([api.libraryRun(), api.libraryLog()]).then(
        ([r, lines]) => {
          if (!alive) return;
          if (!runPushed) setRun((prev) => keepProgress(prev, r));
          if (!logPushed) setLog(lines);
        },
        () => undefined,
      );
    } else {
      Promise.all([api.library(), api.libraryRun(), api.libraryLog(), api.libraryKeys()])
        .then(([l, r, lines, k]) => {
          if (!alive) return;
          if (!pushed) setLibrary(l);
          if (!runPushed) setRun((prev) => keepProgress(prev, r));
          if (!logPushed) setLog(lines);
          setKeys(k);
          setFailure(null);
          read.current = true;
        })
        .catch((e: unknown) => {
          if (alive) setFailure(errorText(e));
        });
    }
    window.addEventListener('focus', check);
    document.addEventListener('visibilitychange', onVisible);

    return () => {
      alive = false;
      off();
      offRun();
      offLog();
      window.removeEventListener('focus', check);
      document.removeEventListener('visibilitychange', onVisible);
      clearTimeout(timer);
      afterWrites.current = null;
    };
  }, [api, open]);

  const reload = async () => {
    writes.wrote();
    setLibrary(await api.reloadLibrary());
    setFailure(null);
  };
  const dismissNotice = async () => {
    writes.wrote();
    await api.dismissLibraryNotice();
    setLibrary((l) => l && { ...l, notice: null, entries: l.entries.map((e) => ({ ...e, fileTag: '' })) });
  };

  // each write applies the library it returns, so the list doesn't wait for the push
  const write = (call: Promise<Library>) => {
    pending.current++;
    setWritesInFlight((n) => n + 1);
    writes.wrote();
    return call
      .then((l) => {
        setLibrary(l);
        return l;
      })
      .finally(() => {
        pending.current--;
        setWritesInFlight((n) => n - 1);
        if (pending.current === 0 && held.current) {
          held.current = false;
          afterWrites.current?.();
        }
      });
  };

  return {
    library,
    failure,
    run,
    log,
    keys,
    writing: writesInFlight > 0,
    reload,
    dismissNotice,
    addEntry: (url) => write(api.addLibraryEntry(url)),
    addLoaded: () =>
      write(api.addLoadedToLibrary()).catch((e: unknown) => {
        // a refusal can be a series the window doesn't hold yet, so the library is checked again
        api.checkLibrary().then(setLibrary, () => undefined);
        throw e;
      }),
    setEntryURL: (id, url) => write(api.setLibraryEntryURL(id, url)),
    removeEntry: (id) => write(api.removeLibraryEntry(id)),
    moveEntry: (id, to) => write(api.moveLibraryEntry(id, to)),
    setDefault: (key, value) => write(api.setLibraryDefault(key, value)),
    clearDefault: (key) => write(api.clearLibraryDefault(key)),
    setOption: (id, key, value) => write(api.setLibraryOption(id, key, value)),
    clearOption: (id, key) => write(api.clearLibraryOption(id, key)),
    clearOptions: (id) => write(api.clearLibraryOptions(id)),
    chooseFolder: (title) => write(api.chooseLibraryFolder(title)),
  };
}
