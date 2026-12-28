import type { Role } from "@/lib/api/types";

/** What a doctor, a pharmacist or a patient has in addition to the account. */
export type Profile = {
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

export type ProfileErrors = Partial<Record<keyof Profile, string>>;

export const EMPTY_PROFILE: Profile = {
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

function checkBirthDate(date: string) {
  if (!date) return "Enter the full date of birth.";
  return date < "1900-01-01" || new Date(date) > new Date()
    ? "Enter a date between 1900 and today."
    : undefined;
}

export function checkProfile(profile: Profile, roles: Role[]): ProfileErrors {
  const errors: ProfileErrors = {};
  if (roles.includes("doctor")) {
    errors.clinicId = profile.clinicId ? undefined : "Choose a clinic.";
    errors.licenseNumber = profile.licenseNumber.trim() ? undefined : "Enter the license number.";
    errors.specialization = profile.specialization.trim() ? undefined : "Enter the specialization.";
  }
  if (roles.includes("pharmacist")) {
    errors.pharmacyId = profile.pharmacyId ? undefined : "Choose a pharmacy.";
    errors.certificateNumber = profile.certificateNumber.trim()
      ? undefined
      : "Enter the certificate number.";
  }
  if (roles.includes("patient")) {
    errors.birthDate = checkBirthDate(profile.birthDate);
    errors.gender = profile.gender ? undefined : "Choose the sex.";
  }
  return errors;
}

/** The profile part of a request. A role that is not listed is left out of it. */
export function toProfileRequest(profile: Profile, roles: Role[]) {
  return {
    doctor_profile: roles.includes("doctor")
      ? {
          clinic_id: profile.clinicId,
          license_number: profile.licenseNumber.trim(),
          specialization: profile.specialization.trim(),
        }
      : undefined,
    pharmacist_profile: roles.includes("pharmacist")
      ? {
          pharmacy_id: profile.pharmacyId,
          specialist_cert_number: profile.certificateNumber.trim(),
        }
      : undefined,
    patient_profile: roles.includes("patient")
      ? {
          date_of_birth: profile.birthDate,
          gender: profile.gender,
          blood_group: profile.bloodGroup,
          emergency_contact: profile.emergencyContact.trim(),
        }
      : undefined,
  };
}
