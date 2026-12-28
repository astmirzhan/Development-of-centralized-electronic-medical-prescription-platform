import type { Role } from "@/lib/api/types";
import { IIN_LENGTH } from "@/lib/iin";

export type NewUser = {
  role: Role | "";
  iin: string;
  lastName: string;
  firstName: string;
  middleName: string;
  phone: string;
  email: string;
  password: string;
  clinicId: string;
  licenseNumber: string;
  specialization: string;
  pharmacyId: string;
  certificateNumber: string;
  birthDate: string;
  gender: "male" | "female" | "";
  bloodGroup: string;
  emergencyContact: string;
};

export type NewUserErrors = Partial<Record<keyof NewUser, string>>;

export const EMPTY_USER: NewUser = {
  role: "",
  iin: "",
  lastName: "",
  firstName: "",
  middleName: "",
  phone: "",
  email: "",
  password: "",
  clinicId: "",
  licenseNumber: "",
  specialization: "",
  pharmacyId: "",
  certificateNumber: "",
  birthDate: "",
  gender: "",
  bloodGroup: "",
  emergencyContact: "",
};

export const PASSWORD_MIN_LENGTH = 8;
// bcrypt on the server refuses anything longer, and a Cyrillic letter takes 2 bytes.
const PASSWORD_MAX_BYTES = 72;

/** One spelling for every number: the database compares phones as text. */
export function normalizePhone(value: string) {
  if (!/^[\d\s()+-]+$/.test(value.trim())) return null;
  const digits = value.replace(/\D/g, "");
  if (digits.length === 10) return `+7${digits}`;
  return /^[78]\d{10}$/.test(digits) ? `+7${digits.slice(1)}` : null;
}

function checkPassword(password: string) {
  if (password.length < PASSWORD_MIN_LENGTH) {
    return `Enter at least ${PASSWORD_MIN_LENGTH} characters.`;
  }
  return new TextEncoder().encode(password).length > PASSWORD_MAX_BYTES
    ? "This password is too long. Use up to 36 characters."
    : undefined;
}

function checkBirthDate(date: string) {
  if (!date) return "Enter the full date of birth.";
  return date < "1900-01-01" || new Date(date) > new Date()
    ? "Enter a date between 1900 and today."
    : undefined;
}

export function checkUser(user: NewUser): NewUserErrors {
  const email = user.email.trim();
  const errors: NewUserErrors = {
    role: user.role ? undefined : "Choose a role.",
    iin: user.iin.length === IIN_LENGTH ? undefined : "Enter all 12 digits of the IIN.",
    lastName: user.lastName.trim() ? undefined : "Enter the last name.",
    firstName: user.firstName.trim() ? undefined : "Enter the first name.",
    phone: normalizePhone(user.phone)
      ? undefined
      : "Enter a Kazakhstan number, for example +7 701 123 45 67.",
    email:
      !email || /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)
        ? undefined
        : "Enter an email like name@example.kz or leave it empty.",
    password: checkPassword(user.password),
  };
  if (user.role === "doctor") {
    errors.clinicId = user.clinicId ? undefined : "Choose a clinic.";
    errors.licenseNumber = user.licenseNumber.trim() ? undefined : "Enter the license number.";
    errors.specialization = user.specialization.trim() ? undefined : "Enter the specialization.";
  }
  if (user.role === "pharmacist") {
    errors.pharmacyId = user.pharmacyId ? undefined : "Choose a pharmacy.";
    errors.certificateNumber = user.certificateNumber.trim()
      ? undefined
      : "Enter the certificate number.";
  }
  if (user.role === "patient") {
    errors.birthDate = checkBirthDate(user.birthDate);
    errors.gender = user.gender ? undefined : "Choose the sex.";
  }
  return errors;
}

/** Body for POST /admin/users. Expects a user that passed checkUser(). */
export function toCreateRequest(user: NewUser) {
  return {
    iin: user.iin,
    phone: normalizePhone(user.phone),
    email: user.email.trim(),
    password: user.password,
    first_name: user.firstName.trim(),
    last_name: user.lastName.trim(),
    middle_name: user.middleName.trim(),
    roles: [user.role],
    doctor_profile:
      user.role === "doctor"
        ? {
            clinic_id: user.clinicId,
            license_number: user.licenseNumber.trim(),
            specialization: user.specialization.trim(),
          }
        : undefined,
    pharmacist_profile:
      user.role === "pharmacist"
        ? {
            pharmacy_id: user.pharmacyId,
            specialist_cert_number: user.certificateNumber.trim(),
          }
        : undefined,
    patient_profile:
      user.role === "patient"
        ? {
            date_of_birth: user.birthDate,
            gender: user.gender,
            blood_group: user.bloodGroup,
            emergency_contact: user.emergencyContact.trim(),
          }
        : undefined,
  };
}
