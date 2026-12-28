"use client";

import { CircleCheck, Info, OctagonX, TriangleAlert } from "lucide-react";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { TextArea } from "@/components/fields";
import { api, ApiRequestError } from "@/lib/api/client";
import type { SafetyResult, SafetyWarning } from "@/lib/api/types";
import { NOTE_MAX_LENGTH } from "@/lib/prescriptions";
import type { Draft } from "./draft";

const CATEGORIES: Record<SafetyWarning["category"], string> = {
  ALLERGY: "Allergy",
  DRUG_INTERACTION: "Drug interaction",
  DUPLICATE_THERAPY: "Already prescribed",
  AGE_CONTRAINDICATION: "Age restriction",
  DIAGNOSIS_COMPATIBILITY: "Antibiotic for this diagnosis",
};

// In the order they are shown: what blocks the prescription comes first.
const SEVERITIES = [
  { severity: "critical", label: "not allowed", icon: OctagonX, box: "border-danger/20 bg-danger-soft", text: "text-danger" },
  { severity: "moderate", label: "needs a reason", icon: TriangleAlert, box: "border-warning/20 bg-warning-soft", text: "text-warning" },
  { severity: "minor", label: "for information", icon: Info, box: "border-info/20 bg-info-soft", text: "text-info" },
] as const;

export type Attempt = { justification: string };
type Outcome = { attempt: Attempt; result?: SafetyResult; error?: string };

type SafetyCheckProps = {
  patientId: string;
  draft: Draft;
  /** Gets null while the prescription is not allowed. Must be stable, like a state setter. */
  onApprove: (approval: Attempt | null) => void;
};

/** Mount it anew after every edit: a reason written for other medicines must not be reused. */
export function SafetyCheck({ patientId, draft, onApprove }: SafetyCheckProps) {
  const [attempt, setAttempt] = useState<Attempt>({ justification: "" });
  const [outcome, setOutcome] = useState<Outcome>();
  const checking = outcome?.attempt !== attempt;
  const result = outcome?.result;
  const titleRef = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    const request = {
      patient_id: patientId,
      diagnosis_id: draft.diagnosis?.id,
      medicine_form_ids: draft.lines.map(({ choice }) => choice?.form.id),
      justification: attempt.justification,
    };
    api
      .post<SafetyResult>("/cds/check", request, signal)
      .then((next) => ({ attempt, result: next }))
      .catch((cause) => ({ attempt, error: errorMessage(cause) }))
      .then((next: Outcome) => {
        if (signal.aborted) return;
        setOutcome(next);
        onApprove(next.result?.allowed ? attempt : null);
      });
    return () => controller.abort();
  }, [patientId, draft, attempt, onApprove]);

  function checkAgain(justification: string) {
    setAttempt({ justification });
    // The pressed button disappears, and keyboard focus would go with it.
    titleRef.current?.focus({ preventScroll: true });
  }

  const prescribedIds = draft.lines.map(({ choice }) => choice?.medicine.id);

  return (
    <section aria-labelledby="safety-title" className="mt-5 border-y border-line py-5">
      <h3 ref={titleRef} id="safety-title" tabIndex={-1} className="font-bold outline-none">
        Safety Check
      </h3>
      <div role="status" className="mt-2 text-sm">
        {checking && !result && <p>Checking allergies, interactions, age and diagnosis…</p>}
        {!checking && outcome.error && <p className="text-danger">{outcome.error}</p>}
        {result && <Verdict result={result} justification={attempt.justification} />}
      </div>

      {!checking && outcome.error && (
        <button
          type="button"
          onClick={() => checkAgain(attempt.justification)}
          className={`mt-4 h-12 ${buttonClass("secondary")}`}
        >
          Try Again
        </button>
      )}
      {result && result.warnings.length > 0 && (
        <Warnings warnings={result.warnings} prescribedIds={prescribedIds} />
      )}
      {result?.requires_justification && (
        <JustificationForm checking={checking} onConfirm={checkAgain} />
      )}
    </section>
  );
}

function errorMessage(cause: unknown) {
  if (cause instanceof ApiRequestError && cause.status === 403) {
    return "Your doctor profile or clinic is not verified, so the check is not available. Contact the administrator.";
  }
  return "The safety check did not run. This prescription has not been checked.";
}

function Verdict({ result, justification }: { result: SafetyResult; justification: string }) {
  if (result.requires_justification) {
    return <p>Some medicines need a reason before you can continue.</p>;
  }
  if (!result.allowed) {
    return (
      <p className="font-semibold text-danger">
        This prescription cannot be issued. Go back and change the medicines marked “not allowed”.
      </p>
    );
  }
  return (
    <>
      <p className="flex items-center gap-2 font-semibold text-sage-deep">
        <CircleCheck aria-hidden className="size-4 shrink-0" />
        {result.warnings.length > 0 ? "You can continue." : "No problems found."}
      </p>
      {justification && <p className="mt-1.5 wrap-break-word">Reason: {justification}</p>}
    </>
  );
}

type WarningsProps = { warnings: SafetyWarning[]; prescribedIds: (string | undefined)[] };

function Warnings({ warnings, prescribedIds }: WarningsProps) {
  return (
    <ul className="mt-4 space-y-3 text-sm">
      {SEVERITIES.flatMap(({ severity, label, icon: Icon, box, text }) =>
        warnings
          .filter((warning) => warning.severity === severity)
          .map(({ code, category, message, medicine_ids }) => (
            <li
              key={code + medicine_ids.join()}
              className={`rounded-xl border px-4 py-3 wrap-break-word ${box}`}
            >
              <p className={`flex items-center gap-2 font-bold ${text}`}>
                <Icon aria-hidden className="size-4 shrink-0" />
                {CATEGORIES[category]}: {label}
              </p>
              <p className="mt-1.5">{message}</p>
              {medicine_ids.some((id) => !prescribedIds.includes(id)) && (
                <p className="mt-1.5">
                  One of these medicines is in another active prescription of this patient.
                </p>
              )}
            </li>
          )),
      )}
    </ul>
  );
}

type JustificationFormProps = { checking: boolean; onConfirm: (justification: string) => void };

function JustificationForm({ checking, onConfirm }: JustificationFormProps) {
  const [text, setText] = useState("");
  const [error, setError] = useState<string>();
  const inputRef = useRef<HTMLTextAreaElement>(null);

  function submit(event: FormEvent) {
    event.preventDefault();
    if (checking) return;
    if (!text.trim()) {
      setError("Write why this treatment is needed.");
      inputRef.current?.focus();
      return;
    }
    setError(undefined);
    onConfirm(text.trim());
  }

  return (
    <form onSubmit={submit} noValidate className="mt-4">
      <TextArea
        ref={inputRef}
        label="Clinical justification"
        maxLength={NOTE_MAX_LENGTH}
        value={text}
        onChange={setText}
        error={error}
      />
      <button
        type="submit"
        disabled={checking}
        className={`mt-4 h-12 w-full sm:w-auto ${buttonClass("primary")}`}
      >
        {checking ? "Checking…" : "Confirm Reason"}
      </button>
    </form>
  );
}
