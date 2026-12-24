"use client";

import { Plus } from "lucide-react";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { controlClass, TextField } from "@/components/fields";
import { DiagnosisField } from "./catalog-fields";
import { checkDraft, type Draft, emptyDraft, emptyLine, hasErrors } from "./draft";
import { DraftReview } from "./draft-review";
import { MedicineFields } from "./medicine-fields";

const FREQUENCIES = [
  "Once a day",
  "Twice a day",
  "3 times a day",
  "4 times a day",
  "Every 8 hours",
  "Every 12 hours",
  "As needed",
];

export function PrescriptionForm() {
  const [draft, setDraft] = useState(emptyDraft);
  const [changed, setChanged] = useState(false);
  const [showErrors, setShowErrors] = useState(false);
  const [reviewing, setReviewing] = useState(false);
  const formRef = useRef<HTMLFormElement>(null);
  const titleRef = useRef<HTMLHeadingElement>(null);
  const addButtonRef = useRef<HTMLButtonElement>(null);
  const notesId = useId();

  const errors = checkDraft(draft);
  const shown = showErrors ? errors : { lines: [] };

  // The browser asks before a reload or closing the tab. The draft lives only in memory.
  useEffect(() => {
    if (!changed) return;
    const warn = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [changed]);

  function update(changes: Partial<Draft>) {
    setDraft({ ...draft, ...changes });
    setChanged(true);
  }

  function addLine() {
    const lastId = Math.max(...draft.lines.map(({ id }) => id));
    update({ lines: [...draft.lines, emptyLine(lastId + 1)] });
    // A new empty medicine should not be red from the start.
    setShowErrors(false);
    requestAnimationFrame(() => {
      const fields = formRef.current?.querySelectorAll<HTMLElement>("fieldset [role=combobox]");
      fields?.[fields.length - 1]?.focus();
    });
  }

  function removeLine(id: number) {
    update({ lines: draft.lines.filter((line) => line.id !== id) });
    // The pressed button disappears, and keyboard focus would go with it.
    addButtonRef.current?.focus({ preventScroll: true });
  }

  function showStep(review: boolean) {
    setReviewing(review);
    requestAnimationFrame(() => {
      titleRef.current?.focus({ preventScroll: true });
      window.scrollTo({ top: 0 });
    });
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    if (!hasErrors(errors)) {
      showStep(true);
      return;
    }
    setShowErrors(true);
    requestAnimationFrame(() =>
      formRef.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus(),
    );
  }

  const title = (
    <h2 ref={titleRef} tabIndex={-1} className="text-lg font-bold outline-none">
      {reviewing ? "Check the Prescription" : "Prescription Details"}
    </h2>
  );

  if (reviewing) {
    return (
      <section className="rounded-2xl border border-line bg-white p-5 sm:p-6">
        {title}
        <p className="mt-1 text-sm">It is not saved or issued yet.</p>
        <DraftReview draft={draft} />
        <button
          type="button"
          onClick={() => showStep(false)}
          className={`mt-4 h-12 w-full sm:w-auto ${buttonClass("secondary")}`}
        >
          Back to Editing
        </button>
      </section>
    );
  }

  return (
    <form
      ref={formRef}
      onSubmit={submit}
      noValidate
      className="space-y-5 rounded-2xl border border-line bg-white p-5 sm:p-6"
    >
      {title}
      <DiagnosisField
        value={draft.diagnosis}
        onChange={(diagnosis) => update({ diagnosis })}
        error={shown.diagnosis}
      />

      {draft.lines.map((line, index) => (
        <MedicineFields
          key={line.id}
          title={`Medicine ${index + 1}`}
          line={line}
          errors={shown.lines[index] ?? {}}
          onChange={(next) =>
            update({ lines: draft.lines.map((item) => (item.id === line.id ? next : item)) })
          }
          onRemove={draft.lines.length > 1 ? () => removeLine(line.id) : undefined}
        />
      ))}
      <datalist id="frequency-options">
        {FREQUENCIES.map((frequency) => (
          <option key={frequency} value={frequency} />
        ))}
      </datalist>
      <button
        ref={addButtonRef}
        type="button"
        onClick={addLine}
        className={`h-12 ${buttonClass("secondary")}`}
      >
        <Plus aria-hidden className="size-4" />
        Add Medicine
      </button>

      <div className="space-y-5 border-t border-line pt-5">
        <TextField
          className="sm:max-w-60"
          label="Prescription valid for"
          inputMode="numeric"
          value={draft.validDays}
          onChange={(validDays) => update({ validDays })}
          unit="days"
          error={shown.validDays}
        />
        <div>
          <label htmlFor={notesId} className="text-sm font-semibold">
            Notes (optional)
          </label>
          <textarea
            id={notesId}
            rows={3}
            value={draft.notes}
            onChange={(event) => update({ notes: event.target.value })}
            className={`${controlClass} mt-2 block px-4 py-3`}
          />
        </div>
      </div>
      <button type="submit" className={`h-12 w-full sm:w-auto ${buttonClass("primary")}`}>
        Check Prescription
      </button>
    </form>
  );
}
