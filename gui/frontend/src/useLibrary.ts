import { useEffect, useRef, useState } from 'react';
import type { Api } from './api';
import { errorText } from './format';
import type { Library, LibraryKey, LibraryRun, LogLine } from './types';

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
}

/**
 * The library while the Library view is open. The first opening reads it, and
 * later openings and window focus only look at it (checkLibrary reads the file
 * again when it changed). Pushes are subscribed while it's open.
 */
export function useLibrary(api: Api, open: boolean): LibraryData {
  const [library, setLibrary] = useState<Library | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [run, setRun] = useState<LibraryRun | null>(null);
  const [log, setLog] = useState<LogLine[]>([]);
  const [keys, setKeys] = useState<LibraryKey[]>([]);
  // set by the first successful read, so a failed one is read again on the next opening
  const read = useRef(false);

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
    const check = () => {
      api.checkLibrary().then(
        (l) => {
          if (alive) setLibrary(l);
        },
        () => undefined,
      );
    };

    if (read.current) {
      check();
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

  return { library, failure, run, log, keys, reload, dismissNotice };
}
