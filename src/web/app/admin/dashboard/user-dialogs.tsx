"use client";

import { type FormEvent, type ReactNode, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { Checkbox } from "@/components/checkbox";
import { Dialog, type DialogHandle } from "@/components/dialog";
import { api, ApiRequestError } from "@/lib/api/client";
import type { AdminUser, Role } from "@/lib/api/types";
import { fullName } from "@/lib/names";
import { ROLE_LABELS } from "@/lib/roles";
import { checkProfile, EMPTY_PROFILE, type Profile, toProfileRequest } from "../profile";
import { DoctorFields, PatientFields, PharmacistFields } from "../profile-fields";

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
          ? "The user will not be able to sign in. If the user is working now, access ends at once. You can reactivate the account later."
          : "The user will be able to sign in with the same password and roles."}
      </p>
    </ChangeDialog>
  );
}

export function RolesDialog({ user, onSaved, onClosed }: UserDialogProps) {
  const [roles, setRoles] = useState(user.roles);
  const [profile, setProfile] = useState<Profile>({
    ...EMPTY_PROFILE,
    licenseNumber: user.license_number ?? "",
    specialization: user.specialization ?? "",
  });
  const [noPatientProfile, setNoPatientProfile] = useState(false);
  const [showErrors, setShowErrors] = useState(false);

  // A role works only with a profile. It stays after the role is taken away, so it may exist already.
  const needsProfile: Record<Role, boolean> = {
    doctor: !user.license_number || !user.organization_id,
    pharmacist: !user.specialist_cert_number,
    // The user list does not tell this, the service does when the role is saved.
    patient: noPatientProfile,
    admin: false,
  };
  const newProfiles = roles.filter((role) => needsProfile[role]);
  const errors = checkProfile(profile, newProfiles);
  const fields = {
    profile,
    errors: showErrors ? errors : {},
    onChange: (changes: Partial<Profile>) => setProfile((current) => ({ ...current, ...changes })),
  };

  function toggle(role: Role) {
    setRoles(roles.includes(role) ? roles.filter((item) => item !== role) : [...roles, role]);
  }

  let problem: string | undefined;
  if (roles.length === 0) {
    problem = "Leave at least one role. To close access, suspend the user.";
  } else if (roles.length === user.roles.length && roles.every((role) => user.roles.includes(role))) {
    problem = "The roles are the same. Change them or close this window.";
  } else if (Object.values(errors).some(Boolean)) {
    problem = "Fill in the profile fields marked in red.";
  }

  function explain(cause: ApiRequestError) {
    if (cause.status !== 400) return undefined;
    const addsPatient = roles.includes("patient") && !user.roles.includes("patient");
    if (!addsPatient || noPatientProfile) {
      return "The service rejected the data. Check the fields and try again.";
    }
    setNoPatientProfile(true);
    setShowErrors(false);
    return "Not saved yet: this user has no patient profile. Fill it in and save again.";
  }

  return (
    <ChangeDialog
      title={`Roles of ${fullName(user)}`}
      wide
      button="Save Roles"
      variant="primary"
      problem={problem}
      onProblem={() => setShowErrors(true)}
      explain={explain}
      save={() =>
        api.patch(`/admin/users/${user.id}/roles`, {
          roles,
          ...toProfileRequest(profile, newProfiles),
        })
      }
      onSaved={() => onSaved(`Roles of ${fullName(user)} are changed.`)}
      onClosed={onClosed}
    >
      <fieldset className="mt-4">
        <legend className="sr-only">Roles</legend>
        <div className="grid gap-2 sm:grid-cols-2">
          {ROLES.map((role) => (
            <Checkbox
              key={role}
              label={ROLE_LABELS[role]}
              checked={roles.includes(role)}
              onChange={() => toggle(role)}
            />
          ))}
        </div>
      </fieldset>
      <div className="mt-6 space-y-6 text-base empty:hidden">
        {newProfiles.includes("doctor") && <DoctorFields {...fields} />}
        {newProfiles.includes("pharmacist") && <PharmacistFields {...fields} />}
        {newProfiles.includes("patient") && <PatientFields {...fields} />}
      </div>
      <p className="mt-4">If the user is working now, the change takes effect at once.</p>
    </ChangeDialog>
  );
}

type ChangeDialogProps = {
  title: string;
  wide?: boolean;
  button: string;
  variant: "primary" | "danger";
  /** Why the change cannot be saved. Shown after an attempt to save. */
  problem?: string;
  onProblem?: () => void;
  /** A message for an error that only this window understands. */
  explain?: (cause: ApiRequestError) => string | undefined;
  save: () => Promise<unknown>;
  onSaved: () => void;
  onClosed: () => void;
  children: ReactNode;
};

function ChangeDialog({
  title,
  wide,
  button,
  variant,
  problem,
  onProblem,
  explain,
  save,
  onSaved,
  onClosed,
  children,
}: ChangeDialogProps) {
  const dialogRef = useRef<DialogHandle>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const [saving, setSaving] = useState(false);
  const [tried, setTried] = useState(false);
  const [saveError, setSaveError] = useState<string>();

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (saving) return;
    setTried(true);
    setSaveError(undefined);
    if (problem) {
      onProblem?.();
      requestAnimationFrame(() =>
        formRef.current
          ?.querySelector<HTMLElement>("[aria-invalid=true], [data-invalid=true]")
          ?.focus(),
      );
      return;
    }
    setSaving(true);
    try {
      await save();
      onSaved();
      dialogRef.current?.close();
    } catch (cause) {
      const known = cause instanceof ApiRequestError ? explain?.(cause) : undefined;
      setSaveError(known ?? saveErrorMessage(cause));
      setTried(false);
      setSaving(false);
    }
  }

  return (
    <Dialog ref={dialogRef} title={title} wide={wide} locked={saving} onClosed={onClosed}>
      <form ref={formRef} onSubmit={submit} noValidate>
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
  if (status === 409) {
    return cause instanceof ApiRequestError && cause.body?.code === "LAST_ACTIVE_ADMIN"
      ? "This is the last active administrator, so the change is not allowed."
      : "This license or certificate number already belongs to another user.";
  }
  if (status === 404) return "This user no longer exists. Close this window and refresh the list.";
  // Both requests set a final value, so sending them twice changes nothing.
  return "No answer from the service. Try again, it is safe to repeat.";
}
