import type { Metadata } from "next";
import { Portal } from "@/components/portal";
import { requireRole } from "@/lib/auth";
import { PatientSearch } from "../patient-search";
import { PatientChart } from "./patient-chart";

export const metadata: Metadata = { title: "Patients" };

export default async function PatientsPage() {
  const user = await requireRole("doctor");
  return (
    <Portal user={user}>
      <h1 className="sr-only">Patients</h1>
      <PatientSearch />
      <PatientChart />
    </Portal>
  );
}
