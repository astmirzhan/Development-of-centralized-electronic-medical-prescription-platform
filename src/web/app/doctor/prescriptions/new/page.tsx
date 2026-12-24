import type { Metadata } from "next";
import { Portal } from "@/components/portal";
import { requireRole } from "@/lib/auth";
import { NewPrescription } from "./new-prescription";

export const metadata: Metadata = { title: "Issue Prescription" };

export default async function NewPrescriptionPage() {
  const user = await requireRole("doctor");
  return (
    <Portal user={user}>
      <h1 className="text-2xl font-bold tracking-tight">Issue Prescription</h1>
      <NewPrescription />
    </Portal>
  );
}
