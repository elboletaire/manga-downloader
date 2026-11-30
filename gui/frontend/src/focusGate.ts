/**
 * A gate that lets a call through at most once per wait milliseconds. The call
 * that opens the window goes through, and the calls inside it are dropped rather
 * than deferred, so a burst of focus events makes one check.
 */
export function focusGate(wait: number, now: () => number = Date.now): () => boolean {
  let last = Number.NEGATIVE_INFINITY;

  return () => {
    const at = now();
    if (at - last < wait) {
      return false;
    }
    last = at;

    return true;
  };
}
