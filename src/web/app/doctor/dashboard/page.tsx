import { User } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { buttonClass } from "@/components/button";
import { EmptyPanel, Portal } from "@/components/portal";
import { requireRole } from "@/lib/auth";

export const metadata: Metadata = { title: "Doctor Clinical Portal" };

export default async function DoctorDashboard() {
  const user = await requireRole("doctor");
  return (
    <Portal
      user={user}
      role="doctor"
      title="Doctor Clinical Portal"
      actions={
        <Link href="/doctor/patients" className={buttonClass("secondary")}>
          <User aria-hidden className="size-4" />
          Patient Chart
        </Link>
      }
    >
      <EmptyPanel title="Nothing here yet">
        Your prescriptions will appear on this page.
      </EmptyPanel>
    </Portal>
  );
}
