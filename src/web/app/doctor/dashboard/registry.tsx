import { FilterLinks } from "@/components/filter-links";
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
          <FilterLinks
            label="Filter by status"
            options={FILTERS.map((filter, index) => ({
              label: filter.label,
              href: registryHref(filter.status),
              selected: filter.status === status,
              count: counts[index],
            }))}
          />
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
