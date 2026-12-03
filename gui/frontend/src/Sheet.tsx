// A full-height sheet for a phone: the Options panel opens over the window
// instead of beside the chapters. Escape closes it, as Android's Back does (see
// sheetHistory.ts).

import { useEffect, useRef, type ReactNode } from 'react';
import { useI18n } from './i18n/react';
import { XIcon } from './icons';

interface Props {
  title: string;
  onClose: () => void;
  children: ReactNode;
}

export function Sheet({ title, onClose, children }: Props) {
  const { t } = useI18n();
  const close = useRef<HTMLButtonElement>(null);
  // the sheet is modal: focus moves into it, and goes back to what opened it when it closes
  useEffect(() => {
    const opener = document.activeElement as HTMLElement | null;
    close.current?.focus();
    return () => opener?.focus();
  }, []);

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
        <button
          ref={close}
          type="button"
          className="btn ghost icon-only"
          aria-label={t('common.close')}
          onClick={onClose}
        >
          <XIcon size={16} />
        </button>
      </header>
      <div className="sheet-body">{children}</div>
    </section>
  );
}
