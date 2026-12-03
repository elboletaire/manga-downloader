// A full-height sheet for a phone: the Options panel opens over the window
// instead of beside the chapters. Escape closes it, as Android's Back does (see
// sheetHistory.ts).

import type { ReactNode } from 'react';
import { useI18n } from './i18n/react';
import { XIcon } from './icons';

interface Props {
  title: string;
  onClose: () => void;
  children: ReactNode;
}

export function Sheet({ title, onClose, children }: Props) {
  const { t } = useI18n();
  return (
    <section
      className="sheet"
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onKeyDown={(e) => {
        if (e.key === 'Escape') onClose();
      }}
    >
      <header className="sheet-head">
        <h2>{title}</h2>
        <button type="button" className="btn ghost icon-only" aria-label={t('common.close')} onClick={onClose}>
          <XIcon size={16} />
        </button>
      </header>
      <div className="sheet-body">{children}</div>
    </section>
  );
}
