// The library file as it is on disk, read-only, with its YAML coloured: the
// drawer the Show button opens. Its text comes from the library, so an edit
// shows at once. The lines are React text and spans, never markup.

import { Fragment, useEffect, useRef, useState, type KeyboardEvent } from 'react';
import { T, useI18n } from './i18n/react';
import { CopyIcon, FileIcon, XIcon } from './icons';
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
  const name = path.split(/[\\/]/).pop() ?? path;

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
      aria-labelledby="yaml-drawer-title"
      onKeyDown={(e: KeyboardEvent) => {
        if (e.key === 'Escape') {
          onClose();
        }
      }}
    >
      <div className="log-head">
        <h2 id="yaml-drawer-title">
          <T k="library.yaml.title" values={{ name }} />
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
      <pre className="log-lines yaml-lines" ref={box} tabIndex={0}>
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
