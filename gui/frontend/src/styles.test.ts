import { describe, expect, it } from 'vitest';

// vitest hands CSS imports back empty, so the stylesheet is read from disk; the
// tsconfig has no Node types, hence the untyped dynamic import
const { readFileSync } = (await import(/* @vite-ignore */ 'node:fs' as string)) as {
  readFileSync(path: URL, encoding: 'utf8'): string;
};
const css = readFileSync(new URL('./styles.css', import.meta.url), 'utf8');

/** The selectors of every rule in a stylesheet, comments and at-rule blocks included */
function selectors(text: string): string[] {
  const bare = text.replace(/\/\*[\s\S]*?\*\//g, '');
  return [...bare.matchAll(/([^{}]+)\{/g)].flatMap((m) => m[1].split(',').map((s) => s.trim()));
}

const SCOPE = ':where(:root:not([data-shot]))';

/** Focus selectors that don't start with the shot-mode scope (the shot rule itself is exempt) */
function unscopedFocus(text: string): string[] {
  return selectors(text).filter(
    (sel) => sel.includes(':focus') && !sel.startsWith(SCOPE) && !sel.startsWith(':root[data-shot]'),
  );
}

describe('focus styles in shot mode', () => {
  it('scopes every focus selector so shot mode drops it', () => {
    expect(selectors(css).length).toBeGreaterThan(100);
    expect(unscopedFocus(css)).toEqual([]);
  });

  it('hides the focus outline of every element in shot mode', () => {
    expect(selectors(css)).toContain(':root[data-shot] *:focus');
  });

  it('flags a focus selector without the scope', () => {
    expect(unscopedFocus('.a:focus-visible { outline: 0; }')).toEqual(['.a:focus-visible']);
  });
});

describe('the phone layout', () => {
  // from the phones banner to the end: every rule there hangs off the phone's class
  const phone = css.slice(css.indexOf('/* ---------- phones'));

  it('has the short-window, landscape and tablet blocks', () => {
    expect(css).toContain('@media (max-height: 500px) {');
    expect(css).toContain('@media (max-height: 500px) and (min-width: 600px) {');
    expect(css).toContain('@media (min-width: 700px) and (min-height: 501px) {');
  });

  it('pads with the insets of both systems: env() and the variables native code sets', () => {
    for (const side of ['top', 'right', 'bottom', 'left']) {
      expect(phone).toContain(`max(env(safe-area-inset-${side}, 0px), var(--inset-${side}, 0px))`);
    }
    expect(phone).toContain('var(--keyboard, 0px)');
  });

  it('scopes every phone rule to .app.mobile, so no width or height alone reaches it', () => {
    // the root in front of a rule (shot mode's scope, the keyboard's attribute) doesn't widen it
    const rules = selectors(phone)
      .filter((sel) => !sel.startsWith('@'))
      .map((sel) => sel.replace(`${SCOPE}[data-keyboard] `, ''));
    expect(rules.length).toBeGreaterThan(20);
    expect(rules.filter((sel) => !sel.startsWith('.app.mobile'))).toEqual([]);
  });
});

describe('touch-action', () => {
  const bare = css.replace(/\/\*[\s\S]*?\*\//g, '');

  it('sets manipulation on the root so iOS never joins quick taps into a double-click', () => {
    const rule = [...bare.matchAll(/([^{}]+)\{([^{}]*)\}/g)].find(
      (m) => m[1].split(',').map((s) => s.trim()).includes(':root') && m[2].includes('touch-action'),
    );
    expect(rule?.[2]).toMatch(/touch-action:\s*manipulation/);
  });

  it('never sets touch-action: auto', () => {
    expect(bare).not.toMatch(/touch-action:\s*auto/);
  });
});
