"use client";

import { Activity, Database, type LucideIcon, Pill, Stethoscope, Users } from "lucide-react";
import Link from "next/link";
import type { AdminUserList, AuditList, CatalogResponse, Medicine } from "@/lib/api/types";
import { useApi } from "@/lib/api/use-api";
import { today } from "@/lib/format";
import { auditApiPath, auditHref } from "../audit/filters";
import { MEDICINES_LIMIT, medicinesApiPath } from "../medicines/filters";
import { usersApiPath, usersHref } from "./filters";

/** A new version loads the numbers again. The API has no statistics, so they come from lists. */
export function Stats({ version }: { version: number }) {
  const day = today();
  const events = { action: "", from: day, to: day };

  const users = useApi<AdminUserList>(usersApiPath(undefined, "", 1, 1), version);
  const doctors = useApi<AdminUserList>(usersApiPath("doctor", "", 1, 1), version);
  const pharmacists = useApi<AdminUserList>(usersApiPath("pharmacist", "", 1, 1), version);
  const medicines = useApi<CatalogResponse<Medicine>>(medicinesApiPath(""), version);
  const audit = useApi<AuditList>(auditApiPath(events, undefined, 1, 1), version);

  const medicineCount = medicines.data?.count;
  return (
    <ul className="grid grid-cols-2 gap-3 sm:grid-cols-5">
      <Stat
        label="Users"
        icon={Users}
        href={usersHref()}
        value={users.data?.total}
        failed={Boolean(users.error)}
        className="col-span-2 sm:col-span-1"
      />
      <Stat
        label="Doctors"
        icon={Stethoscope}
        href={usersHref("doctor")}
        value={doctors.data?.total}
        failed={Boolean(doctors.error)}
      />
      <Stat
        label="Pharmacists"
        icon={Pill}
        href={usersHref("pharmacist")}
        value={pharmacists.data?.total}
        failed={Boolean(pharmacists.error)}
      />
      <Stat
        label="Medicines"
        icon={Database}
        href="/admin/medicines"
        // The API returns no total, only as many medicines as the limit allows.
        value={medicineCount === MEDICINES_LIMIT ? `${MEDICINES_LIMIT}+` : medicineCount}
        failed={Boolean(medicines.error)}
      />
      <Stat
        label="Events today"
        icon={Activity}
        href={auditHref(events)}
        value={audit.data?.total}
        failed={Boolean(audit.error)}
      />
    </ul>
  );
}

type StatProps = {
  label: string;
  icon: LucideIcon;
  href: string;
  /** Empty until the number is loaded. */
  value?: number | string;
  failed: boolean;
  className?: string;
};

function Stat({ label, icon: Icon, href, value, failed, className = "" }: StatProps) {
  return (
    <li className={className}>
      <Link
        href={href}
        className="flex h-full items-center gap-3 rounded-2xl border border-line bg-white p-4 transition-colors hover:border-sage/40 hover:bg-mint"
      >
        <span className="hidden size-10 shrink-0 items-center justify-center rounded-xl bg-mint text-sage-deep lg:flex">
          <Icon aria-hidden className="size-5" />
        </span>
        <span className="min-w-0">
          <span className="block text-xs text-muted">{label}</span>
          <span className="block text-xl font-bold tabular-nums">
            {value ?? (
              <>
                <span aria-hidden>{failed ? "?" : "…"}</span>
                <span className="sr-only">{failed ? "not loaded" : "loading"}</span>
              </>
            )}
          </span>
        </span>
      </Link>
    </li>
  );
}
