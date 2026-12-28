import type { Role } from "./api/types";

export const ROLE_LABELS: Record<Role, string> = {
  doctor: "Doctor",
  pharmacist: "Pharmacist",
  patient: "Patient",
  admin: "Administrator",
};

export function isRole(value: unknown): value is Role {
  return typeof value === "string" && Object.hasOwn(ROLE_LABELS, value);
}

export function dashboardPath(role: Role): string {
  return `/${role}/dashboard`;
}
