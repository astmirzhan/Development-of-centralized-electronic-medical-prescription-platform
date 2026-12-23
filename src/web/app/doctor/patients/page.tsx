import { ArrowLeft } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { buttonClass } from "@/components/button";
import { Portal } from "@/components/portal";
import { requireRole } from "@/lib/auth";
import { PatientSearch } from "./patient-search";

export const metadata: Metadata = { title: "Patient Chart" };

export default async function PatientsPage() {
  const user = await requireRole("doctor");
  return (
    <Portal
      user={user}
      role="doctor"
      title="Patient Chart"
      actions={
        <Link href="/doctor/dashboard" className={buttonClass("secondary")}>
          <ArrowLeft aria-hidden className="size-4" />
          Back to Dashboard
        </Link>
      }
    >
      <PatientSearch />
    </Portal>
  );
}
