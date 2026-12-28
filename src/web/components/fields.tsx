"use client";

import { Eye, EyeOff, Fingerprint, KeyRound } from "lucide-react";
import { type ChangeEvent, type InputHTMLAttributes, type Ref, useId, useState } from "react";
import { formatIin, IIN_LENGTH, onlyIinDigits } from "@/lib/iin";

export const controlClass =
  "w-full rounded-xl border border-line bg-white focus-visible:not-aria-invalid:border-sage placeholder:text-muted focus-visible:outline-1 focus-visible:outline-offset-0 aria-invalid:border-danger aria-invalid:outline-danger";
export const inputClass = `${controlClass} h-12 pl-11`;
export const inputIconClass =
  "pointer-events-none absolute left-3.5 top-1/2 size-5 -translate-y-1/2 text-muted";

export function FieldError({ id, message }: { id: string; message?: string }) {
  return (
    <p id={id} className="mt-1.5 text-sm text-danger empty:hidden">
      {message}
    </p>
  );
}

type IinFieldProps = {
  label: string;
  value: string;
  onChange: (digits: string) => void;
  error?: string;
  autoComplete: string;
  autoFocus?: boolean;
  ref?: Ref<HTMLInputElement>;
};

export function IinField({ label, value, onChange, error, ref, ...inputProps }: IinFieldProps) {
  function handleChange(event: ChangeEvent<HTMLInputElement>) {
    const input = event.target;
    const digitsBeforeCaret = onlyIinDigits(input.value.slice(0, input.selectionStart ?? undefined));
    onChange(onlyIinDigits(input.value));

    // The added space moves the caret to the end, so put it back after the render.
    const caret = formatIin(digitsBeforeCaret).length;
    requestAnimationFrame(() => input.setSelectionRange(caret, caret));
  }

  return (
    <div>
      <div className="flex items-baseline justify-between">
        <label htmlFor="iin" className="text-sm font-semibold">
          {label}
        </label>
        <span id="iin-count" className="text-xs tabular-nums text-muted">
          {value.length}/{IIN_LENGTH} digits
        </span>
      </div>
      <div className="relative mt-2">
        <Fingerprint aria-hidden className={inputIconClass} />
        <input
          {...inputProps}
          ref={ref}
          id="iin"
          name="iin"
          value={formatIin(value)}
          onChange={handleChange}
          inputMode="numeric"
          spellCheck={false}
          aria-invalid={Boolean(error)}
          aria-describedby="iin-count iin-error"
          className={`${inputClass} pr-4 font-mono`}
        />
      </div>
      <FieldError id="iin-error" message={error} />
    </div>
  );
}

type TextFieldProps = Omit<InputHTMLAttributes<HTMLInputElement>, "onChange"> & {
  label: string;
  value: string;
  onChange: (value: string) => void;
  error?: string;
  hint?: string;
  /** Shown inside the field on the right, for example "mg". */
  unit?: string;
};

export function TextField({
  label,
  onChange,
  error,
  hint,
  unit,
  className = "",
  ...inputProps
}: TextFieldProps) {
  const id = useId();
  return (
    <div className={className}>
      <label htmlFor={id} className="block text-sm font-semibold">
        {label}
      </label>
      <div className="relative mt-2">
        <input
          autoComplete="off"
          {...inputProps}
          id={id}
          onChange={(event) => onChange(event.target.value)}
          aria-invalid={Boolean(error)}
          aria-describedby={`${id}-unit ${id}-hint ${id}-error`}
          className={`${controlClass} h-12 pl-4 ${unit ? "pr-20" : "pr-4"}`}
        />
        <span
          id={`${id}-unit`}
          className="pointer-events-none absolute right-4 top-1/2 -translate-y-1/2 text-sm text-muted"
        >
          {unit}
        </span>
      </div>
      <p id={`${id}-hint`} className="mt-1.5 text-xs text-muted empty:hidden">
        {hint}
      </p>
      <FieldError id={`${id}-error`} message={error} />
    </div>
  );
}

type TextAreaProps = {
  label: string;
  value: string;
  onChange: (value: string) => void;
  error?: string;
  maxLength?: number;
  ref?: Ref<HTMLTextAreaElement>;
};

export function TextArea({ label, value, onChange, error, maxLength, ref }: TextAreaProps) {
  const id = useId();
  return (
    <div>
      <label htmlFor={id} className="block text-sm font-semibold">
        {label}
      </label>
      <textarea
        ref={ref}
        id={id}
        rows={3}
        maxLength={maxLength}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        aria-invalid={Boolean(error)}
        aria-describedby={`${id}-error`}
        className={`${controlClass} mt-2 block px-4 py-3`}
      />
      <FieldError id={`${id}-error`} message={error} />
    </div>
  );
}

type PasswordFieldProps = Omit<InputHTMLAttributes<HTMLInputElement>, "type"> & {
  error?: string;
  hint?: string;
  ref?: Ref<HTMLInputElement>;
};

export function PasswordField({ error, hint, className = "", ...inputProps }: PasswordFieldProps) {
  const id = useId();
  const [visible, setVisible] = useState(false);
  return (
    <div className={className}>
      <label htmlFor={id} className="block text-sm font-semibold">
        Password
      </label>
      <div className="relative mt-2">
        <KeyRound aria-hidden className={inputIconClass} />
        <input
          {...inputProps}
          id={id}
          type={visible ? "text" : "password"}
          spellCheck={false}
          aria-invalid={Boolean(error)}
          aria-describedby={`${id}-hint ${id}-error`}
          className={`${inputClass} pr-12`}
        />
        <button
          type="button"
          onClick={() => setVisible(!visible)}
          aria-label={visible ? "Hide password" : "Show password"}
          className="absolute inset-y-1 right-1 flex w-10 items-center justify-center rounded-lg text-muted transition-colors hover:text-charcoal"
        >
          {visible ? (
            <EyeOff aria-hidden className="size-5" />
          ) : (
            <Eye aria-hidden className="size-5" />
          )}
        </button>
      </div>
      <p id={`${id}-hint`} className="mt-1.5 text-xs text-muted empty:hidden">
        {hint}
      </p>
      <FieldError id={`${id}-error`} message={error} />
    </div>
  );
}

type SelectFieldProps = {
  label: string;
  value: string;
  onChange: (value: string) => void;
  options: { value: string; label: string }[];
  emptyLabel: string;
  error?: string;
  className?: string;
};

export function SelectField({
  label,
  value,
  onChange,
  options,
  emptyLabel,
  error,
  className = "",
}: SelectFieldProps) {
  const id = useId();
  return (
    <div className={className}>
      <label htmlFor={id} className="block text-sm font-semibold">
        {label}
      </label>
      <select
        id={id}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        aria-invalid={Boolean(error)}
        aria-describedby={`${id}-error`}
        className={`${controlClass} mt-2 block h-12 px-3 text-charcoal`}
      >
        <option value="">{emptyLabel}</option>
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
      <FieldError id={`${id}-error`} message={error} />
    </div>
  );
}
