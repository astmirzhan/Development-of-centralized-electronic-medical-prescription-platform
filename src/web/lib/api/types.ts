// Written by hand from src/backend/api/openapi.yaml. Where the contract has no
// response schema (patients, lists), the shapes come from the Go models.

export type Role = "doctor" | "pharmacist" | "patient" | "admin";

export type ApiError = {
  status: number;
  code: string;
  title: string;
  detail?: string;
  details?: Record<string, unknown>;
};

export type UserProfile = {
  id: string;
  iin: string;
  phone: string;
  email?: string;
  first_name: string;
  last_name: string;
  middle_name?: string;
  roles: Role[];
  is_active: boolean;
  organization_id?: string;
};

export type TokenPair = {
  access_token: string;
  refresh_token: string;
  token_type: string;
  expires_in: number;
  user: UserProfile;
};

export type Allergy = {
  id: string;
  medicine_id: string;
  inn_name_ru: string;
  inn_name_en: string;
  reaction_description?: string;
};

export type PatientProfile = {
  id: string;
  iin: string;
  phone: string;
  first_name: string;
  last_name: string;
  middle_name?: string;
  is_active: boolean;
  date_of_birth: string;
  age_years: number;
  gender: string;
  blood_group?: string;
  emergency_contact?: string;
  allergies: Allergy[];
};

export type PrescriptionStatus =
  | "draft"
  | "active"
  | "partially_dispensed"
  | "fully_dispensed"
  | "expired"
  | "cancelled";

export type PrescriptionItem = {
  id: string;
  medicine_form_id: string;
  inn_name_ru: string;
  inn_name_en: string;
  form_type: string;
  dosage_value: number;
  dosage_unit: string;
  frequency: string;
  duration_days: number;
  quantity_prescribed: number;
  quantity_dispensed: number;
  status: "pending" | "partially_dispensed" | "dispensed" | "cancelled";
  instruction_text?: string;
};

export type Prescription = {
  id: string;
  prescription_number: string;
  status: PrescriptionStatus;
  icd10_code: string;
  icd10_name_ru: string;
  doctor_id: string;
  doctor_name: string;
  clinic_id: string;
  clinic_name: string;
  valid_until: string;
  notes?: string;
  /** Only in the doctor list, patient history does not return it. */
  cancellation_reason?: string;
  created_at: string;
  items: PrescriptionItem[];
};

export type PatientHistory = {
  patient_iin: string;
  patient_id: string;
  total: number;
  limit: number;
  offset: number;
  prescriptions: Prescription[];
};

export type DoctorPrescription = Prescription & {
  patient_id: string;
  patient_iin: string;
  patient_name: string;
};

export type PrescriptionList = {
  total: number;
  limit: number;
  offset: number;
  prescriptions: DoctorPrescription[];
};

export type CatalogResponse<T> = { items: T[]; count: number };

export type Diagnosis = {
  id: number;
  code: string;
  name_ru: string;
  name_kz: string;
};

export type MedicineBrand = {
  id: string;
  trade_name: string;
  manufacturer: string;
  country: string;
  reg_number: string;
};

export type MedicineForm = {
  id: string;
  medicine_id: string;
  form_type: string;
  dosage_value: number;
  dosage_unit: string;
  package_quantity: number;
  /** A hidden form is returned only to an administrator who asks for it. */
  is_active: boolean;
  brands: MedicineBrand[];
};

export type Medicine = {
  id: string;
  inn_name_ru: string;
  inn_name_kz: string;
  inn_name_en: string;
  atc_code?: string;
  is_prescription_required: boolean;
  is_antibiotic: boolean;
  is_narcotic: boolean;
  is_active: boolean;
  forms: MedicineForm[];
};

export type SafetyWarning = {
  category:
    | "ALLERGY"
    | "DRUG_INTERACTION"
    | "DUPLICATE_THERAPY"
    | "AGE_CONTRAINDICATION"
    | "DIAGNOSIS_COMPATIBILITY";
  severity: "critical" | "moderate" | "minor";
  code: string;
  message: string;
  medicine_ids: string[];
};

export type SafetyResult = {
  allowed: boolean;
  /** Stays false when a critical warning blocks the prescription: a reason would not help. */
  requires_justification: boolean;
  warnings: SafetyWarning[];
};

export type Signature = {
  id: string;
  signer_iin: string;
  cert_serial_number: string;
  signed_at: string;
};

export type PrescriptionDetail = DoctorPrescription & {
  /** Why the doctor continued despite a moderate safety warning. */
  justification?: string;
  cancelled_at?: string;
  signatures?: Signature[];
};

export type CanonicalPayload = {
  canonical_json: unknown;
  /** SHA-256 of the exact bytes the signature must cover. */
  payload_hash: string;
};

export type AdminUser = {
  id: string;
  iin: string;
  phone: string;
  email?: string;
  first_name: string;
  last_name: string;
  middle_name?: string;
  is_active: boolean;
  roles: Role[];
  /** The clinic of a doctor or the pharmacy of a pharmacist. */
  organization_id?: string;
  organization_name?: string;
  /** These stay after the role is taken away. */
  license_number?: string;
  specialization?: string;
  specialist_cert_number?: string;
  created_at: string;
  updated_at: string;
};

export type Organization = {
  id: string;
  bin: string;
  name: string;
  org_type: "clinic" | "pharmacy";
  address: string;
  is_verified: boolean;
};

export type OrganizationList = { total: number; organizations: Organization[] };

export type AdminUserList = {
  total: number;
  limit: number;
  offset: number;
  users: AdminUser[];
};

export type AuditEntry = {
  id: number;
  prev_record_hash?: string;
  record_hash: string;
  /** Empty when nobody was signed in, for example after a failed sign-in with an unknown IIN. */
  actor_id?: string;
  actor_iin?: string;
  actor_name?: string;
  action: string;
  entity_type: string;
  entity_id?: string;
  payload?: Record<string, unknown>;
  ip_address?: string;
  user_agent?: string;
  created_at: string;
};

export type AuditList = {
  total: number;
  limit: number;
  offset: number;
  logs: AuditEntry[];
};

export type AuditCheck = {
  valid: boolean;
  checked_count: number;
  broken_at_id?: number;
  reason?: string;
};
