import type { PrescriptionStatus } from "./api/types";

type Validity = { status: PrescriptionStatus; valid_until: string };

/** The backend never sets "expired", an outdated prescription stays "active" there. */
export function currentStatus({ status, valid_until }: Validity): PrescriptionStatus {
  const canBeDispensed = status === "active" || status === "partially_dispensed";
  return canBeDispensed && new Date(valid_until) < new Date() ? "expired" : status;
}
