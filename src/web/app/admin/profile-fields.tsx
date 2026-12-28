import { SelectField, TextField } from "@/components/fields";
import { LoadError } from "@/components/notice";
import { RadioGroup } from "@/components/radio-group";
import type { Organization, OrganizationList } from "@/lib/api/types";
import { useApi } from "@/lib/api/use-api";
import type { Profile, ProfileErrors } from "./profile";

// The same spelling as in the seed data.
const BLOOD_GROUPS = ["O(I)", "A(II)", "B(III)", "AB(IV)"].flatMap((group) => [
  `${group} Rh+`,
  `${group} Rh-`,
]).map((group) => ({ value: group, label: group }));

type ProfileFieldsProps = {
  profile: Profile;
  errors: ProfileErrors;
  onChange: (changes: Partial<Profile>) => void;
};

type OrganizationFieldProps = {
  type: Organization["org_type"];
  label: string;
  value: string;
  onChange: (id: string) => void;
  error?: string;
};

function OrganizationField({ type, label, value, onChange, error }: OrganizationFieldProps) {
  const list = useApi<OrganizationList>(`/admin/organizations?type=${type}`);
  if (list.error) return <LoadError message={list.error} onRetry={list.reload} />;

  // Staff of an unverified organization cannot write or dispense prescriptions.
  const verified = list.data?.organizations.filter(({ is_verified }) => is_verified);
  let emptyLabel = `Choose a ${type}`;
  if (!verified) emptyLabel = "Loading…";
  else if (verified.length === 0) emptyLabel = "No verified organizations yet";

  return (
    <SelectField
      label={label}
      value={value}
      onChange={onChange}
      options={(verified ?? []).map(({ id, name, address }) => ({
        value: id,
        label: `${name}, ${address}`,
      }))}
      emptyLabel={emptyLabel}
      error={error}
      className="sm:col-span-2"
    />
  );
}

export function DoctorFields({ profile, errors, onChange }: ProfileFieldsProps) {
  return (
    <section aria-labelledby="doctor-title" className="border-t border-line pt-6">
      <h2 id="doctor-title" className="text-lg font-bold">
        Doctor Profile
      </h2>
      <div className="mt-4 grid gap-5 sm:grid-cols-2">
        <OrganizationField
          type="clinic"
          label="Clinic"
          value={profile.clinicId}
          onChange={(clinicId) => onChange({ clinicId })}
          error={errors.clinicId}
        />
        <TextField
          label="License number"
          spellCheck={false}
          value={profile.licenseNumber}
          onChange={(licenseNumber) => onChange({ licenseNumber })}
          error={errors.licenseNumber}
          maxLength={100}
        />
        <TextField
          label="Specialization"
          value={profile.specialization}
          onChange={(specialization) => onChange({ specialization })}
          error={errors.specialization}
          maxLength={150}
        />
      </div>
    </section>
  );
}

export function PharmacistFields({ profile, errors, onChange }: ProfileFieldsProps) {
  return (
    <section aria-labelledby="pharmacist-title" className="border-t border-line pt-6">
      <h2 id="pharmacist-title" className="text-lg font-bold">
        Pharmacist Profile
      </h2>
      <div className="mt-4 grid gap-5 sm:grid-cols-2">
        <OrganizationField
          type="pharmacy"
          label="Pharmacy"
          value={profile.pharmacyId}
          onChange={(pharmacyId) => onChange({ pharmacyId })}
          error={errors.pharmacyId}
        />
        <TextField
          label="Specialist certificate number"
          spellCheck={false}
          value={profile.certificateNumber}
          onChange={(certificateNumber) => onChange({ certificateNumber })}
          error={errors.certificateNumber}
          maxLength={100}
        />
      </div>
    </section>
  );
}

export function PatientFields({ profile, errors, onChange }: ProfileFieldsProps) {
  return (
    <section aria-labelledby="patient-title" className="border-t border-line pt-6">
      <h2 id="patient-title" className="text-lg font-bold">
        Patient Profile
      </h2>
      <div className="mt-4 grid gap-5 sm:grid-cols-2">
        <TextField
          label="Date of birth"
          type="date"
          min="1900-01-01"
          value={profile.birthDate}
          onChange={(birthDate) => onChange({ birthDate })}
          error={errors.birthDate}
        />
        <RadioGroup
          legend="Sex"
          name="gender"
          options={[
            { value: "male", label: "Male" },
            { value: "female", label: "Female" },
          ]}
          value={profile.gender}
          onChange={(gender) => onChange({ gender })}
          error={errors.gender}
          className="grid-cols-2"
        />
        <SelectField
          label="Blood group (optional)"
          value={profile.bloodGroup}
          onChange={(bloodGroup) => onChange({ bloodGroup })}
          options={BLOOD_GROUPS}
          emptyLabel="Unknown"
        />
        <TextField
          label="Emergency contact (optional)"
          value={profile.emergencyContact}
          onChange={(emergencyContact) => onChange({ emergencyContact })}
          maxLength={100}
        />
      </div>
    </section>
  );
}
