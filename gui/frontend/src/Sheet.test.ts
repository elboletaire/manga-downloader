import { describe, expect, it } from 'vitest';
import { closesOnEscape } from './Sheet';

describe('closesOnEscape', () => {
  it('closes the sheet on Escape that nothing inside has handled', () => {
    expect(closesOnEscape({ key: 'Escape', defaultPrevented: false })).toBe(true);
  });

  it('leaves a key that an inner control has prevented alone, as a field does on Escape', () => {
    expect(closesOnEscape({ key: 'Escape', defaultPrevented: true })).toBe(false);
  });

  it('ignores other keys', () => {
    expect(closesOnEscape({ key: 'Enter', defaultPrevented: false })).toBe(false);
  });
});
