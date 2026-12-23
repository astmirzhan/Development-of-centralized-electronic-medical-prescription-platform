"use client";

import { useState } from "react";
import { buttonClass } from "@/components/button";
import { StatusBadge } from "@/components/status-badge";
import { api } from "@/lib/api/client";
import type { HistoryPrescription, PatientHistory, PrescriptionItem } from "@/lib/api/types";
import { formatDate } from "@/lib/format";
import { currentStatus } from "@/lib/prescriptions";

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
    <section className="rounded-2xl border border-line bg-white p-6">
      <div className="flex items-baseline justify-between gap-4">
        <h2 className="text-lg font-bold">Prescription History</h2>
        <p className="text-sm text-muted">
          Found: <span className="font-semibold tabular-nums text-charcoal">{total}</span>
        </p>
      </div>

      {total === 0 ? (
        <p className="mt-2 text-sm">This patient has no prescriptions yet.</p>
      ) : (
        <div className="mt-4 overflow-x-auto">
          <table className="w-full min-w-3xl text-left text-sm">
            <thead className="border-b border-line text-muted">
              <tr>
                <th scope="col" className="py-3 pr-4 font-semibold">Prescription</th>
                <th scope="col" className="py-3 pr-4 font-semibold">Medication (INN)</th>
                <th scope="col" className="py-3 pr-4 font-semibold">Diagnosis</th>
                <th scope="col" className="py-3 pr-4 font-semibold">Doctor</th>
                <th scope="col" className="py-3 font-semibold">Status</th>
              </tr>
            </thead>
            <tbody>
              {prescriptions.map((prescription) => (
                <PrescriptionRow key={prescription.id} prescription={prescription} />
              ))}
            </tbody>
          </table>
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

function PrescriptionRow({ prescription }: { prescription: HistoryPrescription }) {
  return (
    <tr className="border-b border-line align-top last:border-0">
      <td className="py-4 pr-4">
        <p className="whitespace-nowrap font-mono font-semibold text-sage-deep">
          {prescription.prescription_number}
        </p>
        <p className="mt-1 text-xs text-muted">Issued: {formatDate(prescription.created_at)}</p>
        <p className="text-xs text-muted">Valid until: {formatDate(prescription.valid_until)}</p>
      </td>
      <td className="py-4 pr-4">
        <ul className="space-y-3">
          {prescription.items.map((item) => (
            <Medication key={item.id} item={item} />
          ))}
        </ul>
      </td>
      <td className="max-w-56 py-4 pr-4">
        <p className="font-semibold">{prescription.icd10_code}</p>
        <p lang="ru">{prescription.icd10_name_ru}</p>
      </td>
      <td className="max-w-48 py-4 pr-4">
        <p translate="no" className="font-semibold">{prescription.doctor_name}</p>
        <p className="text-xs">{prescription.clinic_name}</p>
      </td>
      <td className="py-4">
        <StatusBadge status={currentStatus(prescription)} />
      </td>
    </tr>
  );
}

function Medication({ item }: { item: PrescriptionItem }) {
  return (
    <li>
      <p className="font-semibold">
        {item.inn_name_en}{" "}
        <span className="ml-1 whitespace-nowrap rounded-md bg-mint px-2 py-0.5 text-xs text-sage-deep">
          {item.dosage_value} {item.dosage_unit}
        </span>
      </p>
      <p className="mt-0.5">
        {item.frequency}, {item.duration_days} {item.duration_days === 1 ? "day" : "days"}
      </p>
      <p className="text-xs">
        Dispensed: {item.quantity_dispensed} of {item.quantity_prescribed}
      </p>
    </li>
  );
}
