import type { PrescriptionStatus } from "./api/types";

type Validity = { status: PrescriptionStatus; valid_until: string };

/** The backend may set "expired" up to an hour late, so the date is checked here too. */
export function currentStatus({ status, valid_until }: Validity): PrescriptionStatus {
  const canBeDispensed = status === "active" || status === "partially_dispensed";
  return canBeDispensed && isOverdue(valid_until) ? "expired" : status;
}

export function isOverdue(valid_until: string) {
  return new Date(valid_until) <= new Date();
}

/** The API refuses longer notes and justifications. */
export const NOTE_MAX_LENGTH = 2000;
