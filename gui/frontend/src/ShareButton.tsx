// Share in the run summary on a phone or tablet; with books, the same sheet labelled Add to Books.
// aria-disabled while the sheet opens, so the button keeps its focus.

import { useI18n } from './i18n/react';
import { BookIcon, ShareIcon, Spinner } from './icons';
import type { ShareControl } from './share';

interface Props {
  share: ShareControl;
  className?: string;
  /** An iOS EPUB or PDF run: the sheet is offered as Add to Books */
  books?: boolean;
}

export function ShareButton({ share, className = '', books = false }: Props) {
  const { t } = useI18n();
  return (
    <button
      type="button"
      className={`btn share-btn${books ? ' books-btn' : ''}${className ? ` ${className}` : ''}`}
      aria-disabled={share.busy || undefined}
      aria-busy={share.busy || undefined}
      onClick={() => {
        if (!share.busy) {
          share.run();
        }
      }}
    >
      {share.busy ? <Spinner size={16} /> : books ? <BookIcon size={16} /> : <ShareIcon size={16} />}
      <span className="share-label">{books ? t('activity.addToBooks') : t('activity.share')}</span>
    </button>
  );
}
