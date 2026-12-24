"use client";

import { CircleCheck, PenLine } from "lucide-react";
import { useRouter } from "next/navigation";
import { useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { api, ApiRequestError } from "@/lib/api/client";
import type { CanonicalPayload, PrescriptionDetail, SafetyResult } from "@/lib/api/types";
import { readJustification } from "@/lib/prescriptions";
import { usePatient } from "../../patient-context";

type SignPanelProps = { prescription: PrescriptionDetail; canSign: boolean };

export function SignPanel({ prescription, canSign }: SignPanelProps) {
  const { refreshHistory } = usePatient();
  const router = useRouter();
  const [signing, setSigning] = useState(false);
  const [signed, setSigned] = useState(false);
  const [error, setError] = useState<string>();
  const statusRef = useRef<HTMLDivElement>(null);

  async function sign() {
    if (signing) return;
    setSigning(true);
    setError(undefined);
    try {
      if (await isStillSafe(prescription)) {
        await signPrescription(prescription.id);
        setSigned(true);
        // The pressed button disappears, and keyboard focus would go with it.
        statusRef.current?.focus();
        refreshHistory();
      } else {
        setError(
          "The safety check no longer allows this prescription, so it was not signed. Write a new one.",
        );
      }
    } catch (cause) {
      setError(signErrorMessage(cause));
    }
    setSigning(false);
    // Also after an error: the service may have signed it although the answer was lost.
    router.refresh();
  }

  const isDraft = prescription.status === "draft" && !signed;
  // It may be cancelled right after signing, then "active now" would be wrong.
  const showSuccess = signed && ["draft", "active"].includes(prescription.status);
  if (!isDraft && !showSuccess) return null;

  return (
    <section
      aria-label="Signature"
      className="rounded-2xl border border-sage/20 bg-mint p-5 text-sm sm:p-6"
    >
      <div ref={statusRef} role="status" tabIndex={-1} className="outline-none">
        {showSuccess ? (
          <p className="flex items-center gap-2 font-semibold text-sage-deep">
            <CircleCheck aria-hidden className="size-4 shrink-0" />
            Signed. The prescription is active now.
          </p>
        ) : (
          <p>
            This is a draft. Check it below and sign it, a pharmacy cannot dispense it before that.
          </p>
        )}
      </div>
      {isDraft && canSign && (
        <>
          <button
            type="button"
            onClick={sign}
            disabled={signing}
            className={`mt-4 h-12 w-full sm:w-auto ${buttonClass("primary")}`}
          >
            <PenLine aria-hidden className="size-4" />
            {signing ? "Signing…" : "Sign with Test Key"}
          </button>
          <p className="mt-2 text-xs">For development only. This signature has no legal force.</p>
        </>
      )}
      {isDraft && !canSign && (
        <p className="mt-2 font-semibold">Signing is not available on this server.</p>
      )}
      <p role="alert" className="mt-3 text-danger empty:hidden">
        {isDraft && error}
      </p>
    </section>
  );
}

/** A draft can wait for days, and the patient may get other medicines meanwhile. */
async function isStillSafe({ patient_id, diagnosis_id, items, notes }: PrescriptionDetail) {
  const { allowed } = await api.post<SafetyResult>("/cds/check", {
    patient_id,
    diagnosis_id,
    medicine_form_ids: items.map(({ medicine_form_id }) => medicine_form_id),
    justification: readJustification(notes),
  });
  return allowed;
}

async function signPrescription(id: string) {
  const { payload_hash } = await api.post<CanonicalPayload>(`/prescriptions/${id}/canonical`);
  const { cms_signature } = await api.post<{ cms_signature: string }>("/dev-signature", {
    payload_hash,
  });
  await api.post(`/prescriptions/${id}/sign`, { cms_signature });
}

function signErrorMessage(cause: unknown) {
  const status = cause instanceof ApiRequestError ? cause.status : 0;
  if (status === 409) return "The status of this prescription has changed. Check it below.";
  if (status === 422) return "The signature was not accepted. The prescription is still a draft.";
  return "Could not sign the prescription. Try again in a minute.";
}
