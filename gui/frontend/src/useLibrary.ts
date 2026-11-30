import { useEffect, useRef, useState } from 'react';
import type { Api } from './api';
import { errorText } from './format';
import type { Library, LibraryKey, LibraryRun } from './types';

export interface LibraryData {
  /** null until the file has been read */
  library: Library | null;
  /** The first read's failure text, when no library has come */
  failure: string | null;
  run: LibraryRun | null;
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
  // the update's run: its pushes (libraryRun) subscribe here once the API has them
  const [run, setRun] = useState<LibraryRun | null>(null);
  const [keys, setKeys] = useState<LibraryKey[]>([]);
  // set by the first successful read, so a failed one is read again on the next opening
  const read = useRef(false);

  useEffect(() => {
    if (!open) return;
    let alive = true;
    // a push that arrives before the read is newer than it
    let pushed = false;
    const off = api.onLibrary((l) => {
      pushed = true;
      setLibrary(l);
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
      Promise.all([api.library(), api.libraryRun(), api.libraryKeys()])
        .then(([l, r, k]) => {
          if (!alive) return;
          if (!pushed) setLibrary(l);
          setRun(r);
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

  return { library, failure, run, keys, reload, dismissNotice };
}
