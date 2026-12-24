import { SelectField, TextField } from "@/components/fields";
import { RadioGroup } from "@/components/radio-group";
import type { NewUser, NewUserErrors } from "./new-user";

// The same spelling as in the seed data.
const BLOOD_GROUPS = ["O(I)", "A(II)", "B(III)", "AB(IV)"].flatMap((group) => [
  `${group} Rh+`,
  `${group} Rh-`,
]);

type ProfileFieldsProps = {
  user: NewUser;
  errors: NewUserErrors;
  onChange: (changes: Partial<NewUser>) => void;
};

export function DoctorFields({ user, errors, onChange }: ProfileFieldsProps) {
  return (
    <section aria-labelledby="doctor-title" className="border-t border-line pt-6">
      <h2 id="doctor-title" className="text-lg font-bold">
        Doctor Profile
      </h2>
      <p className="mt-2 rounded-xl border border-warning/20 bg-warning-soft px-4 py-3 text-sm text-warning">
        A new doctor can sign in but cannot write prescriptions yet: the service has no way to link
        a doctor to a clinic.
      </p>
      <div className="mt-4 grid gap-5 sm:grid-cols-2">
        <TextField
          label="License number"
          spellCheck={false}
          value={user.licenseNumber}
          onChange={(licenseNumber) => onChange({ licenseNumber })}
          error={errors.licenseNumber}
          maxLength={100}
        />
        <TextField
          label="Specialization"
          value={user.specialization}
          onChange={(specialization) => onChange({ specialization })}
          error={errors.specialization}
          maxLength={150}
        />
      </div>
    </section>
  );
}

export function PatientFields({ user, errors, onChange }: ProfileFieldsProps) {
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
          value={user.birthDate}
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
          value={user.gender}
          onChange={(gender) => onChange({ gender })}
          error={errors.gender}
          className="grid-cols-2"
        />
        <SelectField
          label="Blood group (optional)"
          value={user.bloodGroup}
          onChange={(bloodGroup) => onChange({ bloodGroup })}
          options={BLOOD_GROUPS}
          emptyLabel="Unknown"
        />
        <TextField
          label="Emergency contact (optional)"
          value={user.emergencyContact}
          onChange={(emergencyContact) => onChange({ emergencyContact })}
          maxLength={100}
        />
      </div>
    </section>
  );
}
