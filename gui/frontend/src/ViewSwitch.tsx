// The window's two views, Series and Library, as a tablist between the mascot and
// the box. The Library tab shows a spinner while an update runs, else the failures
// of the last one until the Library view is open, where they are listed.

import type { KeyboardEvent, ReactNode } from 'react';
import { useI18n } from './i18n/react';
import { DownloadIcon, LibraryIcon, Spinner } from './icons';
import type { LibraryState } from './types';

export type Section = 'series' | 'library';

const SECTIONS: Section[] = ['series', 'library'];

/**
 * The Library tab's badge: a spinner while an update runs, else how many series failed in the last
 * one. `seen` is set while the Library view is open, where the failures are listed, so the count goes.
 */
export function LibraryBadge({ library, seen = false }: { library: LibraryState; seen?: boolean }) {
  const { t } = useI18n();
  if (library.running) {
    return (
      <span className="tab-badge live" aria-label={t('app.view.updating')}>
        <Spinner size={11} />
      </span>
    );
  }
  if (library.failed > 0 && !seen) {
    return (
      <span className="tab-badge danger" aria-label={t('count.failed', { count: library.failed })}>
        {library.failed}
      </span>
    );
  }

  return null;
}

interface Props {
  section: Section;
  library: LibraryState;
  onSelect: (section: Section) => void;
}

/**
 * Moves the focus to the tab of the view just shown, or on the simple start view
 * (no tabs) to its URL box. A hidden view's controls can't take the focus, so only
 * the visible one is looked at.
 */
export function focusView(section: Section): void {
  const visible = (el: HTMLElement) => el.offsetParent !== null;
  const tab = [...document.querySelectorAll<HTMLElement>('.view-switch [role="tab"]')].find(
    (el) => el.dataset.view === section && visible(el),
  );
  if (tab !== undefined) {
    tab.focus();
  } else if (section === 'series') {
    [...document.querySelectorAll<HTMLInputElement>('.source .url-input')].find(visible)?.focus();
  }
}

export function ViewSwitch({ section, library, onSelect }: Props) {
  const { t } = useI18n();
  // with two views, the arrow keys move to the other one, as the side tabs do
  const onKeyDown = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    e.preventDefault();
    onSelect(SECTIONS.find((s) => s !== section)!);
  };

  return (
    <div className="view-switch" role="tablist" aria-label={t('app.view.label')}>
      <ViewTab
        id="series"
        section={section}
        onSelect={onSelect}
        onKeyDown={onKeyDown}
        icon={<DownloadIcon size={15} />}
        label={t('app.view.series')}
      />
      <ViewTab
        id="library"
        section={section}
        onSelect={onSelect}
        onKeyDown={onKeyDown}
        icon={<LibraryIcon size={15} />}
        label={t('app.view.library')}
        badge={<LibraryBadge library={library} seen={section === 'library'} />}
      />
    </div>
  );
}

interface TabProps {
  id: Section;
  section: Section;
  onSelect: (section: Section) => void;
  onKeyDown: (e: KeyboardEvent<HTMLButtonElement>) => void;
  icon: ReactNode;
  label: string;
  badge?: ReactNode;
}

function ViewTab({ id, section, onSelect, onKeyDown, icon, label, badge }: TabProps) {
  const on = id === section;
  return (
    <button
      type="button"
      role="tab"
      data-view={id}
      aria-selected={on}
      tabIndex={on ? 0 : -1}
      className={on ? 'on' : undefined}
      onClick={() => onSelect(id)}
      onKeyDown={onKeyDown}
    >
      {icon}
      {label}
      {badge}
    </button>
  );
}
