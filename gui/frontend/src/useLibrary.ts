import { useEffect, useState } from 'react';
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
 * The library while the Library view is open. It subscribes to the library's
 * pushes before taking the snapshots, as useWindow does, then looks at the file
 * again (a change on disk shows at once) and again on each window focus.
 */
export function useLibrary(api: Api, open: boolean): LibraryData {
  const [library, setLibrary] = useState<Library | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [run, setRun] = useState<LibraryRun | null>(null);
  const [keys, setKeys] = useState<LibraryKey[]>([]);

  useEffect(() => {
    if (!open) return;
    let alive = true;
    // a push that arrives before the snapshot is newer than it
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

    Promise.all([api.library(), api.libraryRun(), api.libraryKeys()])
      .then(([l, r, k]) => {
        if (!alive) return;
        if (!pushed) setLibrary(l);
        setRun(r);
        setKeys(k);
        setFailure(null);
      })
      .catch((e: unknown) => {
        if (alive) setFailure(errorText(e));
      });
    check();
    window.addEventListener('focus', check);

    return () => {
      alive = false;
      off();
      window.removeEventListener('focus', check);
    };
  }, [api, open]);

  const reload = async () => {
    setLibrary(await api.reloadLibrary());
  };
  const dismissNotice = async () => {
    await api.dismissLibraryNotice();
    setLibrary((l) => l && { ...l, notice: null, entries: l.entries.map((e) => ({ ...e, fileTag: '' })) });
  };

  return { library, failure, run, keys, reload, dismissNotice };
}
