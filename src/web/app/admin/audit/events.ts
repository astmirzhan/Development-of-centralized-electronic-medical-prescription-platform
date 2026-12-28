import type { AuditEntry } from "@/lib/api/types";
import { formatIin } from "@/lib/iin";
import { isRole, ROLE_LABELS } from "@/lib/roles";

// The names come from the Go code: openapi.yaml does not list them.
export const EVENT_GROUPS: { label: string; events: Record<string, string> }[] = [
  {
    label: "Prescriptions",
    events: {
      "prescription:created": "Prescription created",
      "prescription:sign": "Prescription signed",
      "prescription:cancelled": "Prescription cancelled",
      "prescription:dispense": "Medicine dispensed",
      "prescription:dispense_rejected": "Dispensing rejected",
    },
  },
  {
    label: "Patients",
    events: { "patient:viewed": "Patient chart opened" },
  },
  {
    label: "Users",
    events: {
      "admin:user_created": "User created",
      "admin:user_status_updated": "User suspended or reactivated",
      "admin:user_roles_updated": "Roles changed",
    },
  },
  {
    label: "Medicines",
    events: {
      "admin:medication_created": "Medicine added",
      "admin:medication_updated": "Medicine changed",
    },
  },
  {
    label: "Access",
    events: {
      "auth:forbidden": "Access denied",
      "auth:login": "Sign-in",
      "auth:login_otp": "Sign-in with SMS code",
      "auth:login_eds": "Sign-in with EDS",
      "auth:login_failed": "Failed sign-in",
      "auth:login_eds_failed": "Failed sign-in with EDS",
      "auth:refresh": "Session renewed",
      "auth:logout": "Sign-out",
    },
  },
];

const EVENT_LABELS: Record<string, string> = Object.assign(
  {},
  ...EVENT_GROUPS.map(({ events }) => events),
);

export function isEvent(value: unknown): value is string {
  return typeof value === "string" && Object.hasOwn(EVENT_LABELS, value);
}

export function eventLabel({ action, payload }: AuditEntry) {
  if (action === "admin:user_status_updated") {
    return payload?.is_active ? "User reactivated" : "User suspended";
  }
  return EVENT_LABELS[action] ?? action;
}

export function isAlarming(action: string) {
  return action === "auth:forbidden" || /_(failed|rejected)$/.test(action);
}

// Everything else in the payload is shown only under "Technical details".
const DETAIL_LABELS: Record<string, string> = {
  patient_iin: "Patient IIN",
  prescription_number: "Prescription",
  diagnosis_code: "Diagnosis",
  item_count: "Medicines",
  quantity_dispensed: "Quantity",
  total_dispensed: "Dispensed in total",
  cert_serial_number: "Certificate",
  inn_name_en: "Medicine",
  atc_code: "ATC",
  iin: "IIN",
  previous_roles: "Roles before",
  roles: "Roles",
  method: "Request",
  path: "Address",
  reason: "Reason",
};

const REASONS: Record<string, string> = {
  not_found: "unknown IIN",
  bad_password: "wrong password",
  inactive: "account is suspended",
  challenge_not_issued: "sign-in request has expired",
  cross_actor_prescription_read: "prescription of another user",
  cross_patient_qr_access: "QR code of another patient",
};

function formatValue(key: string, value: unknown): string {
  if (Array.isArray(value)) return value.map((item) => formatValue(key, item)).join(", ");
  if (key === "iin" || key === "patient_iin") return formatIin(String(value));
  if ((key === "roles" || key === "previous_roles") && isRole(value)) return ROLE_LABELS[value];
  if (key === "reason") return REASONS[String(value)] ?? String(value);
  return String(value);
}

export function eventDetails({ payload = {}, actor_iin }: AuditEntry) {
  return Object.entries(DETAIL_LABELS)
    .filter(([key]) => payload[key] !== undefined && payload[key] !== "")
    // The IIN of the same user is already in the next column.
    .filter(([key]) => key !== "iin" || payload.iin !== actor_iin)
    .map(([key, label]) => ({ label, value: formatValue(key, payload[key]) }));
}
