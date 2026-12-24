"use client";

import { ArrowRight } from "lucide-react";
import { useActionState, useEffect, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { IinField, PasswordField } from "@/components/fields";
import { login } from "./actions";

export function LoginForm({ notice }: { notice?: string }) {
  const [state, submit, pending] = useActionState(login, {});
  const [iin, setIin] = useState("");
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

        <PasswordField
          ref={passwordRef}
          name="password"
          autoComplete="current-password"
          error={state.passwordError}
          className="mt-5"
        />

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
