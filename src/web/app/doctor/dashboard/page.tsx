import type { Metadata } from "next";
import { EmptyPanel, Portal } from "@/components/portal";
import { requireRole } from "@/lib/auth";

export const metadata: Metadata = { title: "Doctor Clinical Portal" };

export default async function DoctorDashboard() {
  const user = await requireRole("doctor");
  return (
    <Portal user={user} role="doctor" title="Doctor Clinical Portal">
      <EmptyPanel title="Nothing here yet">
        Patient search and your prescriptions will appear on this page.
      </EmptyPanel>
    </Portal>
  );
}
