import Link from "next/link";
import type { Prescription, PrescriptionItem } from "@/lib/api/types";
import { formatDate } from "@/lib/format";
import { currentStatus } from "@/lib/prescriptions";
import { StatusBadge } from "./status-badge";

type PrescriptionTableProps<T extends Prescription> = {
  prescriptions: T[];
  /** What the reader looks for first: the patient in a doctor's list, the medication in a chart. */
  firstColumn: "person" | "medication";
  personLabel: string;
  renderPerson: (prescription: T) => React.ReactNode;
  /** Turns the prescription number into a link. */
  hrefFor?: (prescription: T) => string;
};

/** A table on wide screens. On narrow ones every row becomes a block, without side scrolling. */
export function PrescriptionTable<T extends Prescription>({
  prescriptions,
  firstColumn,
  personLabel,
  renderPerson,
  hrefFor,
}: PrescriptionTableProps<T>) {
  const person = { label: personLabel, render: renderPerson };
  const medication = {
    label: "Medication (INN)",
    render: ({ items }: T) => <Medications items={items} />,
  };
  const diagnosis = { label: "Diagnosis", render: renderDiagnosis };
  const number = { label: "Prescription", render: (item: T) => renderNumber(item, hrefFor?.(item)) };
  const columns =
    firstColumn === "person"
      ? [person, medication, diagnosis, number]
      : [medication, diagnosis, person, number];

  return (
    <table className="block w-full text-left text-sm lg:table">
      <thead className="hidden border-b border-line text-muted lg:table-header-group">
        <tr>
          {[...columns.map(({ label }) => label), "Status"].map((label) => (
            <th key={label} scope="col" className="py-3 pr-5 font-semibold last:pr-0">
              {label}
            </th>
          ))}
        </tr>
      </thead>
      <tbody className="block lg:table-row-group">
        {prescriptions.map((prescription) => (
          <tr
            key={prescription.id}
            className="grid grid-cols-[1fr_auto] gap-x-5 gap-y-2.5 border-b border-line py-5 last:border-0 last:pb-0 sm:grid-cols-[1fr_1fr_auto] lg:table-row"
          >
            {columns.map(({ label, render }, index) => (
              <td
                key={label}
                className={`${cellClass} lg:max-w-60 ${index > 0 ? "col-span-2 sm:col-span-1" : ""}`}
              >
                {render(prescription)}
              </td>
            ))}
            <td
              className={`${cellClass} col-start-2 row-start-1 max-w-40 text-right sm:col-start-3 lg:max-w-48 lg:pr-0 lg:text-left`}
            >
              <StatusBadge status={currentStatus(prescription)} />
              {prescription.cancellation_reason && (
                <p className="mt-1.5 text-xs wrap-break-word">{prescription.cancellation_reason}</p>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

const cellClass = "block min-w-0 align-top lg:table-cell lg:py-4 lg:pr-5";

function renderDiagnosis({ icd10_code, icd10_name_ru }: Prescription) {
  return (
    <p>
      <span className="font-semibold">{icd10_code}</span> <span lang="ru">{icd10_name_ru}</span>
    </p>
  );
}

function renderNumber(
  { prescription_number, created_at, valid_until }: Prescription,
  href?: string,
) {
  return (
    <div className="text-xs text-muted">
      <p className="whitespace-nowrap font-mono">
        {href ? (
          <Link
            href={href}
            className="inline-block py-1 font-semibold text-sage-deep underline underline-offset-2 hover:text-charcoal"
          >
            {prescription_number}
          </Link>
        ) : (
          prescription_number
        )}
      </p>
      <div className="mt-1 flex flex-wrap gap-x-3 lg:block">
        <p>Issued {formatDate(created_at)}</p>
        <p>Valid until {formatDate(valid_until)}</p>
      </div>
    </div>
  );
}

function Medications({ items }: { items: PrescriptionItem[] }) {
  return (
    <ul className="space-y-2.5">
      {items.map((item) => (
        <li key={item.id}>
          <p className="font-semibold">
            {item.inn_name_en} {item.dosage_value} {item.dosage_unit}
          </p>
          <p>
            {item.frequency},{" "}
            <span className="whitespace-nowrap">
              {item.duration_days} {item.duration_days === 1 ? "day" : "days"}
            </span>
          </p>
          <p className="text-xs text-muted">
            Dispensed {item.quantity_dispensed} of {item.quantity_prescribed}
          </p>
        </li>
      ))}
    </ul>
  );
}
