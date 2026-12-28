import { PatientProvider } from "./patient-context";

export default function DoctorLayout({ children }: { children: React.ReactNode }) {
  return <PatientProvider>{children}</PatientProvider>;
}
