import { formatDays } from "@/lib/format";
import { medicineLabel } from "./catalog-fields";
import type { Draft } from "./draft";

/** Expects a draft that passed checkDraft(). */
export function DraftReview({ draft }: { draft: Draft }) {
  return (
    <>
      <dl className="mt-5 space-y-4 text-sm">
        <Row label="Diagnosis">
          <span className="font-semibold">{draft.diagnosis?.code}</span>{" "}
          <span lang="ru">{draft.diagnosis?.name_ru}</span>
        </Row>
        <Row label="Valid for">{formatDays(Number(draft.validDays))}</Row>
        {draft.notes.trim() && <Row label="Notes">{draft.notes}</Row>}
      </dl>
      <h3 className="mt-6 font-bold">Medicines</h3>
      <ol className="mt-1 text-sm">
        {draft.lines.map((line) => (
          <li key={line.id} className="border-b border-line py-4 wrap-break-word last:border-0">
            <p className="font-semibold">{line.choice && medicineLabel(line.choice)}</p>
            <p className="mt-0.5">
              {line.dose} {line.choice?.form.dosage_unit}, {line.frequency},{" "}
              {formatDays(Number(line.days))}
            </p>
            <p className="mt-0.5">Quantity to dispense: {line.quantity}</p>
            {line.instructions.trim() && <p className="mt-0.5">{line.instructions}</p>}
          </li>
        ))}
      </ol>
    </>
  );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <dt className="text-xs text-muted">{label}</dt>
      <dd className="mt-0.5 wrap-break-word">{children}</dd>
    </div>
  );
}
