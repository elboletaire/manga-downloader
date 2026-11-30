// The library file as it is on disk, read-only, with its YAML coloured: the
// drawer over the window that the Library's Show button opens. It takes the
// file's text from the library, so an edit or a reread shows at once. The lines
// are React text and spans, never markup, so a file's content can't run.

import { Fragment, useEffect, useRef, useState, type KeyboardEvent } from 'react';
import { useI18n } from './i18n/react';
import { CopyIcon, FileIcon, XIcon } from './icons';
import { shortPath } from './library';
import { highlight } from './yamlHighlight';

interface Props {
  /** The file's path, as the library names it */
  path: string;
  /** The file as it is on disk */
  text: string;
  onClose: () => void;
  onOpenFile: () => void;
}

export function YamlDrawer({ path, text, onClose, onOpenFile }: Props) {
  const { t } = useI18n();
  const [copied, setCopied] = useState(false);
  const box = useRef<HTMLPreElement>(null);
  const lines = highlight(text);

  // opening the drawer puts the focus in it, so Escape reaches it
  useEffect(() => {
    box.current?.focus();
  }, []);

  const copy = () => {
    navigator.clipboard?.writeText(text).then(
      () => {
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
      },
      () => undefined,
    );
  };

  return (
    <section
      className="log-drawer yaml-drawer"
      id="yaml-drawer"
      aria-label={t('library.yaml.title')}
      onKeyDown={(e: KeyboardEvent) => {
        if (e.key === 'Escape') {
          onClose();
        }
      }}
    >
      <div className="log-head">
        <h2>
          {t('library.yaml.title')}: <span className="mono yaml-path">{shortPath(path)}</span>{' '}
          <span className="muted yaml-subtitle">{t('library.yaml.subtitle')}</span>
        </h2>
        <button type="button" className="btn ghost small" onClick={copy}>
          <CopyIcon size={14} /> {copied ? t('common.copied') : t('common.copy')}
        </button>
        <button type="button" className="btn ghost small" onClick={onOpenFile}>
          <FileIcon size={14} /> {t('library.yaml.openFile')}
        </button>
        <button type="button" className="btn ghost small icon-only" aria-label={t('library.yaml.close')} onClick={onClose}>
          <XIcon size={14} />
        </button>
      </div>
      <pre className="log-lines yaml-lines" ref={box} tabIndex={0} aria-label={t('library.yaml.title')}>
        {lines.map((line, i) => (
          <Fragment key={i}>
            {i > 0 && '\n'}
            {line.map((span, j) =>
              span.cls === '' ? <Fragment key={j}>{span.text}</Fragment> : <span key={j} className={span.cls}>{span.text}</span>,
            )}
          </Fragment>
        ))}
      </pre>
    </section>
  );
}
