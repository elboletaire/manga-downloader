import { useState } from 'react';

/** How long a copy button says "Copied" after a copy lands */
const COPIED_MS = 1500;

/** A copy button's feedback: copy writes the text, and copied is true for a moment after it lands */
export function useCopy(): { copied: boolean; copy: (text: string) => void } {
  const [copied, setCopied] = useState(false);
  const copy = (text: string) => {
    navigator.clipboard?.writeText(text).then(
      () => {
        setCopied(true);
        setTimeout(() => setCopied(false), COPIED_MS);
      },
      () => undefined,
    );
  };

  return { copied, copy };
}
