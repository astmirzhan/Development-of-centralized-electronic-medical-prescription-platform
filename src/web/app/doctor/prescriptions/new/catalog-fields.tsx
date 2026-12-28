"use client";

import { Combobox } from "@/components/combobox";
import { api } from "@/lib/api/client";
import type { CatalogResponse, Diagnosis, Medicine } from "@/lib/api/types";
import type { MedicineChoice } from "./draft";

type FieldProps<T> = { value: T | null; onChange: (value: T | null) => void; error?: string };

async function searchDiagnoses(query: string, signal: AbortSignal) {
  const { items } = await api.get<CatalogResponse<Diagnosis>>(
    `/catalogs/icd10?q=${encodeURIComponent(query)}`,
    signal,
  );
  return items;
}

export function DiagnosisField(props: FieldProps<Diagnosis>) {
  return (
    <Combobox
      {...props}
      label="Diagnosis (ICD-10)"
      placeholder="Code or name, for example J06"
      search={searchDiagnoses}
      getKey={({ id }) => id}
      getLabel={({ code, name_ru }) => `${code} ${name_ru}`}
      renderOption={({ code, name_ru }) => (
        <span className="flex gap-3">
          <span className="w-12 shrink-0 font-semibold">{code}</span>
          <span lang="ru">{name_ru}</span>
        </span>
      )}
    />
  );
}

// One option per form, so the medicine, form and strength are chosen in one step.
async function searchMedicines(query: string, signal: AbortSignal): Promise<MedicineChoice[]> {
  const { items } = await api.get<CatalogResponse<Medicine>>(
    `/catalogs/medications?q=${encodeURIComponent(query)}`,
    signal,
  );
  return items.flatMap((medicine) => medicine.forms.map((form) => ({ medicine, form })));
}

export function medicineLabel({ medicine, form }: MedicineChoice) {
  return `${medicine.inn_name_en}, ${form.form_type}, ${form.dosage_value} ${form.dosage_unit}`;
}

export function MedicineField(props: FieldProps<MedicineChoice>) {
  return (
    <Combobox
      {...props}
      label="Medicine (INN)"
      placeholder="INN, brand or ATC code"
      search={searchMedicines}
      getKey={({ form }) => form.id}
      getLabel={medicineLabel}
      renderOption={({ medicine, form }) => (
        <>
          <span className="block font-semibold">
            {medicine.inn_name_en}{" "}
            <span lang="ru" className="font-normal text-muted">
              {medicine.inn_name_ru}
            </span>
          </span>
          <span className="block">
            {form.form_type}, {form.dosage_value} {form.dosage_unit}, pack of {form.package_quantity}
          </span>
          {form.brands.length > 0 && (
            <span className="block text-xs text-muted">
              {form.brands.map(({ trade_name }) => trade_name).join(", ")}
            </span>
          )}
        </>
      )}
    />
  );
}
