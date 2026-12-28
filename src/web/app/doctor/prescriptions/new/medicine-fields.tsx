"use client";

import { Trash2 } from "lucide-react";
import { TextField } from "@/components/fields";
import { MedicineField } from "./catalog-fields";
import {
  FREQUENCY_MAX_LENGTH,
  type LineErrors,
  type MedicineChoice,
  type MedicineLine,
} from "./draft";

type MedicineFieldsProps = {
  title: string;
  line: MedicineLine;
  errors: LineErrors;
  onChange: (line: MedicineLine) => void;
  onRemove?: () => void;
};

export function MedicineFields({ title, line, errors, onChange, onRemove }: MedicineFieldsProps) {
  const form = line.choice?.form;
  const update = (changes: Partial<MedicineLine>) => onChange({ ...line, ...changes });

  function choose(choice: MedicineChoice | null) {
    // The dose of another medicine must not stay in the field.
    update({ choice, dose: choice ? String(choice.form.dosage_value) : "" });
  }

  return (
    <fieldset className="border-t border-line pt-5">
      <legend className="sr-only">{title}</legend>
      <div className="flex min-h-11 items-center justify-between">
        <h3 className="font-bold">{title}</h3>
        {onRemove && (
          <button
            type="button"
            onClick={onRemove}
            aria-label={`Remove ${title}`}
            className="-mr-3 flex h-11 items-center gap-2 rounded-xl px-3 text-sm font-semibold text-danger transition-colors hover:bg-danger-soft"
          >
            <Trash2 aria-hidden className="size-4" />
            Remove
          </button>
        )}
      </div>
      <div className="mt-2 space-y-5">
        <MedicineField value={line.choice} onChange={choose} error={errors.choice} />
        <div className="grid gap-5 sm:grid-cols-2">
          <TextField
            label="Single dose"
            inputMode="decimal"
            value={line.dose}
            onChange={(dose) => update({ dose })}
            unit={form?.dosage_unit}
            error={errors.dose}
          />
          <TextField
            label="Frequency"
            list="frequency-options"
            maxLength={FREQUENCY_MAX_LENGTH}
            placeholder="For example, twice a day"
            value={line.frequency}
            onChange={(frequency) => update({ frequency })}
            error={errors.frequency}
          />
          <TextField
            label="Duration"
            inputMode="numeric"
            value={line.days}
            onChange={(days) => update({ days })}
            unit="days"
            error={errors.days}
          />
          <TextField
            label="Quantity to dispense"
            inputMode="numeric"
            value={line.quantity}
            onChange={(quantity) => update({ quantity })}
            hint={`Total units, such as tablets, not packs.${form ? ` One pack has ${form.package_quantity}.` : ""}`}
            error={errors.quantity}
          />
        </div>
        <TextField
          label="Instructions for the patient (optional)"
          placeholder="For example, after meals"
          maxLength={1000}
          value={line.instructions}
          onChange={(instructions) => update({ instructions })}
        />
      </div>
    </fieldset>
  );
}
