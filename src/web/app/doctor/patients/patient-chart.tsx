"use client";

import { usePatient } from "../patient-context";
import { PatientCard } from "./patient-card";
import { PrescriptionHistory } from "./prescription-history";

export function PatientChart() {
  const { chart, drafts } = usePatient();
  if (!chart) return null;
  return (
    <>
      <PatientCard patient={chart.patient} hasDraft={chart.patient.id in drafts} />
      <PrescriptionHistory key={chart.loadedAt} firstPage={chart.history} />
    </>
  );
}
