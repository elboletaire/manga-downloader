import { describe, expect, it } from 'vitest';
import { focusGate, writeClock } from './focusGate';

/** A clock the test moves by hand */
function clock(start = 0) {
  let at = start;
  return { now: () => at, set: (ms: number) => (at = ms) };
}

describe('focusGate', () => {
  it('lets the first check through at once', () => {
    const c = clock(5000);
    expect(focusGate(1000, c.now).take()).toBe(0);
  });

  it('holds a check inside the wait and says how long until one may run', () => {
    const c = clock(0);
    const gate = focusGate(1000, c.now);
    expect(gate.take()).toBe(0);
    c.set(100);
    expect(gate.take()).toBe(900);
    c.set(999);
    expect(gate.take()).toBe(1);
    c.set(1000);
    expect(gate.take()).toBe(0);
  });

  it('measures the wait from the check that ran, not from a held one', () => {
    const c = clock(0);
    const gate = focusGate(1000, c.now);
    expect(gate.take()).toBe(0);
    c.set(900);
    expect(gate.take()).toBe(100);
    c.set(1500);
    expect(gate.take()).toBe(0);
  });

  it('gives the held check its own window: a trailing run at the end of the wait opens the next one', () => {
    const c = clock(0);
    const gate = focusGate(1000, c.now);
    expect(gate.take()).toBe(0);
    c.set(200);
    const wait = gate.take();
    expect(wait).toBe(800);
    c.set(200 + wait);
    expect(gate.take()).toBe(0);
    c.set(400);
    expect(gate.take()).toBe(1600);
  });
});

describe('writeClock', () => {
  it('keeps a check\'s result while no write started after the check did', () => {
    const writes = writeClock();
    const fresh = writes.since();
    expect(fresh()).toBe(true);
  });

  it('drops a check\'s result when a write started after the check did', () => {
    const writes = writeClock();
    const fresh = writes.since();
    writes.wrote();
    expect(fresh()).toBe(false);
  });

  it('keeps a check started after a write, even after that write finished', () => {
    const writes = writeClock();
    writes.wrote();
    const fresh = writes.since();
    expect(fresh()).toBe(true);
  });

  it('drops an older check again when a second write starts', () => {
    const writes = writeClock();
    const first = writes.since();
    writes.wrote();
    const second = writes.since();
    writes.wrote();
    expect(first()).toBe(false);
    expect(second()).toBe(false);
  });
});
