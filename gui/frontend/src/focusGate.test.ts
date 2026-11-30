import { describe, expect, it } from 'vitest';
import { focusGate } from './focusGate';

/** A clock the test moves by hand */
function clock(start = 0) {
  let at = start;
  return { now: () => at, set: (ms: number) => (at = ms) };
}

describe('focusGate', () => {
  it('lets the first call through', () => {
    const c = clock(5000);
    expect(focusGate(1000, c.now)()).toBe(true);
  });

  it('drops a burst of calls inside the wait, and lets one through after it', () => {
    const c = clock(0);
    const gate = focusGate(1000, c.now);
    expect(gate()).toBe(true);
    c.set(100);
    expect(gate()).toBe(false);
    c.set(999);
    expect(gate()).toBe(false);
    c.set(1000);
    expect(gate()).toBe(true);
  });

  it('measures the wait from the call that went through, not from a dropped one', () => {
    const c = clock(0);
    const gate = focusGate(1000, c.now);
    expect(gate()).toBe(true);
    c.set(900);
    expect(gate()).toBe(false);
    c.set(1500);
    expect(gate()).toBe(true);
  });
});
