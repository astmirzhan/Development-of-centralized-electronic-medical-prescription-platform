import type { PatientProfile } from "./api/types";

export function patientName({ last_name, first_name, middle_name }: PatientProfile) {
  return [last_name, first_name, middle_name].filter(Boolean).join(" ");
}
