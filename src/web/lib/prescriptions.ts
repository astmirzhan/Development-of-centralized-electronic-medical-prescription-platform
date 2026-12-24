import type { PrescriptionStatus } from "./api/types";

type Validity = { status: PrescriptionStatus; valid_until: string };

/** The backend never sets "expired", an outdated prescription stays "active" there. */
export function currentStatus({ status, valid_until }: Validity): PrescriptionStatus {
  const canBeDispensed = status === "active" || status === "partially_dispensed";
  return canBeDispensed && new Date(valid_until) < new Date() ? "expired" : status;
}

const JUSTIFICATION_LABEL = "Clinical justification: ";

/** The API has no field for the justification yet, so it is stored as the last part of the notes. */
export function addJustification(notes: string, justification: string) {
  return [notes.trim(), justification && JUSTIFICATION_LABEL + justification]
    .filter(Boolean)
    .join("\n\n");
}

export function readJustification(notes = "") {
  const start = notes.lastIndexOf(JUSTIFICATION_LABEL);
  return start === -1 ? "" : notes.slice(start + JUSTIFICATION_LABEL.length);
}
