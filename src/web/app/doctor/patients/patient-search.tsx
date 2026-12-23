"use client";

import { Search } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { IinField } from "@/components/fields";
import { api, ApiRequestError } from "@/lib/api/client";
import type { PatientHistory, PatientProfile } from "@/lib/api/types";
import { IIN_LENGTH } from "@/lib/iin";
import { PatientCard } from "./patient-card";
import { PrescriptionHistory } from "./prescription-history";

type Chart = { patient: PatientProfile; history: PatientHistory };

export function PatientSearch() {
  const [iin, setIin] = useState("");
  const [fieldError, setFieldError] = useState<string>();
  const [searchError, setSearchError] = useState<string>();
  const [searching, setSearching] = useState(false);
  // The IIN stays out of the URL: browser history on a shared computer would keep it.
  const [chart, setChart] = useState<Chart>();
  const inputRef = useRef<HTMLInputElement>(null);

  async function search(event: FormEvent) {
    event.preventDefault();
    if (searching) return;

    setSearchError(undefined);
    if (iin.length !== IIN_LENGTH) {
      setFieldError("Enter all 12 digits of the IIN.");
      inputRef.current?.focus();
      return;
    }

    setFieldError(undefined);
    setChart(undefined);
    setSearching(true);
    try {
      const [patient, history] = await Promise.all([
        api.get<PatientProfile>(`/patients/${iin}`),
        api.get<PatientHistory>(`/patients/${iin}/prescriptions`),
      ]);
      setChart({ patient, history });
    } catch (error) {
      const notFound = error instanceof ApiRequestError && error.status === 404;
      setSearchError(
        notFound
          ? "No patient with this IIN. Check the digits and search again."
          : "Could not load the patient. Try again in a minute.",
      );
    } finally {
      setSearching(false);
    }
  }

  return (
    <div className="space-y-6">
      <section className="rounded-2xl border border-line bg-white p-6">
        <form onSubmit={search} noValidate className="flex items-start gap-3">
          <div className="w-full max-w-md">
            <IinField
              ref={inputRef}
              label="Patient IIN"
              value={iin}
              onChange={setIin}
              error={fieldError}
              autoComplete="off"
              autoFocus
            />
          </div>
          <button
            type="submit"
            disabled={searching}
            className={`mt-7 h-12 min-w-32 ${buttonClass("primary")}`}
          >
            {!searching && <Search aria-hidden className="size-4" />}
            {searching ? "Searching…" : "Search"}
          </button>
        </form>
        <div role="status">
          {searchError && (
            <p className="mt-4 rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">
              {searchError}
            </p>
          )}
          {chart && (
            <span className="sr-only">
              Patient found: {chart.patient.first_name} {chart.patient.last_name}
            </span>
          )}
        </div>
      </section>

      {chart && (
        <>
          <PatientCard patient={chart.patient} />
          <PrescriptionHistory key={chart.patient.id} firstPage={chart.history} />
        </>
      )}
    </div>
  );
}
