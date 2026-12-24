import { CirclePlus, TriangleAlert } from "lucide-react";
import Link from "next/link";
import { buttonClass } from "@/components/button";
import type { Allergy, PatientProfile } from "@/lib/api/types";
import { formatCalendarDate } from "@/lib/format";
import { formatIin } from "@/lib/iin";
import { patientName } from "@/lib/patients";

const GENDERS: Record<string, string> = { male: "Male", female: "Female" };

type PatientCardProps = { patient: PatientProfile; hasDraft: boolean };

export function PatientCard({ patient, hasDraft }: PatientCardProps) {
  const details = [
    {
      label: "Date of birth",
      value: `${formatCalendarDate(patient.date_of_birth)} (age ${patient.age_years})`,
    },
    { label: "Sex", value: GENDERS[patient.gender] ?? patient.gender },
    { label: "Blood group", value: patient.blood_group },
    { label: "Phone", value: patient.phone },
    { label: "Emergency contact", value: patient.emergency_contact },
  ];

  return (
    <section className="rounded-2xl border border-line bg-white p-5 sm:p-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <h2 translate="no" className="text-xl font-bold tracking-tight wrap-break-word">
            {patientName(patient)}
          </h2>
          <p className="mt-0.5 font-mono text-sm">IIN {formatIin(patient.iin)}</p>
          {!patient.is_active && (
            <p className="mt-2 text-sm text-danger">This patient&apos;s account is blocked.</p>
          )}
        </div>
        {patient.is_active && (
          <Link href="/doctor/prescriptions/new" className={`shrink-0 ${buttonClass("primary")}`}>
            <CirclePlus aria-hidden className="size-4" />
            {hasDraft ? "Continue Prescription" : "Issue Prescription"}
          </Link>
        )}
      </div>

      <Allergies allergies={patient.allergies} />

      <dl className="mt-5 grid grid-cols-2 gap-x-6 gap-y-4 sm:grid-cols-3 lg:grid-cols-5">
        {details.map(({ label, value }) => (
          <div key={label} className="min-w-0">
            <dt className="text-xs text-muted">{label}</dt>
            <dd className="mt-0.5 text-sm font-semibold wrap-break-word">
              {value || "Not recorded"}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

export function Allergies({ allergies }: { allergies: Allergy[] }) {
  if (allergies.length === 0) {
    return <p className="mt-4 rounded-xl bg-ivory px-4 py-3 text-sm">No allergies recorded.</p>;
  }
  return (
    <div className="mt-4 rounded-xl border border-danger/20 bg-danger-soft px-4 py-3">
      <h3 className="flex items-center gap-2 text-sm font-bold text-danger">
        <TriangleAlert aria-hidden className="size-4" />
        Allergies
      </h3>
      <ul className="mt-1.5 space-y-1 text-sm">
        {allergies.map((allergy) => (
          <li key={allergy.id}>
            <span className="font-semibold">{allergy.inn_name_en}</span>
            {allergy.reaction_description && `: ${allergy.reaction_description}`}
          </li>
        ))}
      </ul>
    </div>
  );
}
