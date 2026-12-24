import Link from "next/link";
import { Pagination } from "@/components/pagination";
import { PrescriptionTable } from "@/components/prescription-table";
import type { PrescriptionList } from "@/lib/api/types";
import { formatIin } from "@/lib/iin";
import { FILTERS, type FilterStatus, registryHref } from "./filters";

type RegistryProps = {
  list: PrescriptionList;
  /** Totals in the same order as FILTERS. */
  counts: number[];
  status: FilterStatus;
  page: number;
  pageCount: number;
};

export function Registry({ list, counts, status, page, pageCount }: RegistryProps) {
  const hasPrescriptions = counts.some((count) => count > 0);
  const canContainExpired = status === "active" || status === "partially_dispensed";

  return (
    <section className="rounded-2xl border border-line bg-white p-5 sm:p-6">
      <h2 className="text-lg font-bold">My Prescriptions</h2>

      {!hasPrescriptions ? (
        <p className="mt-2 text-sm">
          Prescriptions you write will appear here. Start by finding a patient.
        </p>
      ) : (
        <>
          <Filters counts={counts} current={status} />
          {canContainExpired && (
            <p className="mt-3 text-sm text-muted">
              Includes prescriptions past their valid until date.
            </p>
          )}
          {list.total === 0 ? (
            <p className="mt-6 text-sm">No prescriptions with this status.</p>
          ) : (
            <div className="mt-2">
              <PrescriptionTable
                prescriptions={list.prescriptions}
                firstColumn="person"
                personLabel="Patient"
                hrefFor={({ id }) => `/doctor/prescriptions/${id}`}
                renderPerson={({ patient_name, patient_iin }) => (
                  <>
                    <p translate="no" className="font-semibold">{patient_name}</p>
                    <p className="font-mono text-xs text-muted">{formatIin(patient_iin)}</p>
                  </>
                )}
              />
            </div>
          )}
          <Pagination
            page={page}
            pageCount={pageCount}
            hrefFor={(target) => registryHref(status, target)}
          />
        </>
      )}
    </section>
  );
}

function Filters({ counts, current }: { counts: number[]; current: FilterStatus }) {
  return (
    <nav aria-label="Filter by status" className="mt-4 flex flex-wrap gap-2">
      {FILTERS.map(({ status, label }, index) => {
        const selected = status === current;
        return (
          <Link
            key={label}
            href={registryHref(status)}
            aria-current={selected ? "true" : undefined}
            className={`flex items-center gap-2 rounded-full border px-3.5 py-2 text-sm font-semibold ${
              selected
                ? "border-sage bg-sage text-white"
                : "border-line bg-ivory hover:border-sage/40 hover:bg-mint"
            }`}
          >
            {label}
            <span className={`tabular-nums ${selected ? "" : "text-muted"}`}>{counts[index]}</span>
          </Link>
        );
      })}
    </nav>
  );
}
