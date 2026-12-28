"use client";

import { Plus } from "lucide-react";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { TextArea, TextField } from "@/components/fields";
import { api, ApiRequestError, isBlockedBySafety } from "@/lib/api/client";
import type { PatientProfile, PrescriptionDetail } from "@/lib/api/types";
import { NOTE_MAX_LENGTH } from "@/lib/prescriptions";
import { usePatient } from "../../patient-context";
import { DiagnosisField } from "./catalog-fields";
import {
  checkDraft,
  type Draft,
  emptyDraft,
  emptyLine,
  hasErrors,
  toCreateRequest,
} from "./draft";
import { DraftReview } from "./draft-review";
import { MedicineFields } from "./medicine-fields";
import { type Attempt, SafetyCheck } from "./safety-check";

const FREQUENCIES = [
  "Once a day",
  "Twice a day",
  "3 times a day",
  "4 times a day",
  "Every 8 hours",
  "Every 12 hours",
  "As needed",
];

export function PrescriptionForm({ patient }: { patient: PatientProfile }) {
  const { drafts, saveDraft, refreshHistory } = usePatient();
  const router = useRouter();
  const [draft, setDraft] = useState(() => drafts[patient.id] ?? emptyDraft());
  const [showErrors, setShowErrors] = useState(false);
  const [reviewing, setReviewing] = useState(false);
  const [approval, setApproval] = useState<Attempt | null>(null);
  const [checkRun, setCheckRun] = useState(0);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string>();
  const formRef = useRef<HTMLFormElement>(null);
  const titleRef = useRef<HTMLHeadingElement>(null);
  const addButtonRef = useRef<HTMLButtonElement>(null);

  const errors = checkDraft(draft);
  const shown = showErrors ? errors : { lines: [] };

  function update(changes: Partial<Draft>) {
    const next = { ...draft, ...changes };
    setDraft(next);
    saveDraft(patient.id, next);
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
    setApproval(null);
    setSaveError(undefined);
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

  async function create() {
    if (!approval || saving) return;
    setSaving(true);
    setSaveError(undefined);
    try {
      const { id } = await api.post<PrescriptionDetail>(
        "/prescriptions",
        toCreateRequest(draft, patient.iin, approval.justification),
      );
      saveDraft(patient.id, null);
      refreshHistory();
      router.push(`/doctor/prescriptions/${id}`);
    } catch (cause) {
      setSaveError(saveErrorMessage(cause));
      setSaving(false);
      if (isBlockedBySafety(cause)) {
        // Something changed after the check, for example a new active prescription.
        setApproval(null);
        setCheckRun((current) => current + 1);
      }
    }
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
        <SafetyCheck
          key={checkRun}
          patientId={patient.id}
          draft={draft}
          onApprove={setApproval}
        />
        <DraftReview draft={draft} />
        <p role="alert" className="mt-4 text-sm text-danger empty:hidden">
          {saveError}
        </p>
        <div className="mt-4 flex flex-col gap-3 sm:flex-row">
          {approval && (
            <button
              type="button"
              onClick={create}
              disabled={saving}
              className={`h-12 ${buttonClass("primary")}`}
            >
              {saving ? "Saving…" : "Save and Go to Signing"}
            </button>
          )}
          <button
            type="button"
            onClick={() => showStep(false)}
            disabled={saving}
            className={`h-12 ${buttonClass("secondary")}`}
          >
            Back to Editing
          </button>
        </div>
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
        <TextArea
          label="Notes (optional)"
          maxLength={NOTE_MAX_LENGTH}
          value={draft.notes}
          onChange={(notes) => update({ notes })}
        />
      </div>
      <button type="submit" className={`h-12 w-full sm:w-auto ${buttonClass("primary")}`}>
        Check Prescription
      </button>
    </form>
  );
}

function saveErrorMessage(cause: unknown) {
  if (isBlockedBySafety(cause)) {
    return "Not saved: the safety check has new warnings. It ran again, see the result above.";
  }
  const status = cause instanceof ApiRequestError ? cause.status : 0;
  if (status === 400) return "The service rejected the prescription. Go back and check the fields.";
  if (status === 403) return "Your profile is not linked to a clinic. Contact the administrator.";
  if (status === 404) return "The patient was not found or is blocked.";
  // The request may have reached the service even though the answer did not come back.
  return "No answer from the service. Look in “Prescriptions” before you try again: the draft may be saved.";
}
