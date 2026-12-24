import { CircleCheck } from "lucide-react";
import { buttonClass } from "./button";

/** Stays on the page when empty: screen readers announce only changes inside it. */
export function SavedNotice({ message }: { message?: string }) {
  return (
    <div role="status">
      {message && (
        <p className="mt-3 flex items-center gap-2 rounded-xl border border-sage/20 bg-mint px-4 py-3 text-sm font-semibold text-sage-deep">
          <CircleCheck aria-hidden className="size-4 shrink-0" />
          <span className="min-w-0 wrap-break-word">{message}</span>
        </p>
      )}
    </div>
  );
}

export function LoadError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div role="alert" className="mt-5 text-sm">
      <p className="text-danger">{message}</p>
      <button type="button" onClick={onRetry} className={`mt-4 ${buttonClass("secondary")}`}>
        Try Again
      </button>
    </div>
  );
}
