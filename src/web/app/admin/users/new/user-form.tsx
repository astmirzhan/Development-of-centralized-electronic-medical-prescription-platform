"use client";

import { CircleCheck } from "lucide-react";
import Link from "next/link";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { IinField, PasswordField, TextField } from "@/components/fields";
import { RadioGroup } from "@/components/radio-group";
import { api, ApiRequestError } from "@/lib/api/client";
import type { AdminUser, Role } from "@/lib/api/types";
import { formatIin } from "@/lib/iin";
import { fullName } from "@/lib/names";
import { ROLE_LABELS } from "@/lib/roles";
import {
  checkUser,
  EMPTY_USER,
  type NewUser,
  PASSWORD_MIN_LENGTH,
  toCreateRequest,
} from "./new-user";
import { DoctorFields, PatientFields } from "./profile-fields";

const ROLE_OPTIONS: { value: Role; label: string; hint: string; disabled?: boolean }[] = [
  { value: "doctor", label: ROLE_LABELS.doctor, hint: "Writes and signs prescriptions" },
  {
    value: "pharmacist",
    label: ROLE_LABELS.pharmacist,
    // The API requires pharmacy_id but has no method that lists pharmacies.
    hint: "Not available yet: the service has no list of pharmacies",
    disabled: true,
  },
  { value: "patient", label: ROLE_LABELS.patient, hint: "Sees own prescriptions" },
  { value: "admin", label: ROLE_LABELS.admin, hint: "Full access to users and the catalogue" },
];

export function UserForm() {
  const [user, setUser] = useState(EMPTY_USER);
  const [showErrors, setShowErrors] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string>();
  const [created, setCreated] = useState<AdminUser>();
  const formRef = useRef<HTMLFormElement>(null);

  const errors = checkUser(user);
  const shown = showErrors ? errors : {};

  function update(changes: Partial<NewUser>) {
    setUser((current) => ({ ...current, ...changes }));
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (saving) return;
    setSaveError(undefined);
    if (Object.values(errors).some(Boolean)) {
      setShowErrors(true);
      requestAnimationFrame(() =>
        formRef.current
          ?.querySelector<HTMLElement>("[aria-invalid=true], [data-invalid=true]:enabled")
          ?.focus(),
      );
      return;
    }
    setSaving(true);
    try {
      setCreated(await api.post<AdminUser>("/admin/users", toCreateRequest(user)));
      // Also wipes the password from memory.
      setUser(EMPTY_USER);
      setShowErrors(false);
    } catch (cause) {
      setSaveError(saveErrorMessage(cause));
    }
    setSaving(false);
  }

  if (created) return <CreatedUser user={created} onAddAnother={() => setCreated(undefined)} />;

  return (
    <form
      ref={formRef}
      onSubmit={submit}
      noValidate
      className="space-y-6 rounded-2xl border border-line bg-white p-5 sm:p-6"
    >
      <RadioGroup
        legend="Role"
        name="role"
        options={ROLE_OPTIONS}
        value={user.role}
        onChange={(role) => update({ role })}
        error={shown.role}
        className="sm:grid-cols-2 lg:grid-cols-4"
      />

      <section aria-labelledby="person-title" className="border-t border-line pt-6">
        <h2 id="person-title" className="text-lg font-bold">
          Personal Details
        </h2>
        <div className="mt-4 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
          <TextField
            label="Last name"
            value={user.lastName}
            onChange={(lastName) => update({ lastName })}
            error={shown.lastName}
            maxLength={100}
          />
          <TextField
            label="First name"
            value={user.firstName}
            onChange={(firstName) => update({ firstName })}
            error={shown.firstName}
            maxLength={100}
          />
          <TextField
            label="Middle name (optional)"
            value={user.middleName}
            onChange={(middleName) => update({ middleName })}
            maxLength={100}
          />
          <IinField
            label="IIN"
            value={user.iin}
            onChange={(iin) => update({ iin })}
            error={shown.iin}
            autoComplete="off"
          />
          <TextField
            label="Phone"
            type="tel"
            value={user.phone}
            onChange={(phone) => update({ phone })}
            error={shown.phone}
            maxLength={25}
          />
          <TextField
            label="Email (optional)"
            type="email"
            spellCheck={false}
            value={user.email}
            onChange={(email) => update({ email })}
            error={shown.email}
            maxLength={255}
          />
        </div>
      </section>

      {user.role === "doctor" && <DoctorFields user={user} errors={shown} onChange={update} />}
      {user.role === "patient" && <PatientFields user={user} errors={shown} onChange={update} />}

      <section aria-labelledby="sign-in-title" className="border-t border-line pt-6">
        <h2 id="sign-in-title" className="text-lg font-bold">
          Sign-In
        </h2>
        <p className="mt-1 text-sm">The user signs in with the IIN and this password.</p>
        <PasswordField
          value={user.password}
          onChange={(event) => update({ password: event.target.value })}
          error={shown.password}
          hint={`At least ${PASSWORD_MIN_LENGTH} characters. It cannot be viewed after saving.`}
          autoComplete="new-password"
          className="mt-4 sm:max-w-sm"
        />
      </section>

      <div className="border-t border-line pt-6">
        <p role="alert" className="mb-4 text-sm text-danger empty:hidden">
          {saveError}
        </p>
        <div className="flex flex-col gap-3 sm:flex-row">
          <button type="submit" disabled={saving} className={`h-12 ${buttonClass("primary")}`}>
            {saving ? "Creating…" : "Create User"}
          </button>
          <Link href="/admin/dashboard" className={`h-12 ${buttonClass("secondary")}`}>
            Back to Users
          </Link>
        </div>
      </div>
    </form>
  );
}

function CreatedUser({ user, onAddAnother }: { user: AdminUser; onAddAnother: () => void }) {
  const titleRef = useRef<HTMLHeadingElement>(null);
  // The form is gone together with the pressed button, so the focus moves here.
  useEffect(() => titleRef.current?.focus(), []);

  return (
    <section className="rounded-2xl border border-line bg-white p-5 sm:p-6">
      <h2
        ref={titleRef}
        tabIndex={-1}
        className="flex items-center gap-2 text-lg font-bold outline-none"
      >
        <CircleCheck aria-hidden className="size-5 shrink-0 text-sage" />
        User Created
      </h2>
      <p translate="no" className="mt-3 font-semibold wrap-break-word">
        {fullName(user)}
      </p>
      <p className="mt-0.5 text-sm">
        {user.roles.map((role) => ROLE_LABELS[role]).join(", ")}, IIN{" "}
        <span className="font-mono">{formatIin(user.iin)}</span>
      </p>
      <div className="mt-5 flex flex-col gap-3 sm:flex-row">
        <Link href="/admin/dashboard" className={`h-12 ${buttonClass("primary")}`}>
          Go to Users
        </Link>
        <button
          type="button"
          onClick={onAddAnother}
          className={`h-12 ${buttonClass("secondary")}`}
        >
          Add Another User
        </button>
      </div>
    </section>
  );
}

function saveErrorMessage(cause: unknown) {
  const status = cause instanceof ApiRequestError ? cause.status : 0;
  if (status === 409) {
    return "This IIN, phone, email or license number already belongs to another user.";
  }
  if (status === 400) return "The service rejected the data. Check the fields and try again.";
  if (status === 403) return "Your account no longer has administrator rights.";
  // The request may have reached the service even though the answer did not come back.
  return "No answer from the service. Look in the user list before you try again: the user may be created.";
}
