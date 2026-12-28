"use client";

import { type ReactNode, type Ref, useEffect, useId, useImperativeHandle, useRef } from "react";

export type DialogHandle = { close: () => void };

type DialogProps = {
  title: string;
  wide?: boolean;
  /** Closing in the middle of a request would hide its result. */
  locked: boolean;
  onClosed: () => void;
  ref: Ref<DialogHandle>;
  children: ReactNode;
};

/**
 * Opens when it is rendered. Close it through the handle, not by removing it from the page:
 * only then does the browser return the focus to the button that opened it.
 */
export function Dialog({ title, wide = false, locked, onClosed, ref, children }: DialogProps) {
  const titleId = useId();
  const dialogRef = useRef<HTMLDialogElement>(null);

  useImperativeHandle(ref, () => ({ close: () => dialogRef.current?.close() }), []);
  useEffect(() => {
    if (!dialogRef.current?.open) dialogRef.current?.showModal();
  }, []);

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby={titleId}
      onCancel={(event) => locked && event.preventDefault()}
      onClose={onClosed}
      className={`m-auto w-[calc(100%-2rem)] ${wide ? "max-w-2xl" : "max-w-md"} overscroll-contain rounded-2xl border border-line bg-white p-5 text-sm text-charcoal shadow-xl shadow-charcoal/10 backdrop:bg-charcoal/40 sm:p-6`}
    >
      <h2 id={titleId} className="text-lg font-bold wrap-break-word">
        {title}
      </h2>
      {children}
    </dialog>
  );
}
