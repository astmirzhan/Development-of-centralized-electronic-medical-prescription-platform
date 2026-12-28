"use client";

import { CircleCheck, PenLine } from "lucide-react";
import { useRouter } from "next/navigation";
import { useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { api, ApiRequestError, isBlockedBySafety } from "@/lib/api/client";
import type { CanonicalPayload, PrescriptionDetail } from "@/lib/api/types";
import { isOverdue } from "@/lib/prescriptions";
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
      await signPrescription(prescription.id);
      setSigned(true);
      // The pressed button disappears, and keyboard focus would go with it.
      statusRef.current?.focus();
      refreshHistory();
    } catch (cause) {
      setError(signErrorMessage(cause));
    }
    setSigning(false);
    // Also after an error: the service may have signed it although the answer was lost.
    router.refresh();
  }

  const isDraft = prescription.status === "draft" && !signed;
  const overdue = isOverdue(prescription.valid_until);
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
        ) : overdue ? (
          <p>This draft is past its valid until date and cannot be signed. Write a new one.</p>
        ) : (
          <p>
            This is a draft. Check it below and sign it, a pharmacy cannot dispense it before that.
          </p>
        )}
      </div>
      {isDraft && canSign && !overdue && (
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
      {isDraft && !canSign && !overdue && (
        <p className="mt-2 font-semibold">Signing is not available on this server.</p>
      )}
      <p role="alert" className="mt-3 text-danger empty:hidden">
        {isDraft && error}
      </p>
    </section>
  );
}

async function signPrescription(id: string) {
  const { payload_hash } = await api.post<CanonicalPayload>(`/prescriptions/${id}/canonical`);
  const { cms_signature } = await api.post<{ cms_signature: string }>("/dev-signature", {
    payload_hash,
  });
  await api.post(`/prescriptions/${id}/sign`, { cms_signature });
}

function signErrorMessage(cause: unknown) {
  // A draft can wait for days, and the patient may get other medicines meanwhile.
  if (isBlockedBySafety(cause)) {
    return "The safety check no longer allows this prescription, so it was not signed. Write a new one.";
  }
  const status = cause instanceof ApiRequestError ? cause.status : 0;
  if (status === 409) return "The status of this prescription has changed. Check it below.";
  if (status === 422) return "The signature was not accepted. The prescription is still a draft.";
  return "Could not sign the prescription. Try again in a minute.";
}
