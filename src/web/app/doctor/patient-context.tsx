"use client";

import { usePathname, useRouter } from "next/navigation";
import { createContext, useContext, useState } from "react";
import { api, ApiRequestError } from "@/lib/api/client";
import type { PatientHistory, PatientProfile } from "@/lib/api/types";

const HOME_PATH = "/doctor/dashboard";
const CHART_PATH = "/doctor/patients";

type Chart = { patient: PatientProfile; history: PatientHistory };

type PatientContextValue = {
  chart?: Chart;
  searching: boolean;
  error?: string;
  search: (iin: string) => Promise<void>;
};

const PatientContext = createContext<PatientContextValue | null>(null);

export function usePatient() {
  const value = useContext(PatientContext);
  if (!value) throw new Error("usePatient needs PatientProvider");
  return value;
}

/**
 * Keeps the found patient in memory while the doctor moves between pages.
 * The IIN is not put in the URL: browser history on a shared computer would keep it.
 */
export function PatientProvider({ children }: { children: React.ReactNode }) {
  const [chart, setChart] = useState<Chart>();
  const [searching, setSearching] = useState(false);
  const [error, setError] = useState<string>();
  const router = useRouter();
  const pathname = usePathname();

  async function search(iin: string) {
    // Clear the old chart first, so it is never mistaken for the new patient.
    setChart(undefined);
    setError(undefined);
    setSearching(true);
    try {
      const [patient, history] = await Promise.all([
        api.get<PatientProfile>(`/patients/${iin}`),
        api.get<PatientHistory>(`/patients/${iin}/prescriptions`),
      ]);
      setChart({ patient, history });
      if (pathname === HOME_PATH) router.push(CHART_PATH);
    } catch (cause) {
      const notFound = cause instanceof ApiRequestError && cause.status === 404;
      setError(
        notFound
          ? "No patient with this IIN. Check the digits and search again."
          : "Could not load the patient. Try again in a minute.",
      );
    } finally {
      setSearching(false);
    }
  }

  return <PatientContext value={{ chart, searching, error, search }}>{children}</PatientContext>;
}
