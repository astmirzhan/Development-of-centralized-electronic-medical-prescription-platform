import { buttonClass } from "@/components/button";
import { Badge } from "@/components/status-badge";
import type { Medicine, MedicineForm } from "@/lib/api/types";

const COLUMNS = ["Medicine (INN)", "ATC", "Forms and brands", "Marks", "Actions"];

type MedicineTableProps = { medicines: Medicine[]; onEdit: (medicine: Medicine) => void };

/** A table on wide screens. On narrow ones every row becomes a block, without side scrolling. */
export function MedicineTable({ medicines, onEdit }: MedicineTableProps) {
  return (
    <table className="mt-2 block w-full text-left text-sm lg:table">
      <thead className="hidden border-b border-line text-muted lg:table-header-group">
        <tr>
          {COLUMNS.map((label) => (
            <th key={label} scope="col" className="py-3 pr-5 font-semibold last:pr-0">
              {label}
            </th>
          ))}
        </tr>
      </thead>
      <tbody className="block lg:table-row-group">
        {medicines.map((medicine) => (
          <MedicineRow key={medicine.id} medicine={medicine} onEdit={onEdit} />
        ))}
      </tbody>
    </table>
  );
}

const cellClass = "block min-w-0 align-top lg:table-cell lg:py-4 lg:pr-5";

type MedicineRowProps = { medicine: Medicine; onEdit: (medicine: Medicine) => void };

function MedicineRow({ medicine, onEdit }: MedicineRowProps) {
  return (
    <tr className="grid grid-cols-[1fr_auto] gap-x-5 gap-y-2.5 border-b border-line py-5 last:border-0 last:pb-0 lg:table-row">
      <td className={`${cellClass} lg:max-w-60`}>
        <p className="font-semibold wrap-break-word">{medicine.inn_name_en}</p>
        <p className="text-muted wrap-break-word">
          <span lang="ru">{medicine.inn_name_ru}</span>
          {medicine.inn_name_kz !== medicine.inn_name_ru && (
            <span lang="kk">, {medicine.inn_name_kz}</span>
          )}
        </p>
      </td>
      <td className={`${cellClass} font-mono text-xs lg:pt-[1.15rem]`}>{medicine.atc_code}</td>
      <td className={`${cellClass} col-span-2 lg:max-w-80`}>
        <FormList forms={medicine.forms} />
      </td>
      <td className={`${cellClass} col-span-2`}>
        <Marks medicine={medicine} />
      </td>
      <td className={`${cellClass} col-span-2 lg:py-3 lg:pr-0`}>
        <button
          type="button"
          onClick={() => onEdit(medicine)}
          aria-label={`Edit ${medicine.inn_name_en}`}
          className={buttonClass("compact")}
        >
          Edit
        </button>
      </td>
    </tr>
  );
}

export function formLabel(form: MedicineForm) {
  return `${form.form_type}, ${form.dosage_value} ${form.dosage_unit}, pack of ${form.package_quantity}`;
}

function FormList({ forms }: { forms: MedicineForm[] }) {
  return (
    <ul className="space-y-2">
      {!forms.some(({ is_active }) => is_active) && (
        <li className="text-warning">No available forms, doctors cannot prescribe it.</li>
      )}
      {forms.map((form) => (
        <li key={form.id} className="wrap-break-word">
          <p className={form.is_active ? undefined : "text-muted"}>
            {formLabel(form)}
            {!form.is_active && <span className="font-semibold"> (hidden)</span>}
          </p>
          <p className="text-xs text-muted empty:hidden">
            {form.brands.map(({ trade_name }) => trade_name).join(", ")}
          </p>
        </li>
      ))}
    </ul>
  );
}

function Marks({ medicine }: { medicine: Medicine }) {
  return (
    <div className="flex flex-wrap gap-1.5">
      {!medicine.is_active && (
        <Badge color="border-warning/20 bg-warning-soft text-warning">Hidden</Badge>
      )}
      {medicine.is_antibiotic && (
        <Badge color="border-info/20 bg-info-soft text-info">Antibiotic</Badge>
      )}
      {medicine.is_narcotic && (
        <Badge color="border-danger/20 bg-danger-soft text-danger">Narcotic</Badge>
      )}
      {!medicine.is_prescription_required && (
        <Badge color="border-line bg-ivory text-charcoal">No prescription</Badge>
      )}
    </div>
  );
}
