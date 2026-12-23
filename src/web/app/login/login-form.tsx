"use client";

import { ArrowRight, Eye, EyeOff, Fingerprint, KeyRound } from "lucide-react";
import { type ChangeEvent, useActionState, useEffect, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { login } from "./actions";

const IIN_LENGTH = 12;

function onlyDigits(value: string) {
  return value.replace(/\D/g, "").slice(0, IIN_LENGTH);
}

function formatIin(digits: string) {
  return digits.length > 6 ? `${digits.slice(0, 6)} ${digits.slice(6)}` : digits;
}

const inputClass =
  "h-12 w-full rounded-xl border border-line bg-white pl-11 focus-visible:not-aria-invalid:border-sage placeholder:text-muted focus-visible:outline-1 focus-visible:outline-offset-0 aria-invalid:border-danger aria-invalid:outline-danger";
const iconClass = "pointer-events-none absolute left-3.5 top-1/2 size-5 -translate-y-1/2 text-muted";

export function LoginForm({ notice }: { notice?: string }) {
  const [state, submit, pending] = useActionState(login, {});
  const [iin, setIin] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const iinRef = useRef<HTMLInputElement>(null);
  const passwordRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (state.iinError) iinRef.current?.focus();
    else if (state.passwordError || state.formError) passwordRef.current?.focus();
  }, [state]);

  function changeIin(event: ChangeEvent<HTMLInputElement>) {
    const input = event.target;
    const digitsBeforeCaret = onlyDigits(input.value.slice(0, input.selectionStart ?? undefined));
    setIin(onlyDigits(input.value));

    // The added space moves the caret to the end, so put it back after the render.
    const caret = formatIin(digitsBeforeCaret).length;
    requestAnimationFrame(() => input.setSelectionRange(caret, caret));
  }

  const message = pending ? undefined : (state.formError ?? notice);

  return (
    <section
      aria-labelledby="sign-in-title"
      className="rounded-2xl border border-line bg-white p-8 shadow-lg shadow-charcoal/5"
    >
      <h2 id="sign-in-title" className="text-xl font-bold tracking-tight">
        Sign In to Platform
      </h2>
      <p className="mt-1 text-sm text-muted">Enter your 12-digit IIN and password</p>

      <form action={submit} noValidate className="mt-6">
        <div className="flex items-baseline justify-between">
          <label htmlFor="iin" className="text-sm font-semibold">
            National ID (IIN)
          </label>
          <span id="iin-count" className="text-xs tabular-nums text-muted">
            {iin.length}/{IIN_LENGTH} digits
          </span>
        </div>
        <div className="relative mt-2">
          <Fingerprint aria-hidden className={iconClass} />
          <input
            ref={iinRef}
            id="iin"
            name="iin"
            value={formatIin(iin)}
            onChange={changeIin}
            inputMode="numeric"
            autoComplete="username"
            spellCheck={false}
            aria-invalid={Boolean(state.iinError)}
            aria-describedby="iin-count iin-error"
            className={`${inputClass} pr-4 font-mono`}
          />
        </div>
        <FieldError id="iin-error" message={state.iinError} />

        <label htmlFor="password" className="mt-5 block text-sm font-semibold">
          Password
        </label>
        <div className="relative mt-2">
          <KeyRound aria-hidden className={iconClass} />
          <input
            ref={passwordRef}
            id="password"
            name="password"
            type={showPassword ? "text" : "password"}
            autoComplete="current-password"
            spellCheck={false}
            aria-invalid={Boolean(state.passwordError)}
            aria-describedby="password-error"
            className={`${inputClass} pr-12`}
          />
          <button
            type="button"
            onClick={() => setShowPassword(!showPassword)}
            aria-label={showPassword ? "Hide password" : "Show password"}
            className="absolute inset-y-1 right-1 flex w-10 items-center justify-center rounded-lg text-muted transition-colors hover:text-charcoal"
          >
            {showPassword ? (
              <EyeOff aria-hidden className="size-5" />
            ) : (
              <Eye aria-hidden className="size-5" />
            )}
          </button>
        </div>
        <FieldError id="password-error" message={state.passwordError} />

        <div role="alert">
          {message && (
            <p className="mt-5 rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">{message}</p>
          )}
        </div>

        <button
          type="submit"
          disabled={pending}
          className={`mt-6 h-12 w-full ${buttonClass("primary")}`}
        >
          {pending ? "Signing In…" : "Sign In"}
          {!pending && <ArrowRight aria-hidden className="size-4" />}
        </button>
      </form>
    </section>
  );
}

function FieldError({ id, message }: { id: string; message?: string }) {
  return (
    <p id={id} className="mt-1.5 text-sm text-danger empty:hidden">
      {message}
    </p>
  );
}
