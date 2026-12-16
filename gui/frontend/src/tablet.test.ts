import { describe, expect, it } from 'vitest';
import { phonePanelProps, TABLET_QUERY } from './tablet';

// vitest hands CSS imports back empty, so the stylesheet is read from disk (as styles.test.ts does)
const { readFileSync } = (await import(/* @vite-ignore */ 'node:fs' as string)) as {
  readFileSync(path: URL, encoding: 'utf8'): string;
};
const css = readFileSync(new URL('./styles.css', import.meta.url), 'utf8');

describe('the tablet query', () => {
  it('is the condition of the tablet block in styles.css', () => {
    expect(css).toContain(`@media ${TABLET_QUERY} {`);
  });
});

describe('phonePanelProps', () => {
  it('makes each phone panel the tabpanel of its tab, hidden when the tab is not shown', () => {
    expect(phonePanelProps(false, 'tab-activity', true)).toEqual({
      role: 'tabpanel',
      'aria-labelledby': 'tab-activity',
      hidden: true,
    });
    expect(phonePanelProps(false, 'tab-chapters', false)).toEqual({
      role: 'tabpanel',
      'aria-labelledby': 'tab-chapters',
      hidden: false,
    });
  });

  it('drops the role, hidden and aria-labelledby on a tablet, where both panels show and the tabs are gone', () => {
    expect(phonePanelProps(true, 'tab-activity', true)).toEqual({});
    expect(phonePanelProps(true, 'tab-chapters', false)).toEqual({});
  });
});
