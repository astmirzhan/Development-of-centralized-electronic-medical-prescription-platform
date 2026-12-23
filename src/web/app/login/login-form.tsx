"use client";

import { ArrowRight, Eye, EyeOff, KeyRound } from "lucide-react";
import { useActionState, useEffect, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { FieldError, IinField, inputClass, inputIconClass } from "@/components/fields";
import { login } from "./actions";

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

  const message = pending ? undefined : (state.formError ?? notice);

  return (
    <section
      aria-labelledby="sign-in-title"
      className="rounded-2xl border border-line bg-white p-6 shadow-lg sm:p-8 shadow-charcoal/5"
    >
      <h2 id="sign-in-title" className="text-xl font-bold tracking-tight">
        Sign In to Platform
      </h2>
      <p className="mt-1 text-sm text-muted">Enter your 12-digit IIN and password</p>

      <form action={submit} noValidate className="mt-6">
        <IinField
          ref={iinRef}
          label="National ID (IIN)"
          value={iin}
          onChange={setIin}
          error={state.iinError}
          autoComplete="username"
        />

        <label htmlFor="password" className="mt-5 block text-sm font-semibold">
          Password
        </label>
        <div className="relative mt-2">
          <KeyRound aria-hidden className={inputIconClass} />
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
