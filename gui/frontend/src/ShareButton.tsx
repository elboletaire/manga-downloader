// Share in the run summary on a phone or tablet.
// aria-disabled while the sheet opens, so the button keeps its focus.

import { useI18n } from './i18n/react';
import { ShareIcon, Spinner } from './icons';
import type { ShareControl } from './share';

interface Props {
  share: ShareControl;
  className?: string;
}

export function ShareButton({ share, className = '' }: Props) {
  const { t } = useI18n();
  return (
    <button
      type="button"
      className={`btn share-btn${className ? ` ${className}` : ''}`}
      aria-disabled={share.busy || undefined}
      aria-busy={share.busy || undefined}
      onClick={() => {
        if (!share.busy) {
          share.run();
        }
      }}
    >
      {share.busy ? <Spinner size={16} /> : <ShareIcon size={16} />}
      <span className="share-label">{t('activity.share')}</span>
    </button>
  );
}
