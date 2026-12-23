"use client";

import { Fingerprint } from "lucide-react";
import type { ChangeEvent, Ref } from "react";
import { formatIin, IIN_LENGTH, onlyIinDigits } from "@/lib/iin";

export const inputClass =
  "h-12 w-full rounded-xl border border-line bg-white pl-11 focus-visible:not-aria-invalid:border-sage placeholder:text-muted focus-visible:outline-1 focus-visible:outline-offset-0 aria-invalid:border-danger aria-invalid:outline-danger";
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
