import type { Metadata } from "next";
import { EmptyPanel, Portal } from "@/components/portal";
import { requireRole } from "@/lib/auth";

export const metadata: Metadata = { title: "Pharmacist Portal" };

export default async function PharmacistDashboard() {
  const user = await requireRole("pharmacist");
  return (
    <Portal user={user} role="pharmacist" title="Pharmacist Portal">
      <EmptyPanel title="Nothing here yet">
        Prescription checks and dispensing will appear on this page.
      </EmptyPanel>
    </Portal>
  );
}
