"use client";

import { Plus } from "lucide-react";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { Checkbox } from "@/components/checkbox";
import { TextField } from "@/components/fields";
import { api, ApiRequestError } from "@/lib/api/client";
import type { Medicine } from "@/lib/api/types";
import { FormFields } from "./form-fields";
import {
  checkMedicine,
  emptyForm,
  hasErrors,
  type MedicineDraft,
  nextId,
  type SavedFormLine,
  toCreateRequest,
  toDraft,
  toUpdateRequest,
} from "./medicine-draft";
import { SavedForm } from "./saved-form";

const FORM_TYPES = [
  "Tablets",
  "Capsules",
  "Syrup",
  "Oral suspension",
  "Oral drops",
  "Solution for injection",
  "Powder for injection",
  "Inhaler aerosol",
  "Ointment",
  "Cream",
  "Eye drops",
];
const DOSE_UNITS = ["mg", "g", "mcg", "ml", "mg/ml", "mcg/dose", "IU", "%"];

type MedicineFormProps = {
  /** Empty for a new medicine. */
  medicine?: Medicine;
  onClose: (savedMessage?: string) => void;
};

export function MedicineForm({ medicine, onClose }: MedicineFormProps) {
  const [draft, setDraft] = useState(() => toDraft(medicine));
  const [showErrors, setShowErrors] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string>();
  const formRef = useRef<HTMLFormElement>(null);
  const titleRef = useRef<HTMLHeadingElement>(null);
  const addButtonRef = useRef<HTMLButtonElement>(null);

  // The pressed button is hidden together with the list.
  useEffect(() => titleRef.current?.focus({ preventScroll: true }), []);

  const errors = checkMedicine(draft);
  const shown = showErrors ? errors : undefined;
  const renamed =
    medicine &&
    (draft.nameEn.trim() !== medicine.inn_name_en ||
      draft.nameRu.trim() !== medicine.inn_name_ru ||
      draft.nameKz.trim() !== medicine.inn_name_kz);

  function update(changes: Partial<MedicineDraft>) {
    setDraft((current) => ({ ...current, ...changes }));
  }

  function updateSavedForm(next: SavedFormLine) {
    update({ savedForms: draft.savedForms.map((line) => (line.id === next.id ? next : line)) });
  }

  function removeForm(id: number) {
    update({ newForms: draft.newForms.filter((line) => line.id !== id) });
    // The pressed button disappears, and keyboard focus would go with it.
    addButtonRef.current?.focus({ preventScroll: true });
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (saving) return;
    setSaveError(undefined);
    if (hasErrors(errors)) {
      setShowErrors(true);
      requestAnimationFrame(() =>
        formRef.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus(),
      );
      return;
    }
    setSaving(true);
    try {
      if (medicine) {
        await api.patch(`/admin/medications/${medicine.id}`, toUpdateRequest(draft));
      } else {
        await api.post("/admin/medications", toCreateRequest(draft));
      }
      onClose(`${draft.nameEn.trim()} is saved.`);
    } catch (cause) {
      setSaveError(saveErrorMessage(cause));
      setSaving(false);
    }
  }

  return (
    <form
      ref={formRef}
      onSubmit={submit}
      noValidate
      className="space-y-6 rounded-2xl border border-line bg-white p-5 sm:p-6"
    >
      <div>
        <h2
          ref={titleRef}
          tabIndex={-1}
          className="text-lg font-bold wrap-break-word outline-none"
        >
          {medicine ? `Edit ${medicine.inn_name_en}` : "Add Medicine"}
        </h2>
        <div className="mt-4 grid gap-5 sm:grid-cols-2">
          <TextField
            label="INN in English"
            maxLength={255}
            spellCheck={false}
            value={draft.nameEn}
            onChange={(nameEn) => update({ nameEn })}
            error={shown?.nameEn}
          />
          <TextField
            label="INN in Russian"
            lang="ru"
            maxLength={255}
            spellCheck={false}
            value={draft.nameRu}
            onChange={(nameRu) => update({ nameRu })}
            error={shown?.nameRu}
          />
          <TextField
            label="INN in Kazakh"
            lang="kk"
            maxLength={255}
            spellCheck={false}
            value={draft.nameKz}
            onChange={(nameKz) => update({ nameKz })}
            error={shown?.nameKz}
          />
          <TextField
            label="ATC code (optional)"
            maxLength={20}
            spellCheck={false}
            value={draft.atcCode}
            onChange={(atcCode) => update({ atcCode })}
            error={shown?.atcCode}
          />
        </div>
        <div role="status">
          {renamed && (
            <p className="mt-4 rounded-xl border border-warning/20 bg-warning-soft px-4 py-3 text-sm text-warning">
              The service refuses a new name if this medicine is in signed prescriptions. For another
              substance, add a new medicine.
            </p>
          )}
        </div>
        <div className={`mt-5 grid gap-3 ${medicine ? "sm:grid-cols-2 lg:grid-cols-4" : "sm:grid-cols-3"}`}>
          <Checkbox
            label="Prescription required"
            checked={draft.prescriptionRequired}
            onChange={(prescriptionRequired) => update({ prescriptionRequired })}
          />
          <Checkbox
            label="Antibiotic"
            checked={draft.antibiotic}
            onChange={(antibiotic) => update({ antibiotic })}
          />
          <Checkbox
            label="Narcotic"
            checked={draft.narcotic}
            onChange={(narcotic) => update({ narcotic })}
          />
          {medicine && (
            <Checkbox
              label="Available to doctors"
              hint="Turn off to hide it from the doctor search"
              checked={draft.active}
              onChange={(active) => update({ active })}
            />
          )}
        </div>
      </div>

      <section aria-labelledby="forms-title" className="border-t border-line pt-6">
        <h3 id="forms-title" className="text-lg font-bold">
          Forms
        </h3>
        <p className="mt-1 text-sm">
          A saved form cannot be deleted, because prescriptions refer to it, but it can be hidden. A
          saved brand cannot be changed.
        </p>
        <div className="mt-4 space-y-5">
          {draft.savedForms.map((line, index) => (
            <SavedForm
              key={line.saved.id}
              line={line}
              errors={shown?.savedForms[index]}
              onChange={updateSavedForm}
            />
          ))}
          {draft.newForms.map((line, index) => (
            <FormFields
              key={line.id}
              title={`New Form ${index + 1}`}
              line={line}
              errors={shown?.newForms[index]}
              onChange={(next) =>
                update({
                  newForms: draft.newForms.map((item) => (item.id === line.id ? next : item)),
                })
              }
              onRemove={
                medicine || draft.newForms.length > 1 ? () => removeForm(line.id) : undefined
              }
            />
          ))}
        </div>
        <Suggestions id="form-types" values={FORM_TYPES} />
        <Suggestions id="dose-units" values={DOSE_UNITS} />
        <button
          ref={addButtonRef}
          type="button"
          onClick={() => update({ newForms: [...draft.newForms, emptyForm(nextId(draft.newForms))] })}
          className={`mt-5 h-12 ${buttonClass("secondary")}`}
        >
          <Plus aria-hidden className="size-4" />
          Add Form
        </button>
      </section>

      <div className="border-t border-line pt-6">
        <p role="alert" className="mb-4 text-sm text-danger empty:hidden">
          {saveError}
        </p>
        <div className="flex flex-col gap-3 sm:flex-row">
          <button type="submit" disabled={saving} className={`h-12 ${buttonClass("primary")}`}>
            {saving ? "Saving…" : "Save Medicine"}
          </button>
          <button
            type="button"
            onClick={() => onClose()}
            disabled={saving}
            className={`h-12 ${buttonClass("secondary")}`}
          >
            Back Without Saving
          </button>
        </div>
      </div>
    </form>
  );
}

function Suggestions({ id, values }: { id: string; values: string[] }) {
  return (
    <datalist id={id}>
      {values.map((value) => (
        <option key={value} value={value} />
      ))}
    </datalist>
  );
}

function saveErrorMessage(cause: unknown) {
  const code = cause instanceof ApiRequestError ? cause.body?.code : undefined;
  if (code === "DUPLICATE_MEDICATION") {
    return "A medicine with this English name is already in the catalogue. Edit that one.";
  }
  if (code === "MEDICATION_REFERENCED") {
    return "Nothing is saved: this medicine is in signed prescriptions, so its name cannot be changed. Restore the old name, or hide this medicine and add a new one.";
  }
  const status = cause instanceof ApiRequestError ? cause.status : 0;
  if (status === 400) return "The service rejected the data. Check the fields and try again.";
  if (status === 403) return "Your account no longer has administrator rights.";
  if (status === 404) return "This medicine no longer exists.";
  // The request may have reached the service, and a repeat would add the same forms again.
  return "No answer from the service. Go back and look in the catalogue before you try again: the medicine may be saved.";
}
