import { describe, expect, it, vi } from 'vitest';
import { textFieldKeyDown } from './fields';

const key = (k: string) => ({ key: k, preventDefault: vi.fn() });

describe('textFieldKeyDown', () => {
  it('commits on Enter, without preventing it', () => {
    const e = key('Enter');
    const commit = vi.fn();
    const revert = vi.fn();
    textFieldKeyDown(e, commit, revert);
    expect(commit).toHaveBeenCalledOnce();
    expect(revert).not.toHaveBeenCalled();
    expect(e.preventDefault).not.toHaveBeenCalled();
  });

  it('reverts on Escape and prevents it, so the sheet around the field stays open', () => {
    const e = key('Escape');
    const commit = vi.fn();
    const revert = vi.fn();
    textFieldKeyDown(e, commit, revert);
    expect(revert).toHaveBeenCalledOnce();
    expect(commit).not.toHaveBeenCalled();
    expect(e.preventDefault).toHaveBeenCalledOnce();
  });
});
