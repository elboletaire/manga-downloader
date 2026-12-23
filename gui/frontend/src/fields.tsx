// Small form controls shared by the source bar and the options. Each option
// commits on its own: toggles at once, text when it loses focus or on Enter.
// A refused commit (the backend says no) puts the committed value back.

import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';
import { errorMessage } from './format';
import { useI18n } from './i18n/react';

interface TextFieldProps {
  label: string;
  value: string;
  onCommit: (value: string) => Promise<void>;
  onError: (message: string) => void;
  placeholder?: string;
  hint?: ReactNode;
  disabled?: boolean;
  mono?: boolean;
  /** Marks the field as changed-but-not-applied */
  flagged?: boolean;
  className?: string;
  /** A control drawn inside the box's right end */
  action?: ReactNode;
  /** Can't be changed for now, but unlike disabled it keeps the focus (see lockedAttrs in library.ts) */
  locked?: boolean;
  /** A number field: the phone's keyboard shows digits */
  inputMode?: 'numeric';
  /** Shown on the label's line, as a count of series that set the option themselves */
  note?: ReactNode;
}

interface SelectFieldProps {
  label: string;
  value: string;
  options: { value: string; label: string; disabled?: boolean }[];
  /** Called with the picked value; the select only fires on a change */
  onChange: (value: string) => void;
  disabled?: boolean;
  className?: string;
}

/** A native select: keyboard and screen reader behaviour come from the browser */
export function SelectField({ label, value, options, onChange, disabled, className }: SelectFieldProps) {
  const id = useId();

  return (
    <div className={`field ${className ?? ''}`}>
      <label htmlFor={id}>{label}</label>
      <select
        id={id}
        className="input select-input"
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
      >
        {options.map((o) => (
          <option key={o.value} value={o.value} disabled={o.disabled}>
            {o.label}
          </option>
        ))}
      </select>
    </div>
  );
}

/**
 * Enter commits and Escape reverts. Escape is handled here and prevented, so a sheet
 * around the field doesn't close with it (see closesOnEscape in Sheet.tsx).
 */
export function textFieldKeyDown(
  e: Pick<KeyboardEvent, 'key' | 'preventDefault'>,
  commit: () => void,
  revert: () => void,
): void {
  if (e.key === 'Enter') {
    commit();
  } else if (e.key === 'Escape') {
    e.preventDefault();
    revert();
  }
}

/** A text option. Escape reverts to the committed value. */
export function TextField(props: TextFieldProps) {
  const { label, value, onCommit, onError, placeholder, hint, disabled, mono, flagged, className, action, locked, note, inputMode } = props;
  const { t } = useI18n();
  const [draft, setDraft] = useState(value);
  // the draft the last commit sent, until the backend pushes it back: Enter
  // commits and the blur that follows must not send it again
  const sent = useRef<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const id = useId();

  // a pushed value replaces the draft; while typing, pushes carry the old
  // value unchanged, so this doesn't fire and the draft survives
  useEffect(() => {
    setDraft(value);
    sent.current = null;
  }, [value]);

  const commit = () => {
    if (locked || draft === value || draft === sent.current) {
      return;
    }
    sent.current = draft;
    onCommit(draft).catch((e: unknown) => {
      sent.current = null;
      setDraft(value);
      onError(errorMessage(e, t));
    });
  };

  const input = (
    <input
      ref={inputRef}
      id={id}
      type="text"
      className={`input${mono ? ' mono' : ''}${flagged ? ' flagged' : ''}`}
      value={draft}
      placeholder={placeholder}
      disabled={disabled}
      readOnly={locked}
      aria-disabled={locked || undefined}
      spellCheck={false}
      autoComplete="off"
      inputMode={inputMode}
      aria-describedby={hint ? `${id}-hint` : undefined}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => textFieldKeyDown(e, commit, () => setDraft(value))}
    />
  );

  return (
    <div className={`field ${className ?? ''}`}>
      {note ? (
        <div className="label-row">
          <label htmlFor={id}>{label}</label>
          {note}
        </div>
      ) : (
        <label htmlFor={id}>{label}</label>
      )}
      {/* the wrapper stays while an action is passed (even when it's false), so the input isn't remounted */}
      {action !== undefined ? (
        <div className="input-wrap">
          {input}
          {/* the action's click focuses the field back, as the button is removed when it resets */}
          {action && (
            <div className="input-action" onClick={() => inputRef.current?.focus()}>
              {action}
            </div>
          )}
        </div>
      ) : (
        input
      )}
      {hint && (
        <p className="hint" id={`${id}-hint`}>
          {hint}
        </p>
      )}
    </div>
  );
}

interface SwitchProps {
  label: string;
  description?: ReactNode;
  checked: boolean;
  disabled?: boolean;
  locked?: boolean;
  /** Shown after the label: the tag and reset button of an option the series sets itself */
  slot?: ReactNode;
  onChange: (on: boolean) => void;
}

/** An on/off option, drawn as a switch but a real checkbox underneath */
export function Switch({ label, description, checked, disabled, locked, slot, onChange }: SwitchProps) {
  const id = useId();
  return (
    <div className="switch-row">
      <div className="switch-text">
        {slot === undefined ? (
          <label htmlFor={id}>{label}</label>
        ) : (
          <div className="slot-row">
            <label htmlFor={id}>{label}</label>
            {slot}
          </div>
        )}
        {description && (
          <p className="hint" id={`${id}-desc`}>
            {description}
          </p>
        )}
      </div>
      <input
        id={id}
        type="checkbox"
        role="switch"
        className="switch"
        checked={checked}
        disabled={disabled}
        aria-disabled={locked || undefined}
        aria-describedby={description ? `${id}-desc` : undefined}
        onChange={(e) => {
          if (!locked) onChange(e.target.checked);
        }}
      />
    </div>
  );
}

/** A group's legend, with the slot (the tag and reset of an own option) after the label when one is passed */
export function Legend({ label, slot }: { label: ReactNode; slot?: ReactNode }) {
  return (
    <legend>
      {slot === undefined ? (
        label
      ) : (
        <span className="slot-row">
          <span>{label}</span>
          {slot}
        </span>
      )}
    </legend>
  );
}

interface SegmentedProps<T extends string> {
  label: string;
  value: T;
  options: { value: T; label: string }[];
  disabled?: boolean;
  locked?: boolean;
  /** Shown under the choices, as a count of series that set the option themselves */
  note?: ReactNode;
  /** Drawn dashed: the value shown is the library's default, not the series' own */
  inherited?: boolean;
  /** Shown after the label, on the legend's line: the tag and reset of an own option */
  slot?: ReactNode;
  onChange: (value: T) => void;
  /** Fires when the shown choice is picked again while inherited: a checked radio fires no change */
  onPick?: (value: T) => void;
}

/** A choice of a few, as radio buttons drawn side by side */
export function Segmented<T extends string>({
  label,
  value,
  options,
  disabled,
  locked,
  note,
  inherited,
  slot,
  onChange,
  onPick,
}: SegmentedProps<T>) {
  const name = useId();
  return (
    <fieldset className="field segmented-field" disabled={disabled} aria-disabled={locked || undefined}>
      <Legend label={label} slot={slot} />
      <div className={`segmented${inherited ? ' inherited' : ''}`}>
        {options.map((o) => (
          <label key={o.value} className={o.value === value ? 'on' : undefined}>
            <input
              type="radio"
              name={name}
              value={o.value}
              checked={o.value === value}
              aria-disabled={locked || undefined}
              onChange={() => {
                if (!locked) onChange(o.value);
              }}
              onClick={() => {
                if (inherited && o.value === value && !locked) onPick?.(o.value);
              }}
              onKeyDown={(e) => {
                // a checked radio takes no Space or Enter as a click, so the key picks it here
                if ((e.key === 'Enter' || e.key === ' ') && inherited && o.value === value && !locked) {
                  e.preventDefault();
                  onPick?.(o.value);
                }
              }}
            />
            <span>{o.label}</span>
          </label>
        ))}
      </div>
      {note && <p className="hint">{note}</p>}
    </fieldset>
  );
}

interface CheckProps {
  label: ReactNode;
  checked: boolean;
  disabled?: boolean;
  locked?: boolean;
  onChange: (on: boolean) => void;
}

export function Check({ label, checked, disabled, locked, onChange }: CheckProps) {
  return (
    <label className="check">
      <input
        type="checkbox"
        checked={checked}
        disabled={disabled}
        aria-disabled={locked || undefined}
        onChange={(e) => {
          if (!locked) onChange(e.target.checked);
        }}
      />
      <span>{label}</span>
    </label>
  );
}
