"use client";

import { usePathname, useRouter } from "next/navigation";
import { createContext, useContext, useEffect, useState } from "react";
import { api, ApiRequestError } from "@/lib/api/client";
import type { PatientHistory, PatientProfile } from "@/lib/api/types";
import type { Draft } from "./prescriptions/new/draft";

const HOME_PATH = "/doctor/dashboard";
const CHART_PATH = "/doctor/patients";

type Chart = { patient: PatientProfile; history: PatientHistory; loadedAt: number };

type PatientContextValue = {
  chart?: Chart;
  searching: boolean;
  error?: string;
  search: (iin: string) => Promise<void>;
  /** Call it after a change, otherwise the chart shows the old prescriptions. */
  refreshHistory: () => Promise<void>;
  /** Unfinished prescriptions by patient id. */
  drafts: Record<string, Draft>;
  saveDraft: (patientId: string, draft: Draft | null) => void;
};

const PatientContext = createContext<PatientContextValue | null>(null);

export function usePatient() {
  const value = useContext(PatientContext);
  if (!value) throw new Error("usePatient needs PatientProvider");
  return value;
}

/**
 * Keeps the found patient and unfinished prescriptions in memory while the doctor moves
 * between pages. The IIN is not put in the URL: browser history on a shared computer
 * would keep it. For the same reason drafts are not written to browser storage.
 */
export function PatientProvider({ children }: { children: React.ReactNode }) {
  const [chart, setChart] = useState<Chart>();
  const [searching, setSearching] = useState(false);
  const [error, setError] = useState<string>();
  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  const router = useRouter();
  const pathname = usePathname();

  const hasDrafts = Object.keys(drafts).length > 0;
  useEffect(() => {
    if (!hasDrafts) return;
    // The browser asks before a reload or closing the tab, because both erase the memory.
    const warn = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [hasDrafts]);

  function saveDraft(patientId: string, draft: Draft | null) {
    setDrafts((current) => {
      const next = { ...current };
      if (draft) next[patientId] = draft;
      else delete next[patientId];
      return next;
    });
  }

  async function refreshHistory() {
    if (!chart) return;
    const { id, iin } = chart.patient;
    const history = await api
      .get<PatientHistory>(`/patients/${iin}/prescriptions`)
      .catch(() => null);
    setChart((current) => {
      if (current?.patient.id !== id) return current;
      // An outdated history is worse than none: the doctor will search again.
      return history ? { ...current, history, loadedAt: Date.now() } : undefined;
    });
  }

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
      setChart({ patient, history, loadedAt: Date.now() });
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

  return (
    <PatientContext
      value={{ chart, searching, error, search, refreshHistory, drafts, saveDraft }}
    >
      {children}
    </PatientContext>
  );
}
