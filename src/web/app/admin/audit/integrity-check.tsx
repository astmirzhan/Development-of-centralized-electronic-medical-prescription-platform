"use client";

import { ShieldAlert, ShieldCheck } from "lucide-react";
import { useState } from "react";
import { buttonClass } from "@/components/button";
import { api } from "@/lib/api/client";
import type { AuditCheck } from "@/lib/api/types";
import { formatPreciseTime } from "@/lib/format";

type Result = { check?: AuditCheck; checkedAt: string };

export function IntegrityCheck() {
  const [checking, setChecking] = useState(false);
  const [result, setResult] = useState<Result>();

  async function run() {
    if (checking) return;
    setChecking(true);
    setResult(undefined);
    const check = await api.get<AuditCheck>("/admin/audit-logs/verify").catch(() => undefined);
    setResult({ check, checkedAt: new Date().toISOString() });
    setChecking(false);
  }

  return (
    <section
      aria-labelledby="integrity-title"
      className="rounded-2xl border border-line bg-white p-5 sm:p-6"
    >
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 id="integrity-title" className="text-lg font-bold">
            Log Integrity
          </h2>
          <p className="mt-1 max-w-prose text-sm">
            Every record contains the hash of the previous one, so a change in the middle breaks the
            chain. Removing the newest records cannot be found this way.
          </p>
        </div>
        <button
          type="button"
          onClick={run}
          aria-disabled={checking}
          className={`h-12 shrink-0 ${buttonClass("secondary")}`}
        >
          {checking ? "Checking…" : "Check Integrity"}
        </button>
      </div>
      <div role="status">{result && <Verdict {...result} />}</div>
    </section>
  );
}

function Verdict({ check, checkedAt }: Result) {
  if (!check) {
    return (
      <p className="mt-4 text-sm text-danger">
        The check did not finish. Check your connection and start it again.
      </p>
    );
  }
  const Icon = check.valid ? ShieldCheck : ShieldAlert;
  return (
    <div
      className={`mt-4 flex gap-3 rounded-xl border px-4 py-3 text-sm ${
        check.valid
          ? "border-sage/20 bg-mint text-sage-deep"
          : "border-danger/20 bg-danger-soft text-danger"
      }`}
    >
      <Icon aria-hidden className="size-5 shrink-0" />
      <div className="tabular-nums">
        <p className="font-semibold">
          {check.valid
            ? `The chain is intact: ${check.checked_count} records checked.`
            : `The chain is broken at record ${check.broken_at_id}.`}
        </p>
        {!check.valid && (
          <p className="mt-0.5">
            This record or the one before it was changed or deleted. Records after it were not
            checked.
          </p>
        )}
        <p className="mt-0.5 text-xs">Checked {formatPreciseTime(checkedAt)}</p>
      </div>
    </div>
  );
}
