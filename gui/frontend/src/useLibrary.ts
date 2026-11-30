import { useEffect, useRef, useState } from 'react';
import type { Api } from './api';
import { errorText } from './format';
import { focusGate } from './focusGate';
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
  /** Reads the file and the cache again, whether or not the file changed */
  reload: () => Promise<void>;
  /** Hides the notice of what changed on disk and clears the entries' file tags */
  dismissNotice: () => Promise<void>;
  /** The series writes: each applies the library the backend returns at once, and a refusal rejects with the reason */
  addEntry: (url: string) => Promise<Library>;
  setEntryURL: (id: number, url: string) => Promise<Library>;
  removeEntry: (id: number) => Promise<Library>;
  moveEntry: (id: number, to: number) => Promise<Library>;
  /** Sets a default, by its flag name; the backend clears it instead when the value is the built-in one */
  setDefault: (key: string, value: string) => Promise<Library>;
  clearDefault: (key: string) => Promise<Library>;
  /** Picks the defaults' folder with the picker titled title; a cancelled picker changes nothing */
  chooseFolder: (title: string) => Promise<Library>;
}

/** The series writes, for the list to call */
export type LibraryWrites = Pick<LibraryData, 'addEntry' | 'setEntryURL' | 'removeEntry' | 'moveEntry'>;

/** The defaults' writes, for the Defaults form to call */
export type DefaultWrites = Pick<LibraryData, 'setDefault' | 'clearDefault' | 'chooseFolder'>;

/**
 * The library while the Library view is open. The first opening reads it, and
 * later openings and window focus only look at it (checkLibrary reads the file
 * again when it changed), and each opening takes the run and its log again.
 * Pushes are subscribed while it's open.
 */
export function useLibrary(api: Api, open: boolean): LibraryData {
  const [library, setLibrary] = useState<Library | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [run, setRun] = useState<LibraryRun | null>(null);
  const [log, setLog] = useState<LogLine[]>([]);
  const [keys, setKeys] = useState<LibraryKey[]>([]);
  // set by the first successful read, so a failed one is read again on the next opening
  const read = useRef(false);
  // writes in flight: a check that lands during one would hand back the library from before it
  const pending = useRef(0);
  const [gate] = useState(() => focusGate(FOCUS_CHECK_MS));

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
    const offRun = api.onLibraryRun((r) => {
      runPushed = true;
      setRun(r);
    });
    const offLog = api.onLibraryLog((lines) => {
      logPushed = true;
      setLog(lines);
    });
    // the file is checked when the view opens and when the window regains focus, at most once a burst
    const check = () => {
      if (pending.current > 0 || !gate()) return;
      api.checkLibrary().then(
        (l) => {
          if (alive) setLibrary(l);
        },
        () => undefined,
      );
    };

    if (read.current) {
      check();
      // the run and its log go stale while the view is closed, so each opening takes them again
      Promise.all([api.libraryRun(), api.libraryLog()]).then(
        ([r, lines]) => {
          if (!alive) return;
          if (!runPushed) setRun(r);
          if (!logPushed) setLog(lines);
        },
        () => undefined,
      );
    } else {
      Promise.all([api.library(), api.libraryRun(), api.libraryLog(), api.libraryKeys()])
        .then(([l, r, lines, k]) => {
          if (!alive) return;
          if (!pushed) setLibrary(l);
          if (!runPushed) setRun(r);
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

    return () => {
      alive = false;
      off();
      offRun();
      offLog();
      window.removeEventListener('focus', check);
    };
  }, [api, open]);

  const reload = async () => {
    setLibrary(await api.reloadLibrary());
    setFailure(null);
  };
  const dismissNotice = async () => {
    await api.dismissLibraryNotice();
    setLibrary((l) => l && { ...l, notice: null, entries: l.entries.map((e) => ({ ...e, fileTag: '' })) });
  };

  // each write applies the library it returns, so the list doesn't wait for the push
  const write = (call: Promise<Library>) => {
    pending.current++;
    return call
      .then((l) => {
        setLibrary(l);
        return l;
      })
      .finally(() => {
        pending.current--;
      });
  };

  return {
    library,
    failure,
    run,
    log,
    keys,
    reload,
    dismissNotice,
    addEntry: (url) => write(api.addLibraryEntry(url)),
    setEntryURL: (id, url) => write(api.setLibraryEntryURL(id, url)),
    removeEntry: (id) => write(api.removeLibraryEntry(id)),
    moveEntry: (id, to) => write(api.moveLibraryEntry(id, to)),
    setDefault: (key, value) => write(api.setLibraryDefault(key, value)),
    clearDefault: (key) => write(api.clearLibraryDefault(key)),
    chooseFolder: (title) => write(api.chooseLibraryFolder(title)),
  };
}
