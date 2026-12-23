"use client";

import { usePatient } from "../patient-context";
import { PatientCard } from "./patient-card";
import { PrescriptionHistory } from "./prescription-history";

export function PatientChart() {
  const { chart } = usePatient();
  if (!chart) return null;
  return (
    <>
      <PatientCard patient={chart.patient} />
      <PrescriptionHistory key={chart.patient.id} firstPage={chart.history} />
    </>
  );
}
