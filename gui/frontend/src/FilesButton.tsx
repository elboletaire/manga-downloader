// Open in Files on a phone or tablet: in the summary (labelled, plain when Add to Books leads)
// and in a phone's dock (compact).
// aria-disabled while Files opens, so the button keeps its focus.

import { FolderIcon, Spinner } from './icons';
import { useI18n } from './i18n/react';
import type { ShareControl } from './share';

interface Props {
  files: ShareControl;
  className?: string;
  /** The dock's compact button: the stylesheet shows its label only where there's room */
  compact?: boolean;
  /** The summary's second button, under Add to Books: the plain button style, not the tinted one */
  plain?: boolean;
}

export function FilesButton({ files, className = '', compact = false, plain = false }: Props) {
  const { t } = useI18n();
  return (
    <button
      type="button"
      className={`btn files-btn${plain ? ' files-plain' : ''}${className ? ` ${className}` : ''}`}
      aria-label={compact ? t('activity.openInFilesLast') : undefined}
      aria-disabled={files.busy || undefined}
      aria-busy={files.busy || undefined}
      onClick={() => {
        if (!files.busy) {
          files.run();
        }
      }}
    >
      {files.busy ? <Spinner size={16} /> : <FolderIcon size={16} />}
      <span className="files-label">{t('activity.openInFiles')}</span>
    </button>
  );
}
