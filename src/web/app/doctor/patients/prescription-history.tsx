"use client";

import { useState } from "react";
import { buttonClass } from "@/components/button";
import { PrescriptionTable } from "@/components/prescription-table";
import { api } from "@/lib/api/client";
import type { PatientHistory } from "@/lib/api/types";

export function PrescriptionHistory({ firstPage }: { firstPage: PatientHistory }) {
  const [prescriptions, setPrescriptions] = useState(firstPage.prescriptions);
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  const { total, patient_iin } = firstPage;

  async function loadMore() {
    setLoading(true);
    setFailed(false);
    try {
      const page = await api.get<PatientHistory>(
        `/patients/${patient_iin}/prescriptions?offset=${prescriptions.length}`,
      );
      setPrescriptions([...prescriptions, ...page.prescriptions]);
    } catch {
      setFailed(true);
    } finally {
      setLoading(false);
    }
  }

  return (
    <section className="rounded-2xl border border-line bg-white p-5 sm:p-6">
      <div className="flex items-baseline justify-between gap-4">
        <h2 className="text-lg font-bold">Prescription History</h2>
        <p className="text-sm text-muted">
          Found: <span className="font-semibold tabular-nums text-charcoal">{total}</span>
        </p>
      </div>

      {total === 0 ? (
        <p className="mt-2 text-sm">This patient has no prescriptions yet.</p>
      ) : (
        <div className="lg:mt-2">
          <PrescriptionTable
            prescriptions={prescriptions}
            firstColumn="medication"
            personLabel="Doctor"
            renderPerson={({ doctor_name, clinic_name }) => (
              <>
                <p translate="no" className="font-semibold">{doctor_name}</p>
                <p className="text-xs text-muted">{clinic_name}</p>
              </>
            )}
          />
        </div>
      )}

      {prescriptions.length < total && (
        <div className="mt-4 flex items-center gap-4">
          <button
            type="button"
            onClick={loadMore}
            disabled={loading}
            className={buttonClass("secondary")}
          >
            {loading ? "Loading…" : "Show More"}
          </button>
          <p role="status" className="text-sm text-danger">
            {failed && "Could not load more prescriptions. Try again."}
          </p>
        </div>
      )}
    </section>
  );
}
