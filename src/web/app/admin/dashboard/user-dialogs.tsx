"use client";

import { type FormEvent, type ReactNode, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { Dialog, type DialogHandle } from "@/components/dialog";
import { api, ApiRequestError } from "@/lib/api/client";
import type { AdminUser, Role } from "@/lib/api/types";
import { fullName } from "@/lib/names";
import { ROLE_LABELS } from "@/lib/roles";

export type UserAction = { type: "status" | "roles"; user: AdminUser };

const ROLES: Role[] = ["doctor", "pharmacist", "patient", "admin"];

type UserDialogProps = {
  user: AdminUser;
  onSaved: (message: string) => void;
  onClosed: () => void;
};

export function StatusDialog({ user, onSaved, onClosed }: UserDialogProps) {
  const suspend = user.is_active;
  const name = fullName(user);
  return (
    <ChangeDialog
      title={suspend ? `Suspend ${name}?` : `Reactivate ${name}?`}
      button={suspend ? "Suspend User" : "Reactivate User"}
      variant={suspend ? "danger" : "primary"}
      save={() => api.patch(`/admin/users/${user.id}/status`, { is_active: !suspend })}
      onSaved={() => onSaved(suspend ? `${name} is suspended.` : `${name} can sign in again.`)}
      onClosed={onClosed}
    >
      <p className="mt-2">
        {suspend
          ? "The user will not be able to sign in. If the user is working now, access ends within 15 minutes. You can reactivate the account later."
          : "The user will be able to sign in with the same password and roles."}
      </p>
    </ChangeDialog>
  );
}

export function RolesDialog({ user, onSaved, onClosed }: UserDialogProps) {
  const [roles, setRoles] = useState(user.roles);
  // An administrator needs no profile, the other roles do not work without one.
  const added = roles.filter((role) => !user.roles.includes(role));
  const needProfile = added.filter((role) => role !== "admin");
  const changed = added.length > 0 || roles.length !== user.roles.length;

  function toggle(role: Role) {
    setRoles(roles.includes(role) ? roles.filter((item) => item !== role) : [...roles, role]);
  }

  let problem: string | undefined;
  if (roles.length === 0) problem = "Leave at least one role. To close access, suspend the user.";
  else if (!changed) problem = "The roles are the same. Change them or close this window.";

  return (
    <ChangeDialog
      title={`Roles of ${fullName(user)}`}
      button="Save Roles"
      variant="primary"
      problem={problem}
      save={() => api.patch(`/admin/users/${user.id}/roles`, { roles })}
      onSaved={() => onSaved(`Roles of ${fullName(user)} are changed.`)}
      onClosed={onClosed}
    >
      <fieldset className="mt-4">
        <legend className="sr-only">Roles</legend>
        <div className="grid gap-2 sm:grid-cols-2">
          {ROLES.map((role) => (
            <label
              key={role}
              className="flex min-h-12 cursor-pointer items-center gap-3 rounded-xl border border-line px-4 font-semibold hover:bg-ivory has-checked:border-sage has-checked:bg-mint has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-sage"
            >
              <input
                type="checkbox"
                checked={roles.includes(role)}
                onChange={() => toggle(role)}
                className="size-4 outline-none"
              />
              {ROLE_LABELS[role]}
            </label>
          ))}
        </div>
      </fieldset>
      <div role="status">
        {needProfile.length > 0 && (
          <p className="mt-4 rounded-xl border border-warning/20 bg-warning-soft px-4 py-3 text-warning">
            {needProfile.map((role) => ROLE_LABELS[role]).join(", ")}: works only if the user had
            this role before. The service cannot add a new profile, such as a license, to an
            existing user.
          </p>
        )}
      </div>
      <p className="mt-4">
        If the user is working now, the change takes effect within 15 minutes or after a new
        sign-in.
      </p>
    </ChangeDialog>
  );
}

type ChangeDialogProps = {
  title: string;
  button: string;
  variant: "primary" | "danger";
  /** Why the change cannot be saved. Shown after an attempt to save. */
  problem?: string;
  save: () => Promise<unknown>;
  onSaved: () => void;
  onClosed: () => void;
  children: ReactNode;
};

function ChangeDialog({
  title,
  button,
  variant,
  problem,
  save,
  onSaved,
  onClosed,
  children,
}: ChangeDialogProps) {
  const dialogRef = useRef<DialogHandle>(null);
  const [saving, setSaving] = useState(false);
  const [tried, setTried] = useState(false);
  const [saveError, setSaveError] = useState<string>();

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (saving) return;
    setTried(true);
    setSaveError(undefined);
    if (problem) return;
    setSaving(true);
    try {
      await save();
      onSaved();
      dialogRef.current?.close();
    } catch (cause) {
      setSaveError(saveErrorMessage(cause));
      setSaving(false);
    }
  }

  return (
    <Dialog ref={dialogRef} title={title} locked={saving} onClosed={onClosed}>
      <form onSubmit={submit}>
        {children}
        <p role="alert" className="mt-4 text-danger empty:hidden">
          {saveError ?? (tried ? problem : undefined)}
        </p>
        <div className="mt-5 flex flex-col gap-3 sm:flex-row">
          <button type="submit" disabled={saving} className={`h-12 ${buttonClass(variant)}`}>
            {saving ? "Saving…" : button}
          </button>
          <button
            type="button"
            onClick={() => dialogRef.current?.close()}
            disabled={saving}
            className={`h-12 ${buttonClass("secondary")}`}
          >
            Close
          </button>
        </div>
      </form>
    </Dialog>
  );
}

function saveErrorMessage(cause: unknown) {
  const status = cause instanceof ApiRequestError ? cause.status : 0;
  if (status === 403) return "Your account no longer has administrator rights.";
  if (status === 404) return "This user no longer exists. Close this window and refresh the list.";
  // Both requests set a final value, so sending them twice changes nothing.
  return "No answer from the service. Try again, it is safe to repeat.";
}
