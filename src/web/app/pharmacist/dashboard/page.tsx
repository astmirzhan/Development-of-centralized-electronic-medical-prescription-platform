import type { Metadata } from "next";
import { EmptyPanel, Portal, PortalTitle } from "@/components/portal";
import { requireRole } from "@/lib/auth";

export const metadata: Metadata = { title: "Pharmacist Portal" };

export default async function PharmacistDashboard() {
  const user = await requireRole("pharmacist");
  return (
    <Portal user={user}>
      <PortalTitle role="pharmacist">Pharmacist Portal</PortalTitle>
      <EmptyPanel title="Nothing here yet">
        Prescription checks and dispensing will appear on this page.
      </EmptyPanel>
    </Portal>
  );
}
