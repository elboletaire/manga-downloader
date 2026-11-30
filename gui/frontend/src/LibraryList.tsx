// The library's list: the head with its counts, the strips about the file, the
// rows (read-only for now) and the footer, or the empty state with the happy
// mascot when the file names no series yet.

import type { ReactNode } from 'react';
import { Mascot } from './Mascot';
import { T, useI18n } from './i18n/react';
import { ErrorIcon, FileIcon, LinkIcon, RefreshIcon, SlidersIcon, Spinner } from './icons';
import { changesText, countsOf, failedLastLine, invalidReason, metaOf } from './library';
import type { Library, LibraryEntry } from './types';

interface Props {
  library: Library;
  running: boolean;
  onReload: () => void;
  onDismiss: () => void;
  onOpenFile: () => void;
}

export function LibraryList({ library, running, onReload, onDismiss, onOpenFile }: Props) {
  const { t, lang } = useI18n();
  const counts = countsOf(library);
  const { error, notice, entries } = library;
  const changes = notice === null ? '' : changesText(notice, t, lang);

  return (
    <section className="panel" aria-label={t('library.list.title')}>
      {entries.length > 0 && (
        <div className="series-head">
          <div className="series-id">
            <h2 className="series-title">{t('library.list.title')}</h2>
            <p className="series-meta">
              <span className="host">{t('library.list.series', { count: counts.series })}</span>
              {counts.own > 0 && (
                <>
                  <span>·</span>
                  <span>{t('library.list.withOwn', { count: counts.own })}</span>
                </>
              )}
              {counts.invalid > 0 && (
                <>
                  <span>·</span>
                  <span className="error-text">{t('library.list.cantUpdate', { count: counts.invalid })}</span>
                </>
              )}
            </p>
          </div>
        </div>
      )}

      {notice !== null && (
        <div className="strip info" role="status">
          <FileIcon size={14} />
          <p>
            {changes === '' ? <T k="library.changed.textNone" /> : <T k="library.changed.text" values={{ changes }} />}
          </p>
          <div className="strip-actions">
            <button type="button" className="btn small ghost" onClick={onDismiss}>
              {t('library.changed.dismiss')}
            </button>
          </div>
        </div>
      )}
      {error !== null && (
        <div className="strip bad" role="alert">
          <ErrorIcon size={14} />
          <p>
            <T k="library.broken.text" />
            <br />
            <span className="mono">
              {error.line > 0 ? t('library.broken.line', { line: error.line, reason: error.reason }) : error.reason}
            </span>
          </p>
          <div className="strip-actions">
            <button type="button" className="btn small" onClick={onOpenFile}>
              {t('library.broken.openFile')}
            </button>
            <button type="button" className="btn small" onClick={onReload} disabled={running}>
              <RefreshIcon size={13} /> {t('source.load.reload')}
            </button>
          </div>
        </div>
      )}

      {entries.length === 0 ? (
        <div className="empty-lib">
          <Mascot expression="happy" size={72} />
          <h2>{t('library.empty.title')}</h2>
          <p className="empty-note">
            <T k="library.empty.note" />
          </p>
        </div>
      ) : (
        <>
          <div className="list">
            <ol className={`lib-list${error !== null ? ' locked' : ''}`} aria-label={t('library.list.label')}>
              {entries.map((entry) => (
                <EntryRow key={entry.id} entry={entry} />
              ))}
            </ol>
          </div>
          <div className="list-foot">{t('library.list.foot')}</div>
        </>
      )}
    </section>
  );
}

/** One series: its URL, and under it what the cache knows, or why it can't run. Read-only for now. */
function EntryRow({ entry }: { entry: LibraryEntry }) {
  const { t } = useI18n();
  const own = entry.own.length;
  const failed = failedLastLine(entry.last, t);
  // inside the title line, so it shrinks first and the title and host keep their room
  const failedSpan =
    failed === '' ? null : (
      <span className="st st-failed" title={failed}>
        <ErrorIcon size={14} />
        <span>{failed}</span>
      </span>
    );

  let what: ReactNode;
  if (entry.invalid !== null) {
    what = (
      <>
        <span className="st st-invalid">
          <ErrorIcon size={14} />
        </span>
        <span className="entry-what">
          <span id={`library-why-${entry.id}`}>{invalidReason(entry.invalid, t)}</span>
          {failedSpan}
        </span>
      </>
    );
  } else if (entry.probing) {
    what = (
      <>
        <span className="st st-checking">
          <Spinner size={13} />
        </span>
        <span className="entry-what">
          <span className="host">{entry.host}</span>
          <span className="rest">· {t('library.entry.checking')}</span>
        </span>
      </>
    );
  } else {
    const meta = metaOf(entry);
    what = (
      <span className="entry-what">
        {meta.title === undefined ? (
          <span className="host">{meta.host}</span>
        ) : (
          <>
            <span className="entry-title">{meta.title}</span>
            <span className="host">{meta.host}</span>
            {meta.chapters !== undefined && <span className="rest">· {t('count.chapter', { count: meta.chapters })}</span>}
          </>
        )}
        {failedSpan}
      </span>
    );
  }

  return (
    <li className={`entry${entry.invalid !== null ? ' invalid' : ''}`}>
      <div className="entry-main">
        <span />
        <div className={`url-box entry-url${entry.invalid !== null ? ' invalid' : ''}`}>
          <LinkIcon size={14} className="url-icon" />
          <input
            className="url-input"
            readOnly
            spellCheck={false}
            value={entry.url}
            aria-invalid={entry.invalid !== null ? true : undefined}
            aria-describedby={entry.invalid !== null ? `library-why-${entry.id}` : undefined}
            aria-label={t('library.entry.urlLabel', { name: entry.title || entry.host || entry.url })}
          />
        </div>
        <span />
        <div className="entry-meta">
          {what}
          {entry.fileTag !== '' && (
            <span className="file-tag">
              {entry.fileTag === 'added' ? t('library.entry.tagAdded') : t('library.entry.tagChanged')}
            </span>
          )}
          <span className={`entry-opts${own > 0 ? ' own' : ''}`}>
            <SlidersIcon size={13} />
            {own > 0 ? (
              <>
                <span className="own-count" aria-hidden="true">
                  {own}
                </span>
                <span>{t('library.entry.ownOptions', { count: own })}</span>
                <span className="sr-only">({own})</span>
              </>
            ) : (
              <span>{t('library.entry.usesDefaults')}</span>
            )}
          </span>
        </div>
      </div>
    </li>
  );
}
