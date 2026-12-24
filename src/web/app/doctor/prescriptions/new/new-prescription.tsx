"use client";

import { formatIin } from "@/lib/iin";
import { patientName } from "@/lib/patients";
import { usePatient } from "../../patient-context";
import { PatientSearch } from "../../patient-search";
import { Allergies } from "../../patients/patient-card";
import { PrescriptionForm } from "./prescription-form";

export function NewPrescription() {
  const { chart } = usePatient();
  if (!chart) return <PatientSearch />;

  const { patient } = chart;
  return (
    <div className="grid items-start gap-6 lg:grid-cols-[1fr_20rem]">
      <aside
        aria-label="Patient"
        className="rounded-2xl border border-line bg-white p-5 lg:sticky lg:top-6 lg:order-last"
      >
        <p translate="no" className="font-bold wrap-break-word">
          {patientName(patient)}
        </p>
        <p className="mt-0.5 font-mono text-sm">IIN {formatIin(patient.iin)}</p>
        <p className="mt-0.5 text-sm">Age {patient.age_years}</p>
        <Allergies allergies={patient.allergies} />
      </aside>
      {patient.is_active ? (
        <PrescriptionForm key={patient.id} patientId={patient.id} />
      ) : (
        <p className="rounded-2xl border border-line bg-white p-5 text-sm sm:p-6">
          This patient&apos;s account is blocked, so a prescription cannot be issued.
        </p>
      )}
    </div>
  );
}
