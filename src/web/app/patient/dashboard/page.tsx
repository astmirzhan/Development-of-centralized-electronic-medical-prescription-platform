import type { Metadata } from "next";
import { EmptyPanel, Portal } from "@/components/portal";
import { requireRole } from "@/lib/auth";

export const metadata: Metadata = { title: "Patient Portal" };

export default async function PatientDashboard() {
  const user = await requireRole("patient");
  return (
    <Portal user={user} role="patient" title="Patient Portal">
      <EmptyPanel title="Your prescriptions are in the mobile app">
        This website is for doctors, pharmacists and administrators. Open the patient app to see your prescriptions and show a QR code at the pharmacy.
      </EmptyPanel>
    </Portal>
  );
}
