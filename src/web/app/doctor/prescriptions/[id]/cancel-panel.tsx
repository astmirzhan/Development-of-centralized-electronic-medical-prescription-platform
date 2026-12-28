"use client";

import { Ban, CircleCheck } from "lucide-react";
import { useRouter } from "next/navigation";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { buttonClass } from "@/components/button";
import { TextArea } from "@/components/fields";
import { api, ApiRequestError } from "@/lib/api/client";
import type { PrescriptionDetail } from "@/lib/api/types";
import { currentStatus } from "@/lib/prescriptions";
import { usePatient } from "../../patient-context";

const REASON_MAX_LENGTH = 300;

export function CancelPanel({ prescription }: { prescription: PrescriptionDetail }) {
  const { refreshHistory } = usePatient();
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [cancelled, setCancelled] = useState(false);
  const [error, setError] = useState<string>();
  const statusRef = useRef<HTMLDivElement>(null);
  const openButtonRef = useRef<HTMLButtonElement>(null);

  async function cancel(reason: string) {
    setError(undefined);
    try {
      await api.patch(`/prescriptions/${prescription.id}/cancel`, { reason });
      setCancelled(true);
      setOpen(false);
      // The pressed button disappears, and keyboard focus would go with it.
      statusRef.current?.focus();
      refreshHistory();
    } catch (cause) {
      setError(errorMessage(cause));
    }
    // Also after an error: a pharmacy may have dispensed it, or the answer was lost.
    router.refresh();
  }

  function close() {
    setOpen(false);
    setError(undefined);
    requestAnimationFrame(() => openButtonRef.current?.focus());
  }

  const status = currentStatus(prescription);
  const dispensed = status === "partially_dispensed" || status === "fully_dispensed";
  const canCancel = (status === "draft" || status === "active") && !cancelled;
  if (!canCancel && !dispensed && !cancelled) return null;

  return (
    <section
      aria-labelledby="cancel-title"
      className="rounded-2xl border border-line bg-white p-5 text-sm sm:p-6"
    >
      <h2 id="cancel-title" className="text-lg font-bold">
        Cancellation
      </h2>
      <div ref={statusRef} role="status" tabIndex={-1} className="mt-1 outline-none">
        {cancelled ? (
          <p className="flex items-center gap-2 font-semibold">
            <CircleCheck aria-hidden className="size-4 shrink-0" />
            Cancelled. A pharmacy cannot dispense this prescription.
          </p>
        ) : (
          <p id="cancel-hint">{hint(status)}</p>
        )}
      </div>
      <p role="alert" className="mt-3 text-danger empty:hidden">
        {!cancelled && error}
      </p>

      {canCancel && open && <ReasonForm onSubmit={cancel} onClose={close} />}
      {(dispensed || (canCancel && !open)) && (
        <button
          ref={openButtonRef}
          type="button"
          onClick={() => setOpen(true)}
          disabled={dispensed}
          aria-describedby="cancel-hint"
          className={`mt-4 h-12 w-full sm:w-auto ${buttonClass("secondary")} not-disabled:text-danger`}
        >
          <Ban aria-hidden className="size-4" />
          Cancel Prescription
        </button>
      )}
    </section>
  );
}

function hint(status: string) {
  if (status === "partially_dispensed") {
    return "Part of the medicines is already dispensed, so this prescription cannot be cancelled.";
  }
  if (status === "fully_dispensed") {
    return "All medicines are already dispensed, so this prescription cannot be cancelled.";
  }
  return "A cancelled prescription cannot be restored. To change it, cancel it and write a new one.";
}

function errorMessage(cause: unknown) {
  if (cause instanceof ApiRequestError && cause.status === 409) {
    return "It was not cancelled, because its status has changed. Check the status at the top.";
  }
  return "Could not cancel the prescription. Check its status and try again.";
}

type ReasonFormProps = { onSubmit: (reason: string) => Promise<void>; onClose: () => void };

function ReasonForm({ onSubmit, onClose }: ReasonFormProps) {
  const [reason, setReason] = useState("");
  const [reasonError, setReasonError] = useState<string>();
  const [sending, setSending] = useState(false);
  const inputRef = useRef<HTMLTextAreaElement>(null);

  // The button that opened the form is gone, so the focus moves to the field.
  useEffect(() => inputRef.current?.focus(), []);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (sending) return;
    if (!reason.trim()) {
      setReasonError("Write why you cancel it.");
      inputRef.current?.focus();
      return;
    }
    setReasonError(undefined);
    setSending(true);
    await onSubmit(reason.trim());
    setSending(false);
  }

  return (
    <form onSubmit={submit} noValidate className="mt-4">
      <TextArea
        ref={inputRef}
        label="Reason for cancellation"
        maxLength={REASON_MAX_LENGTH}
        value={reason}
        onChange={setReason}
        error={reasonError}
      />
      <div className="mt-4 flex flex-col gap-3 sm:flex-row">
        <button type="submit" disabled={sending} className={`h-12 ${buttonClass("danger")}`}>
          {sending ? "Cancelling…" : "Confirm Cancellation"}
        </button>
        <button
          type="button"
          onClick={onClose}
          disabled={sending}
          className={`h-12 ${buttonClass("secondary")}`}
        >
          Keep Prescription
        </button>
      </div>
    </form>
  );
}
