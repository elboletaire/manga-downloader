/**
 * Lets a check run at most once per wait milliseconds. take() returns 0 when a
 * check may run now (and counts it), else the milliseconds until one may, so the
 * caller can run the held check at the end of the window.
 */
export function focusGate(wait: number, now: () => number = Date.now) {
  let last = Number.NEGATIVE_INFINITY;

  return {
    take(): number {
      const at = now();
      const left = last + wait - at;
      if (left > 0) {
        return left;
      }
      last = at;

      return 0;
    },
  };
}

/**
 * Counts the writes started. A check takes a token when it starts; its result is
 * only kept while no write started after it, so an older library never overwrites
 * the one a write returned.
 */
export function writeClock() {
  let writes = 0;

  return {
    wrote(): void {
      writes++;
    },
    since(): () => boolean {
      const mark = writes;

      return () => mark === writes;
    },
  };
}
