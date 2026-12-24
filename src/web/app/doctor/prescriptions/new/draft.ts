import { addJustification } from "@/lib/prescriptions";
import type { Diagnosis, Medicine, MedicineForm } from "@/lib/api/types";

export type MedicineChoice = { medicine: Medicine; form: MedicineForm };

// Numbers stay strings while the doctor types, so an empty field is not read as zero.
export type MedicineLine = {
  id: number;
  choice: MedicineChoice | null;
  dose: string;
  frequency: string;
  days: string;
  quantity: string;
  instructions: string;
};

export type Draft = {
  diagnosis: Diagnosis | null;
  validDays: string;
  notes: string;
  lines: MedicineLine[];
};

export type LineErrors = Partial<Record<"choice" | "dose" | "frequency" | "days" | "quantity", string>>;

export type DraftErrors = {
  diagnosis?: string;
  validDays?: string;
  lines: LineErrors[];
};

export const FREQUENCY_MAX_LENGTH = 100;
const MAX_DAYS = 365;
const MAX_QUANTITY = 9999;

export function emptyLine(id: number): MedicineLine {
  return { id, choice: null, dose: "", frequency: "", days: "", quantity: "", instructions: "" };
}

export function emptyDraft(): Draft {
  return { diagnosis: null, validDays: "30", notes: "", lines: [emptyLine(1)] };
}

/** Accepts a comma too: "2,5" is the usual spelling in Kazakhstan. */
export function parseDose(value: string) {
  // The database keeps 8 digits before the point and 2 after it.
  return /^\d{1,8}([.,]\d{1,2})?$/.test(value.trim()) ? Number(value.replace(",", ".")) : NaN;
}

function checkWholeNumber(value: string, max: number, emptyMessage: string) {
  if (!value.trim()) return emptyMessage;
  const number = /^\d+$/.test(value.trim()) ? Number(value) : NaN;
  return number >= 1 && number <= max ? undefined : `Enter a whole number from 1 to ${max}.`;
}

function checkLine(line: MedicineLine, previous: MedicineLine[]): LineErrors {
  const formId = line.choice?.form.id;
  const repeated = formId && previous.some(({ choice }) => choice?.form.id === formId);
  let choice: string | undefined;
  if (!formId) choice = "Choose a medicine from the list.";
  else if (repeated) choice = "This medicine is already in the prescription.";

  let dose: string | undefined;
  if (!line.dose.trim()) dose = "Enter the dose.";
  else if (!(parseDose(line.dose) > 0)) dose = "Enter a number above 0, for example 2.5.";

  return {
    choice,
    dose,
    frequency: line.frequency.trim() ? undefined : "Enter how often to take it.",
    days: checkWholeNumber(line.days, MAX_DAYS, "Enter the number of days."),
    quantity: checkWholeNumber(line.quantity, MAX_QUANTITY, "Enter the quantity."),
  };
}

export function checkDraft(draft: Draft): DraftErrors {
  return {
    diagnosis: draft.diagnosis ? undefined : "Choose a diagnosis from the list.",
    validDays: checkWholeNumber(draft.validDays, MAX_DAYS, "Enter the number of days."),
    lines: draft.lines.map((line, index) => checkLine(line, draft.lines.slice(0, index))),
  };
}

export function hasErrors({ diagnosis, validDays, lines }: DraftErrors) {
  return Boolean(diagnosis || validDays || lines.some((line) => Object.values(line).some(Boolean)));
}

/** Body for POST /prescriptions. Expects a draft that passed checkDraft(). */
export function toCreateRequest(draft: Draft, patientIin: string, justification: string) {
  return {
    patient_iin: patientIin,
    diagnosis_code: draft.diagnosis?.code,
    valid_days: Number(draft.validDays),
    notes: addJustification(draft.notes, justification),
    items: draft.lines.map((line) => ({
      medicine_form_id: line.choice?.form.id,
      dosage_value: parseDose(line.dose),
      dosage_unit: line.choice?.form.dosage_unit,
      frequency: line.frequency.trim(),
      duration_days: Number(line.days),
      quantity_prescribed: Number(line.quantity),
      instruction_text: line.instructions.trim(),
    })),
  };
}
