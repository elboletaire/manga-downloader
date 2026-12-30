import { useEffect, useRef, useState } from 'react';

/** How long a copy button says "Copied" after a copy lands */
const COPIED_MS = 1500;

/**
 * A copy button's feedback: copy writes the text, and copied is true for a moment after it lands.
 * copy resolves whether the text landed, so a caller can say when it was refused.
 */
export function useCopy(): { copied: boolean; copy: (text: string) => Promise<boolean> } {
  const [copied, setCopied] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  // a timer left running would set copied on an unmounted button
  useEffect(() => () => clearTimeout(timer.current), []);
  // the write starts at once, so a caller's copy stays inside its click
  const copy = (text: string) =>
    (navigator.clipboard?.writeText(text) ?? Promise.reject(new Error('no clipboard'))).then(
      () => {
        setCopied(true);
        clearTimeout(timer.current);
        timer.current = setTimeout(() => setCopied(false), COPIED_MS);
        return true;
      },
      () => false,
    );

  return { copied, copy };
}
