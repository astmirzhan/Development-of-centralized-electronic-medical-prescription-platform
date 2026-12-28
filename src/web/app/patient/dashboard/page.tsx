import type { Metadata } from "next";
import { EmptyPanel, Portal, PortalTitle } from "@/components/portal";
import { requireRole } from "@/lib/auth";

export const metadata: Metadata = { title: "Patient Portal" };

export default async function PatientDashboard() {
  const user = await requireRole("patient");
  return (
    <Portal user={user}>
      <PortalTitle role="patient">Patient Portal</PortalTitle>
      <EmptyPanel title="Your prescriptions are in the mobile app">
        This website is for doctors, pharmacists and administrators. Open the patient app to see your prescriptions and show a QR code at the pharmacy.
      </EmptyPanel>
    </Portal>
  );
}
