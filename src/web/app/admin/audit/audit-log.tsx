"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { startTransition, useOptimistic, useState } from "react";
import { LoadError } from "@/components/notice";
import { Pagination } from "@/components/pagination";
import type { AdminUser, AuditList } from "@/lib/api/types";
import { useApi } from "@/lib/api/use-api";
import { AuditFilterFields } from "./audit-filters";
import { AuditTable } from "./audit-table";
import { auditApiPath, type AuditFilters, auditHref, PAGE_SIZE } from "./filters";

const NO_FILTERS: AuditFilters = { action: "", from: "", to: "" };

/** The values from the address. */
type AuditLogProps = { filters: AuditFilters; page: number };

export function AuditLog(props: AuditLogProps) {
  const router = useRouter();
  const [actor, setActor] = useState<AdminUser | null>(null);
  // The address changes with a delay. Without this a quick second change would undo the first.
  const [{ filters, page }, setView] = useOptimistic(props);
  const { data, error, loading, reload } = useApi<AuditList>(
    auditApiPath(filters, actor?.id, page),
  );
  const filtered = Boolean(actor || filters.action || filters.from || filters.to);

  function showFirstPage(next: AuditFilters) {
    startTransition(() => {
      setView({ filters: next, page: 1 });
      router.replace(auditHref(next), { scroll: false });
    });
  }

  function changeActor(next: AdminUser | null) {
    setActor(next);
    if (page > 1) showFirstPage(filters);
  }

  function clear() {
    setActor(null);
    showFirstPage(NO_FILTERS);
  }

  let status = "";
  if (loading) status = "Loading…";
  else if (data) status = `${data.total} ${data.total === 1 ? "record" : "records"} found`;

  return (
    <section
      aria-labelledby="audit-title"
      className="rounded-2xl border border-line bg-white p-5 sm:p-6"
    >
      <h2 id="audit-title" className="text-lg font-bold">
        Audit Log
      </h2>
      <AuditFilterFields
        filters={filters}
        actor={actor}
        onChange={(changes) => showFirstPage({ ...filters, ...changes })}
        onActorChange={changeActor}
        onClear={filtered ? clear : undefined}
      />
      <p role="status" className="mt-5 text-sm tabular-nums text-muted empty:hidden">
        {status}
      </p>
      {error && <LoadError message={error} onRetry={reload} />}
      {data && (
        <div aria-busy={loading} className={loading ? "opacity-60" : undefined}>
          {data.logs.length > 0 ? (
            <>
              <AuditTable entries={data.logs} />
              <Pagination
                page={page}
                pageCount={Math.ceil(data.total / PAGE_SIZE)}
                hrefFor={(target) => auditHref(filters, target)}
              />
            </>
          ) : (
            !loading && <EmptyResult firstPage={data.total > 0 ? auditHref(filters) : undefined} />
          )}
        </div>
      )}
    </section>
  );
}

function EmptyResult({ firstPage }: { firstPage?: string }) {
  if (!firstPage) return <p className="mt-3 text-sm">Change the dates or clear the filters.</p>;
  return (
    <p className="mt-3 text-sm">
      This page is empty.{" "}
      <Link href={firstPage} className="font-semibold text-sage-deep underline">
        Go to the first page
      </Link>
    </p>
  );
}
